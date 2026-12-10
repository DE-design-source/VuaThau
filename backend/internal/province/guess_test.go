package province

import "testing"

// Góp ý #61: địa chỉ CTV chỉ ghi thành phố / quận, chữ hoa thường lẫn lộn, có hoặc không dấu.
func TestGuess(t *testing.T) {
	for addr, want := range map[string]string{
		"Đà Lạt":                      "Lâm Đồng",
		"phường 5, ĐÀ LẠT":            "Lâm Đồng",
		"da lat":                      "Lâm Đồng",
		"123 Nguyễn Văn Quá, quận 12": "TP. Hồ Chí Minh",
		"Q12":                         "TP. Hồ Chí Minh",
		"q.1":                         "TP. Hồ Chí Minh",
		"Quận 7 ạ":                    "TP. Hồ Chí Minh",
		"HCM":                         "TP. Hồ Chí Minh",
		"tp.hcm":                      "TP. Hồ Chí Minh",
		"Thủ Đức":                     "TP. Hồ Chí Minh",
		"thu duc":                     "TP. Hồ Chí Minh",
		"Dĩ An":                       "TP. Hồ Chí Minh",
		"Biên Hòa":                    "Đồng Nai",
		"biên hoà, đồng nai":          "Đồng Nai",
		"ĐỒNG NAI":                    "Đồng Nai",
		"Nha Trang":                   "Khánh Hòa",
		"Buôn Ma Thuột":               "Đắk Lắk",
		"Cầu Giấy":                    "Hà Nội",
		"Hội An":                      "Đà Nẵng",
		"Phú Quốc":                    "An Giang",
		"Quận 3, Đà Nẵng":             "Đà Nẵng", // có tên tỉnh: tỉnh thắng
		"Xã Tân Phú, huyện Đồng Phú, Bình Phước": "Đồng Nai",
	} {
		p := Guess(addr)
		if p == nil || p.Name != want {
			t.Errorf("Guess(%q) = %v, muốn %s", addr, p, want)
		}
	}
	for _, addr := range []string{"", "  ", "không rõ", "Tân Phú", "phường 12", "Quận 13", "miền Nam"} {
		if p := Guess(addr); p != nil {
			t.Errorf("Guess(%q) phải nil, được %s", addr, p.Name)
		}
	}
}
