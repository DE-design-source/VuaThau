package service

import (
	"testing"
	"time"

	"vuathau/backend/internal/model"
)

func TestSupportHoursView(t *testing.T) {
	h := model.DefaultSupportHours
	cases := []struct {
		at   time.Time
		open bool
		next string
	}{
		{time.Date(2026, 12, 26, 9, 0, 0, 0, VN), true, ""},                // thứ bảy trong giờ
		{time.Date(2026, 12, 26, 17, 30, 0, 0, VN), false, "8:00 thứ hai"}, // thứ bảy hết giờ, chủ nhật nghỉ
		{time.Date(2026, 12, 24, 6, 0, 0, 0, VN), false, "8:00 hôm nay"},
		{time.Date(2026, 12, 24, 22, 0, 0, 0, VN), false, "8:00 sáng mai"},
	}
	for _, c := range cases {
		v := hoursView(h, c.at)
		if v.OpenNow != c.open || v.NextOpen != c.next {
			t.Errorf("%v: %+v", c.at, v)
		}
	}
	if got := daysText(0b0101010); got != "thứ hai, thứ tư, thứ sáu" {
		t.Errorf("daysText: %q", got)
	}
}
