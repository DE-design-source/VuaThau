package tests

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/model"
)

// 24/12/2026 (HS-00036 lệch 7 m): hồ sơ chatbot ghi, ảnh nào đọc được toạ độ in trên ảnh thì lấy toạ độ đó, không thì
// toạ độ chatbot; toạ độ hồ sơ theo ảnh đạt đầu tiên.
func TestInboxLogPhotoStampCoord(t *testing.T) {
	t.Parallel()
	imgs := map[string][]byte{"m/1.jpg": bigPhoto(t, 24301), "m/2.jpg": bigPhoto(t, 24302)}
	stamps := fakeStamp{}
	h := sha256.Sum256(imgs["m/1.jpg"])
	stamps[hex.EncodeToString(h[:])] = "Chủ nhật, 15 Tháng 11,2026 12:44\n669 Đ. Đỗ Xuân Hợp\n10.800358°N, 106.780340°E"
	now := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond).Format(time.RFC3339Nano)
	log := map[string]any{
		"id": "aaaaaaaa-0000-4000-8000-000000002430", "conversation_id": "cccccccc-0000-4000-8000-000000002430",
		"created_at": now, "updated_at": now,
		"fields": []map[string]string{
			{"key": "dia_chi", "value": "669 Đỗ Xuân Hợp, Phước Long, Hồ Chí Minh"},
			{"key": "nha_thau", "value": "Xây dựng Phước Long"},
			{"key": "toa_do", "value": "10.800367°N, 106.780272°E"},
		},
		"contact": map[string]any{"id": "dddddddd-0000-4000-8000-000000002430", "name": "CTV Toạ Độ", "phone": "0901234430", "profile_fields": map[string]any{}},
		"images":  []map[string]string{{"key": "m/1.jpg", "mime": "image/jpeg"}, {"key": "m/2.jpg", "mime": "image/jpeg"}},
		"videos":  []map[string]string{},
	}
	empty := func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /integrations/vuathau/project-logs", func(w http.ResponseWriter, r *http.Request) {
		items := []any{}
		if r.URL.Query().Get("after_id") == "" {
			items = append(items, log)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
	})
	mux.HandleFunc("GET /integrations/vuathau/photo-messages", empty)
	mux.HandleFunc("GET /integrations/vuathau/contacts", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"items": map[string]any{}})
	})
	mux.HandleFunc("GET /integrations/vuathau/media", func(w http.ResponseWriter, r *http.Request) {
		b, ok := imgs[r.URL.Query().Get("key")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	src, err := inbox.NewAPI(inbox.APIConfig{BaseURL: srv.URL, Key: uniKey})
	if err != nil {
		t.Fatal(err)
	}
	e := newTestEnv(t, func(s *envSettings) { s.inbox = src; s.ocr = stamps })
	admin := e.staff(t, model.RoleAdmin)
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/inbox/sync", admin.AccessToken, nil), http.StatusOK)
	hid := roOne[int64](t, e, `SELECT id FROM houses WHERE ext_id = 'aaaaaaaa-0000-4000-8000-000000002430'`)
	for i, want := range [][2]float64{{10.800358, 106.780340}, {10.800367, 106.780272}} {
		var lat, lng float64
		if err := e.db.QueryRow(t.Context(), `SELECT lat, lng FROM photos WHERE house_id = $1 ORDER BY id OFFSET $2 LIMIT 1`, hid, i).Scan(&lat, &lng); err != nil {
			t.Fatal(err)
		}
		if lat != want[0] || lng != want[1] {
			t.Fatalf("ảnh %d: %v, %v; muốn %v", i+1, lat, lng, want)
		}
	}
	if !roOne[bool](t, e, `SELECT lat = 10.800358 AND lng = 106.780340 FROM houses WHERE id = $1`, hid) {
		t.Fatal("toạ độ hồ sơ phải theo ảnh đạt đầu tiên (toạ độ in trên ảnh)")
	}
}
