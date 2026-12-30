package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"vuathau/backend/internal/integration/ai"
	"vuathau/backend/internal/integration/gdrive"
	"vuathau/backend/internal/integration/geo"
	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/integration/ocr"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/imaging"
	"vuathau/backend/internal/pkg/safe"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/storage"
)

// Upload: 1 file ảnh gửi lên.
type Upload struct {
	Name string
	Data []byte
	// open: đọc file khi cần (ảnh tải lên nằm ở file tạm của multipart, xử lý tới ảnh nào mới đọc ảnh đó vào RAM;
	// trước đây đọc hết 20 ảnh x 20MB vào RAM ngay từ đầu). nil: dùng Data.
	open func() ([]byte, error)
}

// LazyUpload: file chỉ đọc vào RAM khi xử lý tới (Bytes).
func LazyUpload(name string, open func() ([]byte, error)) Upload {
	return Upload{Name: name, open: open}
}

// Bytes: nội dung file (đọc lúc này nếu là LazyUpload).
func (u Upload) Bytes() ([]byte, error) {
	if u.Data != nil || u.open == nil {
		return u.Data, nil
	}
	return u.open()
}

// Meta: thông tin camera trong app gửi kèm mỗi ảnh (ảnh vẽ lại không có EXIF): giờ chụp, GPS, địa chỉ.
// ErrNotAppCamera: lý do từ chối ảnh CTV không chụp bằng máy ảnh trong app.
const ErrNotAppCamera = "ảnh không chụp bằng máy ảnh trong app Vua Thầu, chụp lại bằng app"

type Meta struct {
	T    string   `json:"t"`
	Lat  *float64 `json:"lat"`
	Lng  *float64 `json:"lng"`
	Addr string   `json:"addr"`
	// nhà thầu app quét trên bảng hiệu (CTV bấm Dùng / chụp trúng bảng hiệu); điền khi hồ sơ chưa có
	CtName  string `json:"ct_name"`
	CtPhone string `json:"ct_phone"`
}

func (m Meta) clean() Meta {
	out := Meta{Addr: truncate(m.Addr, MaxAddressLen), CtName: truncate(strings.TrimSpace(m.CtName), 200), CtPhone: validOrEmpty(normPhone(m.CtPhone))}
	if minuteRE.MatchString(m.T) {
		out.T = m.T
	}
	if m.Lat != nil && m.Lng != nil && *m.Lat >= -90 && *m.Lat <= 90 && *m.Lng >= -180 && *m.Lng <= 180 && (*m.Lat != 0 || *m.Lng != 0) {
		out.Lat, out.Lng = m.Lat, m.Lng
	}
	return out
}

// ParseMetas: JSON mảng (nhiều ảnh) hoặc object (1 ảnh). Sai dạng: bỏ qua.
func ParseMetas(s string) []Meta {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var list []Meta
	if json.Unmarshal([]byte(s), &list) == nil {
		return list
	}
	var one Meta
	if json.Unmarshal([]byte(s), &one) == nil {
		return []Meta{one}
	}
	return nil
}

// Tab: 1 mục lọc ở trang Hồ sơ của CTV.
type Tab struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

var ctvTabs = []struct {
	key, label string
	statuses   []string
}{
	{"", "Tất cả", model.StatusOrder},
	{"can_lam", "Cần xử lý", []string{model.StatusDraft, model.StatusReturned}},
	{"dang_duyet", "Đang duyệt", []string{model.StatusPending}},
	{"da_duyet", "Đã duyệt", []string{model.StatusApproved}},
	{"da_nhan", "Đã nhận tiền", []string{model.StatusPaid}},
	{"tu_choi", "Từ chối", []string{model.StatusRejected}},
}

type CTVHome struct {
	Rows  []model.House `json:"rows"`
	Tabs  []Tab         `json:"tabs"`
	Total int           `json:"total"`
	Money model.Money   `json:"money"`
	Todo  int           `json:"todo"`
	// Còn hồ sơ sau trang này: gọi lại với ?offset=<số dòng đã có> để tải thêm.
	HasMore bool `json:"has_more"`
}

// CTVHomePage: số hồ sơ mỗi lần tải ở /ctv/home (giữ 500 như trước cho app cũ).
const CTVHomePage = 500

type Income struct {
	Money       model.Money        `json:"money"`
	Bank        model.Bank         `json:"bank"`
	UserBank    string             `json:"user_bank"`
	Pays        []model.Payout     `json:"pays"`
	Adjustments []model.Adjustment `json:"adjustments"`
}

type CheckResult struct {
	Problems []string `json:"problems"`
	AI       bool     `json:"ai"`
}

type UploadResult struct {
	Message  string   `json:"message"`
	Messages []string `json:"messages"`
	HouseID  *int64   `json:"house_id"`
	Added    int      `json:"added"`
}

type Issue struct {
	Index    int      `json:"index"`
	Problems []string `json:"problems"`
}

type HouseDetail struct {
	House      *model.House     `json:"house"`
	Photos     []model.Photo    `json:"photos"`
	Videos     []model.Video    `json:"videos"`
	Logs       []model.Log      `json:"logs"`
	Steps      []model.Step     `json:"steps"`
	Checklist  []CheckItem      `json:"checklist"`
	Todo       []string         `json:"todo"`
	BadFields  []string         `json:"bad_fields"`
	Issues     []Issue          `json:"issues"`
	AIFields   []string         `json:"ai_fields"`
	Valid      int              `json:"valid"`
	Pay        int64            `json:"pay"`
	PayScope   map[string]int64 `json:"pay_scope"`   // tiền theo từng loại chụp (nút chọn ở trang duyệt), đã gồm thưởng video
	VideoBonus int64            `json:"video_bonus"` // thưởng hồ sơ có video (Cấu hình)
	Editable   bool             `json:"editable"`
	// EditUntil: hồ sơ đã gửi, CTV còn thêm / xoá ảnh, video tới lúc này (nil: không có / đã hết hạn, model.EditAfterSubmit).
	EditUntil *time.Time `json:"edit_until"`
	// CanEditPhotos: CTV chủ hồ sơ thêm / xoá ảnh, video được lúc này (đang soạn, bị trả lại, hay còn hạn sửa sau khi gửi).
	CanEditPhotos bool `json:"can_edit_photos"`
	// MediaSig: dấu bộ ảnh / video đang hiện; web gửi lại khi duyệt / trả lại / từ chối (Review), lệch là CTV vừa đổi ảnh.
	MediaSig  string       `json:"media_sig"`
	QueueLeft int          `json:"queue_left"` // hồ sơ chờ duyệt khác (không kể hồ sơ đang mở)
	QueueNext *int64       `json:"queue_next"` // hồ sơ chờ duyệt kế tiếp theo thứ tự admin đang duyệt
	QueuePos  int          `json:"queue_pos"`  // thứ tự hồ sơ này trong hàng chờ (từ 1; 0: không chờ duyệt), slide 28
	Journal   []JournalSet `json:"journal"`    // nhật ký ảnh công trình: bộ ảnh đã duyệt cùng công trình, theo giai đoạn
	// DupSaid: admin đã kết luận so sánh hồ sơ nghi trùng (dup_said.go); nil: chưa / đang có cảnh báo.
	DupSaid *DupSaid `json:"dup_said"`
}

type ReviewResult struct {
	Message string `json:"message"`
	NextID  *int64 `json:"next_id"`
	Left    int    `json:"left"`
}

// OverviewQuery: bộ lọc trang Hồ sơ (admin, kế toán).
type OverviewQuery struct {
	Status   string `json:"status"`
	Q        string `json:"q"`
	CTV      int64  `json:"ctv"`
	Province string `json:"province"`
	From     string `json:"from"`
	To       string `json:"to"`
	// ContractorKey: chỉ công trình của 1 nhà thầu (bản đồ; khoá như trang Nhà thầu, xem ContractorRow.Key)
	ContractorKey string `json:"contractor_key,omitempty"`
	// Appraised: menu Thẩm định, chỉ công trình đã chấm (thẩm định viên: phiếu của mình; admin: của mọi người)
	Appraised bool `json:"appraised,omitempty"`
	// Unscored: cùng Appraised, lọc "Chưa chấm": hồ sơ admin đã duyệt chưa có phiếu (25/12/2026)
	Unscored bool `json:"unscored,omitempty"`
	Page     int  `json:"-"`
}

type Overview struct {
	Rows      []model.House    `json:"rows"`
	Found     int              `json:"found"`
	Page      int              `json:"page"`
	Pages     int              `json:"pages"`
	Counts    map[string]int   `json:"counts"`  // ô số liệu: theo bộ lọc, bỏ lọc trạng thái (= Chips)
	Amounts   map[string]int64 `json:"amounts"` // tiền theo trạng thái, cùng bộ lọc với Counts
	Chips     map[string]int   `json:"chips"`
	CTVTotal  int              `json:"ctv_total"`
	ReadyCTVs int              `json:"ready_ctvs"` // = Owed.ReadyCTVs
	// Owed: tổng chờ thanh toán toàn hệ thống (gồm thưởng/trừ, bỏ CTV đã xoá), giống trang Thanh toán / Phiếu chi
	Owed    OwedSummary   `json:"owed"`
	CTVName string        `json:"ctv_name"`
	Filter  OverviewQuery `json:"filter"`
}

type HouseService interface {
	// SetBankReminder: bật tự nhắc CTV chưa có tài khoản nhận tiền khi duyệt hồ sơ (slide 22).
	SetBankReminder(f BankReminder)
	// Price: bảng tách cách tính tiền 1 hồ sơ (slide Mai 19/12/2026 mục 5).
	Price(ctx context.Context, by *model.User, id int64) (*HousePrice, error)
	// offset: bỏ qua bao nhiêu hồ sơ đầu (tải thêm); 0 là trang đầu.
	CTVHome(ctx context.Context, u *model.User, tab string, offset int) (*CTVHome, error)
	Income(ctx context.Context, u *model.User) (*Income, error)
	// Bản đồ trong app CTV: công trình của mình + chấm công trình CTV khác (chỉ toạ độ).
	CTVMap(ctx context.Context, u *model.User) (*CTVMap, error)
	Geocode(ctx context.Context, lat, lng float64) string
	// Tìm địa điểm theo địa chỉ (ô tìm trên bản đồ).
	SearchPlace(ctx context.Context, u *model.User, q string) (*PlaceSearch, error)
	// CheckPhoto: kiểm 1 ảnh vừa chụp. fullSHA: sha256 của ảnh gốc khi app gửi bản thu nhỏ (mạng yếu); "" = f là ảnh gốc.
	CheckPhoto(ctx context.Context, u *model.User, f Upload, meta, fullSHA string) (*CheckResult, error)
	Create(ctx context.Context, u *model.User, files []Upload, meta, requestID string, of int64) (*UploadResult, error)
	AddPhotos(ctx context.Context, u *model.User, id int64, files []Upload, meta string) (*UploadResult, error)
	DeletePhoto(ctx context.Context, u *model.User, id, pid int64) (string, error)
	Save(ctx context.Context, u *model.User, id int64, f model.HouseFields, submit bool) (string, bool, error)
	State(ctx context.Context, u *model.User, id int64) (map[string]string, error)
	// Detail: desc như Review, để tính hồ sơ kế tiếp (queue_next).
	Detail(ctx context.Context, u *model.User, id int64, desc bool) (*HouseDetail, error)
	// size: "" ảnh thu nhỏ 1568px, "card" ảnh cỡ thẻ 640px, "original" ảnh gốc
	PhotoFile(ctx context.Context, u *model.User, pid int64, size string) ([]byte, string, error)
	AddVideos(ctx context.Context, u *model.User, id int64, next func() (*VideoPart, error)) (*UploadResult, error)
	DeleteVideo(ctx context.Context, u *model.User, id, vid int64) (string, error)
	// VideoFile: đường dẫn file + kiểu của video theo link có chữ ký.
	VideoFile(ctx context.Context, vid int64, exp, sig string) (string, string, error)

	Queue(ctx context.Context, q QueueQuery) ([]model.House, int, error)
	ApproveMany(ctx context.Context, by *model.User, ids []int64) (string, int, error)
	// Review: desc = admin duyệt lần lượt theo hàng chờ mới nhất trước (next_id là hồ sơ cũ hơn kế tiếp).
	// seen: dấu bộ ảnh / video admin đã xem (HouseDetail.MediaSig); "" = không so (app / web cũ).
	Review(ctx context.Context, by *model.User, id int64, action, reason string, desc bool, seen string) (*ReviewResult, error)
	Undo(ctx context.Context, by *model.User, id int64) (string, error)
	EditInfo(ctx context.Context, by *model.User, id int64, f model.HouseFields) (string, error)
	SetAmount(ctx context.Context, by *model.User, id int64, amount int64, reason string) (string, error)
	SetScope(ctx context.Context, by *model.User, id int64, scope string) (string, error)
	// SetDupSaid: kết luận so sánh hồ sơ nghi trùng (khac | dot), "" = So sánh lại.
	SetDupSaid(ctx context.Context, by *model.User, id int64, said string) (string, error)
	// RemovePhoto: admin xoá 1 ảnh không đạt tiêu chuẩn khỏi hồ sơ (có lý do), tính lại tiền nếu chưa chi.
	RemovePhoto(ctx context.Context, by *model.User, id, pid int64, reason string) (string, error)
	RotatePhoto(ctx context.Context, by *model.User, id, pid int64, deg int) (string, error)
	AdminAddPhotos(ctx context.Context, by *model.User, id int64, files []Upload, meta string) (*UploadResult, error)
	AdminAddVideos(ctx context.Context, by *model.User, id int64, next func() (*VideoPart, error)) (*UploadResult, error)
	Split(ctx context.Context, by *model.User, id int64, in SplitInput) (*SplitResult, error)
	// Overview: u là người xem (thẩm định viên nhận bản rút gọn, appraiser_view.go)
	Overview(ctx context.Context, u *model.User, q OverviewQuery) (*Overview, error)

	// Bản đồ công trình + số công trình mỗi CTV đã chụp.
	Map(ctx context.Context, q OverviewQuery) (*MapData, error)

	// Trang sale (sale_service.go): không tiền. Bản đồ công khai dùng chung SaleMap.
	SaleMap(ctx context.Context, province string, ctv int64, approved bool) (*SaleMapData, error)
	// SaleMapLayers: thêm lớp Cộng tác viên, Khách hàng cho sale (phân quyền v0.5); vai trò khác: không thêm.
	SaleMapLayers(ctx context.Context, u *model.User, d *SaleMapData) error
	// Khách hàng (lấy từ pipeline Kinh doanh của Dezon Pro): admin, người kiểm duyệt, sale xem
	Customers(ctx context.Context, u *model.User) ([]repository.Customer, error)
	SyncCustomers(ctx context.Context) (int, error)
	StartCustomerSync(every time.Duration)
	// Quy tắc duyệt ảnh cho AI (admin viết ở trang Cấu hình)
	AIRules(ctx context.Context) (*AIRules, error)
	SaveAIRules(ctx context.Context, by *model.User, rules string) (string, *AIRules, error)
	SavePhotoOrder(ctx context.Context, by *model.User, order string) (string, error)
	// Cấu hình AI (mô hình, thời gian chờ, thử lại, AI kiểm ảnh trên app); AIWait: giây app chờ AI đọc hồ sơ
	AIOptions(ctx context.Context) *AIOptionsInfo
	SaveAIOptions(ctx context.Context, by *model.User, in AIOptions) (string, *AIOptionsInfo, error)
	AIWait(ctx context.Context) int
	// Bản đồ công khai (chưa đăng nhập): như sale, không tên CTV; ảnh đại diện qua link có chữ ký.
	PublicMap(ctx context.Context, province string) (*SaleMapData, error)
	PublicProject(ctx context.Context, id int64) (*PublicProject, error)
	// ContractorSites: công trình CTV chụp có SĐT nhà thầu trùng phone (app nhà thầu)
	ContractorSites(ctx context.Context, phone string) ([]NTSite, error)
	PublicPhotoURL(pid int64) string
	PublicPhoto(ctx context.Context, pid int64, sig, size string) ([]byte, error)
	PublicSearchPlace(ctx context.Context, q string) (*PlaceSearch, error)
	SaleProjects(ctx context.Context, f repository.SaleFilter, page int) (*SaleProjectList, error)
	SaleProject(ctx context.Context, id int64, approved bool) (*SaleProjectDetail, error)
	// AppraiserProjects: CTV thẩm định (app): che SĐT nhà thầu, đánh dấu công trình mình đã chấm
	AppraiserProjects(ctx context.Context, u *model.User, rows []repository.SaleProject) error
	Contractors(ctx context.Context, q string, approved bool) ([]repository.Contractor, error)

	// Hồ sơ Messenger (dezon-inbox): đồng bộ ngay, trạng thái, chạy định kỳ.
	SyncInbox(ctx context.Context) (*SyncStatus, error)
	InboxStatus(ctx context.Context) (*SyncStatus, error)
	StartInboxSync(every time.Duration)
	// NotifyInbox: UniInbox báo có hồ sơ mới ⇒ đồng bộ ngay
	NotifyInbox()

	// Gán tỉnh mới (34 tỉnh) cho hồ sơ cũ chưa có, trả số hồ sơ đã gán.
	BackfillProvinces(ctx context.Context) (int, error)
	// FixRepeatedProvince: bỏ tên tỉnh lặp ở cuối địa chỉ các hồ sơ cũ (chạy lúc khởi động).
	FixRepeatedProvince(ctx context.Context) (int, error)
	// NormalizeContractorNames: tên nhà thầu đã lưu theo luật viết hoa tên riêng (chạy lúc khởi động).
	NormalizeContractorNames(ctx context.Context) (int, error)

	// RunDriveSync đẩy các hồ sơ chờ lên Google Drive (chạy nền, gọi lúc khởi động và sau mỗi lần gửi duyệt).
	RunDriveSync()
	// RunPhoneMaskScan: quét nền SĐT trên ảnh để che (chạy tới khi ctx huỷ)
	RunPhoneMaskScan(ctx context.Context)
	// RunCoverScan: AI chấm nền ảnh đại diện (ảnh cũ, ảnh Messenger), chạy tới khi ctx huỷ. Tốn tiền AI: chỉ gọi khi COVER_AI=1
	RunCoverScan(ctx context.Context, rater ai.CoverRater)
	RunMapPos(ctx context.Context)
	// RunWardFill / FillWards: điền phường / xã mới cho hồ sơ (ward_fill.go)
	RunWardFill(ctx context.Context, geo WardGeo, keys ai.KeyWatch)
	FillWards(ctx context.Context, geo WardGeo, geoMax int) (int, bool, error)
	// Đối chiếu tin Messenger báo đã trả tiền (chỉ đọc)
	MessengerPaid(ctx context.Context, from string, fresh bool) (*MessengerPaidData, error)
	MessengerPaidImage(ctx context.Context, key string) ([]byte, error)
	ScanMapPos(ctx context.Context) (found, n int, err error)
	// ResumeAI: hồ sơ còn "AI đang đọc" từ lần chạy trước (máy chủ tắt giữa chừng). Gọi 1 lần lúc khởi động.
	ResumeAI(ctx context.Context) error
	// Wait chờ các việc chạy nền (AI, Drive) xong: dùng khi tắt máy chủ và trong test.
	Wait()
}

