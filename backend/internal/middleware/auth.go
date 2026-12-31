package middleware

import (
	"context"
	"errors"
	"net/http"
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

// AppRoleHeader: app gửi "thamdinh" khi đăng nhập bằng ô Thẩm định viên. Không gửi (đăng nhập ô Cộng tác viên) thì CTV
// có quyền thẩm định vẫn chỉ là CTV: không thấy mục Thẩm định, không chấm phiếu (góp ý 18/12/2026).
const AppRoleHeader = "X-App-Role"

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
			} else if u.Role == model.RoleCTV && u.Appraiser && r.Header.Get(AppRoleHeader) != model.RoleThamDinh {
				// Đăng nhập ô nào vào đúng vai trò ô đó (góp ý 31/12/2026): chỉ ô Thẩm định viên mới có quyền thẩm định;
				// bỏ "vào ô nào cũng là thẩm định viên" (29/12/2026)
				ctv := *u
				ctv.Appraiser = false
				u = &ctv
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

// OptionalUserID: id người đăng nhập nếu request kèm token hợp lệ (như Auth + Session) và tài khoản không khoá; không thì 0.
// Không bao giờ trả 401: dùng cho API nhận cả người chưa đăng nhập (app gặp 401 là tự đăng xuất).
func OptionalUserID(r *http.Request, jwtSecret string, lookup UserLookup) int64 {
	tok := bearerToken(r)
	if tok == "" || len(tok) > 4096 || lookup == nil {
		return 0
	}
	claims, err := token.Parse(jwtSecret, tok)
	if err != nil {
		return 0
	}
	u, err := lookup(r.Context(), claims.UserID)
	if err != nil || u == nil || u.TokenVersion != claims.Ver || u.Locked != model.LockedNone {
		return 0
	}
	return u.ID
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
