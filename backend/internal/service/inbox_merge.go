package service

import (
	"context"
	"fmt"
	"log"
	"math"
	"time"

	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/model"
)

// Gộp ảnh lẻ vào hồ sơ chatbot đã ghi (10/12/2026): CTV gửi 1 công trình làm nhiều đợt, chatbot chỉ ghi ảnh của lượt
// xác nhận, ảnh các đợt khác thành hồ sơ "Chờ phân loại". Trước đây không gộp (19/11/2026 từng gộp nhầm công trình
// khác), nay chỉ gộp khi chắc: cùng CTV, gửi cách lúc chatbot ghi hồ sơ không quá looseMergeWindow, toạ độ in trên ảnh
// cách hồ sơ không quá looseMergeM, hồ sơ còn chờ duyệt. Ảnh không đọc được toạ độ: không gộp.
const looseMergeWindow = 2 * time.Hour

// looseMergeM (25/12/2026, trước là 150 m): CTV chụp nhiều công trình sát nhau (HS-26353 gộp nhầm ảnh công trình
// cách 36 m), nên chỉ gộp khi gần như cùng chỗ; xa hơn thành hồ sơ "Chờ phân loại" cho admin xem.
const looseMergeM = 20.0

// mergeLoose: gộp ảnh 1 công trình của đợt ảnh lẻ vào hồ sơ chatbot gần nhất thoả điều kiện. 0: không có
// hồ sơ nào thoả, người gọi tạo hồ sơ chờ phân loại như cũ.
func (s *houseService) mergeLoose(ctx context.Context, ctv *model.User, shots []looseShot) (int64, error) {
	var lat, lng *float64
	for _, sh := range shots {
		if sh.lat != nil {
			lat, lng = sh.lat, sh.lng
			break
		}
	}
	if lat == nil {
		return 0, nil
	}
	first, last := shots[0].sent, shots[len(shots)-1].sent
	cands, err := s.houses.InboxNear(ctx, ctv.ID, first.Add(-looseMergeWindow), last.Add(looseMergeWindow))
	if err != nil {
		return 0, err
	}
	xid, best := int64(0), math.MaxFloat64
	for _, c := range cands {
		if d := distM(*lat, *lng, c.Lat, c.Lng); d <= looseMergeM && d < best {
			xid, best = c.ID, d
		}
	}
	if xid == 0 {
		return 0, nil
	}
	h, err := s.houses.Get(ctx, xid)
	if err != nil {
		return 0, err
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
		return 0, err
	}
	if err := s.inbox.state.MarkMedia(ctx, keys, xid); err != nil {
		return 0, err
	}
	if ok == 0 {
		return xid, nil // ảnh đã có trong hồ sơ / hồ sơ khác
	}
	s.note(ctx, &model.User{}, ActInbox, xid, truncate(fmt.Sprintf("Gộp %d ảnh Messenger gửi lúc %s (chatbot không ghi vào hồ sơ): cùng CTV, cách %.0f m",
		ok, first.In(VN).Format("15:04 02/01"), best), MaxReasonLen))
	log.Printf("Messenger: gộp %d ảnh lẻ vào hồ sơ #%d (cách %.0f m)", ok, xid, best)
	return xid, s.repriceInbox(ctx, h, ok)
}

// looseVideos: video của đợt ảnh lẻ (UniInbox gửi từ 10/12/2026) gắn vào hồ sơ nhận ảnh công trình đầu đợt (target).
// Không có hồ sơ đó (đợt chỉ có video, hoặc ảnh đều trùng): gắn vào hồ sơ chatbot của CTV ghi trong looseMergeWindow
// nếu chỉ có đúng 1; không có hoặc nhiều hơn 1 thì chưa gắn (không đoán), lượt sau thử lại trong khoảng đọc lùi.
func (s *houseService) looseVideos(ctx context.Context, ctv *model.User, msgs []inbox.PhotoMessage, target int64) error {
	keys := []string{}
	for _, m := range msgs {
		keys = append(keys, m.Videos...)
	}
	if len(keys) == 0 {
		return nil
	}
	if target == 0 {
		cands, err := s.houses.InboxNear(ctx, ctv.ID, msgs[0].SentAt.Add(-looseMergeWindow), msgs[len(msgs)-1].SentAt.Add(looseMergeWindow))
		if err != nil || len(cands) != 1 {
			return err
		}
		target = cands[0].ID
	}
	h, err := s.houses.Get(ctx, target)
	if err != nil {
		return err
	}
	n, err := s.inboxVideos(ctx, target, keys)
	if err != nil {
		return err
	}
	if err := s.inbox.state.MarkMedia(ctx, keys, target); err != nil {
		return err
	}
	if n > 0 && h.Status == model.StatusPending {
		return s.repriceInbox(ctx, h, 0)
	}
	return nil
}
