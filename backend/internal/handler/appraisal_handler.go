package handler

import (
	"io"
	"net/http"

	"vuathau/backend/internal/service"
)

// AppraisalHandler: phiếu thẩm định công trình (chỉ thẩm định viên).
type AppraisalHandler struct{ svc *service.AppraisalService }

func NewAppraisalHandler(svc *service.AppraisalService) *AppraisalHandler {
	return &AppraisalHandler{svc: svc}
}

// Get handles GET /api/v1/houses/{id}/appraisal
func (h *AppraisalHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	res, err := h.svc.Get(r.Context(), me(r), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Save handles PUT /api/v1/houses/{id}/appraisal {scores: {key: 1..4}, note}
func (h *AppraisalHandler) Save(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var in service.AppraisalInput
	if !bodyOr400(w, r, &in) {
		return
	}
	res, m, err := h.svc.Save(r.Context(), me(r), id, in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]any{"message": m, "appraisal": res})
}

// Summary handles GET /api/v1/houses/{id}/appraisals (admin, sale): mọi phiếu thẩm định + điểm trung bình
func (h *AppraisalHandler) Summary(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	res, err := h.svc.Summary(r.Context(), me(r), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Transcribe handles POST /api/v1/appraisal/transcribe: thân là đoạn ghi âm (Content-Type: audio/...), trả {text}.
func (h *AppraisalHandler) Transcribe(w http.ResponseWriter, r *http.Request) {
	audio, err := io.ReadAll(http.MaxBytesReader(w, r.Body, service.MaxNoteAudio+1))
	if err != nil && len(audio) <= service.MaxNoteAudio {
		writeServiceError(w, err)
		return
	}
	text, err := h.svc.Transcribe(r.Context(), me(r), audio, r.Header.Get("Content-Type"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]string{"text": text})
}
