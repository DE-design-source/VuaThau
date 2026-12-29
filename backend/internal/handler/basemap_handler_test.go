package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestBasemapStyle(t *testing.T) {
	var hits atomic.Int32
	down := atomic.Bool{}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if down.Load() {
			http.Error(w, "x", http.StatusBadGateway)
			return
		}
		if r.URL.Query().Get("apikey") != "k1" {
			http.Error(w, "bad key", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"version":8}`))
	}))
	defer up.Close()

	get := func(h *BasemapHandler) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.Style(rec, httptest.NewRequest(http.MethodGet, "/map-style/vn.json", nil))
		return rec
	}

	// chưa có key: 404 (web dùng nền cũ)
	if rec := get(NewBasemapHandler("")); rec.Code != http.StatusNotFound {
		t.Fatalf("no key: %d", rec.Code)
	}

	h := NewBasemapHandler("k1").WithStyleURL(up.URL + "/style.json?apikey=%s")
	rec := get(h)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"version":8}` || rec.Header().Get("Cache-Control") == "" {
		t.Fatalf("first: %d %q", rec.Code, rec.Body.String())
	}
	// lần 2: lấy từ bản đã lưu, không gọi Vietmap
	get(h)
	if hits.Load() != 1 {
		t.Fatalf("cache: %d hits", hits.Load())
	}
	// hết hạn + Vietmap lỗi: vẫn trả bản đã lưu
	h.at = h.at.Add(-2 * vietmapKeep)
	down.Store(true)
	if rec := get(h); rec.Code != http.StatusOK {
		t.Fatalf("stale: %d", rec.Code)
	}
	// key sai, chưa có bản lưu: 502
	if rec := get(NewBasemapHandler("sai").WithStyleURL(up.URL + "/style.json?apikey=%s")); rec.Code != http.StatusBadGateway {
		t.Fatalf("bad key: %d", rec.Code)
	}
}

func TestBasemapStyleHidesKey(t *testing.T) {
	const key = "secret-key-123"
	in := `{"version":8,"glyphs":"https://maps.vietmap.vn/maps/fonts/{fontstack}/{range}.pbf","sources":{"openmaptiles":{"type":"vector","maxzoom":15,"tiles":["https://maps.vietmap.vn/maps/tiles/vlc-20261129/{z}/{x}/{y}.pbf?apikey=` + key + `"]}},"layers":[{"id":"bg","type":"background"},{"id":"water","type":"fill"}]}`
	out, err := rewriteVietmapStyle([]byte(in), key)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Sources map[string]struct {
			Tiles   []string `json:"tiles"`
			Maxzoom int      `json:"maxzoom"`
		} `json:"sources"`
		Layers []struct {
			ID string `json:"id"`
		} `json:"layers"`
	}
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatal(err)
	}
	src := s.Sources["openmaptiles"]
	if len(src.Tiles) != 1 || src.Tiles[0] != "/tiles/vt/vlc-20261129/{z}/{x}/{y}.pbf" || src.Maxzoom != 15 {
		t.Fatalf("ô: %+v", src)
	}
	if len(s.Layers) != 2 || s.Layers[0].ID != "bg" || s.Layers[1].ID != "water" {
		t.Fatalf("lớp đổi thứ tự: %+v", s.Layers)
	}
	// nguồn lạ còn khóa: không phát ra
	odd := strings.Replace(in, "maps/tiles/vlc-20261129", "other/vlc", 1)
	if _, err := rewriteVietmapStyle([]byte(odd), key); err == nil {
		t.Fatal("còn khóa mà không báo lỗi")
	}
}

// Góp ý 29/12/2026: bỏ biểu tượng bệnh viện, trường học... (lớp poi có icon); giữ tên đường, tên nước, lớp khác.
func TestBasemapStyleDropsPOIIcons(t *testing.T) {
	in := `{"version":8,"sources":{},"layers":[
		{"id":"road","type":"line","source-layer":"road"},
		{"id":"poiz12_hospital","type":"symbol","source-layer":"poi","layout":{"icon-image":"hospital","text-field":"{name}"}},
		{"id":"poiz16_education","type":"symbol","source-layer":"poi","layout":{"icon-image":"school"}},
		{"id":"water_point","type":"symbol","source-layer":"poi","layout":{"text-field":"{name}"}},
		{"id":"road_shield","type":"symbol","source-layer":"road","layout":{"icon-image":"shield"}}]}`
	out, err := rewriteVietmapStyle([]byte(in), "k3y")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Layers []struct {
			ID string `json:"id"`
		} `json:"layers"`
	}
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, l := range s.Layers {
		ids = append(ids, l.ID)
	}
	if got := strings.Join(ids, ","); got != "road,water_point,road_shield" {
		t.Fatalf("layers: %s", got)
	}
}
