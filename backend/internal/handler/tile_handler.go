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
	tileUA       = "VuaThauNghiemThu/1.0 (+https://map.vuathau.com.vn)"
	tileMaxZoom  = 19
	tileKeep     = 30 * 24 * time.Hour // giữ ô đã lưu bao lâu trước khi lấy lại
	tileBrowser  = "public, max-age=604800"
	tileStandIn  = "public, max-age=3600" // ô OSM trả thay ô Vietmap: trình duyệt giữ ngắn, Vietmap có lại hạn mức là hiện lại
)

type TileHandler struct {
	dir      string
	upstream string       // đổi được khi test
	query    string       // thêm sau đường dẫn ô (khóa Vietmap), không qua Sprintf
	source   string       // tên nguồn trong nhật ký lỗi
	fallback *TileHandler // nguồn này lỗi mà chưa có ô lưu sẵn: lấy ô của nguồn dự phòng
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

// WithUpstream: dùng trong test (máy chủ giả thay OSM / Vietmap).
func (h *TileHandler) WithUpstream(u string) *TileHandler {
	h.upstream = u
	return h
}

// parseTile: z, x, y hợp lệ (0 ≤ x, y < 2^z, z ≤ 19).
func parseTile(zs, xs, file string) (z, x, y int, ok bool) {
	ys, found := strings.CutSuffix(file, ".png")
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
	z, x, y, ok := parseTile(r.PathValue("z"), r.PathValue("x"), r.PathValue("file"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if h.upstream == "" {
		w.Header().Set("Cache-Control", tileStandIn)
		h.fallback.Serve(w, r)
		return
	}
	path := filepath.Join(h.dir, strconv.Itoa(z), strconv.Itoa(x), strconv.Itoa(y)+".png")
	st, err := os.Stat(path)
	if err == nil && time.Since(st.ModTime()) < tileKeep {
		h.write(w, r, path, nil)
		return
	}
	data, ferr := h.fetch(r.Context(), z, x, y, path)
	if ferr != nil {
		if err == nil { // nguồn lỗi nhưng còn bản cũ: dùng tạm
			h.write(w, r, path, nil)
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
	h.write(w, r, "", data)
}

func (h *TileHandler) write(w http.ResponseWriter, r *http.Request, path string, data []byte) {
	w.Header().Set("Content-Type", "image/png")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", tileBrowser)
	}
	if data == nil {
		http.ServeFile(w, r, path)
		return
	}
	_, _ = w.Write(data)
}

func (h *TileHandler) fetch(ctx context.Context, z, x, y int, path string) ([]byte, error) {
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
	c.data, c.err = h.download(z, x, y, path)
	close(c.done)
	h.mu.Lock()
	delete(h.inflight, path)
	h.mu.Unlock()
	return c.data, c.err
}

func (h *TileHandler) download(z, x, y int, path string) ([]byte, error) {
	h.slots <- struct{}{}
	defer func() { <-h.slots }()
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf(h.upstream, z, x, y)+h.query, nil)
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
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s trả %s", h.source, res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	// Xét theo nội dung: Vietmap trả ảnh PNG mà không gửi Content-Type
	if !strings.HasPrefix(http.DetectContentType(data), "image/") {
		return nil, fmt.Errorf("%s trả không phải ảnh (%s)", h.source, res.Header.Get("Content-Type"))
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