type houseService struct {
	remindBank BankReminder // nil: không tự nhắc (SetBankReminder)
	houses     repository.HouseRepository
	photos     repository.PhotoRepository
	logs       repository.LogRepository
	users      repository.UserRepository
	payments   repository.PaymentRepository
	settings   repository.SettingsRepository
	files      *storage.Files
	ai         ai.Reader
	ocr        ocr.Finder
	geo        Geocoder
	drive      *gdrive.Client // nil: tắt
	public     string
	inbox      *inboxSync                // nil: không lấy hồ sơ Messenger
	mediaKey   []byte                    // ký link xem video
	pub        publicMapCache            // bản đồ công khai: nhớ tạm theo tỉnh
	ctvGeo     ctvGeoCache               // toạ độ địa chỉ CTV (lớp Cộng tác viên trên bản đồ)
	sync       repository.SyncRepository // quy tắc duyệt ảnh của admin (khoá ai_rules)
	rules      aiRulesCache
	aiOpts     aiOptionsCache                              // cấu hình AI (khoá ai_options)
	customers  repository.CustomerRepository               // khách hàng của CTV kinh doanh (nil: tắt)
	dezon      repository.DezonRepository                  // công trình dezon.vn trên bản đồ (nil: tắt)
	ntAlias    func(ctx context.Context) map[string]string // nhóm ảnh CTV đã gộp vào nhà thầu khác (nil: không gộp)
	leads      LeadSource                                  // nguồn khách hàng (dezon.tech; nil: tắt)

	bg      sync.WaitGroup
	aiSem   chan struct{} // giới hạn số lượt AI chạy cùng lúc
	driveMu sync.Mutex
	created createRetries // hồ sơ vừa tạo theo request_id (gửi lại sau khi hết giờ chờ)
	now     func() time.Time
}

// Geocoder: địa chỉ của toạ độ.
type Geocoder interface {
	Address(ctx context.Context, lat, lng float64) (string, error)
	Search(ctx context.Context, q string) ([]geo.Place, error)
}

type HouseDeps struct {
	Houses   repository.HouseRepository
	Photos   repository.PhotoRepository
	Logs     repository.LogRepository
	Users    repository.UserRepository
	Payments repository.PaymentRepository
	Settings repository.SettingsRepository
	Files    *storage.Files
	AI       ai.Reader
	Geo      Geocoder
	// OCR: tìm SĐT trên ảnh để che (nil: không che)
	OCR    ocr.Finder
	Drive  *gdrive.Client
	Public string
	// Hồ sơ Messenger: Inbox nil thì tắt; Auth (tạo CTV) và Sync (con trỏ đồng bộ) cần khi bật.
	Inbox inbox.Source
	Auth  repository.AuthRepository
	Sync  repository.SyncRepository
	// Dezon: công trình dezon.vn (đếm số theo tỉnh trên bản đồ; nil: tắt)
	Dezon repository.DezonRepository
	// Customers + Leads: khách hàng lấy từ Dezon Pro (Leads nil: tắt)
	Customers repository.CustomerRepository
	Leads     LeadSource
	// MediaKey: khoá ký link xem video (trống: khoá ngẫu nhiên, link hết hiệu lực khi khởi động lại).
	MediaKey string
	// ContractorAliases: khoá nhóm ảnh CTV -> khoá dòng nhà thầu đã gộp vào (ContractorService.Aliases); nil: không gộp
	ContractorAliases func(ctx context.Context) map[string]string
}

// BankReminder: nhắc CTV chưa có tài khoản nhận tiền khi hồ sơ được duyệt (ChiTraService.AutoRemindBank).
type BankReminder func(ctx context.Context, by *model.User, ctvID int64)

func NewHouseService(d HouseDeps) HouseService {
	if d.AI == nil {
		d.AI = ai.New(false, "", "")
	}
	s := &houseService{houses: d.Houses, photos: d.Photos, logs: d.Logs, users: d.Users, payments: d.Payments,
		settings: d.Settings, files: d.Files, ai: d.AI, ocr: d.OCR, geo: d.Geo, drive: d.Drive, public: d.Public,
		aiSem: make(chan struct{}, 4), now: time.Now, mediaKey: newMediaKey(d.MediaKey), sync: d.Sync, customers: d.Customers, leads: d.Leads, dezon: d.Dezon, ntAlias: d.ContractorAliases}
	if d.Inbox != nil {
		s.inbox = &inboxSync{src: d.Inbox, users: d.Users, auth: d.Auth, state: d.Sync, kick: make(chan struct{}, 1)}
	}
	return s
}

func (s *houseService) SetBankReminder(f BankReminder) { s.remindBank = f }

func (s *houseService) Wait() { s.bg.Wait() }

func ptr[T any](v T) *T { return &v }

// withStats gắn ảnh bìa, số ảnh, số ảnh đạt cho danh sách hồ sơ.
func withStats(ctx context.Context, photos repository.PhotoRepository, rows []model.House) error {
	return statsWith(ctx, photos, rows, 0)
}

// queueThumbs: số ảnh nhỏ mỗi dòng hàng chờ duyệt (slide 26).
const queueThumbs = 3

