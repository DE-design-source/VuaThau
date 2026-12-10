package service

import (
	"testing"
	"time"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

func TestMapVisible(t *testing.T) {
	rej := repository.MapPoint{Status: model.StatusRejected}
	ok := repository.MapPoint{Status: "da_duyet"}
	if mapVisible(rej, "") || mapVisible(rej, "da_duyet") {
		t.Fatal("hồ sơ bị từ chối không được lên bản đồ")
	}
	if !mapVisible(rej, model.StatusRejected) {
		t.Fatal("lọc đúng trạng thái Từ chối thì vẫn hiện")
	}
	if !mapVisible(ok, "") {
		t.Fatal("hồ sơ đã duyệt phải hiện")
	}
}

func TestAddrKey(t *testing.T) {
	if a, b := addrKey("Bùi Điển, KP 46"), addrKey("bui dien,  Khu phố 46"); a == "" || a != b {
		t.Fatalf("addrKey khác nhau: %q, %q", a, b)
	}
	if addrKey("Số 5") != "" || addrKey("") != "" {
		t.Fatal("địa chỉ quá ngắn không dùng để gộp")
	}
}

func TestOneCardPerGroup(t *testing.T) {
	day := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	ps := []repository.MapPoint{
		// 3 lần chụp "Bùi Điển, Khu phố 46" cùng CTV, vị trí tra từ địa chỉ (không có trong SiteInfo)
		{ID: 1303, CTVID: 7, Address: "Bùi Điển, Khu phố 46", Lat: 10.7, Lng: 106.6, Approx: true, At: day.Add(2 * time.Hour)},
		{ID: 1300, CTVID: 7, Address: "Bùi Điển, KP 46", Lat: 10.7, Lng: 106.6, Approx: true, At: day.Add(time.Hour)},
		{ID: 1298, CTVID: 7, Address: "bùi điển, khu phố 46", Lat: 10.7, Lng: 106.6, Approx: true, At: day},
		// cùng địa chỉ nhưng CTV khác: công trình khác
		{ID: 1290, CTVID: 8, Address: "Bùi Điển, Khu phố 46", Lat: 10.7, Lng: 106.6, Approx: true, At: day},
		// cùng CTV, cùng địa chỉ: GPS cách xa 1 km là công trình khác; GPS cách vài mét là cùng công trình
		{ID: 1280, CTVID: 7, Address: "Bùi Điển, Khu phố 46", Lat: 10.709, Lng: 106.6, At: day},
		{ID: 1279, CTVID: 7, Address: "Bùi Điển, Khu phố 46", Lat: 10.7, Lng: 106.6001, At: day},
		// GPS cùng công trình (SiteInfo.Near), khác địa chỉ / CTV
		{ID: 1200, CTVID: 9, Address: "12 Lê Lợi", Lat: 11, Lng: 107, At: day},
		{ID: 1100, CTVID: 10, Address: "Lê Lợi, phường 3", Lat: 11, Lng: 107, At: day.Add(-time.Hour)},
	}
	idx := map[int64]SiteInfo{1200: {Near: []int64{1100, 999}}, 1100: {Near: []int64{1200}}}
	group := siteGroups(ps, idx)
	got := oneCardPerGroup(ps, group, func(int) bool { return true })
	want := map[int64]int{1303: 4, 1290: 1, 1280: 1, 1200: 2}
	if len(got) != len(want) {
		t.Fatalf("got %d cards %+v, want %v", len(got), got, want)
	}
	for _, p := range got {
		if n, ok := want[p.ID]; !ok || n != p.Captures {
			t.Errorf("card %d: captures %d, want %v", p.ID, p.Captures, want)
		}
		if !p.LastAt.Equal(p.At) {
			t.Errorf("card %d: LastAt %v, want %v", p.ID, p.LastAt, p.At)
		}
	}
	if got[0].ID != 1303 {
		t.Errorf("giữ thứ tự danh sách: thẻ đầu %d", got[0].ID)
	}
	// Lọc (keep): lần chụp gần nhất không hiện thì giữ lần chụp gần nhất còn hiện, đếm số đang hiện
	got = oneCardPerGroup(ps, group, func(i int) bool { return ps[i].ID != 1303 })
	if got[0].ID != 1300 || got[0].Captures != 3 {
		t.Errorf("got %+v, want 1300 với 3 lần chụp", got[0])
	}
	// Cùng CTV + cùng địa chỉ nhưng khác tỉnh: công trình khác
	pv := []repository.MapPoint{
		{ID: 2, CTVID: 7, Province: "VN79", Address: "12 Lê Lợi", Lat: 10.7, Lng: 106.6, Approx: true},
		{ID: 1, CTVID: 7, Province: "VN46", Address: "12 Lê Lợi", Lat: 10.7, Lng: 106.6, Approx: true},
	}
	if got := oneCardPerGroup(pv, siteGroups(pv, nil), func(int) bool { return true }); len(got) != 2 {
		t.Errorf("khác tỉnh: got %+v", got)
	}
}
