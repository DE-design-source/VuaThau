package tests

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"

	"vuathau/backend/internal/model"
)

// Audit 12/2026 slide 4-5: khu vực CTV lưu dạng tên ("TP HCM", "TPHCM", NFD...) đổi về mã tỉnh; ô lọc Khu vực không còn
// 1 tỉnh nhiều dòng; tiêu đề /ctvs có số tài khoản đã xoá (để khớp số CTV ở Công trình / Bản đồ).
func TestAuditDecRegionNormalize(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctx := context.Background()
	admin := e.staff(t, model.RoleAdmin)
	ids := []int64{}
	for i, reg := range []string{"TP HCM", "TPHCM", "TP. Hồ Chí Minh", norm.NFD.String("TP. Hồ Chí Minh"), "Đắk Lắk", norm.NFD.String("Đắk Lắk"), "Không rõ"} {
		c := e.register(t, fmt.Sprintf("CTV khu vực %d", i))
		if _, err := e.db.Exec(ctx, `UPDATE users SET region = $2 WHERE id = $1`, c.User.ID, reg); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.User.ID)
	}
	gone := e.register(t, "CTV đã xoá")
	if _, err := e.db.Exec(ctx, `UPDATE users SET locked = $2 WHERE id = $1`, gone.User.ID, model.LockedDeleted); err != nil {
		t.Fatal(err)
	}
	n, err := e.user.NormalizeRegions(ctx)
	if err != nil || n != 6 {
		t.Fatalf("chuẩn hoá: %d CTV, %v; muốn 6", n, err)
	}
	if n, err := e.user.NormalizeRegions(ctx); err != nil || n != 0 {
		t.Fatalf("chạy lại đổi thêm %d CTV (%v): phải idempotent", n, err)
	}
	region := func(id int64) string {
		var r string
		if err := e.db.QueryRow(ctx, `SELECT region FROM users WHERE id = $1`, id).Scan(&r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, id := range ids[:4] {
		if r := region(id); r != "VN79" {
			t.Errorf("CTV #%d: khu vực %q, muốn VN79", id, r)
		}
	}
	if a, b := region(ids[4]), region(ids[5]); a == "" || a != b || !strings.HasPrefix(a, "VN") {
		t.Errorf("Đắk Lắk NFC / NFD: %q / %q", a, b)
	}
	if r := region(ids[6]); r != "Không rõ" {
		t.Errorf("giá trị không nhận ra phải giữ nguyên, đang %q", r)
	}

	var d struct {
		Found  int `json:"found"`
		Facets struct {
			Regions []struct {
				Value, Label string
				Count        int
			} `json:"regions"`
			Deleted int `json:"deleted"`
		} `json:"facets"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/ctvs", admin.AccessToken, nil), &d)
	seen := map[string]bool{}
	for _, f := range d.Facets.Regions {
		if seen[f.Label] {
			t.Errorf("ô lọc Khu vực lặp %q", f.Label)
		}
		seen[f.Label] = true
		if f.Value == "VN79" && f.Count != 4 {
			t.Errorf("TP. Hồ Chí Minh: %d CTV, muốn 4", f.Count)
		}
	}
	if d.Facets.Deleted != 1 {
		t.Errorf("deleted = %d, muốn 1", d.Facets.Deleted)
	}

	// đăng ký app gửi tên tỉnh viết tắt: lưu mã chuẩn
	phone := e.newPhone()
	body := map[string]any{"name": "CTV mới", "phone": phone, "password": testPass, "bank_name": "Vietcombank", "bank_no": "0123456789",
		"bank_owner": "NGUYEN VAN A", "province": "TP HCM", "street": "1 Lê Lợi"}
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/register", "", body), http.StatusCreated)
	var reg string
	if err := e.db.QueryRow(ctx, `SELECT region FROM users WHERE username = $1`, phone).Scan(&reg); err != nil || reg != "VN79" {
		t.Fatalf("đăng ký với tỉnh \"TP HCM\": khu vực %q %v", reg, err)
	}
}

// Slide 6: địa chỉ hồ sơ lặp tên tỉnh ở cuối được dọn (idempotent); câu cảnh báo cũ "#977" đổi sang HS-00977.
func TestAuditDecHouseTexts(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctx := context.Background()
	ctv := e.register(t, "CTV địa chỉ")
	var dupID, okID, noteID int64
	ins := `INSERT INTO houses (ctv_id, status, address, dup, note) VALUES ($1, 'cho_duyet', $2, $3, $4) RETURNING id`
	if err := e.db.QueryRow(ctx, ins, ctv.User.ID, "241 Võ Văn Hát Thành phố Hồ Chí Minh Hồ Chí Minh",
		"Gần hồ sơ #977 (cách khoảng 20m), có thể trùng công trình (chưa so ảnh)", "").Scan(&dupID); err != nil {
		t.Fatal(err)
	}
	if err := e.db.QueryRow(ctx, ins, ctv.User.ID, "TP Thái Nguyên, Thái Nguyên", "", "Trùng công trình hồ sơ #1326: CTV A đã gửi; xem hồ sơ #7 và #123456").Scan(&okID); err != nil {
		t.Fatal(err)
	}
	if err := e.db.QueryRow(ctx, ins, ctv.User.ID, "", "Đã duyệt #12", "Trùng ảnh đã nộp (hồ sơ #45)").Scan(&noteID); err != nil {
		t.Fatal(err)
	}
	if n, err := e.house.FixRepeatedProvince(ctx); err != nil || n != 1 {
		t.Fatalf("dọn địa chỉ: %d hồ sơ, %v; muốn 1", n, err)
	}
	if n, err := e.house.FixRepeatedProvince(ctx); err != nil || n != 0 {
		t.Fatalf("chạy lại dọn thêm %d (%v)", n, err)
	}
	sql, err := os.ReadFile(filepath.Join("..", "migrations", "040_hs_code_texts.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // chạy lại migration không đổi thêm
		if _, err := e.db.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	get := func(id int64) (addr, dup, note string) {
		if err := e.db.QueryRow(ctx, `SELECT address, dup, note FROM houses WHERE id = $1`, id).Scan(&addr, &dup, &note); err != nil {
			t.Fatal(err)
		}
		return
	}
	if a, d, _ := get(dupID); a != "241 Võ Văn Hát Thành phố Hồ Chí Minh" || d != "Gần hồ sơ HS-00977 (cách khoảng 20m), có thể trùng công trình (chưa so ảnh)" {
		t.Errorf("hồ sơ lặp tỉnh: %q / %q", a, d)
	}
	if a, _, n := get(okID); a != "TP Thái Nguyên, Thái Nguyên" || n != "Trùng công trình hồ sơ HS-01326: CTV A đã gửi; xem hồ sơ HS-00007 và #123456" {
		t.Errorf("hồ sơ giữ địa chỉ: %q / %q", a, n)
	}
	if _, d, n := get(noteID); d != "Đã duyệt #12" || n != "Trùng ảnh đã nộp (hồ sơ HS-00045)" {
		t.Errorf("chỉ đổi cụm \"hồ sơ #số\": %q / %q", d, n)
	}
}

// Slide 11: nhà thầu app và SĐT phụ chỉ nhận SĐT di động 10 số ("+84" đổi về 0).
func TestAuditDecNTPhone10(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	add := func(phone string) apiResp {
		return e.do(t, http.MethodPost, "/api/v1/admin/nt", admin.AccessToken, map[string]string{"phone": phone, "name": "Anh Test"})
	}
	expectStatus(t, add("09000000999"), http.StatusBadRequest)
	expectStatus(t, add("090000009"), http.StatusBadRequest)
	expectStatus(t, add("+84 908 777 120"), http.StatusOK)
	var id int64
	if err := e.db.QueryRow(context.Background(), `SELECT id FROM users WHERE username = '0908777120' AND role = 'nhathau'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/admin/nt/%d/alt-phones", id)
	expectStatus(t, e.do(t, http.MethodPut, path, admin.AccessToken, map[string]any{"phones": []string{"09000000999"}}), http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodPut, path, admin.AccessToken, map[string]any{"phones": []string{"0908 777 121"}}), http.StatusOK)
}