// statsWith như withStats, thêm tối đa thumbs ảnh (ảnh bìa trước, rồi ảnh đẹp nhất) vào House.Thumbs.
func statsWith(ctx context.Context, photos repository.PhotoRepository, rows []model.House, thumbs int) error {
	ids := make([]int64, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	by, err := photos.ListByHouses(ctx, ids)
	if err != nil {
		return err
	}
	now := time.Now()
	for i := range rows {
		ps := by[rows[i].ID]
		rows[i].CTVPhone = ctvPhone(rows[i].CTVLogin, rows[i].CTVInboxTel)
		rows[i].PhotosTotal = len(ps)
		rows[i].PhotosValid = fillFor(&rows[i], ps, now)
		if len(ps) > 0 {
			rows[i].CoverID = ptr(ps[bestCover(ps)].ID)
		}
		if thumbs > 0 && len(ps) > 0 {
			rows[i].Thumbs, rows[i].ThumbSign = pickThumbs(ps, thumbs)
		}
	}
	return nil
}

// load: hồ sơ + quyền xem (CTV chỉ xem hồ sơ của mình).
func (s *houseService) load(ctx context.Context, u *model.User, id int64) (*model.House, error) {
	h, err := s.houses.Get(ctx, id)
	// sale không xem hồ sơ đầy đủ (có CTV, tiền): sale dùng /sale/projects/{id}
	if errors.Is(err, repository.ErrNotFound) || (err == nil && u.Role == model.RoleCTV && h.CTVID != u.ID) || u.Role == model.RoleSale {
		return nil, fail(ErrNotFound, "Không tìm thấy hồ sơ.")
	}
	if err != nil {
		return nil, err
	}
	// thẩm định viên (web) thấy như trên app: chờ duyệt, trả lại, đã duyệt, đã chi (không thấy nháp, hồ sơ bị từ chối)
	if isAppraiser(u) && !slices.Contains(appraiserStatuses, h.Status) {
		return nil, fail(ErrNotFound, "Không tìm thấy hồ sơ.")
	}
	h.CTVPhone = ctvPhone(h.CTVLogin, h.CTVInboxTel)
	return h, nil
}

func (s *houseService) note(ctx context.Context, by *model.User, action string, houseID int64, text string) {
	if err := s.logs.Add(ctx, by.ID, action, &houseID, nil, text); err != nil {
		log.Printf("ghi lịch sử hồ sơ #%d: %v", houseID, err)
	}
}

// ---------- CTV ----------

func (s *houseService) CTVHome(ctx context.Context, u *model.User, tab string, offset int) (*CTVHome, error) {
	statuses := model.StatusOrder
	for _, t := range ctvTabs {
		if t.key == tab {
			statuses = t.statuses
		}
	}
	offset = max(offset, 0)
	all, err := s.houses.CTVStatusCounts(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	res := &CTVHome{}
	for _, t := range ctvTabs {
		n := 0
		for _, st := range t.statuses {
			n += all[st]
		}
		res.Tabs = append(res.Tabs, Tab{Key: t.key, Label: t.label, Count: n})
	}
	res.Total = res.Tabs[0].Count
	if res.Rows, err = s.houses.List(ctx, repository.HouseFilter{CTVID: u.ID, Statuses: statuses}, CTVHomePage, offset); err != nil {
		return nil, err
	}
	listed := 0
	for _, st := range statuses {
		listed += all[st]
	}
	res.HasMore = offset+len(res.Rows) < listed
	if err := withStats(ctx, s.photos, res.Rows); err != nil {
		return nil, err
	}
	if err := s.markVIP(ctx, res.Rows); err != nil {
		return nil, err
	}
	if res.Money, err = s.houses.CTVMoney(ctx, u.ID); err != nil {
		return nil, err
	}
	res.Todo = all[model.StatusDraft] + all[model.StatusReturned]
	return res, nil
}

func (s *houseService) Income(ctx context.Context, u *model.User) (*Income, error) {
	res := &Income{Bank: BankParts(u.Bank), UserBank: u.Bank}
	var err error
	if res.Money, err = s.houses.CTVMoney(ctx, u.ID); err != nil {
		return nil, err
	}
	if res.Pays, err = s.payments.Payouts(ctx, u.ID); err != nil {
		return nil, err
	}
	res.Adjustments, err = s.payments.Adjustments(ctx, u.ID, true)
	return res, err
}

// PlaceSearch: kết quả ô tìm trên bản đồ: công trình trong hệ thống (tên / SĐT nhà thầu, địa chỉ) + địa điểm trên bản đồ.
type PlaceSearch struct {
	Sites  []repository.SiteHit `json:"sites"`
	Places []geo.Place          `json:"places"`
}

func (s *houseService) SearchPlace(ctx context.Context, u *model.User, q string) (*PlaceSearch, error) {
	res := &PlaceSearch{Sites: []repository.SiteHit{}, Places: []geo.Place{}}
	if len([]rune(strings.TrimSpace(q))) < 2 {
		return res, nil
	}
	// toạ độ / link Google Maps: đúng 1 điểm, không tìm theo chữ
	if p, handled, err := s.pointPlace(ctx, q, true); handled {
		if err != nil {
			return nil, err
		}
		res.Places = []geo.Place{*p}
		return res, nil
	}
	ctv := int64(0)
	if u.Role == model.RoleCTV {
		ctv = u.ID // CTV: chỉ công trình của mình
	}
	sites, err := s.houses.SearchSites(ctx, q, ctv, u.Role == model.RoleSale) // sale: chỉ công trình đã duyệt, như bản đồ sale
	if err != nil {
		return nil, err
	}
	res.Sites = sites
	if s.geo == nil {
		return res, nil
	}
	ps, err := s.geo.Search(ctx, q)
	if err != nil {
		log.Printf("tìm địa điểm %q: %v", q, err)
		if len(res.Sites) > 0 {
			return res, nil // đã có công trình khớp: không báo lỗi
		}
		return nil, fail(ErrUnavailable, "Chưa tìm được địa điểm, thử lại sau ít giây.")
	}
	res.Places = ps
	return res, nil
}

func (s *houseService) Geocode(ctx context.Context, lat, lng float64) string {
	if s.geo == nil {
		return ""
	}
	a, err := s.geo.Address(ctx, lat, lng)
	if err != nil {
		log.Printf("không lấy được địa chỉ %.4f,%.4f: %v", lat, lng, err)
		return ""
	}
	return province.TrimRepeat(a) // địa chỉ tra ngược có khi lặp tên tỉnh ở cuối
}

var shaHex = regexp.MustCompile(`^[0-9a-f]{64}$`)

func shaOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// dupHouse: hồ sơ có ảnh gần giống (dHash), nil nếu không có.
func (s *houseService) dupHouse(ctx context.Context, dhash string) (*int64, error) {
	// ponytail: quét toàn bộ dHash mỗi lần nộp, ổn tới ~100k ảnh; nhiều hơn thì chia theo vài bit đầu
	all, err := s.photos.AllDHashes(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range all {
		if imaging.Hamming(dhash, d.DHash) <= DupHamming {
			return ptr(d.HouseID), nil
		}
	}
	return nil, nil
}

// nearPhoto: số thứ tự (từ 1, theo id như danh sách ảnh) của ảnh trong hồ sơ gần giống ảnh có SimHash sim,
// 0 nếu không có. Ảnh cũ chưa có sim_hash thì bỏ qua.
func (s *houseService) nearPhoto(ctx context.Context, houseID int64, sim string) (int, error) {
	if sim == "" {
		return 0, nil
	}
	sims, err := s.photos.SimHashes(ctx, houseID)
	if err != nil {
		return 0, err
	}
	for i, h := range sims {
		if h != "" && imaging.Hamming(sim, h) <= NearHamming {
			return i + 1, nil
		}
	}
	return 0, nil
}

func (s *houseService) CheckPhoto(ctx context.Context, u *model.User, f Upload, meta, fullSHA string) (*CheckResult, error) {
	done, err := takePhoto(ctx)
	if err != nil {
		return nil, err
	}
	defer done() // gọi lại được: nhả sớm ngay sau khi giải nén xong (dưới), trước lúc chờ AI
	data, err := f.Bytes()
	if err != nil {
		return nil, fail(ErrInvalidInput, "Không đọc được ảnh gửi lên.")
	}
	if len(data) > MaxFileBytes {
		return &CheckResult{Problems: []string{"Ảnh quá 20MB"}}, nil
	}
	// app gửi bản thu nhỏ (~150KB thay vì ~800KB, mạng yếu ở tỉnh) kèm sha256 ảnh gốc: dHash, kết quả AI lưu theo ảnh
	// gốc, lúc nộp đúng ảnh đó thì dùng lại (dHash của ảnh thu nhỏ gần như y hệt ảnh gốc)
	sha := shaOf(data)
	if shaHex.MatchString(fullSHA) {
		sha = fullSHA
	}
	if hid, err := s.photos.HouseOfSHA(ctx, sha); err != nil {
		return nil, err
	} else if hid > 0 {
		return &CheckResult{Problems: []string{fmt.Sprintf("Ảnh này đã nộp ở hồ sơ %s", hsID(hid))}}, nil
	}
	// ảnh admin đã xoá: lúc nộp không nhận (savePhoto), báo luôn từ lúc chụp
	if hid, why, err := s.photos.RemovedSHA(ctx, sha); err != nil {
		return nil, err
	} else if hid > 0 {
		return &CheckResult{Problems: []string{truncate(fmt.Sprintf("Ảnh này đã bị admin xoá khỏi hồ sơ %s vì không đạt: %s", hsID(hid), why), 300)}}, nil
	}
	release, err := takeSlot(ctx)
	if err != nil {
		return nil, err
	}
	img, info, _, err := imaging.Open(data)
	if err != nil {
		release()
		return &CheckResult{Problems: []string{err.Error()}}, nil
	}
	dh, sim := imaging.Hashes(img)
	// ảnh nhỏ gửi AI làm luôn ở đây: việc AI chạy nền (tới 2 phút) chỉ giữ vài trăm KB, không giữ ảnh đã giải nén
	// (~50MB / ảnh 12MP) như trước
	var small []byte
	aiOpt, _ := s.aiOptions(ctx) // trang Cấu hình: tắt AI kiểm ảnh lúc chụp thì chỉ kiểm trùng, giờ, vị trí
	if s.ai.Enabled() && aiOpt.Check {
		small, _ = imaging.SmallJPEG(img, SmallSide)
	}
	img = nil
	release()
	done() // ảnh gốc không còn dùng: nhường chỗ cho ảnh khác
	// lúc nộp dùng lại, khỏi giải nén lần 2
	dhashes.put(sha, photoHash{dh: dh, sim: sim})
	dup, err := s.dupHouse(ctx, dh)
	if err != nil {
		return nil, err
	}
	var read *ai.Read
	aiOK := false
	if dup == nil && aiOpt.Check { // ảnh trùng: không gửi AI (đỡ tốn tiền), chỉ báo trùng
		read, aiOK = s.checkAI(ctx, sha, small, aiOpt)
	}
	var it ai.PhotoRead
	hasIt := read != nil && len(read.Photos) > 0
	if hasIt {
		it = read.Photos[0]
	}
	m := Meta{}
	if ms := ParseMetas(meta); len(ms) > 0 {
		m = ms[0].clean()
	}
	p := model.Photo{ExifTime: info.ExifTime, DupOf: dup, Address: m.Addr}
	if p.ExifTime == "" {
		p.ExifTime = m.T
	}
	if hasIt {
		p.AITime = it.Time
		if it.Address != "" {
			p.Address = it.Address
		}
		p.IsSite = ptr(it.IsSite)
	}
	// vị trí: EXIF > camera app gửi kèm > AI đọc trên ảnh (Timemark có khi chỉ in toạ độ)
	switch {
	case info.Lat != nil:
		p.Lat = info.Lat
	case m.Lat != nil:
		p.Lat = m.Lat
	case hasIt && it.Lat != 0:
		p.Lat = ptr(it.Lat)
	}
	return &CheckResult{Problems: PhotoProblems(&p, s.now()), AI: aiOK}, nil
}

// priceOf: tiền 1 hồ sơ: theo số ảnh đạt + loại chụp. Không còn thưởng video, kể cả hồ sơ cũ có video (chị Phương
// 30/12/2026: 5 ảnh 35.000đ, trên 5 ảnh chỉ chụp ngoài 35.000đ, chụp trong + ngoài 50.000đ).
func (s *houseService) priceOf(_ context.Context, st model.Settings, _ int64, valid int, scope string) (int64, error) {
	return st.AmountFor(valid, scope), nil
}

// priceSettings: cấu hình để tính tiền hồ sơ h: hồ sơ đã gửi duyệt tính theo bảng giá lúc gửi (houses.prices, trang
// Cấu hình: "hồ sơ đã gửi giữ giá cũ"); nháp / trả lại (chưa gửi hoặc sẽ gửi lại) và hồ sơ cũ chưa lưu bảng giá: giá
// hiện tại.
func (s *houseService) priceSettings(ctx context.Context, h *model.House) (model.Settings, error) {
	st, err := s.settings.Get(ctx)
	if err != nil || h == nil || model.Editable(h.Status) {
		return st, err
	}
	p, err := s.houses.Prices(ctx, h.ID)
	if err != nil {
		return st, err
	}
	return st.WithPrices(p), nil
}

// CheckAIWait: lúc CTV vừa chụp, chờ AI đọc ảnh tối đa chừng này rồi trả lời trước ("AI xem lại khi tải lên");
// AI vẫn đọc tiếp ở nền và lưu kết quả theo sha256, lúc nộp hồ sơ dùng lại không đọc lần nữa.
const CheckAIWait = 10 * time.Second

func (s *houseService) checkAI(ctx context.Context, sha string, small []byte, o AIOptions) (*ai.Read, bool) {
	type res struct {
		r  *ai.Read
		ok bool
	}
	ch := make(chan res, 1)
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		safe.Run("AI kiểm ảnh", func() {
			bctx, cancel := context.WithTimeout(context.Background(), o.budget(2*time.Minute))
			defer cancel()
			r, ok := s.cachedOrRead(bctx, sha, small)
			ch <- res{r, ok}
		})
	}()
	t := time.NewTimer(time.Duration(o.CheckWait) * time.Second) // mặc định CheckAIWait
	defer t.Stop()
	select {
	case x := <-ch:
		return x.r, x.ok
	case <-t.C:
		return nil, false
	case <-ctx.Done():
		return nil, false
	}
}

// decodeSlots: số ảnh được giải nén cùng lúc (ảnh điện thoại 12MP tốn ~50MB RAM mỗi ảnh khi mở):
// nhiều CTV tải cùng lúc thì xếp hàng thay vì làm API hết bộ nhớ.
var decodeSlots = make(chan struct{}, max(2, runtime.NumCPU()))

// dhashes: dHash + SimHash của ảnh vừa kiểm lúc chụp (theo sha256), giữ tối đa dhashMax ảnh gần nhất trong bộ nhớ.
var dhashes = &dhashCache{m: map[string]photoHash{}}

const dhashMax = 20000

// photoHash: dHash (so trùng giữa các hồ sơ) và SimHash (so ảnh gần giống trong cùng hồ sơ) của 1 ảnh.
type photoHash struct{ dh, sim string }

type dhashCache struct {
	mu    sync.Mutex
	m     map[string]photoHash
	order []string
}

func (c *dhashCache) get(sha string) (photoHash, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[sha]
	return v, ok
}

func (c *dhashCache) put(sha string, h photoHash) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[sha]; ok {
		return
	}
	c.m[sha] = h
	c.order = append(c.order, sha)
	if len(c.order) > dhashMax {
		delete(c.m, c.order[0])
		c.order = c.order[1:]
	}
}

// takeSlot: giữ 1 chỗ xử lý ảnh (trả hàm nhả); người dùng huỷ (ctx) khi đang chờ thì thôi.
// photoSlots: số ảnh tải lên được đọc vào RAM cùng lúc (cả máy chủ). Ảnh chờ tới lượt nằm ở file tạm trên đĩa,
// không chiếm RAM: thử 100 CTV cùng lúc (600 ảnh kiểm + 100 lượt nộp) trước đây RAM lên 3,6GB vì mọi ảnh đều
// được đọc vào RAM rồi mới xếp hàng chờ giải nén.
var photoSlots = make(chan struct{}, max(4, 2*runtime.NumCPU()))

// takePhoto: giữ 1 chỗ đọc ảnh; hàm trả về nhả chỗ (gọi nhiều lần không sao).
func takePhoto(ctx context.Context) (func(), error) {
	select {
	case photoSlots <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-photoSlots }) }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func takeSlot(ctx context.Context) (func(), error) {
	select {
	case decodeSlots <- struct{}{}:
		return func() { <-decodeSlots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// cachedOrRead: kết quả AI đọc 1 ảnh, dùng lại theo sha256 nếu đã đọc. Tắt AI / lỗi: nil, false.
// small: ảnh đã thu nhỏ (SmallJPEG) để gửi AI; nil: chỉ dùng kết quả đã lưu.
func (s *houseService) cachedOrRead(ctx context.Context, sha string, small []byte) (*ai.Read, bool) {
	if c, err := s.photos.CacheGet(ctx, []string{sha}); err == nil {
		if raw, ok := c[sha]; ok {
			var r ai.Read
			if json.Unmarshal(raw, &r) == nil {
				return &r, true
			}
		}
	}
	if !s.ai.Enabled() || len(small) == 0 {
		return nil, false
	}
	o, _ := s.aiOptions(ctx)
	actx, cancel := context.WithTimeout(ctx, o.budget(2*time.Minute))
	defer cancel()
	r, err := s.ai.ReadPhotos(s.withAI(actx), [][]byte{small})
	if err != nil {
		log.Printf("AI kiểm 1 ảnh: %v", err)
		return nil, false
	}
	if raw, err := json.Marshal(r); err == nil {
		_ = s.photos.CachePut(ctx, sha, raw)
	}
	return r, true
}

// savePhoto lưu 1 ảnh vào hồ sơ. Trả câu báo lỗi nếu không nhận.
// draft: CTV gửi từ app (hồ sơ phải còn nháp / bị trả lại, kiểm lúc ghi); false: nhập từ Messenger.
// saveHow: cách lưu ảnh vào hồ sơ.
type saveHow int

const (
	saveDraft  saveHow = iota // CTV nộp vào hồ sơ nháp / trả lại
	saveDirect                // đồng bộ Messenger: hồ sơ ở mọi trạng thái
	saveAdmin                 // admin thêm ảnh: như saveDirect, nhận lại cả ảnh admin đã xoá (thêm lại khi xoá nhầm)
	// saveAppraiser: hồ sơ thẩm định viên tự chụp (30/12/2026): nhận cả ảnh chọn từ thư viện, không chặn ảnh gần giống,
	// không đánh dấu trùng ảnh hồ sơ khác (chụp lại đúng công trình CTV đã chụp); vẫn chặn cùng file đã nộp ở hồ sơ khác
	saveAppraiser
)

func (s *houseService) savePhoto(ctx context.Context, houseID int64, data []byte, m Meta, how saveHow) (string, error) {
	if len(data) > MaxFileBytes {
		return "ảnh quá 20MB", nil
	}
	// CTV nộp từ app: chỉ nhận ảnh chụp bằng máy ảnh trong app (app gửi kèm giờ chụp "t" cho từng ảnh);
	// ảnh chọn từ thư viện (Timemark, ảnh cũ...) không có "t" (22/12/2026). Ảnh Messenger, ảnh admin thêm giữ như cũ.
	if how == saveDraft && !minuteRE.MatchString(m.T) {
		return ErrNotAppCamera, nil
	}
	sha := shaOf(data)
	// Admin thêm ảnh: cùng file đã ở hồ sơ khác vẫn nhận (góp ý 23/12/2026); trùng trong chính hồ sơ thì CSDL chặn.
	if hid, err := s.photos.HouseOfSHA(ctx, sha); err != nil {
		return "", err
	} else if hid > 0 && how != saveAdmin {
		return fmt.Sprintf("ảnh này đã nộp ở hồ sơ %s", hsID(hid)), nil
	}
	// ảnh admin đã xoá vì không đạt: không nhận lại (CTV gửi lại, Messenger đồng bộ kéo lại)
	if hid, why, err := s.photos.RemovedSHA(ctx, sha); err != nil {
		return "", err
	} else if hid > 0 && how != saveAdmin {
		return truncate(fmt.Sprintf("ảnh này đã bị admin xoá khỏi hồ sơ %s vì không đạt: %s", hsID(hid), why), 300), nil
	}
	// dHash + SimHash: ảnh camera app đã kiểm lúc chụp (/photos/check) thì dùng lại, chỉ đọc EXIF (không giải nén
	// cả ảnh); chưa có thì giải nén + băm (nặng CPU / RAM nhất, xếp hàng theo decodeSlots).
	// Ảnh thu nhỏ không tạo lúc nộp: storage tạo khi xem / AI đọc lần đầu.
	var info imaging.Info
	var format string
	h, hit := dhashes.get(sha)
	dh, sim := h.dh, h.sim
	if hit && sim != "" {
		var err error
		if info, format, err = imaging.Probe(data); err != nil {
			return err.Error(), nil
		}
	} else {
		release, err := takeSlot(ctx)
		if err != nil {
			return "", err
		}
		img, inf, f, err := imaging.Open(data)
		if err != nil {
			release()
			return err.Error(), nil
		}
		info, format = inf, f
		dh, sim = imaging.Hashes(img)
		release()
	}
	if how == saveDraft { // CTV nộp từ app: không nhận ảnh chụp lại cùng khung hình (ảnh Messenger, ảnh admin thêm giữ như cũ)
		if n, err := s.nearPhoto(ctx, houseID, sim); err != nil {
			return "", err
		} else if n > 0 {
			return fmt.Sprintf("ảnh gần giống ảnh %02d đã có trong hồ sơ, chụp góc khác", n), nil
		}
	}
	// Admin thêm ảnh: thêm tự do, không đánh dấu trùng ảnh hồ sơ khác (góp ý 23/12/2026); ảnh vẫn tính tiền.
	var dup *int64
	if how != saveAdmin && how != saveAppraiser {
		d, err := s.dupHouse(ctx, dh)
		if err != nil {
			return "", err
		}
		dup = d
	}
	if err := s.files.SavePhoto(sha, data, nil); err != nil {
		return "", err
	}
	m = m.clean()
	p := &model.Photo{HouseID: houseID, SHA256: sha, DHash: dh, SimHash: sim, ExifTime: info.ExifTime, Address: m.Addr, DupOf: dup,
		Mime: imaging.MimeOf(format)}
	if p.ExifTime == "" {
		p.ExifTime = m.T
	}
	p.Lat, p.Lng = info.Lat, info.Lng
	if p.Lat == nil {
		p.Lat, p.Lng = m.Lat, m.Lng
	}
	insert := s.photos.Insert
	if how == saveDraft || how == saveAppraiser {
		insert = func(ctx context.Context, p *model.Photo) error { return s.photos.InsertDraft(ctx, p, model.MaxPhotos) }
	}
	if err := insert(ctx, p); err != nil {
		switch {
		case errors.Is(err, repository.ErrDuplicate) && how == saveAdmin:
			return "ảnh này đã có trong hồ sơ", nil
		case errors.Is(err, repository.ErrDuplicate):
			return "ảnh này vừa được nộp", nil
		case errors.Is(err, repository.ErrFull):
			return fmt.Sprintf("mỗi hồ sơ tối đa %d ảnh", model.MaxPhotos), nil
		case errors.Is(err, repository.ErrNotEditable):
			return "hồ sơ đã gửi duyệt, không thêm ảnh được", nil
		}
		return "", err
	}
	return "", nil
}

// takeFiles lưu các ảnh vào hồ sơ, trả số ảnh nhận và các câu báo.
func (s *houseService) takeFiles(ctx context.Context, houseID int64, files []Upload, metas []Meta, how saveHow) (int, []string, error) {
	have, err := s.photos.Count(ctx, houseID)
	if err != nil {
		return 0, nil, err
	}
	room := max(0, model.MaxPhotos-have)
	msgs := []string{}
	ok := 0
	addr, ctName, ctPhone := "", "", ""
	for k, f := range files {
		if k >= room {
			msgs = append(msgs, fmt.Sprintf("Mỗi hồ sơ tối đa %d ảnh, đã bỏ bớt ảnh thừa.", model.MaxPhotos))
			break
		}
		var m Meta
		if k < len(metas) {
			m = metas[k]
		}
		done, err := takePhoto(ctx)
		if err != nil {
			return ok, msgs, err
		}
		data, err := f.Bytes()
		if err != nil {
			done()
			return ok, msgs, fail(ErrInvalidInput, "Không đọc được ảnh gửi lên.")
		}
		why, err := s.savePhoto(ctx, houseID, data, m, how)
		done()
		if err != nil {
			return ok, msgs, err
		}
		if why != "" {
			name := f.Name
			if name == "" {
				name = fmt.Sprintf("Ảnh %d", k+1)
			}
			msgs = append(msgs, name+": "+why)
			continue
		}
		ok++
		c := m.clean()
		if addr == "" {
			addr = c.Addr
		}
		if ctName == "" && ctPhone == "" && (c.CtName != "" || c.CtPhone != "") {
			ctName, ctPhone = c.CtName, c.CtPhone
		}
	}
	if ok > 0 && addr != "" { // chụp bằng camera app: điền sẵn địa chỉ cho CTV
		_ = s.houses.FillAddressIfEmpty(ctx, houseID, addr)
	}
	if ok > 0 && (ctName != "" || ctPhone != "") { // nhà thầu quét trên bảng hiệu
		_ = s.houses.FillContractorIfEmpty(ctx, houseID, ctName, ctPhone)
	}
	return ok, msgs, nil
}

func (s *houseService) uploadedMessage(ok int) string {
	if ok == 0 {
		return "Không ảnh nào được nhận, xem lý do bên dưới."
	}
	if s.ai.Enabled() {
		return fmt.Sprintf("Đã tải lên %d ảnh. AI đang đọc chữ trên ảnh.", ok)
	}
	return fmt.Sprintf("Đã tải lên %d ảnh. Đã kiểm tra từng ảnh.", ok)
}

// Create: requestID (app gửi kèm, có thể rỗng) để nhận ra lần gửi lại của cùng lô tạo hồ sơ (createRetries).
// of: thẩm định viên chụp từ trang thẩm định công trình of (0: không chọn); CTV thường thì bỏ qua.
func (s *houseService) Create(ctx context.Context, u *model.User, files []Upload, meta, requestID string, of int64) (*UploadResult, error) {
	if u.Role != model.RoleCTV {
		return nil, ErrForbidden
	}
	if len(files) == 0 {
		return nil, fail(ErrInvalidInput, "Chưa chọn ảnh nào.")
	}
	target, err := s.appraisalTarget(ctx, u, of)
	if err != nil {
		return nil, err
	}
	// gửi lại lô tạo hồ sơ sau khi hết giờ chờ (cùng request_id): trả hồ sơ đã tạo, không thêm ảnh
	var finish func(int64)
	for finish == nil {
		old, f, err := s.created.claim(ctx, u.ID, requestID, s.now)
		if err != nil {
			return nil, err
		}
		if old > 0 {
			if h, err := s.houses.Get(ctx, old); err == nil && h.CTVID == u.ID {
				return &UploadResult{Message: "Hồ sơ đã được tạo từ lần gửi trước.", Messages: []string{}, HouseID: ptr(old)}, nil
			} else if err != nil && !errors.Is(err, repository.ErrNotFound) {
				return nil, err
			}
			s.created.forget(u.ID, requestID, old)
		}
		finish = f
	}
	var made int64
	defer func() { finish(made) }()
	// Ảnh đã lên tới máy chủ: app rớt mạng giữa chừng thì vẫn lưu cho xong, không để lại nháp thiếu ảnh
	keep := context.WithoutCancel(ctx)
	ctx, cancel := context.WithTimeout(keep, createSaveTime)
	defer cancel()
	hid, err := s.houses.Create(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	// thẩm định viên (phiên thẩm định hoặc bật "vào ô nào cũng là thẩm định viên"): hồ sơ thẩm định, không AI, không tiền
	how := saveDraft
	if u.Appraises() {
		if err := s.houses.MarkByAppraiser(ctx, hid, target); err != nil {
			_ = s.houses.Delete(keep, hid)
			return nil, err
		}
		how = saveAppraiser
	}
	ok, msgs, err := s.takeFiles(ctx, hid, files, ParseMetas(meta), how)
	if err != nil || ok == 0 {
		if e := s.houses.Delete(keep, hid); e != nil {
			log.Printf("dọn hồ sơ #%d tạo dở: %v", hid, e)
		}
		if err != nil {
			return nil, err
		}
		return &UploadResult{Message: s.uploadedMessage(0), Messages: msgs}, nil
	}
	s.note(ctx, u, ActCreate, hid, "")
	made = hid
	if how != saveAppraiser {
		s.startAI(hid, nil)
	}
	return &UploadResult{Message: s.uploadedMessage(ok), Messages: msgs, HouseID: ptr(hid), Added: ok}, nil
}

func (s *houseService) AddPhotos(ctx context.Context, u *model.User, id int64, files []Upload, meta string) (*UploadResult, error) {
	h, err := s.load(ctx, u, id)
	if err != nil {
		return nil, err
	}
	sent, err := s.mediaGate(u, h, "Hồ sơ đang được duyệt, không thêm ảnh được.")
	if err != nil {
		return nil, err
	}
	var old int64
	if sent { // gửi rồi, còn hạn sửa: tiền tự tính trước khi thêm
		if old, err = s.autoPrice(ctx, h); err != nil {
			return nil, err
		}
	}
	before, err := s.photoIDs(ctx, id)
	if err != nil {
		return nil, err
	}
	how := saveDraft
	if h.ByAppraiser {
		how = saveAppraiser
	}
	ok, msgs, err := s.takeFiles(ctx, id, files, ParseMetas(meta), how)
	if err != nil {
		return nil, err
	}
	msg := s.uploadedMessage(ok)
	if ok > 0 && sent {
		if money := s.afterSentEdit(ctx, u, h, old, fmt.Sprintf("Thêm %d ảnh", ok)); money != "" {
			msg += " Tiền hồ sơ" + strings.TrimPrefix(money, ", tiền") + "."
		}
	}
	if ok > 0 && !h.ByAppraiser {
		s.startAIAdded(ctx, h, before)
	}
	return &UploadResult{Message: msg, Messages: msgs, HouseID: ptr(id), Added: ok}, nil
}

func (s *houseService) DeletePhoto(ctx context.Context, u *model.User, id, pid int64) (string, error) {
	h, err := s.load(ctx, u, id)
	if err != nil {
		return "", err
	}
	const locked = "Hồ sơ đang được duyệt, không xoá ảnh được."
	sent, err := s.mediaGate(u, h, locked)
	if err != nil {
		return "", err
	}
	var old int64
	if sent {
		if old, err = s.autoPrice(ctx, h); err != nil {
			return "", err
		}
	}
	// hồ sơ đã gửi vẫn phải đủ ảnh tối thiểu như lúc gửi (muốn thay ảnh thì thêm ảnh mới trước rồi xoá): đếm sau khi khoá
	// hồ sơ (DeleteDraft), 2 lệnh xoá cùng lúc không cùng lọt qua
	p, err := s.photos.DeleteDraft(ctx, pid, id, SubmitMinPhotos)
	if errors.Is(err, repository.ErrTooFew) {
		return "", fail(ErrInvalidInput, "Hồ sơ đã gửi phải còn ít nhất %d ảnh. Thêm ảnh mới trước rồi xoá ảnh này.", SubmitMinPhotos)
	}
	if errors.Is(err, repository.ErrNotFound) {
		return "", fail(ErrNotFound, "Không tìm thấy ảnh.")
	}
	if errors.Is(err, repository.ErrNotEditable) {
		return "", s.lockedErr(h, locked)
	}
	if err != nil {
		return "", err
	}
	s.dropPhoto(ctx, p.SHA256)
	if sent {
		if money := s.afterSentEdit(ctx, u, h, old, fmt.Sprintf("Xoá 1 ảnh (mã ảnh %d)", pid)); money != "" {
			return "Đã xoá ảnh. Tiền hồ sơ" + strings.TrimPrefix(money, ", tiền") + ".", nil
		}
	}
	return "Đã xoá ảnh.", nil
}

func (s *houseService) Save(ctx context.Context, u *model.User, id int64, f model.HouseFields, submit bool) (string, bool, error) {
	h, err := s.load(ctx, u, id)
	if err != nil {
		return "", false, err
	}
	if u.Role != model.RoleCTV || !model.Editable(h.Status) {
		return "", false, fail(ErrForbidden, "Hồ sơ đang được duyệt, không sửa được.")
	}
	if err := checkKind(f); err != nil {
		return "", false, err
	}
	// loại công trình + số tầng bắt buộc khi gửi từ app đã có ô loại công trình; hồ sơ Messenger không chặn
	withKind := KindAware(ctx, f.Kind != nil) && h.Source != "inbox"
	if err := s.houses.UpdateDraftFields(ctx, id, CleanFields(f)); err != nil {
		if errors.Is(err, repository.ErrNotEditable) {
			return "", false, fail(ErrForbidden, "Hồ sơ đang được duyệt, không sửa được.")
		}
		return "", false, err
	}
	if !submit {
		return "Đã lưu nháp.", false, nil
	}
	if h.ByAppraiser {
		return s.submitAppraiser(ctx, u, h)
	}
	if h.AIState == model.AIReading {
		return "AI đang kiểm tra ảnh, đợi vài giây rồi bấm \"Gửi duyệt\".", false, nil
	}
	if h, err = s.houses.Get(ctx, id); err != nil {
		return "", false, err
	}
	ps, err := s.photos.ListByHouse(ctx, id)
	if err != nil {
		return "", false, err
	}
	st, err := s.settings.Get(ctx)
	if err != nil {
		return "", false, err
	}
	// tuổi ảnh tính tới lúc gửi này; cũng là mốc lần gửi gần nhất lưu vào hồ sơ (last_sent_at), fillFor dùng lại khi xem
	sentAt := s.now()
	valid := fillProblemsAt(ps, sentAt, sentAt)
	miss := []string{}
	for _, it := range ChecklistFor(h, valid, SubmitMinPhotos, withKind) {
		if !it.OK {
			miss = append(miss, it.Message)
		}
	}
	if len(miss) > 0 {
		return "Chưa gửi được. Còn thiếu: " + strings.Join(miss, "; ") + ".", false, nil
	}
	var lat, lng *float64
	for _, p := range ps {
		if len(p.Problems) == 0 && p.Lat != nil && p.Lng != nil {
			lat, lng = p.Lat, p.Lng
			break
		}
	}
	// Chặn chụp trùng: công trình đã có hồ sơ trong hạn thì không cho gửi
	dup := ""
	hit, err := s.checkSite(ctx, id, lat, lng, h.ContractorPhone, true)
	if err != nil {
		return "", false, err
	}
	// Thẩm định viên không bị chặn trùng công trình: được chụp lại công trình bất kỳ lúc nào (Cao Hưng 16/12/2026).
	// Tính theo quyền của tài khoản, kể cả khi đăng nhập app bằng ô Cộng tác viên (góp ý 29/12/2026: Trần Thanh Phong bị chặn).
	if hit != nil && hit.Block && !s.appraiserAccount(ctx, u) {
		s.note(ctx, u, "Chặn gửi: trùng công trình", id, hit.Reason)
		return fmt.Sprintf("Chưa gửi được: công trình này đã có người chụp ngày %s (hồ sơ %s). Mỗi công trình chỉ nhận 1 hồ sơ trong %d ngày.",
			hit.Of.SubmittedAt.In(VN).Format("02/01/2006"), hsID(hit.Of.ID), st.DupDays), false, nil
	}
	if hit != nil {
		dup = hit.Warn
		if dup == "" { // thẩm định viên gửi trùng: ghi lý do trùng cho người duyệt thấy
			dup = hit.Reason
		}
		dup = clip(dup, MaxDupLen)
	}
	vs, err := s.photos.Videos(ctx, id)
	if err != nil {
		return "", false, err
	}
	amount := st.AmountFor(valid, h.EffScope())
	// lưu bảng giá đang áp dụng (trước khi gửi: hồ sơ vẫn là nháp nên chưa dùng tới; gửi lỗi thì lần gửi sau ghi đè)
	if err := s.houses.SetPrices(ctx, id, st.Prices()); err != nil {
		return "", false, err
	}
	// gửi duyệt chỉ khi ảnh / video không đổi từ lúc đọc ở trên (tiền tính theo đúng bộ này)
	if err := s.houses.SubmitDraft(ctx, id, amount, lat, lng, dup, s.drive != nil, repository.SigOf(ps, vs), &sentAt); err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound), errors.Is(err, repository.ErrNotEditable):
			return "", false, fail(ErrConflict, "Hồ sơ vừa đổi trạng thái, tải lại trang nhé.")
		case errors.Is(err, repository.ErrChanged):
			return "Ảnh hoặc video vừa thay đổi trong lúc gửi, bấm \"Gửi duyệt\" lại nhé.", false, nil
		}
		return "", false, err
	}
	s.note(ctx, u, ActSubmit, id, fmt.Sprintf("%d ảnh hợp lệ, %s", valid, Money(amount)))
	s.assignProvince(ctx, id)
	if s.drive != nil {
		go s.RunDriveSync()
	}
	return "Đã gửi hồ sơ cho admin duyệt.", true, nil
}

func (s *houseService) State(ctx context.Context, u *model.User, id int64) (map[string]string, error) {
	h, err := s.load(ctx, u, id)
	if err != nil {
		return nil, err
	}
	return map[string]string{"ai_state": h.AIState, "status": h.Status}, nil
}

func (s *houseService) Detail(ctx context.Context, u *model.User, id int64, desc bool) (*HouseDetail, error) {
	h, err := s.load(ctx, u, id)
	if err != nil {
		return nil, err
	}
	ps, err := s.photos.ListByHouse(ctx, id)
	if err != nil {
		return nil, err
	}
	logs, err := s.logs.ForHouse(ctx, id, h.BatchID)
	if err != nil {
		return nil, err
	}
	m, err := s.houses.CTVMoney(ctx, h.CTVID)
	if err != nil {
		return nil, err
	}
	st, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	next, left, err := s.houses.NextPending(ctx, id, desc)
	if err != nil {
		return nil, err
	}
	pos := 0
	if h.Status == model.StatusPending {
		if pos, err = s.houses.QueuePos(ctx, id, desc); err != nil {
			return nil, err
		}
	}
	valid := fillFor(h, ps, s.now())
	sortPhotos(ps, s.photoOrder(ctx)) // quy tắc xếp ảnh ở trang Cấu hình
	h.PhotosTotal, h.PhotosValid = len(ps), valid
	if idx, _, err := s.sites(ctx); err == nil {
		h.VIP = idx[h.ID].VIP
	}
	if len(ps) > 0 {
		h.CoverID = ptr(ps[0].ID)
	}
	vs, err := s.photos.Videos(ctx, id)
	if err != nil {
		return nil, err
	}
	pr, err := s.priceSettings(ctx, h) // tiền hồ sơ đã gửi: theo giá lúc gửi duyệt
	if err != nil {
		return nil, err
	}
	d := &HouseDetail{House: h, Photos: ps, Logs: logs, Valid: valid, Pay: pr.AmountFor(valid, h.EffScope()), QueueLeft: left, QueueNext: next, QueuePos: pos,
		PayScope: map[string]int64{
			model.ScopeOut:  pr.AmountFor(valid, model.ScopeOut),
			model.ScopeBoth: pr.AmountFor(valid, model.ScopeBoth),
		},
		VideoBonus: 0, // bỏ thưởng video (30/12/2026); giữ trường cho web / app cũ
		Editable:   u.Role == model.RoleCTV && model.Editable(h.Status), Todo: []string{}, BadFields: []string{},
		Issues: []Issue{}, AIFields: []string{}, EditUntil: s.editUntil(h),
		CanEditPhotos: u.Role == model.RoleCTV && model.MediaEditable(h.Status, h.SentAt, s.now())}
	d.Videos = s.withSrc(vs)
	d.MediaSig = repository.SigOf(ps, vs).String()
	d.DupSaid = lastDupSaid(h, logs)
	d.Steps = Steps(h, logs, m.Approved, st.PayMin)
	if d.Journal, err = s.journal(ctx, u, h, st.DupRadiusM); err != nil {
		return nil, err
	}
	d.Checklist = ChecklistFor(h, valid, SubmitMinPhotos, KindAware(ctx, false) && h.Source != "inbox")
	for _, it := range d.Checklist {
		if it.OK {
			continue
		}
		d.Todo = append(d.Todo, it.Message)
		if it.Key != "anh" && h.Value(it.Key) != "" { // có giá trị nhưng sai dạng
			d.BadFields = append(d.BadFields, it.Key)
		}
	}
	for i, p := range ps {
		if len(p.Problems) > 0 {
			d.Issues = append(d.Issues, Issue{Index: i + 1, Problems: p.Problems})
		}
	}
	// ô còn giữ nguyên giá trị AI đọc
	if len(h.AIJSON) > 0 {
		var got map[string]any
		if json.Unmarshal(h.AIJSON, &got) == nil {
			for _, f := range model.Fields {
				v := fmt.Sprint(got[f.Key])
				if got[f.Key] != nil && v != "" && v != "0" && (v == h.Value(f.Key) || (f.Key == "contractor_name" && CompanyName(v) == h.Value(f.Key))) {
					d.AIFields = append(d.AIFields, f.Key)
				}
			}
		}
	}
	if isAppraiser(u) {
		appraiserDetail(d)
	}
	if isAccountant(u) {
		accountantDetail(d)
	}
	return d, nil
}

// appraiserAccount: tài khoản có quyền thẩm định, dù phiên đang là CTV (middleware bỏ cờ khi app không gửi X-App-Role).
func (s *houseService) appraiserAccount(ctx context.Context, u *model.User) bool {
	if u.Appraises() {
		return true
	}
	if u.Role != model.RoleCTV {
		return false
	}
	acc, err := s.users.GetByID(ctx, u.ID)
	return err == nil && acc.Appraiser
}

// appraiserSees: CTV có quyền thẩm định xem ảnh công trình người khác như thẩm định viên (hồ sơ đang hiện trên bản đồ).
func (s *houseService) appraiserSees(ctx context.Context, u *model.User, hid int64) (bool, error) {
	if u.Role != model.RoleCTV || !u.Appraises() {
		return false, nil
	}
	return s.houses.SaleCanSeeHouse(ctx, hid, false)
}

// PhotoFile: file ảnh theo cỡ, đã xoay theo góc admin chọn (file gốc không đổi; che SĐT tính trên ảnh chưa xoay).
func (s *houseService) PhotoFile(ctx context.Context, u *model.User, pid int64, size string) ([]byte, string, error) {
	b, mime, rot, err := s.photoFile(ctx, u, pid, size)
	if err != nil || rot == 0 {
		return b, mime, err
	}
	if r, err := imaging.RotateJPEG(b, rot); err == nil {
		return r, "image/jpeg", nil
	}
	return b, mime, nil
}

func (s *houseService) photoFile(ctx context.Context, u *model.User, pid int64, size string) ([]byte, string, int, error) {
	p, err := s.photos.Get(ctx, pid)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, "", 0, fail(ErrNotFound, "Không tìm thấy ảnh.")
	}
	if err != nil {
		return nil, "", 0, err
	}
	if u.Role == model.RoleSale {
		if ok, err := s.houses.SaleCanSeeHouse(ctx, p.HouseID, true); err != nil || !ok {
			return nil, "", 0, fail(ErrNotFound, "Không tìm thấy ảnh.")
		}
	} else if ok, err := s.appraiserSees(ctx, u, p.HouseID); err != nil {
		return nil, "", 0, err
	} else if !ok {
		if _, err := s.load(ctx, u, p.HouseID); err != nil {
			return nil, "", 0, err
		}
	}
	// web đang bật "Ẩn thông tin CTV, nhà thầu" (mọi vai trò): che SĐT + mọi dòng chữ, ảnh chưa quét thì làm mờ
	if hs, ok := strings.CutPrefix(size, "hide"); ok {
		b, err := s.hiddenPhoto(p, strings.TrimPrefix(hs, "-"))
		if err != nil {
			return nil, "", 0, fail(ErrNotFound, "Không tìm thấy file ảnh.")
		}
		return b, "image/jpeg", p.Rotate, nil
	}
	// sale, CTV: ảnh có SĐT thì trả bản đã che; admin xem thử bản che: size "masked"
	if !seesOriginal(u) || size == "masked" {
		if size != storage.SizeCard && size != storage.SizeThumb {
			size = ""
		}
		mb, err := s.maskedPhoto(ctx, p, size)
		if err != nil {
			log.Printf("che SĐT ảnh #%d: %v", p.ID, err)
			_ = s.photos.SetPhoneMask(ctx, p.ID, []byte("[]")) // ảnh không quét được: không chặn xem mãi
		} else if mb != nil {
			return mb, "image/jpeg", p.Rotate, nil
		}
	}
	var b []byte
	switch size {
	case storage.SizeCard, storage.SizeThumb:
		b, err = s.files.ReadSized(p.SHA256, size)
	case "original":
		b, err = s.files.ReadPhoto(p.SHA256, false)
	default:
		b, err = s.files.ReadPhoto(p.SHA256, true)
	}
	if err != nil {
		return nil, "", 0, fail(ErrNotFound, "Không tìm thấy file ảnh.")
	}
	mime := "image/jpeg"
	if size == "original" {
		mime = p.Mime
	}
	return b, mime, p.Rotate, nil
}

