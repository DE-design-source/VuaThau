package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/safe"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
)

// Đồng bộ hồ sơ CTV gửi qua Messenger (dezon-inbox, chatbot "Cập nhật công trình") vào hệ thống nghiệm thu:
// mỗi project_logs thành 1 hồ sơ nguồn "inbox", ảnh tải từ kho S3 qua luồng kiểm ảnh như app (trùng ảnh, vị trí),
// rồi gửi duyệt và kiểm trùng công trình (trùng: tự từ chối). KHÔNG dùng AI (không đọc chữ trên ảnh, không so ảnh):
// giờ chụp lấy theo giờ CTV gửi tin; admin duyệt, kế toán thanh toán như hồ sơ app. Chỉ ảnh CTV chụp và nộp qua app
// mới qua AI.
// Người gửi ghép vào CTV cùng SĐT; chưa có thì tự tạo tài khoản CTV (chưa đăng nhập được tới khi admin đặt mật khẩu).

const (
	ActInbox      = "Nhận hồ sơ từ Messenger"
	syncCursorKey = "inbox_cursor"
	syncStatusKey = "inbox_status"
	syncBatch     = 20
	// syncLookback: mỗi lượt đọc lùi lại chừng này trước con trỏ (10/12/2026): UniInbox có hồ sơ / ảnh tới trễ (ảnh tải
	// lại sau, tin lưu chậm hơn giờ gửi); ảnh đã nhập (bảng inbox_media) bỏ qua. Hồ sơ lỗi được thử lại trong khoảng này.
	syncLookback = 24 * time.Hour
	// fullSyncKey, fullEvery (16/12/2026): đối chiếu toàn bộ nhật ký công trình + tin có ảnh bên UniInbox mỗi 20 giờ
	// (không theo con trỏ). Trước 10/12 bot ghi nhật ký vài giây trước khi ảnh lưu xong, lượt đọc lúc đó thấy "chưa có ảnh"
	// rồi con trỏ chạy qua: 19 hồ sơ (17/11-4/12) không bao giờ được nhập. Hồ sơ / ảnh đã nhập bị bỏ qua như lượt thường.
	fullSyncKey = "inbox_full_at"
	fullEvery   = 20 * time.Hour
)

// imageKeys: khoá file của các ảnh.
func imageKeys(ims []inbox.Image) []string {
	out := make([]string, 0, len(ims))
	for _, im := range ims {
		out = append(out, im.Key)
	}
	return out
}

// unseenImages: ảnh chưa nhập lần nào; seen: khoá ảnh đã nhập -> hồ sơ đã nhận.
func (s *houseService) unseenImages(ctx context.Context, ims []inbox.Image) ([]inbox.Image, map[string]int64, error) {
	seen, err := s.inbox.state.SeenMedia(ctx, imageKeys(ims))
	if err != nil {
		return nil, nil, err
	}
	out := []inbox.Image{}
	for _, im := range ims {
		if _, ok := seen[im.Key]; !ok {
			out = append(out, im)
		}
	}
	return out, seen, nil
}

// SyncStatus: lần đồng bộ Messenger gần nhất (trang admin).
type SyncStatus struct {
	Enabled  bool       `json:"enabled"`
	Running  bool       `json:"running"`
	At       *time.Time `json:"at"`
	Added    int        `json:"added"`    // hồ sơ mới lần gần nhất
	Rejected int        `json:"rejected"` // trong đó tự từ chối vì trùng công trình
	Error    string     `json:"error"`
	Total    int        `json:"total"` // tổng hồ sơ từ Messenger
}

type inboxSync struct {
	src   inbox.Source
	users repository.UserRepository
	auth  repository.AuthRepository
	state repository.SyncRepository
	mu    sync.Mutex
	run   bool
	runMu sync.Mutex
	prune bool // lượt đọc lại 1 lần (resyncKey): gỡ ảnh không thuộc bản ghi chatbot khỏi hồ sơ đang chờ duyệt
	// kick: UniInbox báo có hồ sơ mới (NotifyInbox) ⇒ vòng đồng bộ chạy ngay, không chờ hết INBOX_SYNC_EVERY
	kick chan struct{}
}

var (
	coordRE = regexp.MustCompile(`(-?\d{1,3}\.\d+)\s*°?\s*([NSns])?[\s,;]+(-?\d{1,3}\.\d+)\s*°?\s*([EWew])?`)
	bankNo  = regexp.MustCompile(`\d[\d .-]{5,22}\d`)
)

// parseCoord: "11.070510°N, 106.682880°E" -> lat, lng.
func parseCoord(s string) (*float64, *float64) {
	m := coordRE.FindStringSubmatch(s)
	if m == nil {
		return nil, nil
	}
	lat, err1 := strconv.ParseFloat(m[1], 64)
	lng, err2 := strconv.ParseFloat(m[3], 64)
	if err1 != nil || err2 != nil {
		return nil, nil
	}
	if strings.EqualFold(m[2], "S") {
		lat = -lat
	}
	if strings.EqualFold(m[4], "W") {
		lng = -lng
	}
	if lat < -90 || lat > 90 || lng < -180 || lng > 180 || (lat == 0 && lng == 0) {
		return nil, nil
	}
	return &lat, &lng
}

