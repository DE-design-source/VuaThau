package province

import "testing"

func TestMatchWard(t *testing.T) {
	cases := []struct{ code, addr, want string }{
		{"VN79", "28 Đường số 2, Phường Thủ Đức, TP. Hồ Chí Minh", "Phường Thủ Đức"},
		{"VN79", "28 duong so 2, P.Thu Duc, TPHCM", "Phường Thủ Đức"},                 // không dấu, viết tắt
		{"VN79", "12 Lê Lợi, phường Sài Gòn Thành phố Hồ Chí Minh", "Phường Sài Gòn"}, // không có dấu phẩy trước tỉnh
		{"VN79", "45 Nguyễn Huệ, Phường Bến Nghé, Quận 1, TP. Hồ Chí Minh", ""},       // tên cũ, đã bỏ từ 1/7/2025
		{"VN79", "10 Phan Văn Trị, Phường 7, Quận Gò Vấp, TP.HCM", ""},                // phường số cũ
		{"VN79", "33 Bình Thới, Quận 11, TP. Hồ Chí Minh", ""},                        // tên đường trùng tên phường
		{"VN79", "5 Lê Lợi, Bình Thới, TP. Hồ Chí Minh", "Phường Bình Thới"},          // tên đứng riêng 1 đoạn
		{"VN79", "Số 9, Thủ Dầu Một, Bình Dương", ""},                                 // thành phố / tỉnh cũ, không phải phường
		{"VN79", "Số 9 Yersin, Phường Phú Lợi, Thủ Dầu Một, Bình Dương", "Phường Phú Lợi"},
		{"VN79", "Phường Bình Hưng Hòa, TP. Hồ Chí Minh", "Phường Bình Hưng Hòa"}, // tên dài nhất
		{"VN91", "Ấp 3, Đặc khu Phú Quốc, An Giang", "Đặc khu Phú Quốc"},
		{"VN01", "28 Đường số 2, Phường Thủ Đức, TP. Hồ Chí Minh", ""}, // sai tỉnh: không tìm ở tỉnh khác
		{"", "Phường Thủ Đức", ""},
		{"VN79", "", ""},
	}
	for _, c := range cases {
		if got := MatchWard(c.code, c.addr); got != c.want {
			t.Errorf("MatchWard(%s, %q) = %q, muốn %q", c.code, c.addr, got, c.want)
		}
	}
}

func TestWardByName(t *testing.T) {
	if got := WardByName("VN79", "", "Phường Chợ Quán"); got != "Phường Chợ Quán" {
		t.Fatalf("tên đầy đủ: %q", got)
	}
	if got := WardByName("VN79", "Chợ Quán"); got != "Phường Chợ Quán" {
		t.Fatalf("tên ngắn: %q", got)
	}
	if got := WardByName("VN79", "Phường 9", "Quận 5"); got != "" {
		t.Fatalf("tên cũ: %q", got)
	}
}
