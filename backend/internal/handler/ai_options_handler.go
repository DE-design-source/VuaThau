package handler

import (
	"net/http"

	"vuathau/backend/internal/service"
)

// AIOptions handles GET /api/v1/settings/ai-options (admin, người kiểm duyệt):
// { model, timeout, retries, check, check_wait, models, default_model, min_timeout, max_timeout, max_retries, max_check_wait }
func (h *HouseHandler) AIOptions(w http.ResponseWriter, r *http.Request) {
	ok(w, h.svc.AIOptions(r.Context()))
}

// SaveAIOptions handles PUT /api/v1/settings/ai-options (admin, người kiểm duyệt): { model, timeout, retries, check, check_wait }
func (h *HouseHandler) SaveAIOptions(w http.ResponseWriter, r *http.Request) {
	var in service.AIOptions
	if !bodyOr400(w, r, &in) {
		return
	}
	m, res, err := h.svc.SaveAIOptions(r.Context(), me(r), in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]any{"message": m, "options": res})
}
