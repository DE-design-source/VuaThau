package handler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"time"

	"vuathau/backend/internal/middleware"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/response"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/service"
)

type HouseHandler struct {
	svc service.HouseService
}

func NewHouseHandler(svc service.HouseService) *HouseHandler {
	return &HouseHandler{svc: svc}
}

// readFiles: các file của trường key trong form multipart, tối đa max file (mỗi file dưới 20MB).
// File nằm ở file tạm (multipart), chỉ đọc vào RAM khi service xử lý tới (service.LazyUpload): 1 lượt tải 20 ảnh
// không còn giữ 400MB trong RAM. Kiểm ảnh / biên lai: max = 1.
func readFiles(w http.ResponseWriter, r *http.Request, key string, max int) ([]service.Upload, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, int64(max+1)*(service.MaxFileBytes+1<<20))
	// chỉ ô chữ (meta) và file rất nhỏ nằm trong RAM; ảnh ra file tạm, service đọc từng ảnh khi tới lượt
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		response.Error(w, http.StatusBadRequest, fmt.Sprintf("Không đọc được ảnh gửi lên (tối đa %d ảnh, mỗi ảnh dưới 20MB).", max))
		return nil, false
	}
	out := []service.Upload{}
	for _, fh := range r.MultipartForm.File[key] {
		out = append(out, service.LazyUpload(fh.Filename, func() ([]byte, error) {
			f, err := fh.Open()
			if err != nil {
				return nil, err
			}
			defer f.Close()
			return io.ReadAll(io.LimitReader(f, service.MaxFileBytes+1))
		}))
	}
	return out, true
}

func me(r *http.Request) *model.User { return middleware.UserFromContext(r.Context()) }

