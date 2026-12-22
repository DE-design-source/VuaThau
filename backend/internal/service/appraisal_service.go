package service

import (
	"context"
	"errors"
	"log"
	"math"
	"slices"
	"strings"

	"vuathau/backend/internal/integration/ai"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// Thẩm định công trình (15/12/2026): thẩm định viên xem và lưu phiếu của mình cho từng hồ sơ.

const maxAppraisalNote = 2000

type AppraisalService struct {
	repo repository.AppraisalRepository
	tr   ai.Transcriber
}

func NewAppraisalService(repo repository.AppraisalRepository) *AppraisalService {
	return &AppraisalService{repo: repo}
}

// AppraisalView: phiếu kèm danh sách tiêu chí để giao diện dựng bảng chấm.
type AppraisalView struct {
	Criteria []model.Criterion `json:"criteria"`
	MaxStars int               `json:"max_stars"`
	NA       []string          `json:"na"` // key tiêu chí không áp dụng cho hồ sơ này (model.AppraisalNA)
	*model.Appraisal
}

type AppraisalInput struct {
	Scores map[string]int `json:"scores"` // key tiêu chí -> 0..4 (0: bỏ chấm)
	Note   string         `json:"note"`
}

// canAppraise: thẩm định viên, CTV được bật quyền thẩm định, và admin (góp ý 17/12/2026: admin chấm ở trang công trình).
func canAppraise(u *model.User) bool { return u.Appraises() || u.Role == model.RoleAdmin }

func appraisalView(a *model.Appraisal, na []string) *AppraisalView {
	return &AppraisalView{Criteria: model.AppraisalCriteria, MaxStars: model.AppraisalMaxStars, NA: na, Appraisal: a}
}

// na: tiêu chí không áp dụng cho hồ sơ hid theo loại chụp.
func (s *AppraisalService) na(ctx context.Context, hid int64) ([]string, error) {
	scope, err := s.repo.Scope(ctx, hid)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fail(ErrNotFound, "Không tìm thấy hồ sơ.")
	}
	if err != nil {
		return nil, err
	}
	return model.AppraisalNA(scope), nil
}

// visible: thẩm định viên chỉ chấm hồ sơ chờ duyệt, trả lại, đã duyệt, đã chi (như app, bản đồ); admin chấm mọi hồ sơ.
func (s *AppraisalService) visible(ctx context.Context, u *model.User, hid int64) error {
	if u.Role == model.RoleAdmin {
		return nil
	}
	ok, err := s.repo.Visible(ctx, hid)
	if err != nil {
		return err
	}
	if !ok {
		return fail(ErrNotFound, "Không tìm thấy hồ sơ.")
	}
	return nil
}

func (s *AppraisalService) Get(ctx context.Context, u *model.User, hid int64) (*AppraisalView, error) {
	if !canAppraise(u) { // CTV chưa được bật quyền thẩm định
		return nil, ErrForbidden
	}
	if err := s.visible(ctx, u, hid); err != nil {
		return nil, err
	}
	a, err := s.repo.Get(ctx, hid, u.ID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fail(ErrNotFound, "Không tìm thấy hồ sơ.")
	}
	if err != nil {
		return nil, err
	}
	na, err := s.na(ctx, hid)
	if err != nil {
		return nil, err
	}
	return appraisalView(a, na), nil
}

func (s *AppraisalService) Save(ctx context.Context, u *model.User, hid int64, in AppraisalInput) (*AppraisalView, string, error) {
	if !canAppraise(u) {
		return nil, "", ErrForbidden
	}
	if err := s.visible(ctx, u, hid); err != nil {
		return nil, "", err
	}
	na, err := s.na(ctx, hid)
	if err != nil {
		return nil, "", err
	}
	scores := map[string]int{}
	for k, v := range in.Scores {
		known := slices.ContainsFunc(model.AppraisalCriteria, func(c model.Criterion) bool { return c.Key == k })
		if !known || v < 0 || v > model.AppraisalMaxStars {
			return nil, "", fail(ErrInvalidInput, "Mỗi tiêu chí chấm từ 1 đến %d sao.", model.AppraisalMaxStars)
		}
		if v > 0 && !slices.Contains(na, k) { // tiêu chí không áp dụng: bỏ qua
			scores[k] = v
		}
	}
	note := truncate(strings.ToValidUTF8(in.Note, ""), maxAppraisalNote)
	if len(scores) == 0 && note == "" {
		return nil, "", fail(ErrInvalidInput, "Chấm sao ít nhất 1 tiêu chí hoặc ghi chú rồi lưu nhé.")
	}
	a := &model.Appraisal{HouseID: hid, UserID: u.ID, Scores: scores, Note: note}
	if err := s.repo.Save(ctx, a); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, "", fail(ErrNotFound, "Không tìm thấy hồ sơ.")
		}
		return nil, "", err
	}
	return appraisalView(a, na), "Đã lưu thẩm định.", nil
}

