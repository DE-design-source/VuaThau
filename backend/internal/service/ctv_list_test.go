package service

import "testing"

// Góp ý #62: danh sách CTV chỉ hiện 4 số cuối số tài khoản.
func TestMaskBankNo(t *testing.T) {
	for in, want := range map[string]string{
		"Agribank · 1234567899152 · NGUYEN VAN A": "Agribank · ••••9152 · NGUYEN VAN A",
		"Vietcombank · 0123456789 · CTV KHU B":    "Vietcombank · ••••6789 · CTV KHU B",
		"stk 0123 456 789 vcb":                    "stk ••••6789 vcb",
		"":                                        "",
		"Chưa có":                                 "Chưa có",
		"MB 1234":                                 "MB 1234", // ngắn: không phải số TK
	} {
		if got := MaskBankNo(in); got != want {
			t.Errorf("MaskBankNo(%q) = %q, muốn %q", in, got, want)
		}
	}
}

// Góp ý #60: không hiện mã "mess_..." như SĐT; lấy SĐT bên Messenger nếu có.
func TestCTVPhone(t *testing.T) {
	cases := []struct{ login, inbox, want string }{
		{"0912345678", "", "0912345678"},
		{"mess_97b882d6f2f7", "", ""},
		{"mess_97b882d6f2f7", "0933.547.039", "0933547039"},
		{"mess_97b882d6f2f7", "+84 933 547 039 / 0922121030", "0933547039"},
		{"mess_97b882d6f2f7", "chưa có", ""},
		{"", "", ""},
	}
	for _, c := range cases {
		if got := ctvPhone(c.login, c.inbox); got != c.want {
			t.Errorf("ctvPhone(%q, %q) = %q, muốn %q", c.login, c.inbox, got, c.want)
		}
	}
}