// stageOf: tiến độ bot ghi ("móng", "tầng 2", "hoàn thiện cơ bản"...) -> giai đoạn của hệ thống.
func stageOf(s string) string {
	t := strings.ToLower(s)
	has := func(ws ...string) bool {
		for _, w := range ws {
			if strings.Contains(t, w) {
				return true
			}
		}
		return false
	}
	switch {
	case t == "":
		return ""
	case has("hoàn công", "đã xong", "bàn giao", "nghiệm thu"):
		return model.Stages[7]
	case has("hoàn thiện", "sơn", "trát", "ốp", "lát"):
		return model.Stages[6]
	case has("điện", "nước", "chống thấm"):
		return model.Stages[5]
	case has("tường", "mái", "cầu thang"):
		return model.Stages[4]
	case has("thô", "tầng", "sàn", "cột", "dầm"):
		return model.Stages[3]
	case has("cọc", "đào"):
		return model.Stages[1]
	case has("móng", "đà kiềng", "hầm phân"):
		return model.Stages[2]
	case has("mặt bằng", "giấy phép", "dọn", "định vị", "cắm mốc"):
		return model.Stages[0]
	}
	return ""
}

// hasBankNo: chữ ở ô ngân hàng có số tài khoản (không chỉ là "gửi sau", "chưa có").
func hasBankNo(s string) bool { return len(BankParts(s).No) >= 6 }

// bankOf: ô "Số tài khoản" bot ghi dạng tự do -> "Ngân hàng · Số TK · CHỦ TK" nếu tách được, không thì giữ nguyên chữ.
// Chữ không có số tài khoản ("gửi sau"): "" (lưu vào thì app khoá ô, CTV không tự nhập được; chữ gốc vẫn ở inbox_info).
func bankOf(s string) string {
	s = strings.TrimSpace(s)
	if !hasBankNo(s) {
		return ""
	}
	lower := strings.ToLower(s)
	name := ""
	for _, b := range Banks {
		if strings.Contains(lower, strings.ToLower(b)) && len(b) > len(name) {
			name = b
		}
	}
	no := CleanPhone(bankNo.FindString(s))
	if name == "" || !bankNoRE.MatchString(no) {
		return truncate(s, 200)
	}
	owner := strings.Replace(s, bankNo.FindString(s), " ", 1)
	owner = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(name)).ReplaceAllString(owner, " ")
	owner = strings.Trim(strings.Join(strings.Fields(nonWordSpace.ReplaceAllString(owner, " ")), " "), " ")
	if len([]rune(owner)) < 4 {
		owner = ""
	}
	if owner == "" { // thiếu tên chủ: giữ chữ khách gửi, admin bổ sung sau
		return truncate(s, 200)
	}
	return BankFrom(name, no, strings.ToUpper(owner))
}

var nonWordSpace = regexp.MustCompile(`[^\p{L}\s]`)

func normPhone(s string) string {
	p := CleanPhone(strings.TrimSpace(s))
	if strings.HasPrefix(p, "+84") {
		p = "0" + p[3:]
	} else if strings.HasPrefix(p, "84") && len(p) == 11 {
		p = "0" + p[2:]
	}
	return p
}

// Chatbot có khi ghi 2 số vào 1 ô: "0933.547.039 - 0922.121.030", "0945678300 / 0939793908".
// Gạch nối có dấu cách hai bên mới là ngăn cách (gạch trong số như 0933-547-039 thì không).
var phoneSep = regexp.MustCompile(`\s+[-–—]\s+|[/,;|]|\s+(?i:và|hoặc|or)\s+`)

// firstPhone: SĐT hợp lệ đầu tiên trong ô; không tách được số hợp lệ nào thì giữ như normPhone.
func firstPhone(s string) string {
	for _, part := range phoneSep.Split(s, -1) {
		p := normPhone(part)
		if ValidPhone(p) {
			return p
		}
		// 2 số dính liền không dấu ngăn cách: thử cắt sau 10 / 11 chữ số
		for _, cut := range []int{10, 11} {
			if len(p) > cut && ValidPhone(p[:cut]) && ValidPhone(normPhone(p[cut:])) {
				return p[:cut]
			}
		}
	}
	return normPhone(s)
}

func randomHash() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "!inbox:" + hex.EncodeToString(b) // không phải bcrypt: không đăng nhập được tới khi admin đặt mật khẩu
}

