package router

import (
	"context"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"vuathau/backend/internal/config"
	"vuathau/backend/internal/handler"
	"vuathau/backend/internal/integration/dezon"
	"vuathau/backend/internal/middleware"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/response"
	"vuathau/backend/internal/service"
)

type HealthCheck func(ctx context.Context) error

type Deps struct {
	Config         *config.Config
	AuthHandler    *handler.AuthHandler
	UserHandler    *handler.UserHandler
	HouseHandler   *handler.HouseHandler
	PaymentHandler *handler.PaymentHandler
	UserLookup     middleware.UserLookup
	HealthChecks   map[string]HealthCheck      // e.g. "postgres", "redis"
	Tiles          *handler.TileHandler        // nền bản đồ qua máy chủ; nil: tạo mới theo DATA_DIR
	Dezon          *handler.DezonHandler       // dữ liệu dezon.vn; nil: chỉ nhà thầu tiềm năng, không có công trình
	Contractors    *handler.ContractorHandler  // trang Nhà thầu (admin); nil: tắt
	NT             *handler.NTHandler          // tài khoản nhà thầu trên app; nil: tắt
	Feedback       *handler.FeedbackHandler    // đánh giá app (CTV / nhà thầu); nil: tắt
	InboxNotify    *handler.InboxNotifyHandler // UniInbox báo có hồ sơ Messenger mới; nil: tắt
	AppDownloads   *service.AppDownloadService // đếm lượt tải app ở /tai-app + báo Lark; nil: tắt
	AppUsage       *handler.AppUsageHandler    // app báo mở / rời app (máy còn dùng app không); nil: tắt
	Appraisal      *handler.AppraisalHandler   // phiếu thẩm định công trình; nil: tắt
	SavedFilters   *handler.SavedFilterHandler // bộ lọc đã lưu (bản đồ...); nil: tắt
	ChiTra         *handler.ChiTraHandler      // chi trả CTV: tài khoản thử, nhắc tài khoản, thắc mắc tiền, tách tiền; nil: tắt
	Support        *handler.SupportHandler     // chat hỗ trợ trong app (CTV, nhà thầu hỏi; admin, kế toán trả lời); nil: tắt
}

