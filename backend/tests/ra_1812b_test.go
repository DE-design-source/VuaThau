package tests

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// ntRegister: nhà thầu / cá nhân tự đăng ký trong app, trả token.
func ntRegister(t *testing.T, e *testEnv, body map[string]any) string {
	t.Helper()
	r := e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", body)
	expectStatus(t, r, http.StatusCreated)
	var d struct {
		AccessToken string `json:"access_token"`
	}
	decodeData(t, r, &d)
	return d.AccessToken
}

// ntPostLog: tạo dự án và 1 nhật ký có ảnh.
func ntPostLog(t *testing.T, e *testEnv, tok string, seed uint64) {
	t.Helper()
	r := e.do(t, http.MethodPost, "/api/v1/nt/projects", tok, map[string]any{"name": "Nhà phố", "address": "Gò Vấp", "lat": 10.83, "lng": 106.68})
	expectStatus(t, r, http.StatusCreated)
	var cp struct {
		Project struct {
			ID int64 `json:"id"`
		} `json:"project"`
	}
	decodeData(t, r, &cp)
	r = e.upload(t, fmt.Sprintf("/api/v1/nt/projects/%d/logs", cp.Project.ID), tok, "files", [][]byte{photo(t, seed)},
		map[string]string{"note": "Đổ bê tông"})
	expectStatus(t, r, http.StatusCreated)
}

// Tài khoản Cá nhân (chủ nhà theo dõi công trình) không hiện ở Khám phá; nhà thầu doanh nghiệp vẫn hiện.
func TestExploreHidesPersonal(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	biz, own := e.newPhone(), e.newPhone()
	bt := ntRegister(t, e, map[string]any{"name": "Anh Tư", "phone": biz, "company": "Xây dựng Tư Phát"})
	ot := ntRegister(t, e, map[string]any{"name": "Chị Mai", "phone": own, "kind": "ca_nhan"})
	ntPostLog(t, e, bt, 18131)
	ntPostLog(t, e, ot, 18132)

	var ex struct {
		Items []struct {
			Phone string `json:"phone"`
		} `json:"items"`
	}
	r := e.do(t, http.MethodGet, "/api/v1/public/nt/explore", "", nil)
	decodeData(t, r, &ex)
	seen := map[string]bool{}
	for _, it := range ex.Items {
		seen[it.Phone] = true
	}
	if !seen[biz] || seen[own] {
		t.Fatalf("khám phá: doanh nghiệp %v, cá nhân %v: %s", seen[biz], seen[own], r.Raw)
	}
}

