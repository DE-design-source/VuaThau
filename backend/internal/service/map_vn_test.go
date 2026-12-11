package service

import "testing"

func TestOnVNMap(t *testing.T) {
	cases := []struct {
		name     string
		lat, lng float64
		approx   bool
		addr     string
		want     bool
	}{
		{"GPS ở TP. HCM", 10.776, 106.700, false, "12 Lê Lợi, Quận 1, TP. Hồ Chí Minh", true},
		{"GPS trong Campuchia", 11.556, 104.928, false, "", false},
		{"tra địa chỉ ra Campuchia", 11.087, 105.799, true, "ấp 3, xã Phước Chỉ, Tây Ninh", false},
		{"tra địa chỉ ra Lào", 17.975, 102.633, true, "Nghệ An", false},
		{"tra địa chỉ đúng tỉnh", 21.028, 105.854, true, "5 Tràng Tiền, Hoàn Kiếm, Hà Nội", true},
		{"tra địa chỉ sai tỉnh", 10.776, 106.700, true, "5 Tràng Tiền, Hoàn Kiếm, Hà Nội", false},
		{"GPS khác tỉnh trong địa chỉ: vẫn tin GPS", 10.776, 106.700, false, "Hà Nội", true},
		{"tra địa chỉ, địa chỉ không có tỉnh", 10.776, 106.700, true, "12 Lê Lợi", true},
		{"tỉnh cũ đã nhập (Bình Dương -> TP. HCM)", 10.776, 106.700, true, "Thủ Dầu Một, Bình Dương", true},
	}
	for _, c := range cases {
		if got := onVNMap(c.lat, c.lng, c.approx, c.addr); got != c.want {
			t.Errorf("%s: onVNMap = %v, muốn %v", c.name, got, c.want)
		}
	}
}
