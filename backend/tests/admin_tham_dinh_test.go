package tests

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// rawPost: gửi nội dung thô (ghi âm) với Content-Type riêng.
func rawPost(t *testing.T, e *testEnv, path, tok, body, ctype string) apiResp {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, e.srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", ctype)
	return e.send(t, req)
}

// Góp ý 17/12/2026 (anh Hưng): admin và thẩm định viên chấm phiếu ngay ở trang công trình (admin thấy đủ thông tin);
// menu Thẩm định chỉ hiện công trình đã chấm: thẩm định viên thấy phiếu của mình, admin thấy của mọi người.
func TestMenuThamDinh(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV có tiền")
	admin := e.staff(t, model.RoleAdmin)
	td1 := e.staff(t, model.RoleThamDinh)
	td2 := e.staff(t, model.RoleThamDinh)
	ketoan := e.staff(t, model.RoleKetoan)
	h1 := e.newHouse(t, ctv, 5, 9600, 10.87)
	h2 := e.newHouse(t, ctv, 5, 9700, 10.89)
	h3 := e.newHouse(t, ctv, 5, 9800, 10.91)
	sheet := func(id int64) string { return fmt.Sprintf("/api/v1/houses/%d/appraisal", id) }

	// admin chấm ở trang công trình, vẫn thấy tiền
	type detail struct {
		Pay int64 `json:"pay"`
	}
	var full detail
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", h1), admin.AccessToken, nil), &full)
	if full.Pay == 0 {
		t.Fatalf("admin phải thấy tiền hồ sơ: %+v", full)
	}
	expectStatus(t, e.do(t, http.MethodGet, sheet(h1), admin.AccessToken, nil), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPut, sheet(h1), admin.AccessToken, map[string]any{"scores": map[string]int{"mep": 3}, "note": "Tường đẹp"}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPut, sheet(h2), td1.AccessToken, map[string]any{"scores": map[string]int{"mep": 4}}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPut, sheet(h3), td2.AccessToken, map[string]any{"scores": map[string]int{"mep": 2}}), http.StatusOK)
	var sum service.AppraisalSummary
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d/appraisals", h1), admin.AccessToken, nil), &sum)
	if len(sum.Rows) != 1 || sum.Rows[0].Scores["mep"] != 3 || sum.Rows[0].Note != "Tường đẹp" {
		t.Fatalf("phiếu admin chấm: %+v", sum.Rows)
	}
	expectStatus(t, e.do(t, http.MethodGet, sheet(h1), ketoan.AccessToken, nil), http.StatusForbidden)

	ids := func(tok, query string) []int64 {
		t.Helper()
		var list struct {
			Rows   []model.House  `json:"rows"`
			Found  int            `json:"found"`
			Counts map[string]int `json:"counts"`
		}
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/houses"+query, tok, nil), &list)
		out := []int64{}
		for _, h := range list.Rows {
			out = append(out, h.ID)
		}
		total := 0
		for _, n := range list.Counts {
			total += n
		}
		if list.Found != len(out) || total != len(out) {
			t.Fatalf("số đếm lệch danh sách %s: found %d, chip %d, dòng %d", query, list.Found, total, len(out))
		}
		return out
	}
	same := func(got, want []int64) bool {
		if len(got) != len(want) {
			return false
		}
		for _, w := range want {
			if !slices.Contains(got, w) {
				return false
			}
		}
		return true
	}
	if got := ids(admin.AccessToken, "?appraised=1"); !same(got, []int64{h1, h2, h3}) {
		t.Fatalf("admin: menu Thẩm định phải có cả 3 công trình đã chấm, được %v", got)
	}
	if got := ids(td1.AccessToken, "?appraised=1"); !same(got, []int64{h2}) {
		t.Fatalf("thẩm định viên 1 chỉ thấy công trình mình chấm (%d), được %v", h2, got)
	}
	if got := ids(td2.AccessToken, "?appraised=1"); !same(got, []int64{h3}) {
		t.Fatalf("thẩm định viên 2 chỉ thấy công trình mình chấm (%d), được %v", h3, got)
	}
	if got := ids(td1.AccessToken, ""); len(got) != 3 {
		t.Fatalf("menu Công trình của thẩm định viên vẫn hiện hết, được %v", got)
	}
	// kế toán gửi appraised=1 không bị lọc
	if got := ids(ketoan.AccessToken, "?appraised=1"); len(got) != 3 {
		t.Fatalf("kế toán không dùng bộ lọc này, được %v", got)
	}
	// lọc "Chưa chấm" (25/12/2026): chỉ hồ sơ admin đã duyệt chưa có phiếu; chờ duyệt (h5), nháp không có
	h4 := e.newHouse(t, ctv, 5, 9900, 10.93)
	h5 := e.newHouse(t, ctv, 5, 9950, 10.95)
	if _, err := e.db.Exec(context.Background(), `INSERT INTO houses (ctv_id, status) VALUES ($1, 'nhap')`, ctv.User.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(context.Background(), `UPDATE houses SET status = 'da_duyet' WHERE id IN ($1, $2)`, h3, h4); err != nil {
		t.Fatal(err)
	}
	if got := ids(admin.AccessToken, "?appraised=1&phieu=chua"); !same(got, []int64{h4}) {
		t.Fatalf("admin chưa chấm: chỉ %d (không có %d chờ duyệt), được %v", h4, h5, got)
	}
	if got := ids(td1.AccessToken, "?appraised=1&phieu=chua"); !same(got, []int64{h3, h4}) {
		t.Fatalf("thẩm định viên 1 chưa chấm: %v", got)
	}
	if got := ids(ketoan.AccessToken, "?phieu=chua"); len(got) < 4 {
		t.Fatalf("phieu=chua không kèm appraised=1 thì không lọc, được %v", got)
	}
	// chưa bật AI chép lời
	expectStatus(t, rawPost(t, e, "/api/v1/appraisal/transcribe", admin.AccessToken, "abc", "audio/webm"), http.StatusServiceUnavailable)
}

