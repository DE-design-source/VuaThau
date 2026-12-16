package service

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
)

// Báo cáo nhà thầu mới (góp ý 16/12/2026): thứ 2 và thứ 5 hằng tuần, 8:30 giờ VN, gửi vào nhóm Lark số nhà thầu mới
// từ Vua Thầu từ lần báo trước (thứ 5 trước / thứ 2 đầu tuần), chia theo nguồn, kèm tổng số và các nhà thầu mới nhất.

// CardSender: bot nhóm Lark (lark.Webhook).
type CardSender interface {
	Send(ctx context.Context, card map[string]any) error
}

const ntReportHour, ntReportMin = 8, 30

// ntReportTop: số nhà thầu mới liệt kê tên trong thẻ.
const ntReportTop = 8

// ntReportSlot: lần báo kế tiếp sau now (thứ 2 / thứ 5, 8:30 VN).
func ntReportSlot(now time.Time) time.Time {
	t := now.In(VN)
	for d := 0; d <= 7; d++ {
		day := t.AddDate(0, 0, d)
		at := time.Date(day.Year(), day.Month(), day.Day(), ntReportHour, ntReportMin, 0, 0, VN)
		if wd := at.Weekday(); (wd == time.Monday || wd == time.Thursday) && at.After(t) {
			return at
		}
	}
	return t.AddDate(0, 0, 1) // không tới đây
}

// ntReportPrev: lần báo ngay trước at (at là 1 lần báo).
func ntReportPrev(at time.Time) time.Time {
	if at.In(VN).Weekday() == time.Monday {
		return at.AddDate(0, 0, -4) // thứ 5 tuần trước
	}
	return at.AddDate(0, 0, -3) // thứ 2 đầu tuần
}

// ntReportStats: số liệu 1 kỳ báo [From, To).
type ntReportStats struct {
	From, To                       time.Time
	Fresh, Total, Photo, Form, App int
	Newest                         []ContractorRow // nhà thầu mới, mới nhất trước, tối đa ntReportTop
}

func ntReportCount(rows []ContractorRow, from, to time.Time) ntReportStats {
	st := ntReportStats{From: from, To: to, Total: len(rows)}
	fresh := []ContractorRow{}
	for _, r := range rows {
		if r.Joined.Before(from) || !r.Joined.Before(to) {
			continue
		}
		fresh = append(fresh, r)
		switch {
		case r.FromApp:
			st.App++
		case r.Registered:
			st.Form++
		default:
			st.Photo++
		}
	}
	st.Fresh = len(fresh)
	slices.SortStableFunc(fresh, func(a, b ContractorRow) int { return b.Joined.Compare(a.Joined) })
	st.Newest = fresh[:min(len(fresh), ntReportTop)]
	return st
}

// mdText: chữ từ dữ liệu đưa vào markdown của Lark: bỏ ký tự định dạng để tên lạ không phá thẻ.
func mdText(s string) string {
	return strings.NewReplacer("*", "", "_", " ", "~", "", "`", "", "[", "(", "]", ")", "<", "‹", ">", "›", "\n", " ").Replace(strings.TrimSpace(s))
}

