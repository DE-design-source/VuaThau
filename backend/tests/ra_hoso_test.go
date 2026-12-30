package tests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"vuathau/backend/internal/integration/ai"
	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Rà lỗi hồ sơ, ảnh, duyệt, tiền (14/12/2026). Mỗi test là 1 kịch bản người dùng gặp phải.

// roAI: AI giả đổi được kết quả giữa chừng.
type roAI struct {
	mu     sync.Mutex
	time   string
	addr   string
	inside bool
	images int // tổng số ảnh đã gửi AI
}

func (f *roAI) Enabled() bool { return true }

func (f *roAI) set(t, addr string, inside bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.time, f.addr, f.inside = t, addr, inside
}

func (f *roAI) ReadPhotos(_ context.Context, images [][]byte) (*ai.Read, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.images += len(images)
	r := &ai.Read{}
	for i := range images {
		r.Photos = append(r.Photos, ai.PhotoRead{Index: i, Time: f.time, Address: f.addr, IsSite: true, Inside: f.inside})
	}
	return r, nil
}

func (e *testEnv) roExec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.db.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func roOne[T any](t *testing.T, e *testEnv, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := e.db.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (e *testEnv) roAmount(t *testing.T, id int64) int64 {
	t.Helper()
	return roOne[int64](t, e, `SELECT amount FROM houses WHERE id = $1`, id)
}

func (e *testEnv) roDetail(t *testing.T, id int64, tok string) service.HouseDetail {
	t.Helper()
	r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", id), tok, nil)
	expectStatus(t, r, http.StatusOK)
	var d service.HouseDetail
	decodeData(t, r, &d)
	return d
}

func (e *testEnv) roReview(t *testing.T, id int64, tok, action string) {
	t.Helper()
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/review", id), tok,
		map[string]string{"action": action, "reason": "Ảnh mờ"}), http.StatusOK)
}

// roHouseAI: như newHouse nhưng chờ AI đọc xong mới gửi duyệt.
func (e *testEnv) roHouseAI(t *testing.T, ctv authData, n int, seed uint64, lat float64) int64 {
	t.Helper()
	files := make([][]byte, n)
	for i := range files {
		files[i] = photo(t, seed+uint64(i))
	}
	r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", files, map[string]string{"meta": cameraMeta(n, lat)})
	expectStatus(t, r, http.StatusCreated)
	var up uploadRes
	decodeData(t, r, &up)
	e.house.Wait()
	r = e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d", *up.HouseID), ctv.AccessToken, map[string]any{
		"address": "12 Lê Lợi", "floors": 3, "stage": model.Stages[1], "contractor_name": "Xây dựng ABC",
		"contractor_phone": "0901234567", "submit": true})
	if !strings.Contains(string(r.Raw), `"submitted":true`) {
		t.Fatalf("chưa gửi được: %s", r.Raw)
	}
	return *up.HouseID
}

func roTime(d time.Duration) string {
	return time.Now().Add(d).In(service.VN).Format("2006-01-02 15:04")
}

// Máy chủ khởi động lại giữa lúc AI đọc: hồ sơ không kẹt ở "AI đang kiểm tra ảnh".
func TestRAStuckAIResumes(t *testing.T) {
	t.Parallel()
	fa := &roAI{}
	e := newTestEnv(t, func(s *envSettings) { s.ai = fa })
	ctv := e.register(t, "CTV kẹt AI")
	r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{photo(t, 61000), photo(t, 61001)}, map[string]string{"meta": cameraMeta(2, 10.80)})
	var up uploadRes
	decodeData(t, r, &up)
	e.house.Wait()
	mess := e.roHouseAI(t, ctv, 5, 61100, 11.80)
	e.roExec(t, `UPDATE houses SET source = 'inbox' WHERE id = $1`, mess)
	e.roExec(t, `UPDATE photos SET ai_time = '' WHERE house_id = $1`, mess)
	e.roExec(t, `UPDATE houses SET ai_state = 'dang_doc'`)
	fa.set(roTime(-5*time.Hour), "", false)

	if err := e.house.ResumeAI(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.house.Wait()
	if s := roOne[string](t, e, `SELECT ai_state FROM houses WHERE id = $1`, *up.HouseID); s != model.AIDone {
		t.Fatalf("hồ sơ nháp còn kẹt: %q", s)
	}
	if n := roOne[int](t, e, `SELECT count(*) FROM houses WHERE ai_state = 'dang_doc'`); n != 0 {
		t.Fatalf("còn %d hồ sơ kẹt", n)
	}
	if n := roOne[int](t, e, `SELECT count(*) FROM photos WHERE house_id = $1 AND ai_time <> ''`, mess); n != 0 {
		t.Fatalf("AI đọc lại %d ảnh Messenger cũ", n)
	}
}

