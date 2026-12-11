package service

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"vuathau/backend/internal/integration/inbox"
)

// Đối chiếu Messenger (30/11/2026): UniInbox không có ô "đã thanh toán", việc trả tiền cũ chỉ nằm trong tin nhắn, nhãn,
// ghi chú nhân viên tự ghi. Trang này CHỈ ĐỌC: liệt kê tin có thể báo đã trả tiền theo từng CTV để kế toán đối chiếu.
// KHÔNG đổi trạng thái hồ sơ, KHÔNG lập phiếu chi: 1 tin có thể trả gộp nhiều hồ sơ hoặc chỉ là lời hứa.

// Mức chắc của 1 tin.
const (
	PaidSure  = "chac"   // "đã chuyển khoản", "nhận được tiền rồi"
	PaidMaybe = "co_the" // có nhắc tới trả tiền
	PaidImage = "anh"    // ảnh nhân viên gửi, có thể là biên lai
	PaidNot   = "chua"   // hứa trả, hỏi bao giờ trả, "chưa nhận"
)

const (
	messengerMaxMsgs  = 5000 // tối đa số tin 1 lượt đọc
	messengerPageSize = 500
)

type MessengerMsg struct {
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
	Agent   bool      `json:"agent"` // nhân viên gửi
	Text    string    `json:"text"`
	Level   string    `json:"level"`
	Amounts []string  `json:"amounts"` // số tiền thấy trong tin, nguyên văn
	Images  []string  `json:"images"`  // khoá ảnh
}

type MessengerCTV struct {
	CTVID int64 `json:"ctv_id"` // 0: người này chưa có tài khoản CTV trên hệ thống
	// Name: tên CTV trên app (có tài khoản), không thì tên Messenger. MessengerName: tên Messenger khi khác tên app.
	Name          string         `json:"name"`
	MessengerName string         `json:"messenger_name,omitempty"`
	Phone         string         `json:"phone"`
	Waiting       int            `json:"waiting"`  // hồ sơ chờ duyệt
	Approved      int            `json:"approved"` // hồ sơ chờ thanh toán
	Paid          int            `json:"paid"`     // hồ sơ hệ thống đã ghi đã thanh toán
	Owed          int64          `json:"owed"`     // tiền hệ thống còn nợ
	Tags          []string       `json:"tags"`
	Notes         string         `json:"notes"`
	Sure          int            `json:"sure"` // số tin mức chắc
	LastAt        time.Time      `json:"last_at"`
	Messages      []MessengerMsg `json:"messages"`
}

type MessengerPaidData struct {
	From      string         `json:"from"`
	Rows      []MessengerCTV `json:"rows"`
	Truncated bool           `json:"truncated"` // quá nhiều tin: chỉ đọc tới mức tối đa
	CTVs      int            `json:"ctvs"`      // số dòng đã có tài khoản CTV (còn lại: liên hệ Messenger chưa có tài khoản)
}

// Tin + nhãn / ghi chú đọc từ UniInbox là phần chậm (hàng chục lượt gọi API): giữ ít phút để mở lại trang, đổi bộ lọc
// không phải chờ. Số hồ sơ, tiền nợ (DB) vẫn đọc mới mỗi lần. Nút Tải lại (fresh) bỏ qua bộ nhớ này.
const (
	messengerTTL      = 3 * time.Minute
	messengerParallel = 4   // số lượt gọi nhãn / ghi chú UniInbox chạy cùng lúc
	messengerChunk    = 200 // số liên hệ mỗi lượt
)

type messengerFetch struct {
	at        time.Time
	msgs      []inbox.PaymentMessage
	infos     map[string]inbox.ContactInfo
	truncated bool
}

var (
	messengerMu    sync.Mutex
	messengerCache = map[string]messengerFetch{} // khoá: service + mốc từ ngày
)

func (s *houseService) paymentSource() (inbox.PaymentSource, error) {
	if s.inbox != nil {
		if src, ok := s.inbox.src.(inbox.PaymentSource); ok {
			return src, nil
		}
	}
	return nil, fail(ErrUnavailable, "Chưa nối được tin nhắn Messenger (cần API của UniInbox).")
}

