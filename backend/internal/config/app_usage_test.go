package config

import "testing"

// Báo cáo dùng app: mặc định khi thiếu hoặc sai (không chặn khởi động), webhook riêng hoặc dùng chung webhook lượt tải.
func TestLoadAppUsage(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("JWT_SECRET", "test-secret-test-secret-test-secret")
	t.Setenv("LARK_APP_DOWNLOAD_WEBHOOK", "https://lark.test/tai")
	t.Setenv("LARK_APP_USAGE_WEBHOOK", "")
	t.Setenv("FCM_CREDENTIALS", "")
	t.Setenv("APP_GONE_DAYS", "abc")
	t.Setenv("APP_REPORT_HOUR", "24")
	t.Setenv("APP_USAGE_RATE_LIMIT_BURST", "")
	t.Setenv("APP_USAGE_RATE_LIMIT_PER_MIN", "0")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LarkUsageHook != "https://lark.test/tai" || cfg.FCMCredentials != "" || cfg.AppGoneDays != 14 || cfg.AppReportHour != 8 ||
		cfg.AppUsageRateLimitBurst != 10 || cfg.AppUsageRateLimitPerMin != 30 {
		t.Fatalf("mặc định: %+v", cfg)
	}
	t.Setenv("LARK_APP_USAGE_WEBHOOK", "https://lark.test/dung")
	t.Setenv("FCM_CREDENTIALS", " /khoa/fcm.json ")
	t.Setenv("APP_GONE_DAYS", "30")
	t.Setenv("APP_REPORT_HOUR", "0")
	t.Setenv("APP_USAGE_RATE_LIMIT_BURST", "5")
	t.Setenv("APP_USAGE_RATE_LIMIT_PER_MIN", "60")
	if cfg, err = Load(); err != nil {
		t.Fatal(err)
	}
	if cfg.LarkUsageHook != "https://lark.test/dung" || cfg.FCMCredentials != "/khoa/fcm.json" || cfg.AppGoneDays != 30 || cfg.AppReportHour != 0 ||
		cfg.AppUsageRateLimitBurst != 5 || cfg.AppUsageRateLimitPerMin != 60 {
		t.Fatalf("đặt riêng: %+v", cfg)
	}
}
