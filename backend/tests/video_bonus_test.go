package tests

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// Bỏ video (29/12/2026), bỏ cả thưởng video cho hồ sơ cũ (chị Phương 30/12/2026: 5 ảnh 35.000đ, trên 5 ảnh chỉ chụp
// ngoài 35.000đ, chụp trong + ngoài 50.000đ): hồ sơ cũ có video tính như không có video, kể cả khi admin đổi loại chụp.
// /config báo app thưởng video = 0.
func TestNoVideoBonus(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV có video")
	admin := e.staff(t, model.RoleAdmin)
	ctx := context.Background()

	submit := func(seed uint64, n int, old bool) int64 {
		t.Helper()
		files := make([][]byte, n)
		for i := range files {
			files[i] = photo(t, seed+uint64(i))
		}
		r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", files, map[string]string{"meta": cameraMeta(n, 10.5+float64(seed%100)/100)})
		expectStatus(t, r, http.StatusCreated)
		var up uploadRes
		decodeData(t, r, &up)
		if old {
			e.oldVideo(t, *up.HouseID, fakeVideo(seed, 50_000), "video/mp4") // video quay từ trước khi bỏ
		} else {
			r = e.uploadVideos(t, fmt.Sprintf("/api/v1/houses/%d/videos", *up.HouseID), ctv.AccessToken, []string{"quay.mp4"}, [][]byte{fakeVideo(seed, 50_000)})
			expectStatus(t, r, http.StatusOK)
		}
		r = e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d", *up.HouseID), ctv.AccessToken, map[string]any{
			"address": "12 Lê Lợi", "floors": 3, "stage": model.Stages[1], "contractor_name": "Xây dựng ABC",
			"contractor_phone": fmt.Sprintf("09012%05d", seed), "submit": true,
		})
		expectStatus(t, r, http.StatusOK)
		return *up.HouseID
	}
	amount := func(id int64) int64 {
		var a int64
		if err := e.db.QueryRow(ctx, `SELECT amount FROM houses WHERE id = $1`, id).Scan(&a); err != nil {
			t.Fatal(err)
		}
		return a
	}

	oldHouse := submit(9700, 6, true)
	newHouse := submit(9710, 6, false)
	if a, b := amount(oldHouse), amount(newHouse); a != 50000 || b != 50000 {
		t.Fatalf("hồ sơ cũ có video %d, hồ sơ mới gửi video %d (đều muốn 50.000)", a, b)
	}

	var d struct {
		Pay        int64 `json:"pay"`
		VideoBonus int64 `json:"video_bonus"`
	}
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", oldHouse), admin.AccessToken, nil), &d)
	if d.Pay != 50000 || d.VideoBonus != 0 {
		t.Fatalf("chi tiết hồ sơ cũ: %+v", d)
	}
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/scope", oldHouse), admin.AccessToken,
		map[string]string{"scope": model.ScopeOut}), http.StatusOK)
	if a := amount(oldHouse); a != 35000 {
		t.Fatalf("hồ sơ cũ chỉ chụp ngoài: %d (muốn 35.000)", a)
	}

	var cfg struct {
		VideoBonus int64 `json:"video_bonus"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/config", "", nil), &cfg)
	if cfg.VideoBonus != 0 {
		t.Fatalf("config video_bonus: %d", cfg.VideoBonus)
	}
}
