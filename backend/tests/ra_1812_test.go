package tests

import (
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// Phiếu chi chỉ gồm thưởng / trừ (không có hồ sơ) vẫn phải nằm trong lịch sử nhận tiền của CTV,
// khớp với số "Đã nhận" (trước đây JOIN houses làm mất phiếu này).
func TestPayoutsAdjustmentOnlyBatch(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV lịch sử thưởng")
	admin := e.staff(t, model.RoleAdmin)
	kt := e.staff(t, model.RoleKetoan)
	id := e.newHouse(t, ctv, 5, 18120, 10.41)
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
	path := fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID)
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, raPayBody(raGetPayout(t, e, kt.AccessToken, ctv.User.ID), nil)),
		http.StatusCreated)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/ctvs/%d/adjustments", ctv.User.ID), admin.AccessToken,
		map[string]any{"amount": 200000, "reason": "thưởng tháng"}), http.StatusCreated)
	p := raGetPayout(t, e, kt.AccessToken, ctv.User.ID)
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, raPayBody(p, map[string]any{"total": p.Total})), http.StatusCreated)

	var inc struct {
		Money struct {
			Paid int64 `json:"paid"`
		} `json:"money"`
		Pays []struct {
			HouseCount int   `json:"house_count"`
			Total      int64 `json:"total"`
		} `json:"pays"`
	}
	r := e.do(t, http.MethodGet, "/api/v1/ctv/income", ctv.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &inc)
	var sum int64
	for _, x := range inc.Pays {
		sum += x.Total
	}
	if len(inc.Pays) != 2 || inc.Pays[0].Total != 200000 || inc.Pays[0].HouseCount != 0 || sum != inc.Money.Paid {
		t.Fatalf("lịch sử nhận tiền thiếu phiếu chỉ có thưởng: %s", r.Raw)
	}
}

// Admin đổi SĐT đăng nhập của CTV (gán nhầm số người khác): phiên đang mở bằng số cũ phải hết hiệu lực,
// như khi đổi mật khẩu / khoá tài khoản.
func TestSetCTVLoginRevokesSessions(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV đổi số")
	admin := e.staff(t, model.RoleAdmin)
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/me", ctv.AccessToken, nil), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/ctvs/%d/login", ctv.User.ID), admin.AccessToken,
		map[string]any{"phone": e.newPhone()}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/me", ctv.AccessToken, nil), http.StatusUnauthorized)
}
