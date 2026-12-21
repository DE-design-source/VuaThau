package service

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"vuathau/backend/internal/integration/lark"
)

// KeyAlert: khoá API (Gemini, Claude, Vietmap) báo hết tiền / hết hạn mức thì gửi thẻ nhắc nạp tiền, gia hạn vào nhóm
// Lark; còn hết thì nhắc lại mỗi Every (1 ngày, góp ý 21/12/2026); chạy lại được thì báo 1 lần. Chập chờn lúc được lúc
// không, hay máy chủ khởi động lại, cũng không gửi thêm trong ngày (lần gửi cuối lưu ở File). (19/12/2026: Gemini hết tiền từ 18/12, không ai
// biết, hồ sơ CTV kẹt "AI lỗi".) Dùng được khi nil (không báo).
type KeyAlert struct {
	hook  cardSender
	Every time.Duration
	Now   func() time.Time
	// Backup: nguồn đang chạy thay khi nguồn chính hết tiền (ghi lên thẻ), vd "Gemini": "Claude (claude-opus-5-5)".
	Backup map[string]string

	mu    sync.Mutex
	file  string // nơi lưu state ("": chỉ giữ trong bộ nhớ)
	state map[string]keyState
}

// keyState: tình trạng 1 nguồn.
type keyState struct {
	Sent time.Time `json:"sent"` // lần nhắc hết tiền gần nhất (zero: chưa báo)
	Down bool      `json:"down"` // đang hết tiền
	Back bool      `json:"back"` // đã báo "chạy lại" sau lần nhắc đó
}

// Keep: nhớ lần gửi cuối qua các lần khởi động lại, lưu ở file.
func (a *KeyAlert) Keep(file string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.file = file
	b, err := os.ReadFile(file)
	if err != nil {
		return // lần đầu: chưa có file
	}
	saved := map[string]keyState{}
	if err := json.Unmarshal(b, &saved); err != nil {
		log.Printf("báo hết tiền API: file %s hỏng, tính lại từ đầu: %v", file, err)
		return
	}
	a.state = saved
}

// set đổi tình trạng 1 nguồn và lưu lại (đang giữ mu).
func (a *KeyAlert) set(src string, st keyState) {
	if a.state[src] == st {
		return
	}
	a.state[src] = st
	if a.file == "" {
		return
	}
	b, err := json.Marshal(a.state)
	if err == nil {
		err = os.WriteFile(a.file, b, 0o600)
	}
	if err != nil {
		log.Printf("báo hết tiền API: chưa lưu được %s: %v", a.file, err)
	}
}

func NewKeyAlert(hook cardSender) *KeyAlert {
	return &KeyAlert{hook: hook, Every: 24 * time.Hour, Now: time.Now, state: map[string]keyState{}, Backup: map[string]string{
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
	old := a.state[src]
	if !old.Sent.IsZero() && now.Sub(old.Sent) < a.Every {
		old.Down = true
		a.set(src, old)
		a.mu.Unlock()
		return
	}
	sent := keyState{Sent: now, Down: true}
	a.set(src, sent)
	a.mu.Unlock()
	title := "💳 Hết tiền API " + src + " (app Vua Thầu): cần nạp tiền, gia hạn"
	if old.Down {
		title = "💳 Nhắc lại: API " + src + " (app Vua Thầu) vẫn hết tiền, chưa gia hạn"
	}
	a.send(title, []lark.CardField{
		{Name: "Lỗi", Value: shortErr(err)},
		{Name: "Đang dùng dự phòng", Value: a.Backup[src]},
		{Name: "Ảnh hưởng", Value: keyImpact[src]},
		{Name: "Nạp tiền / gia hạn", Value: keyBilling[src]},
	}, func() { // chưa gửi được: lần lỗi sau thử lại
		a.mu.Lock()
		if a.state[src] == sent {
			a.set(src, old)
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
	st := a.state[src]
	tell := st.Down && !st.Back
	if st.Down {
		a.set(src, keyState{Sent: st.Sent, Back: true})
	}
	a.mu.Unlock()
	if tell {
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
