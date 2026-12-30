package tests

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/service"
)

// Góp ý 16/12/2026: tài khoản thẩm định viên = tài khoản CTV + chức năng thẩm định (app). Admin / người kiểm duyệt bật
// quyền trên trang CTV; CTV đó vẫn là CTV, thêm xem dự án, ảnh, lưu phiếu thẩm định.
func TestCTVThamDinh(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	owner := e.register(t, "CTV chụp")
	td := e.register(t, "CTV thẩm định")
	plain := e.register(t, "CTV thường")
	admin := e.staff(t, model.RoleAdmin)
	kd := e.staff(t, model.RoleKiemDuyet)
	kt := e.staff(t, model.RoleKetoan)
	phone := e.newPhone()
	hid := e.newHouseP(t, owner, 5, 9300, 10.82, phone) // đang chờ duyệt
	pid := roOne[int64](t, e, `SELECT MIN(id) FROM photos WHERE house_id = $1`, hid)

	list := "/api/v1/sale/projects?q=" + phone
	project := fmt.Sprintf("/api/v1/sale/projects/%d", hid)
	photo := fmt.Sprintf("/api/v1/photos/%d", pid)
	sheet := fmt.Sprintf("/api/v1/houses/%d/appraisal", hid)
	toggle := func(who authData, id int64, on bool, want int) {
		t.Helper()
		expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/ctvs/%d/appraiser", id), who.AccessToken, map[string]bool{"on": on}), want)
	}

	// chưa bật quyền: CTV không vào được
	for _, p := range []string{list, project, sheet} {
		expectStatus(t, e.do(t, http.MethodGet, p, td.AccessToken, nil), http.StatusForbidden)
	}
	expectStatus(t, e.getRaw(t, photo, td.AccessToken), http.StatusNotFound)

	// bật quyền: admin, người kiểm duyệt; kế toán, CTV không; chỉ cho tài khoản CTV
	toggle(kt, td.User.ID, true, http.StatusForbidden)
	toggle(td, td.User.ID, true, http.StatusForbidden)
	toggle(admin, kt.User.ID, true, http.StatusBadRequest)
	toggle(kd, td.User.ID, true, http.StatusOK)
	// góp ý 18/12/2026: đăng nhập ô Cộng tác viên (app không gửi X-App-Role) thì không có mục Thẩm định
	for _, p := range []string{list, project, sheet} {
		expectStatus(t, e.do(t, http.MethodGet, p, td.AccessToken, nil), http.StatusForbidden)
	}
	var asCTV struct {
		User model.User `json:"user"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/me", td.AccessToken, nil), &asCTV)
	if asCTV.User.Appraiser {
		t.Fatal("đăng nhập ô Cộng tác viên vẫn có quyền thẩm định")
	}
	e.tdApp.Store(td.AccessToken, true) // từ đây: app đăng nhập ô Thẩm định viên
	// ô Thẩm định trên app: đăng nhập SĐT như CTV, chỉ CTV đã bật quyền
	phoneLogin := func(p string, want int) {
		t.Helper()
		expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": p, "as": model.RoleThamDinh}), want)
	}
	phoneLogin(td.User.Username, http.StatusOK)
	phoneLogin(plain.User.Username, http.StatusConflict)
	phoneLogin(e.newPhone(), http.StatusNotFound)
	var me struct {
		User model.User `json:"user"`
	}
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/ctvs/%d", td.User.ID), admin.AccessToken, nil), &me)
	if !me.User.Appraiser || me.User.Role != model.RoleCTV {
		t.Fatalf("trang CTV chưa hiện quyền thẩm định: %+v", me.User)
	}
	var rows struct {
		Rows []repository.CTVRow `json:"rows"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/ctvs?q="+td.User.Username, admin.AccessToken, nil), &rows)
	if len(rows.Rows) != 1 || !rows.Rows[0].Appraiser {
		t.Fatalf("danh sách CTV chưa có quyền thẩm định: %+v", rows.Rows)
	}

	// CTV thẩm định: danh sách (SĐT nhà thầu hiện, góp ý 18/12/2026), chi tiết, ảnh, phiếu; vẫn dùng trang CTV như cũ
	var l service.SaleProjectList
	decodeData(t, e.do(t, http.MethodGet, list, td.AccessToken, nil), &l)
	i := slices.IndexFunc(l.Rows, func(p repository.SaleProject) bool { return p.ID == hid })
	if i < 0 || l.Rows[i].Appraised || l.Rows[i].ContractorPhone == "" || strings.Contains(l.Rows[i].ContractorPhone, "•") {
		t.Fatalf("danh sách thẩm định: %+v", l.Rows)
	}
	expectStatus(t, e.do(t, http.MethodGet, project, td.AccessToken, nil), http.StatusOK)
	expectStatus(t, e.getRaw(t, photo, td.AccessToken), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/ctv/home", td.AccessToken, nil), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPut, sheet, td.AccessToken,
		map[string]any{"scores": map[string]int{"mep": 3}, "note": "Gọn"}), http.StatusOK)
	decodeData(t, e.do(t, http.MethodGet, list, td.AccessToken, nil), &l)
	if i := slices.IndexFunc(l.Rows, func(p repository.SaleProject) bool { return p.ID == hid }); i < 0 || !l.Rows[i].Appraised {
		t.Fatalf("chưa đánh dấu đã chấm: %+v", l.Rows)
	}
	// admin thấy phiếu kèm tên CTV thẩm định
	var sum service.AppraisalSummary
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d/appraisals", hid), admin.AccessToken, nil), &sum)
	if len(sum.Rows) != 1 || sum.Rows[0].By != "CTV Thẩm Định" {
		t.Fatalf("điểm thẩm định: %+v", sum.Rows)
	}
	// trang Chi tiết hồ sơ trên app: thẩm định viên chấm cả hồ sơ của chính mình
	own := e.newHouse(t, td, 5, 9400, 10.84)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/appraisal", own), td.AccessToken,
		map[string]any{"scores": map[string]int{"an_toan": 4}}), http.StatusOK)
	// lọc Đã chấm / Chưa chấm theo phiếu của mình (25/12/2026)
	has := func(q string, id int64) bool {
		t.Helper()
		var pl service.SaleProjectList
		decodeData(t, e.do(t, http.MethodGet, list+q, td.AccessToken, nil), &pl)
		return slices.ContainsFunc(pl.Rows, func(p repository.SaleProject) bool { return p.ID == id })
	}
	sep := "&"
	other := e.newHouseP(t, owner, 5, 9450, 10.86, phone) // cùng nhà thầu, chưa chấm
	// Chưa chấm chỉ hiện hồ sơ admin đã duyệt: còn chờ duyệt thì chưa có
	if has(sep+"phieu=chua", other) || !has("", other) {
		t.Fatal("chưa chấm: hồ sơ chờ duyệt không được hiện, tab Tất cả vẫn có")
	}
	if _, err := e.db.Exec(context.Background(), `UPDATE houses SET status = 'da_duyet' WHERE id = $1`, other); err != nil {
		t.Fatal(err)
	}
	if !has(sep+"phieu=da", hid) || has(sep+"phieu=chua", hid) || !has(sep+"phieu=chua", other) || has(sep+"phieu=da", other) {
		t.Fatal("lọc đã chấm / chưa chấm sai")
	}
	// quét quanh tôi (25/12/2026): đứng ở công trình other (10.86, 106.7); own ở 10.84 cách ~2,2 km
	near := func(q string) []repository.SaleProject {
		t.Helper()
		var pl service.SaleProjectList
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/sale/projects?lat=10.86&lng=106.7"+q, td.AccessToken, nil), &pl)
		return pl.Rows
	}
	idx := func(rows []repository.SaleProject, id int64) int {
		return slices.IndexFunc(rows, func(p repository.SaleProject) bool { return p.ID == id })
	}
	in1 := near("&r=1000")
	if i := idx(in1, other); i < 0 || in1[i].Dist == nil || *in1[i].Dist > 50 || idx(in1, own) >= 0 {
		t.Fatalf("bán kính 1 km: có other (cách ~0 m), không có own: %+v", in1)
	}
	in5 := near("&r=5000")
	if a, b := idx(in5, other), idx(in5, own); a < 0 || b < 0 || a > b || *in5[b].Dist < 2000 || *in5[b].Dist > 2500 {
		t.Fatalf("bán kính 5 km: gần nhất trước, own cách ~2,2 km: %+v", in5)
	}
	if rows := near("&r=5000&phieu=chua"); idx(rows, other) < 0 || idx(rows, hid) >= 0 {
		t.Fatal("quét kèm lọc chưa chấm sai")
	}
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/sale/projects?lat=10.86&lng=106.7&r=700", td.AccessToken, nil), http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/sale/projects?lat=abc&lng=106.7&r=500", td.AccessToken, nil), http.StatusBadRequest)
	// CTV thường vẫn bị chặn; tắt quyền thì hết vào
	expectStatus(t, e.do(t, http.MethodGet, list, plain.AccessToken, nil), http.StatusForbidden)
	expectStatus(t, e.getRaw(t, photo, plain.AccessToken), http.StatusNotFound)
	toggle(admin, td.User.ID, false, http.StatusOK)
	expectStatus(t, e.do(t, http.MethodGet, sheet, td.AccessToken, nil), http.StatusForbidden)

	// trang Nhân viên: admin thêm thẩm định viên bằng SĐT (không mật khẩu); SĐT đã là CTV thì bật quyền cho CTV đó
	newTD := e.newPhone()
	add := func(login string, want int) {
		t.Helper()
		expectStatus(t, e.do(t, http.MethodPost, "/api/v1/staff", admin.AccessToken,
			map[string]string{"login": login, "name": "Anh Phong", "role": model.RoleThamDinh}), want)
	}
	add("td_phong", http.StatusBadRequest)
	add(newTD, http.StatusCreated)
	add(plain.User.Username, http.StatusCreated)
	add(kt.User.Username, http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": newTD, "as": model.RoleThamDinh}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{"login": newTD, "password": "!thamdinh:"}), http.StatusUnauthorized)
	var staff struct {
		Rows []model.User `json:"rows"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/staff", admin.AccessToken, nil), &staff)
	n := 0
	for _, u := range staff.Rows {
		if u.Appraiser && (u.Username == newTD || u.Username == plain.User.Username) {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("trang Nhân viên thiếu thẩm định viên: %+v", staff.Rows)
	}

	// migration 049: tài khoản thẩm định riêng cũ thành CTV có quyền thẩm định, phiếu giữ nguyên
	old := e.staff(t, model.RoleThamDinh)
	expectStatus(t, e.do(t, http.MethodPut, sheet, old.AccessToken, map[string]any{"scores": map[string]int{"be_tong": 2}}), http.StatusOK)
	sql, err := os.ReadFile(filepath.Join("..", "migrations", "049_ctv_tham_dinh.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(context.Background(), string(sql)); err != nil {
		t.Fatal(err)
	}
	if role, on := roOne[string](t, e, `SELECT role FROM users WHERE id = $1`, old.User.ID), roOne[bool](t, e, `SELECT appraiser FROM users WHERE id = $1`, old.User.ID); role != model.RoleCTV || !on {
		t.Fatalf("migration 049: %s %v", role, on)
	}
	again := e.login(t, old.User.Username, testPass)
	e.tdApp.Store(again.AccessToken, true)
	var v service.AppraisalView
	decodeData(t, e.do(t, http.MethodGet, sheet, again.AccessToken, nil), &v)
	if v.Scores["be_tong"] != 2 {
		t.Fatalf("phiếu cũ mất sau khi chuyển: %+v", v)
	}
}

// Slide 16/12/2026: thẩm định viên (CTV có quyền) đăng nhập web, xem Cộng tác viên và Nhà thầu như sale: không thấy
// tiền, hồ sơ, phiếu chi của CTV. CTV không có quyền vẫn bị chặn.
// webTD: gọi API như web quản lý của thẩm định viên (gửi X-Web-Role: thamdinh).
func webTD(t *testing.T, e *testEnv, method, path, tok string) apiResp {
	t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+path, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("X-Web-Role", model.RoleThamDinh)
	return e.send(t, req)
}

// Slide 16/12/2026: thẩm định viên dùng web quản lý (giao diện kiểu admin) với Công trình, Bản đồ,
// Cộng tác viên, Nhà thầu; xem CTV như sale. App không gửi header nên vẫn là CTV như cũ.
func TestCTVThamDinhXemCTVNhaThau(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	owner := e.register(t, "CTV có tiền")
	td := e.register(t, "CTV thẩm định web")
	plain := e.register(t, "CTV thường web")
	admin := e.staff(t, model.RoleAdmin)
	e.newHouse(t, owner, 5, 9500, 10.86)
	paths := []string{"/api/v1/ctvs", fmt.Sprintf("/api/v1/ctvs/%d", owner.User.ID), "/api/v1/contractors", "/api/v1/sale/map", "/api/v1/houses"}
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/ctvs/%d/appraiser", td.User.ID), admin.AccessToken, map[string]bool{"on": true}), http.StatusOK)
	for _, p := range paths {
		// CTV thường gửi header vẫn bị chặn; thẩm định viên không gửi header (app) cũng không vào web
		expectStatus(t, webTD(t, e, http.MethodGet, p, plain.AccessToken), http.StatusForbidden)
		if p != "/api/v1/houses" {
			expectStatus(t, e.do(t, http.MethodGet, p, td.AccessToken, nil), http.StatusForbidden)
		}
		expectStatus(t, webTD(t, e, http.MethodGet, p, td.AccessToken), http.StatusOK)
	}
	var me struct {
		User model.User `json:"user"`
	}
	decodeData(t, webTD(t, e, http.MethodGet, "/api/v1/me", td.AccessToken), &me)
	if me.User.Role != model.RoleThamDinh {
		t.Fatalf("/me trên web phải là thamdinh, được %q", me.User.Role)
	}
	var rows struct {
		Rows []repository.CTVRow `json:"rows"`
	}
	decodeData(t, webTD(t, e, http.MethodGet, "/api/v1/ctvs?q="+owner.User.Username, td.AccessToken), &rows)
	if len(rows.Rows) != 1 || rows.Rows[0].Paid != 0 || rows.Rows[0].Owed != 0 {
		t.Fatalf("danh sách CTV cho thẩm định viên còn tiền: %+v", rows.Rows)
	}
	var d struct {
		User  model.User    `json:"user"`
		Money model.Money   `json:"money"`
		Rows  []model.House `json:"rows"`
	}
	decodeData(t, webTD(t, e, http.MethodGet, fmt.Sprintf("/api/v1/ctvs/%d", owner.User.ID), td.AccessToken), &d)
	if d.User.ID != owner.User.ID || len(d.Rows) != 0 || d.Money != (model.Money{}) {
		t.Fatalf("chi tiết CTV cho thẩm định viên còn hồ sơ / tiền: %+v", d)
	}
	// vẫn không tạo / sửa được CTV
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/v1/ctvs", strings.NewReader(`{"name":"X","phone":"0900000001","password":"12345678"}`))
	req.Header.Set("Authorization", "Bearer "+td.AccessToken)
	req.Header.Set("X-Web-Role", model.RoleThamDinh)
	req.Header.Set("Content-Type", "application/json")
	expectStatus(t, e.send(t, req), http.StatusForbidden)
}

// Cao Hưng 16/12/2026: thẩm định viên không bị chặn trùng công trình 30 ngày; hồ sơ vẫn ghi lý do trùng cho người duyệt.
func TestThamDinhVienKhongBiChanTrung(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV chụp trước")
	td := e.register(t, "Thẩm định viên chụp lại")
	admin := e.staff(t, model.RoleAdmin)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/ctvs/%d/appraiser", td.User.ID), admin.AccessToken, map[string]bool{"on": true}), http.StatusOK)
	e.tdApp.Store(td.AccessToken, true)
	h1 := e.newHouseP(t, ctv, 5, 7000, 10.90, "0901 234 567")
	h2, r := e.uploadAndSave(t, td, 5, 7100, 10.9001, "0901234567")
	var saved struct {
		Message   string `json:"message"`
		Submitted bool   `json:"submitted"`
	}
	decodeData(t, r, &saved)
	if !saved.Submitted {
		t.Fatalf("thẩm định viên phải gửi được công trình đã có người chụp: %s", r.Raw)
	}
	// 30/12/2026: phiên thẩm định -> hồ sơ thẩm định: ghi nhận luôn (Đã duyệt, 0đ), gắn với hồ sơ CTV cùng công trình
	var status string
	var amount int64
	var of *int64
	if err := e.db.QueryRow(context.Background(), `SELECT status, amount, appraised_house FROM houses WHERE id = $1 AND by_appraiser`, h2).
		Scan(&status, &amount, &of); err != nil {
		t.Fatal(err)
	}
	if status != model.StatusApproved || amount != 0 || of == nil || *of != h1 {
		t.Fatalf("hồ sơ thẩm định viên: status %s, %dđ, gắn %v (muốn HS-%05d)", status, amount, of, h1)
	}
}

// Góp ý 29/12/2026: CTV có quyền thẩm định đăng nhập app bằng ô Cộng tác viên (không gửi X-App-Role) vẫn không bị chặn trùng.
func TestThamDinhVienPhienCTVKhongBiChanTrung(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV chụp trước")
	td := e.register(t, "Thẩm định viên vào ô CTV")
	admin := e.staff(t, model.RoleAdmin)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/ctvs/%d/appraiser", td.User.ID), admin.AccessToken, map[string]bool{"on": true}), http.StatusOK)
	e.newHouseP(t, ctv, 5, 7000, 10.90, "0901 234 567")
	_, r := e.uploadAndSave(t, td, 5, 7100, 10.9001, "0901234567")
	var saved struct {
		Submitted bool `json:"submitted"`
	}
	decodeData(t, r, &saved)
	if !saved.Submitted {
		t.Fatalf("CTV có quyền thẩm định (phiên CTV) phải gửi được công trình đã có người chụp: %s", r.Raw)
	}
	plain := e.register(t, "CTV thường chụp lại")
	_, r = e.uploadAndSave(t, plain, 5, 7200, 10.9002, "0901234567")
	decodeData(t, r, &saved)
	if saved.Submitted {
		t.Fatalf("CTV thường vẫn phải bị chặn trùng: %s", r.Raw)
	}
}

// Góp ý 29/12/2026: admin bật "vào ô nào cũng là thẩm định viên" riêng cho 1 CTV thẩm định: ô Cộng tác viên (không
// gửi X-App-Role) vẫn có mục Thẩm định; CTV thẩm định khác vẫn theo 18/12/2026; CTV chưa có quyền thẩm định thì không bật được.
func TestThamDinhVienMoiO(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	phong := e.register(t, "Thẩm định viên vào ô nào cũng được")
	hung := e.register(t, "Thẩm định viên theo ô")
	plain := e.register(t, "CTV thường")
	admin := e.staff(t, model.RoleAdmin)
	kt := e.staff(t, model.RoleKetoan)
	always := func(who authData, id int64, on bool, want int) {
		t.Helper()
		expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/ctvs/%d/appraise-always", id), who.AccessToken, map[string]bool{"on": on}), want)
	}
	for _, u := range []authData{phong, hung} {
		expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/ctvs/%d/appraiser", u.User.ID), admin.AccessToken, map[string]bool{"on": true}), http.StatusOK)
	}
	always(admin, plain.User.ID, true, http.StatusBadRequest)
	always(kt, phong.User.ID, true, http.StatusForbidden)
	always(admin, phong.User.ID, true, http.StatusOK)
	appraises := func(u authData) bool {
		t.Helper()
		var me struct {
			User model.User `json:"user"`
		}
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/me", u.AccessToken, nil), &me)
		return me.User.Appraiser
	}
	if !appraises(phong) {
		t.Fatal("đã bật vào ô nào cũng là thẩm định viên mà ô Cộng tác viên vẫn mất quyền thẩm định")
	}
	if appraises(hung) {
		t.Fatal("CTV thẩm định chưa bật vẫn phải theo ô đăng nhập (18/12/2026)")
	}
	expectStatus(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/sale/projects?q=%s", e.newPhone()), phong.AccessToken, nil), http.StatusOK)
	var page struct {
		User model.User `json:"user"`
	}
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/ctvs/%d", phong.User.ID), admin.AccessToken, nil), &page)
	if !page.User.AppraiseAlways {
		t.Fatalf("trang CTV chưa hiện công tắc đã bật: %+v", page.User)
	}
	always(admin, phong.User.ID, false, http.StatusOK)
	if appraises(phong) {
		t.Fatal("tắt rồi mà ô Cộng tác viên vẫn có quyền thẩm định")
	}
}
