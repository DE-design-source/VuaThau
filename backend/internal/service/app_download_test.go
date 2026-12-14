package service

import (
	"testing"
	"time"

	"vuathau/backend/internal/repository"
)

func TestAppClientDescribe(t *testing.T) {
	const tail = " AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"
	for _, c := range []struct {
		in              AppClient
		device, browser string
	}{
		{AppClient{UserAgent: "Mozilla/5.0 (Linux; Android 10; K)" + tail}, "Android", "Chrome"},
		{AppClient{UserAgent: "Mozilla/5.0 (Linux; Android 10; K)" + tail, Model: "CPH2591", OSVersion: "15.0.0"}, "CPH2591, Android 15", "Chrome"},
		{AppClient{UserAgent: "Mozilla/5.0 (Linux; Android 14; SM-A546E Build/UP1A.231005.007; wv)" + tail + " Zalo android/12"}, "SM-A546E, Android 14", "Zalo"},
		{AppClient{UserAgent: "AndroidDownloadManager/13 (Linux; U; Android 13; Redmi Note 12 Build/TKQ1)"}, "Redmi Note 12, Android 13", "Trình tải của Android"},
		{AppClient{UserAgent: "Mozilla/5.0 (Linux; U; Android 8.1.0; vi-vn; vivo 1820 Build/O11019)" + tail}, "vivo 1820, Android 8", "Chrome"},
		{AppClient{UserAgent: "Mozilla/5.0 (Linux; Android 14; SAMSUNG SM-S918B) SamsungBrowser/25.0" + tail}, "SAMSUNG SM-S918B, Android 14", "Samsung Internet"},
		{AppClient{UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64)" + tail + " Edg/131.0"}, "Máy tính Windows", "Edge"},
		{AppClient{UserAgent: "Mozilla/5.0 (Android 14; Mobile; rv:131.0) Gecko/131.0 Firefox/131.0"}, "Android 14", "Firefox"},
		{AppClient{UserAgent: "Mozilla/5.0 (X11; Linux x86_64)" + tail, Model: "SM-X205", OSVersion: "14.0.0"}, "SM-X205, Android 14", "Chrome"},
		{AppClient{UserAgent: "Mozilla/5.0 (Linux; Android 10; K)" + tail, Model: "Cập nhật", OSVersion: "xau.vn"}, "Cp nht, Android", "Chrome"},
		{AppClient{UserAgent: "curl/8.1"}, "Không rõ", "Không rõ"},
		{AppClient{}, "Không rõ", "Không rõ"},
		// header giả: không chèn được @all, link, markdown
		{AppClient{UserAgent: "Android", Model: `<at id=all></at> **[x](https://xau.vn)**`}, "at idallat xhttpsxauvn, Android", "Không rõ"},
	} {
		if d, b := c.in.describe(); d != c.device || b != c.browser {
			t.Errorf("%+v: %q / %q, muốn %q / %q", c.in, d, b, c.device, c.browser)
		}
	}
}

func TestAppDownloadCard(t *testing.T) {
	d := AppDownload{App: "Vua Thầu Map", Version: "1.0.11", Code: 12, Size: 39_527_363, Took: 83 * time.Second,
		At: time.Date(2026, 12, 14, 22, 5, 9, 0, VN)}
	_, fields := appDownloadCard(d, &repository.AppDownloadCount{File: 7, Today: 12, Total: 1234}, 3)
	got := map[string]string{}
	for _, f := range fields {
		got[f.Name] = f.Value
	}
	for k, v := range map[string]string{"Tải lúc": "22:05:09, Thứ hai 14/12/2026", "Phiên bản": "1.0.11 (mã 12)", "Tổng lượt tải": "1.234",
		"Hôm nay": "12 lượt", "Riêng bản này": "7 lượt", "Dung lượng": "39,5 MB", "Thời gian tải": "1 phút 23 giây",
		"Chưa báo riêng": "3 lượt trước đó"} {
		if got[k] != v {
			t.Errorf("ô %q = %q, muốn %q", k, got[k], v)
		}
	}
	for in, want := range map[time.Duration]string{200 * time.Millisecond: "Dưới 1 giây", 59 * time.Second: "59 giây", 2 * time.Minute: "2 phút"} {
		if s := tookText(in); s != want {
			t.Errorf("%v: %q, muốn %q", in, s, want)
		}
	}
}
