package service

import (
	"fmt"
	"time"

	"vuathau/backend/internal/model"
)

// Giờ làm việc chat hỗ trợ (chốt 25/12/2026: 8:00 - 17:30, thứ hai - thứ bảy; admin đổi ở Cấu hình).

var weekdayVN = [7]string{"chủ nhật", "thứ hai", "thứ ba", "thứ tư", "thứ năm", "thứ sáu", "thứ bảy"}

// SupportHoursView: giờ làm việc kèm trạng thái lúc này, cho đầu trang chat.
type SupportHoursView struct {
	model.SupportHours
	Text    string `json:"text"` // "8:00 - 17:30, thứ hai - thứ bảy"
	OpenNow bool   `json:"open_now"`
	// NextOpen: lần mở cửa kế tiếp khi đang ngoài giờ, ví dụ "8:00 sáng mai", "8:00 thứ hai".
	NextOpen string `json:"next_open"`
}

func hhmm(min int) string { return fmt.Sprintf("%d:%02d", min/60, min%60) }

func validHours(h model.SupportHours) bool {
	return h.OpenMin >= 0 && h.CloseMin <= 24*60 && h.OpenMin < h.CloseMin && h.Days > 0 && h.Days < 1<<7
}

// daysText: "thứ hai - thứ bảy" khi các ngày liền nhau, còn lại liệt kê.
func daysText(mask int) string {
	order := []int{1, 2, 3, 4, 5, 6, 0}
	var on []int
	for _, d := range order {
		if mask&(1<<d) != 0 {
			on = append(on, d)
		}
	}
	if len(on) == 7 {
		return "mọi ngày"
	}
	run := true
	for i := 1; i < len(on); i++ {
		if (on[i-1]+1)%7 != on[i] {
			run = false
		}
	}
	if run && len(on) > 2 {
		return weekdayVN[on[0]] + " - " + weekdayVN[on[len(on)-1]]
	}
	out := ""
	for i, d := range on {
		if i > 0 {
			out += ", "
		}
		out += weekdayVN[d]
	}
	return out
}

func hoursView(h model.SupportHours, now time.Time) SupportHoursView {
	v := SupportHoursView{SupportHours: h, Text: hhmm(h.OpenMin) + " - " + hhmm(h.CloseMin) + ", " + daysText(h.Days)}
	t := now.In(VN)
	min := t.Hour()*60 + t.Minute()
	if h.Days&(1<<int(t.Weekday())) != 0 && min >= h.OpenMin && min < h.CloseMin {
		v.OpenNow = true
		return v
	}
	for add := 0; add <= 7; add++ {
		d := t.AddDate(0, 0, add)
		if h.Days&(1<<int(d.Weekday())) == 0 || (add == 0 && min >= h.OpenMin) {
			continue
		}
		switch add {
		case 0:
			v.NextOpen = hhmm(h.OpenMin) + " hôm nay"
		case 1:
			v.NextOpen = hhmm(h.OpenMin) + " sáng mai"
		default:
			v.NextOpen = hhmm(h.OpenMin) + " " + weekdayVN[d.Weekday()]
		}
		return v
	}
	return v
}
