package tests

import (
	"net/http"
	"testing"
)

// Mọi bản đồ dùng nền Vietmap: kiểu vector OpenFreeMap cũ trả 410 để app Vua Thầu đã cài tự về ô /tiles;
// /tiles và /tiles/vn cùng kiểm tra toạ độ ô (sai: 404, không gọi ra ngoài).
func TestBasemapRoutes(t *testing.T) {
	e := newTestEnv(t)
	res, err := http.Get(e.srv.URL + "/map-style.json")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusGone {
		t.Fatalf("/map-style.json: %d, muốn 410", res.StatusCode)
	}
	for _, p := range []string{"/tiles/2/4/0.png", "/tiles/vn/2/4/0.png", "/tiles/vn/20/0/0.png"} {
		res, err := http.Get(e.srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: %d, muốn 404", p, res.StatusCode)
		}
	}
}