// Admin thêm ảnh: AI chỉ đọc ảnh vừa thêm (không đụng ảnh Messenger cũ), đọc xong tính lại tiền trừ khi đã sửa tay.
func TestRAAdminAddAIReadsOnlyNew(t *testing.T) {
	t.Parallel()
	fa := &roAI{}
	e := newTestEnv(t, func(s *envSettings) { s.ai = fa })
	ctv := e.register(t, "CTV thêm ảnh AI")
	admin := e.staff(t, model.RoleAdmin)
	add := func(id int64, seed uint64, meta bool) {
		t.Helper()
		f := map[string]string{}
		if meta {
			f["meta"] = cameraMeta(1, 10.80)
		}
		expectStatus(t, e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos/admin", id), admin.AccessToken, "files", [][]byte{photo(t, seed)}, f), http.StatusOK)
		e.house.Wait()
	}

	// hồ sơ Messenger: giờ chụp = giờ gửi tin, chưa từng qua AI
	mess := e.roHouseAI(t, ctv, 5, 62000, 10.80)
	e.roExec(t, `UPDATE houses SET source = 'inbox', scope = 'ngoai', scope_ai = '', ai_state = '' WHERE id = $1`, mess)
	e.roExec(t, `UPDATE photos SET is_site = NULL, ai_time = '' WHERE house_id = $1`, mess)
	before := e.roDetail(t, mess, admin.AccessToken)
	fa.set(roTime(-5*time.Hour), "", true)
	seen := fa.images
	add(mess, 62050, true)
	if n := roOne[int](t, e, `SELECT count(*) FROM photos WHERE house_id = $1 AND ai_time <> ''`, mess); n != 1 || fa.images-seen != 1 {
		t.Fatalf("AI ghi %d ảnh, nhận %d ảnh (chỉ được đọc 1 ảnh mới)", n, fa.images-seen)
	}
	if d := e.roDetail(t, mess, admin.AccessToken); d.Valid != before.Valid || d.House.Amount != d.Pay {
		t.Fatalf("hồ sơ Messenger: %d ảnh đạt (trước %d), tiền %d / %d", d.Valid, before.Valid, d.House.Amount, d.Pay)
	}

	// hồ sơ app 5 ảnh, 35.000đ: ảnh Zalo mất EXIF, AI đọc được giờ in -> đủ 6 ảnh, 50.000đ
	fa.set("", "", true)
	app := e.roHouseAI(t, ctv, 5, 62100, 12.80)
	hand := e.roHouseAI(t, ctv, 5, 62200, 13.80)
	if a := e.roAmount(t, app); a != 35000 {
		t.Fatalf("lúc gửi: %d", a)
	}
	e.roReview(t, hand, admin.AccessToken, "duyet")
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/amount", hand), admin.AccessToken,
		map[string]any{"amount": 42000, "reason": "thoả thuận"}), http.StatusOK)
	fa.set(roTime(-time.Hour), "12 Lê Lợi", true)
	add(app, 62150, false)
	if d := e.roDetail(t, app, admin.AccessToken); d.Valid != 6 || d.House.Amount != 50000 {
		t.Fatalf("sau khi AI đọc: %d ảnh đạt, %d", d.Valid, d.House.Amount)
	}
	add(hand, 62250, false)
	if a := e.roAmount(t, hand); a != 42000 {
		t.Fatalf("tiền sửa tay bị đổi: %d", a)
	}
}

