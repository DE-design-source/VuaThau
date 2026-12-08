package tests

import (
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Gửi duyệt trước với 1 ảnh đạt; tiền vẫn theo mốc số ảnh tối thiểu (chưa đủ: 0đ).
func TestGuiDuyetTu1Anh(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV gửi 1 ảnh")
	admin := e.staff(t, model.RoleAdmin)

	hid := e.newHouse(t, ctv, 1, 9500, 10.61)
	r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", hid), admin.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var det service.HouseDetail
	decodeData(t, r, &det)
	if det.House.Status != model.StatusPending || det.Valid != 1 || det.House.Amount != 0 {
		t.Fatalf("hồ sơ 1 ảnh: %s", r.Raw)
	}
}
