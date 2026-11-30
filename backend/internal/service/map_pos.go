package service

import (
	"context"
	"errors"
	"log"
	"time"

	"vuathau/backend/internal/integration/ocr"
	"vuathau/backend/internal/pkg/safe"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
)

// Vị trí bản đồ cho hồ sơ chưa có toạ độ (30/11/2026: 98 hồ sơ không hiện trên bản đồ). Lần lượt:
//  1. ảnh có GPS, hoặc toạ độ in trên dải chữ của ảnh (Tesseract, không dùng AI): vị trí đúng;
//  2. tra từ địa chỉ: vị trí gần đúng, chỉ nhận điểm nằm đúng tỉnh của hồ sơ.
//
// CHỈ để hiện trên bản đồ: không ghi vào toạ độ hồ sơ / ảnh, không dùng để chặn chụp trùng, gộp công trình hay tính tiền.
const (
	mapSrcPhoto  = "anh"
	mapPosPhotos = 8     // số ảnh tối đa đọc dải chữ mỗi hồ sơ
	mapPosAgreeM = 300.0 // 2 ảnh đọc ra toạ độ cách nhau dưới chừng này: tin chắc
)

// RunMapPos: tra nền, chạy tới khi ctx huỷ.
func (s *houseService) RunMapPos(ctx context.Context) {
	safe.Run("vị trí bản đồ", func() { s.runMapPos(ctx) })
}

func (s *houseService) runMapPos(ctx context.Context) {
	for {
		found, n, err := s.ScanMapPos(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("vị trí bản đồ: %v", err)
		}
		if n > 0 {
			log.Printf("vị trí bản đồ: tra %d hồ sơ, có vị trí %d", n, found)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Minute):
		}
	}
}

// ScanMapPos: 1 lượt qua mọi hồ sơ cần tra. Trả số hồ sơ có vị trí và số đã tra.
func (s *houseService) ScanMapPos(ctx context.Context) (found, n int, err error) {
	todo, err := s.houses.NoMapPos(ctx, s.now(), 500)
	if err != nil {
		return 0, 0, err
	}
	for _, t := range todo {
		lat, lng, src, err := s.mapPos(ctx, t)
		if ctx.Err() != nil {
			return found, n, nil // tắt máy chủ giữa chừng: không ghi "tra không ra"
		}
		if err != nil {
			return found, n, err
		}
		if err := s.houses.SetMapPos(ctx, t.ID, lat, lng, src, t.Address, s.now()); err != nil {
			return found, n, err
		}
		n++
		if lat != nil {
			found++
		}
		log.Printf("vị trí bản đồ hồ sơ #%d: %s", t.ID, map[bool]string{true: src, false: "chưa tra được"}[lat != nil])
	}
	return found, n, nil
}

func (s *houseService) mapPos(ctx context.Context, t repository.MapPosTodo) (lat, lng *float64, src string, err error) {
	want := province.FromAddress(normAddr(t.Address))
	if want == nil {
		want = province.ByCode(t.Province)
	}
	if lat, lng, err = s.photoPos(ctx, t.ID, want); err != nil || lat != nil {
		return lat, lng, mapSrcPhoto, err
	}
	if s.geo == nil || want == nil || t.Address == "" {
		return nil, nil, "", nil
	}
	addr := t.Address
	if province.FromAddress(normAddr(addr)) == nil {
		addr += ", " + want.Name
	}
	gctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	g := locatePlace(gctx, s.geo, addr)
	if g.Lat == nil || errors.Is(gctx.Err(), context.DeadlineExceeded) {
		return nil, nil, "", nil
	}
	lat, lng = g.Lat, g.Lng
	if g.Level == "khu_vuc" {
		// cùng phường ra cùng 1 điểm: lệch nhẹ theo mã hồ sơ (tối đa ~170m mỗi chiều) cho ghim khỏi đè nhau
		lat, lng = ptr(*lat+float64(t.ID*7919%31-15)*0.0001), ptr(*lng+float64(t.ID*104729%31-15)*0.0001)
	}
	return lat, lng, g.Level, nil
}

// photoPos: toạ độ từ ảnh của hồ sơ (GPS của ảnh, không có thì đọc dải chữ in trên ảnh). Đọc chữ có thể nhầm số: chỉ nhận
// điểm nằm đúng tỉnh want, và 2 ảnh trở lên đọc ra toạ độ thì phải có 2 ảnh khớp nhau. want nil: bắt buộc 2 ảnh khớp.
func (s *houseService) photoPos(ctx context.Context, hid int64, want *province.Province) (*float64, *float64, error) {
	ps, err := s.photos.ListByHouse(ctx, hid)
	if err != nil {
		return nil, nil, err
	}
	type pos struct{ lat, lng float64 }
	ok := func(lat, lng float64) bool {
		at := province.At(lat, lng)
		return at != nil && (want == nil || at.Code == want.Code)
	}
	for _, p := range ps {
		if p.Lat != nil && p.Lng != nil && ok(*p.Lat, *p.Lng) {
			return p.Lat, p.Lng, nil
		}
	}
	reader, _ := s.ocr.(ocr.StampReader)
	if reader == nil {
		return nil, nil, nil
	}
	seen := []pos{}
	for i, p := range ps {
		if i >= mapPosPhotos || ctx.Err() != nil {
			break
		}
		b, err := s.files.ReadPhoto(p.SHA256, false)
		if err != nil {
			continue
		}
		text, err := reader.Stamp(ctx, b)
		if err != nil {
			continue
		}
		lat, lng := stampCoord(text)
		if lat == nil || !ok(*lat, *lng) {
			continue
		}
		for _, o := range seen {
			if distM(o.lat, o.lng, *lat, *lng) < mapPosAgreeM {
				return lat, lng, nil
			}
		}
		seen = append(seen, pos{*lat, *lng})
	}
	if len(seen) == 1 && want != nil {
		return &seen[0].lat, &seen[0].lng, nil
	}
	return nil, nil, nil
}
