package tests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// 1 SĐT nhiều vai trò (31/12/2026): cùng số có tài khoản CTV và tài khoản nhà thầu riêng; ô nào vào đúng tài khoản ô đó;
// đăng ký vai trò thứ hai điền sẵn tên; xoá tài khoản chỉ xoá đúng vai trò đó.
func TestMotSDTNhieuVaiTro(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctx := context.Background()
	ctv := e.register(t, "Anh Hai")
	phone := ctv.User.Username

	type login struct {
		Registered  bool       `json:"registered"`
		Name        string     `json:"name"`
		AccessToken string     `json:"access_token"`
		User        model.User `json:"user"`
	}
	phoneLogin := func(as string, want int) login {
		t.Helper()
		r := e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": phone, "as": as})
		expectStatus(t, r, want)
		var l login
		if want == http.StatusOK {
			decodeData(t, r, &l)
		}
		return l
	}

	// số đang là CTV, chọn ô Nhà thầu: chưa có tài khoản nhà thầu -> sang Đăng ký, điền sẵn tên (không báo nhầm ô)
	if l := phoneLogin(model.RoleNhaThau, http.StatusOK); l.Registered || l.Name != "Anh Hai" || l.AccessToken != "" {
		t.Fatalf("ô Nhà thầu của số CTV: %+v", l)
	}
	reg := map[string]any{"name": "Anh Hai", "phone": phone, "company": "Cty xd Anh Hai", "province": "TP. Hồ Chí Minh"}
	r := e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", reg)
	expectStatus(t, r, http.StatusCreated)
	var nt authData
	decodeData(t, r, &nt)
	if nt.User.Role != model.RoleNhaThau || nt.User.ID == ctv.User.ID || nt.User.Username != phone {
		t.Fatalf("đăng ký nhà thầu cho số CTV: %s", r.Raw)
	}

	// ô nào vào đúng tài khoản ô đó; app cũ (không gửi ô) vào CTV như trước
	if l := phoneLogin(model.RoleCTV, http.StatusOK); l.User.ID != ctv.User.ID {
		t.Fatalf("ô CTV: %+v", l.User)
	}
	if l := phoneLogin(model.RoleNhaThau, http.StatusOK); l.User.ID != nt.User.ID {
		t.Fatalf("ô Nhà thầu: %+v", l.User)
	}
	if l := phoneLogin("", http.StatusOK); l.User.ID != ctv.User.ID {
		t.Fatalf("app cũ: %+v", l.User)
	}
	phoneLogin(model.RoleThamDinh, http.StatusConflict) // CTV chưa có quyền thẩm định

	// đăng ký trùng đúng vai trò vẫn bị chặn
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/register", "", ctvBody("Anh Hai", phone)), http.StatusConflict)
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", reg), http.StatusConflict)

	// chuyển vai trò: vào tài khoản vai trò kia của cùng số, không đổi vai trò tài khoản đang dùng
	r = e.do(t, http.MethodPost, "/api/v1/auth/switch-role", ctv.AccessToken, map[string]string{"role": model.RoleNhaThau})
	expectStatus(t, r, http.StatusOK)
	var sw authData
	decodeData(t, r, &sw)
	if sw.User.ID != nt.User.ID {
		t.Fatalf("chuyển vai trò: %s", r.Raw)
	}

	// nhà thầu tự xoá tài khoản: CTV cùng số vẫn vào được; dấu đã xoá chỉ cho vai trò nhà thầu
	expectStatus(t, e.do(t, http.MethodDelete, "/api/v1/me", nt.AccessToken, nil), http.StatusOK)
	if l := phoneLogin(model.RoleCTV, http.StatusOK); l.User.ID != ctv.User.ID {
		t.Fatalf("CTV sau khi nhà thầu xoá: %+v", l.User)
	}
	if l := phoneLogin(model.RoleNhaThau, http.StatusOK); l.Registered {
		t.Fatalf("ô Nhà thầu sau khi xoá: %+v", l)
	}
	hash := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	var byRole, legacy bool
	if err := e.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM deleted_phones WHERE phone_hash = $1),
		EXISTS (SELECT 1 FROM deleted_phones WHERE phone_hash = $2)`, hash("nhathau:"+phone), hash(phone)).Scan(&byRole, &legacy); err != nil {
		t.Fatal(err)
	}
	if !byRole || legacy {
		t.Fatalf("dấu đã xoá theo vai trò: nhathau=%v cũ=%v", byRole, legacy)
	}
}

// CTV tự xoá tài khoản không được xoá hồ sơ đăng ký nhà thầu (contractors 'app-<sđt>') của cùng số.
func TestCTVXoaGiuHoSoNhaThauCungSo(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctx := context.Background()
	ctv := e.register(t, "Chị Ba")
	phone := ctv.User.Username
	reg := map[string]any{"name": "Chị Ba", "phone": phone, "company": "Cty Chị Ba", "province": "Hà Nội"}
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", reg), http.StatusCreated)
	count := func() (n int) {
		t.Helper()
		if err := e.db.QueryRow(ctx, `SELECT count(*) FROM contractors WHERE lark_record = 'app-' || $1`, phone).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count() != 1 {
		t.Fatalf("chưa có hồ sơ nhà thầu app-%s", phone)
	}
	expectStatus(t, e.do(t, http.MethodDelete, "/api/v1/me", ctv.AccessToken, nil), http.StatusOK)
	if count() != 1 {
		t.Fatal("CTV tự xoá đã xoá luôn hồ sơ nhà thầu cùng số")
	}
}

// Tab Tài khoản ở trang CTV: admin / người kiểm duyệt thấy các tài khoản khác cùng SĐT; kế toán, sale không nhận.
func TestCTVTaiKhoanCungSo(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "Anh Tư")
	phone := ctv.User.Username
	reg := map[string]any{"name": "Anh Tư", "phone": phone, "company": "Cty Anh Tư", "province": "Hà Nội"}
	r := e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", reg)
	expectStatus(t, r, http.StatusCreated)
	var nt authData
	decodeData(t, r, &nt)
	type detail struct {
		SamePhone []struct {
			ID    int64  `json:"id"`
			Role  string `json:"role"`
			Phone string `json:"phone"`
		} `json:"same_phone"`
	}
	get := func(role string) detail {
		t.Helper()
		r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/ctvs/%d", ctv.User.ID), e.staff(t, role).AccessToken, nil)
		expectStatus(t, r, http.StatusOK)
		var d detail
		decodeData(t, r, &d)
		return d
	}
	for _, role := range []string{model.RoleAdmin, model.RoleKiemDuyet} {
		d := get(role)
		if len(d.SamePhone) != 1 || d.SamePhone[0].ID != nt.User.ID || d.SamePhone[0].Role != model.RoleNhaThau || d.SamePhone[0].Phone != phone {
			t.Fatalf("%s: tài khoản cùng SĐT %+v", role, d.SamePhone)
		}
	}
	if d := get(model.RoleKetoan); d.SamePhone != nil {
		t.Fatalf("kế toán nhận tài khoản cùng SĐT: %+v", d.SamePhone)
	}
	// CTV chỉ có 1 tài khoản: không có danh sách
	solo := e.register(t, "Anh Năm")
	r = e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/ctvs/%d", solo.User.ID), e.staff(t, model.RoleAdmin).AccessToken, nil)
	var d detail
	decodeData(t, r, &d)
	if d.SamePhone != nil {
		t.Fatalf("CTV 1 tài khoản: %+v", d.SamePhone)
	}
}