// ntReportCardJSON: thẻ tin Lark của 1 kỳ báo. test: gắn chữ "Gửi thử" lên đầu thẻ.
func ntReportCardJSON(st ntReportStats, page string, test bool) map[string]any {
	md := func(s string) map[string]any { return map[string]any{"tag": "lark_md", "content": s} }
	big := func(n int, label, color string) map[string]any {
		return map[string]any{"tag": "column", "width": "weighted", "weight": 1, "vertical_align": "top",
			"elements": []any{map[string]any{"tag": "div", "text": md(fmt.Sprintf("<font color='%s'>**%d**</font>\n%s", color, n, label))}}}
	}
	period := fmt.Sprintf("%s – %s", st.From.In(VN).Format("15:04 02/01"), st.To.In(VN).Format("15:04 02/01/2006"))
	els := []any{
		map[string]any{"tag": "div", "text": md("**Kỳ báo:** " + period)},
		map[string]any{"tag": "column_set", "flex_mode": "bisect", "background_style": "grey", "horizontal_spacing": "default",
			"columns": []any{big(st.Fresh, "Nhà thầu mới", "blue"), big(st.Total, "Tổng nhà thầu", "grey")}},
		map[string]any{"tag": "div", "fields": []any{
			map[string]any{"is_short": true, "text": md(fmt.Sprintf("**Từ ảnh CTV**\n%d", st.Photo))},
			map[string]any{"is_short": true, "text": md(fmt.Sprintf("**Đăng ký qua form**\n%d", st.Form))},
			map[string]any{"is_short": true, "text": md(fmt.Sprintf("**Tự đăng ký trong app**\n%d", st.App))},
		}},
	}
	if len(st.Newest) > 0 {
		lines := []string{fmt.Sprintf("**%d nhà thầu mới nhất**", len(st.Newest))}
		for i, r := range st.Newest {
			line := fmt.Sprintf("%d. **%s**", i+1, mdText(sentenceName(r.Name)))
			if a := mdText(r.Areas); a != "" {
				line += " · " + a
			}
			if r.Total > 0 {
				line += fmt.Sprintf(" · %d công trình", r.Total)
			}
			lines = append(lines, line)
		}
		els = append(els, map[string]any{"tag": "hr"}, map[string]any{"tag": "div", "text": md(strings.Join(lines, "\n"))})
	}
	if page != "" {
		els = append(els, map[string]any{"tag": "action", "actions": []any{map[string]any{
			"tag": "button", "type": "primary", "url": page, "text": map[string]any{"tag": "plain_text", "content": "Xem danh sách nhà thầu"}}}})
	}
	els = append(els, map[string]any{"tag": "note", "elements": []any{md("Vua Thầu Map · gửi thứ 2 và thứ 5 lúc 8:30")}})
	title := "Báo cáo nhà thầu mới"
	if test {
		title = "[Gửi thử] " + title
	}
	return map[string]any{
		"config":   map[string]bool{"wide_screen_mode": true},
		"header":   map[string]any{"template": "indigo", "title": map[string]string{"tag": "plain_text", "content": title}},
		"elements": els,
	}
}

// SendNTReport: gửi 1 lần báo cáo kỳ [from, to). public: địa chỉ web (nút mở trang Nhà thầu), trống thì không có nút.
func (s *ContractorService) SendNTReport(ctx context.Context, bot CardSender, public string, from, to time.Time, test bool) (ntReportStats, error) {
	rows, err := s.List(ctx, false)
	if err != nil {
		return ntReportStats{}, err
	}
	st := ntReportCount(rows, from, to)
	page := ""
	if public != "" {
		page = strings.TrimRight(public, "/") + "/contractors"
	}
	sendCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return st, bot.Send(sendCtx, ntReportCardJSON(st, page, test))
}

// SendNTReportNow: gửi thử báo cáo từ lần báo trước tới bây giờ (lệnh ntctl nt-report).
func (s *ContractorService) SendNTReportNow(ctx context.Context, bot CardSender, public string) (ntReportStats, error) {
	now := time.Now()
	return s.SendNTReport(ctx, bot, public, ntReportPrev(ntReportSlot(now)), now, true)
}

// RunNTReport: chạy nền tới khi ctx huỷ, gửi báo cáo vào mỗi lần báo. Lỗi chỉ ghi log, lần sau gửi tiếp.
func (s *ContractorService) RunNTReport(ctx context.Context, bot CardSender, public string) {
	for {
		at := ntReportSlot(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(at)):
		}
		if _, err := s.SendNTReport(ctx, bot, public, ntReportPrev(at), at, false); err != nil {
			log.Printf("báo cáo nhà thầu mới: %v", err)
		}
		time.Sleep(time.Minute) // qua hẳn mốc giờ rồi mới tính lần sau
	}
}
