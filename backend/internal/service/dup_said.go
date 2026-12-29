package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"vuathau/backend/internal/model"
)

// Kết luận so sánh hồ sơ nghi trùng (thiết kế "Bản duyệt hồ sơ" 26/12/2026, góp ý 28/12/2026: có lưu).
// Admin so ảnh 2 hồ sơ rồi bấm "Khác công trình" / "Cùng nhà, đợt mới": bỏ dòng cảnh báo trùng của hồ sơ (hàng chờ hết báo,
// duyệt được), ghi lịch sử kèm nguyên văn cảnh báo cũ để "So sánh lại" khôi phục. CTV gửi duyệt lại thì máy chủ kiểm trùng lại từ đầu.
// "Trùng, từ chối" không qua đây: là Từ chối thường.

const (
	ActDupSaid   = "Kết luận so sánh trùng"
	ActDupReopen = "So sánh lại hồ sơ nghi trùng"

	DupSaidOther = "khac" // khác công trình
	DupSaidRound = "dot"  // cùng nhà, đợt chụp mới
)

var dupSaidLabel = map[string]string{DupSaidOther: "Khác công trình", DupSaidRound: "Cùng nhà, đợt mới"}

// DupSaid: kết luận đang có hiệu lực (trang hồ sơ hiện dòng "Đã xác nhận ..." + So sánh lại).
type DupSaid struct {
	Said string    `json:"said"` // khac | dot
	Dup  string    `json:"dup"`  // cảnh báo cũ (có mã hồ sơ nghi trùng)
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

// lastDupSaid: kết luận gần nhất chưa bị So sánh lại / gửi duyệt lại; nil nếu hồ sơ đang có cảnh báo hay chưa kết luận.
func lastDupSaid(h *model.House, logs []model.Log) *DupSaid {
	if h.Dup != "" {
		return nil
	}
	var cur *DupSaid
	for _, l := range logs { // theo thời gian
		switch l.Action {
		case ActDupSaid:
			label, old, ok := strings.Cut(l.Note, ": ")
			if !ok {
				continue
			}
			said := ""
			for k, v := range dupSaidLabel {
				if v == label {
					said = k
				}
			}
			if said != "" {
				cur = &DupSaid{Said: said, Dup: old, By: l.UserName, At: l.At}
			}
		case ActDupReopen, ActSubmit:
			cur = nil
		}
	}
	return cur
}

// SetDupSaid: said khac | dot: kết luận; "": So sánh lại (khôi phục cảnh báo cũ).
func (s *houseService) SetDupSaid(ctx context.Context, by *model.User, id int64, said string) (string, error) {
	h, err := s.load(ctx, by, id)
	if err != nil {
		return "", err
	}
	if h.Status != model.StatusPending {
		return "", fail(ErrConflict, "Chỉ kết luận so sánh được hồ sơ đang chờ duyệt.")
	}
	if said == "" {
		logs, err := s.logs.ForHouse(ctx, id, nil)
		if err != nil {
			return "", err
		}
		last := lastDupSaid(h, logs)
		if last == nil {
			return "", fail(ErrConflict, "Hồ sơ không có kết luận so sánh nào để mở lại, tải lại trang nhé.")
		}
		if err := s.houses.SetDup(ctx, id, last.Dup); err != nil {
			return "", err
		}
		s.note(ctx, by, ActDupReopen, id, "trước đó: "+dupSaidLabel[last.Said])
		return "Đã mở lại cảnh báo nghi trùng.", nil
	}
	label, ok := dupSaidLabel[said]
	if !ok {
		return "", fail(ErrInvalidInput, "Kết luận không hợp lệ.")
	}
	if !strings.Contains(h.Dup, "HS-") {
		return "", fail(ErrConflict, "Hồ sơ không còn cảnh báo nghi trùng, tải lại trang nhé.")
	}
	if err := s.houses.SetDup(ctx, id, ""); err != nil {
		return "", err
	}
	s.note(ctx, by, ActDupSaid, id, label+": "+h.Dup)
	return fmt.Sprintf("Đã lưu: %s.", strings.ToLower(label[:1])+label[1:]), nil
}
