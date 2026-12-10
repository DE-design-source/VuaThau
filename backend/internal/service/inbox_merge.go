package service

import (
	"context"
	"fmt"
	"log"
	"math"
	"time"

	"vuathau/backend/internal/model"
)

// Gộp ảnh lẻ vào hồ sơ chatbot đã ghi (10/12/2026): CTV gửi 1 công trình làm nhiều đợt, chatbot chỉ ghi ảnh của lượt
// xác nhận, ảnh các đợt khác thành hồ sơ "Chờ phân loại". Trước đây không gộp (19/11/2026 từng gộp nhầm công trình
// khác), nay chỉ gộp khi chắc: cùng CTV, gửi cách lúc chatbot ghi hồ sơ không quá looseMergeWindow, toạ độ in trên ảnh
// cách hồ sơ không quá looseSplitM, hồ sơ còn chờ duyệt. Ảnh không đọc được toạ độ: không gộp.
const looseMergeWindow = 2 * time.Hour

// mergeLoose: gộp ảnh 1 công trình của đợt ảnh lẻ vào hồ sơ chatbot gần nhất thoả điều kiện. merged = false: không có
// hồ sơ nào thoả, người gọi tạo hồ sơ chờ phân loại như cũ.
func (s *houseService) mergeLoose(ctx context.Context, ctv *model.User, shots []looseShot) (merged bool, err error) {
	var lat, lng *float64
	for _, sh := range shots {
		if sh.lat != nil {
			lat, lng = sh.lat, sh.lng
			break
		}
	}
	if lat == nil {
		return false, nil
	}
	first, last := shots[0].sent, shots[len(shots)-1].sent
	cands, err := s.houses.InboxNear(ctx, ctv.ID, first.Add(-looseMergeWindow), last.Add(looseMergeWindow))
	if err != nil {
		return false, err
	}
	xid, best := int64(0), math.MaxFloat64
	for _, c := range cands {
		if d := distM(*lat, *lng, c.Lat, c.Lng); d <= looseSplitM && d < best {
			xid, best = c.ID, d
		}
	}
	if xid == 0 {
		return false, nil
	}
	h, err := s.houses.Get(ctx, xid)
	if err != nil {
		return false, err
	}
	files, metas, keys := []Upload{}, []Meta{}, []string{}
	for _, sh := range shots {
		if len(files) >= model.MaxPhotos {
			break
		}
		files = append(files, Upload{Name: fmt.Sprintf("Ảnh %d", len(files)+1), Data: sh.data})
		metas = append(metas, Meta{T: sh.sent.In(VN).Format("2006-01-02 15:04"), Lat: sh.lat, Lng: sh.lng})
		keys = append(keys, sh.key)
	}
	ok, _, err := s.takeFiles(ctx, xid, files, metas, saveDirect)
	if err != nil {
		return false, err
	}
	if err := s.inbox.state.MarkMedia(ctx, keys, xid); err != nil {
		return false, err
	}
	if ok == 0 {
		return true, nil // ảnh đã có trong hồ sơ / hồ sơ khác
	}
	s.note(ctx, &model.User{}, ActInbox, xid, truncate(fmt.Sprintf("Gộp %d ảnh Messenger gửi lúc %s (chatbot không ghi vào hồ sơ): cùng CTV, cách %.0f m",
		ok, first.In(VN).Format("15:04 02/01"), best), MaxReasonLen))
	log.Printf("Messenger: gộp %d ảnh lẻ vào hồ sơ #%d (cách %.0f m)", ok, xid, best)
	return true, s.repriceInbox(ctx, h, ok)
}
