package tests

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/service"
)

// Số trong ô Tỉnh thành / Cộng tác viên của bản đồ phải khớp danh sách lọc ra (góp ý 30/11/2026): hồ sơ chưa có toạ độ
// không có trên bản đồ nên không tính; công trình dezon.vn chưa có CTV chụp tính riêng.
func TestMapCountsMatchList(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newTestEnv(t)
	a, b := e.register(t, "CTV A"), e.register(t, "CTV B")
	admin, td := e.staff(t, model.RoleAdmin), e.staff(t, model.RoleThamDinh) // hồ sơ chờ duyệt: sale không thấy, thẩm định thấy
	h1 := e.newHouseP(t, a, 5, 5100, 10.80, "0901111111")
	h2 := e.newHouseP(t, a, 5, 5200, 10.90, "0902222222")
	h3 := e.newHouseP(t, a, 5, 5300, 11.00, "0903333333") // mất toạ độ: không có trên bản đồ
	h4 := e.newHouseP(t, b, 5, 5400, 11.60, "0904444444")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE houses SET province = 'VN79' WHERE id = ANY($1)`, []int64{h1, h2, h3})
	exec(`UPDATE houses SET lat = NULL, lng = NULL WHERE id = $1`, h3)
	exec(`UPDATE houses SET province = 'VN56' WHERE id = $1`, h4)
	// Dezon: 1 công trình trùng chỗ h1 (không hiện riêng), 1 công trình mới
	dz := repository.NewDezonRepository(e.db)
	for i, d := range []float64{0, 1} {
		if _, err := dz.Upsert(ctx, repository.DezonUpsert{URL: fmt.Sprintf("https://dezon.vn/%d", i), Title: "CT"}); err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE dezon_projects SET province = 'VN79', lat = (SELECT lat FROM houses WHERE id = $1) + $2::float8, lng = (SELECT lng FROM houses WHERE id = $1)
			WHERE url = $3`, h1, d, fmt.Sprintf("https://dezon.vn/%d", i))
	}

	get := func(tok, path string) (pts int, prov map[string]service.ProvinceSites, ctvs map[int64]int) {
		t.Helper()
		var m struct {
			Points    []struct{ ID int64 }    `json:"points"`
			Provinces []service.ProvinceSites `json:"provinces"`
			CTVs      []struct {
				ID    int64 `json:"id"`
				Total int   `json:"total"`
				OnMap *int  `json:"on_map"`
			} `json:"ctvs"`
		}
		r := e.do(t, http.MethodGet, path, tok, nil)
		expectStatus(t, r, http.StatusOK)
		decodeData(t, r, &m)
		prov, ctvs = map[string]service.ProvinceSites{}, map[int64]int{}
		for _, p := range m.Provinces {
			prov[p.Code] = p
		}
		for _, c := range m.CTVs {
			ctvs[c.ID] = c.Total
			if c.OnMap != nil {
				ctvs[c.ID] = *c.OnMap
			}
		}
		return len(m.Points), prov, ctvs
	}
	for _, v := range []struct{ tok, path string }{{admin.AccessToken, "/api/v1/map"}, {td.AccessToken, "/api/v1/sale/map"}} {
		n, prov, ctvs := get(v.tok, v.path)
		if n != 3 || prov["VN79"].Total != 2 || prov["VN79"].Dezon != 1 || prov["VN56"].Total != 1 || ctvs[a.User.ID] != 2 || ctvs[b.User.ID] != 1 {
			t.Fatalf("%s: %d điểm, %+v %+v, ctv %v", v.path, n, prov["VN79"], prov["VN56"], ctvs)
		}
		// chọn tỉnh: danh sách đúng bằng số trong ô; ô CTV đếm theo tỉnh đang chọn
		n, prov, ctvs = get(v.tok, v.path+"?province=VN79")
		if n != 2 || prov["VN56"].Total != 1 || ctvs[a.User.ID] != 2 || ctvs[b.User.ID] != 0 {
			t.Fatalf("%s tỉnh: %d điểm, %+v, ctv %v", v.path, n, prov["VN56"], ctvs)
		}
		// chọn CTV: ô Tỉnh đếm theo CTV, không tính Dezon
		n, prov, _ = get(v.tok, fmt.Sprintf("%s?ctv=%d", v.path, b.User.ID))
		if n != 1 || prov["VN79"].Total != 0 || prov["VN79"].Dezon != 0 || prov["VN56"].Total != 1 {
			t.Fatalf("%s ctv: %d điểm, %+v", v.path, n, prov["VN79"])
		}
	}
	// bản đồ công khai: như danh sách, không có lớp Dezon
	if n, prov, _ := get("", "/api/v1/public/map?province=VN79"); n != 2 || prov["VN79"].Total != 2 || prov["VN79"].Dezon != 0 {
		t.Fatalf("công khai: %d điểm, %+v", n, prov["VN79"])
	}
}