// Xoá tài khoản: xoá cả thông tin Messenger, ghi chú, khu vực, tên công ty, dòng tự đăng ký trong app.
// Migration 051 dọn tài khoản đã xoá trước đây (Anonymize cũ chưa xoá những thông tin này).
func TestDeleteSelfClearsAll(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctx := context.Background()
	phone := e.newPhone()
	tok := ntRegister(t, e, map[string]any{"name": "Chị Lan", "phone": phone, "kind": "ca_nhan"})
	var uid int64
	if err := e.db.QueryRow(ctx, `UPDATE users SET note = 'khách quen', region = 'HCM', inbox_info = '{"a":1}', inbox_at = NOW()
		WHERE username = $1 RETURNING id`, phone).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(ctx, `UPDATE nt_profiles SET brand = 'Nhà chị Lan' WHERE user_id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, e.do(t, http.MethodDelete, "/api/v1/me", tok, nil), http.StatusOK)

	left := func(id int64, ph string) string {
		var n int
		if err := e.db.QueryRow(ctx, `SELECT
			(SELECT COUNT(*) FROM users WHERE id = $1 AND (note <> '' OR region <> '' OR inbox_info IS NOT NULL OR inbox_at IS NOT NULL))
			+ (SELECT COUNT(*) FROM nt_profiles WHERE user_id = $1 AND (company <> '' OR brand <> ''))
			+ (SELECT COUNT(*) FROM contractors WHERE lark_record = 'app-' || $2 OR phone = $2)`, id, ph).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return ""
		}
		return fmt.Sprintf("còn %d chỗ chưa xoá", n)
	}
	if s := left(uid, phone); s != "" {
		t.Fatalf("xoá tài khoản: %s", s)
	}

	// tài khoản xoá bằng bản cũ: còn ghi chú, tên công ty, dòng "app-<SĐT>"
	old := e.newPhone()
	ntRegister(t, e, map[string]any{"name": "Anh Ba", "phone": old, "kind": "ca_nhan"})
	var oid int64
	if err := e.db.QueryRow(ctx, `UPDATE users SET note = 'ghi chú cũ', region = 'HN', locked = 2, username = 'xoa-' || id
		WHERE username = $1 RETURNING id`, old).Scan(&oid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(ctx, `INSERT INTO deleted_phones (phone_hash) VALUES (encode(sha256(convert_to($1::text, 'UTF8')), 'hex'))
		ON CONFLICT DO NOTHING`, old); err != nil {
		t.Fatal(err)
	}
	// SĐT còn tài khoản đang dùng: dòng tự đăng ký giữ nguyên
	live := e.newPhone()
	ntRegister(t, e, map[string]any{"name": "Anh Năm", "phone": live, "kind": "ca_nhan"})

	sql, err := os.ReadFile("../migrations/051_xoa_tk_an_danh.sql")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // chạy lại không lỗi
		if _, err := e.db.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	if s := left(oid, old); s != "" {
		t.Fatalf("migration 051: %s", s)
	}
	var n int
	if err := e.db.QueryRow(ctx, `SELECT COUNT(*) FROM contractors WHERE lark_record = 'app-' || $1::text`, live).Scan(&n); err != nil || n != 1 {
		t.Fatalf("migration 051 xoá nhầm dòng của tài khoản đang dùng: %d %v", n, err)
	}
}

// Ô tìm trên bản đồ của sale: chỉ ra công trình đã duyệt, như bản đồ sale (trước đây ra cả hồ sơ chờ duyệt, trả lại).
func TestSaleSearchApprovedOnly(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV tìm kiếm")
	admin := e.staff(t, model.RoleAdmin)
	sale := e.staff(t, model.RoleSale)
	id := e.newHouse(t, ctv, 5, 18141, 10.43)
	var ps service.PlaceSearch
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/geo/search?q=ABC", sale.AccessToken, nil), &ps)
	if len(ps.Sites) != 0 {
		t.Fatalf("sale thấy hồ sơ chờ duyệt: %+v", ps.Sites)
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/geo/search?q=ABC", admin.AccessToken, nil), &ps)
	if len(ps.Sites) != 1 {
		t.Fatalf("admin tìm hồ sơ chờ duyệt: %+v", ps.Sites)
	}
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/geo/search?q=ABC", sale.AccessToken, nil), &ps)
	if len(ps.Sites) != 1 {
		t.Fatalf("sale tìm hồ sơ đã duyệt: %+v", ps.Sites)
	}
}

// Tạo CTV không cần mật khẩu (CTV vào app bằng SĐT): bỏ trống mật khẩu vẫn tạo được, đăng nhập bằng SĐT.
func TestAddCTVWithoutPassword(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	phone := e.newPhone()
	r := e.do(t, http.MethodPost, "/api/v1/ctvs", admin.AccessToken, map[string]string{"name": "Lê Văn C", "phone": phone})
	expectStatus(t, r, http.StatusCreated)
	r = e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": phone})
	expectStatus(t, r, http.StatusOK)
	var d struct {
		AccessToken string     `json:"access_token"`
		User        model.User `json:"user"`
	}
	decodeData(t, r, &d)
	if d.AccessToken == "" || d.User.Role != model.RoleCTV {
		t.Fatalf("CTV đăng nhập bằng SĐT: %s", r.Raw)
	}
	// mật khẩu nhập ngắn vẫn báo lỗi như cũ
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/ctvs", admin.AccessToken,
		map[string]string{"name": "B", "phone": e.newPhone(), "password": "123"}), http.StatusBadRequest)
}
