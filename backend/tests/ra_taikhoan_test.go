package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"vuathau/backend/internal/integration/dezontech"
	"vuathau/backend/internal/integration/geo"
	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/middleware"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/token"
)

// Rà lỗi 14/12/2026: tài khoản, phiên, đồng bộ Messenger, dự án nhà thầu.

// breakDB: từ giờ lệnh op (INSERT / UPDATE) trên bảng table báo lỗi khi đúng cond (như mất DB giữa chừng);
// gọi hàm trả về để hết lỗi.
func (e *testEnv) breakDB(t *testing.T, table, op, cond string) (fix func()) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`CREATE OR REPLACE FUNCTION ra_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
			IF ` + cond + ` THEN RAISE EXCEPTION 'DB lỗi giả'; END IF; RETURN NEW; END $$`,
		fmt.Sprintf(`CREATE TRIGGER ra_fail BEFORE %s ON %s FOR EACH ROW EXECUTE FUNCTION ra_fail()`, op, table),
	} {
		if _, err := e.db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return func() {
		if _, err := e.db.Exec(ctx, `DROP TRIGGER ra_fail ON `+table); err != nil {
			t.Fatal(err)
		}
	}
}

func (e *testEnv) syncInbox(t *testing.T, tok string) {
	t.Helper()
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/inbox/sync", tok, nil), http.StatusOK)
}

// Đồng bộ Messenger đứt giữa chừng (đã nhận ảnh, chưa gửi duyệt): lượt sau làm tiếp, không xoá hồ sơ cùng ảnh.
func TestInboxResumeAfterFailure(t *testing.T) {
	t.Parallel()
	for name, f := range map[string][3]string{
		"lúc gửi duyệt":    {"houses", "UPDATE", `NEW.status = 'cho_duyet'`},
		"lúc đánh dấu ảnh": {"inbox_media", "INSERT", "TRUE"},
		"mới lưu 2 ảnh":    {"photos", "INSERT", `(SELECT count(*) FROM photos) >= 2`},
	} {
		t.Run(name, func(t *testing.T) {
			src := &fakeInbox{images: map[string][]byte{}}
			e := newTestEnv(t, func(s *envSettings) { s.inbox = src })
			admin := e.staff(t, model.RoleAdmin)
			src.add(t, "ra-1", inbox.Contact{ID: "ra000000-aaaa-4bbb-8ccc-000000000001", Name: "Anh Đứt", Phone: "0901230001"}, 41000, 5,
				site("12 Lê Lợi, Huế", "0911222333", "16.463713°N, 107.590866°E"))
			fix := e.breakDB(t, f[0], f[1], f[2])
			e.syncInbox(t, admin.AccessToken)
			fix()
			e.syncInbox(t, admin.AccessToken)
			var st, addr string
			var n int
			var amount int64
			if err := e.db.QueryRow(context.Background(), `SELECT status, address, amount, (SELECT count(*) FROM photos p WHERE p.house_id = h.id)
				FROM houses h WHERE ext_id = 'ra-1'`).Scan(&st, &addr, &amount, &n); err != nil {
				t.Fatalf("hồ sơ mất: %v", err)
			}
			if st != model.StatusPending || n != 5 || addr == "" || amount == 0 {
				t.Fatalf("hồ sơ: %s %q %d ảnh %dđ", st, addr, n, amount)
			}
		})
	}
}

// photoInbox: nguồn có cả tin ảnh lẻ (chatbot không ghi hồ sơ).
type photoInbox struct {
	*fakeInbox
	msgs []inbox.PhotoMessage
	gate func() // gọi mỗi lần tải ảnh
}

func (p *photoInbox) PhotoMessages(_ context.Context, _, at time.Time, id string, _ int) ([]inbox.PhotoMessage, error) {
	out := []inbox.PhotoMessage{}
	for _, m := range p.msgs {
		if m.SentAt.After(at) || (m.SentAt.Equal(at) && m.ID > id) {
			out = append(out, m)
		}
	}
	return out, nil
}

