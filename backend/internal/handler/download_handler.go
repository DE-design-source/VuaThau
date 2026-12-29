package handler

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Tải app Android (link gửi CTV qua Zalo): https://<máy chủ>/tai-app, công khai, không cần đăng nhập.
// Chép APK vào <DATA_DIR>/app/ đặt tên vuathau-nghiemthu-<phiên bản>-<versionCode>.apk.
// Bản versionCode lớn nhất là bản được tải; app hỏi /tai-app/phien-ban để mời CTV cập nhật.
var apkName = regexp.MustCompile(`^vuathau-nghiemthu-([\d.]+)-(\d+)\.apk$`)

// Bản mới đang thử (app Flutter): chép vào cùng thư mục, tên buildmap-<phiên bản>-<versionCode>.apk.
// Trang /tai-app hiện thêm nút tải dưới bản chính; không ảnh hưởng bản chính và /tai-app/phien-ban.
var newApkName = regexp.MustCompile(`^buildmap-([\d.]+)-(\d+)\.apk$`)

type apkFile struct {
	Code    int
	Version string
	Path    string
	MB      int64
}

type DownloadHandler struct {
	dir       string
	cfg       *PaymentHandler
	downloads *service.AppDownloadService // nil: không đếm lượt tải, không báo
}

func NewDownloadHandler(dataDir string, cfg *PaymentHandler, downloads *service.AppDownloadService) *DownloadHandler {
	return &DownloadHandler{dir: filepath.Join(dataDir, "app"), cfg: cfg, downloads: downloads}
}

func (h *DownloadHandler) latest() *apkFile { return h.latestOf(apkName) }