// MessengerPaid: tin từ ngày from (mặc định 90 ngày trước), gom theo CTV, CTV có tin chắc nhất đứng trước.
// fresh: đọc lại từ UniInbox, bỏ qua tin đã đọc trong vài phút qua.
func (s *houseService) MessengerPaid(ctx context.Context, from string, fresh bool) (*MessengerPaidData, error) {
	src, err := s.paymentSource()
	if err != nil {
		return nil, err
	}
	since := *dayStart(s.now().In(VN).AddDate(0, 0, -90).Format("2006-01-02")) // đầu ngày: khoá bộ nhớ không đổi trong ngày
	if t := dayStart(from); t != nil {
		since = *t
	}
	res := &MessengerPaidData{From: since.In(VN).Format("2006-01-02"), Rows: []MessengerCTV{}}
	key := fmt.Sprintf("%p|%s", s, res.From)
	messengerMu.Lock()
	got, hit := messengerCache[key]
	messengerMu.Unlock()
	if !hit || fresh || s.now().Sub(got.at) > messengerTTL {
		if got, err = s.fetchMessenger(ctx, src, since); err != nil {
			return nil, err
		}
		messengerMu.Lock()
		for k, v := range messengerCache {
			if s.now().Sub(v.at) > messengerTTL {
				delete(messengerCache, k)
			}
		}
		messengerCache[key] = got
		messengerMu.Unlock()
	}
	res.Truncated = got.truncated
	if len(got.msgs) == 0 {
		return res, nil
	}

	ctvOf := map[string]int64{}
	list, err := s.inbox.users.InboxCTVs(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range list {
		ctvOf[u.Contact] = u.ID
	}
	owed := map[int64]int64{}
	pays, err := s.payments.Owed(ctx, 0)
	if err != nil {
		return nil, err
	}
	for _, p := range pays {
		owed[p.CTVID] = p.Total
	}
	by := map[string]*MessengerCTV{}
	ids := []int64{}
	for _, m := range got.msgs {
		c := by[m.Contact.ID]
		if c == nil {
			c = &MessengerCTV{CTVID: ctvOf[m.Contact.ID], Name: m.Contact.Name, Phone: m.Contact.Phone, Tags: []string{}, Messages: []MessengerMsg{}}
			by[m.Contact.ID] = c
			if c.CTVID > 0 {
				ids = append(ids, c.CTVID)
			}
		}
		msg := MessengerMsg{ID: m.ID, At: m.SentAt, Agent: m.Agent, Text: m.Text, Level: paidLevel(m.Text, m.Agent),
			Amounts: paidAmounts(m.Text), Images: []string{}}
		for _, im := range m.Images {
			msg.Images = append(msg.Images, im.Key)
		}
		if msg.Level == PaidSure {
			c.Sure++
		}
		if m.SentAt.After(c.LastAt) {
			c.LastAt = m.SentAt
		}
		c.Messages = append(c.Messages, msg)
	}
	// 1 câu truy vấn cho mọi CTV (trước: 1 câu mỗi CTV)
	sums, err := s.houses.CTVSummaries(ctx, ids)
	if err != nil {
		return nil, err
	}
	for k, c := range by {
		if ci, ok := got.infos[k]; ok {
			c.Tags, c.Notes = ci.Tags, ci.Notes
			if c.Name == "" {
				c.Name = ci.Name
			}
		}
		if c.CTVID > 0 {
			res.CTVs++
			sum := sums[c.CTVID]
			c.Name, c.MessengerName = ctvDisplayName(sum.Name, c.Name)
			n := sum.Counts
			c.Waiting, c.Approved, c.Paid, c.Owed = n["cho_duyet"], n["da_duyet"], n["da_chi"], owed[c.CTVID]
		}
		slices.SortFunc(c.Messages, func(a, b MessengerMsg) int { return b.At.Compare(a.At) })
		res.Rows = append(res.Rows, *c)
	}
	slices.SortFunc(res.Rows, func(a, b MessengerCTV) int {
		return cmp.Or(cmp.Compare(min(b.Sure, 1), min(a.Sure, 1)), b.LastAt.Compare(a.LastAt), cmp.Compare(a.Name, b.Name))
	})
	return res, nil
}

// ctvDisplayName: tên chính là tên CTV trên app; tên Messenger chỉ trả kèm khi khác (bỏ dấu, hoa thường).
func ctvDisplayName(app, messenger string) (string, string) {
	app, messenger = strings.TrimSpace(app), strings.TrimSpace(messenger)
	if app == "" {
		return messenger, ""
	}
	if foldVN(app) == foldVN(messenger) {
		return app, ""
	}
	return app, messenger
}

// fetchMessenger: đọc tin từ UniInbox (theo trang, tuần tự vì phân trang theo con trỏ) rồi nhãn / ghi chú
// của các liên hệ (chia nhóm, chạy song song).
func (s *houseService) fetchMessenger(ctx context.Context, src inbox.PaymentSource, since time.Time) (messengerFetch, error) {
	out := messengerFetch{at: s.now(), msgs: []inbox.PaymentMessage{}, infos: map[string]inbox.ContactInfo{}}
	var at time.Time
	id := ""
	for {
		page, err := src.PaymentMessages(ctx, since, at, id, messengerPageSize)
		if err != nil {
			log.Printf("đối chiếu Messenger: %v", err)
			return out, fail(ErrUnavailable, "Chưa đọc được tin nhắn Messenger, thử lại sau ít phút.")
		}
		out.msgs = append(out.msgs, page...)
		if len(page) < messengerPageSize {
			break
		}
		if len(out.msgs) >= messengerMaxMsgs {
			out.truncated = true
			break
		}
		at, id = page[len(page)-1].SentAt, page[len(page)-1].ID
	}
	seen := map[string]bool{}
	contacts := []string{}
	for _, m := range out.msgs {
		if !seen[m.Contact.ID] {
			seen[m.Contact.ID] = true
			contacts = append(contacts, m.Contact.ID)
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, messengerParallel)
	for len(contacts) > 0 {
		chunk := contacts[:min(messengerChunk, len(contacts))]
		contacts = contacts[len(chunk):]
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			infos, err := s.inbox.src.Contacts(ctx, chunk)
			if err != nil {
				log.Printf("đối chiếu Messenger: nhãn, ghi chú: %v", err) // thiếu nhãn / ghi chú vẫn xem được tin
				return
			}
			mu.Lock()
			maps.Copy(out.infos, infos)
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out, nil
}

// MessengerPaidImage: ảnh trong tin (UniInbox chỉ mở file của fanpage CTV). Chỉ trả ảnh.
func (s *houseService) MessengerPaidImage(ctx context.Context, key string) ([]byte, error) {
	if _, err := s.paymentSource(); err != nil {
		return nil, err
	}
	b, err := s.inbox.src.Image(ctx, key)
	if err != nil || !strings.HasPrefix(http.DetectContentType(b), "image/") {
		return nil, fail(ErrNotFound, "Không tìm thấy ảnh.")
	}
	return b, nil
}

// foldVN: chữ thường, bỏ dấu (không dùng transform.Chain chung: không an toàn khi chạy song song).
func foldVN(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r == 'đ':
			b.WriteRune('d')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

const payWord = `(chuyen khoan|chuyen tien|thanh toan|ck|bank|tra tien|chuyen)`

var (
	// hứa, hỏi, chưa: không phải đã trả
	paidNotRE = regexp.MustCompile(`\b(chua|se|khi nao|bao gio|hom nao|bao lau|cuoi thang|dau thang|toi ngay|du kien|cho duyet|du dieu kien)\b|\?`)
	paidAgent = regexp.MustCompile(`\b(da|vua|moi)( [a-z]+){0,3} ` + payWord + `\b|\b` + payWord + `( [a-z0-9.,]+){0,5} (roi|xong|thanh cong|nha|nhe)\b`)
	paidCTV   = regexp.MustCompile(`\b(da|em|minh|toi|anh|chi)?( [a-z]+){0,2} ?nhan( duoc| dc)?( du)? (tien|luong|ck|chuyen khoan|thanh toan)\b|\b(da )?nhan (tien|ck) roi\b`)
	paidAmtRE = regexp.MustCompile(`(?i)\b\d{1,3}(?:[.,]\d{3})+(?:\s?(?:đ|d|vnd|vnđ))?|\b\d+(?:[.,]\d+)?\s?(?:k|tr|triệu|nghìn|ngàn)\b`)
)

// paidLevel: đoán mức chắc của 1 tin từ chữ (chỉ để sắp thứ tự cho người xem).
func paidLevel(text string, agent bool) string {
	t := foldVN(text)
	if t == "" {
		return PaidImage
	}
	if paidNotRE.MatchString(t) {
		return PaidNot
	}
	if (agent && paidAgent.MatchString(t)) || (!agent && paidCTV.MatchString(t)) {
		return PaidSure
	}
	return PaidMaybe
}

// paidAmounts: số tiền viết trong tin, giữ nguyên văn, không trùng.
func paidAmounts(text string) []string {
	out := []string{}
	for _, m := range paidAmtRE.FindAllString(text, 6) {
		if m = strings.TrimSpace(m); !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}