// AppraisalSummary: điểm thẩm định của 1 hồ sơ cho admin, sale (phân quyền v0.5: sale xem điểm để giới thiệu nhà thầu
// cho chủ nhà; kế toán, người kiểm duyệt, nhà thầu không xem). Total: tổng sao trung bình các phiếu (0 khi chưa có phiếu).
type AppraisalSummary struct {
	Criteria []model.Criterion   `json:"criteria"`
	MaxStars int                 `json:"max_stars"`
	Rows     []model.AppraisalBy `json:"rows"`
	Total    float64             `json:"total"`
	MaxTotal int                 `json:"max_total"`
	NA       []string            `json:"na"`
}

func (s *AppraisalService) Summary(ctx context.Context, u *model.User, hid int64) (*AppraisalSummary, error) {
	if u.Role != model.RoleAdmin && u.Role != model.RoleSale {
		return nil, ErrForbidden
	}
	rows, err := s.repo.ForHouse(ctx, hid, u.Role == model.RoleSale)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fail(ErrNotFound, "Không tìm thấy hồ sơ.")
	}
	if err != nil {
		return nil, err
	}
	na, err := s.na(ctx, hid)
	if err != nil {
		return nil, err
	}
	res := &AppraisalSummary{Criteria: model.AppraisalCriteria, MaxStars: model.AppraisalMaxStars, Rows: rows, NA: na,
		MaxTotal: (len(model.AppraisalCriteria) - len(na)) * model.AppraisalMaxStars}
	n := 0
	for _, a := range rows {
		if len(a.Scores) == 0 {
			continue
		}
		sum := 0
		for k, v := range a.Scores {
			if !slices.Contains(na, k) { // phiếu chấm trước khi đổi loại chụp: không tính tiêu chí không áp dụng
				sum += v
			}
		}
		res.Total += float64(sum)
		n++
	}
	if n > 0 {
		res.Total = math.Round(res.Total/float64(n)*10) / 10
	}
	return res, nil
}

// Ghi chú thẩm định đọc bằng giọng (góp ý 16/12/2026): web ghi âm, máy chủ gửi AI chép lời, người dùng xem rồi bấm OK
// mới điền vào ô ghi chú. Không lưu đoạn ghi âm.

// MaxNoteAudio: đoạn ghi âm tối đa (khoảng vài phút giọng nói nén opus).
const MaxNoteAudio = 8 << 20

// WithTranscriber: bật chép lời ghi âm; nil: tắt (chưa có khoá Gemini).
func (s *AppraisalService) WithTranscriber(t ai.Transcriber) *AppraisalService {
	s.tr = t
	return s
}

// Transcribe: chép lời 1 đoạn ghi âm ghi chú thẩm định. mime: loại tệp trình duyệt ghi (audio/webm, audio/ogg, audio/mp4...).
func (s *AppraisalService) Transcribe(ctx context.Context, u *model.User, audio []byte, mime string) (string, error) {
	if !canAppraise(u) {
		return "", ErrForbidden
	}
	if s.tr == nil {
		return "", fail(ErrUnavailable, "Chưa bật AI chép lời ghi âm.")
	}
	mime = strings.ToLower(strings.TrimSpace(strings.SplitN(mime, ";", 2)[0]))
	if !strings.HasPrefix(mime, "audio/") {
		return "", fail(ErrInvalidInput, "Tệp gửi lên không phải ghi âm.")
	}
	if len(audio) == 0 {
		return "", fail(ErrInvalidInput, "Chưa có ghi âm.")
	}
	if len(audio) > MaxNoteAudio {
		return "", fail(ErrInvalidInput, "Ghi âm quá dài, ghi ngắn hơn rồi thử lại.")
	}
	text, err := s.tr.Transcribe(ctx, audio, mime)
	if err != nil {
		log.Printf("chép lời ghi âm: %v", err)
		return "", fail(ErrUnavailable, "AI chưa chép lời được, thử lại sau ít giây.")
	}
	return truncate(strings.ToValidUTF8(text, ""), maxAppraisalNote), nil
}