// Sửa địa chỉ hồ sơ Messenger chờ duyệt đã lâu: tuổi ảnh tính tới lúc gửi, tiền không về 0; tiền sửa tay giữ nguyên.
func TestRAInboxEditAddressKeepsMoney(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV Messenger cũ")
	admin := e.staff(t, model.RoleAdmin)
	edit := func(id int64, addr string) {
		t.Helper()
		expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/info", id), admin.AccessToken, map[string]any{
			"address": addr, "floors": 3, "stage": model.Stages[1], "contractor_name": "Xây dựng ABC", "contractor_phone": "0901234567"}), http.StatusOK)
	}
	id := e.newHouse(t, ctv, 6, 63000, 10.80)
	// hồ sơ Messenger thật không có last_sent_at (chỉ CTV gửi từ app mới ghi, migration 047): mốc tuổi ảnh là submitted_at
	e.roExec(t, `UPDATE houses SET source = 'inbox', scope = 'trong_ngoai', submitted_at = NOW() - interval '40 days', last_sent_at = NULL
		WHERE id = $1`, id)
	e.roExec(t, `UPDATE photos SET exif_time = $2 WHERE house_id = $1`, id, roTime(-41*24*time.Hour))
	edit(id, "15 Nguyễn Huệ, Đà Nẵng")
	if d := e.roDetail(t, id, admin.AccessToken); d.Valid != 6 || d.House.Amount != 50000 {
		t.Fatalf("sau sửa địa chỉ: %d ảnh đạt, %d", d.Valid, d.House.Amount)
	}
	e.roReview(t, id, admin.AccessToken, "duyet")
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/amount", id), admin.AccessToken,
		map[string]any{"amount": 42000, "reason": "thoả thuận"}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/undo", id), admin.AccessToken, nil), http.StatusOK)
	edit(id, "17 Nguyễn Huệ, Đà Nẵng")
	if a := e.roAmount(t, id); a != 42000 {
		t.Fatalf("tiền sửa tay bị ghi đè: %d", a)
	}
}

// App rớt mạng lúc máy chủ đang lưu ảnh rồi gửi lại cùng request_id: chỉ 1 hồ sơ, đủ ảnh, không bộ ảnh nào bị xé đôi.
func TestRACreateInterrupted(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV rớt mạng")
	u := ctv.User
	a, b := photo(t, 64000), photo(t, 64001)
	ctx, drop := context.WithCancel(context.Background())
	defer drop()
	saving, resume := make(chan struct{}), make(chan struct{})
	first := []service.Upload{{Name: "1", Data: a}, service.LazyUpload("2", func() ([]byte, error) {
		drop() // app ngắt kết nối khi đã lưu ảnh 1
		close(saving)
		<-resume
		return b, nil
	})}
	type res struct {
		r   *service.UploadResult
		err error
	}
	create := func(ctx context.Context, fs []service.Upload) res {
		r, err := e.house.Create(ctx, &u, fs, cameraMeta(2, 10.80), "req-ra", 0)
		return res{r, err}
	}
	one, two := make(chan res, 1), make(chan res, 1)
	go func() { one <- create(ctx, first) }()
	<-saving
	go func() {
		two <- create(context.Background(), []service.Upload{{Name: "1", Data: a}, {Name: "2", Data: b}})
	}()
	select { // gửi lại trong lúc lượt đầu chưa xong: phải chờ
	case x := <-two:
		t.Errorf("gửi lại không chờ lượt đầu: %+v %v", x.r, x.err)
		close(resume)
	case <-time.After(500 * time.Millisecond):
		close(resume)
		x := <-two
		if x.err != nil || x.r.HouseID == nil {
			t.Errorf("gửi lại: %+v %v", x.r, x.err)
		}
	}
	<-one
	if n := roOne[int](t, e, `SELECT count(*) FROM houses WHERE ctv_id = $1`, u.ID); n != 1 {
		t.Fatalf("%d hồ sơ (muốn 1)", n)
	}
	if n := roOne[int](t, e, `SELECT count(*) FROM photos`); n != 2 {
		t.Fatalf("%d ảnh (muốn 2)", n)
	}
}

// Lượt tạo đầu lỗi thật (không đọc được file): không để lại nháp, gửi lại cùng request_id tạo được.
func TestRACreateFailedThenRetry(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	u := e.register(t, "CTV lỗi file").User
	bad := []service.Upload{{Name: "1", Data: photo(t, 64100)}, service.LazyUpload("2", func() ([]byte, error) { return nil, errors.New("hỏng") })}
	if _, err := e.house.Create(context.Background(), &u, bad, "", "req-x", 0); err == nil {
		t.Fatal("phải báo lỗi")
	}
	if n := roOne[int](t, e, `SELECT count(*) FROM houses`); n != 0 {
		t.Fatalf("còn %d nháp mồ côi", n)
	}
	r, err := e.house.Create(context.Background(), &u, []service.Upload{{Name: "1", Data: photo(t, 64100)}}, cameraMeta(1, 10.64), "req-x", 0)
	if err != nil || r.HouseID == nil {
		t.Fatalf("gửi lại: %+v %v", r, err)
	}
}

