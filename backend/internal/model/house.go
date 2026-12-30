package model

import (
	"encoding/json"
	"time"
)

// Trạng thái hồ sơ.
const (
	StatusDraft    = "nhap"      // CTV đang soạn
	StatusReturned = "tra_lai"   // admin trả lại, CTV sửa
	StatusPending  = "cho_duyet" // chờ admin duyệt
	StatusRejected = "tu_choi"
	StatusApproved = "da_duyet" // chờ kế toán thanh toán
	StatusPaid     = "da_chi"
)

// StatusOrder: thứ tự hiển thị.
var StatusOrder = []string{StatusDraft, StatusReturned, StatusPending, StatusRejected, StatusApproved, StatusPaid}

// StatusInfo: nhãn nội bộ, nhãn cho CTV, tông màu (draft|warn|wait|bad|ok|done).
type StatusInfo struct {
	Label    string `json:"label"`
	CTVLabel string `json:"ctv_label"`
	Tone     string `json:"tone"`
}

var Statuses = map[string]StatusInfo{
	StatusDraft:    {"Đang soạn", "Chưa gửi", "draft"},
	StatusReturned: {"Trả lại, chờ CTV sửa", "Cần sửa lại", "warn"},
	StatusPending:  {"Chờ duyệt", "Đang chờ duyệt", "wait"},
	StatusRejected: {"Từ chối", "Bị từ chối", "bad"},
	StatusApproved: {"Chờ thanh toán", "Đã duyệt", "ok"},
	StatusPaid:     {"Đã thanh toán", "Đã nhận tiền", "done"},
}

// CTV sửa được hồ sơ ở các trạng thái này.
func Editable(status string) bool { return status == StatusDraft || status == StatusReturned }

// EditAfterSubmit: sau khi gửi duyệt từ app, CTV còn thêm / xoá ảnh, video trong chừng này thời gian (hồ sơ vẫn chờ
// duyệt; admin xử lý trước thì hết sớm). Góp ý 15/12/2026: "bấm gửi xong cho sửa ảnh, sau 1 tiếng mới khoá".
const EditAfterSubmit = time.Hour

// MediaEditUntil: hạn CTV còn thêm / xoá ảnh, video của hồ sơ đã gửi (chờ duyệt, sentAt = lúc gửi gần nhất từ app),
// nil nếu không có cửa sổ sửa. Không so với giờ hiện tại: xem MediaEditable.
func MediaEditUntil(status string, sentAt *time.Time) *time.Time {
	if status != StatusPending || sentAt == nil {
		return nil
	}
	t := sentAt.Add(EditAfterSubmit)
	return &t
}

// MediaEditable: CTV thêm / xoá ảnh, video được lúc now: hồ sơ đang soạn / bị trả lại, hoặc vừa gửi còn trong hạn.
func MediaEditable(status string, sentAt *time.Time, now time.Time) bool {
	if Editable(status) {
		return true
	}
	until := MediaEditUntil(status, sentAt)
	return until != nil && now.Before(*until)
}

// AI đọc ảnh.
const (
	AIReading = "dang_doc"
	AIDone    = "xong"
	AIFailed  = "loi"
)

// Giai đoạn thi công (8 bước, theo thứ tự). Đổi danh sách: sửa cả hướng dẫn AI (integration/ai) và stageOf (inbox_sync).
var Stages = []string{"Chuẩn bị mặt bằng", "Ép cọc, đào móng", "Thi công móng", "Xây phần thô", "Xây tường, đổ mái", "Điện nước âm tường", "Hoàn thiện", "Bàn giao"}

// Field: các ô thông tin công trình CTV phải điền.
type Field struct{ Key, Label string }

var Fields = []Field{
	{"address", "địa chỉ công trình"}, {"contractor_name", "tên nhà thầu"}, {"contractor_phone", "SĐT nhà thầu"},
	{"kind", "loại công trình"}, {"floors", "số tầng"}, {"stage", "giai đoạn thi công"},
}

