package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"vuathau/backend/internal/model"
)

// Rà lỗi 15/12/2026 (slide 38, 47-51).

func ntCreate(t *testing.T, e *testEnv, tok string, body map[string]any) raProject {
	t.Helper()
	r := e.do(t, http.MethodPost, "/api/v1/nt/projects", tok, body)
	expectStatus(t, r, http.StatusCreated)
	var p raProject
	decodeData(t, r, &p)
	return p
}

// Slide 38: mạng chậm, app hết giờ chờ rồi bấm Lưu lần nữa (cùng request_id): trả lại dự án đã tạo, không tạo dự án 2.
func TestNTProjectCreateRequestID(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	tok, uid := e.contractor(t)
	tok2, _ := e.contractor(t)
	body := map[string]any{"name": "Nhà phố Gửi Lại", "address": "12 Lê Lợi, Quận 1", "request_id": "form-abc-123"}
	a := ntCreate(t, e, tok, body)
	b := ntCreate(t, e, tok, body)
	if a.Project.ID == 0 || b.Project.ID != a.Project.ID {
		t.Fatalf("cùng request_id ra 2 dự án: %d, %d", a.Project.ID, b.Project.ID)
	}
	// request_id khác / không gửi: dự án mới (như trước)
	if c := ntCreate(t, e, tok, map[string]any{"name": "Nhà phố Gửi Lại", "request_id": "form-khac"}); c.Project.ID == a.Project.ID {
		t.Fatal("request_id khác vẫn trả dự án cũ")
	}
	n1 := ntCreate(t, e, tok, map[string]any{"name": "Không mã"})
	n2 := ntCreate(t, e, tok, map[string]any{"name": "Không mã"})
	if n1.Project.ID == n2.Project.ID {
		t.Fatal("không gửi request_id mà bị gộp")
	}
	// nhà thầu khác dùng trùng request_id: dự án của chính họ
	if o := ntCreate(t, e, tok2, body); o.Project.ID == a.Project.ID {
		t.Fatal("nhà thầu khác nhận dự án của người khác")
	}
	var n int
	if err := e.db.QueryRow(context.Background(), `SELECT COUNT(*) FROM nt_projects WHERE user_id = $1 AND name = 'Nhà phố Gửi Lại'`, uid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("số dự án 'Nhà phố Gửi Lại': %d, muốn 2", n)
	}
	// dự án đã xoá: gửi lại cùng request_id thì tạo mới
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/nt/projects/%d", a.Project.ID), tok, nil), http.StatusOK)
	if d := ntCreate(t, e, tok, body); d.Project.ID == a.Project.ID {
		t.Fatal("dự án đã xoá vẫn được trả lại")
	}
}

// Slide 47: ghim ở Lào, Campuchia (trong khung vuông cũ) không được nhận; trong Việt Nam vẫn nhận.
func TestNTProjectPinInVietnam(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	tok, _ := e.contractor(t)
	for _, c := range []struct {
		name     string
		lat, lng float64
		ok       bool
	}{
		{"Viêng Chăn", 17.97, 102.6, false},
		{"Phnom Penh", 11.55, 104.9, false},
		{"Quận 1", 10.78, 106.7, true},
	} {
		p := ntCreate(t, e, tok, map[string]any{"name": "Dự án " + c.name, "lat": c.lat, "lng": c.lng})
		if got := p.Project.Lat != nil; got != c.ok {
			t.Fatalf("%s (%v, %v): nhận ghim = %v, muốn %v", c.name, c.lat, c.lng, got, c.ok)
		}
	}
}

// Slide 48: nhà thầu ít hoạt động (nhật ký cũ, ngoài 400 nhật ký mới nhất) vẫn tìm ra bằng ô tìm ở Khám phá.
func TestExploreSearchBeyondLimit(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctx := context.Background()
	tok, uid := e.contractor(t)
	_, busy := e.contractor(t)
	if _, err := e.db.Exec(ctx, `WITH p AS (INSERT INTO nt_projects (user_id, name) VALUES ($1, 'Kho thép Minh Khôi') RETURNING id)
		INSERT INTO nt_logs (project_id, note, taken_at) SELECT id, 'đổ móng', NOW() - INTERVAL '20 days' FROM p`, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(ctx, `WITH p AS (INSERT INTO nt_projects (user_id, name) VALUES ($1, 'Nhà bận') RETURNING id)
		INSERT INTO nt_logs (project_id, note, taken_at) SELECT id, 'xây', NOW() - INTERVAL '1 day' FROM p, generate_series(1, 450)`, busy); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"minh khoi", "Kho Thép", "MINH KHÔI", "thep-minh"} {
		r := e.do(t, http.MethodGet, "/api/v1/nt/explore?q="+url.QueryEscape(q), tok, nil)
		expectStatus(t, r, http.StatusOK)
		if !strings.Contains(string(r.Raw), "Kho thép Minh Khôi") {
			t.Fatalf("tìm %q không ra nhà thầu ít hoạt động", q)
		}
		if strings.Contains(string(r.Raw), "Nhà bận") {
			t.Fatalf("tìm %q ra cả dự án không khớp", q)
		}
	}
}

