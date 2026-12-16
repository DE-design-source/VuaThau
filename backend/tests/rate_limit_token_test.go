package tests

import (
	"fmt"
	"net/http"
	"testing"
)

// Slide 34: gửi "Bearer <chuỗi ngẫu nhiên>" khác nhau mỗi lần không thành khách mới (xô mới): token không kiểm được
// chữ ký thì giới hạn theo IP. Token thật (ký bằng JWT_SECRET) vẫn có xô riêng, không bị người cùng IP làm hết lượt.
func TestRateLimitFakeToken(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t, withRateLimit(1, 2))
	var codes []int
	for i := range 3 {
		r := e.do(t, http.MethodGet, "/health", fmt.Sprintf("token-gia-ngau-nhien-%d-0123456789", i), nil)
		codes = append(codes, r.Status)
	}
	if codes[2] != http.StatusTooManyRequests {
		t.Fatalf("token giả mỗi lần 1 chuỗi vẫn qua giới hạn: %v", codes)
	}
	// IP đã hết lượt, tài khoản thật vẫn dùng được (xô theo token)
	real := mustSignToken(t, testSecret, 1)
	if r := e.do(t, http.MethodGet, "/health", real, nil); r.Status != http.StatusOK {
		t.Fatalf("token thật bị chặn chung với IP: %d", r.Status)
	}
	// token đúng dạng JWT nhưng ký bằng khoá khác: theo IP
	if r := e.do(t, http.MethodGet, "/health", mustSignToken(t, "khoa-khac-hoan-toan", 1), nil); r.Status != http.StatusTooManyRequests {
		t.Fatalf("token ký sai khoá được xô riêng: %d", r.Status)
	}
}