// Hoàn tác hồ sơ đã trả lại sau khi CTV xoá bớt ảnh: tiền tính theo ảnh còn lại.
func TestRAUndoReturnedReprices(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV bị trả lại")
	admin := e.staff(t, model.RoleAdmin)
	undo := func(id int64) apiResp {
		return e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/undo", id), admin.AccessToken, nil)
	}
	del := func(id int64, n int) {
		t.Helper()
		for _, p := range e.roDetail(t, id, ctv.AccessToken).Photos[:n] {
			expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/houses/%d/photos/%d", id, p.ID), ctv.AccessToken, nil), http.StatusOK)
		}
	}
	id := e.newHouse(t, ctv, 6, 65000, 10.80)
	e.roReview(t, id, admin.AccessToken, "tra_lai")
	del(id, 1)
	expectStatus(t, undo(id), http.StatusOK)
	if d := e.roDetail(t, id, admin.AccessToken); d.House.Status != model.StatusPending || d.House.Amount != 35000 || d.Pay != 35000 {
		t.Fatalf("hoàn tác: %s %d (theo ảnh %d)", d.House.Status, d.House.Amount, d.Pay)
	}
	// CTV xoá hết ảnh: không đưa về chờ duyệt được
	e.roReview(t, id, admin.AccessToken, "tra_lai")
	del(id, 5)
	expectStatus(t, undo(id), http.StatusConflict)
	// tiền admin sửa tay: giữ, báo rõ
	h2 := e.newHouse(t, ctv, 6, 65100, 11.80)
	e.roReview(t, h2, admin.AccessToken, "duyet")
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/amount", h2), admin.AccessToken,
		map[string]any{"amount": 42000, "reason": "thoả thuận"}), http.StatusOK)
	expectStatus(t, undo(h2), http.StatusOK)
	e.roReview(t, h2, admin.AccessToken, "tra_lai")
	r := undo(h2)
	expectStatus(t, r, http.StatusOK)
	if a := e.roAmount(t, h2); a != 42000 || !strings.Contains(string(r.Raw), "sửa tay") {
		t.Fatalf("tiền sửa tay: %d %s", a, r.Raw)
	}
}

// hookInbox: chạy hook 1 lần khi đồng bộ đang tải ảnh.
type hookInbox struct {
	*fakeInbox
	hook func()
}

func (f *hookInbox) Image(ctx context.Context, key string) ([]byte, error) {
	if h := f.hook; h != nil {
		f.hook = nil
		h()
	}
	return f.fakeInbox.Image(ctx, key)
}

