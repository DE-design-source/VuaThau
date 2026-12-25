package handler

import (
	"io"
	"net/http"
	"strings"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/response"
	"vuathau/backend/internal/service"
)

// SupportHandler: chat hỗ trợ trong app (CTV, nhà thầu hỏi; admin, kế toán trả lời ở web).
type SupportHandler struct{ svc *service.SupportService }

func NewSupportHandler(svc *service.SupportService) *SupportHandler { return &SupportHandler{svc: svc} }

// Threads handles GET /api/v1/support/threads?status=&q=
func (h *SupportHandler) Threads(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res, err := h.svc.List(r.Context(), me(r), q.Get("status"), q.Get("q"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Unread handles GET /api/v1/support/unread -> { count, latest }
func (h *SupportHandler) Unread(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Unread(r.Context(), me(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Houses handles GET /api/v1/support/houses: hồ sơ của CTV để chọn khi hỏi
func (h *SupportHandler) Houses(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Houses(r.Context(), me(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Create handles POST /api/v1/support/threads {topic, house_id, text}
func (h *SupportHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in service.SupportCreate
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

// Thread handles GET /api/v1/support/threads/{id} -> { thread, messages, hours }
func (h *SupportHandler) Thread(w http.ResponseWriter, r *http.Request) {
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

// Send handles POST /api/v1/support/threads/{id}/messages: JSON {text} hoặc multipart (text, photo)
func (h *SupportHandler) Send(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var text string
	var photo []byte
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		r.Body = http.MaxBytesReader(w, r.Body, 9<<20)
		if err := r.ParseMultipartForm(9 << 20); err != nil {
			response.Error(w, http.StatusBadRequest, "Ảnh quá lớn, tối đa 8MB.")
			return
		}
		text = r.FormValue("text")
		if f, _, err := r.FormFile("photo"); err == nil {
			defer f.Close()
			if photo, err = io.ReadAll(f); err != nil {
				response.Error(w, http.StatusBadRequest, "Không đọc được ảnh.")
				return
			}
		}
	} else {
		var in struct {
			Text string `json:"text"`
		}
		if !bodyOr400(w, r, &in) {
			return
		}
		text = in.Text
	}
	m, err := h.svc.Send(r.Context(), me(r), id, text, photo)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	response.Success(w, http.StatusCreated, m)
}

// Photo handles GET /api/v1/support/messages/{id}/photo?small=1
func (h *SupportHandler) Photo(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	b, err := h.svc.Photo(r.Context(), me(r), id, r.URL.Query().Get("small") == "1")
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(b))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(b)
}

// Close handles POST /api/v1/support/threads/{id}/close (nhân viên)
func (h *SupportHandler) Close(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	if err := h.svc.Close(r.Context(), me(r), id); err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, "Đã đóng câu hỏi.")
}

// Rate handles POST /api/v1/support/threads/{id}/rate {rating, note}
func (h *SupportHandler) Rate(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var in struct {
		Rating int    `json:"rating"`
		Note   string `json:"note"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	if err := h.svc.Rate(r.Context(), me(r), id, in.Rating, in.Note); err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, "Đã gửi đánh giá.")
}

// Reopen handles POST /api/v1/support/threads/{id}/reopen
func (h *SupportHandler) Reopen(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	if err := h.svc.Reopen(r.Context(), me(r), id); err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, "Đã mở lại câu hỏi.")
}

// Hours handles GET /api/v1/support/hours
func (h *SupportHandler) Hours(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Hours(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// SaveHours handles PUT /api/v1/settings/support-hours {open_min, close_min, days} (admin, Cấu hình)
func (h *SupportHandler) SaveHours(w http.ResponseWriter, r *http.Request) {
	var in model.SupportHours
	if !bodyOr400(w, r, &in) {
		return
	}
	res, err := h.svc.SaveHours(r.Context(), in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}
