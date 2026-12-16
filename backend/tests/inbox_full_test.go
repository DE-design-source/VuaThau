package tests

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/model"
)

// Đối chiếu toàn bộ Messenger (16/12/2026): bot ghi nhật ký vài giây trước khi ảnh lưu xong; lượt đọc lúc đó thấy
// "chưa có ảnh" rồi con trỏ chạy qua quá khoảng đọc lùi, hồ sơ không bao giờ được nhập (19 hồ sơ 17/11-4/12).
// Lượt đối chiếu toàn bộ (mỗi 20 giờ) đọc lại từ đầu và nhập hồ sơ còn thiếu, không nhập trùng hồ sơ đã có.
func TestInboxFullSync(t *testing.T) {
	t.Parallel()
	src := &fakeInbox{images: map[string][]byte{}}
	e := newTestEnv(t, func(s *envSettings) { s.inbox = src })
	admin := e.staff(t, model.RoleAdmin)
	ctx := context.Background()
	sync := func() {
		t.Helper()
		expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/inbox/sync", admin.AccessToken, nil), http.StatusOK)
	}
	count := func(ext string) int {
		var n int
		_ = e.db.QueryRow(ctx, `SELECT count(*) FROM houses WHERE ext_id = $1 AND status <> 'nhap'`, ext).Scan(&n)
		return n
	}

	ctv := inbox.Contact{ID: "66666666-aaaa-4bbb-8ccc-000000000006", Name: "Sơn Trễ Ảnh", Phone: "0905000666"}
	src.add(t, "fs-late", ctv, 9100, 5, site("11 Lê Duẩn, Đà Nẵng", "0912000001", "16.0610°N, 108.2210°E"))
	src.add(t, "fs-next", ctv, 9200, 5, site("22 Lê Duẩn, Đà Nẵng", "0912000002", "16.0710°N, 108.2310°E"))
	src.mu.Lock()
	late := src.logs[0].Images
	src.logs[0].Images = nil                                          // ảnh chưa lưu xong lúc bot ghi nhật ký
	src.logs[1].UpdatedAt = src.logs[0].UpdatedAt.Add(48 * time.Hour) // hồ sơ sau: con trỏ vượt quá khoảng đọc lùi
	src.mu.Unlock()

	sync() // lần đầu: fs-late chưa có ảnh nên chưa thành hồ sơ
	if count("fs-late") != 0 || count("fs-next") != 1 {
		t.Fatalf("lượt đầu: fs-late=%d fs-next=%d", count("fs-late"), count("fs-next"))
	}

	src.mu.Lock()
	src.logs[0].Images = late // ảnh lưu xong, giờ cập nhật nhật ký không đổi
	slices.SortFunc(src.logs, func(a, b inbox.Log) int { return a.UpdatedAt.Compare(b.UpdatedAt) })
	src.mu.Unlock()
	// mốc lần đối chiếu gần nhất (lượt đầu của bản thử còn bận gỡ ảnh lẻ 1 lần nên chưa đối chiếu)
	fullAt := func(at time.Time) {
		t.Helper()
		if _, err := e.db.Exec(ctx, `INSERT INTO sync_state (k, v, at) VALUES ('inbox_full_at', $1, NOW())
			ON CONFLICT (k) DO UPDATE SET v = EXCLUDED.v`, at.Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
	}
	fullAt(time.Now())
	sync() // lượt thường: fs-late nằm trước con trỏ quá 24 giờ, chưa tới hạn đối chiếu
	if count("fs-late") != 0 {
		t.Fatal("lượt thường không đọc lại hồ sơ quá khoảng đọc lùi (kiểm sai kịch bản)")
	}

	fullAt(time.Now().Add(-21 * time.Hour)) // tới hạn đối chiếu toàn bộ
	sync()
	if count("fs-late") != 1 || count("fs-next") != 1 {
		t.Fatalf("đối chiếu toàn bộ: fs-late=%d fs-next=%d (muốn 1, 1)", count("fs-late"), count("fs-next"))
	}
	var photos int
	_ = e.db.QueryRow(ctx, `SELECT count(*) FROM photos p JOIN houses h ON h.id = p.house_id WHERE h.ext_id = 'fs-late'`).Scan(&photos)
	if photos != 5 {
		t.Fatalf("hồ sơ nhập bù có %d ảnh, muốn 5", photos)
	}
	var cur string
	_ = e.db.QueryRow(ctx, `SELECT v FROM sync_state WHERE k = 'inbox_cursor'`).Scan(&cur)
	if !strings.HasSuffix(cur, "|fs-next") {
		t.Fatalf("lượt đối chiếu làm đổi con trỏ lượt thường: %q", cur)
	}

	// tới hạn lần nữa: không nhập trùng
	fullAt(time.Now().Add(-21 * time.Hour))
	sync()
	if count("fs-late") != 1 || count("fs-next") != 1 {
		t.Fatalf("đối chiếu lần 2 nhập trùng: fs-late=%d fs-next=%d", count("fs-late"), count("fs-next"))
	}
}