type ctvList struct {
	Rows []struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		Switched bool   `json:"switched"`
	} `json:"rows"`
	Found int `json:"found"`
}

func (e *testEnv) ctvs(t *testing.T, tok, q string) ctvList {
	t.Helper()
	r := e.do(t, http.MethodGet, "/api/v1/ctvs?q="+url.QueryEscape(q), tok, nil)
	expectStatus(t, r, http.StatusOK)
	var l ctvList
	decodeData(t, r, &l)
	return l
}

// Slide 49: tìm CTV bằng SĐT dán từ Zalo / Messenger (+84 912 345 678, 84912345678) như ô tìm trang hồ sơ.
func TestCTVSearchPhone84(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	c := e.register(t, "CTV Tìm SĐT")
	local := c.User.Username // 09xxxxxxxx
	for _, q := range []string{local, "+84 " + local[1:4] + " " + local[4:7] + " " + local[7:], "84" + local[1:], "+84" + local[1:]} {
		l := e.ctvs(t, admin.AccessToken, q)
		if len(l.Rows) != 1 || l.Rows[0].ID != c.User.ID {
			t.Fatalf("tìm %q: %+v", q, l)
		}
	}
}

// Slide 50: CTV đã có hồ sơ chuyển sang nhà thầu: admin / kế toán vẫn mở được trang CTV và thấy trong danh sách
// (cờ switched); nhà thầu chưa từng làm CTV thì không.
func TestSwitchedCTVStillVisible(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctx := context.Background()
	admin, ketoan := e.staff(t, model.RoleAdmin), e.staff(t, model.RoleKetoan)
	c := e.register(t, "CTV Đã Chuyển")
	hid := e.newHouse(t, c, 3, 9300, 10.80)
	if _, err := e.db.Exec(ctx, `UPDATE houses SET status = 'da_chi', amount = 50000 WHERE id = $1`, hid); err != nil {
		t.Fatal(err)
	}
	r := e.do(t, http.MethodPost, "/api/v1/auth/switch-role", c.AccessToken, map[string]string{"role": model.RoleNhaThau, "company": "Cty Đã Chuyển"})
	expectStatus(t, r, http.StatusOK)
	_, pureNT := e.contractor(t)

	for _, tok := range []string{admin.AccessToken, ketoan.AccessToken} {
		r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/ctvs/%d", c.User.ID), tok, nil)
		expectStatus(t, r, http.StatusOK)
		if !strings.Contains(string(r.Raw), "CTV Đã Chuyển") {
			t.Fatalf("trang CTV đã chuyển: %s", r.Raw)
		}
		expectStatus(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/ctvs/%d", pureNT), tok, nil), http.StatusNotFound)
	}
	l := e.ctvs(t, admin.AccessToken, c.User.Username)
	if len(l.Rows) != 1 || l.Rows[0].ID != c.User.ID || !l.Rows[0].Switched {
		t.Fatalf("danh sách CTV không có người đã chuyển (switched): %+v", l)
	}
	all := e.ctvs(t, admin.AccessToken, "")
	for _, row := range all.Rows {
		if row.ID == pureNT {
			t.Fatal("nhà thầu chưa từng làm CTV hiện trong danh sách CTV")
		}
		if row.ID != c.User.ID && row.Switched {
			t.Fatalf("CTV đang dùng bị gắn switched: %+v", row)
		}
	}
}

// Slide 51: người lạ gõ sai mật khẩu của admin từ IP khác không khoá được chủ tài khoản (đếm theo cặp tên đăng nhập + IP).
func TestLoginFailsPerIP(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	login := func(ip, pw string) int {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"login": admin.User.Username, "password": pw})
		req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/v1/auth/login", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", ip) // máy chủ test nghe 127.0.0.1: tin X-Forwarded-For như sau Caddy
		return e.send(t, req).Status
	}
	for range 6 {
		login("203.0.113.66", "sai-mat-khau")
	}
	if c := login("203.0.113.66", testPass); c != http.StatusTooManyRequests {
		t.Fatalf("IP dò mật khẩu không bị chặn: %d", c)
	}
	if c := login("198.51.100.7", testPass); c != http.StatusOK {
		t.Fatalf("chủ tài khoản ở IP khác bị khoá: %d", c)
	}
}