// KindField: ô loại công trình. Chỉ bắt buộc khi CTV gửi từ app đã có ô này (service.KindAware); app cũ, hồ sơ
// Messenger, admin sửa: không chặn.
const KindField = "kind"

// Kind: 1 loại công trình (ô lọc bản đồ, ô chọn trên app). Key lưu ở houses.kind (migration 045), chuỗi rỗng = chưa rõ.
type Kind struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Kinds: các loại công trình (thứ tự hiển thị). Đổi danh sách: web, app đọc từ GET /config (kinds).
var Kinds = []Kind{
	{"nha_pho", "Nhà phố"},
	{"biet_thu", "Biệt thự"},
	{"nha_xuong", "Nhà xưởng, kho"},
	{"can_ho", "Căn hộ dịch vụ, chung cư mini"},
	{"toa_nha", "Văn phòng, toà nhà"},
	{"khac", "Khác"},
}

// ValidKind: khoá có trong Kinds (chuỗi rỗng = chưa rõ: không hợp lệ ở đây, nơi gọi tự cho phép).
func ValidKind(k string) bool {
	return KindLabel(k) != ""
}

// KindLabel: nhãn của khoá, "" nếu không có.
func KindLabel(k string) string {
	for _, x := range Kinds {
		if x.Key == k {
			return x.Label
		}
	}
	return ""
}

// House: 1 hồ sơ (1 căn nhà đang xây). Các trường ctv_* và cover/photos_* được ghép khi đọc.
type House struct {
	ID          int64  `json:"id"`
	CTVID       int64  `json:"ctv_id"`
	CTVName     string `json:"ctv_name"`
	CTVLogin    string `json:"-"`                   // tên đăng nhập (CTV Messenger chưa có SĐT: mã "mess_...")
	CTVInboxTel string `json:"-"`                   // SĐT bên Messenger (thô)
	CTVPhone    string `json:"ctv_phone,omitempty"` // SĐT gọi được, "" nếu chưa có (service điền)
	CTVBank     string `json:"ctv_bank,omitempty"`
	// CTVBankRemindedAt: lần gần nhất nhắc CTV bổ sung tài khoản nhận tiền (slide 22); nil: chưa nhắc.
	CTVBankRemindedAt *time.Time        `json:"ctv_bank_reminded_at,omitempty"`
	Status            string            `json:"status"`
	Address           string            `json:"address"`
	Lat               *float64          `json:"lat"`
	Lng               *float64          `json:"lng"`
	ContractorName    string            `json:"contractor_name"`
	ContractorPhone   string            `json:"contractor_phone"`
	Floors            *int              `json:"floors"`
	Kind              string            `json:"kind"` // loại công trình (Kinds), '' = chưa rõ
	Ward              string            `json:"ward"` // phường / xã mới (tên trong wards.json), '' = chưa tra / không rõ
	Stage             string            `json:"stage"`
	Note              string            `json:"note"`
	Dup               string            `json:"dup"`
	Amount            int64             `json:"amount"`
	AIState           string            `json:"ai_state"`
	AIJSON            []byte            `json:"-"`
	AIDiff            map[string]string `json:"ai_diff,omitempty"` // ô đang lưu khác giá trị AI đọc trên ảnh: khoá → giá trị AI
	BatchID           *int64            `json:"batch_id"`
	Drive             string            `json:"-"`
	CreatedAt         time.Time         `json:"created_at"`
	Source            string            `json:"source"` // app | inbox (Messenger)
	DupOf             *int64            `json:"dup_of"` // hồ sơ trùng công trình (đã chụp trước)
	SubmittedAt       *time.Time        `json:"submitted_at"`
	SentAt            *time.Time        `json:"-"`        // lúc gửi duyệt gần nhất từ app (cửa sổ sửa ảnh, xem MediaEditUntil)
	LastSentAt        *time.Time        `json:"-"`        // lần CTV gửi duyệt gần nhất, không bị xoá khi admin xử lý (migration 047)
	// ByAppraiser: hồ sơ thẩm định viên tự chụp (migration 059): nộp là ghi nhận, 0đ, không AI;
	// AppraisedHouse: hồ sơ CTV cùng công trình được gắn (nil: không tìm thấy)
	ByAppraiser    bool   `json:"by_appraiser"`
	AppraisedHouse *int64 `json:"appraised_house,omitempty"`
	Province          string            `json:"province"` // mã tỉnh mới (34 tỉnh, từ 1/7/2025), vd VN79
	Scope             string            `json:"scope"`    // loại chụp admin chọn: ngoai | trong_ngoai ('' = theo AI / hồ sơ cũ)
	ScopeAI           string            `json:"scope_ai"` // AI gợi ý từ ảnh: ngoai | trong_ngoai ('' = chưa có)
	ProvinceName      string            `json:"province_name"`
	CoverID           *int64            `json:"cover_id"`
	Thumbs            []int64           `json:"thumbs,omitempty"`     // hàng chờ duyệt: tối đa 3 ảnh, ảnh biển báo trước (slide 26)
	ThumbSign         bool              `json:"thumb_sign,omitempty"` // ảnh đầu của Thumbs là ảnh biển báo
	PhotosTotal       int               `json:"photos_total"`
	PhotosValid       int               `json:"photos_valid"`
	VIP               bool              `json:"vip"` // chụp công trình này đầu tiên (không có hồ sơ nào gần đó gửi sớm hơn)
}

