package tests

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/model"
)

// Đồng bộ Messenger đọc lùi 24 giờ (10/12/2026): hồ sơ tới trễ (giờ cập nhật trước con trỏ) vẫn được nhập,
// 1 hồ sơ lỗi ảnh không chặn hồ sơ sau và được thử lại, đồng bộ lại không tải lại ảnh đã nhập.
func TestInboxLookback(t *testing.T) {
	t.Parallel()
	src := &fakeInbox{images: map[string][]byte{}}
	e := newTestEnv(t, func(s *envSettings) { s.inbox = src })
	admin := e.staff(t, model.RoleAdmin)
	ctx := context.Background()
	sync := func() {
		t.Helper()
		expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/inbox/sync", admin.AccessToken, nil), http.StatusOK)
	}
	has := func(ext string) bool { // đã vào hàng duyệt
		var n int
		_ = e.db.QueryRow(ctx, `SELECT count(*) FROM houses WHERE ext_id = $1 AND status <> 'nhap'`, ext).Scan(&n)
		return n == 1
	}
	sortLogs := func() {
		src.mu.Lock()
		slices.SortFunc(src.logs, func(a, b inbox.Log) int { return a.UpdatedAt.Compare(b.UpdatedAt) })
		src.mu.Unlock()
	}

	ctv := inbox.Contact{ID: "55555555-aaaa-4bbb-8ccc-000000000005", Name: "Phạm Trễ", Phone: "0905000555"}
	src.add(t, "lb-1", ctv, 8100, 5, site("10 Trần Phú, Đà Nẵng", "0911000001", "16.0600°N, 108.2200°E"))
	src.add(t, "lb-broken", ctv, 8200, 5, site("20 Trần Phú, Đà Nẵng", "0911000002", "16.0700°N, 108.2300°E"))
	src.add(t, "lb-3", ctv, 8300, 5, site("30 Trần Phú, Đà Nẵng", "0911000003", "16.0800°N, 108.2400°E"))
	src.mu.Lock()
	broken := src.images["media/lb-broken-2.jpg"]
	delete(src.images, "media/lb-broken-2.jpg") // 1 ảnh chưa tải được bên UniInbox
	src.mu.Unlock()

	sync()
	if !has("lb-1") || has("lb-broken") || !has("lb-3") {
		t.Fatalf("hồ sơ lỗi chặn hồ sơ sau: lb-1=%v lb-broken=%v lb-3=%v", has("lb-1"), has("lb-broken"), has("lb-3"))
	}

	// ảnh tải lại được + 1 hồ sơ tới trễ: giờ cập nhật trước con trỏ (đã qua lb-3)
	src.mu.Lock()
	src.images["media/lb-broken-2.jpg"] = broken
	src.mu.Unlock()
	src.add(t, "lb-late", ctv, 8400, 5, site("40 Trần Phú, Đà Nẵng", "0911000004", "16.0900°N, 108.2500°E"))
	src.mu.Lock()
	src.logs[len(src.logs)-1].UpdatedAt = src.logs[0].UpdatedAt.Add(-time.Hour)
	src.mu.Unlock()
	sortLogs()

	sync()
	if !has("lb-broken") || !has("lb-late") {
		t.Fatalf("chưa thử lại / chưa đọc lùi: lb-broken=%v lb-late=%v", has("lb-broken"), has("lb-late"))
	}
	var photos, seen int
	_ = e.db.QueryRow(ctx, `SELECT count(*) FROM photos p JOIN houses h ON h.id = p.house_id WHERE h.ext_id LIKE 'lb-%'`).Scan(&photos)
	_ = e.db.QueryRow(ctx, `SELECT count(*) FROM inbox_media WHERE k LIKE 'media/lb-%'`).Scan(&seen)
	if photos != 20 || seen != 20 {
		t.Fatalf("ảnh %d, đã ghi nhận %d (muốn 20, 20)", photos, seen)
	}

	// đồng bộ lại: không cần tải ảnh nào (xoá file bên nguồn vẫn không lỗi, không đổi gì)
	src.mu.Lock()
	src.images = map[string][]byte{}
	src.mu.Unlock()
	r := e.do(t, http.MethodPost, "/api/v1/admin/inbox/sync", admin.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var st struct {
		Error string `json:"error"`
	}
	decodeData(t, r, &st)
	if st.Error != "" {
		t.Fatalf("đồng bộ lại vẫn tải ảnh đã nhập: %s", st.Error)
	}
}