// ---------- AI đọc ảnh (chạy nền) ----------

// startAI: AI đọc ảnh hồ sơ (chạy nền). only nil: cả hồ sơ; khác nil: chỉ các ảnh này (house_ai.go).
func (s *houseService) startAI(hid int64, only []int64) {
	if !s.ai.Enabled() {
		return
	}
	if err := s.houses.SetAIState(context.Background(), hid, model.AIReading); err != nil {
		log.Printf("AI hồ sơ #%d: %v", hid, err)
		return
	}
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		s.aiSem <- struct{}{}
		defer func() { <-s.aiSem }()
		o, _ := s.aiOptions(context.Background())
		ctx, cancel := context.WithTimeout(context.Background(), o.budget(10*time.Minute))
		defer cancel()
		var err error
		if !safe.Run(fmt.Sprintf("AI hồ sơ #%d", hid), func() { err = s.runAI(ctx, hid, only) }) {
			err = errors.New("lỗi bất ngờ (panic)")
		}
		if err == nil {
			// AI vừa điền địa chỉ / nhà thầu còn trống (vd đọc biển trong ảnh admin thêm): đủ thì bỏ nhãn Chờ phân loại như lúc admin sửa
			if h, gerr := s.houses.Get(ctx, hid); gerr == nil {
				s.clearLoose(ctx, h, h)
			}
		}
		if err != nil {
			log.Printf("AI hồ sơ #%d: %v", hid, err)
			// không để hồ sơ kẹt ở "AI đang đọc"
			bg := context.Background()
			if only == nil {
				_ = s.houses.ApplyAI(bg, hid, model.HouseFields{}, false)
			} else if h, err := s.houses.Get(bg, hid); err == nil {
				_ = s.houses.ApplyAIPart(bg, hid, model.HouseFields{}, partState(h, false))
			}
		}
	}()
}

