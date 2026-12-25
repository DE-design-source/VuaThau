package handler

import (
	"net/http"
	"strconv"

	"vuathau/backend/internal/middleware"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/response"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/service"
)

// Trang sale: bản đồ, dự án, nhà thầu (không có CTV, không có tiền).
// Tài khoản sale chỉ thấy công trình đã duyệt (phân quyền v0.5); admin / thẩm định viên thấy cả đang chờ duyệt.
// saleCTVAllowed: CTV chỉ vào danh sách / chi tiết dự án khi có quyền thẩm định (mục Thẩm định trên app, 16/12/2026).
func saleCTVAllowed(w http.ResponseWriter, r *http.Request) bool {
	u := middleware.UserFromContext(r.Context())
	if u != nil && u.Role == model.RoleCTV && !u.Appraises() {
		writeServiceError(w, service.ErrForbidden)
		return false
	}
	return true
}

func saleApprovedOnly(r *http.Request) bool {
	u := middleware.UserFromContext(r.Context())
	return u != nil && u.Role == model.RoleSale
}

// SaleMap handles GET /api/v1/sale/map?province=&ctv=
func (h *HouseHandler) SaleMap(w http.ResponseWriter, r *http.Request) {
	ctv, _ := strconv.ParseInt(r.URL.Query().Get("ctv"), 10, 64)
	res, err := h.svc.SaleMap(r.Context(), r.URL.Query().Get("province"), ctv, saleApprovedOnly(r))
	if err == nil {
		err = h.svc.SaleMapLayers(r.Context(), middleware.UserFromContext(r.Context()), res)
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// SaleProjects handles GET /api/v1/sale/projects?q=&province=&contractor=&page=
func (h *HouseHandler) SaleProjects(w http.ResponseWriter, r *http.Request) {
	if !saleCTVAllowed(w, r) {
		return
	}
	q := r.URL.Query()
	f := repository.SaleFilter{Q: q.Get("q"), Province: q.Get("province"), Contractor: q.Get("contractor"), Approved: saleApprovedOnly(r)}
	// thẩm định viên (CTV) lọc Đã chấm / Chưa chấm theo phiếu của mình: ?phieu=da|chua
	if u := middleware.UserFromContext(r.Context()); u != nil && u.Role == model.RoleCTV {
		f.ScoredBy, f.Scored = u.ID, q.Get("phieu")
		// quét quanh tôi (25/12/2026): ?lat=&lng=&r=500|1000|2000|5000 (mét)
		if q.Get("r") != "" {
			n, valid := saleNear(q.Get("lat"), q.Get("lng"), q.Get("r"))
			if !valid {
				response.Error(w, http.StatusBadRequest, "Vị trí hoặc bán kính không hợp lệ.")
				return
			}
			f.Near = n
		}
	}
	res, err := h.svc.SaleProjects(r.Context(), f, queryInt(r, "page", 1))
	if err == nil {
		err = h.svc.AppraiserProjects(r.Context(), middleware.UserFromContext(r.Context()), res.Rows)
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// saleNear: vị trí trong khoảng toạ độ hợp lệ, bán kính 1 trong 4 mức app cho chọn.
func saleNear(lat, lng, radius string) (*repository.SaleNear, bool) {
	la, err1 := strconv.ParseFloat(lat, 64)
	lo, err2 := strconv.ParseFloat(lng, 64)
	m, err3 := strconv.Atoi(radius)
	if err1 != nil || err2 != nil || err3 != nil || la < -90 || la > 90 || lo < -180 || lo > 180 {
		return nil, false
	}
	switch m {
	case 500, 1000, 2000, 5000:
		return &repository.SaleNear{Lat: la, Lng: lo, M: m}, true
	}
	return nil, false
}

// SaleProject handles GET /api/v1/sale/projects/{id}
func (h *HouseHandler) SaleProject(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	if !saleCTVAllowed(w, r) {
		return
	}
	res, err := h.svc.SaleProject(r.Context(), id, saleApprovedOnly(r))
	if err == nil {
		one := []repository.SaleProject{*res.SaleProject}
		if err = h.svc.AppraiserProjects(r.Context(), middleware.UserFromContext(r.Context()), one); err == nil {
			*res.SaleProject = one[0]
		}
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Contractors handles GET /api/v1/sale/contractors?q=
func (h *HouseHandler) Contractors(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Contractors(r.Context(), r.URL.Query().Get("q"), saleApprovedOnly(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]any{"rows": res})
}
