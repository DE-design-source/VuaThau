package service

import (
	"cmp"
	"context"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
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
	CTVID    int64          `json:"ctv_id"` // 0: người này chưa có tài khoản CTV trên hệ thống
	Name     string         `json:"name"`
	Phone    string         `json:"phone"`
	Waiting  int            `json:"waiting"`  // hồ sơ chờ duyệt
	Approved int            `json:"approved"` // hồ sơ chờ thanh toán
	Paid     int            `json:"paid"`     // hồ sơ hệ thống đã ghi đã thanh toán
	Owed     int64          `json:"owed"`     // tiền hệ thống còn nợ
	Tags     []string       `json:"tags"`
	Notes    string         `json:"notes"`
	Sure     int            `json:"sure"` // số tin mức chắc
	LastAt   time.Time      `json:"last_at"`
	Messages []MessengerMsg `json:"messages"`
}

type MessengerPaidData struct {
	From      string         `json:"from"`
	Rows      []MessengerCTV `json:"rows"`
	Truncated bool           `json:"truncated"` // quá nhiều tin: chỉ đọc tới mức tối đa
}

func (s *houseService) paymentSource() (inbox.PaymentSource, error) {
	if s.inbox != nil {
		if src, ok := s.inbox.src.(inbox.PaymentSource); ok {
			return src, nil
		}
	}
	return nil, fail(ErrUnavailable, "Chưa nối được tin nhắn Messenger (cần API của UniInbox).")
}

// MessengerPaid: tin từ ngày from (mặc định 90 ngày trước), gom theo CTV, CTV có tin chắc nhất đứng trước.
func (s *houseService) MessengerPaid(ctx context.Context, from string) (*MessengerPaidData, error) {
	src, err := s.paymentSource()
	if err != nil {
		return nil, err
	}
	since := s.now().AddDate(0, 0, -90)
	if t := dayStart(from); t != nil {
		since = *t
	}
	res := &MessengerPaidData{From: since.In(VN).Format("2006-01-02"), Rows: []MessengerCTV{}}
	msgs := []inbox.PaymentMessage{}
	var at time.Time
	id := ""
	for {
		page, err := src.PaymentMessages(ctx, since, at, id, messengerPageSize)
		if err != nil {
			log.Printf("đối chiếu Messenger: %v", err)
			return nil, fail(ErrUnavailable, "Chưa đọc được tin nhắn Messenger, thử lại sau ít phút.")
		}
		msgs = append(msgs, page...)
		if len(page) < messengerPageSize {
			break
		}
		if len(msgs) >= messengerMaxMsgs {
			res.Truncated = true
			break
		}
		at, id = page[len(page)-1].SentAt, page[len(page)-1].ID
	}
	if len(msgs) == 0 {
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
	contacts := []string{}
	for _, m := range msgs {
		c := by[m.Contact.ID]
		if c == nil {
			c = &MessengerCTV{CTVID: ctvOf[m.Contact.ID], Name: m.Contact.Name, Phone: m.Contact.Phone, Tags: []string{}, Messages: []MessengerMsg{}}
			by[m.Contact.ID] = c
			contacts = append(contacts, m.Contact.ID)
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
	infos, err := s.inbox.src.Contacts(ctx, contacts)
	if err != nil {
		log.Printf("đối chiếu Messenger: nhãn, ghi chú: %v", err) // thiếu nhãn / ghi chú vẫn xem được tin
	}
	for k, c := range by {
		if ci, ok := infos[k]; ok {
			c.Tags, c.Notes = ci.Tags, ci.Notes
		}
		if c.CTVID > 0 {
			n, err := s.houses.CTVStatusCounts(ctx, c.CTVID)
			if err != nil {
				return nil, err
			}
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