func (h *DownloadHandler) latestOf(name *regexp.Regexp) *apkFile {
	entries, _ := os.ReadDir(h.dir)
	var best *apkFile
	for _, e := range entries {
		m := name.FindStringSubmatch(e.Name())
		if m == nil || e.IsDir() {
			continue
		}
		code, _ := strconv.Atoi(m[2])
		if best != nil && code <= best.Code {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		best = &apkFile{Code: code, Version: m[1], Path: filepath.Join(h.dir, e.Name()), MB: (info.Size() + 500_000) / 1_000_000}
	}
	return best
}

// Version handles GET /tai-app/phien-ban: {"code": versionCode, "version": "x.y.z"} (chưa có bản: 0, "").
// Dạng trả về giữ như bản cũ (không bọc envelope) vì app Expo cũ cũng đọc địa chỉ này.
func (h *DownloadHandler) Version(w http.ResponseWriter, _ *http.Request) {
	out := map[string]any{"code": 0, "version": ""}
	if a := h.latest(); a != nil {
		out = map[string]any{"code": a.Code, "version": a.Version}
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// APK handles GET /tai-app/vuathau.apk
func (h *DownloadHandler) APK(w http.ResponseWriter, r *http.Request) {
	h.serveAPK(w, r, h.latest(), "VuaThauMap", "Vua Thầu Map (app cũ)")
}

// NewAPK handles GET /tai-app/buildmap.apk: bản mới đang thử.
func (h *DownloadHandler) NewAPK(w http.ResponseWriter, r *http.Request) {
	h.serveAPK(w, r, h.latestOf(newApkName), "VuaThauMap-ban-moi", "Vua Thầu Map")
}

func (h *DownloadHandler) serveAPK(w http.ResponseWriter, r *http.Request, a *apkFile, name, label string) {
	longWrite(w)
	if a == nil {
		http.Error(w, "Chưa có bản app để tải.", http.StatusNotFound)
		return
	}
	f, err := os.Open(a.Path)
	if err != nil {
		http.Error(w, "Chưa có bản app để tải.", http.StatusNotFound)
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.apk"`, name, a.Version))
	w.Header().Set("Cache-Control", "no-cache")
	sent, start := &sentWriter{ResponseWriter: w}, time.Now()
	http.ServeContent(sent, r, "", st.ModTime(), f)
	if h.downloads == nil || !sent.finished(st.Size()) {
		return
	}
	_ = http.NewResponseController(w).Flush() // gửi nốt phần đuôi, người tải không phải chờ database
	d := service.AppDownload{App: label, File: filepath.Base(a.Path), Version: a.Version, Code: a.Code, Size: st.Size(), At: time.Now(),
		Client: service.AppClient{UserAgent: r.UserAgent(), Model: r.URL.Query().Get("may"), OSVersion: r.URL.Query().Get("android")}}
	if sent.status == http.StatusOK { // tải nối tiếp: lần gửi này chỉ là phần cuối, không biết cả lượt mất bao lâu
		d.Took = max(d.At.Sub(start), time.Millisecond)
	}
	h.downloads.Record(r.Context(), d)
}

// mainAPK: bản hiện trên trang tải. Có bản mới (buildmap-*.apk) thì chỉ hiện bản mới, không thì bản cũ.
// Link /tai-app/vuathau.apk và /tai-app/phien-ban của app cũ vẫn giữ để app đã cài tự báo cập nhật.
func (h *DownloadHandler) mainAPK() *pageAPK {
	if a := h.latestOf(newApkName); a != nil {
		return &pageAPK{apkFile: a, Href: "/tai-app/buildmap.apk"}
	}
	if a := h.latest(); a != nil {
		return &pageAPK{apkFile: a, Href: "/tai-app/vuathau.apk"}
	}
	return nil
}

type pageAPK struct {
	*apkFile
	Href string
}

// Page handles GET /tai-app: nút tải theo máy (Android / trong Zalo / iPhone).
func (h *DownloadHandler) Page(w http.ResponseWriter, r *http.Request) {
	ua := r.UserAgent()
	data := map[string]any{
		"APK":    h.mainAPK(),
		"Zalo":   strings.Contains(strings.ToLower(ua), "zalo"),
		"IPhone": strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPad"),
		"Host":   r.Host,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if err := downloadPage.Execute(w, data); err != nil {
		http.Error(w, "Lỗi hiển thị trang", http.StatusInternalServerError)
	}
}

// LegacyConfig handles GET /app.json: cấu hình theo dạng app Expo cũ đọc khi mở.
// Có địa chỉ này app cũ mới mở lên được và hỏi /tai-app/phien-ban, từ đó mời CTV tải app mới.
// Bỏ khi không còn ai dùng app cũ (gói vn.com.vuathau.nghiemthu).
func (h *DownloadHandler) LegacyConfig(w http.ResponseWriter, r *http.Request) {
	c, err := h.cfg.svc.Config(r.Context(), "")
	if err != nil {
		http.Error(w, "{}", http.StatusServiceUnavailable)
		return
	}
	status := map[string][3]string{}
	step := map[string]int{}
	for i, k := range c.StatusOrder {
		s := model.Statuses[k]
		status[k] = [3]string{s.Label, s.CTVLabel, s.Tone}
		step[k] = i
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"STATUS": status, "STEP_OF": step, "PAY_MIN": c.PayMin, "MIN_PHOTOS": c.MinPhotos, "MAX_PHOTOS": c.MaxPhotos,
		"STAGES": c.Stages, "FIELDS": []any{}, "BANKS": c.Banks, "PAY": c.Pay,
		"GOOGLE": "", // app cũ ẩn nút Google
	})
}

var downloadPage = template.Must(template.New("tai-app").Parse(`<!doctype html>
<html lang="vi"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Tải app · Vua Thầu Map</title>
<meta property="og:title" content="Vua Thầu Map">
<meta property="og:description" content="Ứng dụng 3 trong 1 cho nhà thầu và tổ đội thi công: chụp ảnh nhật ký công trình, báo cáo chủ nhà bằng một link, tìm khách hàng mới">
<meta name="description" content="Ứng dụng 3 trong 1 cho nhà thầu và tổ đội thi công: chụp ảnh nhật ký công trình, báo cáo chủ nhà bằng một link, tìm khách hàng mới">
<meta property="og:url" content="https://{{.Host}}/tai-app">
<link rel="icon" type="image/png" href="/favicon.png?v=2">
<style>
/* Trang tải app theo thiết kế "Trang tải app Vua Thầu Map" (Claude Design 29/12/2026): dải xanh có logo, nút vàng đè mép dải, thẻ giới thiệu 3 trong 1 */
:root{--navy:#0f1f3d;--amber:#ffb81c;--bg:#f4f5f8;--card:#fff;--text:#1b2233;--muted:#5d6577;--line:#e6e7ee;--icon:#0b3d91;--warn:#fff4d6;--warnb:#f0c95a}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--text);font:16px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
.top{background:linear-gradient(160deg,#003a8c,#002463 55%,#001a4d);text-align:center;padding:36px 16px 64px}
.mark{display:inline-block;width:296px;max-width:80%;height:auto}
h1{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0)}
main{max-width:460px;margin:-28px auto 32px;padding:0 16px;display:grid;gap:14px}
.btn{display:block;text-align:center;text-decoration:none;font-weight:700;font-size:17px;padding:16px;border-radius:12px;background:var(--amber);color:var(--navy);box-shadow:0 2px 6px rgb(0 20 60 / .12)}
.muted{color:var(--muted);margin:-4px 0 0;text-align:center;font-size:14px}
.card{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:22px 22px 24px}
.card h2{font-size:19px;line-height:1.35;margin:0 0 18px;text-align:center}
.feat{display:grid;grid-template-columns:24px 1fr;gap:4px 14px;margin:0 0 18px}
.feat:last-child{margin-bottom:0}
.feat svg{grid-row:span 2;margin-top:3px;color:var(--icon)}
.feat b{font-size:16px}
.feat span{color:var(--muted);font-size:15px}
.alert{background:var(--warn);border:1px solid var(--warnb);border-radius:12px;padding:12px 14px;font-size:15px}
</style></head><body>
<header class="top">
  <img class="mark" src="/logo-vuathau.png?v=2" width="296" height="49" alt="Vua Thầu Map">
  <h1>App Vua Thầu Map</h1>
</header>
<main>
{{if .IPhone}}
  <a class="btn" href="/app/">Mở app trên iPhone</a>
  {{if .Zalo}}<div class="alert">Đang mở trong Zalo: bấm <b>⋯</b> góc trên bên phải, chọn <b>Mở bằng trình duyệt</b> (Safari) rồi bấm lại nút trên.</div>{{end}}
{{else if and .APK .Zalo}}
  <a class="btn" href="intent://{{.Host}}/tai-app#Intent;scheme=https;package=com.android.chrome;end">Mở bằng Chrome để tải</a>
  <div class="alert"><b>Zalo không tải được app.</b> Bấm nút trên để mở bằng Chrome. Không được thì bấm <b>⋯</b> góc trên bên phải, chọn <b>Mở bằng trình duyệt</b>.</div>
{{else if .APK}}
  <a class="btn" href="{{.APK.Href}}" download>Tải app Android</a>
  <p class="muted">Phiên bản {{.APK.Version}} · {{.APK.MB}} MB</p>
{{else}}
  <div class="card"><h2>Chưa có bản tải</h2><p style="margin:0;color:var(--muted);text-align:center">App Android đang được chuẩn bị, bạn quay lại sau nhé.</p></div>
{{end}}
  <section class="card">
    <h2>Ứng dụng 3 trong 1 dành cho nhà thầu và tổ đội thi công</h2>
    <div class="feat">
      <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M4 8h3l2-3h6l2 3h3v11H4z"/><circle cx="12" cy="13" r="3.5"/></svg>
      <b>Chụp ảnh nhật ký công trình</b>
      <span>Chụp ảnh timemark không chèn quảng cáo, có ngày giờ và vị trí rõ ràng</span>
    </div>
    <div class="feat">
      <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M10 14a4 4 0 0 0 5.66 0l3-3a4 4 0 0 0-5.66-5.66l-1 1"/><path d="M14 10a4 4 0 0 0-5.66 0l-3 3a4 4 0 0 0 5.66 5.66l1-1"/></svg>
      <b>Báo cáo chủ nhà bằng một link</b>
      <span>Tổng hợp ảnh theo công trình, khách hàng theo dõi dễ dàng, không thất lạc trong điện thoại</span>
    </div>
    <div class="feat">
      <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="M4 20V4h9v16M13 9h7v11M3 20h18M7 8h2M7 12h2M7 16h2M16 13h1M16 16h1"/></svg>
      <b>Hình ảnh giúp tìm khách hàng mới</b>
      <span>Vua Thầu dựa vào hình ảnh công trình tạo hồ sơ năng lực để kết nối nhà thầu với khách hàng có nhu cầu phù hợp gần địa điểm công trình đang thi công.</span>
    </div>
  </section>
</main>
<script>
// Chrome giấu tên máy trong User-Agent và không gửi Client Hints khi bấm link có "download": gắn vào link tải cho lời báo lượt tải
(function(){
  var a=document.querySelector('a[download]'),d=navigator.userAgentData;
  if(a&&d&&d.getHighEntropyValues)d.getHighEntropyValues(['model','platformVersion']).then(function(v){
    if(v.model)a.href+='?may='+encodeURIComponent(v.model)+'&android='+encodeURIComponent(v.platformVersion||'');
  }).catch(function(){});
})();
</script>
</body></html>`))
