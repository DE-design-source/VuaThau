package tests

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// postLog: gửi nhật ký như app (các ô chữ trước, file sau).
func (e *testEnv) postLog(t *testing.T, pid int64, tok string, fields [][2]string, names []string, files [][]byte) apiResp {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, f := range fields {
		_ = w.WriteField(f[0], f[1])
	}
	for i, b := range files {
		fw, _ := w.CreateFormFile("files", names[i])
		_, _ = fw.Write(b)
	}
	_ = w.Close()
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/v1/nt/projects/%d/logs", e.srv.URL, pid), &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tok)
	return e.send(t, req)
}

// Mạng yếu: app (cũ) gửi ảnh trước (tạo nhật ký) rồi từng video với ô "log". Từ 29/12/2026 không nhận video:
// trả lại đúng nhật ký đó (app không gửi lại mãi), không thêm video, nhật ký giữ nguyên.
func TestNhaThauLogAppendVideo(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	login := func(phone, company string) string {
		t.Helper()
		expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/nt", admin.AccessToken, map[string]string{"phone": phone, "name": "A", "company": company}), http.StatusOK)
		r := e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": phone})
		expectStatus(t, r, http.StatusOK)
		var d struct {
			AccessToken string `json:"access_token"`
		}
		decodeData(t, r, &d)
		return d.AccessToken
	}
	tok, other := login(e.newPhone(), "Xây dựng Một"), login(e.newPhone(), "Xây dựng Hai")
	project := func(tok string) int64 {
		t.Helper()
		r := e.do(t, http.MethodPost, "/api/v1/nt/projects", tok, map[string]string{"name": "Nhà phố Gò Vấp", "address": "12 Quang Trung, Gò Vấp"})
		expectStatus(t, r, http.StatusCreated)
		var cp struct {
			Project struct {
				ID int64 `json:"id"`
			} `json:"project"`
		}
		decodeData(t, r, &cp)
		return cp.Project.ID
	}
	pid, otherPid := project(tok), project(other)
	type logRes struct {
		Log struct {
			ID int64 `json:"id"`
		} `json:"log"`
		Photos int `json:"photos"`
		Videos int `json:"videos"`
	}

	r := e.postLog(t, pid, tok, [][2]string{{"note", "Đổ bê tông sàn"}}, []string{"nhat-ky-1.jpg"}, [][]byte{photo(t, 9901)})
	expectStatus(t, r, http.StatusCreated)
	var first logRes
	decodeData(t, r, &first)
	lid := first.Log.ID
	if lid == 0 || first.Photos != 1 {
		t.Fatalf("nhật ký ảnh: %s", r.Raw)
	}

	video := fakeVideo(99, 4096)
	into := [][2]string{{"log", fmt.Sprint(lid)}}
	r = e.postLog(t, pid, tok, into, []string{"video-1.mp4"}, [][]byte{video})
	expectStatus(t, r, http.StatusCreated)
	var added logRes
	decodeData(t, r, &added)
	if added.Log.ID != lid || added.Videos != 0 {
		t.Fatalf("thêm video vào nhật ký: %s", r.Raw)
	}
	// gửi lại đúng video đó (app không nhận được trả lời): vẫn trả nhật ký, không lỗi
	r = e.postLog(t, pid, tok, into, []string{"video-1.mp4"}, [][]byte{video})
	expectStatus(t, r, http.StatusCreated)
	decodeData(t, r, &added)
	if added.Log.ID != lid {
		t.Fatalf("gửi lại video: %s", r.Raw)
	}
	// nhật ký của dự án khác / nhà thầu khác: không thêm được
	expectStatus(t, e.postLog(t, otherPid, other, into, []string{"video-2.mp4"}, [][]byte{fakeVideo(98, 4096)}), http.StatusNotFound)

	var det struct {
		Logs []struct {
			ID    int64  `json:"id"`
			Note  string `json:"note"`
			Media []struct {
				Kind string `json:"kind"`
			} `json:"media"`
		} `json:"logs"`
	}
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/nt/projects/%d", pid), tok, nil), &det)
	if len(det.Logs) != 1 || det.Logs[0].ID != lid || len(det.Logs[0].Media) != 1 || det.Logs[0].Note != "Đổ bê tông sàn" {
		t.Fatalf("nhật ký sau khi thêm video: %+v", det.Logs)
	}
}

// CTV tạo hồ sơ, app hết giờ chờ dù máy chủ đã lưu xong: gửi lại đúng lô đó kèm cùng request_id trả về hồ sơ đã
// tạo (không thêm ảnh, không tạo hồ sơ mới). Không có request_id / request_id khác / CTV khác: ảnh trùng vẫn bị từ chối.
func TestCreateHouseRetryAfterTimeout(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV mạng yếu")
	files := [][]byte{photo(t, 9801), photo(t, 9802)}
	create := func(tok, requestID string) uploadRes {
		t.Helper()
		fields := map[string]string{"meta": cameraMeta(2, 10.80)}
		if requestID != "" {
			fields["request_id"] = requestID
		}
		r := e.upload(t, "/api/v1/houses", tok, "files", files, fields)
		var up uploadRes
		decodeData(t, r, &up)
		return up
	}
	first := create(ctv.AccessToken, "req-1")
	if first.HouseID == nil || first.Added != 2 {
		t.Fatalf("tạo hồ sơ: %+v", first)
	}
	again := create(ctv.AccessToken, "req-1")
	if again.HouseID == nil || *again.HouseID != *first.HouseID || again.Added != 0 {
		t.Fatalf("gửi lại lô tạo hồ sơ: %+v", again)
	}
	for _, c := range []struct {
		tok, req string
	}{{ctv.AccessToken, ""}, {ctv.AccessToken, "req-2"}, {e.register(t, "CTV khác").AccessToken, "req-1"}} {
		if up := create(c.tok, c.req); up.HouseID != nil {
			t.Fatalf("request_id %q: ảnh trùng phải bị từ chối: %+v", c.req, up)
		}
	}
	var det struct {
		Photos []struct {
			ID int64 `json:"id"`
		} `json:"photos"`
	}
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", *first.HouseID), ctv.AccessToken, nil), &det)
	if len(det.Photos) != 2 {
		t.Fatalf("hồ sơ phải còn đúng 2 ảnh, có %d", len(det.Photos))
	}
}
