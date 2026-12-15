package service

import (
	"context"
	"fmt"

	"vuathau/backend/internal/model"
)

// AI đọc ảnh vừa thêm vào hồ sơ đã tính tiền, và dọn hồ sơ kẹt "AI đang đọc".

// ActAIRead: AI đọc xong ảnh vừa thêm, số ảnh đạt đổi nên tiền đổi.
const ActAIRead = "AI đọc ảnh vừa thêm"

// photoIDs: mã các ảnh đang có của hồ sơ.
func (s *houseService) photoIDs(ctx context.Context, hid int64) (map[int64]bool, error) {
	ps, err := s.photos.ListByHouse(ctx, hid)
	out := make(map[int64]bool, len(ps))
	for _, p := range ps {
		out[p.ID] = true
	}
	return out, err
}

// startAIAdded: AI đọc sau khi thêm ảnh (before: ảnh có từ trước). Nháp / trả lại nộp qua app: đọc như lúc nộp (tiền
// tính lúc gửi). Hồ sơ đã gửi hoặc Messenger: chỉ đọc ảnh vừa thêm; ảnh Messenger lấy giờ gửi tin làm giờ chụp, AI đọc
// giờ in trên ảnh sẽ thành "lệch giờ" và đang đạt hoá không đạt.
func (s *houseService) startAIAdded(ctx context.Context, h *model.House, before map[int64]bool) {
	if model.Editable(h.Status) && h.Source != "inbox" {
		s.startAI(h.ID, nil)
		return
	}
	now, err := s.photoIDs(ctx, h.ID)
	if err != nil {
		return
	}
	only := []int64{}
	for id := range now {
		if !before[id] {
			only = append(only, id)
		}
	}
	if len(only) > 0 {
		s.startAI(h.ID, only)
	}
}

// partState: ai_state sau khi chỉ đọc ảnh vừa thêm. Messenger để trống: cả hồ sơ không qua AI, web không ghi "AI đã kiểm tra".
func partState(h *model.House, ok bool) string {
	switch {
	case h.Source == "inbox":
		return ""
	case ok:
		return model.AIDone
	}
	return model.AIFailed
}

// autoPrice: tiền tự tính của hồ sơ lúc này (ảnh đạt, loại chụp, video, giá lúc gửi duyệt).
func (s *houseService) autoPrice(ctx context.Context, h *model.House) (int64, error) {
	st, err := s.priceSettings(ctx, h)
	if err != nil {
		return 0, err
	}
	ps, err := s.photos.ListByHouse(ctx, h.ID)
	if err != nil {
		return 0, err
	}
	return s.priceOf(ctx, st, h.ID, fillFor(h, ps, s.now()), h.EffScope())
}

// handPriced: tiền hồ sơ đang là số admin sửa tay (chưa có lần gửi duyệt / chọn loại chụp / tách nào sau đó).
func (s *houseService) handPriced(ctx context.Context, hid int64) (bool, error) {
	logs, err := s.logs.ForHouse(ctx, hid, nil)
	if err != nil {
		return false, err
	}
	for i := len(logs) - 1; i >= 0; i-- {
		switch logs[i].Action {
		case ActAmount:
			return !isAutoAmount(logs[i].Note), nil
		case ActSubmit, ActScope, ActSplit:
			return false, nil
		}
	}
	return false, nil
}

// applyPart: ghi kết quả AI đọc ảnh vừa thêm (write ghi từng ảnh) rồi tính lại tiền nếu tiền chưa sửa tay.
func (s *houseService) applyPart(ctx context.Context, hid int64, got model.HouseFields, ok, inside bool, write func() error) error {
	h, err := s.houses.Get(ctx, hid)
	if err != nil {
		return err
	}
	priced := h.Status == model.StatusPending || h.Status == model.StatusApproved
	var old int64
	if priced {
		if old, err = s.autoPrice(ctx, h); err != nil {
			return err
		}
	}
	if err := write(); err != nil {
		return err
	}
	if err := s.houses.ApplyAIPart(ctx, hid, got, partState(h, ok)); err != nil {
		return err
	}
	if inside && h.ScopeAI == model.ScopeOut { // ảnh mới chụp bên trong: gợi ý lại; không bao giờ hạ theo riêng ảnh mới
		if err := s.houses.SetScopeAI(ctx, hid, model.ScopeBoth); err != nil {
			return err
		}
		h.ScopeAI = model.ScopeBoth
	}
	if !priced || h.Amount != old {
		return nil
	}
	now, err := s.autoPrice(ctx, h)
	if err != nil || now == old {
		return err
	}
	set, err := s.houses.RepriceIf(ctx, hid, old, now)
	if err == nil && set {
		s.note(ctx, &model.User{}, ActAIRead, hid, fmt.Sprintf("tiền %s → %s", Money(old), Money(now)))
	}
	return err
}

func (s *houseService) ResumeAI(ctx context.Context) error {
	hs, err := s.houses.AIReading(ctx)
	if err != nil {
		return err
	}
	for i := range hs {
		h := &hs[i]
		if s.ai.Enabled() && h.Source != "inbox" {
			if model.Editable(h.Status) {
				s.startAI(h.ID, nil)
				continue
			}
			ps, err := s.photos.ListByHouse(ctx, h.ID)
			if err != nil {
				return err
			}
			only := []int64{}
			for _, p := range ps {
				if p.IsSite == nil { // AI chưa đọc
					only = append(only, p.ID)
				}
			}
			s.startAI(h.ID, only)
			continue
		}
		// AI tắt, hoặc Messenger (không biết ảnh nào vừa thêm, không đọc lại ảnh cũ): chỉ bỏ trạng thái đang đọc
		if err := s.houses.ApplyAIPart(ctx, h.ID, model.HouseFields{}, partState(h, false)); err != nil {
			return err
		}
	}
	return nil
}

// repriceNow: tính lại tiền hồ sơ Messenger đang chờ duyệt theo bản đọc mới (đồng bộ tải ảnh lâu, admin / kế toán có thể
// vừa duyệt, chi, đổi loại chụp). Hồ sơ không còn chờ duyệt hoặc tiền đang sửa tay: giữ nguyên. Trả tiền trước, sau.
func (s *houseService) repriceNow(ctx context.Context, hid int64) (old, now int64, err error) {
	h, err := s.houses.Get(ctx, hid)
	if err != nil {
		return 0, 0, err
	}
	if h.Status != model.StatusPending {
		return h.Amount, h.Amount, nil
	}
	if now, err = s.autoPrice(ctx, h); err != nil || now == h.Amount {
		return h.Amount, h.Amount, err
	}
	if hand, err := s.handPriced(ctx, hid); err != nil || hand {
		return h.Amount, h.Amount, err
	}
	set, err := s.houses.RepriceIf(ctx, hid, h.Amount, now)
	if err != nil || !set {
		return h.Amount, h.Amount, err
	}
	return h.Amount, now, nil
}