type fakeNoteAI struct{ mime, audio string }

func (f *fakeNoteAI) Transcribe(_ context.Context, audio []byte, mime string) (string, error) {
	f.mime, f.audio = mime, string(audio)
	return "Bê tông cột tầng 2 còn rỗ.", nil
}

func TestChepLoiGhiChuThamDinh(t *testing.T) {
	t.Parallel()
	f := &fakeNoteAI{}
	e := newTestEnv(t, func(s *envSettings) { s.noteAI = f })
	admin := e.staff(t, model.RoleAdmin)
	td := e.staff(t, model.RoleThamDinh)
	sale := e.staff(t, model.RoleSale)
	const p = "/api/v1/appraisal/transcribe"

	r := rawPost(t, e, p, admin.AccessToken, "giong-noi", "audio/webm;codecs=opus")
	expectStatus(t, r, http.StatusOK)
	var out struct {
		Text string `json:"text"`
	}
	decodeData(t, r, &out)
	if out.Text != "Bê tông cột tầng 2 còn rỗ." || f.mime != "audio/webm" || f.audio != "giong-noi" {
		t.Fatalf("chép lời: %+v, AI nhận %q %q", out, f.mime, f.audio)
	}
	expectStatus(t, rawPost(t, e, p, td.AccessToken, "x", "audio/aac"), http.StatusOK)

	// không phải ghi âm, trống, quá dài
	expectStatus(t, rawPost(t, e, p, td.AccessToken, "x", "text/plain"), http.StatusBadRequest)
	expectStatus(t, rawPost(t, e, p, td.AccessToken, "", "audio/webm"), http.StatusBadRequest)
	expectStatus(t, rawPost(t, e, p, td.AccessToken, strings.Repeat("a", service.MaxNoteAudio+1), "audio/webm"), http.StatusBadRequest)

	// sale không dùng được
	expectStatus(t, rawPost(t, e, p, sale.AccessToken, "x", "audio/webm"), http.StatusForbidden)
}