// Kế toán chi trong lúc đồng bộ Messenger tải thêm ảnh: không đổi tiền hồ sơ đã chi.
func TestRASyncKeepsPaidAmount(t *testing.T) {
	t.Parallel()
	src := &hookInbox{fakeInbox: &fakeInbox{images: map[string][]byte{}}}
	e := newTestEnv(t, func(s *envSettings) { s.inbox = src })
	c := inbox.Contact{ID: "66666666-aaaa-4bbb-8ccc-000000000001", Name: "Anh Sáu", Phone: "0906666666"}
	src.add(t, "ra-1", c, 66000, 5, site("395 Bùi Thị Xuân, Bình Dương", "0943488882", "11.070510°N, 106.682880°E"))
	sync := func() {
		t.Helper()
		if _, err := e.house.SyncInbox(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	sync()
	id := roOne[int64](t, e, `SELECT id FROM houses WHERE ext_id = 'ra-1'`)
	e.roExec(t, `UPDATE houses SET scope = 'trong_ngoai' WHERE id = $1`, id)
	more := func(k string, seed uint64) {
		src.images[k] = photo(t, seed)
		src.logs[0].Images = append(src.logs[0].Images, inbox.Image{Key: k, Mime: "image/jpeg", SentAt: time.Now()})
		src.logs[0].UpdatedAt = src.logs[0].UpdatedAt.Add(time.Minute)
	}
	more("media/ra-1-6.jpg", 66050)
	src.hook = func() { e.roExec(t, `UPDATE houses SET status = 'da_chi' WHERE id = $1`, id) }
	sync()
	if a, n := e.roAmount(t, id), roOne[int](t, e, `SELECT count(*) FROM photos WHERE house_id = $1`, id); n != 6 || a != 35000 {
		t.Fatalf("hồ sơ đã chi: %d ảnh, tiền %d (muốn giữ 35.000)", n, a)
	}
}

// CTV xoá ảnh nháp: file đang dùng ở nhật ký nhà thầu không bị xoá theo.
func TestRADeletePhotoKeepsSharedFile(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	ctv := e.register(t, "CTV kiêm thầu")
	phone := e.newPhone()
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/nt", admin.AccessToken, map[string]string{"phone": phone, "name": "A", "company": "Xây dựng Chung"}), http.StatusOK)
	r := e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": phone})
	expectStatus(t, r, http.StatusOK)
	var nt authData
	decodeData(t, r, &nt)
	r = e.do(t, http.MethodPost, "/api/v1/nt/projects", nt.AccessToken, map[string]string{"name": "Nhà phố", "address": "12 Quang Trung, Gò Vấp"})
	expectStatus(t, r, http.StatusCreated)
	var cp struct {
		Project struct {
			ID int64 `json:"id"`
		} `json:"project"`
	}
	decodeData(t, r, &cp)

	shared, own, clip := photo(t, 67000), photo(t, 67001), fakeVideo(67, 64<<10)
	expectStatus(t, e.postLog(t, cp.Project.ID, nt.AccessToken, [][2]string{{"note", "x"}}, []string{"a.jpg"}, [][]byte{shared}), http.StatusCreated)
	// video cũ trong nhật ký nhà thầu (từ trước khi bỏ video 29/12/2026)
	e.roExec(t, `INSERT INTO nt_media (project_id, kind, sha256, mime, size) VALUES ($1, 'video', $2, 'video/mp4', $3)`,
		cp.Project.ID, e.videoFile(t, clip), len(clip))
	r = e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{shared, own}, map[string]string{"meta": cameraMeta(2, 10.80)})
	var up uploadRes
	decodeData(t, r, &up)
	id := *up.HouseID
	e.roExec(t, `INSERT INTO videos (house_id, sha256) VALUES ($1, $2)`, id, roSHA(clip))
	for _, p := range e.roDetail(t, id, ctv.AccessToken).Photos {
		expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/houses/%d/photos/%d", id, p.ID), ctv.AccessToken, nil), http.StatusOK)
	}
	for _, v := range e.roDetail(t, id, ctv.AccessToken).Videos {
		expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/houses/%d/videos/%d", id, v.ID), ctv.AccessToken, nil), http.StatusOK)
	}
	exists := func(dir string, b []byte) bool {
		_, err := os.Stat(filepath.Join(e.data, dir, roSHA(b)))
		return err == nil
	}
	if !exists("anh", shared) || !exists("video", clip) {
		t.Fatal("xoá ở nháp CTV làm mất ảnh / video trong nhật ký nhà thầu")
	}
	if exists("anh", own) {
		t.Fatal("ảnh không ai dùng phải được xoá")
	}
}

func roSHA(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Tách hồ sơ: hồ sơ gốc lấy lại toạ độ từ ảnh còn lại.
func TestRASplitMovesOrigin(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV tách")
	admin := e.staff(t, model.RoleAdmin)
	split := func(id int64, ids []int64) {
		t.Helper()
		expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/split", id), admin.AccessToken,
			map[string]any{"photos": ids, "address": "5 Lê Duẩn, Đà Nẵng"}), http.StatusOK)
	}
	build := func(seed uint64, lat float64, rest any) (int64, []int64) {
		t.Helper()
		id := e.newHouse(t, ctv, 6, seed, lat)
		ids := []int64{}
		for _, p := range e.roDetail(t, id, admin.AccessToken).Photos {
			ids = append(ids, p.ID)
		}
		min := roOne[int64](t, e, `SELECT min(id) FROM photos WHERE house_id = $1`, id)
		e.roExec(t, `UPDATE photos SET lat = $2, lng = CASE WHEN $2::float8 IS NULL THEN NULL ELSE 107.5 END WHERE house_id = $1 AND id >= $3`, id, rest, min+3)
		return id, []int64{min, min + 1, min + 2}
	}
	a, first := build(68000, 10.80, 12.5)
	split(a, first)
	if lat := roOne[float64](t, e, `SELECT COALESCE(lat, 0) FROM houses WHERE id = $1`, a); lat != 12.5 {
		t.Fatalf("toạ độ hồ sơ gốc: %v (muốn 12.5)", lat)
	}
	// ảnh còn lại không có GPS: không giữ toạ độ của công trình đã tách đi (bản đồ tra theo địa chỉ)
	b, first := build(68100, 11.80, nil)
	split(b, first)
	if !roOne[bool](t, e, `SELECT lat IS NULL AND lng IS NULL FROM houses WHERE id = $1`, b) {
		t.Fatal("hồ sơ gốc còn giữ toạ độ của ảnh đã tách")
	}
}

