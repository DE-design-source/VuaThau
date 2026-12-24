package service

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/integration/ocr"
	"vuathau/backend/internal/model"
)

// Ảnh CTV gửi trên fanpage mà chatbot KHÔNG ghi vào nhật ký công trình (đo 25/11/2026: ~43% tin có ảnh từ 15/11 bị
// sót: AI không chắc, AI lỗi, hội thoại đang chuyển nhân viên, CTV gửi nhiều đợt). Gom các tin có ảnh liền nhau của
// một người (cách nhau không quá looseGap) thành 1 đợt; trong đợt, tách công trình theo toạ độ in trên ảnh (dải chữ
// Timemark... góc dưới: CTV hay gửi liền nhiều công trình, vd "4 bộ"); mỗi công trình 1 hồ sơ "Chờ phân loại" trong
// hàng chờ duyệt, địa chỉ tra ngược từ toạ độ; admin xem, điền nhà thầu, tách hoặc từ chối. KHÔNG tự gộp vào hồ sơ
// có sẵn (19/11/2026 từng gộp nhầm ảnh công trình khác). Tin đã thuộc 1 nhật ký công trình thì bỏ qua (nhập theo
// Logs) và ngắt đợt của người đó.

const (
	looseCursorKey = "inbox_loose_cursor"
	looseGap       = 30 * time.Minute // tin cách nhau quá mức này là đợt khác
	looseSettle    = 3 * time.Hour    // chờ bot ghi nhật ký xong rồi mới coi tin là "bị sót"
	looseBatch     = 500
	looseSplitM    = 150.0 // ảnh cách điểm đầu của công trình đang gom quá chừng này (mét): công trình khác
	looseMaxImages = 120   // tối đa ảnh đọc trong 1 đợt
	LooseLabel     = model.LooseLabel
	// looseResplitKey: 1 lần, xoá các hồ sơ "Chờ phân loại" chưa ai xử lý (tạo trước khi tách theo toạ độ, có hồ sơ
	// gộp 4 công trình) rồi đọc lại từ đầu.
	looseResplitKey = "inbox_loose_v2"
)

// looseSince: ngày chatbot bắt đầu ghi nhật ký công trình; ảnh trước đó không kéo về.
var looseSince = time.Date(2026, 11, 15, 0, 0, 0, 0, VN)

type looseGroup struct {
	first int // vị trí tin đầu trong danh sách đọc được
	msgs  []inbox.PhotoMessage
	last  time.Time
}

// groupLoose: gom tin không thuộc nhật ký theo người gửi, tin sau cách tin trước không quá gap. Tin thuộc nhật ký
// ngắt nhóm đang mở của người đó.
func groupLoose(msgs []inbox.PhotoMessage, gap time.Duration) []*looseGroup {
	open := map[string]*looseGroup{}
	groups := []*looseGroup{}
	for i, m := range msgs {
		g := open[m.Contact.ID]
		if m.InLog {
			delete(open, m.Contact.ID)
			continue
		}
		if g == nil || m.SentAt.Sub(g.last) > gap {
			g = &looseGroup{first: i}
			groups = append(groups, g)
			open[m.Contact.ID] = g
		}
		g.msgs = append(g.msgs, m)
		g.last = m.SentAt
	}
	return groups
}

// resplitLoose: 1 lần (looseResplitKey): xoá hồ sơ chờ phân loại chưa ai xử lý, đọc lại tin có ảnh từ đầu.
func (s *houseService) resplitLoose(ctx context.Context) error {
	x := s.inbox
	if done, _, err := x.state.Get(ctx, looseResplitKey); err != nil || done != "" {
		return err
	}
	n, err := s.houses.DeleteUntouchedLoose(ctx)
	if err != nil {
		return err
	}
	if err := x.state.Set(ctx, looseCursorKey, ""); err != nil {
		return err
	}
	log.Printf("Messenger: xoá %d hồ sơ chờ phân loại chưa xử lý, tách lại theo toạ độ trên ảnh", n)
	return x.state.Set(ctx, looseResplitKey, s.now().Format(time.RFC3339))
}

