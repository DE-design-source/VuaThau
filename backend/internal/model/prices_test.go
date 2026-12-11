package model

import "testing"

// Bảng giá lúc gửi duyệt: hồ sơ đã gửi tính theo giá cũ; nil (hồ sơ trước bản sửa) dùng giá hiện tại.
func TestWithPrices(t *testing.T) {
	old := DefaultSettings
	now := old
	now.PriceMin, now.PriceMore, now.PriceOut, now.VideoBonus, now.MinPhotos = 40000, 70000, 40000, 20000, 6
	snap := old.Prices()

	if got := now.WithPrices(nil); got != now {
		t.Fatalf("nil: %+v", got)
	}
	if got := now.WithPrices(&PriceSet{}); got != now {
		t.Fatalf("bảng giá rỗng: %+v", got)
	}
	st := now.WithPrices(&snap)
	if st.AmountFor(6, ScopeBoth) != 50000 || st.AmountFor(5, ScopeBoth) != 35000 || st.AmountFor(6, ScopeOut) != 35000 ||
		st.WithVideo(50000, 1) != 60000 {
		t.Fatalf("giá cũ: %+v", st)
	}
	if st.DupDays != now.DupDays || st.PayMin != now.PayMin {
		t.Fatalf("cấu hình khác giá phải giữ: %+v", st)
	}
}
