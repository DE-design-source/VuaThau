package service

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"vuathau/backend/internal/integration/lark"
)

// KeyAlert: khoá API (Gemini, Claude, Vietmap) báo hết tiền / hết hạn mức thì gửi thẻ nhắc nạp tiền, gia hạn vào nhóm
// Lark; còn hết thì nhắc lại mỗi Every; chạy lại được thì báo 1 lần. (19/12/2026: Gemini hết tiền từ 18/12, không ai
// biết, hồ sơ CTV kẹt "AI lỗi".) Dùng được khi nil (không báo).
type KeyAlert struct {
	hook  cardSender
	Every time.Duration
	Now   func() time.Time
	// Backup: nguồn đang chạy thay khi nguồn chính hết tiền (ghi lên thẻ), vd "Gemini": "Claude (claude-opus-5-5)".
	Backup map[string]string

	mu   sync.Mutex
	last map[string]time.Time // lần nhắc gần nhất theo nguồn (zero: đang chạy tốt)
}

func NewKeyAlert(hook cardSender) *KeyAlert {
	return &KeyAlert{hook: hook, Every: 12 * time.Hour, Now: time.Now, last: map[string]time.Time{}, Backup: map[string]string{
		"Gemini":  "Claude",
		"Claude":  "Không có dự phòng (Gemini vẫn đọc ảnh nếu còn tiền)",
		"Vietmap": "OpenStreetMap cho bản đồ app; tra phường / xã tạm dừng",
	}}
}

// keyBilling: nơi nạp tiền / gia hạn từng nguồn.
var keyBilling = map[string]string{
	"Gemini":  "https://aistudio.google.com/projects",
	"Claude":  "https://console.anthropic.com/settings/billing",
	"Vietmap": "https://maps.vietmap.vn/",
}

// keyImpact: app bị gì khi nguồn đó hết tiền.
var keyImpact = map[string]string{
	"Gemini":  "AI đọc ảnh chuyển sang Claude (tốn hơn); Claude cũng hết thì hồ sơ CTV không có tên, SĐT nhà thầu",
	"Claude":  "AI đọc ảnh dự phòng, chấm ảnh đại diện, so công trình trùng không chạy",
	"Vietmap": "Bản đồ app chuyển sang OSM, tra phường / xã cho hồ sơ không chạy",
}

// outOfMoney: lỗi do hết tiền / hết hạn mức của khoá (không phải mạng chập chờn hay quá tải tạm thời).
func outOfMoney(err error) bool {
	if err == nil {
		return false
	}
	m := strings.ToLower(err.Error())
	for _, k := range []string{"402", "payment required", "credits are depleted", "credit balance", "billing", "http 423"} {
		if strings.Contains(m, k) {
			return true
		}
	}
	return false
}

// Failed: nguồn src vừa lỗi. Chỉ báo khi lỗi là hết tiền, và không quá 1 lần mỗi Every.
func (a *KeyAlert) Failed(src string, err error) {
	if a == nil || !outOfMoney(err) {
		return
	}
	a.mu.Lock()
	now := a.Now()
	if t := a.last[src]; !t.IsZero() && now.Sub(t) < a.Every {
		a.mu.Unlock()
		return
	}
	first := a.last[src].IsZero()
	a.last[src] = now
	a.mu.Unlock()
	title := "💳 Hết tiền API " + src + " (app Vua Thầu): cần nạp tiền, gia hạn"
	if !first {
		title = "💳 Nhắc lại: API " + src + " (app Vua Thầu) vẫn hết tiền, chưa gia hạn"
	}
	a.send(title, []lark.CardField{
		{Name: "Lỗi", Value: shortErr(err)},
		{Name: "Đang dùng dự phòng", Value: a.Backup[src]},
		{Name: "Ảnh hưởng", Value: keyImpact[src]},
		{Name: "Nạp tiền / gia hạn", Value: keyBilling[src]},
	}, func() { // chưa gửi được: lần lỗi sau thử lại
		a.mu.Lock()
		if a.last[src].Equal(now) {
			if first {
				delete(a.last, src)
			} else {
				a.last[src] = now.Add(-a.Every)
			}
		}
		a.mu.Unlock()
	})
}

// Worked: nguồn src vừa chạy được. Đang báo hết tiền thì báo đã chạy lại.
func (a *KeyAlert) Worked(src string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	was := !a.last[src].IsZero()
	delete(a.last, src)
	a.mu.Unlock()
	if was {
		a.send("✅ API "+src+" (app Vua Thầu) đã chạy lại", []lark.CardField{
			{Name: "Lúc", Value: clock(a.Now())},
			{Name: "Đang dùng", Value: src + " (thôi dùng dự phòng)"},
		}, nil)
	}
}

func (a *KeyAlert) send(title string, fields []lark.CardField, undo func()) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := a.hook.SendCard(ctx, title, fields); err != nil {
		log.Printf("báo hết tiền API: chưa gửi được Lark: %v", err)
		if undo != nil {
			undo()
		}
	}
}