// runAI: AI đọc giờ chụp, địa chỉ, bảng nhà thầu; chỉ điền ô còn trống.
// Ảnh đã được AI kiểm lúc vừa chụp/chọn thì dùng lại kết quả, chỉ gửi AI những ảnh chưa đọc.
// only khác nil: chỉ đọc các ảnh này, xong tính lại tiền (applyPart).
func (s *houseService) runAI(ctx context.Context, hid int64, only []int64) error {
	ps, err := s.photos.ListByHouse(ctx, hid)
	if err != nil {
		return err
	}
	// ảnh trùng: không gửi AI (đỡ tốn tiền), không lấy làm thông tin hồ sơ
	ps = slices.DeleteFunc(ps, func(p model.Photo) bool {
		return p.DupOf != nil || (only != nil && !slices.Contains(only, p.ID))
	})
	shas := make([]string, len(ps))
	for i, p := range ps {
		shas[i] = p.SHA256
	}
	cacheRaw, err := s.photos.CacheGet(ctx, shas)
	if err != nil {
		return err
	}
	cache := map[string]*ai.Read{}
	for sha, raw := range cacheRaw {
		var r ai.Read
		if json.Unmarshal(raw, &r) == nil {
			cache[sha] = &r
		}
	}
	todo := []model.Photo{}
	images := [][]byte{}
	for _, p := range ps {
		if cache[p.SHA256] != nil {
			continue
		}
		b, err := s.files.ReadPhoto(p.SHA256, true)
		if err != nil {
			continue
		}
		todo = append(todo, p)
		images = append(images, b)
	}
	var r *ai.Read
	ok := len(todo) == 0
	if len(images) > 0 {
		if r, err = s.ai.ReadPhotos(s.withAI(ctx), images); err != nil {
			log.Printf("AI hồ sơ #%d: %v", hid, err)
		} else {
			ok = true
		}
	}
	items := map[int64]ai.PhotoRead{}
	for _, p := range ps {
		if c := cache[p.SHA256]; c != nil && len(c.Photos) > 0 {
			items[p.ID] = c.Photos[0]
		}
	}
	if r != nil {
		for _, it := range r.Photos {
			if it.Index >= 0 && it.Index < len(todo) {
				items[todo[it.Index].ID] = it
			}
		}
	}
	write := func() error {
		for pid, it := range items {
			var lat, lng *float64
			if it.Lat != 0 || it.Lng != 0 {
				lat, lng = ptr(it.Lat), ptr(it.Lng)
			}
			if err := s.photos.ApplyAI(ctx, pid, it.Time, truncate(it.Address, MaxAddressLen), it.IsSite, lat, lng, it.Cover); err != nil {
				return err
			}
		}
		return nil
	}
	addr := ""
	for _, p := range ps {
		if it, has := items[p.ID]; has && it.Address != "" {
			addr = it.Address
			break
		}
	}
	reads := []*ai.Read{}
	for _, p := range ps {
		if c := cache[p.SHA256]; c != nil {
			reads = append(reads, c)
		}
	}
	if r != nil {
		reads = append(reads, r)
	}
	got := MergeReads(reads)
	got.Address = truncate(addr, MaxAddressLen)
	// gợi ý loại chụp: thấy ít nhất 1 ảnh công trình chụp bên trong thì "trong + ngoài"
	scope := model.ScopeOut
	for _, it := range items {
		if it.IsSite && it.Inside {
			scope = model.ScopeBoth
			break
		}
	}
	if only != nil {
		return s.applyPart(ctx, hid, got, ok, scope == model.ScopeBoth, write)
	}
	if err := write(); err != nil {
		return err
	}
	if err := s.houses.ApplyAI(ctx, hid, got, ok); err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	return s.houses.SetScopeAI(ctx, hid, scope)
}

