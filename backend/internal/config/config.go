package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds all runtime configuration, read from environment variables.
type Config struct {
	AppEnv string
	Port   string

	DatabaseURL string

	RedisAddr     string
	RedisPassword string
	RedisDB       int

	JWTSecret string
	JWTExpiry time.Duration

	CORSAllowedOrigins []string

	RateLimitRPS   float64
	RateLimitBurst int
	// Đăng nhập / đăng ký: mỗi IP được AuthRateLimitBurst lần liền, sau đó AuthRateLimitPerMin lần / phút. 0: tắt (test)
	AuthRateLimitBurst  int
	AuthRateLimitPerMin float64
	// App báo mở / rời app (POST /public/app-usage, công khai): mỗi IP được AppUsageRateLimitBurst lần liền, sau đó
	// AppUsageRateLimitPerMin lần / phút (APP_USAGE_RATE_LIMIT_BURST mặc định 10, APP_USAGE_RATE_LIMIT_PER_MIN mặc định 30). 0: tắt (test)
	AppUsageRateLimitBurst  int
	AppUsageRateLimitPerMin float64

	// ---- Nghiệm thu ----

	// DataDir chứa ảnh hồ sơ (anh/) và ảnh biên lai (bienlai/). SAO LƯU thư mục này cùng Postgres.
	DataDir string
	// PublicURL: địa chỉ web quản lý, ghi vào file thông tin trên Google Drive.
	PublicURL string
	// StaticDir: thư mục build của web (frontend/dist). Đặt thì API phục vụ luôn web ở "/".
	StaticDir string

	// AI đọc ảnh (Claude). Bật khi có ANTHROPIC_API_KEY hoặc ANTHROPIC_AUTH_TOKEN (SDK tự đọc).
	AIEnabled   bool
	AIModel     string
	CoverAI     bool   // COVER_AI=1: AI chấm nền ảnh đại diện cho ảnh cũ + ảnh Messenger (tốn tiền AI)
	CoverModel  string // COVER_AI_MODEL: model chấm ảnh đại diện
	AIWorkspace string // ANTHROPIC_WORKSPACE_ID, chỉ cần với key cá nhân (sk-ant-usr-...)
	// GEMINI_API_KEY: AI đọc ảnh hồ sơ bằng Gemini thay Claude. Trống: dùng Claude như cũ.
	GeminiKey   string
	GeminiModel string // GEMINI_MODEL

	// Tra địa chỉ từ GPS: có key Google thì dùng Google Geocoding, không thì OpenStreetMap.
	GoogleMapsKey string
	// Nền bản đồ Vietmap (Hoàng Sa, Trường Sa đúng chủ quyền) cho web: /map-style/vn.json. Trống: nền cũ.
	VietmapKey string
	// Khách hàng: pipeline Kinh doanh của Dezon Pro (dezon.tech). Trống key: tắt lớp khách hàng.
	DezonTechURL string
	DezonTechKey string
	// DezonDBURL: đọc thẳng CSDL Dezon Pro bằng tài khoản chỉ đọc (ưu tiên hơn khoá API).
	DezonDBURL string
	// CTV từ form tuyển trên Lark Base (dòng tích "Duyệt tham gia"). Trống app id / secret: tắt.
	LarkAPI, LarkAppID, LarkAppSecret, LarkCTVWiki, LarkCTVBase, LarkCTVTable string
	// Nhà thầu đăng ký: Lark Base "Form Đăng ký nhà thầu - Vua Thầu" (bảng + link form cho nút Thêm nhà thầu)
	LarkNTBase, LarkNTTable, LarkNTForm string
	// Danh sách nhà thầu ghi xuống Lark Base mỗi ngày (bảng "Danh sách nhà thầu từ CTV Vua Thầu"). Trống: tắt.
	LarkNTExportBase, LarkNTExportTable string
	// LarkNTReportHook: bot nhóm Lark nhận báo cáo nhà thầu mới thứ 2, thứ 5 (địa chỉ bí mật). Trống: không báo.
	LarkNTReportHook string
	// LarkDownloadHook: bot nhóm Lark nhận lời báo mỗi lượt tải app (địa chỉ bí mật). Trống: không báo.
	LarkDownloadHook string
	// LarkUsageHook: bot nhóm Lark nhận báo cáo dùng app hằng ngày và thẻ "Máy bỏ app" (LARK_APP_USAGE_WEBHOOK;
	// trống: dùng LARK_APP_DOWNLOAD_WEBHOOK; cả hai trống: không báo).
	LarkUsageHook string
	// LarkNetHook: bot nhóm Lark nhận báo máy chủ mất mạng ra ngoài quá 5 phút và lúc có mạng lại
	// (LARK_NET_ALERT_WEBHOOK; trống: dùng LarkUsageHook; cả hai trống: không báo).
	LarkNetHook string
	// FCMCredentials: đường dẫn file JSON khoá service account Firebase (ping máy để biết đã gỡ app). Trống: tắt Firebase.
	FCMCredentials string
	// AppGoneDays: máy không mở app quá số ngày này thì coi là đã bỏ app (APP_GONE_DAYS, mặc định 14).
	AppGoneDays int
	// AppReportHour: giờ VN gửi báo cáo dùng app hằng ngày (APP_REPORT_HOUR, mặc định 8).
	AppReportHour int

	// Đăng nhập / đăng ký bằng Google trong app: OAuth client loại Web (id đầu tiên gửi cho app).
	GoogleClientIDs []string

	// Google Drive: mỗi hồ sơ gửi duyệt thành 1 thư mục con. Thiếu refresh token: tắt.
	GDriveClientID     string
	GDriveClientSecret string
	GDriveRefreshToken string
	GDriveFolder       string

	// Hồ sơ CTV gửi qua Messenger (UniInbox / dezon-inbox). INBOX_API_URL + INBOX_API_KEY: đọc qua API riêng của
	// UniInbox (cách chính, 25/11/2026); INBOX_NOTIFY_SECRET: khoá kiểm lời báo UniInbox gửi sang.
	// Chưa có INBOX_API_URL: cách cũ đọc thẳng DB + kho S3 (INBOX_DATABASE_URL...). Cả hai trống: tắt.
	InboxAPIURL       string
	InboxAPIKey       string
	InboxNotifySecret string
	InboxDatabaseURL  string
	InboxS3Endpoint   string
	InboxS3Bucket     string
	InboxS3Access     string
	InboxS3Secret     string
	InboxS3Region     string
	InboxSyncEvery    time.Duration
}

