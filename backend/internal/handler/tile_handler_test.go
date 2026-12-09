package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const pngSig = "\x89PNG\r\n\x1a\n"

func TestTileProxy(t *testing.T) {
	var hits atomic.Int32
	var ua, ref string
	fail := atomic.Bool{}
	osm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		ua, ref = r.UserAgent(), r.Referer()
		if fail.Load() {
			http.Error(w, "blocked", http.StatusForbidden)
			return
		}
		time.Sleep(30 * time.Millisecond)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte(pngSig + r.URL.Path))
	}))
	defer osm.Close()

	dir := t.TempDir()
	h := NewTileHandler(dir).WithUpstream(osm.URL + "/%d/%d/%d.png")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /tiles/{z}/{x}/{file}", h.Serve)
	get := func(p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		return w
	}

	// 5 người cùng mở 1 ô: chỉ gọi OSM 1 lần
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if w := get("/tiles/6/50/28.png"); w.Code != 200 || w.Body.String() != pngSig+"/6/50/28.png" {
				t.Errorf("tile: %d %q", w.Code, w.Body.String())
			}
		}()
	}
	wg.Wait()
	if hits.Load() != 1 {
		t.Fatalf("OSM bị gọi %d lần, muốn 1", hits.Load())
	}
	if ua != tileUA || ref == "" {
		t.Fatalf("thiếu User-Agent / Referer theo quy định OSM: %q %q", ua, ref)
	}

	// Lần sau: lấy từ ổ đĩa, không gọi OSM; trình duyệt được lưu đệm
	w := get("/tiles/6/50/28.png")
	if w.Code != 200 || hits.Load() != 1 || w.Header().Get("Cache-Control") != tileBrowser || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("cache: %d hits=%d %v", w.Code, hits.Load(), w.Header())
	}

	// Ô sai: 404, không gọi OSM
	for _, p := range []string{"/tiles/20/0/0.png", "/tiles/2/4/0.png", "/tiles/2/0/-1.png", "/tiles/2/0/0.jpg", "/tiles/a/0/0.png"} {
		if w := get(p); w.Code != 404 {
			t.Fatalf("%s: %d", p, w.Code)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("ô sai vẫn gọi OSM")
	}

	// OSM chặn: ô chưa có thì báo lỗi; ô đã có (dù cũ) vẫn dùng tạm
	fail.Store(true)
	if w := get("/tiles/7/100/56.png"); w.Code != http.StatusBadGateway {
		t.Fatalf("OSM lỗi, ô chưa có: %d", w.Code)
	}
	old := time.Now().Add(-2 * tileKeep)
	_ = os.Chtimes(filepath.Join(dir, "tiles", "6", "50", "28.png"), old, old)
	if w := get("/tiles/6/50/28.png"); w.Code != 200 || w.Body.String() != pngSig+"/6/50/28.png" {
		t.Fatalf("OSM lỗi, dùng bản cũ: %d %q", w.Code, w.Body.String())
	}
}

func TestVietmapTileProxy(t *testing.T) {
	var vmHits, osmHits atomic.Int32
	var gotKey string
	limited := atomic.Bool{}
	vm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vmHits.Add(1)
		gotKey = r.URL.Query().Get("apikey")
		if limited.Load() {
			http.Error(w, "Your request is limited", http.StatusLocked)
			return
		}
		// Vietmap thật không gửi Content-Type
		w.Header()["Content-Type"] = nil
		_, _ = w.Write([]byte(pngSig + "VM:" + r.URL.Path))
	}))
	defer vm.Close()
	osm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		osmHits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte(pngSig + "OSM:" + r.URL.Path))
	}))
	defer osm.Close()

	dir := t.TempDir()
	o := NewTileHandler(dir).WithUpstream(osm.URL + "/%d/%d/%d.png")
	get := func(h *TileHandler, p string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /tiles/vn/{z}/{x}/{file}", h.Serve)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		return w
	}

	h := NewVietmapTileHandler(dir, "k&1", o)
	if h.query != "?apikey=k%261" {
		t.Fatalf("khóa chưa mã hoá: %q", h.query)
	}
	h.WithUpstream(vm.URL + "/%d/%d/%d@2x.png")
	if w := get(h, "/tiles/vn/6/50/28.png"); w.Code != 200 || w.Body.String() != pngSig+"VM:/6/50/28@2x.png" || gotKey != "k&1" {
		t.Fatalf("vietmap: %d %q key=%q", w.Code, w.Body.String(), gotKey)
	}
	if _, err := os.Stat(filepath.Join(dir, "tiles-vn", "6", "50", "28.png")); err != nil {
		t.Fatalf("chưa lưu ô Vietmap riêng: %v", err)
	}
	if w := get(h, "/tiles/vn/6/50/28.png"); w.Code != 200 || vmHits.Load() != 1 || w.Header().Get("Cache-Control") != tileBrowser {
		t.Fatalf("ô đã lưu vẫn gọi Vietmap: %d hits=%d", w.Code, vmHits.Load())
	}

	// Hết hạn mức (423), ô chưa lưu: trả ô OSM thay vì lỗi
	limited.Store(true)
	if w := get(h, "/tiles/vn/7/100/56.png"); w.Code != 200 || w.Body.String() != pngSig+"OSM:/7/100/56.png" || w.Header().Get("Cache-Control") != tileStandIn {
		t.Fatalf("Vietmap 423 -> OSM: %d %q", w.Code, w.Body.String())
	}

	// Chưa có khóa: thẳng sang OSM, không gọi Vietmap
	before := vmHits.Load()
	if w := get(NewVietmapTileHandler(dir, "", o), "/tiles/vn/8/200/112.png"); w.Code != 200 || w.Body.String() != pngSig+"OSM:/8/200/112.png" || vmHits.Load() != before {
		t.Fatalf("không khóa: %d %q", w.Code, w.Body.String())
	}
	if w := get(h, "/tiles/vn/2/4/0.png"); w.Code != 404 {
		t.Fatalf("ô sai: %d", w.Code)
	}
}

