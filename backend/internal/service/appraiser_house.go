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
// kiểm giờ chụp / vị trí / tuổi ảnh; gắn với hồ sơ CTV gần nhất cùng công trình.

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
	of, err := s.appraisedOf(ctx, h.ID, lat, lng)
	if err != nil {
		return "", false, err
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
	s.note(ctx, u, ActSubmit, h.ID, note)
	s.assignProvince(ctx, h.ID)
	if s.drive != nil {
		go s.RunDriveSync()
	}
	return "Đã ghi nhận hồ sơ thẩm định.", true, nil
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
