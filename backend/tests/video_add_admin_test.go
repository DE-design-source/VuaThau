package tests

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// Admin thêm video vào hồ sơ đã gửi (10/12/2026): CTV không gọi được, file không phải video bị bỏ,
// tiền hồ sơ chờ duyệt cộng thưởng video, ghi lịch sử.
func TestAdminAddVideos(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV admin thêm video")
	admin := e.staff(t, model.RoleAdmin)
	ctx := context.Background()

	id := e.newHouse(t, ctv, 6, 9950, 10.74)
	amount := func() int64 {
		var a int64
		if err := e.db.QueryRow(ctx, `SELECT amount FROM houses WHERE id = $1`, id).Scan(&a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	before := amount()
	path := fmt.Sprintf("/api/v1/houses/%d/videos/admin", id)

	expectStatus(t, e.uploadVideos(t, path, ctv.AccessToken, []string{"a.mp4"}, [][]byte{fakeVideo(9950, 50_000)}), http.StatusForbidden)

	r := e.uploadVideos(t, path, admin.AccessToken, []string{"a.mp4", "rac.mp4"}, [][]byte{fakeVideo(9951, 50_000), make([]byte, 300_000)})
	expectStatus(t, r, http.StatusOK)
	var res struct {
		Added    int      `json:"added"`
		Messages []string `json:"messages"`
	}
	decodeData(t, r, &res)
	if res.Added != 1 || len(res.Messages) != 1 {
		t.Fatalf("thêm video: %s", r.Raw)
	}
	var videos, logs int
	_ = e.db.QueryRow(ctx, `SELECT COUNT(*) FROM videos WHERE house_id = $1`, id).Scan(&videos)
	_ = e.db.QueryRow(ctx, `SELECT COUNT(*) FROM house_logs WHERE house_id = $1 AND action = 'Admin thêm video'`, id).Scan(&logs)
	if videos != 1 || logs != 1 {
		t.Fatalf("video %d, lịch sử %d", videos, logs)
	}
	if a := amount(); a != before+model.DefaultSettings.VideoBonus {
		t.Fatalf("tiền sau thêm video %d, muốn %d + thưởng %d", a, before, model.DefaultSettings.VideoBonus)
	}
}