// inboxCTV: CTV của người gửi bên Messenger (đã ghép / cùng SĐT / tạo mới nếu create). at: giờ của bản ghi / tin đang đọc.
// nil: không tạo (create tắt), hoặc người này đã tự xoá tài khoản sau giờ at (đọc lùi bản ghi cũ không tạo lại tài khoản).
func (s *houseService) inboxCTV(ctx context.Context, c inbox.Contact, at time.Time, create bool) (*model.User, error) {
	x := s.inbox
	u, err := x.users.ByInboxContact(ctx, c.ID)
	if err == nil && u.Locked == model.LockedDeleted {
		if !create {
			return nil, nil
		}
		// tài khoản xoá trước khi Anonymize biết gỡ ghép: gỡ ở đây, tìm / tạo tài khoản khác
		if err := x.users.ClearInboxContact(ctx, u.ID); err != nil {
			return nil, err
		}
		err = repository.ErrNotFound
	}
	if err == nil {
		if !hasBankNo(u.Bank) { // bot ghi nhận số tài khoản sau lần đầu
			if b := bankOf(c.Profile["so_tai_khoan"]); b != "" {
				_ = x.users.UpdateBank(ctx, u.ID, b)
			}
		}
		return u, nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	phone := normPhone(c.Phone)
	if ValidPhone(phone) {
		u, err := x.auth.FindByLogin(ctx, phone)
		switch {
		case err == nil && u.Role == model.RoleCTV:
			if err := x.users.SetInboxContact(ctx, u.ID, c.ID); err != nil && !errors.Is(err, repository.ErrDuplicate) {
				return nil, err
			}
			return u, nil
		case err == nil: // SĐT của nhân viên: không ghép
			phone = ""
		case !errors.Is(err, repository.ErrNotFound):
			return nil, err
		}
	} else {
		phone = ""
	}
	if !create {
		return nil, nil
	}
	if gone, err := x.auth.DeletedSince(ctx, at, c.ID, phone); err != nil || gone {
		return nil, err
	}
	login := phone
	if login == "" {
		login = "mess_" + strings.ReplaceAll(c.ID, "-", "")[:12]
	}
	name := truncate(PersonName(c.Name), 100)
	if name == "" {
		name = "CTV Messenger " + login
	}
	u = &model.User{Username: login, Name: name, Role: model.RoleCTV, PasswordHash: randomHash(),
		Bank: bankOf(c.Profile["so_tai_khoan"])}
	if err := x.auth.CreateUser(ctx, u); err != nil {
		return nil, fmt.Errorf("tạo CTV từ Messenger: %w", err)
	}
	if err := x.users.SetInboxContact(ctx, u.ID, c.ID); err != nil {
		return nil, err
	}
	log.Printf("Messenger: tạo CTV #%d %q", u.ID, name)
	return u, nil
}

// syncOne: 1 hồ sơ Messenger. added: tạo hồ sơ mới; rejected: tự từ chối vì trùng công trình.
func (s *houseService) syncOne(ctx context.Context, l inbox.Log) (added, rejected bool, err error) {
	x := s.inbox
	if len(l.Images) == 0 {
		// góp ý 23/11/2026: CTV có nhật ký trên Messenger mà chưa gửi được ảnh vẫn phải có trên web
		// (trừ người đã tự xoá tài khoản)
		if u, err := x.users.ByInboxContact(ctx, l.Contact.ID); err == nil && u.Locked == model.LockedDeleted {
			return false, false, nil
		}
		_, err := s.inboxCTV(ctx, l.Contact, l.UpdatedAt, true)
		return false, false, err
	}
	known, err := s.houses.HasExt(ctx, l.ID) // đã có hồ sơ: chỉ cập nhật, không tạo thêm tài khoản
	if err != nil {
		return false, false, err
	}
	ctv, err := s.inboxCTV(ctx, l.Contact, l.UpdatedAt, !known)
	if err != nil || (ctv == nil && !known) {
		return false, false, err
	}
	ctvID := int64(0)
	if ctv != nil {
		ctvID = ctv.ID
	}
	hid, created, err := s.houses.CreateInbox(ctx, ctvID, l.ID, l.CreatedAt)
	if err != nil {
		return false, false, err
	}
	h, err := s.houses.Get(ctx, hid)
	if err != nil {
		return false, false, err
	}
	have := 0                          // ảnh hồ sơ nháp đã nhận ở lượt trước
	if h.Status == model.StatusDraft { // lượt trước lỗi giữa chừng (vd 1 ảnh chưa tải được): làm tiếp như hồ sơ mới
		created = true
		if have, err = s.photos.Count(ctx, hid); err != nil {
			return false, false, err
		}
	}
	newVideos := 0
	if len(l.Videos) > 0 { // video kéo về ở mọi trạng thái; hồ sơ đang chờ duyệt có thêm video thì tính lại tiền (thưởng video)
		if newVideos, err = s.inboxVideos(ctx, hid, l.Videos); err != nil {
			return false, false, err
		}
	}
	if !created && h.Status != model.StatusPending && h.Status != model.StatusDraft {
		return false, false, nil // admin đã xử lý: không đụng
	}
	lat, lng := parseCoord(l.Fields["toa_do"])
	// chatbot có khi ghép thêm tỉnh vào địa chỉ đã có tỉnh: "241 Võ Văn Hát Thành phố Hồ Chí Minh Hồ Chí Minh" (audit 12/2026)
	addr := truncate(province.TrimRepeat(l.Fields["dia_chi"]), MaxAddressLen)
	sent := l.CreatedAt.In(VN).Format("2006-01-02 15:04") // giờ CTV gửi tin: dùng làm giờ chụp (không cho AI đọc giờ in trên ảnh)
	todo, seen := l.Images, map[string]int64{}
	if !x.prune { // lượt gỡ ảnh cần đủ bộ ảnh của bản ghi
		if todo, seen, err = s.unseenImages(ctx, l.Images); err != nil {
			return false, false, err
		}
	}
	if len(todo) == 0 { // ảnh đã nhập ở lượt trước (đọc lùi) hoặc ở hồ sơ chờ phân loại
		if created && have > 0 { // lượt trước nhận đủ ảnh mà chưa gửi duyệt được: gửi duyệt nốt
			return s.finishInbox(ctx, l, hid, have, addr, lat, lng)
		}
		if created {
			if err := s.houses.Delete(ctx, hid); err != nil {
				return false, false, err
			}
			for _, im := range l.Images {
				if xid := seen[im.Key]; xid > 0 && xid != hid {
					s.betterAddress(ctx, xid, h.CTVID, addr)
					break
				}
			}
			return false, false, nil
		}
		if newVideos > 0 && h.Status == model.StatusPending {
			return false, false, s.repriceInbox(ctx, h, 0)
		}
		return false, false, nil
	}
	picked := pickImages(todo, model.MaxPhotos)
	files, metas := []Upload{}, []Meta{}
	for i, im := range picked {
		b, err := x.src.Image(ctx, im.Key)
		if err != nil {
			return false, false, fmt.Errorf("tải ảnh %s: %w", im.Key, err)
		}
		files = append(files, Upload{Name: fmt.Sprintf("Ảnh %d", i+1), Data: b})
		// toạ độ in trên chính ảnh (Timemark...); không đọc được thì toạ độ chatbot ghi. Toạ độ hồ sơ: ảnh đạt đầu tiên (submitInbox)
		pl, pg := s.stampOf(ctx, b)
		if pl == nil {
			pl, pg = lat, lng
		}
		metas = append(metas, Meta{T: sent, Lat: pl, Lng: pg, Addr: addr})
	}
	ok, _, err := s.takeFiles(ctx, hid, files, metas, saveDirect)
	if err != nil {
		return false, false, err
	}
	owner := hid
	if created && ok+have == 0 { // hồ sơ sắp xoá: ghi ảnh theo hồ sơ đã có ảnh đó
		owner = 0
		if xid, err := s.photos.HouseOfSHA(ctx, shaOf(files[0].Data)); err == nil && xid != hid {
			owner = xid
		}
	}
	if err := x.state.MarkMedia(ctx, imageKeys(picked), owner); err != nil {
		return false, false, err
	}
	if x.prune && !created && h.Status == model.StatusPending {
		if n, err := s.pruneInbox(ctx, h, files); err != nil || n > 0 {
			return false, false, err
		}
	}
	if created {
		if ok+have == 0 { // không ảnh nào nhận được (đều đã nộp ở hồ sơ khác)
			_ = s.houses.Delete(ctx, hid)
			// chatbot hay ghi 2 hồ sơ cho cùng 1 bộ ảnh; bản sau có khi ghi địa chỉ chi tiết hơn: chép sang hồ sơ đã nhận
			if len(files) > 0 {
				if xid, err := s.photos.HouseOfSHA(ctx, shaOf(files[0].Data)); err == nil && xid > 0 && xid != hid {
					s.betterAddress(ctx, xid, h.CTVID, addr)
				}
			}
			return false, false, nil
		}
		return s.finishInbox(ctx, l, hid, ok+have, addr, lat, lng)
	}
	if ok == 0 {
		if newVideos > 0 && h.Status == model.StatusPending {
			if err := s.repriceInbox(ctx, h, 0); err != nil {
				return false, false, err
			}
		}
		return false, false, nil // không có ảnh mới
	}
	if h.Status == model.StatusPending { // hồ sơ đang chờ duyệt có thêm ảnh: cập nhật số tiền theo ảnh đạt, giữ trạng thái
		if err := s.repriceInbox(ctx, h, ok); err != nil {
			return false, false, err
		}
	}
	return false, false, nil
}

// finishInbox: hồ sơ nháp từ bản ghi chatbot đã nhận n ảnh: điền thông tin bot ghi rồi gửi duyệt. Lỗi ở đây thì hồ sơ
// còn nháp kèm ảnh, lượt sau syncOne gọi lại.
func (s *houseService) finishInbox(ctx context.Context, l inbox.Log, hid int64, n int, addr string, lat, lng *float64) (added, rejected bool, err error) {
	f := CleanFields(model.HouseFields{Address: addr, ContractorName: l.Fields["nha_thau"],
		ContractorPhone: firstPhone(l.Fields["sdt_nha_thau"]), Stage: stageOf(l.Fields["tien_do"])})
	if err := s.houses.UpdateFields(ctx, hid, f); err != nil {
		return false, false, err
	}
	note := "Fanpage Messenger, " + strconv.Itoa(n) + " ảnh"
	if t := l.Fields["loai_cong_trinh"]; t != "" {
		note += ", " + t
	}
	if t := l.Fields["tien_do"]; t != "" {
		note += ", tiến độ: " + t
	}
	s.note(ctx, &model.User{}, ActInbox, hid, truncate(note, MaxReasonLen))
	rejected, err = s.submitInbox(ctx, hid, lat, lng, "")
	return err == nil, rejected, err
}

// submitInbox: gửi duyệt hồ sơ Messenger vừa nhận ảnh: mặc định "chỉ chụp ngoài" (không qua AI, admin đổi khi
// duyệt), toạ độ lấy ảnh đạt đầu tiên có GPS (không thì lat/lng truyền vào), tính tiền, kiểm trùng công trình (trùng:
// tự từ chối, rejected = true). label: ghi đầu dòng cảnh báo (vd "Chờ phân loại: ..."), nối với cảnh báo trùng nếu có.
func (s *houseService) submitInbox(ctx context.Context, hid int64, lat, lng *float64, label string) (rejected bool, err error) {
	if err := s.houses.SetScope(ctx, hid, model.ScopeOut, 0); err != nil {
		return false, err
	}
	h, err := s.houses.Get(ctx, hid)
	if err != nil {
		return false, err
	}
	ps, err := s.photos.ListByHouse(ctx, hid)
	if err != nil {
		return false, err
	}
	st, err := s.settings.Get(ctx)
	if err != nil {
		return false, err
	}
	valid := FillProblems(ps, s.now())
	for _, p := range ps {
		if len(p.Problems) == 0 && p.Lat != nil && p.Lng != nil {
			lat, lng = p.Lat, p.Lng
			break
		}
	}
	hit, err := s.checkSite(ctx, hid, lat, lng, h.ContractorPhone, false)
	if err != nil {
		return false, err
	}
	warn := label
	if hit != nil && !hit.Block && hit.Warn != "" {
		if warn != "" {
			warn += ". "
		}
		warn += hit.Warn
	}
	warn = clip(warn, MaxDupLen)
	amount, err := s.priceOf(ctx, st, hid, valid, model.ScopeOut)
	if err != nil {
		return false, err
	}
	// bảng giá lúc gửi duyệt: tính lại tiền về sau (đổi loại chụp, thêm / xoá ảnh) theo giá này
	if err := s.houses.SetPrices(ctx, hid, st.Prices()); err != nil {
		return false, err
	}
	if err := s.houses.Submit(ctx, hid, amount, lat, lng, warn, s.drive != nil); err != nil {
		return false, err
	}
	s.assignProvince(ctx, hid)
	if hit != nil && hit.Block {
		if err := s.houses.MarkDuplicate(ctx, hid, hit.Of.ID, hit.Reason); err != nil {
			return false, err
		}
		s.note(ctx, &model.User{}, ActAutoDup, hid, hit.Reason)
		return true, nil
	}
	return false, nil
}

// pickImages: tối đa max ảnh đầu (theo thứ tự gửi).
func pickImages(all []inbox.Image, max int) []inbox.Image {
	if len(all) <= max {
		return all
	}
	return all[:max]
}

var (
	hasDigit = regexp.MustCompile(`\d`)
	houseNo  = regexp.MustCompile(`(^|[\s,/])\d+[\p{L}/-]*(\s|,|$)`) // số nhà đứng riêng: "07 Hối Kiếng", "12/3 ...", "N20 ..." không tính
)

// moreDetailed: addr là địa chỉ chi tiết hơn old: có số nhà đứng riêng, old không có số nào, và dài hơn hẳn.
// ("Đà Nẵng333" không phải số nhà; "07 Hối Kiếng 08, P. Ngũ Hành Sơn, Đà Nẵng" hơn "Đà Nẵng")
func moreDetailed(addr, old string) bool {
	return addr != "" && houseNo.MatchString(addr) && !hasDigit.MatchString(old) &&
		utf8.RuneCountInString(addr) > utf8.RuneCountInString(old)+5
}

// betterAddress: hồ sơ xid (của cùng CTV, chưa duyệt) đang ghi địa chỉ chung chung ("Đà Nẵng"), bản ghi trùng của
// chatbot có số nhà / tên đường: đổi sang địa chỉ chi tiết, ghi lịch sử.
func (s *houseService) betterAddress(ctx context.Context, xid, ctvID int64, addr string) {
	x, err := s.houses.Get(ctx, xid)
	if err != nil || x.CTVID != ctvID || (x.Status != model.StatusPending && x.Status != model.StatusDraft) {
		return
	}
	if !moreDetailed(addr, x.Address) {
		return
	}
	if err := s.houses.SetAddress(ctx, xid, addr); err != nil {
		log.Printf("Messenger: đổi địa chỉ hồ sơ #%d: %v", xid, err)
		return
	}
	s.note(ctx, &model.User{}, ActInbox, xid, truncate(fmt.Sprintf("Địa chỉ chi tiết hơn từ Messenger: %q → %q", x.Address, addr), MaxReasonLen))
}

// repriceInbox: hồ sơ Messenger đang chờ duyệt vừa có thêm ảnh: tính lại tiền theo số ảnh đạt, ghi lịch sử.
func (s *houseService) repriceInbox(ctx context.Context, h *model.House, added int) error {
	old, amount, err := s.repriceNow(ctx, h.ID)
	if err != nil {
		return err
	}
	what := fmt.Sprintf("thêm %d ảnh", added)
	if added == 0 {
		what = "thêm video"
	}
	s.note(ctx, &model.User{}, ActInbox, h.ID, fmt.Sprintf("Messenger: %s, tiền %s → %s", what, Money(old), Money(amount)))
	return nil
}

// SyncInbox: lấy các hồ sơ Messenger mới (gọi định kỳ và khi admin bấm "Đồng bộ ngay").
func (s *houseService) SyncInbox(ctx context.Context) (*SyncStatus, error) {
	x := s.inbox
	if x == nil {
		return &SyncStatus{}, fail(ErrInvalidInput, "Chưa cấu hình kết nối UniInbox (INBOX_API_URL / INBOX_API_KEY).")
	}
	if !x.mu.TryLock() {
		return s.InboxStatus(ctx)
	}
	defer x.mu.Unlock()
	x.runMu.Lock()
	x.run = true
	x.runMu.Unlock()
	defer func() { x.runMu.Lock(); x.run = false; x.runMu.Unlock() }()

	res := SyncStatus{Enabled: true, At: ptr(s.now())}
	err := s.backfillVideos(ctx)
	if err == nil {
		err = s.inboxCTVsOnce(ctx)
	}
	if err == nil {
		err = s.resyncOnce(ctx)
	}
	if err == nil {
		err = s.syncAll(ctx, &res, false)
	}
	if err == nil {
		err = s.syncLoose(ctx, &res, false)
	}
	if err == nil {
		err = s.fullSync(ctx, &res)
	}
	if err == nil && x.prune {
		x.prune = false
		err = x.state.Set(ctx, resyncKey, s.now().Format(time.RFC3339))
	}
	if err == nil {
		err = s.refreshContacts(ctx)
	}
	if err != nil {
		res.Error = truncate(err.Error(), 300)
		log.Printf("Đồng bộ Messenger: %v", err)
	} else if res.Added > 0 {
		log.Printf("Đồng bộ Messenger: %d hồ sơ mới, %d tự từ chối vì trùng", res.Added, res.Rejected)
	}
	if raw, e := json.Marshal(res); e == nil {
		_ = x.state.Set(ctx, syncStatusKey, string(raw))
	}
	if res.Added > 0 && s.drive != nil {
		go s.RunDriveSync()
	}
	out, _ := s.InboxStatus(ctx)
	return out, nil
}

// fullSync: đối chiếu toàn bộ (fullEvery 1 lần, lần đầu ngay khi chạy bản mới): đọc lại mọi nhật ký công trình và tin
// có ảnh từ đầu, nhập cái còn thiếu. Không đổi con trỏ lượt thường. Lỗi giữa chừng: lượt sau làm lại.
func (s *houseService) fullSync(ctx context.Context, res *SyncStatus) error {
	x := s.inbox
	last, _, err := x.state.Get(ctx, fullSyncKey)
	if err != nil {
		return err
	}
	if t, e := time.Parse(time.RFC3339, last); e == nil && s.now().Sub(t) < fullEvery {
		return nil
	}
	if x.prune { // lượt đọc lại 1 lần (resyncOnce) đang gỡ ảnh lẻ: đã đọc từ đầu, đối chiếu ở lượt sau
		return nil
	}
	before := res.Added
	if err := s.syncAll(ctx, res, true); err != nil {
		return err
	}
	if err := s.syncLoose(ctx, res, true); err != nil {
		return err
	}
	log.Printf("Messenger: đối chiếu toàn bộ xong, %d hồ sơ còn thiếu đã nhập", res.Added-before)
	return x.state.Set(ctx, fullSyncKey, s.now().Format(time.RFC3339))
}

// syncAll: đọc nhật ký công trình. full: từ đầu, không đọc / đổi con trỏ (fullSync).
func (s *houseService) syncAll(ctx context.Context, res *SyncStatus, full bool) error {
	x := s.inbox
	cur, _, err := x.state.Get(ctx, syncCursorKey)
	if err != nil || full {
		cur = ""
	}
	if err != nil {
		return err
	}
	at, id := time.Time{}, ""
	if t, rest, ok := strings.Cut(cur, "|"); ok {
		if p, err := time.Parse(time.RFC3339Nano, t); err == nil {
			at, id = p, rest
		}
	}
	// đọc lùi syncLookback trước con trỏ; con trỏ chỉ tiến (giữ mốc mới nhất đã đọc)
	top, topID := at, id
	pa, pid := time.Time{}, ""
	if !at.IsZero() {
		pa = at.Add(-syncLookback)
	}
	var failed []string
	for {
		logs, err := x.src.Logs(ctx, pa, pid, syncBatch)
		if err != nil {
			return fmt.Errorf("đọc dezon-inbox: %w", err)
		}
		for _, l := range logs {
			// 1 hồ sơ lỗi (vd 1 ảnh không tải được) không chặn các hồ sơ sau; lượt sau thử lại (còn trong khoảng đọc lùi)
			added, rejected, err := s.syncOne(ctx, l)
			if err != nil {
				log.Printf("Đồng bộ Messenger: hồ sơ %s: %v", l.ID, err)
				failed = append(failed, l.ID)
			}
			if added {
				res.Added++
			}
			if rejected {
				res.Rejected++
			}
			pa, pid = l.UpdatedAt, l.ID
			if !full && l.UpdatedAt.After(top) || (l.UpdatedAt.Equal(top) && l.ID > topID) {
				top, topID = l.UpdatedAt, l.ID
				if err := x.state.Set(ctx, syncCursorKey, top.Format(time.RFC3339Nano)+"|"+topID); err != nil {
					return err
				}
			}
		}
		if len(logs) < syncBatch {
			break
		}
	}
	if len(failed) > 0 { // báo trên trang admin, các bước sau (ảnh lẻ, thông tin CTV) vẫn chạy
		res.Error = fmt.Sprintf("%d hồ sơ Messenger chưa nhập được, thử lại lượt sau: %s", len(failed), strings.Join(failed[:min(3, len(failed))], ", "))
	}
	return nil
}

func (s *houseService) InboxStatus(ctx context.Context) (*SyncStatus, error) {
	out := &SyncStatus{}
	if s.inbox == nil {
		return out, nil
	}
	raw, _, err := s.inbox.state.Get(ctx, syncStatusKey)
	if err != nil {
		return nil, err
	}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), out)
	}
	out.Enabled = true
	s.inbox.runMu.Lock()
	out.Running = s.inbox.run
	s.inbox.runMu.Unlock()
	n, err := s.houses.CountSource(ctx, "inbox")
	out.Total = n
	return out, err
}