// LoadDotenv: nạp file .env: ở thư mục đang chạy (backend/.env cũ) rồi ở gốc repo (../.env, chỗ đặt .env chung
// của backend + web từ 25/11/2026). Biến đã có trong môi trường luôn được giữ (máy chủ: env_file của docker compose).
func LoadDotenv() {
	_ = godotenv.Load(".env")
	_ = godotenv.Load(filepath.Join("..", ".env"))
}

// Load reads configuration from the environment (sau khi nạp .env, xem LoadDotenv); real environment variables win.
func Load() (*Config, error) {
	LoadDotenv()
	var err error

	cfg := &Config{
		AppEnv:             getEnv("APP_ENV", "development"),
		Port:               getEnv("PORT", "8080"),
		DatabaseURL:        getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/vuathau?sslmode=disable"),
		RedisAddr:          getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword:      getEnv("REDIS_PASSWORD", ""),
		JWTSecret:          getEnv("JWT_SECRET", ""),
		CORSAllowedOrigins: splitCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173")),

		DataDir:            getEnv("DATA_DIR", "./data"),
		PublicURL:          strings.TrimRight(getEnv("PUBLIC_URL", "https://map.vuathau.com.vn"), "/"),
		StaticDir:          getEnv("STATIC_DIR", ""),
		AIEnabled:          os.Getenv("ANTHROPIC_API_KEY") != "" || os.Getenv("ANTHROPIC_AUTH_TOKEN") != "",
		AIModel:            getEnv("AI_MODEL", "claude-opus-5-5"),
		CoverAI:            getEnv("COVER_AI", "") == "1",
		CoverModel:         getEnv("COVER_AI_MODEL", "claude-haiku-5-5"),
		AIWorkspace:        getEnv("ANTHROPIC_WORKSPACE_ID", ""),
		GeminiKey:          getEnv("GEMINI_API_KEY", ""),
		GeminiModel:        getEnv("GEMINI_MODEL", "gemini-3.8-flash"),
		GoogleMapsKey:      getEnv("GOOGLE_MAPS_API_KEY", ""),
		VietmapKey:         getEnv("VIETMAP_API_KEY", ""),
		DezonTechURL:       getEnv("DEZON_TECH_URL", "https://dezon.tech"),
		DezonTechKey:       getEnv("DEZON_TECH_KEY", ""),
		DezonDBURL:         getEnv("DEZON_DB_URL", ""),
		LarkAPI:            getEnv("LARK_API", "https://open.larksuite.com"),
		LarkAppID:          getEnv("LARK_APP_ID", ""),
		LarkAppSecret:      getEnv("LARK_APP_SECRET", ""),
		LarkCTVWiki:        getEnv("LARK_CTV_WIKI", "IHe0wydh5iKw86kKlxulFtaWgSd"),
		LarkCTVBase:        getEnv("LARK_CTV_BASE", ""),
		LarkCTVTable:       getEnv("LARK_CTV_TABLE", "tbl99o12jAXbRDpc"),
		LarkNTBase:         getEnv("LARK_NT_BASE", "FddBboAtMawxDWsDNE6lbtMagxd"),
		LarkNTTable:        getEnv("LARK_NT_TABLE", "tblTwViWQQB2gLcG"),
		LarkNTForm:         getEnv("LARK_NT_FORM", "https://decox-design-center.sg.larksuite.com/share/base/form/shrlg2APTfAQsFZuDwtuG9vNjmf"),
		LarkDownloadHook:   getEnv("LARK_APP_DOWNLOAD_WEBHOOK", ""),
		FCMCredentials:     strings.TrimSpace(getEnv("FCM_CREDENTIALS", "")),
		AppGoneDays:        intEnv("APP_GONE_DAYS", 14, 1, 365),
		AppReportHour:      intEnv("APP_REPORT_HOUR", 8, 0, 23),
		LarkNTExportBase:   getEnv("LARK_NT_EXPORT_BASE", "RnwEb8JVxa1pbDs8JT0lz8JAgce"),
		LarkNTExportTable:  getEnv("LARK_NT_EXPORT_TABLE", "tbl18zGiAqPy0iyg"),
		LarkNTReportHook:   getEnv("LARK_NT_REPORT_WEBHOOK", ""),
		GoogleClientIDs:    splitCSV(getEnv("GOOGLE_CLIENT_IDS", "")),
		GDriveClientID:     getEnv("GDRIVE_CLIENT_ID", ""),
		GDriveClientSecret: getEnv("GDRIVE_CLIENT_SECRET", ""),
		GDriveRefreshToken: getEnv("GDRIVE_REFRESH_TOKEN", ""),
		GDriveFolder:       getEnv("GDRIVE_FOLDER", ""),
		InboxAPIURL:        strings.TrimSpace(getEnv("INBOX_API_URL", "")),
		InboxAPIKey:        strings.TrimSpace(getEnv("INBOX_API_KEY", "")),
		InboxNotifySecret:  strings.TrimSpace(getEnv("INBOX_NOTIFY_SECRET", "")),
		InboxDatabaseURL:   strings.TrimPrefix(strings.TrimSpace(getEnv("INBOX_DATABASE_URL", "")), "\ufeff"),
		InboxS3Endpoint:    getEnv("INBOX_S3_ENDPOINT", ""),
		InboxS3Bucket:      getEnv("INBOX_S3_BUCKET", ""),
		InboxS3Access:      getEnv("INBOX_S3_ACCESS_KEY", ""),
		InboxS3Secret:      getEnv("INBOX_S3_SECRET_KEY", ""),
		InboxS3Region:      getEnv("INBOX_S3_REGION", "us-east-1"),
	}
	cfg.LarkUsageHook = getEnv("LARK_APP_USAGE_WEBHOOK", cfg.LarkDownloadHook)
	cfg.LarkNetHook = getEnv("LARK_NET_ALERT_WEBHOOK", cfg.LarkUsageHook)
	cfg.AppUsageRateLimitBurst = intEnv("APP_USAGE_RATE_LIMIT_BURST", 10, 1, 1000)
	cfg.AppUsageRateLimitPerMin = float64(intEnv("APP_USAGE_RATE_LIMIT_PER_MIN", 30, 1, 6000))
	if cfg.InboxSyncEvery, err = time.ParseDuration(getEnv("INBOX_SYNC_EVERY", "5m")); err != nil {
		return nil, fmt.Errorf("INBOX_SYNC_EVERY: %w", err)
	}

	if cfg.RedisDB, err = strconv.Atoi(getEnv("REDIS_DB", "0")); err != nil {
		return nil, fmt.Errorf("REDIS_DB: %w", err)
	}
	// App điện thoại giữ đăng nhập lâu: mặc định 30 ngày
	if cfg.JWTExpiry, err = time.ParseDuration(getEnv("JWT_EXPIRY", "720h")); err != nil {
		return nil, fmt.Errorf("JWT_EXPIRY: %w", err)
	}
	if cfg.RateLimitRPS, err = strconv.ParseFloat(getEnv("RATE_LIMIT_RPS", "10"), 64); err != nil {
		return nil, fmt.Errorf("RATE_LIMIT_RPS: %w", err)
	}
	if cfg.RateLimitBurst, err = strconv.Atoi(getEnv("RATE_LIMIT_BURST", "40")); err != nil {
		return nil, fmt.Errorf("RATE_LIMIT_BURST: %w", err)
	}
	if cfg.AuthRateLimitBurst, err = strconv.Atoi(getEnv("AUTH_RATE_LIMIT_BURST", "10")); err != nil {
		return nil, fmt.Errorf("AUTH_RATE_LIMIT_BURST: %w", err)
	}
	if cfg.AuthRateLimitPerMin, err = strconv.ParseFloat(getEnv("AUTH_RATE_LIMIT_PER_MIN", "10"), 64); err != nil {
		return nil, fmt.Errorf("AUTH_RATE_LIMIT_PER_MIN: %w", err)
	}
	if len(cfg.JWTSecret) < 32 {
		return nil, errors.New("JWT_SECRET is required and must be at least 32 characters")
	}
	if cfg.JWTExpiry <= 0 {
		return nil, errors.New("JWT_EXPIRY must be positive")
	}
	if cfg.RateLimitRPS <= 0 || cfg.RateLimitBurst <= 0 {
		return nil, errors.New("RATE_LIMIT_RPS and RATE_LIMIT_BURST must be positive")
	}

	return cfg, nil
}

// DriveEnabled: đủ thông tin để đẩy hồ sơ lên Google Drive.
func (c *Config) DriveEnabled() bool {
	return c.GDriveClientID != "" && c.GDriveClientSecret != "" && c.GDriveRefreshToken != "" && c.GDriveFolder != ""
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

// intEnv: số nguyên trong [lo, hi]; trống hoặc sai thì dùng mặc định (không chặn khởi động).
func intEnv(key string, fallback, lo, hi int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key))); err == nil && n >= lo && n <= hi {
		return n
	}
	return fallback
}

func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
