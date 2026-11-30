package service

import (
	"slices"
	"testing"
)

func TestPaidLevel(t *testing.T) {
	for _, c := range []struct {
		text  string
		agent bool
		want  string
	}{
		{"Bên em đã chuyển khoản 350.000đ cho anh rồi ạ", true, PaidSure},
		{"da ck cho ban nhe", true, PaidSure},
		{"Thanh toán xong rồi nha anh", true, PaidSure},
		{"Em nhận được tiền rồi ạ, cảm ơn chị", false, PaidSure},
		{"Cuối tháng bên em sẽ thanh toán", true, PaidNot},
		{"Bao giờ thanh toán vậy chị?", false, PaidNot},
		{"em chưa nhận được tiền", false, PaidNot},
		{"Anh gửi em số tài khoản để thanh toán", true, PaidMaybe},
		{"đã chuyển khoản", false, PaidMaybe}, // CTV nói câu này không phải bên mình trả
		{"", true, PaidImage},
	} {
		if got := paidLevel(c.text, c.agent); got != c.want {
			t.Errorf("%q (nhân viên %v): %s, cần %s", c.text, c.agent, got, c.want)
		}
	}
}

func TestPaidAmounts(t *testing.T) {
	got := paidAmounts("CK 350.000đ và 35k, tổng 1,5 triệu; SĐT 0901234567")
	if !slices.Equal(got, []string{"350.000đ", "35k", "1,5 triệu"}) {
		t.Fatalf("%q", got)
	}
}