func TestVietmapVectorProxy(t *testing.T) {
	var hits atomic.Int32
	var gotKey string
	broken := atomic.Bool{}
	vm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		gotKey = r.URL.Query().Get("apikey")
		w.Header()["Content-Type"] = nil
		switch {
		case broken.Load():
			_, _ = w.Write([]byte("<html>lỗi</html>"))
		case strings.HasPrefix(r.URL.Path, "/vlc-1/9/"):
			http.NotFound(w, r)
		default:
			_, _ = w.Write([]byte("\x01\x01\x01\x1bPBF:" + r.URL.Path))
		}
	}))
	defer vm.Close()

	dir := t.TempDir()
	get := func(h *TileHandler, p string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /tiles/vt/{ver}/{z}/{x}/{file}", h.Serve)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		return w
	}
	h := NewVietmapVectorHandler(dir, "k1").WithUpstream(vm.URL + "/%s/%d/%d/%d.pbf")
	w := get(h, "/tiles/vt/vlc-1/6/50/28.pbf")
	if w.Code != 200 || w.Body.String() != "\x01\x01\x01\x1bPBF:/vlc-1/6/50/28.pbf" || gotKey != "k1" || w.Header().Get("Content-Type") != "application/x-protobuf" {
		t.Fatalf("vector: %d %q key=%q", w.Code, w.Body.String(), gotKey)
	}
	if _, err := os.Stat(filepath.Join(dir, "tiles-vt", "vlc-1", "6", "50", "28.pbf")); err != nil {
		t.Fatalf("chưa lưu ô vector: %v", err)
	}
	if w := get(h, "/tiles/vt/vlc-1/6/50/28.pbf"); w.Code != 200 || hits.Load() != 1 {
		t.Fatalf("ô đã lưu vẫn gọi Vietmap: %d hits=%d", w.Code, hits.Load())
	}
	// ngoài vùng dữ liệu (Vietmap 404): ô trống 204, lưu lại, lần sau không gọi nữa
	for range 2 {
		if w := get(h, "/tiles/vt/vlc-1/9/400/200.pbf"); w.Code != http.StatusNoContent || w.Body.Len() != 0 {
			t.Fatalf("ô trống: %d %q", w.Code, w.Body.String())
		}
	}
	if hits.Load() != 2 {
		t.Fatalf("ô trống gọi Vietmap %d lần", hits.Load())
	}
	// Vietmap trả trang lỗi: 502, không lưu
	broken.Store(true)
	if w := get(h, "/tiles/vt/vlc-1/7/100/56.pbf"); w.Code != http.StatusBadGateway {
		t.Fatalf("trang lỗi: %d", w.Code)
	}
	for _, p := range []string{"/tiles/vt/..%2Fx/6/50/28.pbf", "/tiles/vt/vlc-1/6/50/28.png", "/tiles/vt/vlc-1/2/4/0.pbf"} {
		if w := get(h, p); w.Code != 404 {
			t.Fatalf("%s: %d", p, w.Code)
		}
	}
	// chưa có khóa: 404, không gọi Vietmap
	before := hits.Load()
	if w := get(NewVietmapVectorHandler(dir, ""), "/tiles/vt/vlc-1/8/200/112.pbf"); w.Code != 404 || hits.Load() != before {
		t.Fatalf("không khóa: %d", w.Code)
	}
}
