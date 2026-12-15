package service

import (
	"testing"
	"time"

	"vuathau/backend/internal/repository"
)

// Ngày thi công tính theo ngày Việt Nam: đầu giờ sáng (UTC còn là hôm trước) đã sang ngày mới.
func TestNTDays(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	fin := day(12)
	for _, c := range []struct {
		start time.Time
		fin   *time.Time
		now   time.Time
		want  int
	}{
		{day(10), nil, time.Date(2026, 12, 10, 23, 30, 0, 0, VN), 1},
		{day(10), nil, time.Date(2026, 12, 11, 0, 30, 0, 0, VN), 2},
		{day(10), nil, time.Date(2026, 12, 11, 6, 0, 0, 0, VN).UTC(), 2},
		{day(10), &fin, time.Date(2026, 12, 20, 9, 0, 0, 0, VN), 3},
		{day(14), &fin, time.Date(2026, 12, 20, 9, 0, 0, 0, VN), 1},
	} {
		if got := ntDays(&repository.NTProject{StartedOn: c.start, FinishedOn: c.fin}, c.now); got != c.want {
			t.Errorf("bắt đầu %v, xong %v, lúc %v: %d, muốn %d", c.start, c.fin, c.now, got, c.want)
		}
	}
}

func TestStreetOf(t *testing.T) {
	for _, c := range [][3]string{
		{"20 Nguyễn Thiện Thành, Phường Thủ Thiêm, Thành phố Thủ Đức, TP. Hồ Chí Minh", "Phường An Khánh", "20 Nguyễn Thiện Thành"},
		{"12 Xa lộ Hà Nội, Thảo Điền, TP.HCM", "Phường Thảo Điền", "12 Xa lộ Hà Nội"},
		{"Xa lộ Hà Nội, P.2, Q.9", "Phường An Khánh", "Xa lộ Hà Nội"},
		{"Lô 5, 7 Lê Lợi, Đà Nẵng", "Phường Hải Châu", "Lô 5, 7 Lê Lợi"},
		{"Phường An Khánh, TP. Hồ Chí Minh", "Phường An Khánh", ""},
	} {
		if got := streetOf(c[0], c[1]); got != c[2] {
			t.Errorf("%q: %q, muốn %q", c[0], got, c[2])
		}
	}
}
