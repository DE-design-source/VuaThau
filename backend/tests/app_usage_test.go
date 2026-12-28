package tests

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"vuathau/backend/internal/integration/fcm"
	"vuathau/backend/internal/integration/lark"
	"vuathau/backend/internal/pkg/token"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/service"
)

const usagePath = "/api/v1/public/app-usage"

// installRow: 1 dòng app_installs.
type installRow struct {
	UserID                      *int64
	Platform, Version, OS, Push string
	Opens, Seconds              int64
	Returns                     int
	Gone                        bool
	Reason                      string
	Reported                    bool
	FirstSeen, LastSeen         time.Time
}

func getInstall(t *testing.T, e *testEnv, id string) installRow {
	t.Helper()
	var r installRow
	var reason *string
	if err := e.db.QueryRow(t.Context(), `SELECT user_id, platform, app_version, os_version, COALESCE(push_token, ''), opens, seconds,
			returns, gone_at IS NOT NULL, gone_reason, gone_reported, first_seen, last_seen FROM app_installs WHERE install_id = $1`, id).Scan(
		&r.UserID, &r.Platform, &r.Version, &r.OS, &r.Push, &r.Opens, &r.Seconds, &r.Returns, &r.Gone, &reason, &r.Reported,
		&r.FirstSeen, &r.LastSeen); err != nil {
		t.Fatalf("đọc máy %s: %v", id, err)
	}
	if reason != nil {
		r.Reason = *reason
	}
	return r
}

func usageDay(t *testing.T, e *testEnv, id, day string) (opens, secs int64) {
	t.Helper()
	_ = e.db.QueryRow(t.Context(), `SELECT opens, seconds FROM app_usage_days WHERE install_id = $1 AND day = $2::text::date`, id, day).
		Scan(&opens, &secs)
	return
}

