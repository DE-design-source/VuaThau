package tests

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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

	// CTV thẩm định: danh sách (SĐT nhà thầu che), chi tiết, ảnh, phiếu; vẫn dùng trang CTV như cũ
	var l service.SaleProjectList
	decodeData(t, e.do(t, http.MethodGet, list, td.AccessToken, nil), &l)
	i := slices.IndexFunc(l.Rows, func(p repository.SaleProject) bool { return p.ID == hid })
	if i < 0 || l.Rows[i].Appraised || l.Rows[i].ContractorPhone == phone {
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
	if len(sum.Rows) != 1 || sum.Rows[0].By != "CTV thẩm định" {
		t.Fatalf("điểm thẩm định: %+v", sum.Rows)
	}
	// trang Chi tiết hồ sơ trên app: thẩm định viên chấm cả hồ sơ của chính mình
	own := e.newHouse(t, td, 5, 9400, 10.84)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/appraisal", own), td.AccessToken,
		map[string]any{"scores": map[string]int{"an_toan": 4}}), http.StatusOK)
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
	var v service.AppraisalView
	decodeData(t, e.do(t, http.MethodGet, sheet, again.AccessToken, nil), &v)
	if v.Scores["be_tong"] != 2 {
		t.Fatalf("phiếu cũ mất sau khi chuyển: %+v", v)
	}
}