// syncLoose: kéo tin có ảnh bị sót (từ con trỏ tới cách đây looseSettle), tạo hồ sơ cho các đợt đã khép (người gửi
// im quá looseGap). Con trỏ dừng trước đợt chưa khép; chạy lại cùng đợt không tạo trùng (ext_id "msg:<tin đầu>"
// [#n], ảnh trùng file bị bỏ qua).
// full (fullSync): đọc từ looseSince, không đọc / đổi con trỏ.
func (s *houseService) syncLoose(ctx context.Context, res *SyncStatus, full bool) error {
	x := s.inbox
	src, ok := x.src.(inbox.PhotoSource)
	if !ok {
		return nil
	}
	cur := ""
	if !full {
		if err := s.resplitLoose(ctx); err != nil {
			return err
		}
		if err := s.resumeLoose(ctx, res); err != nil {
			return err
		}
		c, _, err := x.state.Get(ctx, looseCursorKey)
		if err != nil {
			return err
		}
		cur = c
	}
	at, id := time.Time{}, ""
	if t, rest, ok := strings.Cut(cur, "|"); ok {
		if p, err := time.Parse(time.RFC3339Nano, t); err == nil {
			at, id = p, rest
		}
	}
	cutoff := s.now().Add(-looseSettle)
	msgs := []inbox.PhotoMessage{}
	pa, pid := at, id
	if !at.IsZero() { // đọc lùi như hồ sơ (syncLookback): tin lưu chậm hơn giờ gửi, ảnh tải lại sau
		pa, pid = at.Add(-syncLookback), ""
	}
	for {
		batch, err := src.PhotoMessages(ctx, looseSince, pa, pid, looseBatch)
		if err != nil {
			return fmt.Errorf("đọc tin có ảnh UniInbox: %w", err)
		}
		stop := false
		for _, m := range batch {
			if !m.SentAt.Before(cutoff) {
				stop = true
				break
			}
			msgs = append(msgs, m)
		}
		if stop || len(batch) < looseBatch {
			break
		}
		pa, pid = batch[len(batch)-1].SentAt, batch[len(batch)-1].ID
	}
	msgs, err := s.dropSeen(ctx, msgs)
	if err != nil {
		return err
	}
	if len(msgs) == 0 {
		return nil
	}
	stopAt := len(msgs) // con trỏ dừng trước tin đầu của đợt chưa khép
	failed := 0
	for _, g := range groupLoose(msgs, looseGap) {
		if g.last.Add(looseGap).After(cutoff) {
			stopAt = min(stopAt, g.first)
			continue
		}
		added, rejected, err := s.createLoose(ctx, g.msgs)
		if err != nil { // 1 đợt lỗi không chặn đợt sau; lượt sau thử lại (còn trong khoảng đọc lùi)
			log.Printf("Messenger: ảnh chưa có hồ sơ (tin %s): %v", g.msgs[0].ID, err)
			failed++
			continue
		}
		res.Added += added
		res.Rejected += rejected
	}
	if failed > 0 && res.Error == "" {
		res.Error = fmt.Sprintf("%d đợt ảnh Messenger chưa nhập được, thử lại lượt sau", failed)
	}
	if stopAt == 0 || full {
		return nil
	}
	last := msgs[stopAt-1]
	if last.SentAt.Before(at) || (last.SentAt.Equal(at) && last.ID <= id) {
		return nil // con trỏ chỉ tiến
	}
	return x.state.Set(ctx, looseCursorKey, last.SentAt.Format(time.RFC3339Nano)+"|"+last.ID)
}

