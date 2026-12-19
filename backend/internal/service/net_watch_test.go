package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"vuathau/backend/internal/integration/lark"
)

type fakeCards struct {
	fail  bool
	sent  []string
	tries int
}

func (f *fakeCards) SendCard(_ context.Context, title string, fields []lark.CardField) error {
	f.tries++
	if f.fail {
		return errors.New("không có mạng")
	}
	var b strings.Builder
	b.WriteString(title)
	for _, x := range fields {
		b.WriteString(" | " + x.Name + ": " + x.Value)
	}
	f.sent = append(f.sent, b.String())
	return nil
}

func TestNetWatch(t *testing.T) {
	start := time.Date(2026, 12, 19, 0, 9, 0, 0, time.UTC) // 07:09 giờ VN
	now := start
	offline := map[string]bool{}
	cards := &fakeCards{}
	w := NewNetWatch(cards)
	w.Now = func() time.Time { return now }
	w.Check = func(_ context.Context, tg NetTarget) error {
		if offline[tg.Name] {
			return errors.New("timeout")
		}
		return nil
	}
	tick := func(min int) { now = start.Add(time.Duration(min) * time.Minute); w.Tick(context.Background()) }

	// chập chờn 2 phút: không báo
	offline["Vietmap (bản đồ app)"] = true
	tick(0)
	tick(2)
	offline = map[string]bool{}
	tick(3)
	if cards.tries != 0 {
		t.Fatalf("chập chờn dưới 5 phút mà vẫn báo: %v", cards.sent)
	}

	// mất hẳn (cả Lark): tới phút thứ 5 thử báo, gửi không được
	for _, tg := range w.Targets {
		offline[tg.Name] = true
	}
	cards.fail = true
	tick(10)
	tick(14)
	if cards.tries != 0 {
		t.Fatalf("chưa đủ 5 phút đã gửi")
	}
	tick(15)
	if cards.tries != 1 || len(cards.sent) != 0 {
		t.Fatalf("phút thứ 5 phải thử gửi 1 lần: %d", cards.tries)
	}

	// có mạng lại lúc phút 51 (07:50): gửi bù 1 tin "có mạng lại", bỏ tin "đang mất" đã cũ
	offline = map[string]bool{}
	cards.fail = false
	tick(51)
	if len(cards.sent) != 1 || !strings.Contains(cards.sent[0], "có mạng lại") ||
		!strings.Contains(cards.sent[0], "07:19 19/12 → 08:00 19/12 (41 phút)") || !strings.Contains(cards.sent[0], "Lark") {
		t.Fatalf("tin có mạng lại: %v", cards.sent)
	}

	// mất riêng bản đồ, Lark vẫn gửi được: báo ngay khi đủ 5 phút, có mạng lại báo tiếp; không gửi lặp
	offline["OpenStreetMap (bản đồ dự phòng)"] = true
	tick(60)
	tick(65)
	tick(66)
	if len(cards.sent) != 2 || !strings.Contains(cards.sent[1], "mất mạng") || !strings.Contains(cards.sent[1], "OpenStreetMap") || !strings.Contains(cards.sent[1], "Đang dùng dự phòng: Không cần") {
		t.Fatalf("tin đang mất mạng: %v", cards.sent)
	}
	offline = map[string]bool{}
	tick(70)
	tick(71)
	if len(cards.sent) != 3 || !strings.Contains(cards.sent[2], "(10 phút)") {
		t.Fatalf("tin có mạng lại lần 2: %v", cards.sent)
	}
}
