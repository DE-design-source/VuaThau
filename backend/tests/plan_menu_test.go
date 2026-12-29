package tests

import (
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// Công tắc mục Xem quy hoạch (trang Cấu hình, 29/12/2026): mặc định bật; admin tắt thì GET /config trả plan_menu false; kế toán không sửa được.
func TestPlanMenuSwitch(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	kt := e.staff(t, model.RoleKetoan)
	read := func() bool {
		var cfg struct {
			PlanMenu bool `json:"plan_menu"`
		}
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/config", "", nil), &cfg)
		return cfg.PlanMenu
	}
	if !read() {
		t.Fatal("mặc định phải bật")
	}
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/settings/plan-menu", kt.AccessToken, map[string]any{"on": false}), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/settings/plan-menu", admin.AccessToken, map[string]any{}), http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/settings/plan-menu", admin.AccessToken, map[string]any{"on": false}), http.StatusOK)
	if read() {
		t.Fatal("đã tắt mà config vẫn bật")
	}
	// lưu giá hồ sơ không làm mất công tắc
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/settings", admin.AccessToken, map[string]any{"price_min": 35000, "price_more": 50000,
		"min_photos": 5, "pay_min": 5, "dup_days": 30, "dup_radius_m": 50}), http.StatusOK)
	if read() {
		t.Fatal("lưu cấu hình giá làm bật lại mục Xem quy hoạch")
	}
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/settings/plan-menu", admin.AccessToken, map[string]any{"on": true}), http.StatusOK)
	if !read() {
		t.Fatal("bật lại không được")
	}
}
