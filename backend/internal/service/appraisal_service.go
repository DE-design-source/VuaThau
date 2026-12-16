package service

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// Thẩm định công trình (15/12/2026): thẩm định viên xem và lưu phiếu của mình cho từng hồ sơ.

const maxAppraisalNote = 2000

type AppraisalService struct {
	repo repository.AppraisalRepository
}

func NewAppraisalService(repo repository.AppraisalRepository) *AppraisalService {
	return &AppraisalService{repo: repo}
}

// AppraisalView: phiếu kèm danh sách tiêu chí để giao diện dựng bảng chấm.
type AppraisalView struct {
	Criteria []model.Criterion `json:"criteria"`
	MaxStars int               `json:"max_stars"`
	*model.Appraisal
}

type AppraisalInput struct {
	Scores map[string]int `json:"scores"` // key tiêu chí -> 0..4 (0: bỏ chấm)
	Note   string         `json:"note"`
}

func appraisalView(a *model.Appraisal) *AppraisalView {
	return &AppraisalView{Criteria: model.AppraisalCriteria, MaxStars: model.AppraisalMaxStars, Appraisal: a}
}

func (s *AppraisalService) Get(ctx context.Context, u *model.User, hid int64) (*AppraisalView, error) {
	if !u.Appraises() { // CTV chưa được bật quyền thẩm định
		return nil, ErrForbidden
	}
	a, err := s.repo.Get(ctx, hid, u.ID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fail(ErrNotFound, "Không tìm thấy hồ sơ.")
	}
	if err != nil {
		return nil, err
	}
	return appraisalView(a), nil
}

func (s *AppraisalService) Save(ctx context.Context, u *model.User, hid int64, in AppraisalInput) (*AppraisalView, string, error) {
	if !u.Appraises() {
		return nil, "", ErrForbidden
	}
	scores := map[string]int{}
	for k, v := range in.Scores {
		known := slices.ContainsFunc(model.AppraisalCriteria, func(c model.Criterion) bool { return c.Key == k })
		if !known || v < 0 || v > model.AppraisalMaxStars {
			return nil, "", fail(ErrInvalidInput, "Mỗi tiêu chí chấm từ 1 đến %d sao.", model.AppraisalMaxStars)
		}
		if v > 0 {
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
	return appraisalView(a), "Đã lưu thẩm định.", nil
}

// AppraisalSummary: điểm thẩm định của 1 hồ sơ cho admin, sale (phân quyền v0.5: sale xem điểm để giới thiệu nhà thầu
// cho chủ nhà; kế toán, người kiểm duyệt, nhà thầu không xem). Total: tổng sao trung bình các phiếu (0 khi chưa có phiếu).
type AppraisalSummary struct {
	Criteria []model.Criterion   `json:"criteria"`
	MaxStars int                 `json:"max_stars"`
	Rows     []model.AppraisalBy `json:"rows"`
	Total    float64             `json:"total"`
	MaxTotal int                 `json:"max_total"`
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
	res := &AppraisalSummary{Criteria: model.AppraisalCriteria, MaxStars: model.AppraisalMaxStars, Rows: rows,
		MaxTotal: len(model.AppraisalCriteria) * model.AppraisalMaxStars}
	n := 0
	for _, a := range rows {
		if len(a.Scores) == 0 {
			continue
		}
		sum := 0
		for _, v := range a.Scores {
			sum += v
		}
		res.Total += float64(sum)
		n++
	}
	if n > 0 {
		res.Total = math.Round(res.Total/float64(n)*10) / 10
	}
	return res, nil
}
