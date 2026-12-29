package tests

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Bỏ video (29/12/2026): app không quay video nữa, máy chủ không nhận video mới (trả 200, không thêm gì,
// để app cũ không gửi lại mãi). Video đã có trước đó vẫn xem / tua / xoá được như cũ.

// fakeVideo: n byte ngẫu nhiên, đầu file là hộp "ftyp" của MP4.
func fakeVideo(seed uint64, n int) []byte {
	rnd := rand.New(rand.NewPCG(seed, seed*3+1))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(rnd.IntN(256))
	}
	copy(b, []byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'})
	return b
}

// videoFile: ghi file video như dữ liệu cũ (<DATA_DIR>/video/<sha256>), trả sha256.
func (e *testEnv) videoFile(t *testing.T, b []byte) string {
	t.Helper()
	dir := filepath.Join(e.data, "video")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	sha := roSHA(b)
	if err := os.WriteFile(filepath.Join(dir, sha), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return sha
}

// oldVideo: video hồ sơ đã có từ trước khi bỏ video (file + dòng videos).
func (e *testEnv) oldVideo(t *testing.T, houseID int64, b []byte, mime string) int64 {
	t.Helper()
	sha := e.videoFile(t, b)
	var id int64
	if err := e.db.QueryRow(context.Background(), `INSERT INTO videos (house_id, sha256, mime, size) VALUES ($1, $2, $3, $4) RETURNING id`,
		houseID, sha, mime, len(b)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// uploadVideos: gửi multipart "files" với tên file + kiểu tuỳ ý.
func (e *testEnv) uploadVideos(t *testing.T, path, tok string, names []string, files [][]byte) apiResp {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for i, f := range files {
		fw, err := w.CreateFormFile("files", names[i])
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write(f)
	}
	_ = w.Close()
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tok)
	return e.send(t, req)
}

func (e *testEnv) countVideos(t *testing.T, houseID int64) int {
	t.Helper()
	var n int
	if err := e.db.QueryRow(context.Background(), `SELECT COUNT(*) FROM videos WHERE house_id = $1`, houseID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// App (cũ) gửi video: 200, không thêm, báo từng file; CTV khác / sale vẫn bị chặn như trước.
func TestVideoUploadOff(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV gửi video")
	other := e.register(t, "CTV khác")
	sale := e.staff(t, model.RoleSale)
	r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{photo(t, 9150), photo(t, 9151)}, map[string]string{"meta": cameraMeta(2, 10.8)})
	expectStatus(t, r, http.StatusCreated)
	var up uploadRes
	decodeData(t, r, &up)
	hid := *up.HouseID
	path := fmt.Sprintf("/api/v1/houses/%d/videos", hid)

	r = e.uploadVideos(t, path, ctv.AccessToken, []string{"quay-1.mp4", "quay-2.mov"}, [][]byte{fakeVideo(1, 300_000), fakeVideo(2, 120_000)})
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &up)
	if up.Added != 0 || len(up.Messages) != 2 || !strings.Contains(up.Messages[0], service.VideoOffMsg) || !strings.Contains(up.Message, "Không nhận video nữa") {
		t.Fatalf("gửi video: %s", r.Raw)
	}
	if n := e.countVideos(t, hid); n != 0 {
		t.Fatalf("vẫn lưu %d video", n)
	}
	if r := e.uploadVideos(t, path, other.AccessToken, []string{"a.mp4"}, [][]byte{fakeVideo(3, 1000)}); r.Status == http.StatusOK {
		t.Fatalf("CTV khác gọi được: %s", r.Raw)
	}
	if r := e.uploadVideos(t, path, sale.AccessToken, []string{"a.mp4"}, [][]byte{fakeVideo(4, 1000)}); r.Status != http.StatusForbidden {
		t.Fatalf("sale gọi được: %d", r.Status)
	}
}

// Video cũ: chi tiết vẫn có, link ký xem / tua được, link sai bị chặn, xoá được.
func TestOldVideos(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV có video cũ")
	admin := e.staff(t, model.RoleAdmin)

	r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{photo(t, 9100), photo(t, 9101)}, map[string]string{"meta": cameraMeta(2, 10.8)})
	expectStatus(t, r, http.StatusCreated)
	var up uploadRes
	decodeData(t, r, &up)
	hid := *up.HouseID
	path := fmt.Sprintf("/api/v1/houses/%d/videos", hid)

	v1, v2 := fakeVideo(1, 300_000), fakeVideo(2, 120_000)
	e.oldVideo(t, hid, v1, "video/mp4")
	e.oldVideo(t, hid, v2, "video/quicktime")

	var det service.HouseDetail
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", hid), admin.AccessToken, nil), &det)
	if len(det.Videos) != 2 || det.Videos[1].Mime != "video/quicktime" || det.Videos[0].Size != int64(len(v1)) || det.Valid != 2 {
		t.Fatalf("chi tiết: %+v valid=%d", det.Videos, det.Valid)
	}
	src := det.Videos[0].Src

	g := e.getRaw(t, src, "")
	if g.Status != http.StatusOK || !bytes.Equal(g.Raw, v1) {
		t.Fatalf("xem video: %d, %d byte", g.Status, len(g.Raw))
	}
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+src, nil)
	req.Header.Set("Range", "bytes=100-199")
	g = e.sendRaw(t, req)
	if g.Status != http.StatusPartialContent || !bytes.Equal(g.Raw, v1[100:200]) {
		t.Fatalf("tua video: %d, %d byte", g.Status, len(g.Raw))
	}
	for _, bad := range []string{
		src[:len(src)-1] + map[bool]string{true: "1", false: "0"}[strings.HasSuffix(src, "0")], // đổi ký tự cuối (luôn khác)
		strings.Replace(src, fmt.Sprintf("/videos/%d?", det.Videos[0].ID), fmt.Sprintf("/videos/%d?", det.Videos[1].ID), 1),
		fmt.Sprintf("/api/v1/videos/%d?e=%d&s=x", det.Videos[0].ID, time.Now().Add(-time.Hour).Unix()),
		fmt.Sprintf("/api/v1/videos/%d", det.Videos[0].ID),
	} {
		if g := e.getRaw(t, bad, ""); g.Status != http.StatusForbidden {
			t.Fatalf("link sai %s: %d", bad, g.Status)
		}
	}

	r = e.do(t, http.MethodDelete, fmt.Sprintf("%s/%d", path, det.Videos[1].ID), ctv.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", hid), ctv.AccessToken, nil), &det)
	if len(det.Videos) != 1 {
		t.Fatalf("sau xoá: %d video", len(det.Videos))
	}
}

// Messenger: log / tin có video không kéo video về nữa; ảnh vẫn kéo bình thường.
func TestInboxVideosIgnored(t *testing.T) {
	t.Parallel()
	src := &fakeInbox{images: map[string][]byte{}, videos: map[string][]string{}}
	e := newTestEnv(t, func(s *envSettings) { s.inbox = src })
	admin := e.staff(t, model.RoleAdmin)
	a := inbox.Contact{ID: "44444444-aaaa-4bbb-8ccc-000000000004", Name: "Nguyễn Văn V", Phone: "+84907777777"}

	src.mu.Lock()
	src.images["media/v2.mp4"] = fakeVideo(12, 60_000)
	src.mu.Unlock()
	src.add(t, "log-v2", a, 7100, 5, site("9 Lý Thường Kiệt, Huế", "0901112224", "16.463713°N, 107.590866°E"))
	src.mu.Lock()
	src.logs[len(src.logs)-1].Videos = []string{"media/v2.mp4"}
	src.mu.Unlock()
	r := e.do(t, http.MethodPost, "/api/v1/admin/inbox/sync", admin.AccessToken, nil)
	var st service.SyncStatus
	decodeData(t, r, &st)
	if st.Error != "" || st.Added != 1 {
		t.Fatalf("sync: %s", r.Raw)
	}
	var id int64
	if err := e.db.QueryRow(context.Background(), `SELECT id FROM houses WHERE ext_id = 'log-v2'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if n := e.countVideos(t, id); n != 0 {
		t.Fatalf("vẫn kéo %d video Messenger", n)
	}
}
