package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// Chi trả CTV (slide Mai 19/12/2026): đánh dấu tài khoản thử (mục 15), nhắc CTV bổ sung tài khoản nhận tiền qua thông
// báo app (mục 2), thắc mắc tiền của CTV do admin ghi lại (mục 4).

// Notifier: gửi thông báo hiện trên máy (fcm.Client). nil: không có Firebase.
type Notifier interface {
	Notify(ctx context.Context, token, kind, title, text string) error
}

// Nội dung thông báo nhắc bổ sung tài khoản nhận tiền.
const (
	remindBankTitle = "Vua Thầu Map"
	remindBankText  = "Bổ sung tài khoản nhận tiền ở mục Tài khoản để nhận thù lao."
)

// CTVPayState: phần chi trả của 1 CTV cho trang CTV.
type CTVPayState struct {
	IsTest         bool              `json:"is_test"`
	BankRemindedAt *time.Time        `json:"bank_reminded_at"`
	Complaints     []model.Complaint `json:"complaints"`
}

type ChiTraService interface {
	State(ctx context.Context, ctvID int64) (*CTVPayState, error)
	SetTest(ctx context.Context, by *model.User, ctvID int64, on bool) (string, error)
	RemindBank(ctx context.Context, by *model.User, ctvID int64) (string, error)
	// AutoRemindBank: duyệt hồ sơ của CTV chưa có tài khoản nhận tiền thì tự nhắc (slide 22, 22/12/2026), mỗi CTV tối đa
	// 1 lần / ngày; lỗi chỉ ghi log.
	AutoRemindBank(ctx context.Context, by *model.User, ctvID int64)
	AddComplaint(ctx context.Context, by *model.User, ctvID int64, houseID *int64, note string) (string, error)
	ResolveComplaint(ctx context.Context, by *model.User, id int64) (string, error)
	// HouseComplaints: thắc mắc chưa xử lý của 1 hồ sơ.
	HouseComplaints(ctx context.Context, houseID int64) ([]model.Complaint, error)
}

type chiTraService struct {
	repo   repository.ChiTraRepository
	users  repository.UserRepository
	houses repository.HouseRepository
	logs   repository.LogRepository
	push   Notifier
	now    func() time.Time
}

func NewChiTraService(repo repository.ChiTraRepository, users repository.UserRepository, houses repository.HouseRepository,
	logs repository.LogRepository, push Notifier) ChiTraService {
	return &chiTraService{repo: repo, users: users, houses: houses, logs: logs, push: push, now: time.Now}
}

func (s *chiTraService) ctv(ctx context.Context, id int64) (*model.User, error) {
	u, err := s.users.GetByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && u.Role != model.RoleCTV) {
		return nil, fail(ErrNotFound, "Không tìm thấy cộng tác viên.")
	}
	return u, err
}

func (s *chiTraService) State(ctx context.Context, ctvID int64) (*CTVPayState, error) {
	if _, err := s.ctv(ctx, ctvID); err != nil {
		return nil, err
	}
	st := &CTVPayState{}
	var err error
	if st.IsTest, st.BankRemindedAt, err = s.repo.Flags(ctx, ctvID); err != nil {
		return nil, err
	}
	if st.Complaints, err = s.repo.Complaints(ctx, ctvID, 0, false, 20); err != nil {
		return nil, err
	}
	return st, nil
}

func (s *chiTraService) SetTest(ctx context.Context, by *model.User, ctvID int64, on bool) (string, error) {
	u, err := s.ctv(ctx, ctvID)
	if err != nil {
		return "", err
	}
	if err := s.repo.SetTest(ctx, ctvID, on); err != nil {
		return "", err
	}
	act, msg := ActTestOff, "Đã bỏ đánh dấu tài khoản thử: %s."
	if on {
		act, msg = ActTestOn, "Đã đánh dấu tài khoản thử: %s."
	}
	_ = s.logs.Add(ctx, by.ID, act, nil, nil, fmt.Sprintf("%s (%s)", u.Name, u.Username))
	return fmt.Sprintf(msg, u.Name), nil
}

