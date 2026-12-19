package service

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestKeyAlert(t *testing.T) {
	now := time.Date(2026, 12, 19, 3, 0, 0, 0, time.UTC)
	cards := &fakeCards{}
	a := NewKeyAlert(cards)
	a.Now = func() time.Time { return now }
	broke := errors.New("AI lỗi 402: Your prepayment credits are depleted")

	a.Failed("Gemini", errors.New("context deadline exceeded")) // mạng chập chờn: không báo
	a.Failed("Gemini", errors.New("HTTP 429 RESOURCE_EXHAUSTED"))
	if cards.tries != 0 {
		t.Fatalf("lỗi không phải hết tiền mà vẫn báo: %v", cards.sent)
	}

	a.Failed("Gemini", broke)
	a.Failed("Gemini", broke) // cùng đợt: không gửi lặp
	now = now.Add(11 * time.Hour)
	a.Failed("Gemini", broke)
	if len(cards.sent) != 1 || !strings.Contains(cards.sent[0], "Hết tiền API Gemini") ||
		!strings.Contains(cards.sent[0], "Đang dùng dự phòng: Claude") || !strings.Contains(cards.sent[0], "aistudio.google.com") || !strings.Contains(cards.sent[0], "credits are depleted") {
		t.Fatalf("thẻ hết tiền: %v", cards.sent)
	}

	now = now.Add(2 * time.Hour) // quá 12 giờ: nhắc lại
	a.Failed("Gemini", broke)
	if len(cards.sent) != 2 || !strings.Contains(cards.sent[1], "Nhắc lại") {
		t.Fatalf("nhắc lại sau 12 giờ: %v", cards.sent)
	}

	a.Worked("Claude") // Claude chưa từng báo: không gửi
	a.Worked("Gemini")
	a.Worked("Gemini")
	if len(cards.sent) != 3 || !strings.Contains(cards.sent[2], "Gemini (app Vua Thầu) đã chạy lại") || !strings.Contains(cards.sent[2], "Gemini (thôi dùng dự phòng)") {
		t.Fatalf("thẻ chạy lại: %v", cards.sent)
	}

	// Lark không gửi được: lần lỗi sau gửi lại ngay, không chờ 12 giờ
	cards.fail = true
	a.Failed("Vietmap", errors.New("vietmap: HTTP 423"))
	cards.fail = false
	a.Failed("Vietmap", errors.New("vietmap: HTTP 423"))
	if len(cards.sent) != 4 || !strings.Contains(cards.sent[3], "Hết tiền API Vietmap") {
		t.Fatalf("gửi lại sau khi Lark lỗi: %v", cards.sent)
	}

	var none *KeyAlert
	none.Failed("Gemini", broke) // không có webhook: không làm gì
	none.Worked("Gemini")
}
