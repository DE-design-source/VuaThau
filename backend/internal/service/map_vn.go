package service

import "vuathau/backend/internal/province"

// onVNMap: điểm có được hiện trên bản đồ (sale, công khai, CTV) không. Góp ý 11/12/2026: một ghim công trình nằm trong
// Campuchia (tra địa chỉ ra sai chỗ, toạ độ cũ lưu trước khi có kiểm tra). Bỏ điểm ngoài Việt Nam; điểm gần đúng (tra từ
// địa chỉ, approx) còn phải nằm đúng tỉnh ghi trong địa chỉ. Chỉ là hiển thị: không đổi toạ độ đã lưu.
func onVNMap(lat, lng float64, approx bool, addr string) bool {
	if !province.InVietnam(lat, lng) {
		return false
	}
	if !approx {
		return true
	}
	want, at := province.FromAddress(normAddr(addr)), province.At(lat, lng)
	return want == nil || at == nil || at.Code == want.Code
}
