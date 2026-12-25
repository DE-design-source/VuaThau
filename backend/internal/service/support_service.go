package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"vuathau/backend/internal/integration/ai"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// Chat hỗ trợ trong app (thiết kế "Chat hỗ trợ CTV", Kiểu 1, 25/12/2026): CTV và nhà thầu hỏi theo chủ đề; chủ đề tiền
// kế toán trả lời, còn lại admin, admin thấy hết. AI trả lời trước tới khi nhân viên vào chat.

// SupportFiles: nơi lưu ảnh gửi trong chat (storage.Files).
type SupportFiles interface {
	SavePhoto(sha string, original, small []byte) error
	ReadPhoto(sha string, small bool) ([]byte, error)
}

const (
	supportTextMax  = 2000
	supportPhotoMax = 8 << 20
	supportTitleMax = 80
)

// SupportThreadView: 1 câu hỏi kèm các tin và giờ làm việc.
type SupportThreadView struct {
	Thread   *model.SupportThread   `json:"thread"`
	Messages []model.SupportMessage `json:"messages"`
	Hours    SupportHoursView       `json:"hours"`
}

// SupportUnread: số câu hỏi có trả lời chưa xem (chấm đỏ) + câu hỏi mới nhất (báo trong app, luồng 7).
type SupportUnread struct {
	Count  int                  `json:"count"`
	Latest *model.SupportThread `json:"latest"`
}

// SupportCreate: câu hỏi mới.
type SupportCreate struct {
	Topic   string `json:"topic"`
	HouseID *int64 `json:"house_id"`
	Text    string `json:"text"`
}

type SupportService struct {
	repo     repository.SupportRepository
	settings repository.SettingsRepository
	files    SupportFiles
	push     Notifier
	ai       ai.Chatter
	now      func() time.Time
	bg       sync.WaitGroup
}

func NewSupportService(repo repository.SupportRepository, settings repository.SettingsRepository, files SupportFiles, push Notifier,
	chat ai.Chatter) *SupportService {
	return &SupportService{repo: repo, settings: settings, files: files, push: push, ai: chat, now: time.Now}
}

// Wait: chờ các lượt AI trả lời đang chạy (test, tắt máy chủ).
func (s *SupportService) Wait() { s.bg.Wait() }

func asker(u *model.User) bool { return u.Role == model.RoleCTV || u.Role == model.RoleNhaThau }

// staffTopics: chủ đề nhân viên được xem. nil, true: mọi chủ đề (admin).
func staffTopics(u *model.User) ([]string, bool) {
	switch u.Role {
	case model.RoleAdmin:
		return nil, true
	case model.RoleKetoan:
		return []string{model.TopicMoney}, true
	}
	return nil, false
}

func (s *SupportService) thread(ctx context.Context, u *model.User, id int64) (*model.SupportThread, bool, error) {
	topics, staff := staffTopics(u)
	t, err := s.repo.Thread(ctx, id, staff)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, false, fail(ErrNotFound, "Không tìm thấy câu hỏi.")
	}
	if err != nil {
		return nil, false, err
	}
	if staff && (topics == nil || slices.Contains(topics, t.Topic)) {
		return t, true, nil
	}
	if !staff && t.UserID == u.ID {
		return t, false, nil
	}
	return nil, false, fail(ErrNotFound, "Không tìm thấy câu hỏi.")
}

// List: câu hỏi của người hỏi, hoặc mọi câu hỏi nhân viên được trả lời.
func (s *SupportService) List(ctx context.Context, u *model.User, status, q string) ([]model.SupportThread, error) {
	if status != "" && status != model.SupportOpen && status != model.SupportClosed {
		status = ""
	}
	f := repository.SupportFilter{Status: status, Q: q}
	if topics, staff := staffTopics(u); staff {
		f.Topics, f.Staff = topics, true
	} else if asker(u) {
		f.UserID = u.ID
	} else {
		return nil, ErrForbidden
	}
	return s.repo.Threads(ctx, f)
}

func (s *SupportService) Unread(ctx context.Context, u *model.User) (*SupportUnread, error) {
	if topics, staff := staffTopics(u); staff {
		n, err := s.repo.StaffUnread(ctx, topics)
		return &SupportUnread{Count: n}, err
	}
	n, latest, err := s.repo.Unread(ctx, u.ID)
	return &SupportUnread{Count: n, Latest: latest}, err
}