// dropSeen: bỏ ảnh đã nhập ở lượt trước (đọc lùi); tin không còn ảnh nào thì bỏ, trừ tin thuộc nhật ký (để ngắt đợt).
func (s *houseService) dropSeen(ctx context.Context, msgs []inbox.PhotoMessage) ([]inbox.PhotoMessage, error) {
	keys := []string{}
	for _, m := range msgs {
		keys = append(append(keys, imageKeys(m.Images)...), m.Videos...)
	}
	seen, err := s.inbox.state.SeenMedia(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := msgs[:0:0]
	for _, m := range msgs {
		if m.InLog {
			out = append(out, m)
			continue
		}
		ims, vids := []inbox.Image{}, []string{}
		for _, im := range m.Images {
			if _, ok := seen[im.Key]; !ok {
				ims = append(ims, im)
			}
		}
		for _, v := range m.Videos {
			if _, ok := seen[v]; !ok {
				vids = append(vids, v)
			}
		}
		if len(ims) > 0 || len(vids) > 0 {
			m.Images, m.Videos = ims, vids
			out = append(out, m)
		}
	}
	return out, nil
}

// looseShot: 1 ảnh của đợt, toạ độ đọc từ dải chữ in trên ảnh (nil: không đọc được).
type looseShot struct {
	key      string
	sent     time.Time
	data     []byte
	lat, lng *float64
}

// stampCoord: toạ độ trong chữ đọc từ dải chữ ảnh, chỉ nhận điểm trong vùng Việt Nam (kể cả Hoàng Sa, Trường Sa).
func stampCoord(text string) (*float64, *float64) {
	lat, lng := parseCoord(text)
	if lat == nil || *lat < 8 || *lat > 24 || *lng < 102 || *lng > 118 {
		return nil, nil
	}
	return lat, lng
}

// stampOf: toạ độ in trên ảnh (đọc dải chữ); nil nếu không có máy đọc chữ hoặc không đọc được.
func (s *houseService) stampOf(ctx context.Context, b []byte) (*float64, *float64) {
	reader, _ := s.ocr.(ocr.StampReader)
	if reader == nil {
		return nil, nil
	}
	text, err := reader.Stamp(ctx, b)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("đọc dải chữ ảnh: %v", err)
		}
		return nil, nil
	}
	return stampCoord(text)
}

// readShots: tải ảnh của đợt, đọc toạ độ in trên ảnh (2 ảnh cùng lúc: Tesseract tốn RAM).
func (s *houseService) readShots(ctx context.Context, msgs []inbox.PhotoMessage) ([]looseShot, error) {
	type job struct {
		i    int
		key  string
		sent time.Time
	}
	jobs := []job{}
	for _, m := range msgs {
		for _, im := range m.Images {
			if len(jobs) < looseMaxImages {
				jobs = append(jobs, job{len(jobs), im.Key, m.SentAt})
			}
		}
	}
	out := make([]looseShot, len(jobs))
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	ch := make(chan job)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				b, err := s.inbox.src.Image(ctx, j.key)
				if err != nil {
					mu.Lock()
					if first == nil {
						first = fmt.Errorf("tải ảnh %s: %w", j.key, err)
					}
					mu.Unlock()
					continue
				}
				sh := looseShot{key: j.key, sent: j.sent, data: b}
				sh.lat, sh.lng = s.stampOf(ctx, b)
				out[j.i] = sh
			}
		}()
	}
	for _, j := range jobs {
		ch <- j
	}
	close(ch)
	wg.Wait()
	return out, first
}

