package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Hồ sơ thẩm định viên tự chụp (30/12/2026): phiên thẩm định nhận cả ảnh chọn từ thư viện (không có giờ chụp của
// camera app), không chạy AI, nộp không cần điền gì là ghi nhận (Đã duyệt, 0đ, không vào phiếu chi), gắn hồ sơ CTV
// cùng công trình. CTV thường vẫn chỉ nhận ảnh camera app.
func TestHoSoThamDinh(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	ctv := e.register(t, "CTV chụp tháng trước")
	td := e.register(t, "Thẩm định viên")
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/ctvs/%d/appraiser", td.User.ID), admin.AccessToken, map[string]bool{"on": true}), http.StatusOK)
	e.tdApp.Store(td.AccessToken, true)
	h1 := e.newHouseP(t, ctv, 5, 9100, 10.95, "0907 111 222")

	// ảnh thư viện: không có meta giờ chụp "t"; vị trí gửi kèm để gắn hồ sơ CTV
	gallery := `[{"lat":10.95,"lng":106.7},{"lat":10.95,"lng":106.7}]`
	r := e.upload(t, "/api/v1/houses", td.AccessToken, "files", [][]byte{photo(t, 9201), photo(t, 9202)}, map[string]string{"meta": gallery})
	expectStatus(t, r, http.StatusCreated)
	var up uploadRes
	decodeData(t, r, &up)
	if up.HouseID == nil || up.Added != 2 {
		t.Fatalf("thẩm định viên tải ảnh thư viện: %s", r.Raw)
	}
	hid := *up.HouseID
	var ai string
	if err := e.db.QueryRow(context.Background(), `SELECT ai_state FROM houses WHERE id = $1`, hid).Scan(&ai); err != nil {
		t.Fatal(err)
	}
	if ai == model.AIReading {
		t.Fatalf("hồ sơ thẩm định viên không chạy AI, ai_state = %q", ai)
	}

	// nộp: không điền địa chỉ / nhà thầu vẫn ghi nhận
	r = e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d", hid), td.AccessToken, map[string]any{"submit": true})
	expectStatus(t, r, http.StatusOK)
	var saved struct {
		Submitted bool `json:"submitted"`
	}
	decodeData(t, r, &saved)
	if !saved.Submitted {
		t.Fatalf("nộp hồ sơ thẩm định: %s", r.Raw)
	}
	var status string
	var amount int64
	var of *int64
	if err := e.db.QueryRow(context.Background(), `SELECT status, amount, appraised_house FROM houses WHERE id = $1`, hid).Scan(&status, &amount, &of); err != nil {
		t.Fatal(err)
	}
	if status != model.StatusApproved || amount != 0 || of == nil || *of != h1 {
		t.Fatalf("hồ sơ thẩm định: status %s, %dđ, gắn %v (muốn HS-%05d)", status, amount, of, h1)
	}
	var owed int
	if err := e.db.QueryRow(context.Background(), `SELECT COUNT(*) FROM houses h WHERE h.ctv_id = $1 AND h.status = 'da_duyet' AND NOT h.by_appraiser`, td.User.ID).Scan(&owed); err != nil || owed != 0 {
		t.Fatalf("hồ sơ thẩm định không được vào phiếu chi: %d, %v", owed, err)
	}

	// CTV thường: ảnh thư viện vẫn bị từ chối
	r = e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{photo(t, 9301)}, map[string]string{"meta": `[{"lat":10.95,"lng":106.7}]`})
	if !strings.Contains(string(r.Raw), service.ErrNotAppCamera) {
		t.Fatalf("CTV tải ảnh thư viện phải bị từ chối: %s", r.Raw)
	}
}