// Houses: hồ sơ của CTV để chọn khi hỏi (luồng 3).
func (s *SupportService) Houses(ctx context.Context, u *model.User) ([]model.SupportHouse, error) {
	return s.repo.Houses(ctx, u.ID, 50)
}

func cleanText(text string) (string, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > supportTextMax {
		return "", fail(ErrInvalidInput, "Tin nhắn quá dài, tối đa %d chữ.", supportTextMax)
	}
	return text, nil
}

func titleOf(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > supportTitleMax {
		return string(r[:supportTitleMax-1]) + "…"
	}
	return text
}

func (s *SupportService) Create(ctx context.Context, u *model.User, in SupportCreate) (*SupportThreadView, error) {
	if !asker(u) {
		return nil, ErrForbidden
	}
	if !slices.Contains(model.SupportTopics[u.Role], in.Topic) {
		return nil, fail(ErrInvalidInput, "Chọn chủ đề cần hỏi.")
	}
	text, err := cleanText(in.Text)
	if err != nil {
		return nil, err
	}
	if text == "" {
		return nil, fail(ErrInvalidInput, "Nhập câu hỏi.")
	}
	if in.HouseID != nil {
		_, owner, _, err := s.repo.House(ctx, *in.HouseID)
		if errors.Is(err, repository.ErrNotFound) || (err == nil && owner != u.ID) {
			return nil, fail(ErrNotFound, "Không tìm thấy hồ sơ.")
		}
		if err != nil {
			return nil, err
		}
	}
	id, err := s.repo.Create(ctx, u.ID, in.Topic, in.HouseID, titleOf(text))
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.Add(ctx, id, model.SenderUser, &u.ID, text, ""); err != nil {
		return nil, err
	}
	s.afterUser(ctx, id)
	return s.Get(ctx, u, id)
}

// Get: 1 câu hỏi; đánh dấu đã xem cho phía người đang mở.
func (s *SupportService) Get(ctx context.Context, u *model.User, id int64) (*SupportThreadView, error) {
	t, staff, err := s.thread(ctx, u, id)
	if err != nil {
		return nil, err
	}
	if err := s.repo.MarkRead(ctx, id, staff); err != nil {
		return nil, err
	}
	t.Unread = 0
	msgs, err := s.repo.Messages(ctx, id)
	if err != nil {
		return nil, err
	}
	h, err := s.repo.Hours(ctx)
	if err != nil {
		return nil, err
	}
	return &SupportThreadView{Thread: t, Messages: msgs, Hours: hoursView(h, s.now())}, nil
}

// Send: gửi 1 tin (chữ, ảnh hoặc cả hai). Nhân viên gửi thì báo lên máy người hỏi.
func (s *SupportService) Send(ctx context.Context, u *model.User, id int64, text string, photo []byte) (*model.SupportMessage, error) {
	t, staff, err := s.thread(ctx, u, id)
	if err != nil {
		return nil, err
	}
	if text, err = cleanText(text); err != nil {
		return nil, err
	}
	sha := ""
	if len(photo) > 0 {
		if sha, err = s.savePhoto(photo); err != nil {
			return nil, err
		}
	}
	if text == "" && sha == "" {
		return nil, fail(ErrInvalidInput, "Nhập tin nhắn.")
	}
	sender := model.SenderUser
	if staff {
		sender = model.SenderStaff
	}
	m, err := s.repo.Add(ctx, id, sender, &u.ID, text, sha)
	if err != nil {
		return nil, err
	}
	if staff {
		s.notify(ctx, t, u, text)
	} else {
		s.afterUser(ctx, id)
	}
	return m, nil
}

func (s *SupportService) savePhoto(b []byte) (string, error) {
	if len(b) > supportPhotoMax {
		return "", fail(ErrInvalidInput, "Ảnh quá lớn, tối đa 8MB.")
	}
	if ct := http.DetectContentType(b); ct != "image/jpeg" && ct != "image/png" && ct != "image/webp" {
		return "", fail(ErrInvalidInput, "Chỉ gửi được ảnh JPG hoặc PNG.")
	}
	sum := sha256.Sum256(b)
	sha := hex.EncodeToString(sum[:])
	if s.files == nil {
		return "", ErrUnavailable
	}
	return sha, s.files.SavePhoto(sha, b, nil)
}

