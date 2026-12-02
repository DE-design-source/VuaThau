package service

import (
	"context"
	"fmt"
	"log"
	"strings"

	"vuathau/backend/internal/integration/geo"
)

// mapLinkResolver: geo.Geocoder mở được link rút gọn Google Maps (bản giả trong test có thể không có).
type mapLinkResolver interface {
	ResolveMapLink(ctx context.Context, s string) (float64, float64, error)
}

// pointPlace (góp ý 02/12/2026, định vị công trình khách): ô tìm nhận toạ độ hoặc link Google Maps thì trả đúng điểm đó,
// không tìm theo chữ (OSM lệch vài km). handled=false: chữ thường, tìm như cũ. resolve=false: không mở link rút gọn
// (trang công khai, chưa đăng nhập).
func (s *houseService) pointPlace(ctx context.Context, q string, resolve bool) (p *geo.Place, handled bool, err error) {
	lat, lng, ok := geo.ParseLatLng(q)
	if !ok && geo.IsShortMapLink(q) {
		r, can := s.geo.(mapLinkResolver)
		if !resolve || !can {
			return nil, true, fail(ErrInvalidInput, "Link rút gọn Google Maps chưa đọc được ở đây: mở link, chép toạ độ (vd 10.7769, 106.7009) rồi dán vào.")
		}
		if lat, lng, err = r.ResolveMapLink(ctx, q); err != nil {
			log.Printf("link Google Maps %q: %v", q, err)
			return nil, true, fail(ErrInvalidInput, "Không đọc được vị trí từ link Google Maps này. Thử mở link, chép toạ độ rồi dán vào.")
		}
		ok = true
	}
	if !ok {
		return nil, false, nil
	}
	name := fmt.Sprintf("Toạ độ %.6f, %.6f", lat, lng)
	if s.geo != nil {
		if a, err := s.geo.Address(ctx, lat, lng); err == nil && strings.TrimSpace(a) != "" {
			name = a
		}
	}
	return &geo.Place{Name: name, Lat: lat, Lng: lng}, true, nil
}