// splitSites: tách ảnh theo công trình (giữ thứ tự gửi): ảnh có toạ độ cách điểm đầu của công trình đang gom quá
// looseSplitM thì mở công trình mới; ảnh không có toạ độ theo công trình đang gom.
func splitSites(shots []looseShot) [][]looseShot {
	out := [][]looseShot{}
	var cur []looseShot
	var aLat, aLng *float64
	for _, sh := range shots {
		if sh.lat != nil && aLat != nil && distM(*aLat, *aLng, *sh.lat, *sh.lng) > looseSplitM {
			out = append(out, cur)
			cur, aLat, aLng = nil, nil, nil
		}
		if sh.lat != nil && aLat == nil {
			aLat, aLng = sh.lat, sh.lng
		}
		cur = append(cur, sh)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// createLoose: 1 đợt tin có ảnh của 1 người -> mỗi công trình 1 hồ sơ "Chờ phân loại". Hồ sơ đầu (ext_id
// "msg:<tin đầu>") tạo sau cùng: đã có nghĩa là đợt đã xử lý xong.
func (s *houseService) createLoose(ctx context.Context, msgs []inbox.PhotoMessage) (added, rejected int, err error) {
	first := msgs[0]
	primary := "msg:" + first.ID
	if done, err := s.houses.HasExt(ctx, primary); err != nil || done {
		return 0, 0, err // đã tạo ở lượt trước: admin đang / đã xử lý
	}
	ctv, err := s.inboxCTV(ctx, first.Contact, msgs[len(msgs)-1].SentAt, true)
	if err != nil || ctv == nil { // nil: người này đã tự xoá tài khoản sau khi gửi
		return 0, 0, err
	}
	shots, err := s.readShots(ctx, msgs)
	if err != nil {
		return 0, 0, err
	}
	sites := splitSites(shots)
	target := int64(0) // hồ sơ nhận ảnh của công trình đầu đợt: video của đợt gắn vào đây
	for i := len(sites) - 1; i >= 0; i-- {
		ext := primary
		if i > 0 {
			ext = fmt.Sprintf("%s#%d", primary, i+1)
		}
		hid, a, r, err := s.looseHouse(ctx, ctv, ext, sites[i], len(sites))
		if err != nil {
			return added, rejected, err
		}
		if i == 0 {
			target = hid
		}
		if a {
			added++
		}
		if r {
			rejected++
		}
	}
	return added, rejected, s.looseVideos(ctx, ctv, msgs, target)
}

// looseHouse: ảnh 1 công trình -> hồ sơ chờ duyệt. Ảnh có toạ độ in trên ảnh lấy toạ độ đó làm vị trí; địa chỉ hồ sơ
// tra ngược từ toạ độ đầu tiên (admin kiểm lại).
func (s *houseService) looseHouse(ctx context.Context, ctv *model.User, ext string, shots []looseShot, sites int) (hid int64, added, rejected bool, err error) {
	if done, err := s.houses.HasExt(ctx, ext); err != nil || done {
		return 0, false, false, err
	}
	if xid, err := s.mergeLoose(ctx, ctv, shots); err != nil || xid > 0 {
		return xid, false, false, err
	}
	added, rejected, err = s.looseCreate(ctx, ctv, ext, shots, sites)
	if err != nil || !added {
		return 0, false, false, err
	}
	hid, _, err = s.houses.CreateInbox(ctx, ctv.ID, ext, shots[0].sent) // đã tạo ở trên: chỉ lấy mã
	return hid, added, rejected, err
}

// looseCreate: tạo hồ sơ chờ phân loại cho ảnh 1 công trình.
func (s *houseService) looseCreate(ctx context.Context, ctv *model.User, ext string, shots []looseShot, sites int) (added, rejected bool, err error) {
	hid, created, err := s.houses.CreateInbox(ctx, ctv.ID, ext, shots[0].sent)
	if err != nil || !created {
		return false, false, err
	}
	files, metas := []Upload{}, []Meta{}
	var lat, lng *float64
	located := 0
	for _, sh := range shots {
		if len(files) >= model.MaxPhotos {
			break
		}
		// giờ CTV gửi tin làm giờ chụp, như hồ sơ Messenger (không lấy giờ in trên ảnh)
		files = append(files, Upload{Name: fmt.Sprintf("Ảnh %d", len(files)+1), Data: sh.data})
		metas = append(metas, Meta{T: sh.sent.In(VN).Format("2006-01-02 15:04"), Lat: sh.lat, Lng: sh.lng})
		if sh.lat != nil {
			located++
			if lat == nil {
				lat, lng = sh.lat, sh.lng
			}
		}
	}
	ok, _, err := s.takeFiles(ctx, hid, files, metas, saveDirect)
	if err != nil {
		_ = s.houses.Delete(context.WithoutCancel(ctx), hid)
		return false, false, err
	}
	keys := []string{}
	for _, sh := range shots[:len(files)] {
		keys = append(keys, sh.key)
	}
	if ok == 0 { // ảnh đều đã có ở hồ sơ khác
		owner := int64(0)
		if xid, err := s.photos.HouseOfSHA(ctx, shaOf(files[0].Data)); err == nil && xid != hid {
			owner = xid
		}
		if err := s.inbox.state.MarkMedia(ctx, keys, owner); err != nil {
			return false, false, err
		}
		return false, false, s.houses.Delete(ctx, hid)
	}
	if err := s.inbox.state.MarkMedia(ctx, keys, hid); err != nil {
		return false, false, err
	}
	first, last := shots[0].sent.In(VN), shots[len(shots)-1].sent.In(VN)
	when := first.Format("15:04")
	if last.Sub(first) >= time.Minute {
		when += "–" + last.Format("15:04")
	}
	when += " " + first.Format("02/01")
	note := fmt.Sprintf("Fanpage Messenger, %d ảnh (%s): chatbot không ghi hồ sơ công trình, cần phân loại", ok, when)
	if sites > 1 {
		note += fmt.Sprintf(". Đợt gửi có %d công trình (tách theo toạ độ in trên ảnh)", sites)
	}
	if located > 0 {
		note += fmt.Sprintf(". %d/%d ảnh có toạ độ in trên ảnh", located, len(files))
	}
	if rejected, err = s.looseSubmit(ctx, hid, lat, lng, note); err != nil {
		return false, false, err
	}
	log.Printf("Messenger: hồ sơ #%d chờ phân loại (%d ảnh, %d có toạ độ, %s)", hid, ok, located, ctv.Name)
	return true, rejected, nil
}

// looseSubmit: hồ sơ nháp của ảnh lẻ đã nhận đủ ảnh: địa chỉ tra từ toạ độ in trên ảnh, ghi lịch sử, gửi duyệt.
func (s *houseService) looseSubmit(ctx context.Context, hid int64, lat, lng *float64, note string) (rejected bool, err error) {
	addr := ""
	if lat != nil {
		addr = truncate(s.Geocode(ctx, *lat, *lng), MaxAddressLen)
		if addr != "" {
			if err := s.houses.SetAddress(ctx, hid, addr); err != nil {
				return false, err
			}
		}
	}
	s.note(ctx, &model.User{}, ActInbox, hid, truncate(note, MaxReasonLen))
	label := LooseLabel + ": ảnh Messenger chatbot không ghi hồ sơ, admin điền địa chỉ / nhà thầu"
	if addr != "" {
		label = LooseLabel + ": ảnh Messenger chatbot không ghi hồ sơ; địa chỉ tra từ toạ độ in trên ảnh, admin kiểm lại, điền nhà thầu"
	}
	return s.submitInbox(ctx, hid, lat, lng, label)
}

// resumeLoose: hồ sơ ảnh lẻ còn nháp vì lượt trước bị ngắt (tắt máy chủ, lỗi DB). Đã ghi nhận đủ ảnh: gửi duyệt nốt (ảnh đã
// ghi nhận không được kéo lại). Chưa: xoá, syncLoose tạo lại từ các tin đó.
func (s *houseService) resumeLoose(ctx context.Context, res *SyncStatus) error {
	drafts, err := s.inbox.state.LooseDrafts(ctx)
	if err != nil {
		return err
	}
	for hid, marked := range drafts {
		if !marked {
			if err := s.houses.Delete(ctx, hid); err != nil {
				return err
			}
			continue
		}
		ps, err := s.photos.ListByHouse(ctx, hid)
		if err != nil {
			return err
		}
		if len(ps) == 0 { // ảnh đã bị gỡ hết: không có gì để duyệt
			if err := s.houses.Delete(ctx, hid); err != nil {
				return err
			}
			continue
		}
		var lat, lng *float64
		for _, p := range ps {
			if p.Lat != nil && p.Lng != nil {
				lat, lng = p.Lat, p.Lng
				break
			}
		}
		rejected, err := s.looseSubmit(ctx, hid, lat, lng,
			fmt.Sprintf("Fanpage Messenger, %d ảnh: chatbot không ghi hồ sơ công trình, cần phân loại", len(ps)))
		if err != nil { // 1 hồ sơ lỗi không chặn lượt đồng bộ; lượt sau thử lại
			log.Printf("Messenger: gửi duyệt nốt hồ sơ #%d: %v", hid, err)
			continue
		}
		log.Printf("Messenger: hồ sơ #%d chờ phân loại (làm tiếp lượt bị ngắt)", hid)
		res.Added++
		if rejected {
			res.Rejected++
		}
	}
	return nil
}
