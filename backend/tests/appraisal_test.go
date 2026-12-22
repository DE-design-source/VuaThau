package tests

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"vuathau/backend/internal/database"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Thẩm định viên: admin thêm tài khoản; thẩm định viên xem công trình + ảnh, lưu phiếu chấm sao của riêng mình.
// Vai trò khác không xem / lưu được phiếu.
func TestAppraisal(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV")
	admin := e.staff(t, model.RoleAdmin)
	hid := e.newHouse(t, ctv, 5, 5100, 10.80)

	// 16/12/2026: thẩm định viên = CTV + quyền thẩm định (ctv_tham_dinh_test); không tạo tài khoản thẩm định riêng nữa.
	// Vai trò thamdinh cũ (chỉ còn trong dữ liệu thử) vẫn chấm được.
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/staff", admin.AccessToken,
		map[string]string{"login": "td_an", "name": "Thẩm Định An", "role": model.RoleThamDinh, "password": testPass}), http.StatusBadRequest)
	td := e.staff(t, model.RoleThamDinh)
	td2 := e.staff(t, model.RoleThamDinh)

	// xem được danh sách, chi tiết, ảnh công trình
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/houses", td.AccessToken, nil), http.StatusOK)
	r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", hid), td.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var d struct {
		Photos []model.Photo `json:"photos"`
	}
	decodeData(t, r, &d)
	if ph := e.getRaw(t, fmt.Sprintf("/api/v1/photos/%d", d.Photos[0].ID), td.AccessToken); ph.Status != http.StatusOK {
		t.Fatalf("thẩm định viên xem ảnh: %d", ph.Status)
	}

	path := fmt.Sprintf("/api/v1/houses/%d/appraisal", hid)
	// phiếu trống: đủ 9 tiêu chí, chưa chấm
	var v service.AppraisalView
	decodeData(t, e.do(t, http.MethodGet, path, td.AccessToken, nil), &v)
	if len(v.Criteria) != 9 || v.MaxStars != 4 || len(v.Scores) != 0 || v.UpdatedAt != nil {
		t.Fatalf("phiếu trống: %+v", v)
	}

	// dữ liệu sai
	for _, body := range []map[string]any{
		{"scores": map[string]int{"mep": 5}},
		{"scores": map[string]int{"khong_co": 2}},
		{"scores": map[string]int{"mep": 0}, "note": "  "},
	} {
		expectStatus(t, e.do(t, http.MethodPut, path, td.AccessToken, body), http.StatusBadRequest)
	}
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/houses/999999/appraisal", td.AccessToken,
		map[string]any{"scores": map[string]int{"mep": 3}}), http.StatusNotFound)

	// lưu rồi sửa: 0 sao là bỏ chấm tiêu chí đó
	expectStatus(t, e.do(t, http.MethodPut, path, td.AccessToken,
		map[string]any{"scores": map[string]int{"mep": 3, "ve_sinh": 2}, "note": "Bao che tốt"}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPut, path, td.AccessToken,
		map[string]any{"scores": map[string]int{"mep": 4, "ve_sinh": 0}, "note": "Bao che tốt, MEP gọn"}), http.StatusOK)
	var saved service.AppraisalView
	decodeData(t, e.do(t, http.MethodGet, path, td.AccessToken, nil), &saved)
	if len(saved.Scores) != 1 || saved.Scores["mep"] != 4 || saved.Note != "Bao che tốt, MEP gọn" || saved.UpdatedAt == nil {
		t.Fatalf("phiếu đã lưu: %+v", saved.Appraisal)
	}

	// mỗi thẩm định viên 1 phiếu riêng
	var other service.AppraisalView
	decodeData(t, e.do(t, http.MethodGet, path, td2.AccessToken, nil), &other)
	if len(other.Scores) != 0 || other.Note != "" {
		t.Fatalf("thẩm định viên khác thấy phiếu của người khác: %+v", other.Appraisal)
	}

	// vai trò khác: không có phiếu (admin chấm được từ 17/12/2026, xem TestMenuThamDinh); thẩm định viên không vào trang admin
	for _, who := range []authData{ctv, e.staff(t, model.RoleKetoan), e.staff(t, model.RoleSale)} {
		expectStatus(t, e.do(t, http.MethodGet, path, who.AccessToken, nil), http.StatusForbidden)
	}
	for _, p := range []string{"/api/v1/admin/queue", "/api/v1/staff", "/api/v1/settings", "/api/v1/accounting", "/api/v1/ctv/home"} {
		expectStatus(t, e.do(t, http.MethodGet, p, td.AccessToken, nil), http.StatusForbidden)
	}
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/review", hid), td.AccessToken,
		map[string]string{"action": "duyet"}), http.StatusForbidden)

	// deploy chạy lại mọi migration (006, 020 dựng lại users_role_check): không lỗi khi đã có thẩm định viên
	if _, err := database.Migrate(context.Background(), e.db, filepath.Join("..", "migrations")); err != nil {
		t.Fatalf("chạy lại migration khi có thẩm định viên: %v", err)
	}
}