// Loại chụp: chỉ bên ngoài công trình / cả bên trong lẫn bên ngoài (tính tiền khác nhau).
const (
	ScopeOut  = "ngoai"
	ScopeBoth = "trong_ngoai"
)

// EffScope: loại chụp đang áp dụng: admin chọn, không thì AI gợi ý.
// Hồ sơ Messenger chưa ai chọn: chỉ chụp ngoài (góp ý 23/11/2026: hồ sơ Messenger không qua AI, trước đây bị tính tiền
// như chụp trong + ngoài). Hồ sơ app cũ chưa có gợi ý (chuỗi rỗng): tính tiền như trước.
func (h *House) EffScope() string {
	if h.Scope != "" {
		return h.Scope
	}
	if h.ScopeAI == "" && h.Source == "inbox" {
		return ScopeOut
	}
	return h.ScopeAI
}

// AgeRef: mốc tính tuổi ảnh của hồ sơ đã gửi: lần CTV gửi duyệt gần nhất (cũng là mốc tính tiền lúc gửi); hồ sơ chưa có
// mốc này (Messenger, dữ liệu trước migration 047) thì lần gửi đầu. nil: chưa gửi.
func (h *House) AgeRef() *time.Time {
	if h.LastSentAt != nil {
		return h.LastSentAt
	}
	return h.SubmittedAt
}

// HouseFields: các ô thông tin công trình (CTV lưu, admin sửa).
type HouseFields struct {
	Address         string `json:"address"`
	Floors          *int   `json:"floors"`
	Stage           string `json:"stage"`
	ContractorName  string `json:"contractor_name"`
	ContractorPhone string `json:"contractor_phone"`
	// Kind: loại công trình. nil = người gửi không có ô này (app cũ, web cũ, AI, Messenger): giữ giá trị đang lưu.
	Kind *string `json:"kind"`
	// Sent: ô có trong JSON gửi lên (UnmarshalJSON điền). nil = không rõ (AI, Messenger, code nội bộ): coi như gửi đủ.
	// Ô không gửi thì giữ giá trị đang lưu (form cũ / chỉ gửi ô đã đổi không xoá mất địa chỉ AI vừa điền);
	// ô gửi rỗng ("" / null) thì vẫn xoá.
	Sent map[string]bool `json:"-"`
}

// Has: ô key (khoá JSON) có được gửi lên không.
func (f HouseFields) Has(key string) bool { return f.Sent == nil || f.Sent[key] }

// UnmarshalJSON: như mặc định, kèm ghi lại các ô có mặt (Sent).
func (f *HouseFields) UnmarshalJSON(b []byte) error {
	type plain HouseFields
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &keys); err != nil {
		return err
	}
	*f = HouseFields(p)
	f.Sent = make(map[string]bool, len(keys))
	for k := range keys {
		f.Sent[k] = true
	}
	return nil
}

