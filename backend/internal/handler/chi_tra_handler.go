package handler

import (
	"net/http"
	"strconv"

	"vuathau/backend/internal/service"
)

// ChiTraHandler: Chi trả CTV (slide Mai 19/12/2026): tài khoản thử, nhắc bổ sung tài khoản, thắc mắc tiền, bảng tách
// cách tính tiền hồ sơ.
type ChiTraHandler struct {
	svc    service.ChiTraService
	houses service.HouseService
}

func NewChiTraHandler(svc service.ChiTraService, houses service.HouseService) *ChiTraHandler {
	return &ChiTraHandler{svc: svc, houses: houses}
}

// State handles GET /api/v1/ctvs/{id}/chi-tra -> { is_test, bank_reminded_at, complaints }
func (h *ChiTraHandler) State(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	res, err := h.svc.State(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// SetTest handles PUT /api/v1/ctvs/{id}/test {on}
func (h *ChiTraHandler) SetTest(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var in struct {
		On bool `json:"on"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.SetTest(r.Context(), me(r), id, in.On)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// RemindBank handles POST /api/v1/ctvs/{id}/remind-bank
func (h *ChiTraHandler) RemindBank(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	m, err := h.svc.RemindBank(r.Context(), me(r), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// AddComplaint handles POST /api/v1/ctvs/{id}/complaints {house_id, note}
func (h *ChiTraHandler) AddComplaint(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var in struct {
		HouseID *int64 `json:"house_id"`
		Note    string `json:"note"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.AddComplaint(r.Context(), me(r), id, in.HouseID, in.Note)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// ResolveComplaint handles POST /api/v1/complaints/{id}/resolve
func (h *ChiTraHandler) ResolveComplaint(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	m, err := h.svc.ResolveComplaint(r.Context(), me(r), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// HouseComplaints handles GET /api/v1/complaints?house_id= -> { rows }: thắc mắc chưa xử lý của 1 hồ sơ.
func (h *ChiTraHandler) HouseComplaints(w http.ResponseWriter, r *http.Request) {
	hid, err := strconv.ParseInt(r.URL.Query().Get("house_id"), 10, 64)
	if err != nil || hid <= 0 {
		writeServiceError(w, service.ErrInvalidInput)
		return
	}
	rows, err := h.svc.HouseComplaints(r.Context(), hid)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]any{"rows": rows})
}

// Price handles GET /api/v1/houses/{id}/price -> bảng tách cách tính tiền hồ sơ
func (h *ChiTraHandler) Price(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	res, err := h.houses.Price(appCtx(r), me(r), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}