// Photo: ảnh của 1 tin, người xem phải xem được câu hỏi đó.
func (s *SupportService) Photo(ctx context.Context, u *model.User, messageID int64, small bool) ([]byte, error) {
	m, err := s.repo.Message(ctx, messageID)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && !m.Photo) {
		return nil, fail(ErrNotFound, "Không tìm thấy ảnh.")
	}
	if err != nil {
		return nil, err
	}
	if _, _, err := s.thread(ctx, u, m.ThreadID); err != nil {
		return nil, err
	}
	return s.files.ReadPhoto(m.PhotoSHA, small)
}

// Close: nhân viên đóng câu hỏi đã giải quyết xong; người hỏi được mời đánh giá (luồng 5).
func (s *SupportService) Close(ctx context.Context, u *model.User, id int64) error {
	t, staff, err := s.thread(ctx, u, id)
	if err != nil {
		return err
	}
	if !staff {
		return ErrForbidden
	}
	if err := s.repo.SetStatus(ctx, id, model.SupportClosed, &u.ID); err != nil {
		return err
	}
	s.notify(ctx, t, u, "Câu hỏi đã giải quyết xong.")
	return nil
}

// Rate: người hỏi đánh giá (1 chưa, 2 tạm được, 3 rất tốt); đánh giá cũng là đóng câu hỏi.
func (s *SupportService) Rate(ctx context.Context, u *model.User, id int64, rating int, note string) error {
	if _, staff, err := s.thread(ctx, u, id); err != nil || staff {
		if err == nil {
			err = ErrForbidden
		}
		return err
	}
	if rating < 1 || rating > model.SupportRateMax {
		return fail(ErrInvalidInput, "Chọn mức đánh giá.")
	}
	note, err := cleanText(note)
	if err != nil {
		return err
	}
	return s.repo.Rate(ctx, id, rating, note)
}

// Reopen: "Vẫn chưa xong, mở lại câu hỏi".
func (s *SupportService) Reopen(ctx context.Context, u *model.User, id int64) error {
	if _, _, err := s.thread(ctx, u, id); err != nil {
		return err
	}
	return s.repo.SetStatus(ctx, id, model.SupportOpen, nil)
}

func (s *SupportService) Hours(ctx context.Context) (SupportHoursView, error) {
	h, err := s.repo.Hours(ctx)
	return hoursView(h, s.now()), err
}

func (s *SupportService) SaveHours(ctx context.Context, h model.SupportHours) (SupportHoursView, error) {
	if !validHours(h) {
		return SupportHoursView{}, fail(ErrInvalidInput, "Giờ làm việc không hợp lệ: giờ mở phải trước giờ đóng và chọn ít nhất 1 ngày.")
	}
	if err := s.repo.SaveHours(ctx, h); err != nil {
		return SupportHoursView{}, err
	}
	return hoursView(h, s.now()), nil
}

// notify: báo lên máy người hỏi khi nhân viên trả lời (vị trí 5). Lỗi chỉ ghi log.
func (s *SupportService) notify(ctx context.Context, t *model.SupportThread, by *model.User, text string) {
	if s.push == nil {
		return
	}
	tokens, err := s.repo.PushTokens(ctx, t.UserID)
	if err != nil {
		log.Printf("chat hỗ trợ: tìm máy của người hỏi %d: %v", t.UserID, err)
		return
	}
	title := "Vua Thầu đã trả lời"
	if by.Role == model.RoleKetoan {
		title = "Kế toán đã trả lời"
	}
	if text == "" {
		text = "Đã gửi 1 ảnh."
	}
	for _, tok := range tokens {
		if err := s.push.Notify(ctx, tok, "support:"+itoa(t.ID), title, titleOf(text)); err != nil {
			log.Printf("chat hỗ trợ: báo câu hỏi %d: %v", t.ID, err)
		}
	}
}

// SetClock: đổi đồng hồ (test giờ làm việc).
func (s *SupportService) SetClock(now func() time.Time) { s.now = now }
