package service

import (
	"context"
	"fmt"
	"testing"

	"vuathau/backend/internal/repository"
)

type coverSites struct{}

func (coverSites) ContractorSites(context.Context, string) ([]NTSite, error) { return nil, nil }
func (coverSites) PublicPhotoURL(pid int64) string                           { return fmt.Sprintf("/p/%d", pid) }

// Ảnh bìa dự án từ công trình CTV: ảnh nhật ký (có thể chụp qua cửa sổ) nhường cho ảnh hồ sơ CTV được AI chấm tốt;
// ảnh dự án nhà thầu tự đăng luôn giữ.
func TestNTCovers(t *testing.T) {
	id := func(v int64) *int64 { return &v }
	ps := []repository.NTProject{
		{ID: 1, Cover: id(10), HousePhoto: id(100), HouseRank: 80},                    // nhật ký, ảnh CTV tốt -> ảnh CTV
		{ID: 2, Cover: id(20), HousePhoto: id(200), HouseRank: 35},                    // ảnh CTV chưa chấm -> giữ nhật ký
		{ID: 3, Cover: id(30), HousePhoto: id(300), HouseRank: 90, CoverPinned: true}, // ảnh dự án tự đăng -> giữ
		{ID: 4, HousePhoto: id(400), HouseRank: 0},                                    // chưa có ảnh -> ảnh CTV
		{ID: 5, Cover: id(50)}, // tự đăng, không có hồ sơ CTV
	}
	(&NTService{sites: coverSites{}}).covers(ps)
	want := []struct {
		cover int64
		url   string
	}{{0, "/p/100"}, {20, ""}, {30, ""}, {0, "/p/400"}, {50, ""}}
	for i, w := range want {
		got := int64(0)
		if ps[i].Cover != nil {
			got = *ps[i].Cover
		}
		if got != w.cover || ps[i].CoverURL != w.url {
			t.Errorf("dự án %d: cover=%d url=%q, muốn cover=%d url=%q", ps[i].ID, got, ps[i].CoverURL, w.cover, w.url)
		}
	}
}
