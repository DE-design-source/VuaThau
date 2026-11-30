package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"vuathau/backend/internal/integration/geo"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// stampOCR: đọc dải chữ ảnh ra đúng chữ đặt sẵn.
type stampOCR struct {
	fakeOCR
	text atomic.Value
}

func (o *stampOCR) Stamp(context.Context, []byte) (string, error) {
	s, _ := o.text.Load().(string)
	return s, nil
}

// posGeo: địa chỉ có "Lê Lợi" ra 1 điểm ở TP.HCM, "Ở Xa" ra điểm ở Hà Nội.
type posGeo struct{ calls atomic.Int64 }

func (g *posGeo) Address(context.Context, float64, float64) (string, error) { return "", nil }
func (g *posGeo) Search(_ context.Context, q string) ([]geo.Place, error) {
	g.calls.Add(1)
	switch {
	case strings.Contains(q, "Lê Lợi"):
		return []geo.Place{{Name: q, Lat: 10.7731, Lng: 106.6990}}, nil
	case strings.Contains(q, "Ở Xa"):
		return []geo.Place{{Name: q, Lat: 21.0285, Lng: 105.8542}}, nil
	}
	return nil, nil
}

// Hồ sơ chưa có toạ độ: lấy vị trí bản đồ từ ảnh, không có thì tra từ địa chỉ (đúng tỉnh mới nhận). Chỉ để hiện trên bản đồ:
// toạ độ hồ sơ giữ trống (không ảnh hưởng chặn chụp trùng, tiền).
func TestMapPos(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	oc, g := &stampOCR{}, &posGeo{}
	e := newTestEnv(t, func(s *envSettings) { s.ocr = oc; s.geo = g })
	ctv, admin := e.register(t, "CTV vị trí"), e.staff(t, model.RoleAdmin)
	mk := func(seed uint64, lat float64, addr string) int64 {
		t.Helper()
		id := e.newHouseP(t, ctv, 5, seed, lat, fmt.Sprintf("090%07d", seed))
		for _, sql := range []string{`UPDATE houses SET lat = NULL, lng = NULL, province = 'VN79', address = $2 WHERE id = $1`,
			`UPDATE photos SET lat = NULL, lng = NULL WHERE house_id = $1 AND $2::text IS NOT NULL`} {
			if _, err := e.db.Exec(ctx, sql, id, addr); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	h1 := mk(6100, 10.80, "12 Lê Lợi, TP. Hồ Chí Minh")
	h2 := mk(6200, 11.20, "5 đường Ở Xa, TP. Hồ Chí Minh") // tra ra tỉnh khác: không nhận
	if found, n, err := e.house.ScanMapPos(ctx); err != nil || n != 2 || found != 1 {
		t.Fatalf("lượt 1: %d/%d %v", found, n, err)
	}
	pts := func() map[int64]repository.MapPoint {
		t.Helper()
		var m struct {
			Points []repository.MapPoint `json:"points"`
		}
		r := e.do(t, http.MethodGet, "/api/v1/map", admin.AccessToken, nil)
		expectStatus(t, r, http.StatusOK)
		decodeData(t, r, &m)
		out := map[int64]repository.MapPoint{}
		for _, p := range m.Points {
			out[p.ID] = p
		}
		return out
	}
	if p := pts(); len(p) != 1 || !p[h1].Approx || p[h1].Lat != 10.7731 {
		t.Fatalf("bản đồ: %+v", p)
	}
	var lat *float64
	if err := e.db.QueryRow(ctx, `SELECT lat FROM houses WHERE id = $1`, h1).Scan(&lat); err != nil || lat != nil {
		t.Fatalf("toạ độ hồ sơ phải giữ trống: %v %v", lat, err)
	}
	// đã tra rồi: không tra lại
	if _, n, err := e.house.ScanMapPos(ctx); err != nil || n != 0 {
		t.Fatalf("tra lại: %d %v", n, err)
	}
	// đổi địa chỉ thì tra lại; ảnh có toạ độ in sẵn: vị trí đúng, không cần tra địa chỉ
	oc.text.Store("10.850100°N, 106.700200°E")
	if _, err := e.db.Exec(ctx, `UPDATE houses SET address = address || ' (sửa)' WHERE id = $1`, h2); err != nil {
		t.Fatal(err)
	}
	if found, n, err := e.house.ScanMapPos(ctx); err != nil || n != 1 || found != 1 {
		t.Fatalf("lượt 3: %d/%d %v", found, n, err)
	}
	if p := pts(); len(p) != 2 || p[h2].Approx || p[h2].Lat != 10.8501 {
		t.Fatalf("từ ảnh: %+v", p[h2])
	}
}
