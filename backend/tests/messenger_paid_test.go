package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Đối chiếu Messenger: gom tin báo trả tiền theo CTV, chỉ admin / kế toán xem, không đổi gì trong hệ thống.
func TestMessengerPaid(t *testing.T) {
	t.Parallel()
	const contact = "dddddddd-0000-4000-8000-000000000001"
	img := bigPhoto(t, 9950)
	base := fakeUniInbox(t, img)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /integrations/vuathau/payment-messages", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+uniKey || r.URL.Query().Get("since") == "" {
			http.Error(w, "x", http.StatusUnauthorized)
			return
		}
		who := map[string]string{"id": contact, "name": "Nguyễn Văn API", "phone": "0901234999"}
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{
			{"id": "m1", "conversation_id": "c", "sent_at": "2026-11-20T03:00:00Z", "sender": "agent", "text": "Đã chuyển khoản 350.000đ cho anh rồi ạ", "contact": who,
				"images": []map[string]string{{"key": "media/a.jpg", "mime": "image/jpeg"}}},
			{"id": "m2", "conversation_id": "c", "sent_at": "2026-11-21T03:00:00Z", "sender": "customer", "text": "Bao giờ thanh toán tiếp ạ?", "contact": who, "images": []any{}},
			{"id": "m3", "conversation_id": "d", "sent_at": "2026-11-22T03:00:00Z", "sender": "customer", "text": "thanh toán", "contact": map[string]string{
				"id": "dddddddd-0000-4000-8000-000000000009", "name": "Người lạ", "phone": ""}, "images": []any{}},
		}})
	})
	mux.Handle("/", base.Config.Handler)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	src, err := inbox.NewAPI(inbox.APIConfig{BaseURL: srv.URL, Key: uniKey})
	if err != nil {
		t.Fatal(err)
	}
	e := newTestEnv(t, func(s *envSettings) { s.inbox = src })
	admin, kt, sale := e.staff(t, model.RoleAdmin), e.staff(t, model.RoleKetoan), e.staff(t, model.RoleSale)
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/inbox/sync", admin.AccessToken, nil), http.StatusOK)
	var before string
	if err := e.db.QueryRow(t.Context(), `SELECT string_agg(id || status || updated_at::text, ',') || (SELECT count(*) FROM batches)::text FROM houses`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	// CTV đổi tên trên app: trang hiện tên app là tên chính, tên Messenger kèm theo
	if _, err := e.db.Exec(t.Context(), `UPDATE users SET name = 'Nguyễn Vinh' WHERE inbox_contact = $1`, contact); err != nil {
		t.Fatal(err)
	}
	for i, tok := range []string{admin.AccessToken, kt.AccessToken, kt.AccessToken} {
		path := "/api/v1/accounting/messenger?from=2026-11-01"
		if i == 2 {
			path += "&fresh=1" // lần 2 dùng tin đã đọc, lần 3 đọc lại: kết quả như nhau
		}
		r := e.do(t, http.MethodGet, path, tok, nil)
		expectStatus(t, r, http.StatusOK)
		var d service.MessengerPaidData
		decodeData(t, r, &d)
		if len(d.Rows) != 2 || d.CTVs != 1 || d.Rows[0].CTVID == 0 || d.Rows[0].Sure != 1 || d.Rows[0].Waiting != 1 || d.Rows[0].Tags[0] != "CTV" || d.Rows[1].CTVID != 0 {
			t.Fatalf("%s", r.Raw)
		}
		if d.Rows[0].Name != "Nguyễn Vinh" || d.Rows[0].MessengerName != "Nguyễn Văn API" || d.Rows[1].Name != "Người lạ" || d.Rows[1].MessengerName != "" {
			t.Fatalf("tên: %s", r.Raw)
		}
		m := d.Rows[0].Messages
		if len(m) != 2 || m[0].Level != service.PaidNot || m[1].Level != service.PaidSure || m[1].Amounts[0] != "350.000đ" || m[1].Images[0] != "media/a.jpg" {
			t.Fatalf("tin: %+v", m)
		}
	}
	if g := e.getRaw(t, "/api/v1/accounting/messenger/image?key=media/a.jpg", kt.AccessToken); g.Status != 200 || g.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("ảnh: %d", g.Status)
	}
	if g := e.getRaw(t, "/api/v1/accounting/messenger/image?key=khac", kt.AccessToken); g.Status != http.StatusNotFound {
		t.Fatalf("ảnh lạ: %d", g.Status)
	}
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/accounting/messenger", sale.AccessToken, nil), http.StatusForbidden)
	var after string
	if err := e.db.QueryRow(t.Context(), `SELECT string_agg(id || status || updated_at::text, ',') || (SELECT count(*) FROM batches)::text FROM houses`).Scan(&after); err != nil || after != before {
		t.Fatalf("dữ liệu bị đổi: %v", err)
	}
}

// Câu SQL của UniInbox (packages/core/src/integrations/vuathau.ts, PAYMENT_TEXT): thử trên Postgres thật.
func TestPaymentTextRegex(t *testing.T) {
	t.Parallel()
	const re = `(thanh ?to[aá]n|thanh ?toán|chuy[eể]n ?kho[aả]n|chuy[eể]n ?ti[eề]n|nh[aậ]n (được |duoc |dc |đc )?(ti[eề]n|l[uư][oơ]ng|ck)|bi[eê]n ?lai|[dđ][aã] (tr[aả]|ck|bank|chuy[eể]n|nh[aậ]n)|(^|[^[:alnum:]])(ck|bill|banking)([^[:alnum:]]|$))`
	db := newDB(t)
	for text, want := range map[string]bool{
		"Đã Chuyển Khoản cho anh": true, "da chuyen khoan": true, "ck rồi nha": true, "Em NHẬN ĐƯỢC TIỀN rồi": true, "gửi bill cho em": true,
		"thanh toan": true, "check giúp em": false, "chào anh": false, "ảnh công trình 12 Lê Lợi": false, "nhận tiền": true,
	} {
		var got bool
		if err := db.QueryRow(t.Context(), `SELECT lower(translate(normalize($1::text, NFC), $3, $4)) ~ $2`, text, re, "ÀÁẢÃẠẬÊỂỀƯĐƠỢ", "àáảãạậêểềưđơợ").Scan(&got); err != nil || got != want {
			t.Errorf("%q: %v, cần %v (%v)", text, got, want, err)
		}
	}
}
