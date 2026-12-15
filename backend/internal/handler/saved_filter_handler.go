package handler

import (
	"net/http"

	"vuathau/backend/internal/pkg/response"
	"vuathau/backend/internal/service"
)

// SavedFilterHandler: bộ lọc đã lưu (admin, kế toán, sale).
type SavedFilterHandler struct{ svc *service.SavedFilterService }

func NewSavedFilterHandler(svc *service.SavedFilterService) *SavedFilterHandler {
	return &SavedFilterHandler{svc: svc}
}

// List handles GET /api/v1/saved-filters?page=map -> {rows: [{id, name, query, shared, mine, created_at}]}
func (h *SavedFilterHandler) List(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.List(r.Context(), me(r), r.URL.Query().Get("page"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Create handles POST /api/v1/saved-filters {page, name, query, shared} -> bộ lọc vừa lưu (201)
func (h *SavedFilterHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in service.SavedFilterInput
	if !bodyOr400(w, r, &in) {
		return
	}
	res, err := h.svc.Create(r.Context(), me(r), in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	response.Success(w, http.StatusCreated, res)
}

// Delete handles DELETE /api/v1/saved-filters/{id}
func (h *SavedFilterHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	m, err := h.svc.Delete(r.Context(), me(r), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}
