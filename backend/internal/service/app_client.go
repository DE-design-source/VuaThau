package service

import (
	"context"
	"regexp"
	"strings"
)

// AppClient: thông tin máy tải app mà trình duyệt gửi kèm. Không gồm IP.
type AppClient struct {
	UserAgent string
	Model     string // tên máy trang tải gắn vào link (Chrome), vd "SM-A546E"
	OSVersion string // vd "14.0.0"
}

var majorRE = regexp.MustCompile(`^\d{1,3}`)

// "Android 14; SM-A546E Build/UP1A": số bản Android, tên máy (bỏ đoạn ngôn ngữ kiểu "vi-vn" của máy đời cũ)
var androidRE = regexp.MustCompile(`Android (\d+)[\d.]*(?:; [a-z]{2}[-_][a-zA-Z]{2})?(?:; ([^;)]+))?`)

// Thứ tự quan trọng: trình duyệt nào cũng tự ghi thêm "Chrome" hoặc "Safari".
var browsers = []struct{ key, name string }{
	{"Zalo", "Zalo"}, {"FBAN", "Facebook"}, {"FBAV", "Facebook"}, {"FB_IAB", "Facebook"},
	{"AndroidDownloadManager", "Trình tải của Android"}, {"coc_coc", "Cốc Cốc"},
	{"SamsungBrowser", "Samsung Internet"}, {"EdgA/", "Edge"}, {"Edg/", "Edge"}, {"OPR/", "Opera"},
	{"MiuiBrowser", "Trình duyệt Xiaomi"}, {"HeyTapBrowser", "Trình duyệt OPPO"}, {"VivoBrowser", "Trình duyệt vivo"},
	{"Firefox/", "Firefox"}, {"CriOS", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"},
}

// describe: tên thiết bị và trình duyệt để hiện trong lời báo.
func (c AppClient) describe() (device, browser string) {
	ua, named := c.UserAgent, headerText(c.Model)
	browser = "Không rõ"
	for _, b := range browsers {
		if strings.Contains(ua, b.key) {
			browser = b.name
			break
		}
	}
	switch {
	case strings.Contains(ua, "Android"), named != "": // Chrome bật "Trang web cho máy tính": UA không còn chữ Android
		var model, version string
		if m := androidRE.FindStringSubmatch(ua); m != nil {
			version = m[1]
			model, _, _ = strings.Cut(m[2], " Build/")
		}
		switch model = headerText(model); model {
		case "K": // Chrome giấu máy thật: luôn ghi "Android 10; K"
			model, version = "", ""
		case "Mobile", "Tablet": // Firefox không ghi tên máy
			model = ""
		}
		if named != "" {
			model = named
		}
		if v := majorRE.FindString(c.OSVersion); v != "" {
			version = v
		}
		device = strings.TrimSpace("Android " + version)
		if model != "" {
			device = model + ", " + device
		}
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		device = "iPhone / iPad"
	case strings.Contains(ua, "Windows"):
		device = "Máy tính Windows"
	case strings.Contains(ua, "Macintosh"):
		device = "Máy Mac"
	case strings.Contains(ua, "Linux"):
		device = "Máy tính Linux"
	default:
		device = "Không rõ"
	}
	return device, browser
}

// headerText: người tải tự đặt được các chữ này, nên chỉ giữ ký tự thường gặp trong tên máy. Bỏ dấu chấm và mọi
// ký tự khác để không chèn được link, @all hay markdown vào nhóm Lark.
func headerText(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == ' ', r == '-', r == '+':
			return r
		}
		return -1
	}, s)
	return truncate(s, 25)
}

// KindAppBuild: bản app BuildMap đầu tiên có ô Loại công trình (1.0.13, versionCode 14). App gửi versionCode ở header
// X-App-Build (handler đọc, gắn vào ctx bằng WithAppBuild).
const KindAppBuild = 14

type appBuildKey struct{}

// WithAppBuild: gắn versionCode app (header X-App-Build, 0 = không gửi: app cũ / web) vào ctx.
func WithAppBuild(ctx context.Context, build int) context.Context {
	return context.WithValue(ctx, appBuildKey{}, build)
}

// AppBuild: versionCode app của request (0 = không rõ).
func AppBuild(ctx context.Context) int {
	b, _ := ctx.Value(appBuildKey{}).(int)
	return b
}

// KindAware: người gửi biết ô Loại công trình (bắt buộc chọn khi gửi duyệt): body có khoá "kind" (sent), hoặc app
// BuildMap từ bản KindAppBuild. Không phát hiện được (app cũ, X-App-Build không gửi): không bắt buộc.
func KindAware(ctx context.Context, sent bool) bool {
	return sent || AppBuild(ctx) >= KindAppBuild
}
