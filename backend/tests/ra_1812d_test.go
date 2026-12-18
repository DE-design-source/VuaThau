package tests

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// Góp ý 18/12/2026: admin xoay ảnh chụp ngang. Lưu góc, ảnh trả ra (admin, CTV, cỡ thẻ) đã xoay; file gốc giữ nguyên.
func TestRotatePhoto(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV xoay ảnh")
	admin := e.staff(t, model.RoleAdmin)
	kt := e.staff(t, model.RoleKetoan)
	id := e.newHouse(t, ctv, 5, 18420, 12.18)
	var pid int64
	var sha string
	if err := e.db.QueryRow(context.Background(), `SELECT id, sha256 FROM photos WHERE house_id = $1 ORDER BY id LIMIT 1`, id).Scan(&pid, &sha); err != nil {
		t.Fatal(err)
	}
	size := func(tok, q string) (int, int) {
		t.Helper()
		g := e.getRaw(t, fmt.Sprintf("/api/v1/photos/%d%s", pid, q), tok)
		cfg, _, err := image.DecodeConfig(bytes.NewReader(g.Raw))
		if g.Status != http.StatusOK || err != nil {
			t.Fatalf("xem ảnh%s: %d %v", q, g.Status, err)
		}
		return cfg.Width, cfg.Height
	}
	w0, h0 := size(admin.AccessToken, "")
	cw0, ch0 := size(ctv.AccessToken, "?size=card")
	if w0 == h0 || cw0 == ch0 {
		t.Fatalf("ảnh thử phải không vuông: %dx%d, %dx%d", w0, h0, cw0, ch0)
	}
	path := fmt.Sprintf("/api/v1/houses/%d/photos/%d/rotate", id, pid)
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, map[string]any{"deg": 90}), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodPost, path, ctv.AccessToken, map[string]any{"deg": 90}), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodPost, path, admin.AccessToken, map[string]any{"deg": 45}), http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/photos/%d/rotate", id+1000, pid), admin.AccessToken,
		map[string]any{"deg": 90}), http.StatusNotFound)
	expectStatus(t, e.do(t, http.MethodPost, path, admin.AccessToken, map[string]any{"deg": 90}), http.StatusOK)

	var rot int
	var sha2 string
	_ = e.db.QueryRow(context.Background(), `SELECT rotate, sha256 FROM photos WHERE id = $1`, pid).Scan(&rot, &sha2)
	if rot != 90 || sha2 != sha {
		t.Fatalf("sau xoay: góc %d, sha đổi %v", rot, sha2 != sha)
	}
	if w, h := size(admin.AccessToken, "?r=90"); w != h0 || h != w0 {
		t.Fatalf("admin xem ảnh xoay: %dx%d (trước %dx%d)", w, h, w0, h0)
	}
	if w, h := size(ctv.AccessToken, "?size=card"); w != ch0 || h != cw0 {
		t.Fatalf("CTV xem ảnh thẻ xoay: %dx%d (trước %dx%d)", w, h, cw0, ch0)
	}
	// cộng dồn: 90 + 180 + 90 = 360 -> về 0
	expectStatus(t, e.do(t, http.MethodPost, path, admin.AccessToken, map[string]any{"deg": 180}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPost, path, admin.AccessToken, map[string]any{"deg": 90}), http.StatusOK)
	_ = e.db.QueryRow(context.Background(), `SELECT rotate FROM photos WHERE id = $1`, pid).Scan(&rot)
	if rot != 0 {
		t.Fatalf("xoay đủ vòng: góc %d", rot)
	}
	if w, h := size(admin.AccessToken, ""); w != w0 || h != h0 {
		t.Fatalf("xoay đủ vòng: %dx%d", w, h)
	}
}
