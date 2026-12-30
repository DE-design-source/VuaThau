package service

import (
	"context"
	"fmt"
	"time"

	"vuathau/backend/internal/model"
)

// Bảng tách cách tính tiền 1 hồ sơ (slide Mai 19/12/2026 mục 5): bấm số tiền ở trang CTV / hồ sơ để thấy vì sao hồ sơ
// được 35k / 45k / 60k. Các dòng lấy đúng quy tắc tính tiền (Settings.AmountFor, WithVideo) theo bảng giá hồ sơ đã lưu
// lúc gửi duyệt; tiền admin sửa tay, thưởng / trừ gắn với hồ sơ hiện thành dòng riêng.

// PriceLine: 1 dòng của bảng tách.
type PriceLine struct {
	Label  string `json:"label"`
	Amount int64  `json:"amount"`
	Group  string `json:"group"` // base | more | adjust (thưởng / trừ)
}

// HousePrice: tiền hồ sơ (Amount, như cột Tiền) + thưởng / trừ gắn hồ sơ = Total.
type HousePrice struct {
	ID       int64       `json:"id"`
	Lines    []PriceLine `json:"lines"`
	Amount   int64       `json:"amount"`
	Adjust   int64       `json:"adjust"`
	Total    int64       `json:"total"`
	PricedAt *time.Time  `json:"priced_at"` // bảng giá lấy lúc gửi duyệt (nil: chưa gửi, giá hiện tại)
}

func (s *houseService) Price(ctx context.Context, by *model.User, id int64) (*HousePrice, error) {
	h, err := s.load(ctx, by, id)
	if err != nil {
		return nil, err
	}
	st, err := s.priceSettings(ctx, h)
	if err != nil {
		return nil, err
	}
	ps, err := s.photos.ListByHouse(ctx, h.ID)
	if err != nil {
		return nil, err
	}
	vs, err := s.photos.Videos(ctx, h.ID)
	if err != nil {
		return nil, err
	}
	valid := fillFor(h, ps, s.now())
	p := &HousePrice{ID: h.ID, Lines: []PriceLine{}}
	if !model.Editable(h.Status) {
		p.PricedAt = h.AgeRef()
	}
	base := st.Amount(valid)
	switch {
	case valid < st.MinPhotos:
		p.Lines = append(p.Lines, PriceLine{Label: fmt.Sprintf("Chưa đủ %d ảnh đạt (%d ảnh)", st.MinPhotos, valid), Amount: 0, Group: "base"})
	case valid == st.MinPhotos:
		p.Lines = append(p.Lines, PriceLine{Label: fmt.Sprintf("Đủ %d ảnh đạt", st.MinPhotos), Amount: base, Group: "base"})
	default:
		p.Lines = append(p.Lines, PriceLine{Label: fmt.Sprintf("Từ %d ảnh đạt (%d ảnh)", st.MinPhotos+1, valid), Amount: base, Group: "base"})
	}
	calc := st.AmountFor(valid, h.EffScope())
	if calc != base {
		p.Lines = append(p.Lines, PriceLine{Label: fmt.Sprintf("Chỉ chụp bên ngoài: tối đa %s", Money(st.PriceOut)), Amount: calc - base, Group: "more"})
	}
	// bỏ thưởng video (30/12/2026); hồ sơ đã duyệt / đã thanh toán có video giữ tiền cũ (chỉ trừ hồ sơ chờ duyệt):
	// vẫn ghi dòng thưởng như lúc duyệt, không báo chênh lệch
	if (h.Status == model.StatusApproved || h.Status == model.StatusPaid) && calc > 0 && len(vs) > 0 && h.Amount == calc+st.VideoBonus {
		p.Lines = append(p.Lines, PriceLine{Label: "Có video công trình", Amount: st.VideoBonus, Group: "more"})
		calc += st.VideoBonus
	}
	p.Amount = h.Amount
	if h.Status == model.StatusRejected {
		p.Amount = 0 // từ chối: không trả
	}
	if !model.Editable(h.Status) && p.Amount != calc {
		label := "Chênh lệch so với lúc tính"
		if hand, err := s.handPriced(ctx, h.ID); err == nil && hand {
			label = "Admin sửa tay"
		}
		if h.Status == model.StatusRejected {
			label = "Từ chối: không trả"
		}
		p.Lines = append(p.Lines, PriceLine{Label: label, Amount: p.Amount - calc, Group: "more"})
	} else if model.Editable(h.Status) {
		p.Amount = calc // nháp / trả lại: tiền dự kiến nếu gửi lúc này
	}
	adjs, err := s.payments.HouseAdjustments(ctx, h.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range adjs {
		p.Adjust += a.Amount
	}
	p.Lines = append(p.Lines, PriceLine{Label: "Khoản cộng / khấu trừ", Amount: p.Adjust, Group: "adjust"})
	p.Total = p.Amount + p.Adjust
	return p, nil
}
