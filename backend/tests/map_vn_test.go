package tests

import (
	"context"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Góp ý 11/12/2026: một ghim công trình nằm trong Campuchia (vị trí tra từ địa chỉ ra sai chỗ). Bản đồ sale, công khai,
// CTV bỏ điểm ngoài Việt Nam và điểm tra địa chỉ ra sai tỉnh; ô đếm theo tỉnh không tính các điểm đó.
func TestMapDropsPointsOutsideVietnam(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV A")
	ok := e.newHouseP(t, ctv, 5, 6100, 10.80, "0901111111")
	cam := e.newHouseP(t, ctv, 5, 6200, 10.90, "0902222222")
	wrong := e.newHouseP(t, ctv, 5, 6300, 11.00, "0903333333")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// cam: tra địa chỉ ra Svay Rieng (Campuchia); wrong: tra "…, Hà Nội" ra TP. HCM (sai tỉnh)
	exec(`UPDATE houses SET lat = NULL, lng = NULL, map_lat = 11.087, map_lng = 105.799, map_src = 'khu_vuc' WHERE id = $1`, cam)
	exec(`UPDATE houses SET lat = NULL, lng = NULL, map_lat = 10.78, map_lng = 106.70, map_src = 'khu_vuc',
		address = '5 Tràng Tiền, Hoàn Kiếm, Hà Nội' WHERE id = $1`, wrong)

	ids := func(path, tok string) map[int64]bool {
		t.Helper()
		r := e.do(t, http.MethodGet, path, tok, nil)
		expectStatus(t, r, http.StatusOK)
		var m service.SaleMapData
		decodeData(t, r, &m)
		out := map[int64]bool{}
		for _, p := range m.Points {
			out[p.ID] = true
		}
		total := 0
		for _, p := range m.Provinces {
			total += p.Total
		}
		if total != len(m.Points) {
			t.Fatalf("%s: tổng ô tỉnh %d khác số ghim %d", path, total, len(m.Points))
		}
		return out
	}
	for _, path := range []string{"/api/v1/public/map"} {
		if got := ids(path, ""); !got[ok] || got[cam] || got[wrong] || len(got) != 1 {
			t.Fatalf("%s: %v (muốn chỉ #%d)", path, got, ok)
		}
	}
	// hồ sơ chờ duyệt: tài khoản sale không thấy, dùng thẩm định viên
	if got := ids("/api/v1/sale/map", e.staff(t, model.RoleThamDinh).AccessToken); !got[ok] || got[cam] || got[wrong] {
		t.Fatalf("sale map: %v", got)
	}

	r := e.do(t, http.MethodGet, "/api/v1/ctv/map", ctv.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var m service.CTVMap
	decodeData(t, r, &m)
	if len(m.Mine) != 1 || m.Mine[0].ID != ok {
		t.Fatalf("ctv map: %s", r.Raw)
	}
}