// App báo mở / rời app: công khai, token đúng thì gắn tài khoản, token sai vẫn nhận (không 401).
func TestAppUsageReport(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	const id = "0b6f3a52-1c2d-4e5f-8a9b-0c1d2e3f4a5b"
	today := time.Now().In(service.VN).Format(time.DateOnly)

	r := e.do(t, http.MethodPost, usagePath, "", map[string]any{"install_id": id, "event": "open", "platform": "android",
		"app_version": "1.0.24", "os_version": "Android 14", "push_token": "fcm-1"})
	expectStatus(t, r, http.StatusOK)
	if string(r.Body.Data) != `{"ok":true}` {
		t.Fatalf("data: %s", r.Body.Data)
	}
	got := getInstall(t, e, id)
	if got.UserID != nil || got.Platform != "android" || got.Version != "1.0.24" || got.OS != "Android 14" || got.Push != "fcm-1" ||
		got.Opens != 1 || got.Seconds != 0 || got.Gone {
		t.Fatalf("sau khi mở: %+v", got)
	}
	// rời app: cộng giây, không cộng lần mở; mỗi lần kẹp 0..86400, cả ngày tối đa 86400 (tổng của máy chỉ cộng phần được nhận);
	// mã Firebase trống giữ mã cũ
	for _, s := range []any{125, 999999, -5, 2.7} {
		expectStatus(t, e.do(t, http.MethodPost, usagePath, "", map[string]any{"install_id": id, "event": "close", "seconds": s,
			"platform": "android", "app_version": "1.0.24"}), http.StatusOK)
	}
	if got = getInstall(t, e, id); got.Opens != 1 || got.Seconds != 86400 || got.Push != "fcm-1" || got.OS != "Android 14" {
		t.Fatalf("sau khi rời app: %+v", got)
	}
	if o, s := usageDay(t, e, id, today); o != 1 || s != 86400 {
		t.Fatalf("dòng hôm nay: %d lần, %d giây", o, s)
	}

	// đăng nhập: gắn tài khoản; token sai / hết hạn / tài khoản khoá: vẫn 200, giữ tài khoản cũ
	ctv := e.register(t, "Nguyễn Văn An")
	expectStatus(t, e.do(t, http.MethodPost, usagePath, ctv.AccessToken, map[string]any{"install_id": id, "event": "open"}), http.StatusOK)
	if got = getInstall(t, e, id); got.UserID == nil || *got.UserID != ctv.User.ID || got.Opens != 2 || got.Platform != "android" {
		t.Fatalf("gắn tài khoản: %+v", got)
	}
	expired, _ := token.Generate(testSecret, 999999, 0, -time.Hour)
	other := e.register(t, "Lê Thị Bé")
	if _, err := e.db.Exec(t.Context(), `UPDATE users SET locked = 1 WHERE id = $1`, other.User.ID); err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{"khong-phai-token", expired, mustSignToken(t, "khoa-khac-khoa-khac-khoa-khac-khoa", ctv.User.ID), other.AccessToken} {
		r := e.do(t, http.MethodPost, usagePath, tok, map[string]any{"install_id": id, "event": "open"})
		expectStatus(t, r, http.StatusOK)
	}
	if got = getInstall(t, e, id); *got.UserID != ctv.User.ID || got.Opens != 6 {
		t.Fatalf("token sai phải vẫn nhận, giữ tài khoản cũ: %+v", got)
	}

	// dữ liệu sai: 400 kèm câu báo
	for _, b := range []any{
		map[string]any{"install_id": strings.ToUpper(id), "event": "open"},
		map[string]any{"install_id": "0b6f3a52-1c2d-1e5f-8a9b-0c1d2e3f4a5b", "event": "open"},
		map[string]any{"event": "open"},
		map[string]any{"install_id": id, "event": "xoa"},
		map[string]any{"install_id": id},
		`{"install_id":`,
	} {
		r := e.do(t, http.MethodPost, usagePath, "", b)
		expectStatus(t, r, http.StatusBadRequest)
		if r.Body.Error == "" {
			t.Fatalf("thiếu câu báo: %s", r.Raw)
		}
	}

	// máy bị coi là đã bỏ mà mở lại: xoá dấu bỏ, cộng lần quay lại
	if _, err := e.db.Exec(t.Context(), `UPDATE app_installs SET gone_at = NOW(), gone_reason = 'inactive', gone_reported = TRUE`); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, e.do(t, http.MethodPost, usagePath, "", map[string]any{"install_id": id, "event": "open", "push_token": "fcm-2"}), http.StatusOK)
	if got = getInstall(t, e, id); got.Gone || got.Reason != "" || got.Reported || got.Returns != 1 || got.Push != "fcm-2" {
		t.Fatalf("máy quay lại: %+v", got)
	}

	// rời app ở máy chưa từng báo mở: vẫn tạo máy
	const id2 = "1c2d3e4f-5a6b-4c7d-9e8f-a0b1c2d3e4f5"
	expectStatus(t, e.do(t, http.MethodPost, usagePath, "", map[string]any{"install_id": id2, "event": "close", "seconds": 30, "platform": "zzz"}),
		http.StatusOK)
	if got = getInstall(t, e, id2); got.Opens != 0 || got.Seconds != 30 || got.Platform != "" {
		t.Fatalf("rời app máy mới: %+v", got)
	}
}

// fakeFCM: Firebase giả: mã máy bắt đầu bằng "go" là đã gỡ app, "loi" là máy chủ lỗi. Trả số lần ping từng mã.
func fakeFCM(t *testing.T) (*fcm.Client, func(tok string) int) {
	t.Helper()
	var mu sync.Mutex
	pings := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_, _ = io.WriteString(w, `{"access_token":"at","expires_in":3600}`)
			return
		}
		var m struct{ Message struct{ Token string } }
		_ = json.NewDecoder(r.Body).Decode(&m)
		mu.Lock()
		pings[m.Message.Token]++
		mu.Unlock()
		switch {
		case strings.HasPrefix(m.Message.Token, "go"):
			w.WriteHeader(404)
			_, _ = io.WriteString(w, `{"error":{"code":404,"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`)
		case strings.HasPrefix(m.Message.Token, "loi"):
			w.WriteHeader(503)
		default:
			_, _ = io.WriteString(w, `{"name":"projects/p/messages/1"}`)
		}
	}))
	t.Cleanup(srv.Close)
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	creds, _ := json.Marshal(map[string]string{"project_id": "p", "client_email": "bot@p.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": srv.URL + "/token"})
	c, err := fcm.Parse(creds)
	if err != nil {
		t.Fatal(err)
	}
	return c.WithAPI(srv.URL), func(tok string) int { mu.Lock(); defer mu.Unlock(); return pings[tok] }
}

// usageClock: đồng hồ đổi được cho service.
type usageClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *usageClock) now() time.Time   { c.mu.Lock(); defer c.mu.Unlock(); return c.at }
func (c *usageClock) set(at time.Time) { c.mu.Lock(); c.at = at; c.mu.Unlock() }

