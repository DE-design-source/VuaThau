package handler

import (
	"context"
	"fmt"
	"net/http"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/response"
	"vuathau/backend/internal/service"
)

// ContractorHandler: trang Nhà thầu của admin (đăng ký qua form Lark + trích từ ảnh CTV).
type ContractorHandler struct {
	svc     *service.ContractorService
	formURL string // form Lark đăng ký nhà thầu (nút "Thêm nhà thầu")
	login   func(ctx context.Context, phone, as string) (*service.PhoneResult, error)
}

func NewContractorHandler(svc *service.ContractorService, formURL string) *ContractorHandler {
	return &ContractorHandler{svc: svc, formURL: formURL}
}

// List handles GET /api/v1/contractors[?no_name=1] -> { rows, form_url }. Mặc định bỏ dòng chưa có Tên công ty /
// Cá nhân (chỉ có SĐT); no_name=1: trả cả các dòng đó (no_name: true, xếp cuối) cho bộ lọc "Chưa có tên".
func (h *ContractorHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.List(r.Context(), r.URL.Query().Get("no_name") == "1")
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]any{"rows": rows, "form_url": h.formURL})
}

// Get handles GET /api/v1/contractors/{key}
func (h *ContractorHandler) Get(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.Get(r.Context(), r.PathValue("key"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, d)
}

// Sync handles POST /api/v1/contractors/sync: đọc lại form Lark ngay.
func (h *ContractorHandler) Sync(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.SyncLark(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]any{"synced": n, "message": fmt.Sprintf("Đã đọc %d nhà thầu từ form đăng ký.", n)})
}

// Merge handles POST /api/v1/contractors/{key}/merge { into }: gộp dòng chỉ có từ ảnh CTV vào nhà thầu khác.
func (h *ContractorHandler) Merge(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Into string `json:"into"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.Merge(r.Context(), r.PathValue("key"), in.Into, me(r).ID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// Unmerge handles POST /api/v1/contractors/{key}/unmerge { from }: tách 1 nhóm ảnh CTV đã gộp ra thành nhà thầu riêng.
func (h *ContractorHandler) Unmerge(w http.ResponseWriter, r *http.Request) {
	var in struct {
		From string `json:"from"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.Unmerge(r.Context(), r.PathValue("key"), in.From, me(r).ID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// WithLogin: sau khi nhà thầu tự đăng ký, cấp phiên đăng nhập luôn (AuthService.PhoneLogin).
func (h *ContractorHandler) WithLogin(login func(ctx context.Context, phone, as string) (*service.PhoneResult, error)) *ContractorHandler {
	h.login = login
	return h
}

// RegisterApp handles POST /api/v1/auth/register-nt (công khai): nhà thầu tự đăng ký trong app, vào app ngay.
// -> { message } và, khi đã có tài khoản, { user, access_token, expires_in } như đăng nhập bằng SĐT.
func (h *ContractorHandler) RegisterApp(w http.ResponseWriter, r *http.Request) {
	var in service.NTRegisterInput
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.RegisterFromApp(r.Context(), in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	out := map[string]any{"message": m}
	// không cấp được phiên thì báo lỗi: trả câu "Đã tạo tài khoản" mà không có token làm app đứng ở màn đăng ký
	if h.login != nil {
		res, err := h.login(r.Context(), in.Phone, model.RoleNhaThau)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		if res.AuthResult == nil {
			response.Error(w, http.StatusInternalServerError, "Chưa tạo được tài khoản cho số này. Thử lại sau ít phút hoặc liên hệ Vua Thầu.")
			return
		}
		out["user"], out["access_token"], out["expires_in"] = res.User, res.AccessToken, res.ExpiresIn
	}
	response.Success(w, http.StatusCreated, out)
}

// VerifyApp handles POST /api/v1/contractors/{key}/verify (admin): xác minh nhà thầu tự đăng ký trong app, cấp tài khoản
func (h *ContractorHandler) VerifyApp(w http.ResponseWriter, r *http.Request) {
	m, err := h.svc.VerifyApp(r.Context(), r.PathValue("key"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}
