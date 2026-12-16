package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/service"
)

// draftHouse: CTV tải n ảnh, chưa điền thông tin.
func (e *testEnv) draftHouse(t *testing.T, ctv authData, n int, seed uint64, lat float64) int64 {
	t.Helper()
	files := make([][]byte, n)
	for i := range files {
		files[i] = photo(t, seed+uint64(i))
	}
	r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", files, map[string]string{"meta": cameraMeta(n, lat)})
	expectStatus(t, r, http.StatusCreated)
	var up uploadRes
	decodeData(t, r, &up)
	return *up.HouseID
}

type saveRes struct {
	Message   string `json:"message"`
	Submitted bool   `json:"submitted"`
}

// Loại công trình: app mới (gửi khoá "kind") phải chọn loại + số tầng mới gửi được; app cũ không bị chặn.
func TestKindRequiredForNewApp(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV Loại")
	admin := e.staff(t, model.RoleAdmin)
	fields := func(extra map[string]any) map[string]any {
		m := map[string]any{"address": "12 Lê Lợi", "floors": 3, "stage": model.Stages[1], "contractor_name": "Xây dựng ABC",
			"contractor_phone": "0901234567", "submit": true}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	id := e.draftHouse(t, ctv, 5, 9100, 10.81)
	path := fmt.Sprintf("/api/v1/houses/%d", id)

	// loại sai: 400
	r := e.do(t, http.MethodPut, path, ctv.AccessToken, fields(map[string]any{"kind": "lau_dai"}))
	expectStatus(t, r, http.StatusBadRequest)
	// app mới, chưa chọn loại, thiếu số tầng: chặn, nêu đủ 2 ô
	var s saveRes
	decodeData(t, e.do(t, http.MethodPut, path, ctv.AccessToken, fields(map[string]any{"kind": "", "floors": nil})), &s)
	if s.Submitted || !strings.Contains(s.Message, "loại công trình") || !strings.Contains(s.Message, "số tầng") {
		t.Fatalf("phải chặn gửi: %+v", s)
	}
	// app mới nhận ra qua X-App-Build: chi tiết hồ sơ có ô loại công trình trong danh sách cần điền
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+path, nil)
	req.Header.Set("Authorization", "Bearer "+ctv.AccessToken)
	req.Header.Set("X-App-Build", fmt.Sprint(service.KindAppBuild))
	var d struct {
		Todo  []string    `json:"todo"`
		House model.House `json:"house"`
	}
	decodeData(t, e.send(t, req), &d)
	if strings.Join(d.Todo, ";") != "Thiếu loại công trình;Thiếu số tầng" { // lần lưu trước bỏ trống số tầng
		t.Fatalf("todo app mới: %v", d.Todo)
	}
	// app cũ (không header): không có ô loại công trình trong danh sách
	decodeData(t, e.do(t, http.MethodGet, path, ctv.AccessToken, nil), &d)
	if strings.Join(d.Todo, ";") != "Thiếu số tầng" {
		t.Fatalf("todo app cũ: %v", d.Todo)
	}
	// chọn loại: gửi được, lưu đúng
	decodeData(t, e.do(t, http.MethodPut, path, ctv.AccessToken, fields(map[string]any{"kind": "nha_pho"})), &s)
	if !s.Submitted {
		t.Fatalf("phải gửi được: %+v", s)
	}
	decodeData(t, e.do(t, http.MethodGet, path, admin.AccessToken, nil), &d)
	if d.House.Kind != "nha_pho" {
		t.Fatalf("kind = %q", d.House.Kind)
	}
	// admin sửa: không gửi kind thì giữ nguyên; đổi loại được; bỏ trống được (không chặn)
	expectStatus(t, e.do(t, http.MethodPut, path+"/info", admin.AccessToken, map[string]any{"address": "12 Lê Lợi",
		"floors": 4, "stage": model.Stages[1], "contractor_name": "Xây dựng ABC", "contractor_phone": "0901234567"}), http.StatusOK)
	decodeData(t, e.do(t, http.MethodGet, path, admin.AccessToken, nil), &d)
	if d.House.Kind != "nha_pho" || *d.House.Floors != 4 {
		t.Fatalf("admin sửa không gửi kind: %+v", d.House)
	}
	expectStatus(t, e.do(t, http.MethodPut, path+"/info", admin.AccessToken, map[string]any{"address": "12 Lê Lợi",
		"floors": 4, "stage": model.Stages[1], "contractor_name": "Xây dựng ABC", "contractor_phone": "0901234567", "kind": "biet_thu"}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPut, path+"/info", admin.AccessToken, map[string]any{"kind": "sai"}), http.StatusBadRequest)
	decodeData(t, e.do(t, http.MethodGet, path, admin.AccessToken, nil), &d)
	if d.House.Kind != "biet_thu" {
		t.Fatalf("admin đổi loại: %q", d.House.Kind)
	}

	// app cũ (không gửi kind, không header): vẫn gửi được như trước
	old := e.newHouseP(t, ctv, 5, 9200, 11.9, "0907654321")
	if old == 0 {
		t.Fatal("app cũ")
	}

	// /config có danh sách loại công trình
	var cfg struct {
		Kinds []model.Kind `json:"kinds"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/config", "", nil), &cfg)
	if len(cfg.Kinds) != len(model.Kinds) || cfg.Kinds[0].Key != "nha_pho" || cfg.Kinds[0].Label != "Nhà phố" {
		t.Fatalf("config kinds: %+v", cfg.Kinds)
	}
}

type fakeWardGeo struct {
	names []string
	calls int
}

func (g *fakeWardGeo) Reverse(context.Context, float64, float64) ([]string, error) {
	g.calls++
	return g.names, nil
}

// Bản đồ admin / sale có loại, số tầng, phường, lần đầu thấy; sale có thêm đã duyệt + khoá nhà thầu.
// Phường điền nền: khớp địa chỉ, không được thì tra toạ độ; đổi địa chỉ thì tra lại.
func TestMapFiltersFields(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV Bản Đồ")
	admin := e.staff(t, model.RoleAdmin)
	sale := e.staff(t, model.RoleSale)
	id := e.newHouseP(t, ctv, 5, 9300, 10.80, "+84 901 234 567")
	ctx := context.Background()

	ward := func() (string, string) {
		var w, src string
		if err := e.db.QueryRow(ctx, `SELECT ward, ward_src FROM houses WHERE id = $1`, id).Scan(&w, &src); err != nil {
			t.Fatal(err)
		}
		return w, src
	}
	// "12 Lê Lợi": không có phường trong địa chỉ -> tra toạ độ
	geo := &fakeWardGeo{names: []string{"Phường Thủ Đức", "Thủ Đức"}}
	if n, _, err := e.house.FillWards(ctx, geo, 10); err != nil || n != 1 || geo.calls != 1 {
		t.Fatalf("điền phường: n=%d err=%v calls=%d", n, err, geo.calls)
	}
	if w, src := ward(); w != "Phường Thủ Đức" || src != "geo" {
		t.Fatalf("phường theo toạ độ: %q %q", w, src)
	}
	// chạy lại: không tra nữa
	if _, _, err := e.house.FillWards(ctx, geo, 10); err != nil || geo.calls != 1 {
		t.Fatalf("tra lại hồ sơ đã có phường: %v %d", err, geo.calls)
	}
	// admin sửa địa chỉ có phường: trigger đặt lại, lượt sau khớp địa chỉ (không gọi Vietmap)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/info", id), admin.AccessToken, map[string]any{
		"address": "5 Lê Lợi, Phường Sài Gòn, TP. Hồ Chí Minh", "floors": 3, "stage": model.Stages[1],
		"contractor_name": "Xây dựng ABC", "contractor_phone": "0901234567", "kind": "nha_xuong"}), http.StatusOK)
	if w, src := ward(); w != "" || src != "" {
		t.Fatalf("đổi địa chỉ phải tra lại: %q %q", w, src)
	}
	if _, _, err := e.house.FillWards(ctx, geo, 10); err != nil || geo.calls != 1 {
		t.Fatalf("khớp địa chỉ: %v %d", err, geo.calls)
	}
	if w, src := ward(); w != "Phường Sài Gòn" || src != "addr" {
		t.Fatalf("phường theo địa chỉ: %q %q", w, src)
	}
	// không tìm được, không có Vietmap: none
	if _, err := e.db.Exec(ctx, `UPDATE houses SET address = '9 Hẻm Không Tên' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.house.FillWards(ctx, nil, 10); err != nil {
		t.Fatal(err)
	}
	if w, src := ward(); w != "" || src != "none" {
		t.Fatalf("không tìm được: %q %q", w, src)
	}
	if _, err := e.db.Exec(ctx, `UPDATE houses SET address = '5 Lê Lợi, Phường Sài Gòn, TP. Hồ Chí Minh' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.house.FillWards(ctx, nil, 10); err != nil {
		t.Fatal(err)
	}

	// bản đồ admin
	var m struct {
		Points []repository.MapPoint `json:"points"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/map", admin.AccessToken, nil), &m)
	if len(m.Points) != 1 {
		t.Fatalf("map: %+v", m.Points)
	}
	p := m.Points[0]
	if p.Kind != "nha_xuong" || p.Floors != 3 || p.Ward != "Phường Sài Gòn" || p.FoundAt.IsZero() || p.FoundAt.After(p.At) ||
		p.ContractorKey != "0901234567" {
		t.Fatalf("điểm bản đồ admin: %+v", p)
	}
	r := e.do(t, http.MethodGet, "/api/v1/map", admin.AccessToken, nil)
	for _, k := range []string{`"kind":`, `"floors":`, `"ward":`, `"found_at":`} {
		if !strings.Contains(string(r.Raw), k) {
			t.Fatalf("thiếu %s: %s", k, r.Raw)
		}
	}

	// bản đồ sale: thẩm định thấy hồ sơ chờ duyệt (verified false); tài khoản sale chỉ thấy sau khi duyệt
	var sm service.SaleMapData
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/sale/map", e.staff(t, model.RoleThamDinh).AccessToken, nil), &sm)
	if len(sm.Points) != 1 || sm.Points[0].Verified || sm.Points[0].Kind != "nha_xuong" || sm.Points[0].Floors != 3 ||
		sm.Points[0].Ward != "Phường Sài Gòn" || sm.Points[0].FoundAt.IsZero() || sm.Points[0].ContractorKey != "0901234567" {
		t.Fatalf("điểm bản đồ sale: %+v", sm.Points)
	}
	var none service.SaleMapData
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/sale/map", sale.AccessToken, nil), &none)
	if len(none.Points) != 0 {
		t.Fatalf("sale thấy hồ sơ chờ duyệt: %+v", none.Points)
	}
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/approve", admin.AccessToken, map[string]any{"ids": []int64{id}}), http.StatusOK)
	r = e.do(t, http.MethodGet, "/api/v1/sale/map", sale.AccessToken, nil)
	decodeData(t, r, &sm)
	if !sm.Points[0].Verified {
		t.Fatalf("đã duyệt: %s", r.Raw)
	}
	for _, bad := range []string{"amount", "bank"} {
		if strings.Contains(string(r.Raw), bad) {
			t.Fatalf("sale map lộ %q", bad)
		}
	}
	// điểm công trình không có trạng thái duyệt, SĐT (lớp Cộng tác viên của sale có SĐT CTV: phân quyền v0.5)
	pts, _ := json.Marshal(sm.Points)
	for _, bad := range []string{"status", "phone"} {
		if strings.Contains(string(pts), bad) {
			t.Fatalf("điểm bản đồ sale lộ %q", bad)
		}
	}
	// bản đồ công khai: không có khoá nhà thầu (là SĐT), không có trạng thái duyệt
	r = e.do(t, http.MethodGet, "/api/v1/public/map", "", nil)
	if strings.Contains(string(r.Raw), "0901234567") || strings.Contains(string(r.Raw), `"verified":true`) {
		t.Fatalf("public map lộ: %s", r.Raw)
	}

	// ảnh nhỏ thẻ bản đồ: sale xem được, JPEG, có ETag (304 khi không đổi)
	if sm.Points[0].CoverID == nil {
		t.Fatal("thiếu ảnh đại diện")
	}
	ph := e.getRaw(t, fmt.Sprintf("/api/v1/photos/%d?size=thumb", *sm.Points[0].CoverID), sale.AccessToken)
	if ph.Status != 200 || ph.Header.Get("Content-Type") != "image/jpeg" || len(ph.Raw) == 0 || ph.Header.Get("ETag") == "" {
		t.Fatalf("ảnh nhỏ: %d %v", ph.Status, ph.Header)
	}
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+fmt.Sprintf("/api/v1/photos/%d?size=thumb", *sm.Points[0].CoverID), nil)
	req.Header.Set("Authorization", "Bearer "+sale.AccessToken)
	req.Header.Set("If-None-Match", ph.Header.Get("ETag"))
	if r := e.sendRaw(t, req); r.Status != http.StatusNotModified || len(r.Raw) != 0 {
		t.Fatalf("ETag: %d", r.Status)
	}
	if r := e.getRaw(t, fmt.Sprintf("/api/v1/photos/%d?size=thumb&hide=1", *sm.Points[0].CoverID), admin.AccessToken); r.Status != 200 {
		t.Fatalf("ảnh nhỏ ẩn thông tin: %d", r.Status)
	}
}

// Bộ lọc đã lưu: của mình + chia sẻ; chỉ admin chia sẻ / xoá bộ lọc chia sẻ của người khác.
func TestSavedFilters(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	sale := e.staff(t, model.RoleSale)
	sale2 := e.staff(t, model.RoleSale)
	kt := e.staff(t, model.RoleKetoan)
	ctv := e.register(t, "CTV Không Được")

	type row struct {
		ID     int64  `json:"id"`
		Name   string `json:"name"`
		Query  string `json:"query"`
		Shared bool   `json:"shared"`
		Mine   bool   `json:"mine"`
	}
	add := func(tok string, body map[string]any, want int) row {
		t.Helper()
		r := e.do(t, http.MethodPost, "/api/v1/saved-filters", tok, body)
		expectStatus(t, r, want)
		var x row
		if want == http.StatusCreated {
			decodeData(t, r, &x)
		}
		return x
	}
	list := func(tok, page string) []row {
		t.Helper()
		var res struct {
			Rows []row `json:"rows"`
		}
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/saved-filters?page="+page, tok, nil), &res)
		return res.Rows
	}

	mine := add(sale.AccessToken, map[string]any{"page": "map", "name": "  Thủ Đức   nhà phố ", "query": "province=VN79&kind=nha_pho"}, http.StatusCreated)
	if mine.Name != "Thủ Đức nhà phố" || !mine.Mine || mine.Shared {
		t.Fatalf("lưu: %+v", mine)
	}
	add(sale.AccessToken, map[string]any{"page": "map", "name": "x", "shared": true}, http.StatusForbidden)
	add(sale.AccessToken, map[string]any{"page": "map", "name": "   "}, http.StatusBadRequest)
	add(sale.AccessToken, map[string]any{"page": "map", "name": strings.Repeat("a", 61)}, http.StatusBadRequest)
	add(sale.AccessToken, map[string]any{"page": "map", "name": "dài", "query": strings.Repeat("q", 2001)}, http.StatusBadRequest)
	add(sale.AccessToken, map[string]any{"page": strings.Repeat("p", 41), "name": "x"}, http.StatusBadRequest)
	add(sale.AccessToken, map[string]any{"page": "", "name": "x"}, http.StatusBadRequest)
	shared := add(admin.AccessToken, map[string]any{"page": "map", "name": "Mới phát hiện", "query": "new=7", "shared": true}, http.StatusCreated)
	add(kt.AccessToken, map[string]any{"page": "map", "name": "Kế toán"}, http.StatusCreated)
	add(sale.AccessToken, map[string]any{"page": "houses", "name": "Trang khác"}, http.StatusCreated)
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/saved-filters", ctv.AccessToken, map[string]any{"page": "map", "name": "x"}), http.StatusForbidden)

	// sale thấy: chia sẻ trước, rồi của mình; không thấy của kế toán, của trang khác
	got := list(sale.AccessToken, "map")
	if len(got) != 2 || got[0].ID != shared.ID || got[0].Mine || got[1].ID != mine.ID || !got[1].Mine {
		t.Fatalf("danh sách sale: %+v", got)
	}
	if got := list(sale2.AccessToken, "map"); len(got) != 1 || got[0].ID != shared.ID {
		t.Fatalf("sale khác chỉ thấy bộ chia sẻ: %+v", got)
	}
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/saved-filters", sale.AccessToken, nil), http.StatusBadRequest)

	// xoá: người khác không xoá được bộ riêng (404), sale không xoá được bộ chia sẻ (403), admin xoá được
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/saved-filters/%d", mine.ID), sale2.AccessToken, nil), http.StatusNotFound)
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/saved-filters/%d", mine.ID), admin.AccessToken, nil), http.StatusNotFound)
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/saved-filters/%d", shared.ID), sale.AccessToken, nil), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/saved-filters/%d", mine.ID), sale.AccessToken, nil), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/saved-filters/%d", shared.ID), admin.AccessToken, nil), http.StatusOK)
	if got := list(sale.AccessToken, "map"); len(got) != 0 {
		t.Fatalf("sau khi xoá: %+v", got)
	}

	// tối đa 50 bộ mỗi người mỗi trang
	for i := range 50 {
		add(sale2.AccessToken, map[string]any{"page": "map", "name": fmt.Sprintf("bộ %d", i)}, http.StatusCreated)
	}
	add(sale2.AccessToken, map[string]any{"page": "map", "name": "bộ 51"}, http.StatusBadRequest)
}
