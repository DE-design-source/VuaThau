package repository

import "testing"

func TestHouseIDQuery(t *testing.T) {
	for q, want := range map[string]int64{
		"HS-02229": 2229, "HS2229": 2229, "hs-2229": 2229, "#2229": 2229, "2229": 2229, " Hs 02229 ": 2229, "HS#7": 7,
	} {
		if n, ok := HouseIDQuery(q); !ok || n != want {
			t.Errorf("%q = %d, %v; muốn %d", q, n, ok, want)
		}
	}
	for _, q := range []string{"", "HS", "Hà Nội", "hs-abc", "12 Lê Lợi", "1234567890", "+84901", "hsa12"} {
		if n, ok := HouseIDQuery(q); ok {
			t.Errorf("%q không phải mã hồ sơ, được %d", q, n)
		}
	}
}
