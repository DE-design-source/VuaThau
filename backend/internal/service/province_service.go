package service

import (
	"context"
	"log"

	"vuathau/backend/internal/province"
)

// assignProvince: gán tỉnh mới (34 tỉnh từ 1/7/2025) cho hồ sơ theo toạ độ, không có thì theo địa chỉ (kể cả tên tỉnh cũ).
func (s *houseService) assignProvince(ctx context.Context, id int64) {
	h, err := s.houses.Get(ctx, id)
	if err != nil {
		return
	}
	code := ""
	if p := province.Find(h.Lat, h.Lng, h.Address); p != nil {
		code = p.Code
	}
	if code == h.Province {
		return
	}
	if err := s.houses.SetProvince(ctx, id, code); err != nil {
		log.Printf("gán tỉnh hồ sơ #%d: %v", id, err)
	}
}

// BackfillProvinces: gán tỉnh cho các hồ sơ cũ chưa có (chạy lúc khởi động).
func (s *houseService) BackfillProvinces(ctx context.Context) (int, error) {
	n, after := 0, int64(0)
	for {
		rows, err := s.houses.NoProvince(ctx, after, 500)
		if err != nil {
			return n, err
		}
		for _, g := range rows {
			after = g.ID
			if p := province.Find(g.Lat, g.Lng, g.Address); p != nil {
				if err := s.houses.SetProvince(ctx, g.ID, p.Code); err != nil {
					return n, err
				}
				n++
			}
		}
		if len(rows) < 500 {
			return n, nil
		}
	}
}

// ProvinceSites: 1 tỉnh trên bản đồ và số công trình ở đó. Total đếm đúng các điểm hiện trên bản đồ khi chọn tỉnh này
// (hồ sơ chưa có toạ độ không có trên bản đồ nên không tính; góp ý 30/11/2026: số trong ô lọc phải khớp danh sách).
type ProvinceSites struct {
	Code   string   `json:"code"`
	Name   string   `json:"name"`
	Merged []string `json:"merged"`
	Total  int      `json:"total"`
	Recent int      `json:"recent"`
	Dezon  int      `json:"dezon"` // công trình dezon.vn hiện thêm trên bản đồ (chưa có CTV chụp)
}

// FixRepeatedProvince: dọn địa chỉ hồ sơ bị lặp tên tỉnh ở cuối ("241 Võ Văn Hát Thành phố Hồ Chí Minh Hồ Chí Minh",
// chatbot Messenger ghép thêm tỉnh). Chạy lúc khởi động; chạy lại không đổi gì thêm (province.TrimRepeat idempotent).
func (s *houseService) FixRepeatedProvince(ctx context.Context) (int, error) {
	n, after := 0, int64(0)
	for {
		rows, err := s.houses.Addresses(ctx, after, 1000)
		if err != nil {
			return n, err
		}
		for _, g := range rows {
			after = g.ID
			if a := province.TrimRepeat(g.Address); a != g.Address {
				if err := s.houses.SetAddress(ctx, g.ID, a); err != nil {
					return n, err
				}
				n++
			}
		}
		if len(rows) < 1000 {
			return n, nil
		}
	}
}
