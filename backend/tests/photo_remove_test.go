package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"vuathau/backend/internal/model"
)

// Admin xoá ảnh không đạt (03/12/2026): bắt buộc lý do, tính lại tiền hồ sơ chưa chi, không xoá ảnh cuối,
// ảnh đã xoá không nộp lại được, CTV không gọi được.
func TestAdminRemovePhoto(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV xoá ảnh")
	admin := e.staff(t, model.RoleAdmin)
	ctx := context.Background()

	id := e.newHouse(t, ctv, 6, 9800, 10.71)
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
	remove := func(tok string, pid int64, reason string) apiResp {
		return e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/photos/%d/remove", id, pid), tok, map[string]string{"reason": reason})
	}
	if a := amount(); a != 50000 {
		t.Fatalf("6 ảnh: %d", a)
	}
	ps := photos()
	expectStatus(t, remove(ctv.AccessToken, ps[0], "mờ"), http.StatusForbidden)
	expectStatus(t, remove(admin.AccessToken, ps[0], "  "), http.StatusBadRequest)

	expectStatus(t, remove(admin.AccessToken, ps[0], "Ảnh mờ"), http.StatusOK)
	if a, n := amount(), len(photos()); a != 35000 || n != 5 {
		t.Fatalf("còn %d ảnh, tiền %d (muốn 5 ảnh, 35.000)", n, a)
	}
	expectStatus(t, remove(admin.AccessToken, ps[0], "lần 2"), http.StatusNotFound)

	// đã duyệt, chưa chi: vẫn tính lại
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/review", id), admin.AccessToken, map[string]string{"action": "duyet"}), http.StatusOK)
	expectStatus(t, remove(admin.AccessToken, ps[1], "Không phải công trình"), http.StatusOK)
	if a := amount(); a != 0 {
		t.Fatalf("4 ảnh: tiền %d (muốn 0)", a)
	}
	var logs int
	_ = e.db.QueryRow(ctx, `SELECT COUNT(*) FROM house_logs WHERE house_id = $1 AND action = 'Admin xoá ảnh không đạt'`, id).Scan(&logs)
	if logs != 2 {
		t.Fatalf("lịch sử: %d dòng", logs)
	}

	// không xoá ảnh cuối cùng
	rest := photos()
	for _, pid := range rest[:len(rest)-1] {
		expectStatus(t, remove(admin.AccessToken, pid, "bỏ"), http.StatusOK)
	}
	expectStatus(t, remove(admin.AccessToken, rest[len(rest)-1], "bỏ"), http.StatusBadRequest)

	// ảnh đã xoá không nộp lại được
	r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{photo(t, 9800)}, map[string]string{"meta": cameraMeta(1, 10.81)})
	if !strings.Contains(string(r.Raw), "admin xoá") {
		t.Fatalf("nộp lại ảnh đã xoá: %s", r.Raw)
	}
}
