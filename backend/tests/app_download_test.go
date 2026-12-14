package tests

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vuathau/backend/internal/repository"
)

func withAppHook(url string) envOption { return func(s *envSettings) { s.appHook = url } }

// larkHook: webhook Lark giả, trả từng thẻ tin nhận được (tên ô -> giá trị, "title": tiêu đề).
// replies: câu trả lời cho các lần gọi đầu; hết thì báo thành công.
func larkHook(t *testing.T, replies ...string) (string, <-chan map[string]string) {
	t.Helper()
	cards, left := make(chan map[string]string, 50), make(chan string, len(replies))
	for _, r := range replies {
		left <- r
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case reply := <-left:
			_, _ = io.WriteString(w, reply)
			return
		default:
		}
		var m struct {
			MsgType string `json:"msg_type"`
			Card    struct {
				Header struct {
					Title struct{ Content string }
				}
				Elements []struct {
					Fields []struct {
						Text struct{ Content string }
					}
				}
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil || m.MsgType != "interactive" || len(m.Card.Elements) != 1 {
			t.Errorf("tin gửi Lark sai dạng: %+v %v", m, err)
		}
		card := map[string]string{"title": m.Card.Header.Title.Content}
		for _, e := range m.Card.Elements {
			for _, f := range e.Fields {
				name, value, _ := strings.Cut(f.Text.Content, "\n")
				card[strings.Trim(name, "*")] = value
			}
		}
		cards <- card
		_, _ = io.WriteString(w, `{"code":0,"msg":"success","data":{}}`)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/open-apis/bot/v2/hook/bi-mat", cards
}

func nextCard(t *testing.T, cards <-chan map[string]string) map[string]string {
	t.Helper()
	select {
	case c := <-cards:
		return c
	case <-time.After(10 * time.Second):
		t.Fatal("không có lời báo gửi vào Lark")
		return nil
	}
}

func noCard(t *testing.T, cards <-chan map[string]string) {
	t.Helper()
	select {
	case c := <-cards:
		t.Fatalf("không được báo: %v", c)
	case <-time.After(300 * time.Millisecond):
	}
}

func putAPK(t *testing.T, e *testEnv, names ...string) {
	t.Helper()
	dir := filepath.Join(e.data, "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(strings.Repeat("0123456789", 10)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func loadAPK(t *testing.T, e *testEnv, method, path string, status int, headers ...string) {
	t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != status || (method == http.MethodGet && status == 200 && len(body) != 100) {
		t.Fatalf("%s %s %v: %d, %d byte, muốn %d", method, path, headers, res.StatusCode, len(body), status)
	}
}

// Mỗi lượt tải xong app báo 1 tin vào Lark kèm số lượt; trang /tai-app không hiện số lượt nữa.
func TestAppDownloadNotify(t *testing.T) {
	t.Parallel()
	hook, cards := larkHook(t)
	e := newTestEnv(t, withAppHook(hook))
	putAPK(t, e, "vuathau-nghiemthu-2.0.10-10.apk", "buildmap-1.0.1-2.apk")
	const chrome = "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"

	before := time.Now().Add(-time.Second)
	loadAPK(t, e, http.MethodGet, "/tai-app/buildmap.apk?may=SM-A546E&android=14.0.0", 200, "User-Agent", chrome)
	c := nextCard(t, cards)
	want := map[string]string{"title": "Có người vừa tải app Vua Thầu Map", "Phiên bản": "1.0.1 (mã 2)", "Tổng lượt tải": "1", "Hôm nay": "1 lượt",
		"Riêng bản này": "1 lượt", "Dung lượng": "0,0 MB", "Thiết bị": "SM-A546E, Android 14", "Tải bằng": "Chrome", "Thời gian tải": "Dưới 1 giây"}
	for k, v := range want {
		if c[k] != v {
			t.Errorf("ô %q = %q, muốn %q", k, c[k], v)
		}
	}
	vn := time.FixedZone("ICT", 7*3600)
	clock, rest, _ := strings.Cut(c["Tải lúc"], ", ")
	if at, err := time.ParseInLocation("15:04:05 02/01/2006", clock+" "+rest[max(0, len(rest)-10):], vn); err != nil || at.Before(before.Truncate(time.Second)) || at.After(time.Now()) {
		t.Errorf("giờ tải %q: %v", c["Tải lúc"], err)
	}

	// không phải lượt tải: hỏi đầu file, tải dở, khoảng sai, chỉ xin vài byte cuối
	loadAPK(t, e, http.MethodHead, "/tai-app/buildmap.apk", 200)
	loadAPK(t, e, http.MethodGet, "/tai-app/buildmap.apk", 206, "Range", "bytes=0-49")
	loadAPK(t, e, http.MethodGet, "/tai-app/buildmap.apk", 416, "Range", "bytes=999-")
	loadAPK(t, e, http.MethodGet, "/tai-app/buildmap.apk", 206, "Range", "bytes=-1")
	noCard(t, cards)

	// tải nối tiếp phần còn lại: xong file thì tính 1 lượt, không biết cả lượt mất bao lâu
	loadAPK(t, e, http.MethodGet, "/tai-app/buildmap.apk", 206, "Range", "bytes=50-")
	if c = nextCard(t, cards); c["Tổng lượt tải"] != "2" || c["Thời gian tải"] != "" {
		t.Fatalf("tải nối tiếp: %v", c)
	}
	// link app cũ cộng chung vào tổng, đếm riêng theo phiên bản
	loadAPK(t, e, http.MethodGet, "/tai-app/vuathau.apk", 200)
	if c = nextCard(t, cards); c["title"] != "Có người vừa tải app Vua Thầu Map (app cũ)" || c["Phiên bản"] != "2.0.10 (mã 10)" ||
		c["Tổng lượt tải"] != "3" || c["Hôm nay"] != "3 lượt" || c["Riêng bản này"] != "1 lượt" {
		t.Fatalf("app cũ: %v", c)
	}

	for _, ua := range []string{"Mozilla/5.0 (Linux; Android 14)", "Mozilla/5.0 (Linux; Android 14) Zalo android/12", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)"} {
		req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/tai-app", nil)
		req.Header.Set("User-Agent", ua)
		if p := string(e.sendRaw(t, req).Raw); strings.Contains(strings.ToLower(p), "lượt tải") || !strings.Contains(p, "</html>") {
			t.Fatalf("%s: trang còn số lượt tải hoặc bị cắt: %s", ua, p)
		}
	}

	// Đếm hỏng thì vẫn tải được và vẫn báo
	if _, err := e.db.Exec(t.Context(), `DROP TABLE app_downloads`); err != nil {
		t.Fatal(err)
	}
	loadAPK(t, e, http.MethodGet, "/tai-app/buildmap.apk", 200)
	if c = nextCard(t, cards); c["Tổng lượt tải"] != "Chưa đọc được" || c["Hôm nay"] != "" {
		t.Fatalf("không đếm được: %v", c)
	}
}

// Lark từ chối 1 lần thì gửi lại; chưa cấu hình webhook thì vẫn tải và đếm bình thường.
func TestAppDownloadNotifyRetry(t *testing.T) {
	t.Parallel()
	hook, cards := larkHook(t, `{"code":11232,"msg":"frequency limited"}`)
	e := newTestEnv(t, withAppHook(hook))
	putAPK(t, e, "buildmap-1.0.1-2.apk")
	loadAPK(t, e, http.MethodGet, "/tai-app/buildmap.apk", 200)
	if c := nextCard(t, cards); c["Tổng lượt tải"] != "1" {
		t.Fatalf("gửi lại: %v", c)
	}
	noCard(t, cards)

	off := newTestEnv(t)
	putAPK(t, off, "buildmap-1.0.1-2.apk")
	loadAPK(t, off, http.MethodGet, "/tai-app/buildmap.apk", 200)
	var n int64
	for end := time.Now().Add(5 * time.Second); n != 1 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		_ = off.db.QueryRow(t.Context(), `SELECT COALESCE(SUM(count), 0)::bigint FROM app_downloads`).Scan(&n)
	}
	if n != 1 {
		t.Fatalf("không có webhook vẫn phải đếm: %d", n)
	}
}

// Dồn dập: báo 5 tin liền rồi thưa ra, mọi lượt vẫn được đếm.
func TestAppDownloadNotifyFlood(t *testing.T) {
	t.Parallel()
	hook, cards := larkHook(t)
	e := newTestEnv(t, withAppHook(hook))
	putAPK(t, e, "buildmap-1.0.1-2.apk")
	for range 8 {
		loadAPK(t, e, http.MethodGet, "/tai-app/buildmap.apk", 200)
	}
	for range 5 {
		nextCard(t, cards)
	}
	noCard(t, cards)
	c, err := repository.NewAppDownloadRepository(e.db).Add(t.Context(), "khac.apk", "2020-01-01")
	if err != nil || c.Total != 9 || c.File != 1 || c.Today != 1 {
		t.Fatalf("đếm khi dồn dập: %+v %v", c, err)
	}
}