// Trang hồ sơ không hiện mã đăng nhập "mess_...": SĐT Messenger, hoặc trống.
func TestRAHouseHidesMessLogin(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV Mess")
	admin := e.staff(t, model.RoleAdmin)
	id := e.newHouse(t, ctv, 5, 69000, 10.80)
	for _, c := range []struct{ info, want string }{{`{}`, ""}, {`{"phone": "+84 707 578 999"}`, "0707578999"}} {
		e.roExec(t, `UPDATE users SET username = 'mess_abc', inbox_info = $2::jsonb WHERE id = $1`, ctv.User.ID, c.info)
		if d := e.roDetail(t, id, admin.AccessToken); d.House.CTVPhone != c.want {
			t.Fatalf("chi tiết: %q (muốn %q)", d.House.CTVPhone, c.want)
		}
		for _, p := range []string{"/api/v1/houses", "/api/v1/admin/queue"} {
			var l struct {
				Rows []model.House `json:"rows"`
			}
			decodeData(t, e.do(t, http.MethodGet, p, admin.AccessToken, nil), &l)
			if len(l.Rows) != 1 || l.Rows[0].CTVPhone != c.want {
				t.Fatalf("%s: %+v", p, l.Rows)
			}
		}
	}
}

// Ô tìm ở trang Hồ sơ và trang sale: không dấu, SĐT viết kiểu nào cũng ra, ký tự % _ là chữ thường.
func TestRASearch(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "Nguyễn Văn Đạt")
	admin := e.staff(t, model.RoleAdmin)
	h1 := e.newHouseP(t, ctv, 5, 70000, 10.80, "0901 234 567")
	h2 := e.newHouseP(t, ctv, 5, 70100, 11.80, "0901234567")
	e.roExec(t, `UPDATE houses SET contractor_phone = '+84901234567' WHERE id = $1`, h2) // dữ liệu cũ chưa đổi về 0
	e.roExec(t, `UPDATE houses SET address = 'Đường Trần Phú, Huế' WHERE id = $1`, h1)
	e.roExec(t, `UPDATE users SET username = 'mess_xyz', inbox_info = '{"phone": "+84 707 578 999"}' WHERE id = $1`, ctv.User.ID)
	found := func(path, q string) int {
		t.Helper()
		var l struct {
			Found int `json:"found"`
		}
		r := e.do(t, http.MethodGet, path+"?q="+url.QueryEscape(q), admin.AccessToken, nil)
		expectStatus(t, r, http.StatusOK)
		decodeData(t, r, &l)
		return l.Found
	}
	hs := fmt.Sprintf("HS%05d", h1)
	for q, want := range map[string]int{"nguyen van dat": 2, "NGUYỄN VĂN ĐẠT": 2, "duong tran phu": 1, "Trần Phú": 1, "0707578999": 2, "0707 578 999": 2,
		"0901.234.567": 2, "+84 901 234 567": 2, "84901234567": 2, "xay dung abc": 2, "%": 0, "_": 0, hs: 1} {
		if n := found("/api/v1/houses", q); n != want {
			t.Errorf("hồ sơ, tìm %q: %d (muốn %d)", q, n, want)
		}
	}
	for q, want := range map[string]int{"0901 234 567": 2, "+84901234567": 2, "0901.234.567": 2, hs: 1, strings.Replace(hs, "HS", "HS ", 1): 1,
		strings.Replace(hs, "HS", "hs-", 1): 1, fmt.Sprintf("#%d", h1): 1, "duong tran phu": 1, "xay dung": 2, "%": 0, "nguyen van dat": 0} {
		if n := found("/api/v1/sale/projects", q); n != want {
			t.Errorf("sale, tìm %q: %d (muốn %d)", q, n, want)
		}
	}
	// cùng SĐT viết 0 / +84: 1 nhà thầu
	var cs struct {
		Rows []struct {
			Key   string `json:"key"`
			Total int    `json:"total"`
		} `json:"rows"`
	}
	r := e.do(t, http.MethodGet, "/api/v1/sale/contractors", admin.AccessToken, nil)
	decodeData(t, r, &cs)
	if len(cs.Rows) != 1 || cs.Rows[0].Total != 2 || cs.Rows[0].Key != "0901234567" {
		t.Fatalf("nhà thầu: %s", r.Raw)
	}
	for _, k := range []string{"0901234567", "84901234567"} { // link cũ lưu khoá 84... vẫn mở được
		var l struct {
			Found int `json:"found"`
		}
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/sale/projects?contractor="+k, admin.AccessToken, nil), &l)
		if l.Found != 2 {
			t.Fatalf("khoá %s: %d công trình", k, l.Found)
		}
	}
}