func New(d Deps) http.Handler {
	mux := http.NewServeMux()
	auth := middleware.Auth(d.Config.JWTSecret)
	// role: đăng nhập + nạp người dùng (chặn token cũ, tài khoản khoá) + đúng vai trò (trống = mọi vai trò)
	role := func(fn http.HandlerFunc, roles ...string) http.Handler {
		return auth(middleware.Session(d.UserLookup, roles...)(fn))
	}
	const ctv, admin, ketoan, sale, thamdinh = model.RoleCTV, model.RoleAdmin, model.RoleKetoan, model.RoleSale, model.RoleThamDinh
	// người kiểm duyệt (phân quyền v0.5, 16/12/2026): duyệt hồ sơ, sửa giá, lập phiếu chi, quản lý tài khoản CTV
	const kd = model.RoleKiemDuyet

	mux.HandleFunc("GET /health", healthHandler(d.HealthChecks))

	a, u, h, p := d.AuthHandler, d.UserHandler, d.HouseHandler, d.PaymentHandler

	// Công khai
	mux.HandleFunc("GET /api/v1/config", p.Config)
	mux.HandleFunc("GET /api/v1/geo/provinces", h.Provinces)
	// Bản đồ công khai (người chưa đăng nhập): không tên CTV, ảnh đại diện đã che SĐT qua link có chữ ký
	mux.HandleFunc("GET /api/v1/public/map", h.PublicMap)
	mux.HandleFunc("GET /api/v1/public/photos/{pid}", h.PublicPhoto)
	mux.HandleFunc("GET /api/v1/public/projects/{id}", h.PublicProject)
	if nt := d.Contractors; nt != nil {
		// Nhà thầu: admin; người kiểm duyệt xác minh; thẩm định viên xem. Kế toán không (phân quyền v0.5); sale dùng /sale/contractors
		mux.Handle("GET /api/v1/contractors", role(nt.List, admin, kd, thamdinh))
		mux.Handle("GET /api/v1/contractors/{key}", role(nt.Get, admin, kd, thamdinh))
		mux.Handle("POST /api/v1/contractors/sync", role(nt.Sync, admin))
		mux.Handle("POST /api/v1/contractors/{key}/verify", role(nt.VerifyApp, admin, kd))
		mux.Handle("POST /api/v1/contractors/{key}/merge", role(nt.Merge, admin, kd))
		mux.Handle("POST /api/v1/contractors/{key}/unmerge", role(nt.Unmerge, admin, kd))
		mux.HandleFunc("POST /api/v1/auth/register-nt", nt.RegisterApp) // nhà thầu tự đăng ký trong app (vào app ngay)
	}
	mux.HandleFunc("GET /api/v1/public/geo/search", h.PublicSearchPlace)
	mux.HandleFunc("GET /api/v1/geo/divisions", handler.Divisions) // 34 tỉnh + phường / xã 2025 (form Đăng dự án)

	// Tải app Android (link gửi qua Zalo) + cấu hình cho app Expo cũ (để nó mời tải app mới)
	dl := handler.NewDownloadHandler(d.Config.DataDir, p, d.AppDownloads)
	mux.HandleFunc("GET /tai-app", dl.Page)
	mux.HandleFunc("GET /tai-app/vuathau.apk", dl.APK)
	mux.HandleFunc("GET /tai-app/buildmap.apk", dl.NewAPK)
	mux.HandleFunc("GET /tai-app/phien-ban", dl.Version)
	mux.HandleFunc("GET /app.json", dl.LegacyConfig)
	// App báo mở / rời app: công khai (giới hạn riêng theo IP, xem dưới), token đúng thì gắn tài khoản
	if au := d.AppUsage; au != nil {
		mux.HandleFunc("POST /api/v1/public/app-usage", au.Report)
	}
	mux.HandleFunc("POST /api/v1/auth/register", a.Register)
	mux.HandleFunc("POST /api/v1/auth/login", a.Login)
	mux.HandleFunc("POST /api/v1/auth/google", a.Google)
	mux.HandleFunc("POST /api/v1/auth/phone", a.Phone)

	// Nhà thầu trên app: hồ sơ công ty, dự án, nhật ký thi công (đợt 1, 23/11/2026)
	if nt := d.NT; nt != nil {
		nth := model.RoleNhaThau
		mux.Handle("GET /api/v1/nt/home", role(nt.Home, nth))
		mux.Handle("PUT /api/v1/nt/profile", role(nt.SaveProfile, nth))
		mux.Handle("GET /api/v1/nt/projects", role(nt.Projects, nth))
		mux.Handle("GET /api/v1/nt/sites", role(nt.Sites, nth))
		mux.Handle("GET /api/v1/nt/portfolio", role(nt.Portfolio, nth))
		mux.Handle("PUT /api/v1/nt/branding", role(nt.SaveBranding, nth))
		mux.Handle("POST /api/v1/nt/logo", role(nt.UploadLogo, nth))
		mux.Handle("DELETE /api/v1/nt/logo", role(nt.DeleteLogo, nth))
		mux.Handle("GET /api/v1/nt/logo", role(nt.Logo, nth))
		mux.Handle("GET /api/v1/nt/explore", role(nt.Explore, nth))
		// hồ sơ năng lực công khai /nt/<mã> (mã có chữ ký)
		mux.HandleFunc("GET /api/v1/public/nt/{code}", nt.PublicPortfolio)
		mux.HandleFunc("GET /api/v1/public/nt/explore", nt.PublicExplore)
		mux.HandleFunc("GET /api/v1/public/nt/{code}/photos/{mid}", nt.PublicPortfolioPhoto)
		mux.Handle("POST /api/v1/nt/sites/{id}/claim", role(nt.ClaimSite, nth))
		mux.Handle("POST /api/v1/nt/projects", role(nt.CreateProject, nth))
		mux.Handle("GET /api/v1/nt/projects/{id}", role(nt.Project, nth, model.RoleAdmin))
		mux.Handle("PUT /api/v1/nt/projects/{id}", role(nt.UpdateProject, nth))
		mux.Handle("DELETE /api/v1/nt/projects/{id}", role(nt.DeleteProject, nth))
		mux.Handle("POST /api/v1/nt/projects/{id}/photos", role(nt.AddProjectPhotos, nth))
		mux.Handle("POST /api/v1/nt/projects/{id}/logs", role(nt.AddLog, nth))
		mux.Handle("DELETE /api/v1/nt/projects/{id}/logs/{lid}", role(nt.DeleteLog, nth))
		mux.Handle("GET /api/v1/nt/projects/{id}/logs/{lid}/report", role(nt.Report, nth))
		// báo cáo gửi chủ nhà: link công khai /bc/<mã> (mã có chữ ký), không cần đăng nhập
		mux.HandleFunc("GET /api/v1/public/bc/{code}", nt.PublicReport)
		mux.HandleFunc("GET /api/v1/public/bc/{code}/photos/{mid}", nt.PublicReportPhoto)
		mux.Handle("GET /api/v1/nt/photos/{id}", role(nt.Photo, nth, model.RoleAdmin, kd, thamdinh))
		mux.HandleFunc("GET /api/v1/nt/videos/{id}", nt.Video)
		// Nhà thầu dùng app: sale được xem và thêm nhà thầu vào app (onboard), không gán SĐT phụ
		mux.Handle("GET /api/v1/admin/nt", role(nt.Contractors, admin, sale))
		mux.Handle("POST /api/v1/admin/nt", role(nt.AddContractor, admin, sale))
		mux.Handle("PUT /api/v1/admin/nt/{id}/alt-phones", role(nt.SetAltPhones, model.RoleAdmin))
	}

	// UniInbox báo bot vừa ghi hồ sơ công trình (chữ ký HMAC, không cần đăng nhập) ⇒ đồng bộ ngay
	if ib := d.InboxNotify; ib != nil {
		mux.HandleFunc("POST /api/v1/integrations/uniinbox/notify", ib.Notify)
	}

	// Đánh giá app: đủ 30 ảnh thì app hỏi (góp ý 25/11/2026)
	if fb := d.Feedback; fb != nil {
		mux.Handle("GET /api/v1/feedback/ask", role(fb.Ask, ctv, model.RoleNhaThau))
		mux.Handle("POST /api/v1/feedback", role(fb.Submit, ctv, model.RoleNhaThau))
		mux.Handle("GET /api/v1/admin/feedback", role(fb.List, admin))
	}

	// Bộ lọc đã lưu (trang Bản đồ, Công trình...): nhân viên web; admin chia sẻ được cho mọi người
	if sf := d.SavedFilters; sf != nil {
		mux.Handle("GET /api/v1/saved-filters", role(sf.List, admin, ketoan, sale, kd, thamdinh))
		mux.Handle("POST /api/v1/saved-filters", role(sf.Create, admin, ketoan, sale, kd, thamdinh))
		mux.Handle("DELETE /api/v1/saved-filters/{id}", role(sf.Delete, admin, ketoan, sale, kd, thamdinh))
	}

	// Tài khoản (mọi vai trò)
	mux.Handle("GET /api/v1/me", role(u.Me))
	mux.Handle("GET /api/v1/users/me", role(u.Me))
	mux.Handle("PUT /api/v1/me/bank", role(u.UpdateBank, ctv))
	mux.Handle("PUT /api/v1/me/password", role(u.ChangePassword))
	mux.Handle("DELETE /api/v1/me", role(u.DeleteSelf, ctv, model.RoleNhaThau))
	// chuyển tài khoản giữa Cộng tác viên và Nhà thầu (doanh nghiệp) trên cùng SĐT
	mux.Handle("POST /api/v1/auth/switch-role", role(a.SwitchRole, ctv, model.RoleNhaThau))

	// CTV
	mux.Handle("GET /api/v1/ctv/home", role(h.Home, ctv))
	mux.Handle("GET /api/v1/ctv/income", role(h.Income, ctv))
	mux.Handle("GET /api/v1/ctv/map", role(h.CTVMap, ctv))
	mux.Handle("GET /api/v1/geo/search", role(h.SearchPlace, ctv, admin, ketoan, sale, kd, thamdinh))
	mux.Handle("GET /api/v1/geocode", role(h.Geocode, ctv, model.RoleNhaThau)) // nhà thầu: Ghim trên bản đồ (chỉ trả địa chỉ)
	mux.Handle("POST /api/v1/photos/check", role(h.CheckPhoto, ctv))
	mux.Handle("POST /api/v1/houses", role(h.Create, ctv))
	mux.Handle("PUT /api/v1/houses/{id}", role(h.Save, ctv))
	mux.Handle("POST /api/v1/houses/{id}/photos", role(h.AddPhotos, ctv))
	mux.Handle("DELETE /api/v1/houses/{id}/photos/{pid}", role(h.DeletePhoto, ctv))
	mux.Handle("POST /api/v1/houses/{id}/videos", role(h.AddVideos, ctv))
	mux.Handle("DELETE /api/v1/houses/{id}/videos/{vid}", role(h.DeleteVideo, ctv))
	mux.HandleFunc("GET /api/v1/videos/{vid}", h.Video) // link có chữ ký, không cần đăng nhập

	// Hồ sơ: CTV chủ hồ sơ, admin, kế toán, thẩm định viên (service kiểm quyền xem)
	// (không cho sale: có tên CTV, tiền)
	mux.Handle("GET /api/v1/houses/{id}", role(h.Detail, ctv, admin, ketoan, thamdinh, kd))
	mux.Handle("GET /api/v1/houses/{id}/state", role(h.State, ctv, admin, ketoan, kd))
	// Chat hỗ trợ (25/12/2026): chủ đề tiền kế toán trả lời, còn lại admin; quyền xem từng câu hỏi kiểm ở service
	if sp := d.Support; sp != nil {
		nth := model.RoleNhaThau
		mux.Handle("GET /api/v1/support/threads", role(sp.Threads, ctv, nth, admin, ketoan))
		mux.Handle("POST /api/v1/support/threads", role(sp.Create, ctv, nth))
		mux.Handle("GET /api/v1/support/unread", role(sp.Unread, ctv, nth, admin, ketoan))
		mux.Handle("GET /api/v1/support/houses", role(sp.Houses, ctv))
		mux.Handle("GET /api/v1/support/hours", role(sp.Hours, ctv, nth, admin, ketoan))
		mux.Handle("GET /api/v1/support/threads/{id}", role(sp.Thread, ctv, nth, admin, ketoan))
		mux.Handle("POST /api/v1/support/threads/{id}/messages", role(sp.Send, ctv, nth, admin, ketoan))
		mux.Handle("POST /api/v1/support/threads/{id}/close", role(sp.Close, admin, ketoan))
		mux.Handle("POST /api/v1/support/threads/{id}/rate", role(sp.Rate, ctv, nth))
		mux.Handle("POST /api/v1/support/threads/{id}/reopen", role(sp.Reopen, ctv, nth))
		mux.Handle("GET /api/v1/support/messages/{id}/photo", role(sp.Photo, ctv, nth, admin, ketoan))
		mux.Handle("PUT /api/v1/settings/support-hours", role(sp.SaveHours, admin))
	}
	// Chi trả CTV (slide Mai 19/12/2026)
	if ct := d.ChiTra; ct != nil {
		mux.Handle("GET /api/v1/houses/{id}/price", role(ct.Price, ctv, admin, ketoan, kd))
		mux.Handle("GET /api/v1/ctvs/{id}/chi-tra", role(ct.State, admin, ketoan, kd))
		mux.Handle("PUT /api/v1/ctvs/{id}/test", role(ct.SetTest, admin, kd))
		mux.Handle("POST /api/v1/ctvs/{id}/remind-bank", role(ct.RemindBank, admin, ketoan, kd))
		mux.Handle("POST /api/v1/ctvs/{id}/complaints", role(ct.AddComplaint, admin, ketoan, kd))
		mux.Handle("POST /api/v1/complaints/{id}/resolve", role(ct.ResolveComplaint, admin, ketoan, kd))
		mux.Handle("GET /api/v1/complaints", role(ct.HouseComplaints, admin, ketoan, kd))
	}
	// sale: chỉ ảnh của dự án được xem. Không cho nhà thầu (dò id là tải được ảnh mọi CTV); nhà thầu dùng /nt/photos
	mux.Handle("GET /api/v1/photos/{pid}", role(h.Photo, ctv, admin, ketoan, sale, thamdinh, kd))
	if ap := d.Appraisal; ap != nil {
		// thẩm định viên và admin chấm (admin chấm ở trang công trình, góp ý 17/12/2026); admin, sale xem điểm (sale: để giới thiệu nhà thầu cho chủ nhà)
		mux.Handle("GET /api/v1/houses/{id}/appraisal", role(ap.Get, admin, thamdinh, ctv))
		mux.Handle("PUT /api/v1/houses/{id}/appraisal", role(ap.Save, admin, thamdinh, ctv))
		// ghi chú thẩm định đọc bằng giọng: AI chép lời đoạn ghi âm
		mux.Handle("POST /api/v1/appraisal/transcribe", role(ap.Transcribe, admin, thamdinh, ctv))
		mux.Handle("GET /api/v1/houses/{id}/appraisals", role(ap.Summary, admin, sale))
	}
	mux.Handle("GET /api/v1/batches/{id}", role(p.Batch, ctv, admin, ketoan, kd))
	mux.Handle("GET /api/v1/batches/{id}/receipt", role(p.Receipt, ctv, admin, ketoan, kd))

	// Sale: bản đồ, dự án, nhà thầu. Không có tiền. Admin xem được để kiểm tra. Thẩm định viên dùng bản đồ, dự án này
	// (không có lớp CTV) để tìm công trình cần thẩm định.
	mux.Handle("GET /api/v1/sale/map", role(h.SaleMap, sale, admin, thamdinh))
	mux.Handle("GET /api/v1/sale/projects", role(h.SaleProjects, sale, admin, thamdinh, ctv))
	mux.Handle("GET /api/v1/sale/projects/{id}", role(h.SaleProject, sale, admin, thamdinh, ctv))
	mux.Handle("GET /api/v1/sale/contractors", role(h.Contractors, sale, admin))
	dz := d.Dezon
	if dz == nil {
		dz = handler.NewDezonHandler(dezon.ListURL, nil)
	}
	mux.Handle("GET /api/v1/sale/dezon-contractors", role(dz.Contractors, sale, admin))
	// Công trình nhà thầu đăng trên dezon.vn: lớp ghim riêng trên bản đồ admin / kế toán / sale
	mux.Handle("GET /api/v1/dezon/projects", role(dz.Projects, sale, admin, kd, thamdinh))

	// Admin
	// Duyệt hồ sơ: admin, người kiểm duyệt
	mux.Handle("GET /api/v1/admin/queue", role(h.Queue, admin, kd))
	mux.Handle("POST /api/v1/admin/approve", role(h.ApproveMany, admin, kd))
	mux.Handle("POST /api/v1/houses/{id}/review", role(h.Review, admin, kd))
	mux.Handle("POST /api/v1/houses/{id}/undo", role(h.Undo, admin, kd))
	mux.Handle("PUT /api/v1/houses/{id}/info", role(h.EditInfo, admin, kd))
	// Nhân viên, đặt mật khẩu: chỉ admin. Khoá tài khoản: người kiểm duyệt chỉ khoá CTV (service kiểm)
	mux.Handle("GET /api/v1/staff", role(u.Staff, admin))
	mux.Handle("POST /api/v1/staff", role(u.AddStaff, admin))
	mux.Handle("GET /api/v1/admin/activity", role(u.Activity, admin))
	mux.Handle("POST /api/v1/users/{id}/lock", role(u.Lock, admin, kd))
	mux.Handle("PUT /api/v1/ctvs/{id}/appraiser", role(u.Appraiser, admin, kd))
	mux.Handle("PUT /api/v1/ctvs/{id}/appraise-always", role(u.AppraiseAlways, admin, kd))
	mux.Handle("POST /api/v1/users/{id}/password", role(u.ResetPassword, admin))
	// Cấu hình: người kiểm duyệt sửa giá hồ sơ, quy tắc AI duyệt ảnh
	mux.Handle("GET /api/v1/settings", role(p.Settings, admin, kd))
	mux.Handle("GET /api/v1/admin/inbox", role(h.InboxStatus, admin, kd))
	mux.Handle("POST /api/v1/admin/inbox/sync", role(h.InboxSync, admin, kd))
	mux.Handle("PUT /api/v1/settings", role(p.SaveSettings, admin, kd))
	mux.Handle("PUT /api/v1/settings/plan-menu", role(p.SavePlanMenu, admin, kd))
	// Khách hàng (lấy từ pipeline Kinh doanh của Dezon Pro, chỉ xem)
	mux.Handle("GET /api/v1/customers", role(h.Customers, admin, kd, sale))
	// Quy tắc duyệt ảnh cho AI (admin viết, gửi kèm mỗi lượt AI đọc ảnh)
	mux.Handle("GET /api/v1/settings/ai-rules", role(h.AIRules, admin, kd))
	mux.Handle("PUT /api/v1/settings/ai-rules", role(h.SaveAIRules, admin, kd))
	mux.Handle("PUT /api/v1/settings/photo-order", role(h.SavePhotoOrder, admin, kd))
	// Cấu hình AI: mô hình, thời gian chờ, thử lại, AI kiểm ảnh lúc chụp trên app
	mux.Handle("GET /api/v1/settings/ai-options", role(h.AIOptions, admin, kd))
	mux.Handle("PUT /api/v1/settings/ai-options", role(h.SaveAIOptions, admin, kd))

	// Admin + kế toán
	// Sửa giá, thưởng / trừ: admin, người kiểm duyệt (phân quyền v0.5: kế toán không)
	mux.Handle("PUT /api/v1/houses/{id}/amount", role(h.SetAmount, admin, kd))
	mux.Handle("PUT /api/v1/houses/{id}/scope", role(h.SetScope, admin, kd))
	mux.Handle("POST /api/v1/houses/{id}/dup-said", role(h.DupSaid, admin, kd))
	mux.Handle("POST /api/v1/houses/{id}/photos/{pid}/remove", role(h.RemovePhoto, admin, kd))
	mux.Handle("POST /api/v1/houses/{id}/photos/{pid}/rotate", role(h.RotatePhoto, admin, kd))
	mux.Handle("POST /api/v1/houses/{id}/photos/admin", role(h.AdminAddPhotos, admin, kd))
	mux.Handle("POST /api/v1/houses/{id}/videos/admin", role(h.AdminAddVideos, admin, kd))
	mux.Handle("POST /api/v1/houses/{id}/split", role(h.Split, admin, kd))
	mux.Handle("GET /api/v1/houses", role(h.Overview, admin, ketoan, thamdinh, kd))
	// Cộng tác viên: sale xem liên hệ (tên, SĐT, STK, khu vực), không thấy tiền (handler che); thẩm định viên không
	// thẩm định viên xem như sale (slide 16/12/2026: thêm Cộng tác viên, Nhà thầu cho thẩm định viên trên web)
	mux.Handle("GET /api/v1/ctvs", role(u.CTVs, admin, ketoan, kd, sale, thamdinh))
	mux.Handle("POST /api/v1/ctvs", role(u.AddCTV, admin, kd))
	// Bản đồ đầy đủ (lớp CTV, khách hàng): admin, người kiểm duyệt. Kế toán không có Bản đồ (phân quyền v0.5)
	mux.Handle("GET /api/v1/map", role(h.Map, admin, kd))
	mux.Handle("GET /api/v1/ctvs/{id}", role(u.CTV, admin, ketoan, kd, sale, thamdinh))
	mux.Handle("PUT /api/v1/ctvs/{id}/profile", role(u.CTVProfile, admin, kd))
	mux.Handle("PUT /api/v1/ctvs/{id}/login", role(u.CTVLogin, admin, kd))
	mux.Handle("PUT /api/v1/ctvs/{id}/bank", role(u.CTVBank, admin, kd))
	mux.Handle("PUT /api/v1/ctv-kinds", role(u.CTVKinds, admin, kd))
	mux.Handle("PUT /api/v1/appraisal-tips", role(u.AppraisalTips, admin, kd))
	mux.Handle("PUT /api/v1/review-reasons", role(u.ReviewReasons, admin, kd))
	mux.Handle("POST /api/v1/ctvs/{id}/adjustments", role(p.AddAdjustment, admin, kd))
	mux.Handle("DELETE /api/v1/adjustments/{id}", role(p.DeleteAdjustment, admin, kd))
	mux.Handle("GET /api/v1/batches", role(p.Batches, admin, ketoan, kd))
	mux.Handle("GET /api/v1/batches/summary", role(p.BatchSummary, admin, ketoan, kd))
	mux.Handle("GET /api/v1/reports", role(p.Report, admin, ketoan))
	mux.Handle("GET /api/v1/reports/export", role(p.ReportExport, admin, ketoan))

	// Kế toán
	// Lập phiếu chi: admin, kế toán, người kiểm duyệt (không cần người khác xác nhận, quyết định 14/12; admin thêm 18/12). Tải Excel: kế toán
	mux.Handle("GET /api/v1/accounting", role(p.Accounting, admin, ketoan, kd))
	mux.Handle("GET /api/v1/accounting/export", role(p.Export, ketoan))
	// Đối chiếu Messenger: người kiểm duyệt xem để khớp tiền đã trả
	mux.Handle("GET /api/v1/accounting/messenger", role(h.MessengerPaid, admin, ketoan, kd))
	mux.Handle("GET /api/v1/accounting/messenger/image", role(h.MessengerPaidImage, admin, ketoan, kd))
	mux.Handle("POST /api/v1/accounting/pay", role(p.PayMany, admin, ketoan, kd))
	mux.Handle("GET /api/v1/payouts/{ctv_id}", role(p.Payout, admin, ketoan, kd))
	mux.Handle("POST /api/v1/payouts/{ctv_id}", role(p.Pay, admin, ketoan, kd))
	mux.Handle("PUT /api/v1/batches/{id}", role(p.SetRef, admin, ketoan, kd))
	mux.Handle("POST /api/v1/batches/{id}/cancel", role(p.Cancel, admin, ketoan, kd))
	mux.Handle("POST /api/v1/batches/{id}/receipt", role(p.UploadReceipt, admin, ketoan, kd))

	// API lạ: envelope JSON. Còn lại: web React (nếu STATIC_DIR) hoặc 404.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		response.Error(w, http.StatusNotFound, "route not found")
	})
	mux.Handle("/", spa(d.Config.StaticDir))

	// Outermost first: CORS -> rate limit -> routes.
	var hd http.Handler = mux
	// Đăng nhập / đăng ký (vào bằng SĐT không cần mật khẩu): giới hạn riêng theo IP (mặc định 10 lần liền,
	// sau đó 10 lần / phút), chặn dò SĐT. 0: tắt (test chạy nhiều tài khoản từ 1 IP)
	var authLimited http.Handler = mux
	if c := d.Config; c.AuthRateLimitBurst > 0 && c.AuthRateLimitPerMin > 0 {
		authLimited = middleware.RateLimitIP(c.AuthRateLimitPerMin/60, c.AuthRateLimitBurst)(mux)
	}
	// App báo mở / rời app: giới hạn riêng theo IP, chặt hơn API thường (mặc định 10 lần liền, sau đó 30 lần / phút),
	// chống thổi số máy / thời gian dùng. 0: tắt (test)
	var usageLimited http.Handler = mux
	if c := d.Config; c.AppUsageRateLimitBurst > 0 && c.AppUsageRateLimitPerMin > 0 {
		usageLimited = middleware.RateLimitIP(c.AppUsageRateLimitPerMin/60, c.AppUsageRateLimitBurst)(mux)
	}
	hd = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/auth/") {
			authLimited.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/api/v1/public/app-usage" {
			usageLimited.ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
	// File tĩnh (web, app /app/) và ảnh: mở app / 1 danh sách tải vài chục file cùng lúc, không tính vào giới hạn tốc độ
	// của API (khách chung 1 IP mạng di động dùng chung 1 xô; vượt là ảnh thành ô trống, app như "không tải được")
	free := middleware.CORS(d.Config.CORSAllowedOrigins)(middleware.Slow(2 * time.Second)(hd))
	hd = middleware.RateLimit(d.Config.RateLimitRPS, d.Config.RateLimitBurst, d.Config.JWTSecret)(hd)
	hd = middleware.Slow(2 * time.Second)(hd) // ghi nhật ký yêu cầu chậm để đo chỗ nghẽn
	hd = middleware.CORS(d.Config.CORSAllowedOrigins)(hd)
	if d.Config.RateLimitRPS > 0 {
		limitedAll := hd
		hd = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if freeRead(r) {
				free.ServeHTTP(w, r)
				return
			}
			limitedAll.ServeHTTP(w, r)
		})
	}

	// Ô nền bản đồ: 1 lần mở bản đồ tải vài chục ô cùng lúc, không tính vào giới hạn tốc độ của API
	tiles := http.NewServeMux()
	tl := d.Tiles
	if tl == nil {
		tl = handler.NewTileHandler(d.Config.DataDir)
	}
	// Mọi bản đồ dùng nền Vietmap (Hoàng Sa, Trường Sa đúng chủ quyền): /tiles cũ (app Vua Thầu đã cài, web) và /tiles/vn
	// cùng phát ô ảnh Vietmap; chưa có khóa / Vietmap lỗi thì trả ô OSM (tl).
	vm := handler.NewVietmapTileHandler(d.Config.DataDir, d.Config.VietmapKey, tl)
	tiles.HandleFunc("GET /tiles/{z}/{x}/{file}", vm.Serve)
	tiles.HandleFunc("GET /tiles/vn/{z}/{x}/{file}", vm.Serve)
	// Nền vector Vietmap cho web (vietmap-gl): kiểu bản đồ trỏ ô về /tiles/vt, khóa ở máy chủ
	tiles.HandleFunc("GET /tiles/vt/{ver}/{z}/{x}/{file}", handler.NewVietmapVectorHandler(d.Config.DataDir, d.Config.VietmapKey).Serve)
	tiles.HandleFunc("GET /map-style/vn.json", handler.NewBasemapHandler(d.Config.VietmapKey).Style)
	// Nền vector OpenFreeMap cũ (public/map-style.json) không dùng nữa: app Vua Thầu đã cài đọc kiểu lỗi thì tự về /tiles (Vietmap)
	tiles.HandleFunc("GET /map-style.json", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Nền bản đồ đã chuyển sang Vietmap (/tiles)", http.StatusGone)
	})
	limited := hd
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/tiles/") || r.URL.Path == "/map-style/vn.json" || r.URL.Path == "/map-style.json" {
			tiles.ServeHTTP(w, r)
			return
		}
		limited.ServeHTTP(w, r)
	})
}

