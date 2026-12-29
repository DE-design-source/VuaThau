package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Nền bản đồ Vietmap cho web quản lý: GET /map-style/vn.json
//
// Bản đồ của công ty Việt Nam: Hoàng Sa, Trường Sa ghi đúng thuộc Việt Nam (OpenStreetMap thì không).
// Key nằm trong .env của máy chủ (VIETMAP_API_KEY), không nằm trong mã web. Máy chủ lấy kiểu bản đồ (style.json)
// của Vietmap, giữ 6 giờ, đổi đường dẫn ô vector sang /tiles/vt/{bộ ô}/{z}/{x}/{y}.pbf của máy chủ mình (khóa không
// ra trình duyệt, ô lưu đệm). Phông chữ, biểu tượng Vietmap không cần khóa, trình duyệt tải thẳng.
// Ô vector Vietmap là định dạng riêng: chỉ thư viện vietmap-gl vẽ được. Chưa có key: 404, web dùng nền ảnh /tiles/vn.

const (
	vietmapStyleURL = "https://maps.vietmap.vn/maps/styles/tm/style.json?apikey=%s"
	vietmapKeep     = 6 * time.Hour
)

type BasemapHandler struct {
	key      string
	styleURL string // đổi được khi test
	client   *http.Client
	mu       sync.Mutex
	style    []byte
	at       time.Time
}

func NewBasemapHandler(vietmapKey string) *BasemapHandler {
	return &BasemapHandler{key: vietmapKey, styleURL: vietmapStyleURL, client: &http.Client{Timeout: 15 * time.Second}}
}

// WithStyleURL: dùng trong test (máy chủ giả thay Vietmap); %s là chỗ điền key.
func (h *BasemapHandler) WithStyleURL(u string) *BasemapHandler {
	h.styleURL = u
	return h
}

func (h *BasemapHandler) Style(w http.ResponseWriter, r *http.Request) {
	if h.key == "" {
		http.Error(w, "chưa cấu hình VIETMAP_API_KEY", http.StatusNotFound)
		return
	}
	b, err := h.get(r.Context())
	if err != nil {
		http.Error(w, "không lấy được bản đồ Vietmap", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(b)
}

func (h *BasemapHandler) get(ctx context.Context) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.style != nil && time.Since(h.at) < vietmapKeep {
		return h.style, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf(h.styleURL, url.QueryEscape(h.key)), nil)
	if err != nil {
		return nil, err
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return h.stale(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return h.stale(err)
	}
	if resp.StatusCode != http.StatusOK || len(b) == 0 || b[0] != '{' {
		return h.stale(fmt.Errorf("vietmap style: %d", resp.StatusCode))
	}
	out, err := rewriteVietmapStyle(b, h.key)
	if err != nil {
		return h.stale(err)
	}
	h.style, h.at = out, time.Now()
	return out, nil
}

const vietmapTilePrefix = "https://maps.vietmap.vn/maps/tiles/"

// rewriteVietmapStyle: ô vector của Vietmap -> /tiles/vt/... (đường dẫn tương đối, web tự ghép tên miền).
// Bỏ các lớp biểu tượng địa điểm (lớp ô "poi" có icon: bệnh viện, trường học, ATM, quán...; góp ý 29/12/2026) cho bản đồ thoáng.
// Còn sót khóa ở đâu đó trong kiểu bản đồ (Vietmap đổi cấu trúc): báo lỗi, không phát khóa ra ngoài.
func rewriteVietmapStyle(b []byte, key string) ([]byte, error) {
	var style map[string]any
	if err := json.Unmarshal(b, &style); err != nil {
		return nil, err
	}
	if layers, ok := style["layers"].([]any); ok {
		kept := layers[:0]
		for _, v := range layers {
			if !isPOIIcon(v) {
				kept = append(kept, v)
			}
		}
		style["layers"] = kept
	}
	sources, _ := style["sources"].(map[string]any)
	for _, v := range sources {
		src, _ := v.(map[string]any)
		tiles, _ := src["tiles"].([]any)
		for i, t := range tiles {
			s, _ := t.(string)
			rest, ok := strings.CutPrefix(s, vietmapTilePrefix)
			ver, _, found := strings.Cut(rest, "/{z}/{x}/{y}.pbf")
			if ok && found && tileVersion.MatchString(ver) {
				tiles[i] = "/tiles/vt/" + ver + "/{z}/{x}/{y}.pbf"
			}
		}
	}
	out, err := json.Marshal(style)
	if err != nil {
		return nil, err
	}
	if bytes.Contains(out, []byte(key)) || bytes.Contains(out, []byte(url.QueryEscape(key))) {
		return nil, fmt.Errorf("vietmap style: còn khóa sau khi đổi đường dẫn ô")
	}
	return out, nil
}

// stale: Vietmap lỗi thì dùng tạm bản đã lưu (nếu có).
func (h *BasemapHandler) stale(err error) ([]byte, error) {
	if h.style != nil {
		return h.style, nil
	}
	return nil, err
}

// isPOIIcon: lớp vẽ biểu tượng địa điểm của Vietmap (source-layer "poi", có icon-image).
func isPOIIcon(v any) bool {
	l, _ := v.(map[string]any)
	if l["source-layer"] != "poi" {
		return false
	}
	layout, _ := l["layout"].(map[string]any)
	_, icon := layout["icon-image"]
	return icon
}
