package service

import (
	"context"
	"errors"
	"fmt"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/imaging"
	"vuathau/backend/internal/repository"
)

// Hồ sơ thẩm định viên tự chụp (30/12/2026): thẩm định viên xem công trình CTV đã chụp (tháng trước), tới chụp ảnh
// (hoặc chọn ảnh có sẵn trong máy) rồi nộp. Nộp là ghi nhận: Đã duyệt, 0đ (không vào phiếu chi), không chạy AI, không
// kiểm giờ chụp / vị trí / tuổi ảnh. Chụp từ trang thẩm định công trình (app gửi appraised_house): gắn đúng công trình đó,
// ghi khoảng cách từ chỗ chụp tới công trình; chụp từ màn chụp chung: gắn hồ sơ CTV gần nhất theo vị trí ảnh.

// appraisedLookbackDays: tìm hồ sơ CTV cùng công trình trong chừng này ngày gần đây.
const appraisedLookbackDays = 120

// submitAppraiser: nộp hồ sơ thẩm định viên (cần ít nhất 1 ảnh).
func (s *houseService) submitAppraiser(ctx context.Context, u *model.User, h *model.House) (string, bool, error) {
	ps, err := s.photos.ListByHouse(ctx, h.ID)
	if err != nil {
		return "", false, err
	}
	if len(ps) == 0 {
		return "Chưa gửi được. Còn thiếu: ít nhất 1 ảnh.", false, nil
	}
	var lat, lng *float64
	for _, p := range ps {
		if p.Lat != nil && p.Lng != nil {
			lat, lng = p.Lat, p.Lng
			break
		}
	}
	of := h.AppraisedHouse
	if of == nil {
		if of, err = s.appraisedOf(ctx, h.ID, lat, lng); err != nil {
			return "", false, err
		}
	}
	away := ""
	if h.AppraisedHouse != nil && lat != nil && lng != nil {
		if t, err := s.houses.Get(ctx, *of); err == nil && t.Lat != nil && t.Lng != nil {
			away = fmt.Sprintf(", chụp cách công trình %.0f m", imaging.Meters(*lat, *lng, *t.Lat, *t.Lng))
		}
	}
	vs, err := s.photos.Videos(ctx, h.ID)
	if err != nil {
		return "", false, err
	}
	sentAt := s.now()
	if err := s.houses.SubmitDraft(ctx, h.ID, 0, lat, lng, "", s.drive != nil, repository.SigOf(ps, vs), &sentAt); err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound), errors.Is(err, repository.ErrNotEditable):
			return "", false, fail(ErrConflict, "Hồ sơ vừa đổi trạng thái, tải lại trang nhé.")
		case errors.Is(err, repository.ErrChanged):
			return "Ảnh hoặc video vừa thay đổi trong lúc gửi, bấm \"Gửi duyệt\" lại nhé.", false, nil
		}
		return "", false, err
	}
	if err := s.houses.FinishAppraiser(ctx, h.ID, of); err != nil {
		return "", false, err
	}
	note := fmt.Sprintf("Hồ sơ thẩm định: %d ảnh", len(ps))
	if of != nil {
		note += ", công trình của hồ sơ " + hsID(*of)
	}
	note += away
	s.note(ctx, u, ActSubmit, h.ID, note)
	s.assignProvince(ctx, h.ID)
	if s.drive != nil {
		go s.RunDriveSync()
	}
	return "Đã ghi nhận hồ sơ thẩm định.", true, nil
}

// appraisalTarget: công trình of thẩm định viên chọn (0 hoặc không phải thẩm định viên: nil); công trình phải nằm trong
// danh sách thẩm định viên xem được (như trang Thẩm định).
func (s *houseService) appraisalTarget(ctx context.Context, u *model.User, of int64) (*int64, error) {
	if of <= 0 || !u.Appraises() {
		return nil, nil
	}
	ok, err := s.houses.SaleCanSeeHouse(ctx, of, false)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fail(ErrNotFound, "Không tìm thấy công trình cần thẩm định.")
	}
	return &of, nil
}

// appraiserPhotos: ảnh các hồ sơ thẩm định đã nộp của công trình id (trang thẩm định công trình).
func (s *houseService) appraiserPhotos(ctx context.Context, id int64) ([]SalePhoto, error) {
	out := []SalePhoto{}
	ids, err := s.houses.AppraiserHousesOf(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, hid := range ids {
		ps, err := s.photos.ListByHouse(ctx, hid)
		if err != nil {
			return nil, err
		}
		for _, ph := range ps {
			out = append(out, SalePhoto{ID: ph.ID, Time: ph.ExifTime, Lat: ph.Lat, Lng: ph.Lng})
		}
	}
	return out, nil
}

// appraisedOf: hồ sơ CTV gần nhất (trong bán kính chặn trùng) quanh vị trí ảnh; nil: không có vị trí / không thấy.
func (s *houseService) appraisedOf(ctx context.Context, hid int64, lat, lng *float64) (*int64, error) {
	if lat == nil || lng == nil {
		return nil, nil
	}
	st, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	cands, err := s.houses.SiteCandidates(ctx, hid, s.now().AddDate(0, 0, -appraisedLookbackDays))
	if err != nil {
		return nil, err
	}
	var best *int64
	bestM := float64(st.DupRadiusM)
	for _, c := range cands {
		if c.Lat == nil || c.Lng == nil {
			continue
		}
		if m := imaging.Meters(*lat, *lng, *c.Lat, *c.Lng); m <= bestM {
			id := c.ID
			best, bestM = &id, m
		}
	}
	return best, nil
}
