package handler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Ô nền bản đồ (OpenStreetMap) đi qua máy chủ mình: GET /tiles/{z}/{x}/{y}.png
//
// Trình duyệt gọi thẳng tile.openstreetmap.org hay bị chặn (trình chặn quảng cáo bỏ Referer, mạng công ty, bị bóp
// theo IP) và chậm (máy chủ OSM ở Singapore). Ở đây máy chủ lấy giùm theo đúng quy định của OSM (User-Agent nêu tên
// app, tối đa 2 kết nối cùng lúc), lưu vào DATA_DIR/tiles 30 ngày; người sau xem lại lấy từ máy chủ mình, rất nhanh.
// Quy định: https://operations.osmfoundation.org/policies/tiles/

const (
	tileUpstream = "https://tile.openstreetmap.org/%d/%d/%d.png"
	tileVietmap  = "https://maps.vietmap.vn/api/tm/%d/%d/%d@2x.png"
	tileVector   = "https://maps.vietmap.vn/maps/tiles/%s/%d/%d/%d.pbf"
	tileUA       = "VuaThauNghiemThu/1.0 (+https://map.vuathau.com.vn)"
	tileMaxZoom  = 19
	tileKeep     = 30 * 24 * time.Hour // giữ ô đã lưu bao lâu trước khi lấy lại
	tileBrowser  = "public, max-age=604800"
	tileStandIn  = "public, max-age=3600" // ô OSM trả thay ô Vietmap: trình duyệt giữ ngắn, Vietmap có lại hạn mức là hiện lại
)