// Home handles GET /api/v1/ctv/home?tab=&offset=
func (h *HouseHandler) Home(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.CTVHome(r.Context(), me(r), r.URL.Query().Get("tab"), queryInt(r, "offset", 0))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Income handles GET /api/v1/ctv/income
func (h *HouseHandler) Income(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Income(r.Context(), me(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// CTVMap handles GET /api/v1/ctv/map
func (h *HouseHandler) CTVMap(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.CTVMap(r.Context(), me(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// SearchPlace handles GET /api/v1/geo/search?q=: tìm địa điểm cho ô tìm trên bản đồ.
func (h *HouseHandler) SearchPlace(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.SearchPlace(r.Context(), me(r), r.URL.Query().Get("q"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Geocode handles GET /api/v1/geocode?lat=&lng=
func (h *HouseHandler) Geocode(w http.ResponseWriter, r *http.Request) {
	lat, err1 := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lng, err2 := strconv.ParseFloat(r.URL.Query().Get("lng"), 64)
	if err1 != nil || err2 != nil || lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		response.Error(w, http.StatusBadRequest, "Toạ độ không hợp lệ.")
		return
	}
	ok(w, map[string]string{"address": h.svc.Geocode(r.Context(), lat, lng)})
}

// CheckPhoto handles POST /api/v1/photos/check (multipart file, meta)
func (h *HouseHandler) CheckPhoto(w http.ResponseWriter, r *http.Request) {
	files, valid := readFiles(w, r, "file", 1)
	if !valid {
		return
	}
	if len(files) == 0 {
		response.Error(w, http.StatusBadRequest, "Chưa có ảnh.")
		return
	}
	res, err := h.svc.CheckPhoto(r.Context(), me(r), files[0], r.FormValue("meta"), r.FormValue("sha"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Create handles POST /api/v1/houses (multipart files, meta)
func (h *HouseHandler) Create(w http.ResponseWriter, r *http.Request) {
	files, valid := readFiles(w, r, "files", model.MaxPhotos)
	if !valid {
		return
	}
	// appraised_house: thẩm định viên chụp từ trang thẩm định công trình (30/12/2026)
	of, _ := strconv.ParseInt(r.FormValue("appraised_house"), 10, 64)
	res, err := h.svc.Create(r.Context(), me(r), files, r.FormValue("meta"), r.FormValue("request_id"), of)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	status := http.StatusOK
	if res.HouseID != nil {
		status = http.StatusCreated
	}
	response.Success(w, status, res)
}

// AddPhotos handles POST /api/v1/houses/{id}/photos
func (h *HouseHandler) AddPhotos(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	files, valid := readFiles(w, r, "files", model.MaxPhotos)
	if !valid {
		return
	}
	res, err := h.svc.AddPhotos(r.Context(), me(r), id, files, r.FormValue("meta"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// DeletePhoto handles DELETE /api/v1/houses/{id}/photos/{pid}
func (h *HouseHandler) DeletePhoto(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	pid, valid := idOr400(w, r, "pid")
	if !valid {
		return
	}
	m, err := h.svc.DeletePhoto(r.Context(), me(r), id, pid)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// AddVideos handles POST /api/v1/houses/{id}/videos (multipart "files"): đọc dần từng video, không giữ trong RAM.
func (h *HouseHandler) AddVideos(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	next, valid := videoParts(w, r)
	if !valid {
		return
	}
	res, err := h.svc.AddVideos(r.Context(), me(r), id, next)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// AdminAddVideos handles POST /api/v1/houses/{id}/videos/admin (admin, multipart "files"): thêm video vào hồ sơ.
func (h *HouseHandler) AdminAddVideos(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	next, valid := videoParts(w, r)
	if !valid {
		return
	}
	res, err := h.svc.AdminAddVideos(r.Context(), me(r), id, next)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// videoParts: đọc dần từng video trong multipart "files" (không giữ trong RAM).
func videoParts(w http.ResponseWriter, r *http.Request) (func() (*service.VideoPart, error), bool) {
	r.Body = http.MaxBytesReader(w, r.Body, int64(model.MaxVideos+1)*(service.MaxVideoBytes+1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Không đọc được video gửi lên.")
		return nil, false
	}
	var part *multipart.Part
	return func() (*service.VideoPart, error) {
		if part != nil {
			_ = part.Close()
		}
		for {
			p, err := mr.NextPart()
			if err != nil {
				return nil, err // io.EOF: hết
			}
			if p.FormName() != "files" || p.FileName() == "" {
				_ = p.Close()
				continue
			}
			part = p
			return &service.VideoPart{Name: p.FileName(), Mime: p.Header.Get("Content-Type"), Body: p}, nil
		}
	}, true
}

// DeleteVideo handles DELETE /api/v1/houses/{id}/videos/{vid}
func (h *HouseHandler) DeleteVideo(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	vid, valid := idOr400(w, r, "vid")
	if !valid {
		return
	}
	m, err := h.svc.DeleteVideo(r.Context(), me(r), id, vid)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// Video handles GET /api/v1/videos/{vid}?e=&s= : link có chữ ký (thẻ <video> không gửi được token), hỗ trợ tua (Range).
// longWrite: tải file lớn (video, APK) qua mạng yếu: nới hạn ghi của máy chủ (WriteTimeout 10 phút cắt ngang
// video 200MB / APK 90MB trên 3G).
func longWrite(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Hour))
}

func (h *HouseHandler) Video(w http.ResponseWriter, r *http.Request) {
	longWrite(w)
	vid, valid := idOr400(w, r, "vid")
	if !valid {
		return
	}
	p, mime, err := h.svc.VideoFile(r.Context(), vid, r.URL.Query().Get("e"), r.URL.Query().Get("s"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	f, err := os.Open(p)
	if err != nil {
		response.Error(w, http.StatusNotFound, "Không tìm thấy file video.")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		response.Error(w, http.StatusNotFound, "Không tìm thấy file video.")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=43200")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

type saveInput struct {
	model.HouseFields
	Submit bool `json:"submit"`
}

// UnmarshalJSON: HouseFields có UnmarshalJSON riêng (ghi ô nào được gửi) nên phải đọc submit tách ra, không thì
// phương thức nhúng nuốt cả body và submit luôn false.
func (in *saveInput) UnmarshalJSON(b []byte) error {
	var s struct {
		Submit bool `json:"submit"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	in.Submit = s.Submit
	return json.Unmarshal(b, &in.HouseFields)
}

// Save handles PUT /api/v1/houses/{id}: CTV lưu nháp hoặc gửi duyệt.
func (h *HouseHandler) Save(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var in saveInput
	if !bodyOr400(w, r, &in) {
		return
	}
	m, submitted, err := h.svc.Save(appCtx(r), me(r), id, in.HouseFields, in.Submit)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]any{"message": m, "submitted": submitted})
}

// State handles GET /api/v1/houses/{id}/state
func (h *HouseHandler) State(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	res, err := h.svc.State(r.Context(), me(r), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Detail handles GET /api/v1/houses/{id}
func (h *HouseHandler) Detail(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	// ?order=desc: admin duyệt lần lượt theo hàng chờ mới nhất trước (web), queue_next là hồ sơ cũ hơn kế tiếp; mặc định cũ -> mới
	res, err := h.svc.Detail(appCtx(r), me(r), id, r.URL.Query().Get("order") == "desc")
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Photo handles GET /api/v1/photos/{pid}[?original=1][?size=card|thumb][?masked=1][?hide=1]: trả file ảnh (thu nhỏ
// 1568px / gốc / cỡ thẻ 640px / ảnh nhỏ thẻ bản đồ 480px). Sale, CTV: ảnh có SĐT luôn là bản đã che.
func (h *HouseHandler) Photo(w http.ResponseWriter, r *http.Request) {
	pid, valid := idOr400(w, r, "pid")
	if !valid {
		return
	}
	size := r.URL.Query().Get("size")
	if r.URL.Query().Get("original") == "1" {
		size = "original"
	}
	if r.URL.Query().Get("masked") == "1" { // admin xem thử bản che SĐT (sale / CTV thấy bản này)
		size = "masked"
	}
	// web bật "Ẩn thông tin CTV, nhà thầu": che cả chữ trên ảnh
	if r.URL.Query().Get("hide") == "1" {
		size = "hide"
		if s := r.URL.Query().Get("size"); s == "card" || s == "thumb" {
			size = "hide-" + s
		}
	}
	data, mime, err := h.svc.PhotoFile(r.Context(), me(r), pid, size)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	// link không có chữ ký / hạn và ảnh còn đổi được (quét lại vùng che SĐT, hồ sơ bị từ chối): giữ 1 ngày, hết hạn thì
	// trình duyệt hỏi lại bằng ETag (không đổi: 304, không tải lại)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	writeImage(w, r, data)
}

// PublicMap handles GET /api/v1/public/map?province= (không cần đăng nhập)
func (h *HouseHandler) PublicMap(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.PublicMap(r.Context(), r.URL.Query().Get("province"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// PublicProject handles GET /api/v1/public/projects/{id} (chi tiết công trình, không cần đăng nhập)
func (h *HouseHandler) PublicProject(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	res, err := h.svc.PublicProject(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// PublicPhoto handles GET /api/v1/public/photos/{pid}?s=[&size=thumb] (ảnh đại diện bản đồ công khai, đã che SĐT)
func (h *HouseHandler) PublicPhoto(w http.ResponseWriter, r *http.Request) {
	pid, valid := idOr400(w, r, "pid")
	if !valid {
		return
	}
	data, err := h.svc.PublicPhoto(r.Context(), pid, r.URL.Query().Get("s"), r.URL.Query().Get("size"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writeImage(w, r, data)
}

// PublicSearchPlace handles GET /api/v1/public/geo/search?q= (chỉ địa điểm)
func (h *HouseHandler) PublicSearchPlace(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.PublicSearchPlace(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Customers handles GET /api/v1/customers (admin, kế toán): khách hàng lấy từ Dezon Pro
func (h *HouseHandler) Customers(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Customers(r.Context(), me(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]any{"rows": rows})
}

// AIRules handles GET /api/v1/settings/ai-rules (admin): { rules, at, default_prompt }
func (h *HouseHandler) AIRules(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.AIRules(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// SaveAIRules handles PUT /api/v1/settings/ai-rules (admin): { rules }
func (h *HouseHandler) SaveAIRules(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rules string `json:"rules"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, res, err := h.svc.SaveAIRules(r.Context(), me(r), in.Rules)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]any{"message": m, "rules": res})
}

// SavePhotoOrder handles PUT /api/v1/settings/photo-order (admin): { order }
func (h *HouseHandler) SavePhotoOrder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Order string `json:"order"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.SavePhotoOrder(r.Context(), me(r), in.Order)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]any{"message": m, "order": in.Order})
}

// Queue handles GET /api/v1/admin/queue[?limit=&offset=&sort=moi|cu] -> { rows, total[, offset, more] }
// Không tham số: như cũ (200 hồ sơ mới nhất, gửi trước lên trước) kèm total. Có limit / offset / sort: phân trang
// theo ngày tạo (sort=cu: cũ nhất trước, mặc định mới nhất trước); more: còn hồ sơ sau trang này.
// after_at=<created_at RFC3339>&after_id=<id> (thay offset): trang sau hồ sơ cuối đã tải, không lệch / bỏ sót khi hồ sơ
// trang trước bị người khác duyệt giữa hai lần tải.
func (h *HouseHandler) Queue(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	q := service.QueueQuery{Paged: qs.Has("limit") || qs.Has("offset") || qs.Has("sort") || qs.Has("after_at"),
		Limit: queryInt(r, "limit", 0), Offset: queryInt(r, "offset", 0), Asc: qs.Get("sort") == "cu"}
	if s := qs.Get("after_at"); s != "" {
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "Con trỏ trang (after_at) không hợp lệ.")
			return
		}
		q.AfterAt, q.AfterID = &t, int64(queryInt(r, "after_id", 0))
	}
	rows, total, err := h.svc.Queue(r.Context(), q)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if !q.Paged {
		ok(w, map[string]any{"rows": rows, "total": total})
		return
	}
	if q.AfterAt != nil { // con trỏ: trang đầy là có thể còn (lần sau trả 0 hồ sơ thì hết)
		ok(w, map[string]any{"rows": rows, "total": total, "more": len(rows) >= q.PageLimit()})
		return
	}
	offset := max(q.Offset, 0)
	ok(w, map[string]any{"rows": rows, "total": total, "offset": offset, "more": offset+len(rows) < total})
}

// ApproveMany handles POST /api/v1/admin/approve {ids}
func (h *HouseHandler) ApproveMany(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, n, err := h.svc.ApproveMany(r.Context(), me(r), in.IDs)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, map[string]any{"message": m, "approved": n})
}

// Review handles POST /api/v1/houses/{id}/review {action, reason, order}
func (h *HouseHandler) Review(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var in struct {
		Action string `json:"action"`
		Reason string `json:"reason"`
		Order  string `json:"order"` // "desc": hàng chờ mới nhất trước (web), next_id là hồ sơ cũ hơn kế tiếp; mặc định cũ -> mới (app cũ)
		// MediaSig: dấu bộ ảnh / video admin đã xem (media_sig của GET /houses/{id}); không gửi: không so
		MediaSig string `json:"media_sig"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	res, err := h.svc.Review(r.Context(), me(r), id, in.Action, in.Reason, in.Order == "desc", in.MediaSig)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Undo handles POST /api/v1/houses/{id}/undo
func (h *HouseHandler) Undo(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	m, err := h.svc.Undo(r.Context(), me(r), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// EditInfo handles PUT /api/v1/houses/{id}/info (admin)
func (h *HouseHandler) EditInfo(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var in model.HouseFields
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.EditInfo(r.Context(), me(r), id, in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// SetAmount handles PUT /api/v1/houses/{id}/amount {amount, reason}
func (h *HouseHandler) SetAmount(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var in struct {
		Amount int64  `json:"amount"`
		Reason string `json:"reason"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.SetAmount(r.Context(), me(r), id, in.Amount, in.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// SetScope handles PUT /api/v1/houses/{id}/scope (admin): {scope: ngoai | trong_ngoai}
func (h *HouseHandler) SetScope(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var in struct {
		Scope string `json:"scope"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.SetScope(r.Context(), me(r), id, in.Scope)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// DupSaid handles POST /api/v1/houses/{id}/dup-said (admin, người kiểm duyệt): {said: khac | dot | ""}
func (h *HouseHandler) DupSaid(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var in struct {
		Said string `json:"said"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.SetDupSaid(r.Context(), me(r), id, in.Said)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// RemovePhoto handles POST /api/v1/houses/{id}/photos/{pid}/remove (admin): {reason} -> xoá ảnh không đạt.
func (h *HouseHandler) RemovePhoto(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	pid, valid := idOr400(w, r, "pid")
	if !valid {
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.RemovePhoto(r.Context(), me(r), id, pid, in.Reason)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// RotatePhoto handles POST /api/v1/houses/{id}/photos/{pid}/rotate (admin): {deg: 90|-90|180} -> xoay ảnh.
func (h *HouseHandler) RotatePhoto(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	pid, valid := idOr400(w, r, "pid")
	if !valid {
		return
	}
	var in struct {
		Deg int `json:"deg"`
	}
	if !bodyOr400(w, r, &in) {
		return
	}
	m, err := h.svc.RotatePhoto(r.Context(), me(r), id, pid, in.Deg)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	msg(w, m)
}

// AdminAddPhotos handles POST /api/v1/houses/{id}/photos/admin (admin, multipart files + meta): thêm ảnh vào hồ sơ.
func (h *HouseHandler) AdminAddPhotos(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	files, valid := readFiles(w, r, "files", model.MaxPhotos)
	if !valid {
		return
	}
	res, err := h.svc.AdminAddPhotos(r.Context(), me(r), id, files, r.FormValue("meta"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Split handles POST /api/v1/houses/{id}/split (admin): {photos, videos, address} -> hồ sơ mới.
func (h *HouseHandler) Split(w http.ResponseWriter, r *http.Request) {
	id, valid := idOr400(w, r, "id")
	if !valid {
		return
	}
	var in service.SplitInput
	if !bodyOr400(w, r, &in) {
		return
	}
	res, err := h.svc.Split(r.Context(), me(r), id, in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Overview handles GET /api/v1/houses?status=&q=&ctv=&from=&to=&page=&appraised=1&phieu=chua
func (h *HouseHandler) Overview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ctv, _ := strconv.ParseInt(q.Get("ctv"), 10, 64)
	res, err := h.svc.Overview(r.Context(), me(r), service.OverviewQuery{Status: q.Get("status"), Q: q.Get("q"), CTV: ctv,
		From: q.Get("from"), To: q.Get("to"), Province: q.Get("province"), Appraised: q.Get("appraised") == "1",
		Unscored: q.Get("phieu") == "chua", Page: queryInt(r, "page", 1)})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Map handles GET /api/v1/map?ctv=&status=&from=&to=&province=&contractor= (contractor: khoá trang Nhà thầu)
func (h *HouseHandler) Map(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ctv, _ := strconv.ParseInt(q.Get("ctv"), 10, 64)
	res, err := h.svc.Map(r.Context(), service.OverviewQuery{Status: q.Get("status"), CTV: ctv, From: q.Get("from"), To: q.Get("to"),
		Province: q.Get("province"), ContractorKey: q.Get("contractor")})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// InboxStatus handles GET /api/v1/admin/inbox
func (h *HouseHandler) InboxStatus(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.InboxStatus(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// MessengerPaid handles GET /api/v1/accounting/messenger?from=YYYY-MM-DD[&fresh=1]: tin Messenger có thể báo đã trả tiền (chỉ đọc).
// fresh=1: đọc lại từ UniInbox thay vì tin đã đọc trong vài phút qua.
func (h *HouseHandler) MessengerPaid(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.MessengerPaid(r.Context(), r.URL.Query().Get("from"), r.URL.Query().Get("fresh") == "1")
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// MessengerPaidImage handles GET /api/v1/accounting/messenger/image?key=: ảnh nhân viên gửi trong danh sách trên.
func (h *HouseHandler) MessengerPaidImage(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.MessengerPaidImage(r.Context(), r.URL.Query().Get("key"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(b))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(b)
}

// InboxSync handles POST /api/v1/admin/inbox/sync: đồng bộ hồ sơ Messenger ngay.
func (h *HouseHandler) InboxSync(w http.ResponseWriter, r *http.Request) {
	// không gắn với trình duyệt: admin đóng / tải lại trang thì lượt đồng bộ vẫn chạy hết
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Minute)
	defer cancel()
	res, err := h.svc.SyncInbox(ctx)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	ok(w, res)
}

// Provinces handles GET /api/v1/geo/provinces: ranh giới 34 tỉnh, thành (GeoJSON, công khai, lưu đệm lâu).
func (h *HouseHandler) Provinces(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/geo+json")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(province.GeoJSON)
}

// appCtx: ctx kèm versionCode app BuildMap (header X-App-Build; không gửi / sai: 0). Service dùng để biết app đã có
// ô Loại công trình chưa (bắt buộc chọn khi gửi duyệt, xem service.KindAware).
func appCtx(r *http.Request) context.Context {
	n, err := strconv.Atoi(r.Header.Get("X-App-Build"))
	if err != nil || n < 0 || n > 1_000_000 {
		n = 0
	}
	return service.WithAppBuild(r.Context(), n)
}

// writeImage: ghi ảnh kèm ETag (băm nội dung); trình duyệt gửi If-None-Match trùng thì trả 304 không kèm ảnh.
func writeImage(w http.ResponseWriter, r *http.Request, data []byte) {
	sum := sha256.Sum256(data)
	tag := `"` + hex.EncodeToString(sum[:12]) + `"`
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write(data)
}
