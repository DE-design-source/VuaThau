package tests

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// Admin thêm ảnh vào hồ sơ (04/12/2026): CTV không gọi được, thêm lại được ảnh admin đã xoá nhầm,
// ảnh trùng vẫn bị chặn, tiền hồ sơ chờ duyệt tính lại, ghi lịch sử.
func TestAdminAddPhotos(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV thêm ảnh")
	admin := e.staff(t, model.RoleAdmin)
	ctx := context.Background()

	id := e.newHouse(t, ctv, 6, 9900, 10.73)
	amount := func() int64 {
		var a int64
		if err := e.db.QueryRow(ctx, `SELECT amount FROM houses WHERE id = $1`, id).Scan(&a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	photos := func() []int64 {
		var d struct {
			Photos []struct {
				ID int64 `json:"id"`
			} `json:"photos"`
		}
		decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", id), admin.AccessToken, nil), &d)
		out := []int64{}
		for _, p := range d.Photos {
			out = append(out, p.ID)
		}
		return out
	}
	add := func(tok string, seeds ...uint64) apiResp {
		files := [][]byte{}
		for _, s := range seeds {
			files = append(files, photo(t, s))
		}
		return e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos/admin", id), tok, "files", files, map[string]string{"meta": cameraMeta(len(seeds), 10.73)})
	}
	before := amount()

	ps := photos()
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/photos/%d/remove", id, ps[0]), admin.AccessToken,
		map[string]string{"reason": "xoá nhầm"}), http.StatusOK)
	if n := len(photos()); n != 5 {
		t.Fatalf("sau xoá: %d ảnh", n)
	}

	expectStatus(t, add(ctv.AccessToken, 9920), http.StatusForbidden)

	// thêm lại ảnh xoá nhầm + 1 ảnh mới; 1 ảnh đã có trong hồ sơ bị chặn trùng
	r := add(admin.AccessToken, 9900, 9920, 9901)
	expectStatus(t, r, http.StatusOK)
	var res struct {
		Added    int      `json:"added"`
		Messages []string `json:"messages"`
	}
	decodeData(t, r, &res)
	if res.Added != 2 || len(res.Messages) == 0 {
		t.Fatalf("thêm: %s", r.Raw)
	}
	if n := len(photos()); n != 7 {
		t.Fatalf("sau thêm: %d ảnh (muốn 7)", n)
	}
	if a := amount(); a < before {
		t.Fatalf("tiền sau thêm %d < ban đầu %d", a, before)
	}
	var logs int
	_ = e.db.QueryRow(ctx, `SELECT COUNT(*) FROM house_logs WHERE house_id = $1 AND action = 'Admin thêm ảnh'`, id).Scan(&logs)
	if logs != 1 {
		t.Fatalf("lịch sử: %d dòng", logs)
	}
}