// Bản đồ sale / công khai: 2 hồ sơ cùng công trình là 1 thẻ, số ở ô Tỉnh và ô CTV cũng là 1.
func TestRASaleMapCountsSites(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV hai lần")
	td := e.staff(t, model.RoleThamDinh) // hồ sơ chờ duyệt: sale không thấy, thẩm định thấy
	e.newHouseP(t, ctv, 5, 71000, 10.80, "0901234567")
	e.newHouseP(t, ctv, 5, 71100, 10.80005, "0988777666")
	for _, c := range []struct{ path, tok string }{{"/api/v1/sale/map", td.AccessToken}, {"/api/v1/public/map", ""}} {
		r := e.do(t, http.MethodGet, c.path, c.tok, nil)
		expectStatus(t, r, http.StatusOK)
		var m service.SaleMapData
		decodeData(t, r, &m)
		total := 0
		for _, p := range m.Provinces {
			total += p.Total
		}
		if len(m.Points) != 1 || total != 1 {
			t.Fatalf("%s: %d thẻ, ô Tỉnh cộng %d", c.path, len(m.Points), total)
		}
		for _, x := range m.CTVs {
			if x.Total != 1 {
				t.Fatalf("ô CTV: %+v", x)
			}
		}
	}
}

// Phiếu chi đã huỷ giữ tiền từng hồ sơ và khoản thưởng / trừ lúc lập, dù sau đó sửa tiền, xoá khoản thưởng.
func TestRACanceledBatchSnapshot(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV phiếu huỷ")
	kt, admin := e.staff(t, model.RoleKetoan), e.staff(t, model.RoleAdmin)
	for range 5 {
		e.roExec(t, `INSERT INTO houses (ctv_id, status, amount) VALUES ($1, 'da_duyet', 50000)`, ctv.User.ID)
	}
	e.roExec(t, `INSERT INTO adjustments (ctv_id, amount, note) VALUES ($1, 10000, 'thưởng')`, ctv.User.ID)
	r := e.do(t, http.MethodPost, "/api/v1/accounting/pay", kt.AccessToken, map[string]any{"items": []map[string]any{{"ctv_id": ctv.User.ID, "total": 260000}}})
	expectStatus(t, r, http.StatusOK)
	bid := roOne[int64](t, e, `SELECT max(id) FROM batches`)
	batch := fmt.Sprintf("/api/v1/batches/%d", bid)
	expectStatus(t, e.do(t, http.MethodPost, batch+"/cancel", kt.AccessToken, map[string]string{"reason": "nhầm"}), http.StatusOK)
	hid := roOne[int64](t, e, `SELECT min(id) FROM houses`)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/amount", hid), admin.AccessToken, map[string]any{"amount": 1000, "reason": "sửa"}), http.StatusOK)
	// xoá thưởng / trừ: admin, người kiểm duyệt (phân quyền v0.5: kế toán không)
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/adjustments/%d", roOne[int64](t, e, `SELECT id FROM adjustments`)), admin.AccessToken, nil), http.StatusOK)

	r = e.do(t, http.MethodGet, batch, kt.AccessToken, nil)
	var bd service.BatchDetail
	decodeData(t, r, &bd)
	var sum int64
	for _, h := range bd.Rows {
		sum += h.Amount
	}
	for _, a := range bd.Adjustments {
		sum += a.Amount
	}
	if len(bd.Rows) != 5 || len(bd.Adjustments) != 1 || bd.Adjustments[0].Note != "thưởng" || sum != bd.Total || bd.Total != 260000 {
		t.Fatalf("phiếu huỷ: cộng %d, tổng %d: %s", sum, bd.Total, r.Raw)
	}
}

