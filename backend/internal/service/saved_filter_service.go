package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// Bộ lọc đã lưu (góp ý sale 12/2026): admin, kế toán, sale lưu bộ lọc hay dùng của 1 trang (vd bản đồ: tỉnh + phường +
// loại công trình...) để bấm lại 1 lần. Admin chia sẻ được cho mọi người.

const (
	SavedFilterNameMax  = 60
	SavedFilterQueryMax = 2000
	SavedFilterPageMax  = 40
	SavedFilterPerPage  = 50 // số bộ lọc tối đa của 1 người ở 1 trang
)

type SavedFilterService struct {
	repo repository.SavedFilterRepository
}

func NewSavedFilterService(repo repository.SavedFilterRepository) *SavedFilterService {
	return &SavedFilterService{repo: repo}
}

// SavedFilterInput: POST /saved-filters.
type SavedFilterInput struct {
	Page   string `json:"page"`
	Name   string `json:"name"`
	Query  string `json:"query"`
	Shared bool   `json:"shared"`
}

// SavedFilterList: GET /saved-filters?page=.
type SavedFilterList struct {
	Rows []repository.SavedFilter `json:"rows"`
}

func cleanPage(page string) (string, error) {
	page = strings.TrimSpace(page)
	if page == "" || utf8.RuneCountInString(page) > SavedFilterPageMax {
		return "", fail(ErrInvalidInput, "Thiếu hoặc sai tên trang (page).")
	}
	return page, nil
}

func (s *SavedFilterService) List(ctx context.Context, u *model.User, page string) (*SavedFilterList, error) {
	page, err := cleanPage(page)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.List(ctx, u.ID, page)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].Mine = rows[i].UserID == u.ID
	}
	return &SavedFilterList{Rows: rows}, nil
}

func (s *SavedFilterService) Create(ctx context.Context, u *model.User, in SavedFilterInput) (*repository.SavedFilter, error) {
	page, err := cleanPage(in.Page)
	if err != nil {
		return nil, err
	}
	name := strings.Join(strings.Fields(in.Name), " ")
	if n := utf8.RuneCountInString(name); n < 1 || n > SavedFilterNameMax {
		return nil, fail(ErrInvalidInput, "Tên bộ lọc từ 1 đến %d ký tự.", SavedFilterNameMax)
	}
	if utf8.RuneCountInString(in.Query) > SavedFilterQueryMax || !utf8.ValidString(in.Query) {
		return nil, fail(ErrInvalidInput, "Bộ lọc quá dài (tối đa %d ký tự).", SavedFilterQueryMax)
	}
	if in.Shared && u.Role != model.RoleAdmin {
		return nil, fail(ErrForbidden, "Chỉ admin chia sẻ được bộ lọc cho mọi người.")
	}
	n, err := s.repo.CountOwn(ctx, u.ID, page)
	if err != nil {
		return nil, err
	}
	if n >= SavedFilterPerPage {
		return nil, fail(ErrInvalidInput, "Đã lưu %d bộ lọc ở trang này. Xoá bớt rồi lưu tiếp.", SavedFilterPerPage)
	}
	f, err := s.repo.Create(ctx, repository.SavedFilter{UserID: u.ID, Page: page, Name: name, Query: in.Query, Shared: in.Shared})
	if err != nil {
		return nil, err
	}
	f.Mine = true
	return f, nil
}

// Delete: xoá bộ lọc của mình; admin xoá được cả bộ lọc chia sẻ của người khác.
func (s *SavedFilterService) Delete(ctx context.Context, u *model.User, id int64) (string, error) {
	f, err := s.repo.Get(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return "", fail(ErrNotFound, "Không tìm thấy bộ lọc.")
	}
	if err != nil {
		return "", err
	}
	if f.UserID != u.ID {
		if !f.Shared {
			return "", fail(ErrNotFound, "Không tìm thấy bộ lọc.") // bộ lọc riêng của người khác: không cho biết là có
		}
		if u.Role != model.RoleAdmin {
			return "", fail(ErrForbidden, "Chỉ admin xoá được bộ lọc chia sẻ của người khác.")
		}
	}
	if err := s.repo.Delete(ctx, id); err != nil && !errors.Is(err, repository.ErrNotFound) {
		return "", err
	}
	return "Đã xoá bộ lọc.", nil
}
