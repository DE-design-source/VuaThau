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

// Thẩm định viên (web) chỉ thấy hồ sơ chờ duyệt, trả lại, đã duyệt, đã thanh toán như trên app:
// hồ sơ bị từ chối / nháp của CTV khác không xem, không chấm được, không đếm trên chip.
func TestAppraiserHidesRejected(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV có hồ sơ từ chối")
	admin := e.staff(t, model.RoleAdmin)
	td := e.staff(t, model.RoleThamDinh)
	ok := e.newHouse(t, ctv, 5, 18121, 10.42)
	bad := e.newHouse(t, ctv, 5, 58122, 10.43)
	expectStatus(t, raReview(t, e, admin.AccessToken, bad, map[string]any{"action": "tu_choi", "reason": "ảnh mờ"}), http.StatusOK)

	expectStatus(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", ok), td.AccessToken, nil), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", bad), td.AccessToken, nil), http.StatusNotFound)
	expectStatus(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d/appraisal", bad), td.AccessToken, nil), http.StatusNotFound)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/appraisal", bad), td.AccessToken,
		map[string]any{"scores": map[string]int{"mep": 3}}), http.StatusNotFound)
	// admin vẫn chấm được mọi hồ sơ
	expectStatus(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d/appraisal", bad), admin.AccessToken, nil), http.StatusOK)

	var ov struct {
		Found int            `json:"found"`
		Chips map[string]int `json:"chips"`
	}
	r := e.do(t, http.MethodGet, "/api/v1/houses?status=tu_choi", td.AccessToken, nil)
	decodeData(t, r, &ov)
	if ov.Found != 1 || ov.Chips["tu_choi"] != 0 || ov.Chips["nhap"] != 0 {
		t.Fatalf("thẩm định viên thấy hồ sơ từ chối / nháp: %s", r.Raw)
	}
	r = e.do(t, http.MethodGet, "/api/v1/houses", td.AccessToken, nil)
	decodeData(t, r, &ov)
	if ov.Found != 1 {
		t.Fatalf("danh sách thẩm định viên: %s", r.Raw)
	}
}
