// Package vietmap: tra phường / xã của toạ độ bằng Vietmap Reverse Geocoding v4 (đơn vị hành chính mới 2 cấp
// tỉnh + phường, display_type=1; bản v3 đã ngừng và chỉ trả đơn vị cũ 3 cấp). Khoá API: VIETMAP_API_KEY.
// Không bao giờ ghi khoá vào log / lỗi trả về (đường dẫn có ?apikey=).
package vietmap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const reverseURL = "https://maps.vietmap.vn/api/reverse/v4"

type Client struct {
	key  string
	base string
	http *http.Client
}

// New: nil nếu chưa có khoá.
func New(key string) *Client {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	return &Client{key: key, base: reverseURL, http: &http.Client{Timeout: 8 * time.Second}}
}

// WithBase: máy chủ giả khi test.
func (c *Client) WithBase(u string) *Client { c.base = u; return c }

type boundary struct {
	Type     int    `json:"type"` // 0 tỉnh / thành, 1 quận / huyện (đơn vị cũ), 2 phường / xã
	Name     string `json:"name"`
	Prefix   string `json:"prefix"`
	FullName string `json:"full_name"`
}

type place struct {
	Address    string     `json:"address"`
	Boundaries []boundary `json:"boundaries"`
}

// Reverse: các tên phường / xã có thể của toạ độ (tên đầy đủ trước: "Phường Chợ Quán", rồi tên ngắn, rồi đoạn đầu
// của địa chỉ). Nơi gọi tự đối chiếu với danh sách phường của tỉnh. Không có kết quả: nil, nil.
func (c *Client) Reverse(ctx context.Context, lat, lng float64) ([]string, error) {
	q := url.Values{"apikey": {c.key}, "lat": {fmt.Sprintf("%.6f", lat)}, "lng": {fmt.Sprintf("%.6f", lng)}, "display_type": {"1"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"?"+q.Encode(), nil)
	if err != nil {
		return nil, errors.New("vietmap: tạo yêu cầu lỗi")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // bỏ đường dẫn (có khoá)
		}
		return nil, fmt.Errorf("vietmap: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("vietmap: đọc kết quả: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vietmap: HTTP %d", resp.StatusCode)
	}
	return parseReverse(body)
}

// parseReverse: đọc kết quả (mảng địa điểm). Đọc phòng thủ: trả mọi tên ranh giới cấp phường (type 2) trước,
// rồi đoạn đầu địa chỉ (chỉ nên khớp đủ tên) ("Phường Chợ Quán,Thành Phố Hồ Chí Minh").
func parseReverse(body []byte) ([]string, error) {
	var ps []place
	if err := json.Unmarshal(body, &ps); err != nil {
		return nil, errors.New("vietmap: kết quả không đọc được")
	}
	var ward, other []string
	seen := map[string]bool{}
	add := func(dst *[]string, s string) {
		if s = strings.TrimSpace(s); s != "" && !seen[s] {
			seen[s] = true
			*dst = append(*dst, s)
		}
	}
	for _, p := range ps {
		for _, b := range p.Boundaries {
			if b.Type != 2 { // tỉnh, quận cũ: tên quận cũ có thể trùng tên phường mới (Thủ Đức)
				continue
			}
			add(&ward, b.FullName)
			add(&ward, strings.TrimSpace(b.Prefix+" "+b.Name))
			add(&ward, b.Name)
		}
	}
	for _, p := range ps {
		if first, _, _ := strings.Cut(p.Address, ","); first != "" {
			add(&other, first)
		}
	}
	return append(ward, other...), nil
}
