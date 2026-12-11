package service

import "testing"

func TestCTVDisplayName(t *testing.T) {
	for _, c := range []struct{ app, mess, name, alt string }{
		{"Nguyễn Vinh", "Vinh Nguyen", "Nguyễn Vinh", "Vinh Nguyen"},
		{"Nguyễn Vinh", "nguyen  vinh", "Nguyễn Vinh", ""}, // chỉ khác dấu / hoa thường: không lặp
		{"", "Lê Thị B", "Lê Thị B", ""},                   // chưa có tên app: dùng tên Messenger
		{" Trần A ", "", "Trần A", ""},
	} {
		if n, a := ctvDisplayName(c.app, c.mess); n != c.name || a != c.alt {
			t.Errorf("%q/%q = %q/%q, muốn %q/%q", c.app, c.mess, n, a, c.name, c.alt)
		}
	}
}