func (s *chiTraService) RemindBank(ctx context.Context, by *model.User, ctvID int64) (string, error) {
	u, err := s.ctv(ctx, ctvID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(u.Bank) != "" {
		return "", fail(ErrConflict, "CTV đã có tài khoản nhận tiền.")
	}
	if s.push == nil {
		return "", fail(ErrConflict, "Máy chủ chưa nối Firebase, chưa gửi được thông báo app.")
	}
	tokens, err := s.repo.PushTokens(ctx, ctvID)
	if err != nil {
		return "", err
	}
	if len(tokens) == 0 {
		return "", fail(ErrConflict, "%s chưa đăng nhập app trên máy nào nhận được thông báo.", u.Name)
	}
	sent := 0
	for _, t := range tokens {
		if err := s.push.Notify(ctx, t, "remind_bank", remindBankTitle, remindBankText); err != nil {
			log.Printf("nhắc tài khoản CTV #%d: %v", ctvID, err)
			continue
		}
		sent++
	}
	if sent == 0 {
		return "", fail(ErrConflict, "Chưa gửi được thông báo, thử lại sau.")
	}
	if err := s.repo.MarkBankReminded(ctx, ctvID, s.now()); err != nil {
		return "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActRemindBank, nil, nil, fmt.Sprintf("%s (%s)", u.Name, u.Username))
	return fmt.Sprintf("Đã gửi thông báo app nhắc %s bổ sung tài khoản nhận tiền.", u.Name), nil
}

// autoRemindGap: khoảng cách tối thiểu giữa 2 lần tự nhắc cùng 1 CTV.
const autoRemindGap = 24 * time.Hour

func (s *chiTraService) AutoRemindBank(ctx context.Context, by *model.User, ctvID int64) {
	u, err := s.ctv(ctx, ctvID)
	if err != nil || strings.TrimSpace(u.Bank) != "" || s.push == nil {
		return
	}
	if _, at, err := s.repo.Flags(ctx, ctvID); err != nil || (at != nil && s.now().Sub(*at) < autoRemindGap) {
		return
	}
	if _, err := s.RemindBank(ctx, by, ctvID); err != nil {
		log.Printf("tự nhắc tài khoản CTV #%d khi duyệt: %v", ctvID, err)
	}
}

func (s *chiTraService) AddComplaint(ctx context.Context, by *model.User, ctvID int64, houseID *int64, note string) (string, error) {
	u, err := s.ctv(ctx, ctvID)
	if err != nil {
		return "", err
	}
	if note = truncate(note, 500); note == "" {
		return "", fail(ErrInvalidInput, "Chưa ghi: nhập nội dung thắc mắc.")
	}
	if houseID != nil && *houseID == 0 {
		houseID = nil
	}
	if houseID != nil {
		h, err := s.houses.Get(ctx, *houseID)
		if errors.Is(err, repository.ErrNotFound) || (err == nil && h.CTVID != ctvID) {
			return "", fail(ErrInvalidInput, "Chưa ghi: hồ sơ không phải của CTV này.")
		}
		if err != nil {
			return "", err
		}
	}
	c := &model.Complaint{CTVID: ctvID, HouseID: houseID, Note: note, CreatedBy: &by.ID}
	if err := s.repo.AddComplaint(ctx, c); err != nil {
		return "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActComplaint, houseID, nil, fmt.Sprintf("%s: %s", u.Name, note))
	return "Đã ghi thắc mắc tiền.", nil
}

func (s *chiTraService) ResolveComplaint(ctx context.Context, by *model.User, id int64) (string, error) {
	c, err := s.repo.Complaint(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return "", fail(ErrNotFound, "Không tìm thấy thắc mắc.")
	}
	if err != nil {
		return "", err
	}
	done, err := s.repo.ResolveComplaint(ctx, id, by.ID)
	if err != nil {
		return "", err
	}
	if !done {
		return "Thắc mắc đã được xử lý từ trước.", nil
	}
	_ = s.logs.Add(ctx, by.ID, ActComplaintDone, c.HouseID, nil, c.Note)
	return "Đã xử lý thắc mắc.", nil
}

func (s *chiTraService) HouseComplaints(ctx context.Context, houseID int64) ([]model.Complaint, error) {
	return s.repo.Complaints(ctx, 0, houseID, true, 20)
}