func (p *photoInbox) Image(ctx context.Context, key string) ([]byte, error) {
	if p.gate != nil {
		p.gate()
	}
	return p.fakeInbox.Image(ctx, key)
}

// Ảnh lẻ: đứt trước khi gửi duyệt thì hồ sơ không kẹt ở nháp.
func TestInboxLooseResume(t *testing.T) {
	t.Parallel()
	for name, f := range map[string][3]string{
		"lúc gửi duyệt":    {"houses", "UPDATE", `NEW.status = 'cho_duyet'`},
		"lúc đánh dấu ảnh": {"inbox_media", "INSERT", "TRUE"},
	} {
		t.Run(name, func(t *testing.T) {
			src := &photoInbox{fakeInbox: &fakeInbox{images: map[string][]byte{}}}
			m := inbox.PhotoMessage{ID: "ra-tin-1", ConvID: "c1", SentAt: time.Now().Add(-10 * time.Hour),
				Contact: inbox.Contact{ID: "ra000000-aaaa-4bbb-8ccc-000000000002", Name: "Chị Lẻ", Phone: "0901230002"}}
			for i := range 4 {
				k := fmt.Sprintf("m/ra-%d.jpg", i)
				src.images[k] = photo(t, uint64(41100+i))
				m.Images = append(m.Images, inbox.Image{Key: k, Mime: "image/jpeg", SentAt: m.SentAt})
			}
			src.msgs = []inbox.PhotoMessage{m}
			e := newTestEnv(t, func(s *envSettings) { s.inbox = src })
			admin := e.staff(t, model.RoleAdmin)
			fix := e.breakDB(t, f[0], f[1], f[2])
			e.syncInbox(t, admin.AccessToken)
			fix()
			e.syncInbox(t, admin.AccessToken)
			e.syncInbox(t, admin.AccessToken)
			var st, warn string
			var n, houses int
			if err := e.db.QueryRow(context.Background(), `SELECT status, dup, (SELECT count(*) FROM photos p WHERE p.house_id = h.id),
				(SELECT count(*) FROM houses) FROM houses h WHERE ext_id = 'msg:ra-tin-1'`).Scan(&st, &warn, &n, &houses); err != nil {
				t.Fatalf("hồ sơ: %v", err)
			}
			if st != model.StatusPending || n != 4 || houses != 1 || !strings.Contains(warn, "Chờ phân loại") {
				t.Fatalf("hồ sơ ảnh lẻ: %s %q %d ảnh, %d hồ sơ", st, warn, n, houses)
			}
		})
	}
}

