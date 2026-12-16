package tests

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/service"
)

// Phân quyền v0.5 (16/12/2026): tài khoản sale chỉ thấy công trình đã duyệt; bản đồ công khai, admin, thẩm định giữ như cũ.
func TestSaleChiThayDaDuyet(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV")
	sale := e.staff(t, model.RoleSale)
	td := e.staff(t, model.RoleThamDinh)
	phone := e.newPhone()
	hid := e.newHouseP(t, ctv, 5, 9100, 10.83, phone) // đang chờ duyệt
	pid := roOne[int64](t, e, `SELECT MIN(id) FROM photos WHERE house_id = $1`, hid)

	onMap := func(tok string) bool {
		var d service.SaleMapData
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/sale/map", tok, nil), &d)
		return slices.ContainsFunc(d.Points, func(p repository.SalePoint) bool { return p.ID == hid })
	}
	inList := func(tok string) bool {
		var l service.SaleProjectList
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/sale/projects?q="+phone, tok, nil), &l)
		return slices.ContainsFunc(l.Rows, func(p repository.SaleProject) bool { return p.ID == hid })
	}
	contractors := func(tok string) int {
		var c struct {
			Rows []repository.Contractor `json:"rows"`
		}
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/sale/contractors?q="+phone, tok, nil), &c)
		return len(c.Rows)
	}
	project := fmt.Sprintf("/api/v1/sale/projects/%d", hid)
	photo := fmt.Sprintf("/api/v1/photos/%d", pid)
	appraisals := fmt.Sprintf("/api/v1/houses/%d/appraisals", hid)

	// chưa duyệt: sale không thấy ở đâu cả
	if onMap(sale.AccessToken) || inList(sale.AccessToken) || contractors(sale.AccessToken) != 0 {
		t.Fatal("sale thấy công trình chưa duyệt")
	}
	expectStatus(t, e.do(t, http.MethodGet, project, sale.AccessToken, nil), http.StatusNotFound)
	expectStatus(t, e.getRaw(t, photo, sale.AccessToken), http.StatusNotFound)
	expectStatus(t, e.do(t, http.MethodGet, appraisals, sale.AccessToken, nil), http.StatusNotFound)
	// thẩm định viên và bản đồ công khai vẫn thấy hồ sơ đang chờ duyệt
	if !onMap(td.AccessToken) || !inList(td.AccessToken) {
		t.Fatal("thẩm định viên mất công trình đang chờ duyệt")
	}
	expectStatus(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/public/projects/%d", hid), "", nil), http.StatusOK)

	// đã duyệt: sale thấy đủ
	e.roExec(t, `UPDATE houses SET status = 'da_duyet' WHERE id = $1`, hid)
	if !onMap(sale.AccessToken) || !inList(sale.AccessToken) || contractors(sale.AccessToken) != 1 {
		t.Fatal("sale không thấy công trình đã duyệt")
	}
	expectStatus(t, e.do(t, http.MethodGet, project, sale.AccessToken, nil), http.StatusOK)
	expectStatus(t, e.getRaw(t, photo, sale.AccessToken), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodGet, appraisals, sale.AccessToken, nil), http.StatusOK)

	// trang Nhà thầu: mỗi nhà thầu có giai đoạn + loại các công trình (bộ lọc công trình, góp ý 16/12/2026)
	e.roExec(t, `UPDATE houses SET stage = ' Phần thô ', kind = 'nha_pho' WHERE id = $1`, hid)
	var nt struct {
		Rows []service.ContractorRow `json:"rows"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/contractors?no_name=1", e.staff(t, model.RoleAdmin).AccessToken, nil), &nt)
	i := slices.IndexFunc(nt.Rows, func(r service.ContractorRow) bool { return r.Phone == phone || r.Key == phone })
	if i < 0 || !slices.Equal(nt.Rows[i].Stages, []string{"Phần thô"}) || !slices.Equal(nt.Rows[i].Kinds, []string{"nha_pho"}) {
		t.Fatalf("nhà thầu thiếu giai đoạn / loại công trình: %+v", nt.Rows)
	}
}