var photoPathRE = regexp.MustCompile(`^/api/v1/(?:[a-z0-9_-]+/)*photos/\d+$`)

// freeRead: GET file tĩnh của web (/assets/) và app (/app/), hoặc file ảnh (.../photos/{id}): không qua giới hạn
// tốc độ chung. /health, /tai-app và mọi API khác vẫn qua.
func freeRead(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	p := r.URL.Path
	return strings.HasPrefix(p, "/app/") || strings.HasPrefix(p, "/assets/") || photoPathRE.MatchString(p)
}

// spa phục vụ web React đã build: file có thật thì trả file, đường dẫn lạ trả index.html (React Router xử lý).
func spa(dir string) http.Handler {
	if dir == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			response.Error(w, http.StatusNotFound, "route not found")
		})
	}
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(r.URL.Path, "/")))
		st, err := os.Stat(p)
		if err == nil && !st.IsDir() {
			switch {
			case strings.HasPrefix(r.URL.Path, "/assets/"):
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			case strings.HasPrefix(r.URL.Path, "/app/"):
				// App CTV bản web (Flutter, tên file không đổi theo bản): luôn hỏi lại máy chủ để nhận bản mới
				w.Header().Set("Cache-Control", "no-cache")
			}
			files.ServeHTTP(w, r)
			return
		}
		// Thư mục con có index.html riêng (app CTV bản web ở /app/): trả index.html của nó
		if err == nil && st.IsDir() && r.URL.Path != "/" {
			if html, err := os.ReadFile(filepath.Join(p, "index.html")); err == nil {
				if !strings.HasSuffix(r.URL.Path, "/") {
					http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				_, _ = w.Write(html)
				return
			}
		}
		// File tĩnh không có (hoặc không đọc được): 404 thật, không trả index.html dưới URL của file JS/CSS
		if strings.HasPrefix(r.URL.Path, "/assets/") || path.Ext(r.URL.Path) != "" {
			http.NotFound(w, r)
			return
		}
		// Đường dẫn của React Router: trả index.html, không kèm Last-Modified / ETag để trình duyệt luôn lấy bản mới
		html, err := os.ReadFile(filepath.Join(dir, "index.html"))
		if err != nil {
			response.Error(w, http.StatusNotFound, "route not found")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(html)
	})
}

func healthHandler(checks map[string]HealthCheck) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		healthy := true
		services := make(map[string]string, len(checks))
		for name, check := range checks {
			if err := check(ctx); err != nil {
				services[name] = "down"
				healthy = false
			} else {
				services[name] = "up"
			}
		}

		status, code := "ok", http.StatusOK
		if !healthy {
			status, code = "degraded", http.StatusServiceUnavailable
		}
		response.JSON(w, code, response.Body{
			Success: healthy,
			Data:    map[string]any{"status": status, "services": services},
		})
	}
}