// Cấu hình giá: thiếu / âm thì từ chối (không lưu thành 0đ); "chỉ chụp ngoài" = 0 lưu được; ô bản cũ không gửi thì giữ.
func TestRASettingsPrices(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	get := func() model.Settings {
		var s model.Settings
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/settings", admin.AccessToken, nil), &s)
		return s
	}
	old := get()
	put := func(want int, change map[string]any, drop ...string) {
		t.Helper()
		b := map[string]any{"price_min": 35000, "price_more": 50000, "min_photos": 5, "pay_min": 5, "dup_days": 30, "dup_radius_m": 50,
			"price_out": 35000, "video_bonus": 10000}
		for k, v := range change {
			b[k] = v
		}
		for _, k := range drop {
			delete(b, k)
		}
		expectStatus(t, e.do(t, http.MethodPut, "/api/v1/settings", admin.AccessToken, b), want)
	}
	put(http.StatusBadRequest, nil, "price_min")
	put(http.StatusBadRequest, nil, "price_more")
	put(http.StatusBadRequest, map[string]any{"price_min": nil})
	put(http.StatusBadRequest, map[string]any{"price_out": -1})
	if s := get(); s != old {
		t.Fatalf("cấu hình bị đổi: %+v", s)
	}
	put(http.StatusOK, nil, "price_out", "video_bonus")
	if s := get(); s != old {
		t.Fatalf("thiếu ô mới phải giữ giá trị cũ: %+v", s)
	}
	put(http.StatusOK, map[string]any{"price_out": 0})
	if s := get(); s.PriceOut != 0 {
		t.Fatalf("price_out = 0 không lưu: %+v", s)
	}
}

// Ảnh admin đã xoá: báo ngay lúc kiểm ảnh, không đợi tới lúc nộp.
func TestRACheckRemovedPhoto(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV ảnh bị xoá")
	admin := e.staff(t, model.RoleAdmin)
	id := e.newHouse(t, ctv, 5, 72000, 10.80)
	pid := roOne[int64](t, e, `SELECT min(id) FROM photos WHERE house_id = $1`, id)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/photos/%d/remove", id, pid), admin.AccessToken,
		map[string]string{"reason": "Ảnh mờ"}), http.StatusOK)
	r := e.upload(t, "/api/v1/photos/check", ctv.AccessToken, "file", [][]byte{photo(t, 72000)}, map[string]string{"meta": cameraMeta(1, 10.80)})
	if !strings.Contains(string(r.Raw), "admin xoá") {
		t.Fatalf("kiểm ảnh đã bị xoá: %s", r.Raw)
	}
}

// SĐT nhà thầu +84 đổi về 0; admin không lưu được SĐT sai dạng, hay giá trị đang che của chế độ "Ẩn thông tin".
func TestRAContractorPhoneAndMask(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV +84")
	admin := e.staff(t, model.RoleAdmin)
	id := e.newHouseP(t, ctv, 5, 73000, 10.80, "+84 901 234 567")
	phone := func() string { return roOne[string](t, e, `SELECT contractor_phone FROM houses WHERE id = $1`, id) }
	if p := phone(); p != "0901234567" {
		t.Fatalf("SĐT lưu: %q", p)
	}
	for _, c := range []struct {
		name, phone string
		want        int
	}{
		{"Nhà thầu NT-3FA9", "0901234567", http.StatusBadRequest}, {"NT-3FA9", "0901234567", http.StatusBadRequest},
		{"Xây dựng ABC", "•••• ••• •••", http.StatusBadRequest}, {"Xây •• ABC", "0901234567", http.StatusBadRequest},
		{"Xây dựng ABC", "12345", http.StatusBadRequest}, {"Công ty NT-Home", "+84988777666", http.StatusOK}, {"Công ty NT-Home", "", http.StatusOK},
	} {
		expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/info", id), admin.AccessToken, map[string]any{
			"address": "12 Lê Lợi", "floors": 3, "stage": model.Stages[1], "contractor_name": c.name, "contractor_phone": c.phone}), c.want)
		if c.phone == "+84988777666" && phone() != "0988777666" {
			t.Fatalf("admin sửa SĐT: %q", phone())
		}
	}
}
