package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"vuathau/backend/internal/model"
)

// Hồ sơ đã gửi giữ giá cũ (audit 11/12/2026, slide 15): đổi giá ở Cấu hình sau khi gửi thì đổi loại chụp / xoá ảnh /
// trang chi tiết vẫn tính theo giá lúc gửi; xoá ảnh không báo nhầm "tiền đang sửa tay". Hồ sơ gửi sau khi đổi giá:
// giá mới.
func TestPriceSnapshotAtSubmit(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	ctv := e.register(t, "CTV giữ giá")
	ctx := context.Background()

	old := e.newHouse(t, ctv, 6, 9900, 10.41) // 6 ảnh: 50.000 (giá mặc định)
	amount := func(id int64) int64 {
		t.Helper()
		var a int64
		if err := e.db.QueryRow(ctx, `SELECT amount FROM houses WHERE id = $1`, id).Scan(&a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	if a := amount(old); a != 50000 {
		t.Fatalf("lúc gửi: %d", a)
	}

	// admin tăng giá
	var st model.Settings
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/settings", admin.AccessToken, nil), &st)
	st.PriceMin, st.PriceMore, st.PriceOut = 40000, 70000, 40000
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/settings", admin.AccessToken, st), http.StatusOK)

	type detail struct {
		Pay      int64            `json:"pay"`
		PayScope map[string]int64 `json:"pay_scope"`
		Photos   []struct {
			ID int64 `json:"id"`
		} `json:"photos"`
	}
	var d detail
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", old), admin.AccessToken, nil), &d)
	if d.Pay != 50000 || d.PayScope[model.ScopeOut] != 35000 || d.PayScope[model.ScopeBoth] != 50000 {
		t.Fatalf("chi tiết hồ sơ gửi trước khi đổi giá: %+v", d)
	}

	// đổi loại chụp: giá cũ (chỉ ngoài tối đa 35.000, không phải 40.000)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/scope", old), admin.AccessToken,
		map[string]string{"scope": model.ScopeOut}), http.StatusOK)
	if a := amount(old); a != 35000 {
		t.Fatalf("chỉ ngoài: %d (muốn 35.000 giá cũ)", a)
	}
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/scope", old), admin.AccessToken,
		map[string]string{"scope": model.ScopeBoth}), http.StatusOK)
	if a := amount(old); a != 50000 {
		t.Fatalf("trong + ngoài: %d (muốn 50.000 giá cũ)", a)
	}

	// xoá 1 ảnh: 5 ảnh -> 35.000 giá cũ, không báo "sửa tay"
	r := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/photos/%d/remove", old, d.Photos[0].ID), admin.AccessToken,
		map[string]string{"reason": "Ảnh mờ"})
	expectStatus(t, r, http.StatusOK)
	if strings.Contains(string(r.Raw), "sửa tay") {
		t.Fatalf("báo nhầm sửa tay: %s", r.Raw)
	}
	if a := amount(old); a != 35000 {
		t.Fatalf("xoá ảnh: %d (muốn 35.000 giá cũ)", a)
	}

	// tiền sửa tay thật thì vẫn giữ nguyên
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/review", old), admin.AccessToken, map[string]string{"action": "duyet"}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/amount", old), admin.AccessToken,
		map[string]any{"amount": 42000, "reason": "thưởng thêm"}), http.StatusOK)
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", old), admin.AccessToken, nil), &d)
	r = e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/photos/%d/remove", old, d.Photos[0].ID), admin.AccessToken,
		map[string]string{"reason": "Trùng"})
	expectStatus(t, r, http.StatusOK)
	if !strings.Contains(string(r.Raw), "sửa tay") || amount(old) != 42000 {
		t.Fatalf("tiền sửa tay: %d, %s", amount(old), r.Raw)
	}

	// hồ sơ gửi sau khi đổi giá: giá mới
	fresh := e.newHouse(t, ctv, 6, 9950, 10.47)
	if a := amount(fresh); a != 70000 {
		t.Fatalf("hồ sơ gửi sau khi đổi giá: %d (muốn 70.000)", a)
	}
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/scope", fresh), admin.AccessToken,
		map[string]string{"scope": model.ScopeOut}), http.StatusOK)
	if a := amount(fresh); a != 40000 {
		t.Fatalf("hồ sơ mới chỉ ngoài: %d (muốn 40.000)", a)
	}

	// hồ sơ cũ chưa lưu bảng giá (gửi trước bản sửa): tính theo giá hiện tại như trước
	if _, err := e.db.Exec(ctx, `UPDATE houses SET prices = NULL WHERE id = $1`, fresh); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/scope", fresh), admin.AccessToken,
		map[string]string{"scope": model.ScopeBoth}), http.StatusOK)
	if a := amount(fresh); a != 70000 {
		t.Fatalf("hồ sơ không có bảng giá: %d (muốn 70.000)", a)
	}
}