func vnAt(day, clock string) time.Time {
	at, _ := time.ParseInLocation("2006-01-02 15:04", day+" "+clock, service.VN)
	return at
}

func newUsageSvc(e *testEnv, hook string, push service.AppPusher, clock *usageClock) *service.AppUsageService {
	return service.NewAppUsageService(repository.NewAppUsageRepository(e.db), repository.NewSyncRepository(e.db), lark.NewWebhook(hook),
		push, service.AppUsageOptions{GoneDays: 14, ReportHour: 8}).WithClock(clock.now)
}

// Việc hằng ngày: Firebase báo máy đã gỡ, máy lâu không mở là đã bỏ, thẻ "Máy bỏ app" và báo cáo đúng số, không chạy trùng.
func TestAppUsageDaily(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	hook, cards := larkHook(t)
	push, pings := fakeFCM(t)
	clock := &usageClock{}
	svc := newUsageSvc(e, hook, push, clock)
	ctx := t.Context()

	ctv := e.register(t, "Nguyễn Văn An")
	var ntID int64
	if err := e.db.QueryRow(ctx, `INSERT INTO users (username, name, role, password_hash) VALUES ('0987654321', $1, 'nhathau', 'x') RETURNING id`,
		"Trần [Thị](http://x.vn) *Bình* <at id=all></at>").Scan(&ntID); err != nil {
		t.Fatal(err)
	}
	const (
		a = "aaaaaaaa-0000-4000-8000-000000000001" // CTV, Android, đã gỡ app (Firebase)
		b = "bbbbbbbb-0000-4000-8000-000000000002" // chưa đăng nhập, Android, cài hôm qua
		c = "cccccccc-0000-4000-8000-000000000003" // nhà thầu, iOS, không mở từ 01/12
		d = "dddddddd-0000-4000-8000-000000000004" // web, mở 15/12
		f = "ffffffff-0000-4000-8000-000000000005" // Android, cài hôm qua, ping Firebase lỗi
	)
	report := func(at time.Time, in service.AppUsageReport) {
		t.Helper()
		clock.set(at)
		if err := svc.Report(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	report(vnAt("2026-11-20", "09:00"), service.AppUsageReport{InstallID: c, Event: "open", Platform: "ios", AppVersion: "1.0.20", UserID: ntID})
	report(vnAt("2026-12-01", "10:00"), service.AppUsageReport{InstallID: a, Event: "open", Platform: "android", AppVersion: "1.0.24",
		PushToken: "go-a", UserID: ctv.User.ID})
	report(vnAt("2026-12-01", "11:00"), service.AppUsageReport{InstallID: c, Event: "close", Seconds: 3725})
	report(vnAt("2026-12-15", "10:00"), service.AppUsageReport{InstallID: d, Event: "open", Platform: "web"})
	report(vnAt("2026-12-19", "08:00"), service.AppUsageReport{InstallID: b, Event: "open", Platform: "android", PushToken: "ok-b"})
	report(vnAt("2026-12-19", "08:05"), service.AppUsageReport{InstallID: b, Event: "close", Seconds: 300})
	report(vnAt("2026-12-19", "09:00"), service.AppUsageReport{InstallID: a, Event: "open"})
	report(vnAt("2026-12-19", "20:00"), service.AppUsageReport{InstallID: f, Event: "close", Seconds: 100, Platform: "android", PushToken: "loi-f"})
	if _, err := e.db.Exec(ctx, `INSERT INTO app_downloads (file, count) VALUES ('buildmap-1.0.23-24.apk', 3), ('buildmap-1.0.24-25.apk', 7);
		INSERT INTO app_download_days (day, count) VALUES ('2026-12-19', 7), ('2026-12-18', 3)`); err != nil {
		t.Fatal(err)
	}

	// chưa tới giờ báo cáo: không làm gì
	if err := svc.RunOnce(ctx, vnAt("2026-12-20", "07:59")); err != nil {
		t.Fatal(err)
	}
	noCard(t, cards)
	if pings("go-a") != 0 {
		t.Fatal("chưa tới giờ mà đã ping")
	}

	if err := svc.RunOnce(ctx, vnAt("2026-12-20", "09:00")); err != nil {
		t.Fatal(err)
	}
	if g := getInstall(t, e, a); !g.Gone || g.Reason != "push" || !g.Reported || g.Push != "" {
		t.Fatalf("máy đã gỡ app: %+v", g)
	}
	if g := getInstall(t, e, c); !g.Gone || g.Reason != "inactive" || !g.Reported {
		t.Fatalf("máy lâu không mở: %+v", g)
	}
	for _, id := range []string{b, d, f} {
		if g := getInstall(t, e, id); g.Gone {
			t.Fatalf("máy %s còn dùng: %+v", id, g)
		}
	}
	if pings("go-a") != 1 || pings("ok-b") != 1 || pings("loi-f") != 1 {
		t.Fatalf("ping: %d %d %d", pings("go-a"), pings("ok-b"), pings("loi-f"))
	}

	gone := nextCard(t, cards)
	wantGone := map[string]string{"title": "Máy bỏ app",
		"1. Nguyễn Văn An · " + ctv.User.Username + " · Cộng tác viên": "Android · bản 1.0.24\nCài 01/12/2026 · mở cuối 09:00 19/12/2026\n" +
			"2 lần mở · dùng 0 giây\nĐã gỡ app (Firebase báo)",
		"2. Trần Thịhttpxvn Bình at idallat · 0987654321 · Nhà thầu": "iOS · bản 1.0.20\nCài 20/11/2026 · mở cuối 11:00 01/12/2026\n" +
			"1 lần mở · dùng 1 giờ 2 phút\nKhông mở app 14 ngày",
	}
	if len(gone) != len(wantGone) {
		t.Errorf("thẻ máy bỏ app: %v", gone)
	}
	for k, v := range wantGone {
		if gone[k] != v {
			t.Errorf("ô %q = %q, muốn %q", k, gone[k], v)
		}
	}

	rep := nextCard(t, cards)
	want := map[string]string{"title": "Báo cáo dùng app ngày 19/12/2026",
		"Lượt tải hôm qua": "7", "Tổng lượt tải": "10", "Mở app lần đầu hôm qua": "2 máy (Android 2)",
		"Tổng máy từng mở app": "5 máy (Android 3 · iOS 1 · Web 1)",
		"Dùng hôm qua":         "3 máy (Android 3)", "Dùng trong 7 ngày": "4 máy (Android 3 · Web 1)",
		"Dùng trong 30 ngày": "5 máy (Android 3 · iOS 1 · Web 1)", "Thời gian dùng TB hôm qua": "2 phút 13 giây / máy",
		"Máy còn dùng": "3 máy (Android 2 · Web 1)", "Máy đã bỏ": "2 máy (Android 1 · iOS 1)", "Mới phát hiện bỏ app": "2 máy",
		// máy Android đầu tiên báo hoạt động 01/12: lượt tải từ 01/12
		"Tải về rồi có mở app": "30,0% (3 máy Android / 10 lượt tải từ 01/12/2026)",
		// chỉ đếm máy còn dùng (máy CTV, nhà thầu đã bỏ)
		"Máy còn dùng theo tài khoản": "Cộng tác viên: 0\nNhà thầu: 0\nChưa đăng nhập: 3", "Máy đã đăng nhập còn dùng": "0 máy",
	}
	for _, k := range []string{"Bỏ hôm qua", "Máy theo tài khoản"} {
		if _, ok := rep[k]; ok {
			t.Errorf("còn nhãn cũ %q", k)
		}
	}
	for k, v := range want {
		if rep[k] != v {
			t.Errorf("ô %q = %q, muốn %q", k, rep[k], v)
		}
	}
	if !strings.Contains(rep["Ghi chú"], "Chỉ tính máy cài bản app có báo hoạt động") {
		t.Errorf("ghi chú: %q", rep["Ghi chú"])
	}

	// lượt kiểm sau trong ngày, và máy chủ khởi động lại: không chạy trùng
	if err := svc.RunOnce(ctx, vnAt("2026-12-20", "09:10")); err != nil {
		t.Fatal(err)
	}
	if err := newUsageSvc(e, hook, push, clock).RunOnce(ctx, vnAt("2026-12-20", "15:00")); err != nil {
		t.Fatal(err)
	}
	noCard(t, cards)
	if pings("ok-b") != 1 {
		t.Fatalf("ping trùng trong ngày: %d", pings("ok-b"))
	}

	// máy đã gỡ cài lại app (mã Firebase mới): quay lại; hôm sau không có máy mới bỏ, chỉ có báo cáo
	report(vnAt("2026-12-21", "07:30"), service.AppUsageReport{InstallID: a, Event: "open", PushToken: "ok-a"})
	if g := getInstall(t, e, a); g.Gone || g.Returns != 1 {
		t.Fatalf("máy quay lại: %+v", g)
	}
	if err := svc.RunOnce(ctx, vnAt("2026-12-21", "08:00")); err != nil {
		t.Fatal(err)
	}
	rep = nextCard(t, cards)
	if rep["title"] != "Báo cáo dùng app ngày 20/12/2026" || rep["Lượt tải hôm qua"] != "0" || rep["Dùng hôm qua"] != "0 máy" ||
		rep["Thời gian dùng TB hôm qua"] != "Chưa có máy dùng" || rep["Máy còn dùng"] != "4 máy (Android 3 · Web 1)" ||
		rep["Máy đã bỏ"] != "1 máy (iOS 1)" || rep["Mới phát hiện bỏ app"] != "0 máy" || rep["Dùng trong 7 ngày"] != "4 máy (Android 3 · Web 1)" ||
		rep["Máy còn dùng theo tài khoản"] != "Cộng tác viên: 1\nNhà thầu: 0\nChưa đăng nhập: 3" || rep["Máy đã đăng nhập còn dùng"] != "1 máy" {
		t.Fatalf("báo cáo hôm sau: %v", rep)
	}
	noCard(t, cards)
	if pings("go-a") != 1 || pings("ok-a") != 1 || pings("ok-b") != 2 {
		t.Fatalf("ping hôm sau: %d %d %d", pings("go-a"), pings("ok-a"), pings("ok-b"))
	}
}

// Lark lỗi: thử lại ở lượt kiểm sau, không gửi trùng thẻ đã vào nhóm; lỗi mãi thì thôi trong ngày.
func TestAppUsageDailyRetry(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	hook, cards := larkHook(t, `{"code":11232,"msg":"frequency limited"}`)
	clock := &usageClock{}
	svc := newUsageSvc(e, hook, nil, clock)
	ctx := t.Context()
	const id = "eeeeeeee-0000-4000-8000-000000000001"
	clock.set(vnAt("2026-12-01", "10:00"))
	if err := svc.Report(ctx, service.AppUsageReport{InstallID: id, Event: "open", Platform: "android"}); err != nil {
		t.Fatal(err)
	}

	// thẻ máy bỏ app bị từ chối, thẻ báo cáo gửi được
	if err := svc.RunOnce(ctx, vnAt("2026-12-20", "08:00")); err == nil {
		t.Fatal("Lark từ chối mà không báo lỗi")
	}
	if c := nextCard(t, cards); !strings.HasPrefix(c["title"], "Báo cáo dùng app") || c["Máy đã bỏ"] != "1 máy (Android 1)" {
		t.Fatalf("thẻ báo cáo: %v", c)
	}
	if g := getInstall(t, e, id); !g.Gone || g.Reported {
		t.Fatalf("chưa báo được thì chưa đánh dấu: %+v", g)
	}
	if err := svc.RunOnce(ctx, vnAt("2026-12-20", "08:10")); err != nil {
		t.Fatal(err)
	}
	if c := nextCard(t, cards); c["title"] != "Máy bỏ app" || c["1. Chưa đăng nhập"] == "" {
		t.Fatalf("gửi lại thẻ máy bỏ app: %v", c)
	}
	noCard(t, cards)
	if g := getInstall(t, e, id); !g.Reported {
		t.Fatalf("gửi được phải đánh dấu đã báo: %+v", g)
	}

	// Lark lỗi mãi: thử tối đa vài lần trong ngày
	var n atomic.Int32
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		_, _ = io.WriteString(w, `{"code":9499,"msg":"bad"}`)
	}))
	t.Cleanup(bad.Close)
	e2 := newTestEnv(t)
	svc2 := newUsageSvc(e2, bad.URL, nil, clock)
	for i := range 10 {
		_ = svc2.RunOnce(ctx, vnAt("2026-12-20", "08:00").Add(time.Duration(i)*10*time.Minute))
	}
	if n.Load() != 4 {
		t.Fatalf("Lark lỗi mãi: gửi %d lần, muốn 4", n.Load())
	}
}

