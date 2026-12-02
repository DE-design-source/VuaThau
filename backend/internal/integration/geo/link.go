package geo

// Toạ độ / link Google Maps dán vào ô tìm (góp ý 02/12/2026: định vị công trình khách cho chính xác,
// tìm theo chữ địa chỉ bằng OSM hay lệch 2-3 km). Nhận:
//   - "10.7769, 106.7009" (hoặc cách bằng dấu cách / chấm phẩy)
//   - link đủ: .../maps/place/...@10.77,106.70,17z, ...!3d10.77!4d106.70, ?q=10.77,106.70, ?query=..., ?ll=...
//   - link rút gọn chia sẻ từ điện thoại: maps.app.goo.gl/..., goo.gl/maps/... (máy chủ hỏi Google link thật, chỉ đọc
//     header chuyển hướng, chỉ đi tiếp trong các tên miền Google ở mapHosts).

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	// toạ độ trần bắt buộc có phần thập phân: "15 108" là địa chỉ, không phải toạ độ
	reBare  = regexp.MustCompile(`^\s*\(?\s*(-?\d{1,2}\.\d+)\s*[,;\s]\s*(-?\d{1,3}\.\d+)\s*\)?\s*$`)
	re3d4d  = regexp.MustCompile(`!3d(-?\d{1,2}\.\d+)!4d(-?\d{1,3}\.\d+)`)
	reAt    = regexp.MustCompile(`@(-?\d{1,2}\.\d+),(-?\d{1,3}\.\d+)`)
	rePair  = regexp.MustCompile(`^\s*(-?\d{1,2}\.\d+)\s*,\s*\+?(-?\d{1,3}\.\d+)`)
	reShort = regexp.MustCompile(`(?i)^(https?://)?(maps\.app\.goo\.gl|goo\.gl/maps)/[A-Za-z0-9_-]+`)
)

// mapHosts: tên miền được đi theo khi mở link rút gọn (không gọi tới máy nào khác).
var mapHosts = map[string]bool{
	"maps.app.goo.gl": true, "goo.gl": true, "www.google.com": true, "google.com": true,
	"maps.google.com": true, "www.google.com.vn": true, "google.com.vn": true, "maps.google.com.vn": true,
}

// inVN: toạ độ nằm trong khung Việt Nam (cả Hoàng Sa, Trường Sa). Ngoài khung coi như dán nhầm.
func inVN(lat, lng float64) bool { return lat >= 5 && lat <= 24.5 && lng >= 101 && lng <= 118.5 }

func pair(a, b string) (float64, float64, bool) {
	lat, e1 := strconv.ParseFloat(a, 64)
	lng, e2 := strconv.ParseFloat(b, 64)
	if e1 != nil || e2 != nil || !inVN(lat, lng) {
		return 0, 0, false
	}
	return lat, lng, true
}

// ParseLatLng: toạ độ trong chữ dán vào (toạ độ trần hoặc link Google Maps đủ). ok=false: không phải toạ độ.
func ParseLatLng(s string) (lat, lng float64, ok bool) {
	s = strings.TrimSpace(s)
	if m := reBare.FindStringSubmatch(s); m != nil {
		return pair(m[1], m[2])
	}
	if !strings.Contains(s, "google.") && !strings.Contains(s, "goo.gl") {
		return 0, 0, false
	}
	// !3d!4d là đúng chỗ ghim; @ là tâm khung nhìn (gần đúng) nên xét sau
	if m := re3d4d.FindStringSubmatch(s); m != nil {
		return pair(m[1], m[2])
	}
	if u, err := url.Parse(s); err == nil {
		for _, k := range []string{"q", "query", "ll", "destination", "center"} {
			if m := rePair.FindStringSubmatch(u.Query().Get(k)); m != nil {
				return pair(m[1], m[2])
			}
		}
	}
	if m := reAt.FindStringSubmatch(s); m != nil {
		return pair(m[1], m[2])
	}
	return 0, 0, false
}

// IsShortMapLink: link rút gọn Google Maps (chia sẻ từ app điện thoại).
func IsShortMapLink(s string) bool { return reShort.MatchString(strings.TrimSpace(s)) }

// ErrMapLink: link rút gọn không mở ra được toạ độ.
var ErrMapLink = errors.New("không đọc được toạ độ từ link Google Maps")

// ResolveMapLink: mở link rút gọn (tối đa 4 lần chuyển hướng, chỉ trong mapHosts), trả toạ độ của link thật.
func (g *Geocoder) ResolveMapLink(ctx context.Context, s string) (lat, lng float64, err error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(strings.ToLower(s), "http") {
		s = "https://" + s
	}
	c := &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // tự đi từng bước để kiểm tên miền
	}
	for range 4 {
		u, perr := url.Parse(s)
		if perr != nil || u.Scheme != "https" || !mapHosts[strings.ToLower(u.Hostname())] {
			return 0, 0, ErrMapLink
		}
		if lat, lng, ok := ParseLatLng(s); ok {
			return lat, lng, nil
		}
		req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, s, nil)
		if rerr != nil {
			return 0, 0, ErrMapLink
		}
		req.Header.Set("User-Agent", "VuaThauMap/1.0 (+https://map.vuathau.com.vn)")
		res, herr := c.Do(req)
		if herr != nil {
			return 0, 0, ErrMapLink
		}
		res.Body.Close() // không đọc nội dung trang
		loc := res.Header.Get("Location")
		if loc == "" {
			return 0, 0, ErrMapLink
		}
		next, lerr := u.Parse(loc)
		if lerr != nil {
			return 0, 0, ErrMapLink
		}
		s = next.String()
	}
	if lat, lng, ok := ParseLatLng(s); ok {
		return lat, lng, nil
	}
	return 0, 0, ErrMapLink
}
