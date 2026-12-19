package service

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"vuathau/backend/internal/integration/lark"
)

// NetTarget: 1 dịch vụ ngoài máy chủ phải gọi được (bản đồ, Lark...). Có trả lời HTTP bất kỳ là còn mạng tới đó.
type NetTarget struct{ Name, URL string }

// DefaultNetTargets: các nguồn máy chủ cần để app chạy (ô bản đồ, tra địa chỉ, Lark).
var DefaultNetTargets = []NetTarget{
	{"Lark", "https://open.larksuite.com/"},
	{"Vietmap (bản đồ app)", "https://maps.vietmap.vn/"},
	{"OpenStreetMap (bản đồ dự phòng)", "https://tile.openstreetmap.org/"},
}

type cardSender interface {
	SendCard(ctx context.Context, title string, fields []lark.CardField) error
}

// NetWatch: mỗi phút thử gọi ra ngoài. Nguồn nào không gọi được quá After thì báo nhóm Lark; có mạng lại thì báo
// đã mất từ mấy giờ tới mấy giờ. Lúc mất hẳn mạng thì Lark cũng không gửi được: tin giữ lại, gửi bù khi có mạng.
// (19/12/2026: máy chủ mất mạng ra ngoài 07:09-07:50, app CTV thấy bản đồ xám mà không ai biết.)
type NetWatch struct {
	Targets []NetTarget
	After   time.Duration
	Every   time.Duration
	Check   func(ctx context.Context, t NetTarget) error
	Now     func() time.Time

	hook      cardSender
	since     time.Time       // lúc bắt đầu mất (zero: đang ổn)
	names     map[string]bool // các nguồn đã mất trong đợt này
	alerted   bool            // đã báo "đang mất mạng"
	pendAlert []lark.CardField
	pendBack  []lark.CardField
}

func NewNetWatch(hook cardSender) *NetWatch {
	c := &http.Client{Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &NetWatch{
		Targets: DefaultNetTargets, After: 5 * time.Minute, Every: time.Minute, Now: time.Now, hook: hook,
		Check: func(ctx context.Context, t NetTarget) error {
			req, err := http.NewRequestWithContext(ctx, http.MethodHead, t.URL, nil)
			if err != nil {
				return err
			}
			res, err := c.Do(req)
			if err != nil {
				return err
			}
			return res.Body.Close()
		},
	}
}

// Run chạy tới khi ctx huỷ.
func (w *NetWatch) Run(ctx context.Context) {
	t := time.NewTicker(w.Every)
	defer t.Stop()
	for {
		w.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

var vnTime = time.FixedZone("ICT", 7*3600)

func clock(t time.Time) string { return t.In(vnTime).Format("15:04 02/01") }

// Tick: 1 lần thử (tách riêng để test).
func (w *NetWatch) Tick(ctx context.Context) {
	now := w.Now()
	var down []string
	for _, t := range w.Targets {
		if err := w.Check(ctx, t); err != nil {
			down = append(down, t.Name+": "+shortErr(err))
			log.Printf("canh mạng: không gọi được %s: %v", t.Name, err)
		}
	}
	if len(down) > 0 {
		if w.since.IsZero() {
			w.since, w.names = now, map[string]bool{}
		}
		for _, n := range down {
			w.names[strings.SplitN(n, ": ", 2)[0]] = true
		}
		if !w.alerted && now.Sub(w.since) >= w.After {
			w.alerted = true
			w.pendAlert = []lark.CardField{
				{Name: "Từ lúc", Value: clock(w.since)},
				{Name: "Không gọi được", Value: strings.Join(down, "\n")},
				{Name: "Đang dùng dự phòng", Value: mapBackup(w.names)},
				{Name: "Ảnh hưởng", Value: "Bản đồ trong app có thể xám, tra địa chỉ và đồng bộ Lark chậm"},
			}
		}
	} else if !w.since.IsZero() {
		if now.Sub(w.since) >= w.After {
			w.pendAlert = nil // chưa kịp gửi thì chỉ gửi tin có mạng lại
			w.pendBack = []lark.CardField{
				{Name: "Mất mạng", Value: fmt.Sprintf("%s → %s (%d phút)", clock(w.since), clock(now), int(now.Sub(w.since).Minutes()))},
				{Name: "Không gọi được", Value: strings.Join(w.sortedNames(), ", ")},
			}
		}
		w.since, w.names, w.alerted = time.Time{}, nil, false
	}
	w.flush(ctx)
}

// mapBackup: bản đồ app đang lấy ô từ đâu khi 1 trong 2 nguồn mất.
func mapBackup(down map[string]bool) string {
	vm, osm := down[DefaultNetTargets[1].Name], down[DefaultNetTargets[2].Name]
	switch {
	case vm && osm:
		return "Không có: bản đồ chỉ hiện vùng đã lưu sẵn trên máy chủ"
	case vm:
		return "OpenStreetMap cho bản đồ app (thay Vietmap)"
	case osm:
		return "Không cần: bản đồ app vẫn dùng Vietmap"
	}
	return "Bản đồ vẫn dùng Vietmap"
}

// shortErr: phần cuối của lỗi ("TLS handshake timeout", "context deadline exceeded"), bỏ địa chỉ dài.
func shortErr(err error) string {
	m := err.Error()
	if i := strings.LastIndex(m, ": "); i >= 0 {
		m = m[i+2:]
	}
	if len(m) > 80 {
		m = m[:80]
	}
	return m
}

func (w *NetWatch) sortedNames() []string {
	var out []string
	for _, t := range w.Targets {
		if w.names[t.Name] {
			out = append(out, t.Name)
		}
	}
	return out
}

func (w *NetWatch) flush(ctx context.Context) {
	send := func(title string, f []lark.CardField) bool {
		c, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if err := w.hook.SendCard(c, title, f); err != nil {
			log.Printf("canh mạng: chưa gửi được Lark: %v", err)
			return false
		}
		return true
	}
	if w.pendAlert != nil && send("⚠️ Máy chủ Vua Thầu mất mạng ra ngoài (app có thể lỗi bản đồ)", w.pendAlert) {
		w.pendAlert = nil
	}
	if w.pendBack != nil && send("✅ Máy chủ Vua Thầu có mạng lại (app chạy bình thường)", w.pendBack) {
		w.pendBack = nil
	}
}
