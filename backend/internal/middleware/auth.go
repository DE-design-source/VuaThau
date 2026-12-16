package middleware

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/response"
	"vuathau/backend/internal/pkg/token"
	"vuathau/backend/internal/repository"
)

type ctxKey int

const (
	userIDKey ctxKey = iota
	tokenVerKey
	userKey
)

// Auth validates the JWT and stores the user id in the request context.
// The token is read from "Authorization: Bearer <token>"; for WebSocket
// upgrade requests (browsers can't set headers) it may be passed as ?token=.
func Auth(jwtSecret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tok := bearerToken(r)
			if tok == "" && strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
				tok = r.URL.Query().Get("token")
			}
			if tok == "" {
				response.Error(w, http.StatusUnauthorized, "Chưa đăng nhập.")
				return
			}

			claims, err := token.Parse(jwtSecret, tok)
			if err != nil {
				response.Error(w, http.StatusUnauthorized, "Hết phiên đăng nhập, đăng nhập lại nhé.")
				return
			}

			ctx := context.WithValue(r.Context(), userIDKey, claims.UserID)
			ctx = context.WithValue(ctx, tokenVerKey, claims.Ver)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// WebRoleHeader: web quản lý gửi vai trò muốn dùng (hiện chỉ "thamdinh" cho CTV có quyền thẩm định).
const WebRoleHeader = "X-Web-Role"

// WebViewHeader: tab Thẩm định của admin gửi "thamdinh" (xem Session).
const WebViewHeader = "X-Web-View"

// UserLookup đọc người dùng theo id (repository; không có: repository.ErrNotFound).
type UserLookup func(ctx context.Context, id int64) (*model.User, error)

// Session (sau Auth): nạp người dùng, chặn token cũ (đã đổi mật khẩu / bị khoá) và tài khoản bị khoá.
// roles: chỉ cho các vai trò này (trống = mọi vai trò).
func Session(lookup UserLookup, roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, _ := UserIDFromContext(r.Context())
			ver, _ := r.Context().Value(tokenVerKey).(int)
			u, err := lookup(r.Context(), id)
			if err != nil && !errors.Is(err, repository.ErrNotFound) {
				// DB lỗi tạm thời (khởi động lại, hết kết nối): không trả 401, app nhận 401 là xoá phiên đăng nhập
				response.Error(w, http.StatusServiceUnavailable, "Máy chủ đang bận, thử lại sau ít giây.")
				return
			}
			if err != nil || u == nil || u.TokenVersion != ver || u.Locked == model.LockedDeleted {
				response.Error(w, http.StatusUnauthorized, "Hết phiên đăng nhập, đăng nhập lại nhé.")
				return
			}
			if u.Locked != model.LockedNone {
				response.Error(w, http.StatusForbidden, "Tài khoản đã bị khoá. Liên hệ Vua Thầu để được mở lại.")
				return
			}
			// Web thẩm định viên (16/12/2026): CTV có quyền thẩm định mở web (gửi X-Web-Role: thamdinh) dùng quyền và cách
			// che dữ liệu của vai trò thẩm định, giao diện kiểu admin. App không gửi header này nên vẫn là CTV.
			if u.Role == model.RoleCTV && u.Appraises() && r.Header.Get(WebRoleHeader) == model.RoleThamDinh {
				web := *u
				web.Role = model.RoleThamDinh
				u = &web
			}
			// Tab Thẩm định của admin (góp ý 16/12/2026): web gửi X-Web-View: thamdinh, admin chấm phiếu và xem hồ sơ như
			// thẩm định viên (không thấy tiền). Chỉ đổi ở đường dẫn có cho thẩm định viên; đường dẫn khác (sửa thông tin
			// công trình...) vẫn là admin.
			if u.Role == model.RoleAdmin && r.Header.Get(WebViewHeader) == model.RoleThamDinh && slices.Contains(roles, model.RoleThamDinh) {
				view := *u
				view.Role = model.RoleThamDinh
				u = &view
			}
			if len(roles) > 0 {
				allowed := false
				for _, role := range roles {
					allowed = allowed || u.Role == role
				}
				if !allowed {
					response.Error(w, http.StatusForbidden, "Bạn không có quyền với trang này.")
					return
				}
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
		})
	}
}

func UserIDFromContext(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userIDKey).(int64)
	return id, ok
}

// UserFromContext: người đang đăng nhập (sau middleware Session).
func UserFromContext(ctx context.Context) *model.User {
	u, _ := ctx.Value(userKey).(*model.User)
	return u
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}