var nonWord = regexp.MustCompile(`[^\p{L}\p{N}]`)

// MergeReads gộp nhiều lượt AI đọc. Nhà thầu: tên thấy trên nhiều ảnh nhất, SĐT lấy cùng biển đó
// (không ghép tên công ty này với số công ty khác); không có thì số trên biển không ghi tên.
// Số tầng lớn nhất, giai đoạn xa nhất.
func MergeReads(rs []*ai.Read) model.HouseFields {
	key := func(s string) string { return nonWord.ReplaceAllString(strings.ToLower(s), "") }
	count := map[string]int{}
	for _, r := range rs {
		if r != nil && r.ContractorName != "" {
			count[key(r.ContractorName)]++
		}
	}
	var best *ai.Read
	for _, r := range rs {
		if r == nil || r.ContractorName == "" {
			continue
		}
		if best == nil {
			best = r
			continue
		}
		cb, cr := count[key(best.ContractorName)], count[key(r.ContractorName)]
		if cr > cb || (cr == cb && best.ContractorPhone == "" && r.ContractorPhone != "") {
			best = r
		}
	}
	out := model.HouseFields{}
	if best != nil {
		out.ContractorName = truncate(CompanyName(best.ContractorName), 200)
		for _, r := range rs {
			if r != nil && r.ContractorName != "" && key(r.ContractorName) == key(best.ContractorName) && r.ContractorPhone != "" {
				out.ContractorPhone = r.ContractorPhone
				break
			}
		}
	}
	if out.ContractorPhone == "" {
		for _, r := range rs {
			if r != nil && r.ContractorName == "" && r.ContractorPhone != "" {
				out.ContractorPhone = r.ContractorPhone
				break
			}
		}
	}
	out.ContractorPhone = normPhone(out.ContractorPhone)
	floors, stage := 0, -1
	for _, r := range rs {
		if r == nil {
			continue
		}
		floors = max(floors, r.Floors)
		if i := slices.Index(model.Stages, r.Stage); i > stage {
			stage = i
		}
	}
	if floors > 0 {
		out.Floors = ptr(floors)
	}
	if stage >= 0 {
		out.Stage = model.Stages[stage]
	}
	return out
}

// ---------- Admin ----------

// QueueQuery: trang hàng chờ duyệt. Paged = false: kiểu cũ (app / web cũ): ListLimit hồ sơ mới nhất, xếp gửi trước
// lên trước. Paged = true: Limit hồ sơ từ vị trí Offset theo ngày tạo (Asc: cũ nhất trước, không thì mới nhất trước).
// AfterAt / AfterID (con trỏ, ưu tiên hơn Offset): trang sau hồ sơ (created_at, id) cuối của trang trước. Dùng con
// trỏ thì hồ sơ trang trước được người khác duyệt giữa hai lần tải không làm lệch trang (OFFSET lệch, bỏ sót hồ sơ).
type QueueQuery struct {
	Paged         bool
	Limit, Offset int
	Asc           bool
	AfterAt       *time.Time
	AfterID       int64
}

// PageLimit: số hồ sơ tối đa của trang này (Limit đã kẹp vào [1, QueueMaxLimit], 0 là ListLimit).
func (q QueueQuery) PageLimit() int {
	if !q.Paged || q.Limit <= 0 {
		return ListLimit
	}
	return min(q.Limit, QueueMaxLimit)
}

// QueueMaxLimit: số hồ sơ tối đa mỗi trang hàng chờ.
const QueueMaxLimit = 500

// Queue: hồ sơ chờ duyệt theo q + tổng số hồ sơ đang chờ (để web hiện đúng số và tải tiếp).
func (s *houseService) Queue(ctx context.Context, q QueueQuery) ([]model.House, int, error) {
	f := repository.HouseFilter{Statuses: []string{model.StatusPending}}
	total, err := s.houses.Count(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	limit, offset := q.PageLimit(), 0
	if q.Paged {
		offset, f.Asc = max(q.Offset, 0), q.Asc
		if q.AfterAt != nil {
			offset, f.AfterAt, f.AfterID = 0, q.AfterAt, q.AfterID
		}
	}
	rows, err := s.houses.List(ctx, f, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	if !q.Paged {
		slices.Reverse(rows) // hồ sơ gửi trước duyệt trước
	}
	return rows, total, statsWith(ctx, s.photos, rows, queueThumbs)
}

// pickThumbs: n ảnh cho hàng chờ (slide 26): ảnh biển báo (ảnh đã che SĐT, như thứ tự "sign_first") đứng đầu, còn lại
// theo độ hợp làm ảnh đại diện. sign: ảnh đầu là ảnh biển báo.
func pickThumbs(ps []model.Photo, n int) (ids []int64, sign bool) {
	idx := make([]int, len(ps))
	for i := range idx {
		idx[i] = i
	}
	slices.SortStableFunc(idx, func(a, b int) int {
		if sa, sb := ps[a].Masked > 0, ps[b].Masked > 0; sa != sb {
			if sa {
				return -1
			}
			return 1
		}
		return ps[b].CoverRank() - ps[a].CoverRank()
	})
	for _, i := range idx[:min(n, len(idx))] {
		ids = append(ids, ps[i].ID)
	}
	return ids, ps[idx[0]].Masked > 0
}

func (s *houseService) ApproveMany(ctx context.Context, by *model.User, ids []int64) (string, int, error) {
	if len(ids) == 0 {
		return "Chưa chọn hồ sơ nào đang chờ duyệt.", 0, nil
	}
	ok, err := s.houses.ApproveMany(ctx, ids)
	if err != nil {
		return "", 0, err
	}
	for _, id := range ok {
		s.note(ctx, by, ActApprove, id, "duyệt nhiều hồ sơ một lúc")
	}
	if len(ok) == 0 {
		return "Chưa chọn hồ sơ nào đang chờ duyệt.", 0, nil
	}
	return fmt.Sprintf("Đã duyệt %d hồ sơ.", len(ok)), len(ok), nil
}

func (s *houseService) Review(ctx context.Context, by *model.User, id int64, action, reason string, desc bool, seen string) (*ReviewResult, error) {
	h, err := s.load(ctx, by, id)
	if err != nil {
		return nil, err
	}
	to, act, done := "", "", ""
	switch action {
	case "duyet":
		to, act, done = model.StatusApproved, ActApprove, "Đã duyệt"
	case "tra_lai":
		to, act, done = model.StatusReturned, ActReturn, "Đã trả lại"
	case "tu_choi":
		to, act, done = model.StatusRejected, ActReject, "Đã từ chối"
	default:
		return nil, fail(ErrInvalidInput, "Thao tác không hợp lệ.")
	}
	reason = truncate(reason, MaxReasonLen)
	if to != model.StatusApproved && reason == "" {
		return nil, fail(ErrInvalidInput, "Trả lại hoặc từ chối cần ghi lý do để CTV biết.")
	}
	if to == model.StatusApproved {
		reason = ""
		if strings.HasPrefix(h.Dup, LooseLabel) { // slide Mai 19/12/2026 mục 3
			return nil, fail(ErrConflict, "Hồ sơ đang Chờ phân loại: điền địa chỉ và nhà thầu rồi mới duyệt được.")
		}
	}
	// CTV còn trong 1 giờ sửa ảnh: bộ ảnh lúc bấm phải đúng bộ admin đã xem (so sau khi khoá hồ sơ)
	changed, err := s.houses.Review(ctx, id, []string{model.StatusPending}, to, reason, strings.TrimSpace(seen))
	if errors.Is(err, repository.ErrChanged) {
		return nil, fail(ErrConflict, "Ảnh của hồ sơ vừa thay đổi, tải lại để xem trước khi duyệt.")
	}
	if err != nil {
		return nil, err
	}
	if !changed {
		return nil, fail(ErrConflict, "Hồ sơ không ở trạng thái chờ duyệt.")
	}
	s.note(ctx, by, act, id, reason)
	if to == model.StatusApproved && strings.TrimSpace(h.CTVBank) == "" && s.remindBank != nil {
		s.bg.Add(1)
		go func(ctx context.Context) {
			defer s.bg.Done()
			s.remindBank(ctx, by, h.CTVID)
		}(context.WithoutCancel(ctx))
	}
	next, left, err := s.houses.NextPending(ctx, id, desc)
	if err != nil {
		return nil, err
	}
	msg := fmt.Sprintf("%s hồ sơ #%d. ", done, id)
	if left > 0 {
		msg += fmt.Sprintf("Còn %d hồ sơ chờ duyệt.", left)
	} else {
		msg += "Đã xử lý hết hồ sơ chờ duyệt."
	}
	return &ReviewResult{Message: msg, NextID: next, Left: left}, nil
}

func (s *houseService) Undo(ctx context.Context, by *model.User, id int64) (string, error) {
	h, err := s.load(ctx, by, id)
	if err != nil {
		return "", err
	}
	if h.Status == model.StatusReturned {
		return s.undoReturned(ctx, by, h)
	}
	changed, err := s.houses.SetStatus(ctx, id, []string{model.StatusApproved, model.StatusRejected},
		model.StatusPending, "")
	if err != nil {
		return "", err
	}
	if !changed {
		return "", fail(ErrConflict, "Chỉ hoàn tác được hồ sơ đã duyệt, trả lại hoặc từ chối mà chưa thanh toán.")
	}
	s.note(ctx, by, ActUndo, id, "trước đó: "+model.Statuses[h.Status].Label)
	return fmt.Sprintf("Hồ sơ #%d đã về lại chờ duyệt.", id), nil
}

// undoReturned: hoàn tác "Trả lại". Trong lúc đó CTV có thể đã thêm / xoá ảnh, video: tiền và toạ độ tính lại theo bộ
// hiện tại (giá và tuổi ảnh theo lần gửi trước), trừ tiền admin đã sửa tay.
func (s *houseService) undoReturned(ctx context.Context, by *model.User, h *model.House) (string, error) {
	if h.AIState == model.AIReading {
		return "", fail(ErrConflict, "AI đang đọc ảnh CTV vừa thêm, đợi vài giây rồi hoàn tác.")
	}
	ps, err := s.photos.ListByHouse(ctx, h.ID)
	if err != nil {
		return "", err
	}
	if len(ps) == 0 {
		return "", fail(ErrConflict, "CTV đã xoá hết ảnh của hồ sơ này, không đưa về chờ duyệt được. Đợi CTV chụp lại rồi gửi.")
	}
	vs, err := s.photos.Videos(ctx, h.ID)
	if err != nil {
		return "", err
	}
	pend := *h
	pend.Status = model.StatusPending
	st, err := s.priceSettings(ctx, &pend)
	if err != nil {
		return "", err
	}
	amount := st.AmountFor(fillFor(&pend, ps, s.now()), h.EffScope())
	money := ""
	if amount != h.Amount {
		hand, err := s.handPriced(ctx, h.ID)
		if err != nil {
			return "", err
		}
		if hand {
			money, amount = fmt.Sprintf(", tiền đang sửa tay %s, giữ nguyên", Money(h.Amount)), h.Amount
		} else {
			money = fmt.Sprintf(", tiền %s → %s", Money(h.Amount), Money(amount))
		}
	}
	lat, lng := firstGPS(ps)
	if lat == nil {
		lat, lng = h.Lat, h.Lng
	}
	// sentAt nil: admin hoàn tác không mở lại 1 giờ sửa ảnh cho CTV, giữ mốc tuổi ảnh của lần CTV gửi trước
	if err := s.houses.SubmitDraft(ctx, h.ID, amount, lat, lng, h.Dup, false, repository.SigOf(ps, vs), nil); err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound), errors.Is(err, repository.ErrNotEditable), errors.Is(err, repository.ErrChanged):
			return "", fail(ErrConflict, "Hồ sơ vừa thay đổi, tải lại trang nhé.")
		}
		return "", err
	}
	s.assignProvince(ctx, h.ID)
	s.note(ctx, by, ActUndo, h.ID, "trước đó: "+model.Statuses[h.Status].Label+money)
	return fmt.Sprintf("Hồ sơ #%d đã về lại chờ duyệt%s.", h.ID, money), nil
}

