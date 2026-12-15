package service

import (
	"context"
	"errors"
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
