package service

import (
	"context"
	"log"
	"strings"
	"time"

	"vuathau/backend/internal/integration/ai"
	"vuathau/backend/internal/province"
)

// Phường / xã mới của công trình (ô lọc Phường trên bản đồ, góp ý sale 12/2026). Việc nền: hồ sơ ward_src = ''
// (mới gửi, hoặc vừa đổi địa chỉ / toạ độ: trigger migration 045 đặt lại) -> khớp chữ trong địa chỉ
// (province.MatchWard), không được thì tra toạ độ GPS bằng Vietmap (nếu có VIETMAP_API_KEY), vẫn không được: 'none'.

// WardGeo: tra tên phường / xã của toạ độ (integration/vietmap).
type WardGeo interface {
	Reverse(ctx context.Context, lat, lng float64) ([]string, error)
}

const (
	wardBatch    = 500                    // số hồ sơ đọc mỗi lần
	wardGeoMax   = 300                    // số lượt tra Vietmap tối đa mỗi lượt chạy
	wardGeoGap   = 500 * time.Millisecond // <= 2 lượt / giây
	wardEvery    = 10 * time.Minute
	wardGeoLimit = 10 * time.Second // mỗi lượt tra
)

// RunWardFill: chạy nền tới khi ctx huỷ: mỗi wardEvery 1 lượt (lượt trước còn việc: chạy tiếp sau 1 phút).
// geo nil (chưa có khoá Vietmap): chỉ khớp địa chỉ.
// keys: báo Vietmap hết hạn mức / chạy lại (nil: không báo).
func (s *houseService) RunWardFill(ctx context.Context, geo WardGeo, keys ai.KeyWatch) {
	for {
		n, more, err := s.FillWards(ctx, geo, wardGeoMax)
		if err != nil && ctx.Err() == nil {
			log.Printf("điền phường / xã: %v", err)
			if keys != nil && strings.Contains(err.Error(), "vietmap") {
				keys.Failed("Vietmap", err)
			}
		} else if n > 0 {
			if keys != nil {
				keys.Worked("Vietmap")
			}
			log.Printf("đã điền phường / xã cho %d hồ sơ", n)
		}
		wait := wardEvery
		if more && err == nil {
			wait = time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// FillWards: 1 lượt. Trả số hồ sơ đã có phường, more = còn hồ sơ chưa xét (hết lượt tra Vietmap).
// Lỗi Vietmap (mạng, hết hạn mức...): dừng lượt này, hồ sơ chưa xét giữ nguyên để lượt sau tra lại.
func (s *houseService) FillWards(ctx context.Context, geo WardGeo, geoMax int) (int, bool, error) {
	found, calls, before := 0, 0, int64(0)
	var last time.Time
	for {
		rows, err := s.houses.WardTodo(ctx, before, wardBatch)
		if err != nil {
			return found, false, err
		}
		for _, w := range rows {
			before = w.ID
			code := w.Province
			if code == "" {
				if p := province.Find(w.Lat, w.Lng, w.Address); p != nil {
					code = p.Code
				}
			}
			ward, src := province.MatchWard(code, w.Address), "addr"
			if ward == "" && code != "" && geo != nil && w.Lat != nil && w.Lng != nil {
				if calls >= geoMax {
					return found, true, nil
				}
				if d := wardGeoGap - time.Since(last); d > 0 {
					select {
					case <-ctx.Done():
						return found, true, ctx.Err()
					case <-time.After(d):
					}
				}
				calls++
				last = time.Now()
				cctx, cancel := context.WithTimeout(ctx, wardGeoLimit)
				names, err := geo.Reverse(cctx, *w.Lat, *w.Lng)
				cancel()
				if err != nil {
					return found, true, err
				}
				ward, src = province.WardByName(code, names...), "geo"
			}
			if ward == "" {
				src = "none"
			}
			ok, err := s.houses.SetWard(ctx, w, ward, src)
			if err != nil {
				return found, false, err
			}
			if ok && ward != "" {
				found++
			}
		}
		if len(rows) < wardBatch {
			return found, false, nil
		}
	}
}
