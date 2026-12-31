package tests

import (
	"net/http"
	"strings"
	"testing"

	"vuathau/backend/internal/model"
)

// POST /auth/switch-role: cùng SĐT chuyển qua lại giữa Cộng tác viên và Nhà thầu (doanh nghiệp).
func TestSwitchRole(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	switchRole := func(tok string, body map[string]string) (apiResp, authData) {
		t.Helper()
		r := e.do(t, http.MethodPost, "/api/v1/auth/switch-role", tok, body)
		var a authData
		if r.Status == http.StatusOK {
			decodeData(t, r, &a)
		}
		return r, a
	}

	ctv := e.register(t, "CTV đổi vai trò")
	phone := ctv.User.Username

	// vai trò sai / trùng vai trò đang dùng
	r, _ := switchRole(ctv.AccessToken, map[string]string{"role": "admin"})
	expectStatus(t, r, http.StatusBadRequest)
	r, _ = switchRole(ctv.AccessToken, map[string]string{"role": model.RoleCTV})
	expectStatus(t, r, http.StatusConflict)

	// CTV -> nhà thầu: token mới vào được màn nhà thầu, hồ sơ công ty có tên vừa nhập, màn CTV bị chặn
	r, nt := switchRole(ctv.AccessToken, map[string]string{"role": model.RoleNhaThau, "company": "Cty Xây dựng Đổi Vai"})
	expectStatus(t, r, http.StatusOK)
	if nt.User.ID != ctv.User.ID || nt.User.Role != model.RoleNhaThau || nt.AccessToken == "" {
		t.Fatalf("sang nhà thầu: %s", r.Raw)
	}
	assertNoPasswordLeak(t, r)
	var home struct {
		Profile struct {
			Company  string `json:"company"`
			Verified bool   `json:"verified"`
		} `json:"profile"`
	}
	hr := e.do(t, http.MethodGet, "/api/v1/nt/home", nt.AccessToken, nil)
	expectStatus(t, hr, http.StatusOK)
	decodeData(t, hr, &home)
	if home.Profile.Company != "Cty Xây dựng Đổi Vai" || !home.Profile.Verified {
		t.Fatalf("hồ sơ công ty: %s", hr.Raw)
	}
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/ctv/home", nt.AccessToken, nil), http.StatusForbidden)
	// đăng nhập bằng SĐT: giờ là nhà thầu; ô CTV không còn tài khoản CTV -> mời đăng ký (1 SĐT nhiều vai trò, 31/12/2026)
	r0 := e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": phone, "as": model.RoleCTV})
	expectStatus(t, r0, http.StatusOK)
	if !strings.Contains(string(r0.Raw), `"registered":false`) {
		t.Fatalf("ô CTV sau khi đổi sang nhà thầu: %s", r0.Raw)
	}
	ntLogin(t, e, phone)

	// nhà thầu -> CTV: vào lại màn CTV
	r, back := switchRole(nt.AccessToken, map[string]string{"role": model.RoleCTV})
	expectStatus(t, r, http.StatusOK)
	if back.User.Role != model.RoleCTV {
		t.Fatalf("về CTV: %s", r.Raw)
	}
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/ctv/home", back.AccessToken, nil), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/nt/home", back.AccessToken, nil), http.StatusForbidden)

	// sang nhà thầu lần nữa: hồ sơ công ty cũ giữ nguyên, không bị tên mới đè
	r, nt = switchRole(back.AccessToken, map[string]string{"role": model.RoleNhaThau, "company": "Tên khác"})
	expectStatus(t, r, http.StatusOK)
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/nt/home", nt.AccessToken, nil), &home)
	if home.Profile.Company != "Cty Xây dựng Đổi Vai" {
		t.Fatalf("hồ sơ công ty bị đè: %q", home.Profile.Company)
	}

	// CTV còn hồ sơ chờ duyệt: không cho sang nhà thầu (tiền chờ duyệt sẽ mất khỏi danh sách CTV), vẫn là CTV
	busy := e.register(t, "CTV còn hồ sơ")
	e.newHouse(t, busy, 3, 9100, 10.80)
	r, _ = switchRole(busy.AccessToken, map[string]string{"role": model.RoleNhaThau, "company": "Cty Bận"})
	expectStatus(t, r, http.StatusConflict)
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/ctv/home", busy.AccessToken, nil), http.StatusOK)

	// nhân viên không dùng được
	admin := e.staff(t, model.RoleAdmin)
	r, _ = switchRole(admin.AccessToken, map[string]string{"role": model.RoleNhaThau})
	expectStatus(t, r, http.StatusForbidden)
	// chưa đăng nhập
	r, _ = switchRole("", map[string]string{"role": model.RoleNhaThau})
	expectStatus(t, r, http.StatusUnauthorized)
}