// tileVersion: tên bộ ô vector của Vietmap trong đường dẫn (vd vlc-20261129).
var tileVersion = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}$`)

type TileHandler struct {
	dir      string
	upstream string       // đổi được khi test
	query    string       // thêm sau đường dẫn ô (khóa Vietmap), không qua Sprintf
	source   string       // tên nguồn trong nhật ký lỗi
	fallback *TileHandler // nguồn này lỗi mà chưa có ô lưu sẵn: lấy ô của nguồn dự phòng
	vector   bool         // ô vector .pbf (có tên bộ ô trong đường dẫn), không phải ảnh
	client   *http.Client
	slots    chan struct{} // tối đa 2 kết nối tới OSM cùng lúc
	mu       sync.Mutex
	inflight map[string]*tileCall // nhiều người cùng xem 1 ô: chỉ lấy 1 lần
}

type tileCall struct {
	done chan struct{}
	data []byte
	err  error
}

func NewTileHandler(dataDir string) *TileHandler {
	return &TileHandler{
		dir:      filepath.Join(dataDir, "tiles"),
		upstream: tileUpstream,
		source:   "OSM",
		client:   &http.Client{Timeout: 20 * time.Second},
		slots:    make(chan struct{}, 2),
		inflight: map[string]*tileCall{},
	}
}

// NewVietmapTileHandler: ô nền Vietmap dạng ảnh cho app: GET /tiles/vn/{z}/{x}/{y}.png
//
// Ảnh 512px (@2x) cho màn hình điện thoại nét; Hoàng Sa, Trường Sa ghi đúng chủ quyền. Khóa nằm ở máy chủ, app không
// giữ khóa. Lưu DATA_DIR/tiles-vn như ô OSM, người sau xem lại không tốn hạn mức Vietmap. Chưa có khóa, hoặc Vietmap
// lỗi (hết hạn mức 423, khóa sai) mà ô chưa lưu: trả ô của osm.
func NewVietmapTileHandler(dataDir, key string, osm *TileHandler) *TileHandler {
	h := NewTileHandler(dataDir)
	h.dir = filepath.Join(dataDir, "tiles-vn")
	h.upstream = ""
	if key != "" {
		h.upstream = tileVietmap
		h.query = "?apikey=" + url.QueryEscape(key)
	}
	h.source = "Vietmap"
	h.slots = make(chan struct{}, 6)
	h.fallback = osm
	return h
}

// NewVietmapVectorHandler: ô vector Vietmap cho web: GET /tiles/vt/{ver}/{z}/{x}/{y}.pbf
//
// Kiểu bản đồ /map-style/vn.json trỏ ô về đây: khóa ở máy chủ, không lộ ra trình duyệt; lưu DATA_DIR/tiles-vt
// (mỗi bộ ô một thư mục), người sau xem lại không tốn hạn mức. Ô vector của Vietmap là định dạng riêng, chỉ
// thư viện vietmap-gl đọc được. Vùng Vietmap không có dữ liệu (Vietmap trả 404): trả 204 (ô trống).
func NewVietmapVectorHandler(dataDir, key string) *TileHandler {
	h := NewTileHandler(dataDir)
	h.dir = filepath.Join(dataDir, "tiles-vt")
	h.upstream = ""
	if key != "" {
		h.upstream = tileVector
		h.query = "?apikey=" + url.QueryEscape(key)
	}
	h.source = "Vietmap vector"
	h.slots = make(chan struct{}, 6)
	h.vector = true
	return h
}

// WithUpstream: dùng trong test (máy chủ giả thay OSM / Vietmap).
func (h *TileHandler) WithUpstream(u string) *TileHandler {
	h.upstream = u
	return h
}

// parseTile: z, x, y hợp lệ (0 ≤ x, y < 2^z, z ≤ 19).
func parseTile(zs, xs, file, ext string) (z, x, y int, ok bool) {
	ys, found := strings.CutSuffix(file, ext)
	if !found {
		return 0, 0, 0, false
	}
	var err error
	if z, err = strconv.Atoi(zs); err != nil || z < 0 || z > tileMaxZoom {
		return 0, 0, 0, false
	}
	n := 1 << z
	if x, err = strconv.Atoi(xs); err != nil || x < 0 || x >= n {
		return 0, 0, 0, false
	}
	if y, err = strconv.Atoi(ys); err != nil || y < 0 || y >= n {
		return 0, 0, 0, false
	}
	return z, x, y, true
}

func (h *TileHandler) Serve(w http.ResponseWriter, r *http.Request) {
	ext, ver := ".png", ""
	if h.vector {
		ext, ver = ".pbf", r.PathValue("ver")
	}
	z, x, y, ok := parseTile(r.PathValue("z"), r.PathValue("x"), r.PathValue("file"), ext)
	if !ok || (h.vector && !tileVersion.MatchString(ver)) {
		http.NotFound(w, r)
		return
	}
	if h.upstream == "" && h.fallback == nil {
		http.Error(w, "chưa cấu hình VIETMAP_API_KEY", http.StatusNotFound)
		return
	}
	if h.upstream == "" {
		w.Header().Set("Cache-Control", tileStandIn)
		h.fallback.Serve(w, r)
		return
	}
	src := fmt.Sprintf(h.upstream, z, x, y)
	if h.vector {
		src = fmt.Sprintf(h.upstream, ver, z, x, y)
	}
	path := filepath.Join(h.dir, ver, strconv.Itoa(z), strconv.Itoa(x), strconv.Itoa(y)+ext)
	st, err := os.Stat(path)
	if err == nil && time.Since(st.ModTime()) < tileKeep {
		h.write(w, r, path, nil, st.Size() == 0)
		return
	}
	data, ferr := h.fetch(r.Context(), src, path)
	if ferr != nil {
		if err == nil { // nguồn lỗi nhưng còn bản cũ: dùng tạm
			h.write(w, r, path, nil, st.Size() == 0)
			return
		}
		log.Printf("tile %s %d/%d/%d: %v", h.source, z, x, y, ferr)
		if h.fallback != nil {
			w.Header().Set("Cache-Control", tileStandIn)
			h.fallback.Serve(w, r)
			return
		}
		http.Error(w, "Không tải được bản đồ", http.StatusBadGateway)
		return
	}
	h.write(w, r, "", data, len(data) == 0)
}

func (h *TileHandler) write(w http.ResponseWriter, r *http.Request, path string, data []byte, empty bool) {
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", tileBrowser)
	}
	if empty {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if h.vector {
		w.Header().Set("Content-Type", "application/x-protobuf")
	} else {
		w.Header().Set("Content-Type", "image/png")
	}
	if data == nil {
		http.ServeFile(w, r, path)
		return
	}
	_, _ = w.Write(data)
}

func (h *TileHandler) fetch(ctx context.Context, src, path string) ([]byte, error) {
	h.mu.Lock()
	if c, ok := h.inflight[path]; ok {
		h.mu.Unlock()
		select {
		case <-c.done:
			return c.data, c.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	c := &tileCall{done: make(chan struct{})}
	h.inflight[path] = c
	h.mu.Unlock()

	// Không gắn với request của người xem: họ đóng trang thì ô vẫn lấy xong và lưu cho lần sau
	c.data, c.err = h.download(src, path)
	close(c.done)
	h.mu.Lock()
	delete(h.inflight, path)
	h.mu.Unlock()
	return c.data, c.err
}

func (h *TileHandler) download(src, path string) ([]byte, error) {
	h.slots <- struct{}{}
	defer func() { <-h.slots }()
	req, err := http.NewRequest(http.MethodGet, src+h.query, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", tileUA)
	req.Header.Set("Referer", "https://map.vuathau.com.vn/")
	res, err := h.client.Do(req)
	if err != nil {
		if ue := (*url.Error)(nil); errors.As(err, &ue) {
			err = ue.Err // bỏ đường dẫn (có khóa Vietmap) khỏi nhật ký
		}
		return nil, err
	}
	defer res.Body.Close()
	var data []byte
	switch {
	case h.vector && res.StatusCode == http.StatusNotFound: // ngoài vùng có dữ liệu: lưu ô trống
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s trả %s", h.source, res.Status)
	default:
		if data, err = io.ReadAll(io.LimitReader(res.Body, 4<<20)); err != nil {
			return nil, err
		}
		if err := h.check(data, res.Header.Get("Content-Type")); err != nil {
			return nil, err
		}
	}
	// Lưu: ghi file tạm rồi đổi tên, để người khác không đọc phải file đang ghi dở
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
		tmp := path + ".tmp" + strconv.FormatInt(time.Now().UnixNano(), 36)
		if err := os.WriteFile(tmp, data, 0o644); err == nil {
			if err := os.Rename(tmp, path); err != nil {
				_ = os.Remove(tmp)
			}
		}
	}
	return data, nil
}

// check: xét theo nội dung vì Vietmap không gửi Content-Type. Ô vector: không phải trang lỗi HTML / JSON.
func (h *TileHandler) check(data []byte, ctype string) error {
	if h.vector {
		if len(data) == 0 || data[0] == '<' || data[0] == '{' {
			return fmt.Errorf("%s trả không phải ô vector (%s)", h.source, ctype)
		}
		return nil
	}
	if !strings.HasPrefix(http.DetectContentType(data), "image/") {
		return fmt.Errorf("%s trả không phải ảnh (%s)", h.source, ctype)
	}
	return nil
}