// Admin bấm "Đồng bộ ngay" rồi đóng trang: lượt đồng bộ vẫn chạy xong.
func TestInboxSyncSurvivesClosedPage(t *testing.T) {
	t.Parallel()
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	src := &photoInbox{fakeInbox: &fakeInbox{images: map[string][]byte{}}, gate: func() {
		once.Do(func() { close(started); <-release })
	}}
	e := newTestEnv(t, func(s *envSettings) { s.inbox = src })
	admin := e.staff(t, model.RoleAdmin)
	src.add(t, "ra-2", inbox.Contact{ID: "ra000000-aaaa-4bbb-8ccc-000000000003", Name: "Anh Đóng", Phone: "0901230003"}, 41200, 4,
		site("12 Lê Lợi, Huế", "0911222333", ""))
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, e.srv.URL+"/api/v1/admin/inbox/sync", nil)
	req.Header.Set("Authorization", "Bearer "+admin.AccessToken)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if r, err := http.DefaultClient.Do(req); err == nil {
			_ = r.Body.Close()
		}
	}()
	<-started
	cancel()
	<-done
	time.Sleep(200 * time.Millisecond) // máy chủ nhận ra trình duyệt đã đi
	close(release)
	st := ""
	for range 100 {
		_ = e.db.QueryRow(context.Background(), `SELECT status FROM houses WHERE ext_id = 'ra-2'`).Scan(&st)
		if st == model.StatusPending {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("đóng trang làm đứt đồng bộ: %q", st)
}

// CTV xoá tài khoản: hồ sơ Messenger gửi sau đó vào tài khoản đăng ký lại, không vào tài khoản đã xoá;
// đọc lùi các bản ghi trước lúc xoá không tự tạo lại tài khoản.
func TestInboxDeletedAccount(t *testing.T) {
	t.Parallel()
	src := &fakeInbox{images: map[string][]byte{}}
	e := newTestEnv(t, func(s *envSettings) { s.inbox = src })
	ctx := context.Background()
	admin := e.staff(t, model.RoleAdmin)
	old := e.register(t, "CTV sẽ xoá")
	phone := old.User.Username
	c := inbox.Contact{ID: "ra000000-aaaa-4bbb-8ccc-000000000004", Name: "CTV Messenger", Phone: phone,
		Profile: map[string]string{"so_tai_khoan": "Vietcombank 0123456789 TRAN VAN A"}}
	src.add(t, "ra-3", c, 41300, 4, site("12 Lê Lợi, Huế", "0911222333", ""))
	src.add(t, "ra-3b", c, 41350, 0, site("chưa có ảnh", "", ""))
	src.logs[0].UpdatedAt, src.logs[1].UpdatedAt = time.Now().Add(-time.Minute), time.Now().Add(-time.Minute+time.Millisecond)
	e.syncInbox(t, admin.AccessToken)
	expectStatus(t, e.do(t, http.MethodDelete, "/api/v1/me", old.AccessToken, nil), http.StatusOK)

	users := func() (n int) {
		_ = e.db.QueryRow(ctx, `SELECT count(*) FROM users WHERE role = 'ctv'`).Scan(&n)
		return n
	}
	before := users()
	e.syncInbox(t, admin.AccessToken)
	if n := users(); n != before {
		t.Fatalf("đồng bộ lại bản ghi cũ tạo lại tài khoản đã xoá: %d -> %d", before, n)
	}

	r := e.do(t, http.MethodPost, "/api/v1/auth/register", "", ctvBody("CTV quay lại", phone))
	expectStatus(t, r, http.StatusCreated)
	var nu authData
	decodeData(t, r, &nu)
	src.add(t, "ra-4", c, 41400, 4, site("20 Trần Phú, Huế", "0911222444", ""))
	src.logs[2].UpdatedAt = time.Now().Add(time.Second)
	e.syncInbox(t, admin.AccessToken)
	var ctv int64
	var bank string
	if err := e.db.QueryRow(ctx, `SELECT ctv_id FROM houses WHERE ext_id = 'ra-4'`).Scan(&ctv); err != nil || ctv != nu.User.ID {
		t.Fatalf("hồ sơ mới vào tài khoản #%d, muốn #%d: %v", ctv, nu.User.ID, err)
	}
	_ = e.db.QueryRow(ctx, `SELECT bank FROM users WHERE id = $1`, old.User.ID).Scan(&bank)
	if bank != "" {
		t.Fatalf("ghi lại ngân hàng vào tài khoản đã xoá: %q", bank)
	}

	// tài khoản xoá trước bản sửa này: vẫn còn ghép Messenger
	if _, err := e.db.Exec(ctx, `UPDATE users SET inbox_contact = NULL WHERE id = $1`, nu.User.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(ctx, `UPDATE users SET inbox_contact = $2 WHERE id = $1`, old.User.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	src.add(t, "ra-5", c, 41500, 4, site("30 Hùng Vương, Huế", "0911222555", ""))
	src.logs[3].UpdatedAt = time.Now().Add(2 * time.Second)
	e.syncInbox(t, admin.AccessToken)
	if err := e.db.QueryRow(ctx, `SELECT ctv_id FROM houses WHERE ext_id = 'ra-5'`).Scan(&ctv); err != nil || ctv != nu.User.ID {
		t.Fatalf("ghép cũ: hồ sơ vào #%d, muốn #%d: %v", ctv, nu.User.ID, err)
	}
}

// DB lỗi tạm thời: 503 (app giữ phiên), không phải 401 (app xoá phiên). Tài khoản không còn: 401.
func TestSessionDBErrorKeepsLogin(t *testing.T) {
	t.Parallel()
	tok, err := token.Generate(testSecret, 7, 0, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	e := newTestEnv(t)
	code := func(lookup middleware.UserLookup) int {
		h := middleware.Auth(testSecret)(middleware.Session(lookup)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	if c := code(func(context.Context, int64) (*model.User, error) { return nil, errors.New("hết kết nối") }); c != http.StatusServiceUnavailable {
		t.Fatalf("DB lỗi: %d", c)
	}
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/me", mustSignToken(t, testSecret, 999999), nil), http.StatusUnauthorized)
}

// Khách nhắn bot "gửi sau": không coi là tài khoản nhận tiền, CTV tự nhập được trong app. Thiếu tên chủ: giữ chữ khách gửi.
func TestInboxBankFreeText(t *testing.T) {
	t.Parallel()
	src := &fakeInbox{images: map[string][]byte{}, people: map[string]inbox.ContactInfo{}}
	e := newTestEnv(t, func(s *envSettings) { s.inbox = src })
	ctx := context.Background()
	admin := e.staff(t, model.RoleAdmin)
	later := inbox.Contact{ID: "ra000000-aaaa-4bbb-8ccc-000000000005", Name: "Để Sau", Phone: "0901230005", Profile: map[string]string{"so_tai_khoan": "gửi sau nhé"}}
	noOwner := inbox.Contact{ID: "ra000000-aaaa-4bbb-8ccc-000000000006", Name: "Thiếu Tên", Phone: "0901230006", Profile: map[string]string{"so_tai_khoan": "Vietcombank 0123456789"}}
	src.add(t, "ra-6", later, 41600, 0, site("Huế", "", ""))
	src.add(t, "ra-7", noOwner, 41700, 0, site("Huế", "", ""))
	e.syncInbox(t, admin.AccessToken)
	bank := func(login string) (b string) {
		_ = e.db.QueryRow(ctx, `SELECT bank FROM users WHERE username = $1`, login).Scan(&b)
		return b
	}
	if b := bank("0901230005"); b != "" {
		t.Fatalf("chữ tự do thành tài khoản ngân hàng: %q", b)
	}
	if b := bank("0901230006"); !strings.Contains(b, "0123456789") {
		t.Fatalf("mất số tài khoản khách gửi: %q", b)
	}
	// dữ liệu cũ đã dính chữ tự do: CTV vẫn nhập được; đã có số tài khoản thì vẫn phải nhờ admin
	if _, err := e.db.Exec(ctx, `UPDATE users SET bank = 'gửi sau nhé' WHERE username = '0901230005'`); err != nil {
		t.Fatal(err)
	}
	save := func(phone string) apiResp {
		r := e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": phone, "as": model.RoleCTV})
		expectStatus(t, r, http.StatusOK)
		var a authData
		decodeData(t, r, &a)
		return e.do(t, http.MethodPut, "/api/v1/me/bank", a.AccessToken, map[string]string{"bank_name": "Vietcombank", "bank_no": "9876543210", "bank_owner": "NGUYEN VAN B"})
	}
	expectStatus(t, save("0901230005"), http.StatusOK)
	expectStatus(t, save("0901230006"), http.StatusForbidden)
}

// Nhân viên thêm bằng +84...: đăng nhập được bằng mọi cách viết số.
func TestAddStaffPhone84(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/staff", admin.AccessToken,
		map[string]string{"login": "+84912000841", "name": "Kế toán", "role": model.RoleKetoan, "password": "matkhau-dai"}), http.StatusCreated)
	for _, l := range []string{"0912000841", "+84912000841", "0912 000 841"} {
		e.login(t, l, "matkhau-dai")
	}
}

// Đổi vai trò: token cũ ở máy khác hết hiệu lực (401, app đăng nhập lại) thay vì kẹt 403 ở giao diện cũ.
func TestSwitchRoleEndsOldSessions(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV hai máy")
	r := e.do(t, http.MethodPost, "/api/v1/auth/switch-role", ctv.AccessToken, map[string]string{"role": model.RoleNhaThau, "company": "Cty Hai Máy"})
	expectStatus(t, r, http.StatusOK)
	var nt authData
	decodeData(t, r, &nt)
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/nt/home", nt.AccessToken, nil), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/ctv/home", ctv.AccessToken, nil), http.StatusUnauthorized)
}

// fakeSearch: "Lê Lợi" ra TP.HCM trước rồi mới tới Đà Nẵng; down: dịch vụ lỗi.
type fakeSearch struct {
	mu   sync.Mutex
	down bool
}

func (g *fakeSearch) Address(context.Context, float64, float64) (string, error) { return "", nil }
func (g *fakeSearch) Search(_ context.Context, _ string) ([]geo.Place, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.down {
		return nil, errors.New("mất mạng")
	}
	return []geo.Place{{Name: "Lê Lợi, TP.HCM", Lat: 10.7735, Lng: 106.7010}, {Name: "Lê Lợi, Đà Nẵng", Lat: 16.0740, Lng: 108.2200}}, nil
}

// Khách hàng: chỉ nhận điểm đúng tỉnh; dịch vụ bản đồ lỗi thì tạm ở tâm tỉnh, lượt sau tra lại.
func TestCustomerGeocodeProvince(t *testing.T) {
	t.Parallel()
	g := &fakeSearch{down: true}
	fl := &fakeLeads{leads: []dezontech.Lead{lead(t, `{"id":"R1","name":"Khách Đà Nẵng","address":"12 Lê Lợi","geo":{"kv":"Hải Châu","tinh":"Đà Nẵng"}}`)}}
	e := newTestEnv(t, func(s *envSettings) { s.leads, s.geo = fl, g })
	ctx := context.Background()
	pos := func() (lat, lng *float64) {
		t.Helper()
		if _, err := e.house.SyncCustomers(ctx); err != nil {
			t.Fatal(err)
		}
		if err := e.db.QueryRow(ctx, `SELECT lat, lng FROM customers WHERE ext_id = 'R1'`).Scan(&lat, &lng); err != nil {
			t.Fatal(err)
		}
		return lat, lng
	}
	if lat, _ := pos(); lat == nil || *lat == 16.0740 {
		t.Fatalf("bản đồ lỗi: muốn tạm ở tâm tỉnh, có %v", lat)
	}
	g.mu.Lock()
	g.down = false
	g.mu.Unlock()
	if lat, lng := pos(); lat == nil || *lat != 16.0740 || *lng != 108.2200 {
		t.Fatalf("muốn Lê Lợi ở Đà Nẵng, có %v %v", lat, lng)
	}
}

// Cùng SĐT vừa có dòng form Lark vừa tự đăng ký trong app: admin vẫn xác minh được dòng trong app.
func TestVerifyAppWithLarkRow(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctx := context.Background()
	admin := e.staff(t, model.RoleAdmin)
	for i, rec := range []string{"lark-a", "app-b", "lark-c"} {
		if _, err := e.db.Exec(ctx, `INSERT INTO contractors (lark_record, name, phone, joined_at) VALUES ($1, 'Xây dựng Hai Dòng', '0901230010', NOW() - make_interval(days => $2))`, rec, i); err != nil {
			t.Fatal(err)
		}
	}
	pending := func() bool {
		r := e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": "0901230011", "as": model.RoleNhaThau})
		expectStatus(t, r, http.StatusOK)
		var d struct {
			Pending bool `json:"nt_pending"`
		}
		decodeData(t, r, &d)
		return d.Pending
	}
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/contractors/0901230010/verify", admin.AccessToken, map[string]string{}), http.StatusOK)
	ntLogin(t, e, "0901230010")
	// 1 trong các dòng cùng số đã xác minh: không báo "đang xác minh"
	for i, v := range []bool{false, true, false} {
		if _, err := e.db.Exec(ctx, `INSERT INTO contractors (lark_record, name, phone, verified, joined_at) VALUES ($1, 'Ba Dòng', '0901230011', $2, NOW() - make_interval(days => $3))`,
			fmt.Sprintf("p-%d", i), v, i); err != nil {
			t.Fatal(err)
		}
	}
	if pending() {
		t.Fatal("đã có dòng xác minh mà vẫn báo đang xác minh")
	}
}

// Danh sách CTV: gõ không dấu vẫn ra tên có dấu; % và _ là chữ thường, không phải ký tự đại diện.
func TestCTVListSearchNoAccent(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	e.register(t, "Nguyễn Đình Ước")
	e.register(t, "Trần Văn B")
	find := func(q string) int {
		t.Helper()
		r := e.do(t, http.MethodGet, "/api/v1/ctvs?q="+q, admin.AccessToken, nil)
		expectStatus(t, r, http.StatusOK)
		var d struct {
			Found int `json:"found"`
		}
		decodeData(t, r, &d)
		return d.Found
	}
	for q, want := range map[string]int{"nguyen+dinh+uoc": 1, "NGUY%E1%BB%84N": 1, "%C4%91%C3%ACnh": 1, "%25": 0, "_": 0, "khongco": 0, "van+b": 1} {
		if n := find(q); n != want {
			t.Errorf("tìm %q: %d, muốn %d", q, n, want)
		}
	}
}

type raProject struct {
	Project struct {
		ID         int64      `json:"id"`
		Name       string     `json:"name"`
		Address    string     `json:"address"`
		Province   string     `json:"province"`
		Ward       string     `json:"ward"`
		Street     string     `json:"street"`
		Kind       string     `json:"kind"`
		Status     string     `json:"status"`
		Progress   int        `json:"progress"`
		Lat        *float64   `json:"lat"`
		FinishedOn *time.Time `json:"finished_on"`
	} `json:"project"`
}

func (e *testEnv) contractor(t *testing.T) (tok string, uid int64) {
	t.Helper()
	admin := e.staff(t, model.RoleAdmin)
	phone := e.newPhone()
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/nt", admin.AccessToken, map[string]string{"phone": phone, "name": "A", "company": "Xây dựng Rà Lỗi"}), http.StatusOK)
	tok = ntLogin(t, e, phone)
	_ = e.db.QueryRow(context.Background(), `SELECT id FROM users WHERE username = $1`, phone).Scan(&uid)
	return tok, uid
}

// PUT dự án: thiếu trường = giữ nguyên; dự án từ công trình CTV không mất số nhà, đường, toạ độ khi lưu form.
func TestProjectUpdateKeepsOmitted(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctx := context.Background()
	tok, uid := e.contractor(t)
	put := func(id int64, body map[string]any) raProject {
		t.Helper()
		r := e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/nt/projects/%d", id), tok, body)
		expectStatus(t, r, http.StatusOK)
		var p raProject
		decodeData(t, r, &p)
		return p
	}
	// như ClaimSite: địa chỉ 1 dòng, có tỉnh, chưa có phường / đường
	claimed := func() (id int64) {
		t.Helper()
		if err := e.db.QueryRow(ctx, `INSERT INTO nt_projects (user_id, name, address, province, lat, lng) VALUES
			($1, '20 Nguyễn Thiện Thành', '20 Nguyễn Thiện Thành, Phường Thủ Thiêm, Thành phố Thủ Đức, TP. Hồ Chí Minh', 'TP. Hồ Chí Minh', 10.78, 106.72)
			RETURNING id`, uid).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	id := claimed()
	if p := put(id, map[string]any{"progress": 35}).Project; p.Progress != 35 || !strings.HasPrefix(p.Address, "20 Nguyễn Thiện Thành, Phường Thủ Thiêm") ||
		p.Lat == nil || p.Name != "20 Nguyễn Thiện Thành" {
		t.Fatalf("chỉ đổi tiến độ: %+v", p)
	}
	// form app cũ: bắt chọn phường, ô đường trống (máy chủ chưa tách) vẫn gửi lên
	form := map[string]any{"name": "Nhà anh Hưng", "province": "TP. Hồ Chí Minh", "ward": "Phường An Khánh", "street": "", "kind": "Nhà phố",
		"status": "dang_thi_cong", "progress": 40}
	p := put(id, form).Project
	if p.Address != "20 Nguyễn Thiện Thành, Phường An Khánh, TP. Hồ Chí Minh" || p.Street != "20 Nguyễn Thiện Thành" || p.Lat == nil || *p.Lat != 10.78 {
		t.Fatalf("lưu form mất số nhà / toạ độ: %+v", p)
	}
	// đã tách đường: xoá trống ô đường là chủ ý
	if p = put(id, form).Project; p.Street != "" || p.Address != "Phường An Khánh, TP. Hồ Chí Minh" {
		t.Fatalf("xoá ô đường: %+v", p)
	}
	// PATCH từng trường
	if p = put(id, map[string]any{"street": "5 Trần Não"}).Project; p.Address != "5 Trần Não, Phường An Khánh, TP. Hồ Chí Minh" || p.Kind != "Nhà phố" || p.Progress != 40 {
		t.Fatalf("chỉ đổi đường: %+v", p)
	}
	if p = put(id, map[string]any{"kind": ""}).Project; p.Kind != "" || p.Street != "5 Trần Não" {
		t.Fatalf("bỏ chọn loại: %+v", p)
	}
	// nút đổi tình trạng của app mới: tỉnh / phường / đường trống kèm địa chỉ 1 dòng đang có
	if p = put(id, map[string]any{"name": p.Name, "address": p.Address, "province": "", "ward": "", "street": "", "kind": "", "status": "hoan_thanh"}).Project; p.Street != "5 Trần Não" || p.Ward != "Phường An Khánh" || p.Status != "hoan_thanh" {
		t.Fatalf("đổi tình trạng: %+v", p)
	}
	// đổi sang tỉnh khác: ghim cũ không còn đúng
	id = claimed()
	if p = put(id, map[string]any{"province": "Hà Nội", "ward": "Phường Ba Đình"}).Project; p.Lat != nil {
		t.Fatalf("đổi tỉnh vẫn giữ ghim cũ: %+v", p)
	}
	// phường không thuộc tỉnh
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/nt/projects/%d", id), tok, map[string]any{"ward": "Phường An Khánh"}), http.StatusBadRequest)
}

// Dự án đã hoàn thành: lưu lại không đổi năm thì giữ ngày hoàn thành.
func TestProjectKeepsFinishedDate(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctx := context.Background()
	tok, uid := e.contractor(t)
	year := time.Now().Year() - 1
	var id int64
	if err := e.db.QueryRow(ctx, `INSERT INTO nt_projects (user_id, name, address, status, progress, started_on, finished_on) VALUES
		($1, 'Nhà đã xong', '1 Lê Lợi', 'hoan_thanh', 100, make_date($2 - 1, 1, 1), make_date($2, 6, 15)) RETURNING id`, uid, year).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		body map[string]any
		want string
	}{
		{map[string]any{"name": "Nhà đã xong 2", "status": "hoan_thanh", "finished_year": year}, fmt.Sprintf("%d-06-15", year)},
		{map[string]any{"name": "Nhà đã xong 3"}, fmt.Sprintf("%d-06-15", year)},
		{map[string]any{"finished_year": year - 1}, fmt.Sprintf("%d-12-31", year-1)},
	} {
		expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/nt/projects/%d", id), tok, c.body), http.StatusOK)
		var got string
		_ = e.db.QueryRow(ctx, `SELECT finished_on::text FROM nt_projects WHERE id = $1`, id).Scan(&got)
		if got != c.want {
			t.Fatalf("%v: ngày hoàn thành %s, muốn %s", c.body, got, c.want)
		}
	}
}

// Ảnh đã lên, video lỗi, nhà thầu sửa ghi chú rồi gửi tiếp: lưu ghi chú mới.
func TestLogRetrySavesNote(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	tok, uid := e.contractor(t)
	var pid int64
	if err := e.db.QueryRow(context.Background(), `INSERT INTO nt_projects (user_id, name) VALUES ($1, 'Nhà ghi chú') RETURNING id`, uid).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	type res struct {
		Log struct {
			ID   int64  `json:"id"`
			Note string `json:"note"`
		} `json:"log"`
	}
	send := func(fields [][2]string, name string, file []byte) res {
		t.Helper()
		names, files := []string{name}, [][]byte{file}
		if file == nil {
			names, files = nil, nil
		}
		r := e.postLog(t, pid, tok, fields, names, files)
		expectStatus(t, r, http.StatusCreated)
		var x res
		decodeData(t, r, &x)
		var saved string
		_ = e.db.QueryRow(context.Background(), `SELECT note FROM nt_logs WHERE id = $1`, x.Log.ID).Scan(&saved)
		if saved != x.Log.Note {
			t.Fatalf("trả %q nhưng lưu %q", x.Log.Note, saved)
		}
		return x
	}
	img, vid := photo(t, 41801), fakeVideo(41, 4096)
	first := send([][2]string{{"note", "Đổ sàn"}}, "a.jpg", img)
	lid := fmt.Sprint(first.Log.ID)
	for _, c := range []struct {
		fields [][2]string
		name   string
		file   []byte
		want   string
	}{
		{[][2]string{{"log", lid}, {"note", "Đổ sàn tầng 2"}}, "v.mp4", vid, "Đổ sàn tầng 2"},
		{[][2]string{{"log", lid}, {"note", "Sửa lần nữa"}}, "v.mp4", vid, "Sửa lần nữa"}, // video đã nhận, gửi lại
		{[][2]string{{"log", lid}}, "v2.mp4", fakeVideo(42, 4096), "Sửa lần nữa"},         // không gửi ô note: giữ
		{[][2]string{{"note", "App cũ gửi lại cả bộ"}}, "a.jpg", img, "App cũ gửi lại cả bộ"},
		{[][2]string{{"note", ""}}, "a.jpg", img, "App cũ gửi lại cả bộ"},
		{[][2]string{{"log", lid}, {"note", "Chỉ sửa chữ"}}, "", nil, "Chỉ sửa chữ"}, // bỏ video lỗi, chỉ còn ghi chú
	} {
		if x := send(c.fields, c.name, c.file); x.Log.ID != first.Log.ID || x.Log.Note != c.want {
			t.Fatalf("%v: %+v, muốn %q", c.fields, x.Log, c.want)
		}
	}
}

// Khám phá: 2 dự án cùng tên của 1 nhà thầu đều hiện; bộ lọc Gần tôi không bị 400 nhật ký nơi khác đẩy ra.
func TestExploreSameNameAndFilter(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctx := context.Background()
	tok, uid := e.contractor(t)
	for i := range 2 {
		if _, err := e.db.Exec(ctx, `WITH p AS (INSERT INTO nt_projects (user_id, name, lat, lng) VALUES ($1, 'Nhà phố', $2, 108.22) RETURNING id)
			INSERT INTO nt_logs (project_id, note, taken_at) SELECT id, 'gần', NOW() - INTERVAL '2 days' FROM p`, uid, 16.07+float64(i)*0.01); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.db.Exec(ctx, `WITH p AS (INSERT INTO nt_projects (user_id, name, lat, lng) VALUES ($1, 'Nhà xa', 10.78, 106.7) RETURNING id)
		INSERT INTO nt_logs (project_id, note, taken_at) SELECT id, 'xa', NOW() - INTERVAL '1 day' FROM p, generate_series(1, 450)`, uid); err != nil {
		t.Fatal(err)
	}
	r := e.do(t, http.MethodGet, "/api/v1/nt/explore?filter=near&lat=16.07&lng=108.22", tok, nil)
	expectStatus(t, r, http.StatusOK)
	if n := strings.Count(string(r.Raw), `"Nhà phố"`); n != 2 {
		t.Fatalf("Khám phá gần tôi: %d dự án, muốn 2: %s", n, r.Raw)
	}
}
