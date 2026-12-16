package tests

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// adminTD: gọi API như tab Thẩm định của admin (gửi X-Web-View: thamdinh).
func adminTD(t *testing.T, e *testEnv, method, path, tok string, body string, ctype string) apiResp {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, rdr)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("X-Web-View", model.RoleThamDinh)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	return e.send(t, req)
}

// Góp ý 16/12/2026: admin có tab Thẩm định, chấm phiếu như thẩm định viên mà không thấy tiền; vẫn sửa được thông tin
// công trình (đường dẫn chỉ cho admin giữ quyền admin).
func TestAdminThamDinh(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV có tiền")
	admin := e.staff(t, model.RoleAdmin)
	ketoan := e.staff(t, model.RoleKetoan)
	hid := e.newHouse(t, ctv, 5, 9600, 10.87)
	path := fmt.Sprintf("/api/v1/houses/%d", hid)

	type detail struct {
		House model.House `json:"house"`
		Pay   int64       `json:"pay"`
	}
	var full, td detail
	decodeData(t, e.do(t, http.MethodGet, path, admin.AccessToken, nil), &full)
	if full.Pay == 0 {
		t.Fatalf("admin thường phải thấy tiền hồ sơ: %+v", full)
	}
	decodeData(t, adminTD(t, e, http.MethodGet, path, admin.AccessToken, "", ""), &td)
	if td.Pay != 0 || td.House.Amount != 0 || td.House.CTVBank != "" || td.House.CTVPhone != "" {
		t.Fatalf("tab Thẩm định còn tiền / tài khoản: %+v", td)
	}
	var list struct {
		Rows    []model.House    `json:"rows"`
		Amounts map[string]int64 `json:"amounts"`
	}
	decodeData(t, adminTD(t, e, http.MethodGet, "/api/v1/houses", admin.AccessToken, "", ""), &list)
	if len(list.Rows) == 0 || list.Rows[0].Amount != 0 || len(list.Amounts) != 0 {
		t.Fatalf("danh sách ở tab Thẩm định còn tiền: %+v", list)
	}

	// chấm phiếu: không có header là admin (không chấm), có header chấm được
	sheet := path + "/appraisal"
	expectStatus(t, e.do(t, http.MethodGet, sheet, admin.AccessToken, nil), http.StatusForbidden)
	expectStatus(t, adminTD(t, e, http.MethodPut, sheet, admin.AccessToken, `{"scores":{"mep":3},"note":"Tường đẹp"}`, "application/json"), http.StatusOK)
	var sum service.AppraisalSummary
	decodeData(t, e.do(t, http.MethodGet, path+"/appraisals", admin.AccessToken, nil), &sum)
	if len(sum.Rows) != 1 || sum.Rows[0].Scores["mep"] != 3 || sum.Rows[0].Note != "Tường đẹp" {
		t.Fatalf("phiếu admin chấm: %+v", sum.Rows)
	}

	// đường dẫn chỉ cho admin (sửa thông tin công trình) vẫn chạy với quyền admin
	expectStatus(t, adminTD(t, e, http.MethodPut, path+"/info", admin.AccessToken, `{"contractor_name":"Công ty Xây Dựng An"}`, "application/json"), http.StatusOK)
	// duyệt ở tab Thẩm định (đường dẫn chỉ admin, người kiểm duyệt): chạy với quyền admin, dấu bộ ảnh lấy từ bản không tiền
	var sig struct {
		MediaSig string      `json:"media_sig"`
		House    model.House `json:"house"`
	}
	decodeData(t, adminTD(t, e, http.MethodGet, path, admin.AccessToken, "", ""), &sig)
	if sig.MediaSig == "" || sig.House.Status != model.StatusPending {
		t.Fatalf("tab Thẩm định cần dấu bộ ảnh để duyệt: %+v", sig)
	}
	expectStatus(t, adminTD(t, e, http.MethodPost, path+"/review", admin.AccessToken, `{"action":"duyet","media_sig":"`+sig.MediaSig+`"}`, "application/json"), http.StatusOK)
	decodeData(t, e.do(t, http.MethodGet, path, admin.AccessToken, nil), &full)
	if full.House.Status != model.StatusApproved {
		t.Fatalf("duyệt ở tab Thẩm định: trạng thái %q", full.House.Status)
	}
	// /me không đổi vai trò
	var me struct {
		User model.User `json:"user"`
	}
	decodeData(t, adminTD(t, e, http.MethodGet, "/api/v1/me", admin.AccessToken, "", ""), &me)
	if me.User.Role != model.RoleAdmin {
		t.Fatalf("/me ở tab Thẩm định phải vẫn là admin, được %q", me.User.Role)
	}
	// vai trò khác gửi header không được gì thêm
	expectStatus(t, adminTD(t, e, http.MethodGet, sheet, ketoan.AccessToken, "", ""), http.StatusForbidden)
	// chưa bật AI chép lời
	expectStatus(t, adminTD(t, e, http.MethodPost, "/api/v1/appraisal/transcribe", admin.AccessToken, "abc", "audio/webm"), http.StatusServiceUnavailable)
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

	r := adminTD(t, e, http.MethodPost, p, admin.AccessToken, "giong-noi", "audio/webm;codecs=opus")
	expectStatus(t, r, http.StatusOK)
	var out struct {
		Text string `json:"text"`
	}
	decodeData(t, r, &out)
	if out.Text != "Bê tông cột tầng 2 còn rỗ." || f.mime != "audio/webm" || f.audio != "giong-noi" {
		t.Fatalf("chép lời: %+v, AI nhận %q %q", out, f.mime, f.audio)
	}
	expectStatus(t, adminTD(t, e, http.MethodPost, p, td.AccessToken, "x", "audio/ogg"), http.StatusOK)

	// không phải ghi âm, trống, quá dài
	expectStatus(t, adminTD(t, e, http.MethodPost, p, td.AccessToken, "x", "text/plain"), http.StatusBadRequest)
	expectStatus(t, adminTD(t, e, http.MethodPost, p, td.AccessToken, "", "audio/webm"), http.StatusBadRequest)
	expectStatus(t, adminTD(t, e, http.MethodPost, p, td.AccessToken, strings.Repeat("a", service.MaxNoteAudio+1), "audio/webm"), http.StatusBadRequest)

	// admin không ở tab Thẩm định, sale: không dùng được
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+p, strings.NewReader("x"))
	req.Header.Set("Authorization", "Bearer "+admin.AccessToken)
	req.Header.Set("Content-Type", "audio/webm")
	expectStatus(t, e.send(t, req), http.StatusForbidden)
	expectStatus(t, adminTD(t, e, http.MethodPost, p, sale.AccessToken, "x", "audio/webm"), http.StatusForbidden)
}
