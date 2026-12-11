package province

import (
	"testing"

	"golang.org/x/text/unicode/norm"
)

// Ô lọc Khu vực /ctvs từng có "TP HCM", "TP. Hồ Chí Minh" (2 kiểu Unicode), "TPHCM", "Đắk Lắk" NFC / NFD...: mọi cách viết
// ra cùng 1 mã tỉnh.
func TestCode(t *testing.T) {
	hcm := ByCode("VN79")
	if hcm == nil || hcm.Name != "TP. Hồ Chí Minh" {
		t.Fatalf("VN79 = %+v", hcm)
	}
	same := func(want string, ins ...string) {
		t.Helper()
		for _, in := range ins {
			if got := Code(in); got != want {
				t.Errorf("Code(%q) = %q, muốn %q", in, got, want)
			}
		}
	}
	same("VN79", "VN79", "vn79", "TP HCM", "TPHCM", "tp.hcm", "HCM", "Sài Gòn", "TP. Hồ Chí Minh", norm.NFD.String("TP. Hồ Chí Minh"),
		"Thành phố Hồ Chí Minh", "Hồ Chí Minh", "ho chi minh", "Bình Dương")
	dl := Code("Đắk Lắk")
	if dl == "" {
		t.Fatal("Đắk Lắk không ra mã")
	}
	same(dl, norm.NFD.String("Đắk Lắk"), "Dak Lak", "Tỉnh Đắk Lắk", "Phú Yên")
	bn := Code("Bắc Ninh")
	same(bn, norm.NFD.String("Bắc Ninh"), "Bắc Giang")
	dn := Code("Đồng Nai")
	same(dn, norm.NFD.String("Đồng Nai"), "Tỉnh Đồng Nai", "Biên Hòa")
	same("", "", "  ", "Không rõ", "abc")
	if dl == bn || bn == dn || dn == "VN79" {
		t.Fatal("mã tỉnh trùng nhau")
	}
}

func TestTrimRepeat(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"241 Võ Văn Hát Thành phố Hồ Chí Minh Hồ Chí Minh", "241 Võ Văn Hát Thành phố Hồ Chí Minh"},
		{"241 Võ Văn Hát, Thành phố Hồ Chí Minh Hồ Chí Minh", "241 Võ Văn Hát, Thành phố Hồ Chí Minh"},
		{"12 Lê Lợi, Đà Nẵng, Đà Nẵng", "12 Lê Lợi, Đà Nẵng"},
		{"12 Lê Lợi Đà Nẵng Đà Nẵng Đà Nẵng", "12 Lê Lợi Đà Nẵng"},
		{"5 Nguyễn Huệ, TP HCM Hồ Chí Minh", "5 Nguyễn Huệ, TP HCM"},
		{"Xã Hòa Phú, Bà Rịa - Vũng Tàu Bà Rịa - Vũng Tàu", "Xã Hòa Phú, Bà Rịa - Vũng Tàu"},
		// giữ nguyên
		{"241 Võ Văn Hát, Thành phố Hồ Chí Minh", "241 Võ Văn Hát, Thành phố Hồ Chí Minh"},
		{"TP Thái Nguyên, Thái Nguyên", "TP Thái Nguyên, Thái Nguyên"}, // thành phố + tỉnh cùng tên
		{"Phường 5, Hà Nội, Hồ Chí Minh", "Phường 5, Hà Nội, Hồ Chí Minh"},
		{"Hồ Chí Minh", "Hồ Chí Minh"},
		{"", ""},
		{"12 đường số 7", "12 đường số 7"},
	} {
		if got := TrimRepeat(c.in); got != c.want {
			t.Errorf("TrimRepeat(%q) = %q, muốn %q", c.in, got, c.want)
		}
		if got := TrimRepeat(TrimRepeat(c.in)); got != c.want {
			t.Errorf("TrimRepeat 2 lần (%q) = %q: không idempotent", c.in, got)
		}
	}
}