// firstGPS: toạ độ ảnh đạt đầu tiên có GPS (Problems đã điền); nil: không có.
func firstGPS(ps []model.Photo) (lat, lng *float64) {
	for _, p := range ps {
		if len(p.Problems) == 0 && p.Lat != nil && p.Lng != nil {
			return p.Lat, p.Lng
		}
	}
	return nil, nil
}

func (s *houseService) EditInfo(ctx context.Context, by *model.User, id int64, f model.HouseFields) (string, error) {
	h, err := s.load(ctx, by, id)
	if err != nil {
		return "", err
	}
	if h.Status == model.StatusPaid {
		return "", fail(ErrForbidden, "Chỉ sửa được thông tin khi hồ sơ chưa thanh toán.")
	}
	if err := checkKind(f); err != nil {
		return "", err
	}
	if isMasked(f) {
		return "", fail(ErrInvalidInput, "Chưa lưu: tên / SĐT nhà thầu đang bị che. Tắt \"Ẩn thông tin\" rồi sửa lại.")
	}
	nf := CleanFields(f)
	if nf.ContractorPhone != "" && nf.ContractorPhone != h.ContractorPhone && !ValidPhone(nf.ContractorPhone) {
		return "", fail(ErrInvalidInput, "Chưa lưu: SĐT nhà thầu không hợp lệ (vd 0901234567).")
	}
	// ô không gửi lên giữ giá trị đang lưu (web chỉ gửi ô đã đổi, UpdateFields cũng giữ nguyên)
	after := *h
	if nf.Has("address") {
		after.Address = nf.Address
	}
	if nf.Has("floors") {
		after.Floors = nf.Floors
	}
	if nf.Has("stage") {
		after.Stage = nf.Stage
	}
	if nf.Has("contractor_name") {
		after.ContractorName = nf.ContractorName
	}
	if nf.Has("contractor_phone") {
		after.ContractorPhone = nf.ContractorPhone
	}
	if nf.Kind != nil {
		after.Kind = *nf.Kind
	}
	changed := []string{}
	for _, fl := range model.Fields {
		if h.Value(fl.Key) != after.Value(fl.Key) {
			changed = append(changed, fl.Label)
		}
	}
	if len(changed) == 0 {
		return "Không có gì thay đổi.", nil
	}
	if err := s.houses.UpdateFields(ctx, id, nf); err != nil {
		return "", err
	}
	s.note(ctx, by, ActEdit, id, strings.Join(changed, ", "))
	more := ""
	if h.Source == "inbox" && nf.Has("address") && nf.Address != "" && nf.Address != h.Address {
		more = s.locateInbox(ctx, by, h, nf.Address)
	}
	s.clearLoose(ctx, h, &after)
	s.assignProvince(ctx, id)
	return "Đã sửa: " + strings.Join(changed, ", ") + "." + more, nil
}

// SetAmount: admin / kiểm duyệt sửa tay tiền hồ sơ chờ duyệt hoặc đã duyệt, chưa thanh toán (chờ duyệt: góp ý 18/12/2026,
// vd hồ sơ thiếu ảnh đạt đang 0đ). Duyệt không tính lại tiền; AI đọc lại, thêm / xoá ảnh giữ tiền sửa tay (handPriced).
func (s *houseService) SetAmount(ctx context.Context, by *model.User, id int64, amount int64, reason string) (string, error) {
	h, err := s.load(ctx, by, id)
	if err != nil {
		return "", err
	}
	if h.Status != model.StatusPending && h.Status != model.StatusApproved {
		return "", fail(ErrForbidden, "Chỉ sửa được số tiền của hồ sơ đang chờ duyệt hoặc đã duyệt, chưa thanh toán.")
	}
	reason = truncate(reason, 300)
	if amount < 0 || amount > 10_000_000 || reason == "" {
		return "", fail(ErrInvalidInput, "Chưa sửa: nhập số tiền (0 đến 10.000.000đ) và lý do.")
	}
	if set, err := s.houses.RepriceIf(ctx, id, h.Amount, amount); err != nil {
		return "", err
	} else if !set {
		return "", fail(ErrConflict, "Hồ sơ vừa đổi trạng thái hoặc số tiền, tải lại trang nhé.")
	}
	s.note(ctx, by, ActAmount, id, fmt.Sprintf("%s → %s: %s", Money(h.Amount), Money(amount), reason))
	return fmt.Sprintf("Hồ sơ #%d giờ là %s.", id, Money(amount)), nil
}

// SetScope: admin chọn loại chụp (chỉ ngoài / trong + ngoài) khi duyệt; tiền hồ sơ tính lại theo số ảnh đạt.
func (s *houseService) SetScope(ctx context.Context, by *model.User, id int64, scope string) (string, error) {
	h, err := s.load(ctx, by, id)
	if err != nil {
		return "", err
	}
	if scope != model.ScopeOut && scope != model.ScopeBoth {
		return "", fail(ErrInvalidInput, "Loại chụp không hợp lệ.")
	}
	if h.Status != model.StatusPending && h.Status != model.StatusApproved {
		return "", fail(ErrForbidden, "Chỉ đổi được loại chụp của hồ sơ đang chờ duyệt hoặc đã duyệt, chưa thanh toán.")
	}
	ps, err := s.photos.ListByHouse(ctx, id)
	if err != nil {
		return "", err
	}
	st, err := s.priceSettings(ctx, h) // giá lúc gửi duyệt
	if err != nil {
		return "", err
	}
	amount, err := s.priceOf(ctx, st, id, fillFor(h, ps, s.now()), scope)
	if err != nil {
		return "", err
	}
	if err := s.houses.SetScope(ctx, id, scope, amount); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", fail(ErrConflict, "Hồ sơ vừa đổi trạng thái, tải lại trang nhé.")
		}
		return "", err
	}
	label := map[string]string{model.ScopeOut: "Chỉ chụp ngoài", model.ScopeBoth: "Chụp trong + ngoài"}[scope]
	s.note(ctx, by, ActScope, id, fmt.Sprintf("%s, tiền %s → %s", label, Money(h.Amount), Money(amount)))
	return fmt.Sprintf("Hồ sơ #%d: %s, %s.", id, label, Money(amount)), nil
}

// RotatePhoto: admin xoay ảnh chụp ngang/ngược (deg 90, -90, 180 cộng dồn). Chỉ lưu góc, ảnh trả ra được xoay khi
// đọc; file gốc, mã ảnh, vùng che SĐT giữ nguyên. Hồ sơ ở trạng thái nào cũng xoay được.
func (s *houseService) RotatePhoto(ctx context.Context, by *model.User, id, pid int64, deg int) (string, error) {
	if deg != 90 && deg != -90 && deg != 180 {
		return "", fail(ErrInvalidInput, "Góc xoay không hợp lệ.")
	}
	if _, err := s.load(ctx, by, id); err != nil {
		return "", err
	}
	p, err := s.photos.Get(ctx, pid)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && p.HouseID != id) {
		return "", fail(ErrNotFound, "Không tìm thấy ảnh, có thể đã bị xoá. Tải lại trang nhé.")
	}
	if err != nil {
		return "", err
	}
	n := ((p.Rotate+deg)%360 + 360) % 360
	if err := s.photos.SetRotate(ctx, id, pid, n); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", fail(ErrNotFound, "Không tìm thấy ảnh, có thể đã bị xoá. Tải lại trang nhé.")
		}
		return "", err
	}
	s.note(ctx, by, ActRotatePhoto, id, fmt.Sprintf("Xoay ảnh (mã ảnh %d) %d°", pid, n))
	return "Đã xoay ảnh.", nil
}

// RemovePhoto: admin xoá 1 ảnh không đạt tiêu chuẩn (mờ, không phải công trình, lộ thông tin...) khỏi hồ sơ, ở mọi
// trạng thái (góp ý 03/12/2026). Bắt buộc ghi lý do; ghi lịch sử hồ sơ (CTV thấy).
// Tiền: hồ sơ chờ duyệt / đã duyệt (chưa chi) tính lại theo số ảnh đạt còn lại, TRỪ KHI tiền đang khác tiền tự tính
// từ bộ ảnh cũ (admin đã sửa tay) thì giữ nguyên. Hồ sơ đã chi giữ nguyên tiền. Nháp / trả lại: tiền tính lúc gửi duyệt.
// File ảnh vẫn giữ trên đĩa; ảnh đó không nộp lại được (savePhoto kiểm photo_removed).
func (s *houseService) RemovePhoto(ctx context.Context, by *model.User, id, pid int64, reason string) (string, error) {
	reason = truncate(strings.TrimSpace(reason), MaxReasonLen)
	if reason == "" {
		return "", fail(ErrInvalidInput, "Ghi lý do xoá ảnh (CTV sẽ thấy lý do này).")
	}
	h, err := s.load(ctx, by, id)
	if err != nil {
		return "", err
	}
	// giá lúc gửi duyệt: cả tiền tự tính từ bộ ảnh cũ (so với tiền đang lưu để biết có sửa tay không) lẫn tiền mới
	st, err := s.priceSettings(ctx, h)
	if err != nil {
		return "", err
	}
	kept := ""
	price := func(status string, amount int64, before, rest []model.Photo) (int64, bool, error) {
		if status != model.StatusPending && status != model.StatusApproved {
			if status == model.StatusPaid {
				kept = "hồ sơ đã thanh toán, giữ nguyên tiền"
			}
			return amount, false, nil
		}
		old, err := s.priceOf(ctx, st, id, fillFor(h, before, s.now()), h.EffScope())
		if err != nil {
			return 0, false, err
		}
		if old != amount {
			kept = "tiền đang sửa tay, giữ nguyên"
			return amount, false, nil
		}
		n, err := s.priceOf(ctx, st, id, fillFor(h, rest, s.now()), h.EffScope())
		return n, err == nil, err
	}
	res, err := s.photos.AdminRemove(ctx, id, pid, by.ID, reason, price)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return "", fail(ErrNotFound, "Không tìm thấy ảnh, có thể đã bị xoá. Tải lại trang nhé.")
	case errors.Is(err, repository.ErrLastPhoto):
		return "", fail(ErrInvalidInput, "Hồ sơ chỉ còn 1 ảnh, không xoá được. Muốn bỏ cả hồ sơ thì bấm \"Từ chối\".")
	case err != nil:
		return "", err
	}
	money := ""
	switch {
	case res.NewAmount != res.OldAmount:
		money = fmt.Sprintf(", tiền %s → %s", Money(res.OldAmount), Money(res.NewAmount))
	case kept != "":
		money = ", " + kept
	}
	s.note(ctx, by, ActRemovePhoto, id, truncate(fmt.Sprintf("Xoá 1 ảnh (mã ảnh %d): %s. Còn %d ảnh%s", pid, reason, res.Left, money), 500))
	return fmt.Sprintf("Đã xoá ảnh khỏi hồ sơ #%d, còn %d ảnh%s.", id, res.Left, money), nil
}

// AdminAddPhotos: admin thêm ảnh vào hồ sơ ở mọi trạng thái (góp ý 04/12/2026: có xoá thì phải có thêm, vd CTV gửi
// ảnh bổ sung qua Zalo, hay thêm lại ảnh xoá nhầm). Vẫn kiểm trùng ảnh như CTV nộp, tối đa model.MaxPhotos ảnh.
// Tiền: như RemovePhoto, hồ sơ chờ duyệt / đã duyệt tính lại theo số ảnh hợp lệ, trừ khi tiền đang sửa tay; đã chi giữ nguyên.
// Ghi lịch sử hồ sơ (CTV thấy), AI đọc ảnh mới như lúc CTV nộp.
func (s *houseService) AdminAddPhotos(ctx context.Context, by *model.User, id int64, files []Upload, meta string) (*UploadResult, error) {
	if len(files) == 0 {
		return nil, fail(ErrInvalidInput, "Chưa chọn ảnh nào.")
	}
	h, err := s.load(ctx, by, id)
	if err != nil {
		return nil, err
	}
	st, err := s.priceSettings(ctx, h) // giá lúc gửi duyệt
	if err != nil {
		return nil, err
	}
	auto := func() (int64, int, error) {
		ps, err := s.photos.ListByHouse(ctx, id)
		if err != nil {
			return 0, 0, err
		}
		a, err := s.priceOf(ctx, st, id, fillFor(h, ps, s.now()), h.EffScope())
		return a, len(ps), err
	}
	old, _, err := auto()
	if err != nil {
		return nil, err
	}
	before, err := s.photoIDs(ctx, id)
	if err != nil {
		return nil, err
	}
	ok, msgs, err := s.takeFiles(ctx, id, files, ParseMetas(meta), saveAdmin)
	if err != nil {
		return nil, err
	}
	if ok == 0 {
		return &UploadResult{Message: s.uploadedMessage(0), Messages: msgs, HouseID: ptr(id)}, nil
	}
	now, n, err := auto()
	if err != nil {
		return nil, err
	}
	money := ""
	switch {
	case h.Status != model.StatusPending && h.Status != model.StatusApproved:
		if h.Status == model.StatusPaid {
			money = ", hồ sơ đã thanh toán, giữ nguyên tiền"
		}
	case h.Amount != old:
		money = ", tiền đang sửa tay, giữ nguyên"
	case now != old:
		set, err := s.houses.RepriceIf(ctx, id, old, now)
		if err != nil {
			return nil, err
		}
		if set {
			money = fmt.Sprintf(", tiền %s → %s", Money(old), Money(now))
		}
	}
	s.note(ctx, by, ActAdminAdd, id, truncate(fmt.Sprintf("Thêm %d ảnh, có %d ảnh%s", ok, n, money), 500))
	s.startAIAdded(ctx, h, before)
	return &UploadResult{Message: fmt.Sprintf("Đã thêm %d ảnh vào hồ sơ #%d, có %d ảnh%s.", ok, id, n, money), Messages: msgs,
		HouseID: ptr(id), Added: ok}, nil
}

