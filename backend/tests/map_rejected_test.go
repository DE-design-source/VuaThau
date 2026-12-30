package tests

import (
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Hồ sơ admin từ chối không hiện trên bản đồ nào (30/12/2026): app CTV (kể cả công trình của chính mình, thẩm định viên
// chụp trên app), bản đồ thẩm định / sale, bản đồ công khai.
func TestRejectedNotOnMaps(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	a := e.register(t, "CTV A")
	keep := e.newHouseP(t, a, 5, 6100, 10.80, "0901 111 222")
	gone := e.newHouseP(t, a, 5, 6200, 11.20, "0902 333 444")
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/review", gone), admin.AccessToken,
		map[string]string{"action": "tu_choi", "reason": "Ảnh chụp lại màn hình"}), http.StatusOK)

	var m service.CTVMap
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/ctv/map", a.AccessToken, nil), &m)
	if len(m.Mine) != 1 || m.Mine[0].ID != keep {
		t.Fatalf("bản đồ app CTV còn hồ sơ bị từ chối: %+v", m.Mine)
	}
	b := e.register(t, "CTV B")
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/ctv/map", b.AccessToken, nil), &m)
	for _, o := range m.Others {
		if o.ID == gone {
			t.Fatalf("bản đồ app CTV khác còn hồ sơ bị từ chối")
		}
	}

	var sm struct {
		Points []struct {
			ID int64 `json:"id"`
		} `json:"points"`
	}
	for _, path := range []string{"/api/v1/sale/map", "/api/v1/public/map"} {
		tok := ""
		if path == "/api/v1/sale/map" {
			tok = e.staff(t, model.RoleThamDinh).AccessToken
		}
		decodeData(t, e.do(t, http.MethodGet, path, tok, nil), &sm)
		found := false
		for _, p := range sm.Points {
			if p.ID == gone {
				t.Fatalf("%s còn hồ sơ bị từ chối", path)
			}
			found = found || p.ID == keep
		}
		if !found {
			t.Fatalf("%s thiếu hồ sơ chờ duyệt %d", path, keep)
		}
	}

	// bản đồ admin: bỏ luôn lọc Từ chối (30/12/2026), lọc ?status=tu_choi cũng không ra
	for _, path := range []string{"/api/v1/map", "/api/v1/map?status=tu_choi"} {
		decodeData(t, e.do(t, http.MethodGet, path, admin.AccessToken, nil), &sm)
		for _, p := range sm.Points {
			if p.ID == gone {
				t.Fatalf("%s còn hồ sơ bị từ chối", path)
			}
		}
	}
}
