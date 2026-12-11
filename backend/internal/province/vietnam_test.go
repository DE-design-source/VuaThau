package province

import "testing"

func TestInVietnam(t *testing.T) {
	cases := []struct {
		name     string
		lat, lng float64
		want     bool
	}{
		{"TP. Hồ Chí Minh", 10.776, 106.700, true},
		{"Hà Nội", 21.028, 105.854, true},
		{"Phú Quốc", 10.227, 103.967, true},
		{"Côn Đảo", 8.683, 106.607, true},
		{"Phnom Penh (Campuchia)", 11.556, 104.928, false},
		{"Svay Rieng (Campuchia, sát biên giới)", 11.087, 105.799, false},
		{"Kampot (Campuchia)", 10.610, 104.181, false},
		{"Viêng Chăn (Lào)", 17.975, 102.633, false},
		{"Bangkok: ngoài khung bao", 13.756, 100.502, false},
		{"Quảng Châu: ngoài khung bao", 23.129, 113.264, false},
		{"0,0", 0, 0, false},
	}
	for _, c := range cases {
		for range 2 { // lần 2 đọc từ bộ nhớ đệm
			if got := InVietnam(c.lat, c.lng); got != c.want {
				t.Errorf("%s: InVietnam(%v, %v) = %v, muốn %v", c.name, c.lat, c.lng, got, c.want)
			}
		}
	}
}

func BenchmarkInVietnamCold(b *testing.B) {
	for i := range b.N {
		clear(vnCache)
		InVietnam(10.776+float64(i%100)*0.001, 106.7)
	}
}
