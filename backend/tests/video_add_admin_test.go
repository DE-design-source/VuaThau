package tests

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// Admin thêm video vào hồ sơ đã gửi: từ 29/12/2026 không nhận video nữa. CTV vẫn không gọi được; admin gọi
// được 200 nhưng không thêm video, không ghi lịch sử, tiền hồ sơ giữ nguyên.
func TestAdminAddVideosOff(t *testing.T) {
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

	r := e.uploadVideos(t, path, admin.AccessToken, []string{"a.mp4"}, [][]byte{fakeVideo(9951, 50_000)})
	expectStatus(t, r, http.StatusOK)
	var res struct {
		Added    int      `json:"added"`
		Messages []string `json:"messages"`
	}
	decodeData(t, r, &res)
	if res.Added != 0 || len(res.Messages) != 1 {
		t.Fatalf("thêm video: %s", r.Raw)
	}
	var logs int
	_ = e.db.QueryRow(ctx, `SELECT COUNT(*) FROM house_logs WHERE house_id = $1 AND action = 'Admin thêm video'`, id).Scan(&logs)
	if n := e.countVideos(t, id); n != 0 || logs != 0 {
		t.Fatalf("video %d, lịch sử %d", n, logs)
	}
	if a := amount(); a != before {
		t.Fatalf("tiền đổi %d -> %d", before, a)
	}
}