// Slide 23 (22/12/2026): hồ sơ chỉ chụp ngoài: 4 tiêu chí không thấy được (bê tông, MEP, sàn, trần) không áp dụng,
// không lưu điểm, không tính vào tổng.
func TestAppraisalNotApplicable(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV")
	admin := e.staff(t, model.RoleAdmin)
	hid := e.newHouse(t, ctv, 5, 5200, 10.81)
	e.roExec(t, `UPDATE houses SET scope = 'ngoai' WHERE id = $1`, hid)

	path := fmt.Sprintf("/api/v1/houses/%d/appraisal", hid)
	var v service.AppraisalView
	decodeData(t, e.do(t, http.MethodGet, path, admin.AccessToken, nil), &v)
	if fmt.Sprint(v.NA) != "[be_tong mep ht_san ht_tran]" {
		t.Fatalf("na = %v", v.NA)
	}
	expectStatus(t, e.do(t, http.MethodPut, path, admin.AccessToken,
		map[string]any{"scores": map[string]int{"mep": 4, "ve_sinh": 2}}), http.StatusOK)
	decodeData(t, e.do(t, http.MethodGet, path, admin.AccessToken, nil), &v)
	if len(v.Scores) != 1 || v.Scores["ve_sinh"] != 2 {
		t.Fatalf("tiêu chí không áp dụng vẫn lưu: %+v", v.Scores)
	}
	var sum service.AppraisalSummary
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d/appraisals", hid), admin.AccessToken, nil), &sum)
	if sum.MaxTotal != 5*4 || sum.Total != 2 || len(sum.NA) != 4 {
		t.Fatalf("tổng: %+v", sum)
	}

	e.roExec(t, `UPDATE houses SET scope = 'trong_ngoai' WHERE id = $1`, hid)
	decodeData(t, e.do(t, http.MethodGet, path, admin.AccessToken, nil), &v)
	if len(v.NA) != 0 {
		t.Fatalf("chụp trong + ngoài vẫn có tiêu chí không áp dụng: %v", v.NA)
	}
}

// Slide 31: câu mẫu ghi chú thẩm định có sẵn 3 + 3 câu, admin (và người kiểm duyệt, như Cấu hình) sửa được.
func TestAppraisalTips(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin, ctv := e.staff(t, model.RoleAdmin), e.register(t, "CTV")
	var c service.Config
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/config", "", nil), &c)
	if fmt.Sprint(c.AppraisalTips.Good) != "[Công trường gọn gàng Bao che đầy đủ Biển báo rõ thông tin]" || len(c.AppraisalTips.Care) != 3 {
		t.Fatalf("câu mẫu ban đầu: %+v", c.AppraisalTips)
	}
	body := map[string]any{"good": []string{" Gọn  gàng ", "Gọn gàng", ""}, "care": []string{}}
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/appraisal-tips", ctv.AccessToken, body), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/appraisal-tips", admin.AccessToken, body), http.StatusOK)
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/config", "", nil), &c)
	if fmt.Sprint(c.AppraisalTips.Good) != "[Gọn gàng]" || len(c.AppraisalTips.Care) != 0 {
		t.Fatalf("câu mẫu sau khi lưu: %+v", c.AppraisalTips)
	}
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/appraisal-tips", admin.AccessToken,
		map[string]any{"good": []string{strings.Repeat("a", 61)}}), http.StatusBadRequest)
}
