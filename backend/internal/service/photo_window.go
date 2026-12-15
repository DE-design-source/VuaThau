package service

import (
	"context"
	"fmt"
	"time"

	"vuathau/backend/internal/model"
)

// Sửa ảnh sau khi gửi (góp ý 15/12/2026): CTV bấm Gửi duyệt xong còn model.EditAfterSubmit (1 tiếng) để thêm / xoá
// ảnh, video, khi hồ sơ vẫn chờ duyệt. Thêm ảnh vẫn qua đủ kiểm tra như lúc soạn (trùng ảnh, chụp lại cùng khung,
// ảnh admin đã xoá, tối đa ảnh / video); AI đọc ảnh vừa thêm. Tiền tính lại ngay (trừ khi tiền đang sửa tay), ghi lịch
// sử để admin thấy. Thông tin công trình (địa chỉ, nhà thầu...) vẫn khoá như trước.

// ActEditSent: CTV thêm / xoá ảnh, video trong hạn sửa sau khi gửi.
const ActEditSent = "CTV sửa ảnh sau khi gửi"

// editWindowText: "1 tiếng" (theo model.EditAfterSubmit).
func editWindowText() string {
	if m := int(model.EditAfterSubmit / time.Minute); m%60 != 0 {
		return fmt.Sprintf("%d phút", m)
	}
	return fmt.Sprintf("%d tiếng", int(model.EditAfterSubmit/time.Hour))
}

// mediaGate: CTV u thêm / xoá ảnh, video hồ sơ h được không. sent = true: hồ sơ đã gửi, đang trong hạn sửa.
// locked: câu báo cũ khi hồ sơ không sửa được (vd "Hồ sơ đang được duyệt, không thêm ảnh được.").
func (s *houseService) mediaGate(u *model.User, h *model.House, locked string) (sent bool, err error) {
	if u.Role != model.RoleCTV {
		return false, fail(ErrForbidden, "%s", locked)
	}
	if model.Editable(h.Status) {
		return false, nil
	}
	if model.MediaEditable(h.Status, h.SentAt, s.now()) {
		return true, nil
	}
	return false, s.lockedErr(h, locked)
}

// lockedErr: hết hạn sửa sau khi gửi thì báo rõ, còn lại giữ câu báo cũ.
func (s *houseService) lockedErr(h *model.House, locked string) error {
	if model.MediaEditUntil(h.Status, h.SentAt) != nil {
		return fail(ErrForbidden, "Hồ sơ đã gửi quá %s, không sửa ảnh được nữa.", editWindowText())
	}
	return fail(ErrForbidden, "%s", locked)
}

// editUntil: hạn sửa ảnh còn mở lúc này (nil: không có / đã hết).
func (s *houseService) editUntil(h *model.House) *time.Time {
	until := model.MediaEditUntil(h.Status, h.SentAt)
	if until == nil || !s.now().Before(*until) {
		return nil
	}
	return until
}

// afterSentEdit: sau khi CTV sửa ảnh / video hồ sơ đã gửi: tính lại tiền nếu tiền chưa sửa tay (tiền đang lưu = old,
// tiền tự tính bằng autoPrice trước khi sửa), ghi lịch sử what (vd "Thêm 2 ảnh"). Trả đoạn báo tiền (", tiền A → B" / "").
func (s *houseService) afterSentEdit(ctx context.Context, u *model.User, h *model.House, old int64, what string) string {
	money := ""
	if h.Amount == old {
		if now, err := s.autoPrice(ctx, h); err == nil && now != old {
			if set, err := s.houses.RepriceIf(ctx, h.ID, old, now); err == nil && set {
				money = fmt.Sprintf(", tiền %s → %s", Money(old), Money(now))
			}
		}
	}
	s.note(ctx, u, ActEditSent, h.ID, truncate(what+money, 500))
	return money
}