// StartInboxSync: đồng bộ ngay lúc khởi động rồi mỗi every.
func (s *houseService) StartInboxSync(every time.Duration) {
	if s.inbox == nil || every <= 0 {
		return
	}
	go func() {
		for {
			safe.Run("đồng bộ Messenger", func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
				defer cancel()
				_, _ = s.SyncInbox(ctx)
			})
			select { // UniInbox báo có hồ sơ mới thì chạy ngay, không thì chờ every (lấy bù)
			case <-s.inbox.kick:
			case <-time.After(every):
			}
		}
	}()
}

// NotifyInbox: UniInbox báo bot vừa ghi hồ sơ công trình ⇒ đồng bộ ngay (không chờ). Nhiều lời báo dồn lại khi
// đang đồng bộ chỉ chạy thêm 1 lượt. Chưa cấu hình nguồn Messenger: bỏ qua.
func (s *houseService) NotifyInbox() {
	if s.inbox == nil {
		return
	}
	select {
	case s.inbox.kick <- struct{}{}:
	default:
	}
}

// refreshContacts: lấy toàn bộ thông tin bên Messenger của các CTV đã ghép (tên, SĐT, email, nhãn, ghi chú, các ô
// chatbot ghi nhận), lưu để hiện ở trang 1 CTV; ô của web còn trống thì điền: khu vực (tỉnh), số tài khoản, ghi chú.
// CTV tạo từ Messenger lúc chưa có SĐT (đăng nhập "mess_..."): bên Messenger có SĐT (chưa ai dùng) thì lấy làm
// tên đăng nhập; không có thì trang CTV báo admin nhập.
func (s *houseService) refreshContacts(ctx context.Context) error {
	x := s.inbox
	list, err := x.users.InboxCTVs(ctx)
	if err != nil || len(list) == 0 {
		return err
	}
	ids := make([]string, len(list))
	for i, u := range list {
		ids[i] = u.Contact
	}
	infos, err := x.src.Contacts(ctx, ids)
	if err != nil {
		return fmt.Errorf("đọc thông tin CTV dezon-inbox: %w", err)
	}
	for _, u := range list {
		ci, ok := infos[u.Contact]
		if !ok {
			continue
		}
		raw, err := json.Marshal(ci)
		if err != nil {
			continue
		}
		if err := x.users.SetInboxInfo(ctx, u.ID, raw); err != nil {
			return err
		}
		region, note := "", ""
		if u.Region == "" {
			if p := province.FromAddress(ci.Fields["khu_vuc"]); p != nil {
				region = p.Code
			}
		}
		if u.Note == "" {
			note = truncate(ci.Notes, 1000)
		}
		if region != "" || note != "" {
			if err := x.users.FillProfileIfEmpty(ctx, u.ID, region, note); err != nil {
				return err
			}
		}
		if p := normPhone(ci.Phone); strings.HasPrefix(u.Login, "mess_") && ValidPhone(p) {
			if _, err := x.auth.FindByLogin(ctx, p); errors.Is(err, repository.ErrNotFound) {
				if err := x.users.SetLogin(ctx, u.ID, p); err != nil && !errors.Is(err, repository.ErrDuplicate) {
					return err
				}
			}
		}
		// chưa có, hoặc chữ bot ghi không phải số tài khoản ("gửi sau", lưu từ trước): thay / gỡ để CTV tự nhập được trong app
		botBank := ci.Fields["so_tai_khoan"]
		if u.Bank == "" || (!hasBankNo(u.Bank) && u.Bank == truncate(botBank, 200)) {
			if b := bankOf(botBank); b != u.Bank {
				if err := x.users.UpdateBank(ctx, u.ID, b); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// pruneInbox: gỡ khỏi hồ sơ Messenger đang chờ duyệt các ảnh không có trong bản ghi chatbot (ảnh lẻ từng gom thêm,
// bỏ từ 19/11/2026 vì hay gộp nhầm công trình khác), tính lại tiền, ghi lịch sử. Trả số ảnh đã gỡ.
func (s *houseService) pruneInbox(ctx context.Context, h *model.House, files []Upload) (int, error) {
	keep := map[string]bool{}
	for _, f := range files {
		keep[shaOf(f.Data)] = true
	}
	ps, err := s.photos.ListByHouse(ctx, h.ID)
	if err != nil {
		return 0, err
	}
	own := 0
	for _, p := range ps {
		if keep[strings.TrimSpace(p.SHA256)] {
			own++
		}
	}
	if own == 0 || own == len(ps) {
		return 0, nil // hồ sơ toàn ảnh lẻ (ảnh chatbot ghi đã nằm ở hồ sơ khác): không gỡ, để admin xem
	}
	n := 0
	for _, p := range ps {
		if keep[strings.TrimSpace(p.SHA256)] {
			continue
		}
		if _, err := s.photos.Delete(ctx, p.ID, h.ID); err != nil && !errors.Is(err, repository.ErrNotFound) {
			return n, err
		}
		n++
	}
	if n == 0 {
		return 0, nil
	}
	if ps, err = s.photos.ListByHouse(ctx, h.ID); err != nil {
		return n, err
	}
	old, amount, err := s.repriceNow(ctx, h.ID)
	if err != nil {
		return n, err
	}
	s.note(ctx, &model.User{}, ActInbox, h.ID, fmt.Sprintf("Messenger: gỡ %d ảnh không thuộc bản ghi chatbot (ảnh lẻ gom nhầm), còn %d ảnh, tiền %s → %s",
		n, len(ps), Money(old), Money(amount)))
	log.Printf("Messenger: hồ sơ #%d gỡ %d ảnh lẻ", h.ID, n)
	return n, nil
}

// resyncKey: đọc lại toàn bộ hồ sơ Messenger 1 lần sau bản sửa 19/11/2026 (tối): bỏ ảnh lẻ (gỡ ảnh lẻ đã gom ở hồ
// sơ đang chờ duyệt). Hồ sơ đã duyệt / từ chối không bị đụng; ảnh đã có bị bỏ qua (trùng file). Lượt trước: v2.
const resyncKey = "inbox_resync_v3"

func (s *houseService) resyncOnce(ctx context.Context) error {
	x := s.inbox
	if done, _, err := x.state.Get(ctx, resyncKey); err != nil || done != "" {
		return err
	}
	if err := x.state.Set(ctx, syncCursorKey, ""); err != nil {
		return err
	}
	log.Printf("Messenger: đọc lại toàn bộ hồ sơ (gỡ ảnh lẻ gom nhầm)")
	x.prune = true // đánh dấu xong khi đọc hết không lỗi
	return nil
}

const ctvBackfillKey = "inbox_ctv_backfill_v1"

// inboxCTVsOnce: 1 lần, tạo tài khoản CTV cho người có nhật ký công trình bên Messenger mà chưa có ảnh gắn vào
// (trước 23/11/2026 bỏ qua nên CTV có trên Messenger mà không có trên web). Không tạo hồ sơ, không đổi con trỏ đồng bộ.
func (s *houseService) inboxCTVsOnce(ctx context.Context) error {
	x := s.inbox
	if done, _, err := x.state.Get(ctx, ctvBackfillKey); err != nil || done != "" {
		return err
	}
	at, id, n := time.Time{}, "", 0
	for {
		logs, err := x.src.Logs(ctx, at, id, syncBatch)
		if err != nil {
			return fmt.Errorf("đọc dezon-inbox: %w", err)
		}
		for _, l := range logs {
			if len(l.Images) == 0 {
				if _, err := x.users.ByInboxContact(ctx, l.Contact.ID); errors.Is(err, repository.ErrNotFound) {
					if _, err := s.inboxCTV(ctx, l.Contact, l.UpdatedAt, true); err != nil {
						return err
					}
					n++
				}
			}
			at, id = l.UpdatedAt, l.ID
		}
		if len(logs) < syncBatch {
			break
		}
	}
	log.Printf("Messenger: thêm %d CTV có nhật ký chưa kèm ảnh", n)
	return x.state.Set(ctx, ctvBackfillKey, s.now().Format(time.RFC3339))
}