// SplitInput: ảnh / video của công trình khác bị gộp vào hồ sơ, và địa chỉ công trình đó.
type SplitInput struct {
	Photos  []int64 `json:"photos"`
	Videos  []int64 `json:"videos"`
	Address string  `json:"address"`
}

type SplitResult struct {
	Message string `json:"message"`
	NewID   int64  `json:"new_id"`
}

// Split: admin tách ảnh / video của công trình khác (chatbot Messenger gắn nhầm vào cùng hồ sơ) ra 1 hồ sơ mới
// cùng CTV, chờ duyệt. Tính lại tiền cả 2 hồ sơ, ghi lịch sử cả 2.
func (s *houseService) Split(ctx context.Context, by *model.User, id int64, in SplitInput) (*SplitResult, error) {
	h, err := s.load(ctx, by, id)
	if err != nil {
		return nil, err
	}
	if h.Status != model.StatusPending {
		return nil, fail(ErrForbidden, "Chỉ tách được hồ sơ đang chờ duyệt.")
	}
	addr := strings.TrimSpace(in.Address)
	if addr == "" {
		return nil, fail(ErrInvalidInput, "Nhập địa chỉ công trình tách ra.")
	}
	if len(in.Photos) == 0 {
		return nil, fail(ErrInvalidInput, "Chọn ảnh của công trình cần tách.")
	}
	ps, err := s.photos.ListByHouse(ctx, id)
	if err != nil {
		return nil, err
	}
	all, pick := ps, map[int64]bool{}
	for _, p := range in.Photos {
		pick[p] = true
	}
	n := 0
	for _, p := range ps {
		if pick[p.ID] {
			n++
		}
	}
	if n == 0 {
		return nil, fail(ErrInvalidInput, "Ảnh đã chọn không thuộc hồ sơ này, tải lại trang nhé.")
	}
	if n == len(ps) {
		return nil, fail(ErrInvalidInput, "Không tách hết ảnh: hồ sơ cũ phải còn ít nhất 1 ảnh (sửa địa chỉ nếu cả hồ sơ là công trình khác).")
	}
	vids := in.Videos
	if vids == nil {
		vids = []int64{}
	}
	nid, np, nv, err := s.houses.Split(ctx, id, in.Photos, vids, truncate(addr, 500))
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fail(ErrConflict, "Hồ sơ vừa đổi trạng thái, tải lại trang nhé.")
	}
	if err != nil {
		return nil, err
	}
	// cả 2 hồ sơ tính theo giá lúc gửi duyệt hồ sơ gốc (hồ sơ mới nhận lại bảng giá đó)
	st, err := s.priceSettings(ctx, h)
	if err != nil {
		return nil, err
	}
	if err := s.houses.SetPrices(ctx, nid, st.Prices()); err != nil {
		return nil, err
	}
	amounts := map[int64]int64{}
	for _, hid := range []int64{id, nid} {
		ps, err := s.photos.ListByHouse(ctx, hid)
		if err != nil {
			return nil, err
		}
		x, err := s.houses.Get(ctx, hid)
		if err != nil {
			return nil, err
		}
		a, err := s.priceOf(ctx, st, hid, fillFor(x, ps, s.now()), x.EffScope())
		if err != nil {
			return nil, err
		}
		if set, err := s.houses.RepriceIf(ctx, hid, x.Amount, a); err != nil {
			return nil, err
		} else if !set { // vừa bị đổi trạng thái / tiền: không đè
			a = x.Amount
		}
		amounts[hid] = a
		if hid == id {
			if err := s.relocateSplit(ctx, h, all, pick, ps); err != nil {
				return nil, err
			}
		}
	}
	s.assignProvince(ctx, nid)
	what := fmt.Sprintf("%d ảnh", np)
	if nv > 0 {
		what += fmt.Sprintf(", %d video", nv)
	}
	s.note(ctx, by, ActSplit, id, fmt.Sprintf("Tách %s sang hồ sơ %s (%s); tiền %s → %s", what, hsID(nid), addr, Money(h.Amount), Money(amounts[id])))
	s.note(ctx, by, ActSplit, nid, fmt.Sprintf("Tách từ hồ sơ %s: %s, %s", hsID(id), what, Money(amounts[nid])))
	return &SplitResult{NewID: nid, Message: fmt.Sprintf("Đã tách %s sang hồ sơ mới #%d (%s). #%d còn %s, #%d: %s.",
		what, nid, addr, id, Money(amounts[id]), nid, Money(amounts[nid]))}, nil
}

// relocateSplit: hồ sơ gốc đang lấy toạ độ của ảnh vừa tách đi thì lấy lại từ ảnh còn lại (rest, đã điền Problems); không
// ảnh nào có GPS: bỏ trống để bản đồ tra theo địa chỉ. Toạ độ của ảnh còn lại hoặc tra từ địa chỉ: giữ nguyên.
func (s *houseService) relocateSplit(ctx context.Context, h *model.House, all []model.Photo, moved map[int64]bool, rest []model.Photo) error {
	if h.Lat == nil || h.Lng == nil {
		return nil
	}
	here := func(p model.Photo) bool { return p.Lat != nil && p.Lng != nil && *p.Lat == *h.Lat && *p.Lng == *h.Lng }
	if slices.ContainsFunc(rest, here) || !slices.ContainsFunc(all, func(p model.Photo) bool { return moved[p.ID] && here(p) }) {
		return nil
	}
	lat, lng := firstGPS(rest)
	if err := s.houses.SetLatLng(ctx, h.ID, lat, lng); err != nil {
		return err
	}
	s.assignProvince(ctx, h.ID)
	return nil
}

// dayRange: "YYYY-MM-DD" -> [đầu ngày, đầu ngày hôm sau) theo giờ Việt Nam.
func dayStart(s string) *time.Time {
	if !ValidDay(s) {
		return nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, VN)
	if err != nil {
		return nil
	}
	return &t
}

// DayRange: khoảng ngày [from, to] theo giờ Việt Nam -> [đầu ngày from, đầu ngày sau to). Ngày sai / trống: nil (không giới hạn).
func DayRange(from, to string) (a, b *time.Time) {
	if t := dayStart(to); t != nil {
		b = ptr(t.AddDate(0, 0, 1))
	}
	return dayStart(from), b
}

func (s *houseService) Overview(ctx context.Context, u *model.User, q OverviewQuery) (*Overview, error) {
	if _, ok := model.Statuses[q.Status]; !ok {
		q.Status = ""
	}
	q.Q = strings.TrimSpace(q.Q)
	q.Page = max(1, q.Page)
	if province.ByCode(q.Province) == nil {
		q.Province = ""
	}
	f := repository.HouseFilter{Q: q.Q, CTVID: q.CTV, Province: q.Province}
	switch {
	case !q.Appraised:
	case isAppraiser(u) && q.Unscored:
		f.UnscoredBy = u.ID
	case isAppraiser(u):
		f.AppraisedBy = u.ID
	case u != nil && u.Role == model.RoleAdmin && q.Unscored:
		f.Unscored = true
	case u != nil && u.Role == model.RoleAdmin:
		f.Appraised = true
	default:
		q.Appraised = false
	}
	q.Unscored = q.Unscored && q.Appraised
	if t := dayStart(q.From); t != nil {
		f.From = t
	} else {
		q.From = ""
	}
	if t := dayStart(q.To); t != nil {
		f.To = ptr(t.AddDate(0, 0, 1))
	} else {
		q.To = ""
	}
	res := &Overview{Filter: q, Page: q.Page}
	var err error
	// Ô số liệu và chip theo cùng bộ lọc (tỉnh / ngày / tìm / CTV, bỏ lọc trạng thái): lọc xong số trên ô khớp số trên chip.
	if res.Chips, err = s.houses.CountByStatus(ctx, f); err != nil {
		return nil, err
	}
	res.Counts = res.Chips
	if res.Amounts, err = s.houses.AmountByStatusIn(ctx, f); err != nil {
		return nil, err
	}
	if isAppraiser(u) { // chỉ 4 trạng thái được thấy, cả trên chip
		for k := range res.Chips {
			if !slices.Contains(appraiserStatuses, k) {
				delete(res.Chips, k)
			}
		}
		f.Statuses = appraiserStatuses
		if !slices.Contains(appraiserStatuses, q.Status) {
			q.Status, res.Filter.Status = "", ""
		}
	}
	if q.Status != "" {
		f.Statuses = []string{q.Status}
	}
	if res.Found, err = s.houses.Count(ctx, f); err != nil {
		return nil, err
	}
	res.Pages = pages(res.Found)
	if res.Rows, err = s.houses.List(ctx, f, PageSize, (q.Page-1)*PageSize); err != nil {
		return nil, err
	}
	if err := withStats(ctx, s.photos, res.Rows); err != nil {
		return nil, err
	}
	if err := s.markVIP(ctx, res.Rows); err != nil {
		return nil, err
	}
	if res.CTVTotal, err = s.users.CountCTVs(ctx); err != nil {
		return nil, err
	}
	// Chờ thanh toán (toàn hệ thống, không theo bộ lọc): cùng cách tính với /batches và /accounting (payQueue)
	if res.Owed, err = owedNow(ctx, s.payments, s.settings); err != nil {
		return nil, err
	}
	res.ReadyCTVs = res.Owed.ReadyCTVs
	if q.CTV > 0 {
		if c, err := s.users.GetByID(ctx, q.CTV); err == nil {
			res.CTVName = c.Name
		}
	}
	if isAppraiser(u) {
		appraiserOverview(res)
	}
	if isAccountant(u) {
		accountantOverview(res)
	}
	return res, nil
}

// ---------- Google Drive ----------

// RunDriveSync: đẩy hồ sơ chờ lên Google Drive (chạy nền, có bắt panic).
func (s *houseService) RunDriveSync() {
	safe.Run("đồng bộ Google Drive", s.runDriveSync)
}

func (s *houseService) runDriveSync() {
	if s.drive == nil {
		return
	}
	s.bg.Add(1)
	defer s.bg.Done()
	s.driveMu.Lock() // 1 lượt đồng bộ một lúc
	defer s.driveMu.Unlock()
	ctx := context.Background()
	hs, err := s.houses.DriveQueue(ctx)
	if err != nil {
		log.Printf("Google Drive: %v", err)
		return
	}
	for _, h := range hs {
		fid, err := s.drivePut(ctx, &h)
		if err != nil { // mạng, token hết hạn, thiếu quyền thư mục: ghi log, để lần sau
			log.Printf("Chưa lưu được hồ sơ #%d lên Google Drive: %v", h.ID, err)
			continue
		}
		if err := s.houses.SetDrive(ctx, h.ID, fid); err != nil {
			log.Printf("Google Drive hồ sơ #%d: %v", h.ID, err)
		}
	}
}

func (s *houseService) drivePut(ctx context.Context, h *model.House) (string, error) {
	ps, err := s.photos.ListByHouse(ctx, h.ID)
	if err != nil {
		return "", err
	}
	fillFor(h, ps, s.now())
	var b strings.Builder
	fmt.Fprintf(&b, "Hồ sơ #%d: %s/houses/%d\n", h.ID, s.public, h.ID)
	fmt.Fprintf(&b, "Gửi duyệt: %s\n", s.now().In(VN).Format("15:04 02/01/2006"))
	// không ghi SĐT (nhà thầu, CTV): thư mục Drive có thể chia sẻ ra ngoài; ảnh trên Drive cũng đã che SĐT
	fmt.Fprintf(&b, "CTV: %s\n", h.CTVName)
	for _, f := range model.Fields {
		if f.Key == "contractor_phone" {
			continue
		}
		if f.Key == model.KindField {
			fmt.Fprintf(&b, "%s: %s\n", capFirst(f.Label), model.KindLabel(h.Kind))
			continue
		}
		fmt.Fprintf(&b, "%s: %s\n", capFirst(f.Label), h.Value(f.Key))
	}
	fmt.Fprintf(&b, "Số tiền dự kiến: %s\n\nẢnh:\n", Money(h.Amount))
	for i, p := range ps {
		why := "hợp lệ"
		if len(p.Problems) > 0 {
			why = strings.Join(p.Problems, "; ")
		}
		fmt.Fprintf(&b, "%02d: %s\n", i+1, why)
	}
	files := []gdrive.File{{Name: "thong-tin.txt", Mime: "text/plain; charset=utf-8", Data: []byte(b.String())}}
	for i, p := range ps {
		// ảnh có SĐT: đẩy bản đã che (thư mục Drive chia sẻ ra ngoài)
		boxes, err := s.phoneMask(ctx, &p, h.ContractorPhone)
		if err != nil {
			return "", fmt.Errorf("che SĐT ảnh #%d: %w", p.ID, err)
		}
		if len(boxes) > 0 {
			data, err := s.files.ReadMasked(p.SHA256, "", boxes)
			if err != nil {
				return "", err
			}
			files = append(files, gdrive.File{Name: fmt.Sprintf("%02d.jpg", i+1), Mime: "image/jpeg", Data: data})
			continue
		}
		data, err := s.files.ReadPhoto(p.SHA256, false)
		if err != nil {
			return "", err
		}
		files = append(files, gdrive.File{Name: fmt.Sprintf("%02d.%s", i+1, imaging.ExtOf(p.Mime)), Mime: p.Mime, Data: data})
	}
	return s.drive.PutHouse(ctx, h.ID, fmt.Sprintf("HS%05d - %s - %s", h.ID, h.CTVName, h.Address), files)
}
