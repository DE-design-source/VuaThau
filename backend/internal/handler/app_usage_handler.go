package handler

import (
	"net/http"

	"vuathau/backend/internal/middleware"
	"vuathau/backend/internal/service"
)

// AppUsageHandler: app báo mở / rời app (POST /public/app-usage).
type AppUsageHandler struct {
	svc    *service.AppUsageService
	secret string
	lookup middleware.UserLookup
}

func NewAppUsageHandler(svc *service.AppUsageService, jwtSecret string, lookup middleware.UserLookup) *AppUsageHandler {
	return &AppUsageHandler{svc: svc, secret: jwtSecret, lookup: lookup}
}

// Report: công khai. Token đúng thì gắn tài khoản cho máy; token sai / hết hạn vẫn nhận, không trả 401.
func (h *AppUsageHandler) Report(w http.ResponseWriter, r *http.Request) {
	var in struct {
		InstallID  string  `json:"install_id"`
		Event      string  `json:"event"`
		Seconds    float64 `json:"seconds"`
		Platform   string  `json:"platform"`
		AppVersion string  `json:"app_version"`
		OSVersion  string  `json:"os_version"`
		PushToken  string  `json:"push_token"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	err := h.svc.Report(r.Context(), service.AppUsageReport{InstallID: in.InstallID, Event: in.Event, Seconds: in.Seconds,
		Platform: in.Platform, AppVersion: in.AppVersion, OSVersion: in.OSVersion, PushToken: in.PushToken,
		UserID: middleware.OptionalUserID(r, h.secret, h.lookup)})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]bool{"ok": true})
}
