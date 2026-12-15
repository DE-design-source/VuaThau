package tests

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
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

	// admin thêm thẩm định viên; trang Nhân viên không lẫn thẩm định viên
	r := e.do(t, http.MethodPost, "/api/v1/staff", admin.AccessToken,
		map[string]string{"login": "td_an", "name": "Thẩm Định An", "role": model.RoleThamDinh, "password": testPass})
	expectStatus(t, r, http.StatusCreated)
	var list struct {
		Rows []model.User `json:"rows"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/staff?role=thamdinh", admin.AccessToken, nil), &list)
	if len(list.Rows) != 1 || list.Rows[0].Username != "td_an" {
		t.Fatalf("danh sách thẩm định viên: %+v", list.Rows)
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/staff", admin.AccessToken, nil), &list)
	for _, u := range list.Rows {
		if u.Role == model.RoleThamDinh {
			t.Fatalf("trang Nhân viên lẫn thẩm định viên: %+v", list.Rows)
		}
	}
	td := e.login(t, "td_an", testPass)
	td2 := e.staff(t, model.RoleThamDinh)

	// xem được danh sách, chi tiết, ảnh công trình
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/houses", td.AccessToken, nil), http.StatusOK)
	r = e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", hid), td.AccessToken, nil)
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

	// vai trò khác: không có phiếu; thẩm định viên không vào trang admin
	for _, who := range []authData{admin, ctv, e.staff(t, model.RoleKetoan), e.staff(t, model.RoleSale)} {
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
