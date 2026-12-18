package tests

import (
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// Góp ý 18/12/2026: hồ sơ chờ duyệt thiếu ảnh đạt đang 0đ, admin sửa tiền ngay lúc chờ duyệt; duyệt xong vẫn giữ tiền sửa tay.
func TestSetAmountWhilePending(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV 4 ảnh")
	admin := e.staff(t, model.RoleAdmin)
	kt := e.staff(t, model.RoleKetoan)
	id := e.newHouse(t, ctv, 4, 18120, 10.18)
	if a := e.roAmount(t, id); a != 0 {
		t.Fatalf("4 ảnh đạt lúc gửi: %d (muốn 0)", a)
	}
	path := fmt.Sprintf("/api/v1/houses/%d/amount", id)
	expectStatus(t, e.do(t, http.MethodPut, path, kt.AccessToken, map[string]any{"amount": 35000, "reason": "đủ ảnh"}), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodPut, path, admin.AccessToken, map[string]any{"amount": 35000, "reason": "đủ ảnh"}), http.StatusOK)
	if a := e.roAmount(t, id); a != 35000 {
		t.Fatalf("sửa lúc chờ duyệt: %d", a)
	}
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
	if a := e.roAmount(t, id); a != 35000 {
		t.Fatalf("duyệt xong tiền sửa tay bị đổi: %d", a)
	}

	// hồ sơ từ chối: không sửa được tiền
	bad := e.newHouse(t, ctv, 5, 18320, 11.18)
	expectStatus(t, raReview(t, e, admin.AccessToken, bad, map[string]any{"action": "tu_choi", "reason": "sai công trình"}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/amount", bad), admin.AccessToken,
		map[string]any{"amount": 35000, "reason": "x"}), http.StatusForbidden)
}
