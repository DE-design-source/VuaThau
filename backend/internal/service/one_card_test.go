package service

import "testing"

func TestOneCardPerSite(t *testing.T) {
	idx := map[int64]SiteInfo{
		1147: {LastID: 1148}, 1148: {LastID: 1148}, // cùng công trình: chỉ giữ lần chụp gần nhất
		10: {LastID: 11}, // lần gần nhất (11) không có trong danh sách (đang lọc): giữ 10
	}
	got := oneCardPerSite([]int64{1147, 1148, 10, 5}, func(p *int64) int64 { return *p }, idx)
	want := []int64{1148, 10, 5}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestRatingOf(t *testing.T) {
	for _, c := range []struct {
		in   any
		want int
	}{{4.0, 4}, {2.0, 2}, {"3", 3}, {"3 sao", 3}, {"★★", 2}, {nil, 0}, {7.0, 4}, {"", 0}} {
		if got := ratingOf(c.in); got != c.want {
			t.Errorf("ratingOf(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}
