package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"vuathau/backend/internal/integration/lark"
)

// Báo cáo nhà thầu mới (góp ý 16/12/2026): thứ 2 và thứ 5 hằng tuần, 8:30 giờ VN, gửi vào nhóm Lark số nhà thầu mới
// từ Vua Thầu từ lần báo trước (thứ 5 trước / thứ 2 đầu tuần), chia theo nguồn, kèm tổng số nhà thầu.

// CardSender: bot nhóm Lark (lark.Webhook).
type CardSender interface {
	SendCard(ctx context.Context, title string, fields []lark.CardField) error
}

const ntReportHour, ntReportMin = 8, 30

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

// ntReportCard: tiêu đề và các ô của thẻ báo cáo cho khoảng [from, to).
func ntReportCard(rows []ContractorRow, from, to time.Time, page string) (string, []lark.CardField) {
	var fresh, photo, form, app int
	for _, r := range rows {
		if r.Joined.Before(from) || !r.Joined.Before(to) {
			continue
		}
		fresh++
		switch {
		case r.FromApp:
			app++
		case r.Registered:
			form++
		default:
			photo++
		}
	}
	title := fmt.Sprintf("Nhà thầu mới từ Vua Thầu %s – %s", from.In(VN).Format("02/01"), to.In(VN).Add(-time.Minute).Format("02/01/2006"))
	fields := []lark.CardField{
		{Name: "Nhà thầu mới", Value: fmt.Sprint(fresh)},
		{Name: "Tổng nhà thầu", Value: fmt.Sprint(len(rows))},
		{Name: "Từ ảnh CTV", Value: fmt.Sprint(photo)},
		{Name: "Đăng ký qua form", Value: fmt.Sprint(form)},
		{Name: "Tự đăng ký trong app", Value: fmt.Sprint(app)},
	}
	if page != "" {
		fields = append(fields, lark.CardField{Name: "Xem danh sách", Value: "[Nhà thầu · Vua Thầu Map](" + page + ")"})
	}
	return title, fields
}

// RunNTReport: chạy nền tới khi ctx huỷ, gửi báo cáo vào mỗi lần báo. Lỗi chỉ ghi log, lần sau gửi tiếp.
// public: địa chỉ web (link trang Nhà thầu trong thẻ), trống thì không kèm link.
func (s *ContractorService) RunNTReport(ctx context.Context, bot CardSender, public string) {
	page := ""
	if public != "" {
		page = public + "/contractors"
	}
	for {
		at := ntReportSlot(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(at)):
		}
		rows, err := s.List(ctx, false)
		if err != nil {
			log.Printf("báo cáo nhà thầu mới: %v", err)
			continue
		}
		title, fields := ntReportCard(rows, ntReportPrev(at), at, page)
		sendCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		if err := bot.SendCard(sendCtx, title, fields); err != nil {
			log.Printf("báo cáo nhà thầu mới: %v", err)
		}
		cancel()
		time.Sleep(time.Minute) // qua hẳn mốc giờ rồi mới tính lần sau
	}
}
