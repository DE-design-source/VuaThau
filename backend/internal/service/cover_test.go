package service

import (
	"slices"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// Ảnh AI chấm đại diện cao nhất lên đầu; chưa chấm thì bảng hiệu (có SĐT) không được làm ảnh đại diện.
func TestSortPhotosCoverFirst(t *testing.T) {
	ps := []model.Photo{
		{ID: 1, ExifTime: "2026-11-20 08:00", CoverScore: 2, CoverScored: true},
		{ID: 2, ExifTime: "2026-11-20 08:01", Masked: 1, CoverScore: 3, CoverScored: true},
		{ID: 3, ExifTime: "2026-11-20 08:02", CoverScore: 9, CoverScored: true},
		{ID: 4, ExifTime: "2026-11-20 08:03", CoverScore: 5, CoverScored: true},
	}
	sortPhotos(ps, "cover_first")
	got := []int64{ps[0].ID, ps[1].ID, ps[2].ID, ps[3].ID}
	want := []int64{3, 2, 1, 4}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	old := []model.Photo{{ID: 1, ExifTime: "2026-11-20 08:00"}, {ID: 2, ExifTime: "2026-11-20 08:01", Masked: 1}}
	sortPhotos(old, "cover_first")
	if old[0].ID != 1 {
		t.Fatalf("chưa chấm: ảnh bảng hiệu không được làm ảnh đại diện, got %d", old[0].ID)
	}
}

// Thứ tự: AI chấm tốt > chưa chấm > chưa chấm nhưng là bảng hiệu / nhiều chữ > AI chấm xấu > không phải công trình.
func TestCoverRank(t *testing.T) {
	no := false
	ps := []model.Photo{
		{ID: 1, CoverScore: 8, CoverScored: true},
		{ID: 2},
		{ID: 3, Masked: 1},
		{ID: 4, Masked: 1, TextMask: []byte(`[{"x":0,"y":0,"w":0.6,"h":0.5}]`)},
		{ID: 5, CoverScore: 0, CoverScored: true},
	}
	for i := 1; i < len(ps); i++ {
		if ps[i-1].CoverRank() <= ps[i].CoverRank() {
			t.Fatalf("ảnh %d (%d) phải hơn ảnh %d (%d)", ps[i-1].ID, ps[i-1].CoverRank(), ps[i].ID, ps[i].CoverRank())
		}
	}
	if r := (&model.Photo{IsSite: &no}).CoverRank(); r != 0 {
		t.Fatalf("không phải công trình: %d", r)
	}
	if r := (&model.Photo{CoverScore: 3, CoverScored: true}).CoverRank(); r >= model.CoverUnscored {
		t.Fatalf("AI chấm xấu phải thua ảnh chưa chấm: %d", r)
	}
}

// Lần chụp gần nhất chỉ có ảnh xấu: lấy ảnh tốt ở lần chụp khác của cùng công trình; có ảnh tốt thì giữ lần gần nhất.
func TestPickCovers(t *testing.T) {
	covers := map[int64]repository.Cover{10: {PhotoID: 100, Rank: 90}, 11: {PhotoID: 110, Rank: 20}, 20: {PhotoID: 200, Rank: 95}, 21: {PhotoID: 210, Rank: 60}}
	got := pickCovers([]int64{10, 11, 20, 30}, map[int64]int64{10: 11, 11: 11, 20: 21, 30: 30},
		map[int64][]int64{10: {11}, 11: {10}, 20: {21}}, covers)
	if got[10] != 100 || got[11] != 100 || got[20] != 210 {
		t.Fatalf("got %v", got)
	}
	if _, ok := got[30]; ok {
		t.Fatal("hồ sơ không có ảnh thì không có ảnh đại diện")
	}
}
