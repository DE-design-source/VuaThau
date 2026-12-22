package tests

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/service"
)

// Phân quyền v0.5 (16/12/2026): ma trận menu (trang 3) và thao tác nhạy cảm (trang 10) chặn ở máy chủ.
func TestPhanQuyenRoutes(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV")
	admin := e.staff(t, model.RoleAdmin)
	kt := e.staff(t, model.RoleKetoan)
	sale := e.staff(t, model.RoleSale)
	td := e.staff(t, model.RoleThamDinh)
	// admin tạo người kiểm duyệt ở trang Nhân viên; danh sách nhân viên có vai trò mới
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/staff", admin.AccessToken,
		map[string]string{"login": "kd_binh", "name": "Kiểm Duyệt Bình", "role": model.RoleKiemDuyet, "password": testPass}),
		http.StatusCreated)
	var staff struct {
		Rows []model.User `json:"rows"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/staff", admin.AccessToken, nil), &staff)
	if !containsRole(staff.Rows, model.RoleKiemDuyet) {
		t.Fatalf("trang Nhân viên thiếu người kiểm duyệt: %+v", staff.Rows)
	}
	kd := e.login(t, "kd_binh", testPass)
	hid := e.newHouse(t, ctv, 5, 5300, 10.81)

	cases := []struct {
		name string
		who  authData
		path string
		want int
	}{
		// người kiểm duyệt: duyệt, công trình, bản đồ, CTV, phiếu chi, đối chiếu, cấu hình, nhà thầu
		{"kd", kd, "/api/v1/admin/queue", http.StatusOK},
		{"kd", kd, "/api/v1/houses", http.StatusOK},
		{"kd", kd, fmt.Sprintf("/api/v1/houses/%d", hid), http.StatusOK},
		{"kd", kd, "/api/v1/map", http.StatusOK},
		{"kd", kd, "/api/v1/ctvs", http.StatusOK},
		{"kd", kd, "/api/v1/accounting", http.StatusOK},
		{"kd", kd, "/api/v1/batches", http.StatusOK},
		{"kd", kd, "/api/v1/accounting/messenger", http.StatusServiceUnavailable}, // vào được; bản thử không nối UniInbox
		{"kd", kd, "/api/v1/settings", http.StatusOK},
		{"kd", kd, "/api/v1/settings/ai-rules", http.StatusOK},
		{"kd", kd, "/api/v1/contractors", http.StatusOK},
		{"kd", kd, "/api/v1/staff", http.StatusForbidden},
		{"kd", kd, "/api/v1/admin/activity", http.StatusForbidden},
		{"kd", kd, "/api/v1/admin/feedback", http.StatusForbidden},
		{"kd", kd, "/api/v1/accounting/export", http.StatusForbidden},
		{"kd", kd, "/api/v1/reports/export", http.StatusForbidden},
		{"kd", kd, fmt.Sprintf("/api/v1/houses/%d/appraisals", hid), http.StatusForbidden},
		// kế toán: không Bản đồ, Nhà thầu, khách hàng
		{"kt", kt, "/api/v1/map", http.StatusForbidden},
		{"kt", kt, "/api/v1/contractors", http.StatusForbidden},
		{"kt", kt, "/api/v1/customers", http.StatusForbidden},
		{"kt", kt, "/api/v1/dezon/projects", http.StatusForbidden},
		{"kt", kt, "/api/v1/accounting", http.StatusOK},
		{"kt", kt, "/api/v1/houses", http.StatusOK},
		// sale: CTV (che tiền), nhà thầu dùng app, bản đồ sale; không hồ sơ đầy đủ, không tiền
		{"sale", sale, "/api/v1/ctvs", http.StatusOK},
		{"sale", sale, fmt.Sprintf("/api/v1/ctvs/%d", ctv.User.ID), http.StatusOK},
		{"sale", sale, "/api/v1/admin/nt", http.StatusOK},
		{"sale", sale, "/api/v1/customers", http.StatusOK},
		{"sale", sale, fmt.Sprintf("/api/v1/houses/%d/appraisals", hid), http.StatusNotFound}, // chưa duyệt: sale không thấy (sale_duyet_test)
		{"sale", sale, "/api/v1/houses", http.StatusForbidden},
		{"sale", sale, "/api/v1/map", http.StatusForbidden},
		{"sale", sale, "/api/v1/batches", http.StatusForbidden},
		{"sale", sale, "/api/v1/reports", http.StatusForbidden},
		{"sale", sale, "/api/v1/accounting/messenger", http.StatusForbidden},
		// thẩm định viên: nhà thầu (xem), bản đồ sale; không CTV
		{"td", td, "/api/v1/contractors", http.StatusOK},
		{"td", td, "/api/v1/sale/map", http.StatusOK},
		{"td", td, "/api/v1/ctvs", http.StatusOK}, // slide 16/12/2026: thẩm định viên xem CTV như sale
		{"td", td, "/api/v1/map", http.StatusForbidden},
		// admin xem điểm thẩm định, nhật ký thao tác
		{"admin", admin, fmt.Sprintf("/api/v1/houses/%d/appraisals", hid), http.StatusOK},
		{"admin", admin, "/api/v1/admin/activity", http.StatusOK},
		// 18/12/2026: admin xem và lập phiếu chi như kế toán; tải file chuyển khoản chỉ kế toán
		{"admin", admin, "/api/v1/accounting", http.StatusOK},
		{"admin", admin, fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID), http.StatusOK},
		{"admin", admin, "/api/v1/accounting/export", http.StatusForbidden},
	}
	for _, c := range cases {
		if r := e.do(t, http.MethodGet, c.path, c.who.AccessToken, nil); r.Status != c.want {
			t.Errorf("%s GET %s: %d, muốn %d (%s)", c.name, c.path, r.Status, c.want, r.Raw)
		}
	}

	// thao tác: sửa giá, thưởng / trừ chỉ admin + kiểm duyệt (kế toán không); thêm nhà thầu vào app: sale được
	amount := fmt.Sprintf("/api/v1/houses/%d/amount", hid)
	expectStatus(t, e.do(t, http.MethodPut, amount, kt.AccessToken, map[string]any{"amount": 1000, "reason": "x"}), http.StatusForbidden)
	adj := fmt.Sprintf("/api/v1/ctvs/%d/adjustments", ctv.User.ID)
	expectStatus(t, e.do(t, http.MethodPost, adj, kt.AccessToken, map[string]any{"amount": 5000, "reason": "thưởng"}), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodPost, adj, kd.AccessToken, map[string]any{"amount": 5000, "reason": "thưởng"}), http.StatusCreated)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/review", hid), kd.AccessToken,
		map[string]string{"action": "duyet"}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPut, amount, kd.AccessToken, map[string]any{"amount": 90000, "reason": "sửa giá"}), http.StatusOK)

	// người kiểm duyệt khoá được CTV, không khoá được nhân viên
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/users/%d/lock", kt.User.ID), kd.AccessToken,
		map[string]bool{"locked": true}), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/users/%d/lock", ctv.User.ID), kd.AccessToken,
		map[string]bool{"locked": true}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/users/%d/lock", ctv.User.ID), kd.AccessToken,
		map[string]bool{"locked": false}), http.StatusOK)

	// nhật ký thao tác: admin xem việc người kiểm duyệt đã làm hôm nay
	var act struct {
		Rows []model.Log `json:"rows"`
		Day  string      `json:"day"`
	}
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/admin/activity?user=%d", kd.User.ID), admin.AccessToken, nil), &act)
	got := map[string]bool{}
	for _, l := range act.Rows {
		if l.UserName != "Kiểm Duyệt Bình" {
			t.Fatalf("nhật ký lọc theo người lẫn người khác: %+v", l)
		}
		if l.UserRole != model.RoleKiemDuyet { // slide (Mai): nhật ký hiện vai trò người làm
			t.Fatalf("nhật ký thiếu vai trò người làm: %+v", l)
		}
		got[l.Action] = true
	}
	for _, a := range []string{service.ActApprove, service.ActAmount, service.ActAdjust, service.ActLock} {
		if !got[a] {
			t.Errorf("nhật ký thiếu %q: %+v", a, act.Rows)
		}
	}
	if act.Day == "" {
		t.Fatalf("nhật ký không trả ngày")
	}
}

// Che dữ liệu theo trường (trang 9): kế toán không thấy nhà thầu, kết quả AI; sale thấy liên hệ CTV, không thấy tiền;
// thẩm định viên dùng bản đồ sale nhưng không có lớp CTV.
func TestPhanQuyenFields(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV Hoà")
	admin := e.staff(t, model.RoleAdmin)
	kt := e.staff(t, model.RoleKetoan)
	sale := e.staff(t, model.RoleSale)
	td := e.staff(t, model.RoleThamDinh)
	hid := e.newHouse(t, ctv, 5, 5400, 10.82)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/review", hid), admin.AccessToken,
		map[string]string{"action": "duyet"}), http.StatusOK)

	// kế toán: hồ sơ không có tên / SĐT nhà thầu; admin vẫn thấy
	var d struct {
		House model.House `json:"house"`
	}
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", hid), admin.AccessToken, nil), &d)
	if d.House.ContractorPhone == "" {
		t.Fatalf("admin phải thấy SĐT nhà thầu: %+v", d.House)
	}
	r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", hid), kt.AccessToken, nil)
	decodeData(t, r, &d)
	if d.House.ContractorPhone != "" || d.House.ContractorName != "" || strings.Contains(string(r.Raw), "ai_diff") {
		t.Fatalf("kế toán thấy nhà thầu / AI: %s", r.Raw)
	}
	if d.House.CTVName == "" || d.House.Amount == 0 {
		t.Fatalf("kế toán phải thấy CTV, tiền: %+v", d.House)
	}
	var ov struct {
		Rows []model.House `json:"rows"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/houses", kt.AccessToken, nil), &ov)
	for _, h := range ov.Rows {
		if h.ContractorPhone != "" || h.ContractorName != "" {
			t.Fatalf("danh sách kế toán có nhà thầu: %+v", h)
		}
	}
	// trang chi trả, trang 1 CTV của kế toán cũng không có nhà thầu (22/12/2026: trước đây 2 trang này trả nguyên hồ sơ)
	for _, path := range []string{fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID), fmt.Sprintf("/api/v1/ctvs/%d", ctv.User.ID)} {
		var pg struct {
			Rows []model.House `json:"rows"`
		}
		decodeData(t, e.do(t, http.MethodGet, path, kt.AccessToken, nil), &pg)
		if len(pg.Rows) == 0 {
			t.Fatalf("%s: không có hồ sơ", path)
		}
		for _, h := range pg.Rows {
			if h.ContractorPhone != "" || h.ContractorName != "" {
				t.Fatalf("%s: kế toán thấy nhà thầu: %+v", path, h)
			}
		}
	}

	// sale: danh sách CTV có SĐT, không tiền; trang 1 CTV có số tài khoản đầy đủ, không thu nhập / hồ sơ
	var list struct {
		Rows []repository.CTVRow `json:"rows"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/ctvs", sale.AccessToken, nil), &list)
	if len(list.Rows) == 0 || list.Rows[0].Phone == "" {
		t.Fatalf("sale phải thấy SĐT CTV: %+v", list.Rows)
	}
	for _, row := range list.Rows {
		if row.Paid != 0 || row.Owed != 0 {
			t.Fatalf("sale thấy tiền CTV: %+v", row)
		}
	}
	r = e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/ctvs/%d", ctv.User.ID), sale.AccessToken, nil)
	var cd service.CTVDetail
	decodeData(t, r, &cd)
	if cd.Bank.No != "0123456789" || cd.Phone == "" {
		t.Fatalf("sale phải thấy STK, SĐT CTV: %s", r.Raw)
	}
	if cd.Money != (model.Money{}) || len(cd.Rows) != 0 || len(cd.Pays) != 0 || cd.Found != 0 {
		t.Fatalf("sale thấy tiền / hồ sơ CTV: %s", r.Raw)
	}
	// admin vẫn thấy đủ hồ sơ của CTV
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/ctvs/%d", ctv.User.ID), admin.AccessToken, nil), &cd)
	if cd.Found != 1 || cd.Money == (model.Money{}) {
		t.Fatalf("admin phải thấy hồ sơ, tiền CTV: %+v", cd)
	}

	// bản đồ sale: sale có lớp CTV; thẩm định viên không
	var sm struct {
		CTVPins *[]service.CTVPin `json:"ctv_pins"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/sale/map", sale.AccessToken, nil), &sm)
	if sm.CTVPins == nil {
		t.Fatalf("bản đồ sale thiếu lớp CTV")
	}
	r = e.do(t, http.MethodGet, "/api/v1/sale/map", td.AccessToken, nil)
	if strings.Contains(string(r.Raw), "ctv_pins") || strings.Contains(string(r.Raw), "customers") {
		t.Fatalf("thẩm định viên thấy lớp CTV / khách hàng: %s", r.Raw)
	}

	// điểm thẩm định: thẩm định viên chấm, sale + admin xem điểm trung bình
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/appraisal", hid), td.AccessToken,
		map[string]any{"scores": map[string]int{"ve_sinh": 4, "be_tong": 2}, "note": "ổn"}), http.StatusOK)
	var sum service.AppraisalSummary
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d/appraisals", hid), sale.AccessToken, nil), &sum)
	if len(sum.Rows) != 1 || sum.Total != 6 || sum.MaxTotal != 36 || sum.Rows[0].By == "" {
		t.Fatalf("điểm thẩm định cho sale: %+v", sum)
	}
	expectStatus(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d/appraisals", hid), kt.AccessToken, nil), http.StatusForbidden)
}

func containsRole(us []model.User, role string) bool {
	for _, u := range us {
		if u.Role == role {
			return true
		}
	}
	return false
}