// Firebase báo mọi máy ping có kết quả (từ 10 máy, bỏ máy lỗi tạm) đều đã gỡ: nghi sai cấu hình, không đánh dấu.
func TestAppUsageDailyFCMSuspect(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	push, _ := fakeFCM(t)
	clock := &usageClock{}
	svc := newUsageSvc(e, "", push, clock)
	ctx := t.Context()
	clock.set(vnAt("2026-12-19", "10:00"))
	for i := range 10 {
		id := fmt.Sprintf("00000000-0000-4000-8000-%012x", i)
		if err := svc.Report(ctx, service.AppUsageReport{InstallID: id, Event: "open", PushToken: "go-" + id}); err != nil {
			t.Fatal(err)
		}
	}
	// thêm 1 máy Firebase lỗi 503: 10 máy báo đã gỡ / 10 máy ping có kết quả
	if err := svc.Report(ctx, service.AppUsageReport{InstallID: "00000000-0000-4000-8000-0000000000ff", Event: "open",
		PushToken: "loi-ff"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.RunOnce(ctx, vnAt("2026-12-20", "09:00")); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = e.db.QueryRow(ctx, `SELECT COUNT(*) FROM app_installs WHERE gone_at IS NOT NULL`).Scan(&n)
	if n != 0 {
		t.Fatalf("đánh dấu %d máy đã gỡ", n)
	}
}

// pushFunc: Firebase giả viết bằng hàm.
type pushFunc func(ctx context.Context, tok string) error

func (f pushFunc) Ping(ctx context.Context, tok string) error { return f(ctx, tok) }

// Firebase báo đã gỡ: xoá mã Firebase, mở lại không gửi mã thì hôm sau không ping mã cũ, không đánh dấu lại;
// máy đổi mã giữa lúc ping thì không bị đánh dấu.
func TestAppUsagePushGoneToken(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	fake, pings := fakeFCM(t)
	clock := &usageClock{}
	ctx := t.Context()
	const (
		x = "aaaaaaaa-1111-4000-8000-000000000001" // đã gỡ app
		y = "bbbbbbbb-1111-4000-8000-000000000002" // cài lại app (mã mới) đúng lúc đang ping mã cũ
	)
	var svc *service.AppUsageService
	push := pushFunc(func(ctx context.Context, tok string) error {
		if tok == "go-y" {
			if err := svc.Report(ctx, service.AppUsageReport{InstallID: y, Event: "open", PushToken: "ok-y2"}); err != nil {
				t.Error(err)
			}
		}
		return fake.Ping(ctx, tok)
	})
	svc = newUsageSvc(e, "", push, clock)
	clock.set(vnAt("2026-12-19", "10:00"))
	for id, tok := range map[string]string{x: "go-x", y: "go-y"} {
		if err := svc.Report(ctx, service.AppUsageReport{InstallID: id, Event: "open", Platform: "android", PushToken: tok}); err != nil {
			t.Fatal(err)
		}
	}
	clock.set(vnAt("2026-12-20", "09:00"))
	if err := svc.RunOnce(ctx, vnAt("2026-12-20", "09:00")); err != nil {
		t.Fatal(err)
	}
	if g := getInstall(t, e, x); !g.Gone || g.Reason != "push" || g.Push != "" {
		t.Fatalf("máy đã gỡ: %+v", g)
	}
	if g := getInstall(t, e, y); g.Gone || g.Push != "ok-y2" {
		t.Fatalf("máy đổi mã giữa lúc ping bị đánh dấu: %+v", g)
	}

	// máy x mở lại, không gửi mã Firebase: hôm sau không ping mã cũ, không bị đánh dấu lại
	clock.set(vnAt("2026-12-21", "07:00"))
	if err := svc.Report(ctx, service.AppUsageReport{InstallID: x, Event: "open"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.RunOnce(ctx, vnAt("2026-12-21", "09:00")); err != nil {
		t.Fatal(err)
	}
	if g := getInstall(t, e, x); g.Gone || g.Returns != 1 || g.Push != "" {
		t.Fatalf("máy quay lại bị đánh dấu lại: %+v", g)
	}
	if pings("go-x") != 1 || pings("go-y") != 1 || pings("ok-y2") != 1 {
		t.Fatalf("ping: go-x %d, go-y %d, ok-y2 %d", pings("go-x"), pings("go-y"), pings("ok-y2"))
	}
}

// Chia ngày theo giờ VN: 00:30 giờ VN (17:30 UTC hôm trước) thuộc ngày VN mới, không tính vào báo cáo ngày trước.
func TestAppUsageVNDay(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	hook, cards := larkHook(t)
	clock := &usageClock{}
	svc := newUsageSvc(e, hook, nil, clock)
	ctx := t.Context()
	const (
		p = "aaaaaaaa-2222-4000-8000-000000000001" // 23:30 VN 18/12 (16:30 UTC 18/12)
		q = "bbbbbbbb-2222-4000-8000-000000000002" // 00:30 VN 19/12 (17:30 UTC 18/12)
	)
	clock.set(time.Date(2026, 12, 18, 16, 30, 0, 0, time.UTC))
	if err := svc.Report(ctx, service.AppUsageReport{InstallID: p, Event: "open"}); err != nil {
		t.Fatal(err)
	}
	clock.set(time.Date(2026, 12, 18, 17, 30, 0, 0, time.UTC))
	if err := svc.Report(ctx, service.AppUsageReport{InstallID: q, Event: "open"}); err != nil {
		t.Fatal(err)
	}
	if o, _ := usageDay(t, e, p, "2026-12-18"); o != 1 {
		t.Fatalf("23:30 VN 18/12 phải thuộc ngày 18/12: %d", o)
	}
	if o18, _ := usageDay(t, e, q, "2026-12-18"); o18 != 0 {
		t.Fatalf("00:30 VN 19/12 bị tính vào ngày 18/12: %d", o18)
	}
	if o, _ := usageDay(t, e, q, "2026-12-19"); o != 1 {
		t.Fatalf("00:30 VN 19/12 phải thuộc ngày 19/12: %d", o)
	}

	if err := svc.RunOnce(ctx, vnAt("2026-12-19", "08:00")); err != nil {
		t.Fatal(err)
	}
	if r := nextCard(t, cards); r["title"] != "Báo cáo dùng app ngày 18/12/2026" || r["Dùng hôm qua"] != "1 máy (Không rõ 1)" ||
		r["Mở app lần đầu hôm qua"] != "1 máy (Không rõ 1)" {
		t.Fatalf("báo cáo 18/12 (chỉ máy p): %v", r)
	}
	if err := svc.RunOnce(ctx, vnAt("2026-12-20", "08:00")); err != nil {
		t.Fatal(err)
	}
	if r := nextCard(t, cards); r["title"] != "Báo cáo dùng app ngày 19/12/2026" || r["Dùng hôm qua"] != "1 máy (Không rõ 1)" ||
		r["Mở app lần đầu hôm qua"] != "1 máy (Không rõ 1)" {
		t.Fatalf("báo cáo 19/12 (chỉ máy q): %v", r)
	}
}

// Số giây mỗi ngày tối đa 86400; tổng của máy chỉ cộng phần được nhận, ngày khác cộng tiếp.
func TestAppUsageSecondsCap(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	clock := &usageClock{}
	svc := newUsageSvc(e, "", nil, clock)
	ctx := t.Context()
	const id = "cccccccc-3333-4000-8000-000000000001"
	closeAt := func(at time.Time, sec float64) {
		t.Helper()
		clock.set(at)
		if err := svc.Report(ctx, service.AppUsageReport{InstallID: id, Event: "close", Seconds: sec}); err != nil {
			t.Fatal(err)
		}
	}
	closeAt(vnAt("2026-12-19", "10:00"), 80000)
	closeAt(vnAt("2026-12-19", "11:00"), 10000)
	closeAt(vnAt("2026-12-19", "12:00"), 500)
	if _, s := usageDay(t, e, id, "2026-12-19"); s != 86400 {
		t.Fatalf("ngày 19/12: %d giây, muốn 86400", s)
	}
	if g := getInstall(t, e, id); g.Seconds != 86400 {
		t.Fatalf("tổng của máy: %d, muốn 86400", g.Seconds)
	}
	closeAt(vnAt("2026-12-20", "10:00"), 500)
	if _, s := usageDay(t, e, id, "2026-12-20"); s != 500 {
		t.Fatalf("ngày 20/12: %d giây", s)
	}
	if g := getInstall(t, e, id); g.Seconds != 86900 {
		t.Fatalf("tổng của máy sau 2 ngày: %d, muốn 86900", g.Seconds)
	}
}

func withAppUsageRateLimit(perMin float64, burst int) envOption {
	return func(s *envSettings) {
		s.cfg.AppUsageRateLimitPerMin = perMin
		s.cfg.AppUsageRateLimitBurst = burst
	}
}

// POST /public/app-usage: giới hạn riêng theo IP (đổi token / mã máy vẫn bị chặn); API khác không bị ảnh hưởng.
func TestAppUsageRateLimit(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t, withAppUsageRateLimit(1, 3))
	var statuses []int
	for i := range 4 {
		r := e.do(t, http.MethodPost, usagePath, fmt.Sprintf("token-gia-%d-0123456789abcdef", i),
			map[string]any{"install_id": fmt.Sprintf("dddddddd-4444-4000-8000-%012x", i), "event": "open"})
		statuses = append(statuses, r.Status)
	}
	if statuses[2] != http.StatusOK || statuses[3] != http.StatusTooManyRequests {
		t.Fatalf("statuses = %v, muốn lần 4 bị 429", statuses)
	}
	if r := e.do(t, http.MethodGet, "/api/v1/config", "", nil); r.Status != http.StatusOK {
		t.Fatalf("/config bị chặn theo: %d", r.Status)
	}
	if r := e.do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": "x", "password": "y"}); r.Status == http.StatusTooManyRequests {
		t.Fatal("/auth bị chặn theo")
	}
}

// Nhiều máy: ping theo lô (mỗi máy 1 lần), thẻ "Máy bỏ app" 15 máy + "và X máy khác", đánh dấu đã báo tới mốc gone_at.
func TestAppUsageGoneMany(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	hook, cards := larkHook(t)
	push, pings := fakeFCM(t)
	clock := &usageClock{}
	ctx := t.Context()
	repo := repository.NewAppUsageRepository(e.db)
	svc := service.NewAppUsageService(repo, repository.NewSyncRepository(e.db), lark.NewWebhook(hook), push,
		service.AppUsageOptions{GoneDays: 14, ReportHour: 8, PushBatch: 4}).WithClock(clock.now)
	clock.set(vnAt("2026-11-01", "10:00"))
	for i := range 17 {
		id := fmt.Sprintf("eeeeeeee-5555-4000-8000-%012x", i)
		if err := svc.Report(ctx, service.AppUsageReport{InstallID: id, Event: "open", PushToken: fmt.Sprintf("ok-%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.RunOnce(ctx, vnAt("2026-12-20", "08:00")); err != nil {
		t.Fatal(err)
	}
	for i := range 17 {
		if n := pings(fmt.Sprintf("ok-%d", i)); n != 1 {
			t.Fatalf("máy %d ping %d lần, muốn 1", i, n)
		}
	}
	c := nextCard(t, cards)
	if c["title"] != "Máy bỏ app" || c["15. Chưa đăng nhập"] == "" || c["16. Chưa đăng nhập"] != "" || c["Còn nữa"] != "và 2 máy khác" ||
		len(c) != 17 {
		t.Fatalf("thẻ máy bỏ app: %d ô, %v", len(c), c)
	}
	if r := nextCard(t, cards); !strings.HasPrefix(r["title"], "Báo cáo dùng app") {
		t.Fatalf("thẻ báo cáo: %v", r)
	}
	var unreported int
	_ = e.db.QueryRow(ctx, `SELECT COUNT(*) FROM app_installs WHERE gone_at IS NOT NULL AND NOT gone_reported`).Scan(&unreported)
	if unreported != 0 {
		t.Fatalf("còn %d máy chưa đánh dấu đã báo", unreported)
	}

	// đánh dấu theo mốc: máy bỏ sau mốc đã đọc thì chưa đánh dấu
	const late1, late2 = "eeeeeeee-5555-4000-8000-000000000000", "eeeeeeee-5555-4000-8000-000000000001"
	at := vnAt("2026-12-21", "08:00")
	if _, err := e.db.Exec(ctx, `UPDATE app_installs SET gone_reported = FALSE, gone_at = $2 WHERE install_id = $1`, late1, at); err != nil {
		t.Fatal(err)
	}
	b, err := repo.UnreportedGone(ctx, 15)
	if err != nil || b.Total != 1 || len(b.List) != 1 || !b.Until.Equal(at) {
		t.Fatalf("máy chưa báo: %+v %v", b, err)
	}
	if _, err := e.db.Exec(ctx, `UPDATE app_installs SET gone_reported = FALSE, gone_at = $2 WHERE install_id = $1`, late2,
		at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := repo.MarkReported(ctx, b.Until); err != nil {
		t.Fatal(err)
	}
	if !getInstall(t, e, late1).Reported || getInstall(t, e, late2).Reported {
		t.Fatalf("đánh dấu theo mốc: %+v / %+v", getInstall(t, e, late1), getInstall(t, e, late2))
	}
}