// Value lấy giá trị 1 ô theo khoá (để so sánh, kiểm tra thiếu).
func (h *House) Value(key string) string {
	switch key {
	case "address":
		return h.Address
	case "contractor_name":
		return h.ContractorName
	case "contractor_phone":
		return h.ContractorPhone
	case "stage":
		return h.Stage
	case KindField:
		return h.Kind
	case "floors":
		if h.Floors != nil && *h.Floors > 0 {
			return itoa(*h.Floors)
		}
	}
	return ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// Photo: 1 ảnh của hồ sơ. Problems được tính khi đọc (luật kiểm ảnh).
type Photo struct {
	ID       int64    `json:"id"`
	HouseID  int64    `json:"house_id"`
	SHA256   string   `json:"-"`
	DHash    string   `json:"-"`
	SimHash  string   `json:"-"` // dHash bỏ chữ app in lên ảnh (migration 034), "" = ảnh cũ
	ExifTime string   `json:"exif_time"`
	AITime   string   `json:"ai_time"`
	Lat      *float64 `json:"lat"`
	Lng      *float64 `json:"lng"`
	Address  string   `json:"address"`
	IsSite   *bool    `json:"is_site"`
	DupOf    *int64   `json:"dup_of"`
	Mime     string   `json:"-"`
	Problems []string `json:"problems"`
	// PhoneMask: vùng có SĐT cần che khi sale / CTV / Drive xem (JSON [{x,y,w,h}] tỉ lệ 0..1); nil = chưa quét.
	PhoneMask []byte `json:"-"`
	// TextMask: mọi dòng chữ trên ảnh (chế độ "Ẩn thông tin" trên web); nil = chưa quét (migration 030).
	TextMask []byte `json:"-"`
	// Masked: số SĐT đã che trên ảnh (admin thấy để biết)
	Masked int `json:"masked"`
	// CoverScore: AI chấm 0..10 độ hợp làm ảnh đại diện; 0 = chưa chấm (migration 031)
	CoverScore int `json:"cover_score"`
	// CoverScored: AI đã chấm (cover_at, migration 032); chưa chấm thì CoverScore = 0 không có nghĩa là ảnh xấu
	CoverScored bool `json:"-"`
	// Rotate: góc admin xoay ảnh khi hiện (0, 90, 180, 270 theo chiều kim đồng hồ; migration 053). File gốc không đổi.
	Rotate int `json:"rotate"`
}

// Log: 1 dòng lịch sử thao tác trên hồ sơ / phiếu chi.
type Log struct {
	ID       int64  `json:"id"`
	HouseID  *int64 `json:"house_id"`
	BatchID  *int64 `json:"batch_id"`
	UserID   *int64 `json:"-"`
	UserName string `json:"user_name"`
	// UserRole: vai trò người làm (Nhật ký thao tác, lịch sử hồ sơ / phiếu chi): web chỉ che tên CTV, nhà thầu khi bật ẩn thông tin
	UserRole string    `json:"user_role,omitempty"`
	Action   string    `json:"action"`
	Note     string    `json:"note"`
	At       time.Time `json:"at"`
}

// Step: 1 bước trong tiến trình 4 bước của hồ sơ.
type Step struct {
	Title string `json:"title"`
	Who   string `json:"who"`
	State string `json:"state"` // done | current | todo | bad
	At    string `json:"at"`
	Hint  string `json:"hint"`
}

// Video: 1 video công trình của hồ sơ (chỉ để xem thêm, không qua AI, không tính tiền).
type Video struct {
	ID        int64     `json:"id"`
	HouseID   int64     `json:"house_id"`
	SHA256    string    `json:"-"`
	Mime      string    `json:"mime"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
	Src       string    `json:"src"` // link xem có chữ ký (không cần token: thẻ <video> / trình phát không gửi được header)
}

// MaxVideos: số video tối đa mỗi hồ sơ.
const MaxVideos = 5
