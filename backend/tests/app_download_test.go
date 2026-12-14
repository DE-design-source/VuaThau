package tests

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Trang /tai-app hiện tổng lượt tải; chỉ tính lần tải tới hết file.
func TestAppDownloadCount(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	page := func(ua string) string {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/tai-app", nil)
		req.Header.Set("User-Agent", ua)
		return string(e.sendRaw(t, req).Raw)
	}
	const android, iphone = "Mozilla/5.0 (Linux; Android 14)", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)"
	shown := func(n string) {
		t.Helper()
		for _, ua := range []string{android, android + " Zalo android/12", iphone} {
			p := page(ua)
			// số được ghi ngay sau khi gửi hết file nên có thể trễ một chút
			for end := time.Now().Add(5 * time.Second); !strings.Contains(p, "Số lượt tải app: <b>"+n+"</b>"); p = page(ua) {
				if time.Now().Before(end) {
					time.Sleep(20 * time.Millisecond)
					continue
				}
				t.Fatalf("%s: muốn %s lượt tải, trang: %s", ua, n, p[strings.Index(p, "<main>"):])
			}
		}
	}
	load := func(method, path, rng string, status int) {
		t.Helper()
		req, _ := http.NewRequest(method, e.srv.URL+path, nil)
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		_, _ = io.Copy(io.Discard, res.Body)
		if res.StatusCode != status {
			t.Fatalf("%s %s %q: %d, muốn %d", method, path, rng, res.StatusCode, status)
		}
	}

	if p := page(android); strings.Contains(p, "Số lượt tải app") {
		t.Fatal("chưa có bản app thì không hiện lượt tải")
	}
	dir, apk := filepath.Join(e.data, "app"), []byte(strings.Repeat("0123456789", 10))
	_ = os.MkdirAll(dir, 0o755)
	for _, n := range []string{"vuathau-nghiemthu-2.0.10-10.apk", "buildmap-1.0.1-2.apk"} {
		_ = os.WriteFile(filepath.Join(dir, n), apk, 0o644)
	}
	shown("0")

	load(http.MethodGet, "/tai-app/buildmap.apk", "", 200)
	shown("1")
	// không phải lượt tải: hỏi đầu file, tải dở, khoảng sai, chỉ xin vài byte cuối
	load(http.MethodHead, "/tai-app/buildmap.apk", "", 200)
	load(http.MethodGet, "/tai-app/buildmap.apk", "bytes=0-49", 206)
	load(http.MethodGet, "/tai-app/buildmap.apk", "bytes=999-", 416)
	load(http.MethodGet, "/tai-app/buildmap.apk", "bytes=-1", 206)
	shown("1")
	// tải nối tiếp phần còn lại: xong file thì tính 1 lượt
	load(http.MethodGet, "/tai-app/buildmap.apk", "bytes=50-", 206)
	shown("2")
	// link app cũ và bản mới hơn cộng chung
	load(http.MethodGet, "/tai-app/vuathau.apk", "", 200)
	_ = os.WriteFile(filepath.Join(dir, "buildmap-1.0.2-3.apk"), apk, 0o644)
	load(http.MethodGet, "/tai-app/buildmap.apk", "", 200)
	shown("4")

	var files int
	if err := e.db.QueryRow(t.Context(), `SELECT COUNT(*) FROM app_downloads`).Scan(&files); err != nil || files != 3 {
		t.Fatalf("mỗi phiên bản 1 dòng: %d %v", files, err)
	}
	if _, err := e.db.Exec(t.Context(), `UPDATE app_downloads SET count = 1234567 WHERE file = 'buildmap-1.0.2-3.apk'`); err != nil {
		t.Fatal(err)
	}
	shown("1.234.570")

	// Đếm hỏng thì vẫn tải được, trang vẫn mở, chỉ ẩn dòng lượt tải
	if _, err := e.db.Exec(t.Context(), `DROP TABLE app_downloads`); err != nil {
		t.Fatal(err)
	}
	load(http.MethodGet, "/tai-app/buildmap.apk", "", 200)
	if p := page(android); strings.Contains(p, "Số lượt tải app") || !strings.Contains(p, `href="/tai-app/buildmap.apk"`) || !strings.Contains(p, "</html>") {
		t.Fatalf("trang khi không đếm được: %s", p)
	}
}
