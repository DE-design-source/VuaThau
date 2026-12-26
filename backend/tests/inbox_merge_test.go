package tests

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Ảnh lẻ (chatbot không ghi) gộp vào hồ sơ chatbot đã ghi khi cùng CTV, gửi cách ≤ 2 giờ, toạ độ in trên ảnh cách
// hồ sơ ≤ 20 m (10/12/2026; 150 m tới 25/12/2026). Ảnh xa hơn hoặc không có toạ độ vẫn thành hồ sơ "Chờ phân loại".
func TestInboxMergeLoose(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	at := func(d time.Duration) string { return now.Add(-d).Truncate(time.Millisecond).Format(time.RFC3339Nano) }
	contact := map[string]any{"id": "eeeeeeee-0000-4000-8000-0000000000bb", "name": "Gộp Thử", "phone": "0905111222",
		"profile_fields": map[string]any{}}
	imgs, stamps := map[string][]byte{}, fakeStamp{}
	put := func(k string, seed uint64, text string) {
		b := bigPhoto(t, seed)
		imgs[k] = b
		h := sha256.Sum256(b)
		stamps[hex.EncodeToString(h[:])] = text
	}
	logImages := []map[string]any{}
	for i, k := range []string{"g/l1.jpg", "g/l2.jpg", "g/l3.jpg", "g/l4.jpg", "g/l5.jpg"} {
		put(k, uint64(9300+i), "")
		logImages = append(logImages, map[string]any{"key": k, "mime": "image/jpeg", "sent_at": at(6 * time.Hour)})
	}
	put("g/near1.jpg", 9310, "10.799347°N, 106.736523°E") // cách hồ sơ ~10 m
	put("g/near2.jpg", 9311, "chữ nhiễu")                 // cùng đợt, không toạ độ: theo ảnh trước
	put("g/far.jpg", 9312, "10.830610°N, 106.759187°E")   // ~4 km: công trình khác
	put("g/mid.jpg", 9315, "10.799714°N, 106.736436°E")   // ~36 m (như HS-26353): công trình sát bên, không gộp
	imgs["g/v1.mp4"], imgs["g/v2.mp4"] = fakeVideo(9313, 50_000), fakeVideo(9314, 50_000)

	logs := []any{map[string]any{"id": "log-merge-1", "conversation_id": "cccccccc-0000-4000-8000-0000000000bb",
		"created_at": at(6 * time.Hour), "updated_at": at(6 * time.Hour),
		"fields": []map[string]string{{"key": "dia_chi", "value": "81 Đường Số 7, Thủ Đức"},
			{"key": "toa_do", "value": "10.799390°N, 106.736436°E"}, {"key": "sdt_nha_thau", "value": "0911777888"}},
		"contact": contact, "images": logImages, "videos": []any{}}}
	msg := func(id, sent string, vids []string, keys ...string) map[string]any {
		ims, vs := []map[string]string{}, []map[string]string{}
		for _, k := range keys {
			ims = append(ims, map[string]string{"key": k, "mime": "image/jpeg"})
		}
		for _, k := range vids {
			vs = append(vs, map[string]string{"key": k, "mime": "video/mp4"})
		}
		return map[string]any{"id": id, "conversation_id": "cccccccc-0000-4000-8000-0000000000bb", "sent_at": sent,
			"in_project_log": false, "contact": contact, "images": ims, "videos": vs}
	}
	msgs := []any{
		msg("bcbcbcbc-0000-4000-8000-000000000001", at(6*time.Hour+40*time.Minute), []string{"g/v1.mp4"}, "g/near1.jpg", "g/near2.jpg"),
		// chỉ có video, đợt riêng: gắn vào hồ sơ chatbot duy nhất của CTV ghi trong 2 giờ
		msg("bcbcbcbc-0000-4000-8000-000000000004", at(5*time.Hour+45*time.Minute), nil, "g/mid.jpg"),
		msg("bcbcbcbc-0000-4000-8000-000000000003", at(5*time.Hour), []string{"g/v2.mp4"}),
		msg("bcbcbcbc-0000-4000-8000-000000000002", at(4*time.Hour), nil, "g/far.jpg"),
	}
	mux := http.NewServeMux()
	page := func(items []any) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			out := items
			if r.URL.Query().Get("after_id") != "" {
				out = []any{}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": out})
		}
	}
	mux.HandleFunc("GET /integrations/vuathau/project-logs", page(logs))
	mux.HandleFunc("GET /integrations/vuathau/photo-messages", page(msgs))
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
	r := e.do(t, http.MethodPost, "/api/v1/admin/inbox/sync", admin.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var st service.SyncStatus
	decodeData(t, r, &st)
	if st.Error != "" {
		t.Fatalf("đồng bộ: %+v", st)
	}

	count := func(q string, args ...any) int {
		var n int
		if err := e.db.QueryRow(t.Context(), q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM photos p JOIN houses h ON h.id = p.house_id WHERE h.ext_id = 'log-merge-1'`); n != 7 {
		t.Fatalf("hồ sơ chatbot có %d ảnh (muốn 5 + 2 ảnh lẻ gộp vào)", n)
	}
	if n := count(`SELECT count(*) FROM videos v JOIN houses h ON h.id = v.house_id WHERE h.ext_id = 'log-merge-1'`); n != 2 {
		t.Fatalf("hồ sơ chatbot có %d video (muốn 2: video cùng đợt ảnh + video gửi riêng)", n)
	}
	if n := count(`SELECT count(*) FROM house_logs l JOIN houses h ON h.id = l.house_id WHERE h.ext_id = 'log-merge-1' AND l.note LIKE 'Gộp 2 ảnh Messenger%'`); n != 1 {
		t.Fatalf("lịch sử gộp: %d", n)
	}
	var loose []string
	rows, err := e.db.Query(t.Context(), `SELECT h.ext_id || ':' || (SELECT count(*) FROM photos p WHERE p.house_id = h.id) FROM houses h WHERE h.ext_id LIKE 'msg:%'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		loose = append(loose, s)
	}
	rows.Close()
	slices.Sort(loose)
	if len(loose) != 2 || !strings.HasSuffix(loose[0], "000000000002:1") || !strings.HasSuffix(loose[1], "000000000004:1") {
		t.Fatalf("ảnh xa (4 km) và ảnh cách 36 m phải thành 2 hồ sơ chờ phân loại: %v", loose)
	}

	// đồng bộ lại: không gộp / tạo thêm
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/inbox/sync", admin.AccessToken, nil), http.StatusOK)
	if n := count(`SELECT count(*) FROM photos p JOIN houses h ON h.id = p.house_id WHERE h.source = 'inbox'`); n != 9 {
		t.Fatalf("đồng bộ lại đổi số ảnh: %d", n)
	}
}
