package tests

import (
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// Slide 29/12/2026: nhãn "Đã thẩm định" ở hồ sơ năng lực công khai và bộ lọc Khám phá chỉ khi nhà thầu có ít nhất 1 công
// trình đã được thẩm định viên chấm. Tài khoản đã xác minh (admin thêm / tích Lark) mà chưa có công trình thẩm định: không nhãn.
func TestNTAppraisedBadge(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	ctv := e.register(t, "CTV chụp nhà thầu")
	const done, none = "0908666001", "0908666002"

	type nt struct{ tok, code string }
	open := func(phone, company string, seed uint64) nt {
		t.Helper()
		expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/nt", admin.AccessToken,
			map[string]string{"phone": phone, "name": "A", "company": company}), http.StatusOK)
		tok := ntLogin(t, e, phone)
		r := e.do(t, http.MethodPost, "/api/v1/nt/projects", tok, map[string]string{"name": "Nhà phố " + company, "address": "12 Lê Lợi"})
		expectStatus(t, r, http.StatusCreated)
		var cp struct {
			Project struct {
				ID int64 `json:"id"`
			} `json:"project"`
		}
		decodeData(t, r, &cp)
		expectStatus(t, e.postLog(t, cp.Project.ID, tok, [][2]string{{"note", "Đổ sàn"}}, []string{"a.jpg"}, [][]byte{photo(t, seed)}), http.StatusCreated)
		var pf struct {
			Code string `json:"code"`
		}
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/nt/portfolio", tok, nil), &pf)
		return nt{tok, pf.Code}
	}
	a, b := open(done, "Thẩm Định Một", 66001), open(none, "Chưa Chấm Hai", 66002)

	// CTV chụp công trình của nhà thầu thứ nhất, admin chấm phiếu thẩm định
	hid := e.newHouseP(t, ctv, 5, 66010, 10.83, done)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/appraisal", hid), admin.AccessToken,
		map[string]any{"scores": map[string]int{"mep": 3}}), http.StatusOK)

	verified := func(code string) bool {
		t.Helper()
		var p struct {
			Verified bool `json:"verified"`
		}
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/public/nt/"+code, "", nil), &p)
		return p.Verified
	}
	if !verified(a.code) || verified(b.code) {
		t.Fatalf("hồ sơ năng lực: đã thẩm định %v, chưa chấm %v", verified(a.code), verified(b.code))
	}

	var ex struct {
		Items []struct {
			Phone    string `json:"phone"`
			Verified bool   `json:"verified"`
		} `json:"items"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/public/nt/explore?filter=verified", "", nil), &ex)
	if len(ex.Items) != 1 || ex.Items[0].Phone != done || !ex.Items[0].Verified {
		t.Fatalf("Khám phá lọc Đã thẩm định: %+v", ex.Items)
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/public/nt/explore", "", nil), &ex)
	for _, it := range ex.Items {
		if it.Verified != (it.Phone == done) {
			t.Fatalf("Khám phá: nhãn sai %+v", ex.Items)
		}
	}
}
