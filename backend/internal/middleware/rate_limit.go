package middleware

import (
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"vuathau/backend/internal/pkg/response"
	"vuathau/backend/internal/pkg/token"
)

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// RateLimit: giới hạn tốc độ trong bộ nhớ, mỗi "khách" 1 xô token.
// Khách = tài khoản đang đăng nhập (token kiểm được chữ ký bằng jwtSecret), còn lại theo IP thật của người dùng.
// (Trước đây theo địa chỉ kết nối: mọi người dùng đi qua Caddy trùng 1 IP nên chung 1 xô 10 yêu cầu/giây.)
func RateLimit(rps float64, burst int, jwtSecret string) func(http.Handler) http.Handler {
	return limit(rps, burst, func(r *http.Request) string { return clientKey(r, jwtSecret) }, "Gửi yêu cầu quá nhanh, chờ vài giây rồi thử lại.")
}

// RateLimitIP: giới hạn theo IP thật, bỏ qua token (đăng nhập / đăng ký: token gửi kèm chưa được kiểm,
// đổi token giả mỗi lần là thành khách mới).
func RateLimitIP(rps float64, burst int) func(http.Handler) http.Handler {
	return limit(rps, burst, func(r *http.Request) string { return "ip:" + ClientIP(r) },
		"Thử đăng nhập quá nhiều lần, chờ 1 phút rồi thử lại.")
}

func limit(rps float64, burst int, key func(*http.Request) string, msg string) func(http.Handler) http.Handler {
	var (
		mu       sync.Mutex
		visitors = make(map[string]*visitor)
	)

	// Evict idle visitors so the map doesn't grow forever.
	go func() {
		for range time.Tick(time.Minute) {
			mu.Lock()
			for ip, v := range visitors {
				if time.Since(v.lastSeen) > 3*time.Minute {
					delete(visitors, ip)
				}
			}
			mu.Unlock()
		}
	}()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := key(r)

			mu.Lock()
			v, ok := visitors[ip]
			if !ok {
				v = &visitor{limiter: rate.NewLimiter(rate.Limit(rps), burst)}
				visitors[ip] = v
			}
			v.lastSeen = time.Now()
			allowed := v.limiter.Allow()
			mu.Unlock()

			if !allowed {
				w.Header().Set("Retry-After", "1")
				response.Error(w, http.StatusTooManyRequests, msg)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientKey: khoá xô giới hạn: tài khoản trong token nếu token kiểm được chữ ký (JWT_SECRET, còn hạn), không thì IP thật.
// Token giả / hết hạn / ký bằng khoá khác: theo IP (trước đây mọi chuỗi "Bearer ..." đều thành khách mới, đổi chuỗi
// mỗi lần là vượt được giới hạn ở tải APK, video, webhook...). Kiểm HS256 chỉ là 1 lần HMAC, không gọi CSDL.
// Đường đăng nhập, đăng ký, trang công khai: luôn theo IP.
func clientKey(r *http.Request, jwtSecret string) string {
	if p := r.URL.Path; strings.HasPrefix(p, "/api/v1/auth/") || strings.HasPrefix(p, "/api/v1/public/") {
		return "ip:" + ClientIP(r)
	}
	if a := r.Header.Get("Authorization"); jwtSecret != "" && strings.HasPrefix(a, "Bearer ") && len(a) < 4096 {
		if c, err := token.Parse(jwtSecret, strings.TrimSpace(strings.TrimPrefix(a, "Bearer "))); err == nil {
			return "u:" + strconv.FormatInt(c.UserID, 10)
		}
	}
	return "ip:" + ClientIP(r)
}

// ClientIP: IP thật của người dùng. Kết nối đến từ mạng nội bộ (Caddy trong docker) thì lấy địa chỉ cuối cùng
// trong X-Forwarded-For (Caddy tự thêm, người dùng không giả được); kết nối thẳng thì lấy địa chỉ kết nối.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsPrivate() || ip.IsLoopback()) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if last := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(last) != nil {
				return last
			}
		}
	}
	return host
}

// Slow: ghi nhật ký yêu cầu chạy lâu hơn limit (đo chỗ nghẽn thật), không ghi query string (có thể chứa chữ ký link).
func Slow(limit time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
			next.ServeHTTP(sw, r)
			if d := time.Since(start); d > limit {
				log.Printf("chậm %s %s %d %s (%d byte vào)", r.Method, r.URL.Path, sw.code, d.Round(time.Millisecond), r.ContentLength)
			}
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int) {
	w.code = c
	w.ResponseWriter.WriteHeader(c)
}

// Flush: giữ khả năng đẩy dữ liệu dần (tải video, file lớn).
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap: http.ResponseController (ServeContent, đặt hạn ghi) tìm được ResponseWriter gốc.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
