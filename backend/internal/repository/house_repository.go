package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/province"
)

// HouseFilter: điều kiện lọc danh sách hồ sơ. Trường rỗng / 0 là không lọc.
type HouseFilter struct {
	Statuses []string
	CTVID    int64
	BatchID  int64
	// InBatch: hồ sơ đã nằm trong phiếu chi này (batch_houses), kể cả khi phiếu đã huỷ và hồ sơ về lại chờ thanh toán
	InBatch  int64
	Q        string     // mã hồ sơ, địa chỉ, nhà thầu, tên / SĐT CTV
	Province string     // mã tỉnh mới
	From, To *time.Time // created_at trong [From, To)
	Asc      bool       // List: cũ nhất trước (mặc định mới nhất trước)
	// AfterAt, AfterID: con trỏ phân trang (keyset) của List: chỉ lấy hồ sơ đứng sau (created_at, id) này theo thứ tự
	// đang sắp (Asc). Không lệch khi hồ sơ trang trước bị duyệt / xoá giữa hai lần tải (OFFSET thì lệch, bỏ sót hồ sơ).
	AfterAt *time.Time
	AfterID int64
	// Appraised: chỉ hồ sơ đã có phiếu thẩm định; AppraisedBy > 0: phiếu của người này (menu Thẩm định)
	Appraised   bool
	AppraisedBy int64
	// Unscored: menu Thẩm định, lọc "Chưa chấm" (25/12/2026): hồ sơ admin đã duyệt (đã duyệt / đã chi) chưa có phiếu
	// (UnscoredBy > 0: chưa có phiếu của người này); hồ sơ chờ duyệt, trả lại không hiện
	Unscored   bool
	UnscoredBy int64
}

// SiteCandidate: hồ sơ đã gửi duyệt, đem so để chặn chụp trùng công trình.
type SiteCandidate struct {
	ID              int64
	CTVID           int64
	CTVName         string
	Lat, Lng        *float64
	ContractorPhone string
	SubmittedAt     time.Time
}

// MapPoint: 1 công trình trên bản đồ.
type MapPoint struct {
	ID         int64   `json:"id"`
	Lat        float64 `json:"lat"`
	Lng        float64 `json:"lng"`
	Status     string  `json:"status"`
	CTVID      int64   `json:"ctv_id"`
	CTVName    string  `json:"ctv_name"`
	Address    string  `json:"address"`
	Contractor string  `json:"contractor"`
	// ContractorKey: khoá trang Nhà thầu (/contractors/{key}); SQL trả khoá thô, service chuẩn hoá. Trống: chưa rõ nhà thầu
	ContractorKey string    `json:"contractor_key,omitempty"`
	Stage         string    `json:"stage"` // giai đoạn thi công (nhãn trên thẻ)
	Source        string    `json:"source"`
	Province      string    `json:"province"`
	Approx        bool      `json:"approx"` // vị trí gần đúng (tra từ địa chỉ)
	At            time.Time `json:"at"`
	LastAt        time.Time `json:"last_at"`  // lần chụp gần nhất ở công trình này (service điền)
	VIP           bool      `json:"vip"`      // chụp công trình này đầu tiên (service điền)
	CoverID       *int64    `json:"cover_id"` // hình đại diện: ảnh đầu của lần chụp gần nhất ở công trình (service điền)
	// Captures: bản đồ admin gộp các lần chụp cùng 1 công trình thành 1 thẻ: số hồ sơ đã gộp (service điền, >= 1)
	Captures int `json:"captures,omitempty"`
	// Kind: loại công trình (model.Kinds), Floors: số tầng (0 = chưa rõ), Ward: phường / xã mới ('' = chưa rõ)
	Kind   string `json:"kind"`
	Floors int    `json:"floors"`
	Ward   string `json:"ward"`
	// FoundAt: lần đầu thấy công trình này: lần chụp sớm nhất trong các hồ sơ đã gộp vào thẻ (service điền)
	FoundAt time.Time `json:"found_at"`
}

// CTVSites: số công trình 1 CTV đã chụp.
type CTVSites struct {
	ID     int64      `json:"id"`
	Name   string     `json:"name"`
	Phone  string     `json:"phone"`
	Total  int        `json:"total"`  // đã gửi duyệt, không tính bị từ chối
	Recent int        `json:"recent"` // trong số ngày chặn trùng gần đây
	Dups   int        `json:"dups"`   // bị tự từ chối vì chụp trùng
	Inbox  int        `json:"inbox"`  // gửi qua Messenger
	Last   *time.Time `json:"last"`
	OnMap  int        `json:"on_map"` // số điểm trên bản đồ theo bộ lọc tỉnh / ngày / trạng thái (service điền)
}

type HouseRepository interface {
	NoMapPos(ctx context.Context, now time.Time, limit int) ([]MapPosTodo, error)
	SetMapPos(ctx context.Context, id int64, lat, lng *float64, src, q string, at time.Time) error
	MarkByAppraiser(ctx context.Context, id int64, of *int64) error
	AppraiserHousesOf(ctx context.Context, of int64) ([]int64, error)
	FinishAppraiser(ctx context.Context, id int64, of *int64) error
	SiteCandidates(ctx context.Context, exclude int64, since time.Time) ([]SiteCandidate, error)
	MarkDuplicate(ctx context.Context, id, of int64, note string) error
	CreateInbox(ctx context.Context, ctvID int64, extID string, created time.Time) (int64, bool, error)
	MapPoints(ctx context.Context, f HouseFilter) ([]MapPoint, error)
	// MapNoPos: hồ sơ đã gửi duyệt chưa có vị trí nào để ghim lên bản đồ (Lat, Lng bằng 0).
	MapNoPos(ctx context.Context, f HouseFilter) ([]MapPoint, error)

	// Trang sale (sale_repository.go): không CTV, không tiền.
	SalePoints(ctx context.Context, f SaleFilter) ([]SalePoint, error)
	SaleProjects(ctx context.Context, f SaleFilter, limit, offset int) ([]SaleProject, int, error)
	SaleProject(ctx context.Context, id int64, approved bool) (*SaleProject, error)
	SaleCanSeeHouse(ctx context.Context, id int64, approved bool) (bool, error)
	AppraisedBy(ctx context.Context, uid int64, ids []int64) (map[int64]bool, error)
	Contractors(ctx context.Context, q string, approved bool) ([]Contractor, error)
	OtherSites(ctx context.Context, ctvID int64, since time.Time) ([]OtherSite, error)
	SiteDates(ctx context.Context) ([]SiteDate, error)
	Journal(ctx context.Context, lat, lng, deg float64, self, ctvID int64) ([]JournalHouse, error)
	Covers(ctx context.Context, ids []int64) (map[int64]Cover, error)
	SearchSites(ctx context.Context, q string, ctvID int64, approved bool) ([]SiteHit, error)
	CountSource(ctx context.Context, source string) (int, error)
	SetProvince(ctx context.Context, id int64, code string) error
	// WardTodo / SetWard: việc nền điền phường / xã mới (ward_repository.go, service/ward_fill.go)
	WardTodo(ctx context.Context, beforeID int64, limit int) ([]WardRow, error)
	SetWard(ctx context.Context, w WardRow, ward, src string) (bool, error)
	NoProvince(ctx context.Context, afterID int64, limit int) ([]GeoRow, error)
	SiteCounts(ctx context.Context, since time.Time) ([]CTVSites, error)
	CTVPins(ctx context.Context) ([]CTVPinRow, error)

	Create(ctx context.Context, ctvID int64) (int64, error)
	// Split: chuyển ảnh / video đã chọn của hồ sơ from sang 1 hồ sơ mới (cùng CTV, nguồn, ngày gửi, loại chụp),
	// đang chờ duyệt, địa chỉ addr; toạ độ lấy trung bình ảnh chuyển sang (không có thì giữ của hồ sơ cũ).
	// Ảnh / video không thuộc hồ sơ from bị bỏ qua. Trả mã hồ sơ mới và số ảnh, video đã chuyển.
	Split(ctx context.Context, from int64, photoIDs, videoIDs []int64, addr string) (int64, int, int, error)
	Delete(ctx context.Context, id int64) error
	Get(ctx context.Context, id int64) (*model.House, error)
	List(ctx context.Context, f HouseFilter, limit, offset int) ([]model.House, error)
	Count(ctx context.Context, f HouseFilter) (int, error)
	CountByStatus(ctx context.Context, f HouseFilter) (map[string]int, error)
	// AmountByStatus: tổng tiền theo trạng thái; hồ sơ từ chối luôn 0 (không trả tiền, số tiền gốc chỉ để tra cứu).
	AmountByStatus(ctx context.Context) (map[string]int64, error)
	// AmountByStatusIn: như AmountByStatus nhưng theo bộ lọc f (bỏ lọc trạng thái): ô số liệu /houses khớp các chip.
	AmountByStatusIn(ctx context.Context, f HouseFilter) (map[string]int64, error)

	UpdateFields(ctx context.Context, id int64, f model.HouseFields) error
	// UpdateDraftFields: như UpdateFields, chỉ khi hồ sơ còn nháp / bị trả lại (draft.go)
	UpdateDraftFields(ctx context.Context, id int64, f model.HouseFields) error
	FillAddressIfEmpty(ctx context.Context, id int64, addr string) error
	// FillContractorIfEmpty: tên / SĐT nhà thầu app quét trên bảng hiệu, chỉ điền ô còn trống.
	FillContractorIfEmpty(ctx context.Context, id int64, name, phone string) error
	SetScope(ctx context.Context, id int64, scope string, amount int64) error
	SetScopeAI(ctx context.Context, id int64, scope string) error
	SetAddress(ctx context.Context, id int64, addr string) error
	// NormalizeContractorNames: đổi tên nhà thầu đã lưu theo fix (houses.contractor_name, nt_profiles.company) và tên CTV,
	// nhà thầu theo person (users.name), giữ nguyên giờ cập nhật. Trả số tên khác nhau đã đổi.
	NormalizeContractorNames(ctx context.Context, fix, person func(string) string) (int, error)
	// Addresses: id + địa chỉ các hồ sơ có địa chỉ, id > afterID (dọn địa chỉ lặp tên tỉnh lúc khởi động).
	Addresses(ctx context.Context, afterID int64, limit int) ([]GeoRow, error)
	// SetLatLng: toạ độ hồ sơ (tra từ địa chỉ khi ảnh không có GPS).
	SetLatLng(ctx context.Context, id int64, lat, lng *float64) error
	// SetDup: đổi dòng cảnh báo (bỏ nhãn "Chờ phân loại" khi admin đã điền địa chỉ).
	SetDup(ctx context.Context, id int64, dup string) error
	// InboxNear: hồ sơ Messenger do chatbot ghi (không phải "Chờ phân loại") của CTV, đang chờ duyệt, có toạ độ,
	// tạo trong khoảng [from, to]. Để gộp ảnh lẻ cùng đợt gửi vào hồ sơ đó.
	InboxNear(ctx context.Context, ctvID int64, from, to time.Time) ([]NearHouse, error)
	// HasExt: đã có hồ sơ mang ext_id này chưa.
	HasExt(ctx context.Context, ext string) (bool, error)
	// DeleteUntouchedLoose: xoá hồ sơ "Chờ phân loại" (ext_id msg:...) chưa ai xử lý: còn chờ duyệt / tự từ chối,
	// lịch sử chỉ có thao tác hệ thống, không gắn dự án nhà thầu. Trả số hồ sơ đã xoá.
	DeleteUntouchedLoose(ctx context.Context) (int, error)
	Submit(ctx context.Context, id int64, amount int64, lat, lng *float64, dup string, queueDrive bool) error
	// SubmitDraft: CTV gửi duyệt, chỉ khi bộ ảnh / video còn đúng sig (draft.go). sentAt nil: admin hoàn tác, không mở hạn sửa
	SubmitDraft(ctx context.Context, id int64, amount int64, lat, lng *float64, dup string, queueDrive bool, sig MediaSig, sentAt *time.Time) error
	SetStatus(ctx context.Context, id int64, from []string, to, note string) (bool, error)
	// Review: như SetStatus, kèm so dấu bộ ảnh / video admin đã xem (seen, "" = không so) sau khi khoá hồ sơ (draft.go)
	Review(ctx context.Context, id int64, from []string, to, note, seen string) (bool, error)
	ApproveMany(ctx context.Context, ids []int64) ([]int64, error)
	// RepriceIf (cách duy nhất đổi riêng tiền hồ sơ): đổi tiền from -> to chỉ khi hồ sơ còn chờ duyệt / đã duyệt và tiền vẫn là from (không đè lúc kế toán vừa chi
	// hay admin vừa sửa tay).
	RepriceIf(ctx context.Context, id, from, to int64) (bool, error)
	NextPending(ctx context.Context, after int64, desc bool) (*int64, int, error)
	// QueuePos: thứ tự (từ 1) của hồ sơ chờ duyệt id trong hàng chờ theo thứ tự admin đang duyệt; 0: không chờ duyệt.
	QueuePos(ctx context.Context, id int64, desc bool) (int, error)
	// Prices / SetPrices: bảng giá chụp lại lúc gửi duyệt (nil: hồ sơ cũ chưa lưu, tính theo giá hiện tại).
	Prices(ctx context.Context, id int64) (*model.PriceSet, error)
	SetPrices(ctx context.Context, id int64, p model.PriceSet) error

	SetAIState(ctx context.Context, id int64, state string) error
	// ApplyAI điền các ô còn trống bằng giá trị AI đọc, ghi ai_state + ai_json.
	ApplyAI(ctx context.Context, id int64, got model.HouseFields, ok bool) error
	// ApplyAIPart: AI chỉ đọc ảnh vừa thêm: điền ô còn trống, ghi ai_state, giữ ai_json của lần đọc cả hồ sơ.
	ApplyAIPart(ctx context.Context, id int64, got model.HouseFields, state string) error
	// AIReading: hồ sơ đang ở trạng thái "AI đang đọc".
	AIReading(ctx context.Context) ([]model.House, error)

	DriveQueue(ctx context.Context) ([]model.House, error)
	SetDrive(ctx context.Context, id int64, folder string) error

	CTVMoney(ctx context.Context, ctvID int64) (model.Money, error)
	CTVTodo(ctx context.Context, ctvID int64) (int, error)
	CTVStatusCounts(ctx context.Context, ctvID int64) (map[string]int, error)
	// CTVSummaries: tên + số hồ sơ theo trạng thái của nhiều CTV trong 1 câu truy vấn (trang Đối chiếu Messenger).
	CTVSummaries(ctx context.Context, ids []int64) (map[int64]CTVSummary, error)
}

// CTVSummary: tên CTV trên app và số hồ sơ theo trạng thái.
type CTVSummary struct {
	Name   string
	Counts map[string]int
}

type houseRepository struct {
	db *pgxpool.Pool
}

func NewHouseRepository(db *pgxpool.Pool) HouseRepository {
	return &houseRepository{db: db}
}

const houseCols = `h.id, h.ctv_id, u.name, u.username, COALESCE(u.inbox_info->>'phone', ''), u.bank, h.status, h.address, h.lat, h.lng, h.contractor_name,
	h.contractor_phone, h.floors, h.stage, h.note, h.dup, h.amount, h.ai_state, h.ai_json, h.batch_id, h.drive, h.created_at,
	h.source, h.dup_of, h.submitted_at, COALESCE(h.province, ''), h.scope, h.scope_ai, h.kind, h.ward, h.sent_at, h.last_sent_at, u.bank_reminded_at, h.by_appraiser, h.appraised_house`

const houseFrom = ` FROM houses h JOIN users u ON u.id = h.ctv_id `

func scanHouse(row pgx.Row) (*model.House, error) {
	var h model.House
	err := row.Scan(&h.ID, &h.CTVID, &h.CTVName, &h.CTVLogin, &h.CTVInboxTel, &h.CTVBank, &h.Status, &h.Address, &h.Lat, &h.Lng,
		&h.ContractorName, &h.ContractorPhone, &h.Floors, &h.Stage, &h.Note, &h.Dup, &h.Amount, &h.AIState, &h.AIJSON,
		&h.BatchID, &h.Drive, &h.CreatedAt, &h.Source, &h.DupOf, &h.SubmittedAt, &h.Province, &h.Scope, &h.ScopeAI, &h.Kind, &h.Ward, &h.SentAt, &h.LastSentAt, &h.CTVBankRemindedAt, &h.ByAppraiser, &h.AppraisedHouse)
	if err == nil {
		if p := province.ByCode(h.Province); p != nil {
			h.ProvinceName = p.Name
		}
		h.FillAIDiff()
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &h, err
}

func (r *houseRepository) Create(ctx context.Context, ctvID int64) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `INSERT INTO houses (ctv_id) VALUES ($1) RETURNING id`, ctvID).Scan(&id)
	return id, err
}

// MarkByAppraiser: hồ sơ nháp vừa tạo là của thẩm định viên tự chụp (migration 059); of: công trình thẩm định viên
// chọn trong mục Thẩm định (nil: chụp từ màn chụp chung, lúc nộp tìm theo vị trí ảnh).
func (r *houseRepository) MarkByAppraiser(ctx context.Context, id int64, of *int64) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET by_appraiser = TRUE, appraised_house = $2 WHERE id = $1`, id, of)
	return err
}

// AppraiserHousesOf: hồ sơ thẩm định đã nộp của công trình (hồ sơ CTV) of, cũ trước.
func (r *houseRepository) AppraiserHousesOf(ctx context.Context, of int64) ([]int64, error) {
	rows, err := r.db.Query(ctx, `SELECT id FROM houses WHERE appraised_house = $1 AND by_appraiser AND status = 'da_duyet' ORDER BY id`, of)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// FinishAppraiser: hồ sơ thẩm định viên vừa nộp (đang Chờ duyệt) -> ghi nhận luôn: Đã duyệt, 0đ, gắn hồ sơ CTV cùng công trình.
func (r *houseRepository) FinishAppraiser(ctx context.Context, id int64, of *int64) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET status = 'da_duyet', amount = 0, appraised_house = COALESCE(appraised_house, $2)
		WHERE id = $1 AND by_appraiser AND status = 'cho_duyet'`, id, of)
	return err
}

func (r *houseRepository) Delete(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, `DELETE FROM houses WHERE id = $1`, id)
	return err
}

func (r *houseRepository) Get(ctx context.Context, id int64) (*model.House, error) {
	return scanHouse(r.db.QueryRow(ctx, `SELECT `+houseCols+houseFrom+`WHERE h.id = $1`, id))
}

// where dựng điều kiện lọc; skipStatus: bỏ lọc trạng thái (để đếm số trên các chip).
func (f HouseFilter) where(skipStatus bool) (string, []any) {
	w, args := []string{"TRUE"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		w = append(w, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if !skipStatus && len(f.Statuses) > 0 {
		add("h.status = ANY(?)", f.Statuses)
	}
	if f.CTVID > 0 {
		add("h.ctv_id = ?", f.CTVID)
	}
	if f.BatchID > 0 {
		add("h.batch_id = ?", f.BatchID)
	}
	if f.InBatch > 0 {
		add("h.id IN (SELECT house_id FROM batch_houses WHERE batch_id = ?)", f.InBatch)
	}
	if f.Province != "" {
		add("h.province = ?", f.Province)
	}
	if f.AppraisedBy > 0 {
		add("EXISTS (SELECT 1 FROM house_appraisals a WHERE a.house_id = h.id AND a.user_id = ?)", f.AppraisedBy)
	} else if f.Appraised {
		w = append(w, "EXISTS (SELECT 1 FROM house_appraisals a WHERE a.house_id = h.id)")
	}
	if f.Unscored || f.UnscoredBy > 0 {
		w = append(w, saleApproved)
	}
	if f.UnscoredBy > 0 {
		add("NOT EXISTS (SELECT 1 FROM house_appraisals a WHERE a.house_id = h.id AND a.user_id = ?)", f.UnscoredBy)
	} else if f.Unscored {
		w = append(w, "NOT EXISTS (SELECT 1 FROM house_appraisals a WHERE a.house_id = h.id)")
	}
	if f.From != nil {
		add("h.created_at >= ?", *f.From)
	}
	if f.To != nil {
		add("h.created_at < ?", *f.To)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		id := int64(-1)
		if n, ok := HouseIDQuery(q); ok {
			id = n
		}
		args = append(args, id, textPattern(q))
		cond := fmt.Sprintf("(h.id = $%d", len(args)-1)
		for _, col := range []string{"h.address", "h.contractor_name", "u.name"} {
			cond += fmt.Sprintf(" OR %s LIKE $%d", foldSQL(col), len(args))
		}
		if p, ok := phonePattern(strings.TrimPrefix(q, "#")); ok { // chỉ so SĐT khi gõ từ 3 chữ số
			args = append(args, p)
			// CTV Messenger chưa đăng nhập bằng SĐT: số nằm ở inbox_info
			for _, col := range []string{"h.contractor_phone", "u.username", "COALESCE(u.inbox_info->>'phone', '')"} {
				cond += fmt.Sprintf(" OR %s LIKE $%d", phoneSQL(col), len(args))
			}
		}
		w = append(w, cond+")")
	}
	if f.AfterAt != nil {
		op := "<"
		if f.Asc {
			op = ">"
		}
		args = append(args, *f.AfterAt, f.AfterID)
		w = append(w, fmt.Sprintf("(h.created_at, h.id) %s ($%d, $%d)", op, len(args)-1, len(args)))
	}
	return strings.Join(w, " AND "), args
}

func (r *houseRepository) List(ctx context.Context, f HouseFilter, limit, offset int) ([]model.House, error) {
	where, args := f.where(false)
	args = append(args, limit, offset)
	rows, err := r.db.Query(ctx, `SELECT `+houseCols+houseFrom+`WHERE `+where+
		// mới nhất trước theo ngày CTV gửi (cột "Ngày tạo"); hồ sơ Messenger nhập muộn nằm đúng ngày của nó
		fmt.Sprintf(` ORDER BY h.created_at %[1]s, h.id %[1]s LIMIT $%[2]d OFFSET $%[3]d`, map[bool]string{false: "DESC", true: "ASC"}[f.Asc], len(args)-1, len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.House, 0)
	for rows.Next() {
		h, err := scanHouse(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *h)
	}
	return out, rows.Err()
}

func (r *houseRepository) Count(ctx context.Context, f HouseFilter) (int, error) {
	where, args := f.where(false)
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*)`+houseFrom+`WHERE `+where, args...).Scan(&n)
	return n, err
}

func (r *houseRepository) CountByStatus(ctx context.Context, f HouseFilter) (map[string]int, error) {
	where, args := f.where(true)
	rows, err := r.db.Query(ctx, `SELECT h.status, COUNT(*)`+houseFrom+`WHERE `+where+` GROUP BY h.status`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			return nil, err
		}
		out[s] = n
	}
	return out, rows.Err()
}

func (r *houseRepository) AmountByStatus(ctx context.Context) (map[string]int64, error) {
	return r.AmountByStatusIn(ctx, HouseFilter{})
}

func (r *houseRepository) AmountByStatusIn(ctx context.Context, f HouseFilter) (map[string]int64, error) {
	where, args := f.where(true)
	rows, err := r.db.Query(ctx, `SELECT h.status, CASE WHEN h.status = 'tu_choi' THEN 0 ELSE COALESCE(SUM(h.amount), 0) END`+
		houseFrom+`WHERE `+where+` GROUP BY h.status`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var s string
		var n int64
		if err := rows.Scan(&s, &n); err != nil {
			return nil, err
		}
		out[s] = n
	}
	return out, rows.Err()
}

func (r *houseRepository) exec(ctx context.Context, q string, args ...any) error {
	tag, err := r.db.Exec(ctx, q, args...)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (r *houseRepository) UpdateFields(ctx context.Context, id int64, f model.HouseFields) error {
	return r.exec(ctx, updateFieldsSQL, fieldsArgs(id, f)...)
}

// updateFieldsSQL: ghi các ô thông tin công trình; ô không gửi lên (HouseFields.Has) giữ giá trị đang lưu,
// loại công trình nil giữ nguyên. Tham số: fieldsArgs.
const updateFieldsSQL = `UPDATE houses SET
	address = CASE WHEN $8 THEN $2 ELSE address END,
	floors = CASE WHEN $9 THEN $3 ELSE floors END,
	stage = CASE WHEN $10 THEN $4 ELSE stage END,
	contractor_name = CASE WHEN $11 THEN $5 ELSE contractor_name END,
	contractor_phone = CASE WHEN $12 THEN $6 ELSE contractor_phone END,
	kind = COALESCE($7, kind)
	WHERE id = $1`

func fieldsArgs(id int64, f model.HouseFields) []any {
	return []any{id, f.Address, f.Floors, f.Stage, f.ContractorName, f.ContractorPhone, f.Kind,
		f.Has("address"), f.Has("floors"), f.Has("stage"), f.Has("contractor_name"), f.Has("contractor_phone")}
}

// SetScope: loại chụp admin chọn + số tiền tính lại (chỉ hồ sơ chưa thanh toán).
func (r *houseRepository) SetScope(ctx context.Context, id int64, scope string, amount int64) error {
	return r.exec(ctx, `UPDATE houses SET scope = $2, amount = $3 WHERE id = $1 AND status NOT IN ('da_chi')`, id, scope, amount)
}

// SetScopeAI: loại chụp AI gợi ý từ ảnh.
func (r *houseRepository) SetScopeAI(ctx context.Context, id int64, scope string) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET scope_ai = $2 WHERE id = $1`, id, scope)
	return err
}

func (r *houseRepository) NormalizeContractorNames(ctx context.Context, fix, person func(string) string) (int, error) {
	type pair struct{ table, col, old, new string }
	var todo []pair
	for _, t := range [][3]string{{"houses", "contractor_name", ""}, {"nt_profiles", "company", ""}, {"users", "name", " AND role IN ('ctv', 'nhathau')"}} {
		f := fix
		if t[0] == "users" {
			f = person
		}
		rows, err := r.db.Query(ctx, "SELECT DISTINCT "+t[1]+" FROM "+t[0]+" WHERE "+t[1]+" <> ''"+t[2])
		if err != nil {
			return 0, err
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return 0, err
		}
		for _, n := range names {
			if v := f(n); v != n && v != "" {
				todo = append(todo, pair{t[0], t[1] + "|" + t[2], n, v})
			}
		}
	}
	if len(todo) == 0 {
		return 0, nil
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// đổi cách viết tên không phải "cập nhật hồ sơ": tắt trigger giờ cập nhật trong giao dịch này
	for _, q := range []string{"ALTER TABLE houses DISABLE TRIGGER trg_houses_set_updated_at", "ALTER TABLE users DISABLE TRIGGER trg_users_set_updated_at"} {
		if _, err := tx.Exec(ctx, q); err != nil {
			return 0, err
		}
	}
	for _, p := range todo {
		col, where, _ := strings.Cut(p.col, "|")
		if _, err := tx.Exec(ctx, "UPDATE "+p.table+" SET "+col+" = $2 WHERE "+col+" = $1"+where, p.old, p.new); err != nil {
			return 0, err
		}
	}
	for _, q := range []string{"ALTER TABLE houses ENABLE TRIGGER trg_houses_set_updated_at", "ALTER TABLE users ENABLE TRIGGER trg_users_set_updated_at"} {
		if _, err := tx.Exec(ctx, q); err != nil {
			return 0, err
		}
	}
	return len(todo), tx.Commit(ctx)
}

// SetAddress: đổi địa chỉ (đồng bộ Messenger tìm được địa chỉ chi tiết hơn).
func (r *houseRepository) SetAddress(ctx context.Context, id int64, addr string) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET address = $2 WHERE id = $1`, id, addr)
	return err
}

func (r *houseRepository) SetLatLng(ctx context.Context, id int64, lat, lng *float64) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET lat = $2, lng = $3 WHERE id = $1`, id, lat, lng)
	return err
}

func (r *houseRepository) SetDup(ctx context.Context, id int64, dup string) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET dup = $2 WHERE id = $1`, id, dup)
	return err
}

func (r *houseRepository) HasExt(ctx context.Context, ext string) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM houses WHERE ext_id = $1)`, ext).Scan(&ok)
	return ok, err
}

func (r *houseRepository) DeleteUntouchedLoose(ctx context.Context) (int, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM houses h WHERE h.ext_id LIKE 'msg:%' AND h.status IN ('cho_duyet', 'tu_choi')
		AND NOT EXISTS (SELECT 1 FROM house_logs l WHERE l.house_id = h.id AND l.user_id IS NOT NULL)
		AND NOT EXISTS (SELECT 1 FROM nt_projects n WHERE n.house_id = h.id)`)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func (r *houseRepository) FillContractorIfEmpty(ctx context.Context, id int64, name, phone string) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET
		contractor_name = CASE WHEN contractor_name = '' THEN $2 ELSE contractor_name END,
		contractor_phone = CASE WHEN contractor_phone = '' THEN $3 ELSE contractor_phone END
		WHERE id = $1`, id, name, phone)
	return err
}

func (r *houseRepository) FillAddressIfEmpty(ctx context.Context, id int64, addr string) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET address = $2 WHERE id = $1 AND address = ''`, id, addr)
	return err
}

func (r *houseRepository) Submit(ctx context.Context, id int64, amount int64, lat, lng *float64, dup string, queueDrive bool) error {
	drive := "drive"
	if queueDrive {
		drive = "'cho'"
	}
	return r.exec(ctx, `UPDATE houses SET status = 'cho_duyet', note = '', amount = $2, lat = $3, lng = $4, dup = $5, drive = `+drive+`,
		submitted_at = COALESCE(submitted_at, NOW()) WHERE id = $1 AND status IN ('nhap', 'tra_lai')`, id, amount, lat, lng, dup)
}

// SiteCandidates: hồ sơ đã gửi duyệt từ since (trừ nháp, từ chối và chính nó): dùng để chặn chụp trùng công trình.
func (r *houseRepository) SiteCandidates(ctx context.Context, exclude int64, since time.Time) ([]SiteCandidate, error) {
	rows, err := r.db.Query(ctx, `SELECT h.id, h.ctv_id, u.name, h.lat, h.lng, h.contractor_phone, h.submitted_at
		FROM houses h JOIN users u ON u.id = h.ctv_id
		WHERE h.id <> $1 AND h.submitted_at >= $2 AND h.status NOT IN ('nhap', 'tu_choi') AND NOT h.by_appraiser ORDER BY h.submitted_at`, exclude, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SiteCandidate{}
	for rows.Next() {
		var c SiteCandidate
		if err := rows.Scan(&c.ID, &c.CTVID, &c.CTVName, &c.Lat, &c.Lng, &c.ContractorPhone, &c.SubmittedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetProvince: gán mã tỉnh mới (chuỗi rỗng = chưa xác định được).
func (r *houseRepository) SetProvince(ctx context.Context, id int64, code string) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET province = NULLIF($2, '') WHERE id = $1`, id, code)
	return err
}

// GeoRow: toạ độ + địa chỉ 1 hồ sơ (để gán tỉnh).
type GeoRow struct {
	ID       int64
	Lat, Lng *float64
	Address  string
}

// NoProvince: hồ sơ đã gửi duyệt chưa gán tỉnh (gán bù lúc khởi động).
func (r *houseRepository) NoProvince(ctx context.Context, afterID int64, limit int) ([]GeoRow, error) {
	rows, err := r.db.Query(ctx, `SELECT id, lat, lng, address FROM houses WHERE province IS NULL AND status <> 'nhap'
		AND (lat IS NOT NULL OR address <> '') AND id > $1 ORDER BY id LIMIT $2`, afterID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (GeoRow, error) {
		var g GeoRow
		err := row.Scan(&g.ID, &g.Lat, &g.Lng, &g.Address)
		return g, err
	})
}

func (r *houseRepository) CountSource(ctx context.Context, source string) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM houses WHERE source = $1`, source).Scan(&n)
	return n, err
}

// MarkDuplicate: tự từ chối hồ sơ trùng công trình (đang chờ duyệt), ghi hồ sơ gốc + lý do.
func (r *houseRepository) MarkDuplicate(ctx context.Context, id, of int64, note string) error {
	return r.exec(ctx, `UPDATE houses SET status = 'tu_choi', dup_of = $2, note = $3, dup = $3
		WHERE id = $1 AND status = 'cho_duyet'`, id, of, note)
}

// CreateInbox: hồ sơ nháp từ Messenger (ext_id = id project_logs). Đã có: trả id cũ, created = false.
func (r *houseRepository) Split(ctx context.Context, from int64, photoIDs, videoIDs []int64, addr string) (int64, int, int, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, 0, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO houses (ctv_id, status, address, lat, lng, source, created_at, submitted_at, last_sent_at, scope, scope_ai, note)
		SELECT h.ctv_id, 'cho_duyet', $2,
			COALESCE((SELECT avg(p.lat) FROM photos p WHERE p.house_id = h.id AND p.id = ANY($3) AND p.lat IS NOT NULL), h.lat),
			COALESCE((SELECT avg(p.lng) FROM photos p WHERE p.house_id = h.id AND p.id = ANY($3) AND p.lng IS NOT NULL), h.lng),
			h.source, h.created_at, h.submitted_at, h.last_sent_at, h.scope, h.scope_ai, 'Tách từ hồ sơ #' || h.id
		FROM houses h WHERE h.id = $1 AND h.status = 'cho_duyet' FOR UPDATE
		RETURNING id`, from, addr, photoIDs).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, 0, ErrNotFound
	}
	if err != nil {
		return 0, 0, 0, err
	}
	pt, err := tx.Exec(ctx, `UPDATE photos SET house_id = $1 WHERE house_id = $2 AND id = ANY($3)`, id, from, photoIDs)
	if err != nil {
		return 0, 0, 0, err
	}
	vt, err := tx.Exec(ctx, `UPDATE videos SET house_id = $1 WHERE house_id = $2 AND id = ANY($3)`, id, from, videoIDs)
	if err != nil {
		return 0, 0, 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE houses SET updated_at = NOW() WHERE id = $1`, from); err != nil {
		return 0, 0, 0, err
	}
	return id, int(pt.RowsAffected()), int(vt.RowsAffected()), tx.Commit(ctx)
}

func (r *houseRepository) CreateInbox(ctx context.Context, ctvID int64, extID string, created time.Time) (int64, bool, error) {
	var id int64
	err := r.db.QueryRow(ctx, `INSERT INTO houses (ctv_id, source, ext_id, created_at) VALUES ($1, 'inbox', $2, $3)
		ON CONFLICT (ext_id) WHERE ext_id IS NOT NULL DO NOTHING RETURNING id`, ctvID, extID, created).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = r.db.QueryRow(ctx, `SELECT id FROM houses WHERE ext_id = $1`, extID).Scan(&id)
		return id, false, err
	}
	return id, err == nil, err
}

// MapPoints: hồ sơ đã gửi duyệt có toạ độ, hoặc có vị trí bản đồ (map_lat, xem migration 033).
func (r *houseRepository) MapPoints(ctx context.Context, f HouseFilter) ([]MapPoint, error) {
	return r.mapPoints(ctx, f, "COALESCE(h.lat, h.map_lat) IS NOT NULL AND COALESCE(h.lng, h.map_lng) IS NOT NULL")
}

func (r *houseRepository) MapNoPos(ctx context.Context, f HouseFilter) ([]MapPoint, error) {
	return r.mapPoints(ctx, f, "(COALESCE(h.lat, h.map_lat) IS NULL OR COALESCE(h.lng, h.map_lng) IS NULL)")
}

func (r *houseRepository) mapPoints(ctx context.Context, f HouseFilter, pos string) ([]MapPoint, error) {
	where, args := f.where(false)
	rows, err := r.db.Query(ctx, `SELECT h.id, COALESCE(h.lat, h.map_lat, 0), COALESCE(h.lng, h.map_lng, 0), h.status, h.ctv_id, u.name, h.address, h.contractor_name, h.stage, h.source,
		COALESCE(h.submitted_at, h.created_at), COALESCE(h.province, ''), (h.lat IS NULL AND h.map_src <> 'anh'), h.kind, COALESCE(h.floors, 0), h.ward,
		CASE WHEN btrim(h.contractor_name) <> '' OR btrim(h.contractor_phone) <> '' THEN `+saleContractorKey+` ELSE '' END `+houseFrom+`WHERE `+where+`
		AND `+pos+`
		AND h.status <> 'nhap' ORDER BY h.id DESC LIMIT 20000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MapPoint{}
	for rows.Next() {
		var p MapPoint
		if err := rows.Scan(&p.ID, &p.Lat, &p.Lng, &p.Status, &p.CTVID, &p.CTVName, &p.Address, &p.Contractor, &p.Stage, &p.Source, &p.At, &p.Province, &p.Approx,
			&p.Kind, &p.Floors, &p.Ward, &p.ContractorKey); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SiteCounts: mỗi CTV đã chụp bao nhiêu công trình (hồ sơ đã gửi duyệt, không tính bị từ chối).
func (r *houseRepository) SiteCounts(ctx context.Context, since time.Time) ([]CTVSites, error) {
	rows, err := r.db.Query(ctx, `SELECT u.id, u.name, u.username,
			COUNT(*) FILTER (WHERE h.status NOT IN ('nhap', 'tu_choi')),
			COUNT(*) FILTER (WHERE h.status NOT IN ('nhap', 'tu_choi') AND h.submitted_at >= $1),
			COUNT(*) FILTER (WHERE h.status = 'tu_choi' AND h.dup_of IS NOT NULL),
			COUNT(*) FILTER (WHERE h.source = 'inbox'),
			MAX(h.submitted_at)
		FROM houses h JOIN users u ON u.id = h.ctv_id
		WHERE h.status <> 'nhap' GROUP BY u.id ORDER BY 4 DESC, u.name`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CTVSites{}
	for rows.Next() {
		var c CTVSites
		if err := rows.Scan(&c.ID, &c.Name, &c.Phone, &c.Total, &c.Recent, &c.Dups, &c.Inbox, &c.Last); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetStatus đổi trạng thái nếu đang ở 1 trong from. Trả false nếu không ở trạng thái đó.
func (r *houseRepository) SetStatus(ctx context.Context, id int64, from []string, to, note string) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE houses SET status = $3, note = $4 WHERE id = $1 AND status = ANY($2)`, id, from, to, note)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *houseRepository) ApproveMany(ctx context.Context, ids []int64) ([]int64, error) {
	// hồ sơ "Chờ phân loại" chưa duyệt được (slide Mai 19/12/2026 mục 3)
	rows, err := r.db.Query(ctx, `UPDATE houses h SET status = 'da_duyet', note = '' WHERE status = 'cho_duyet' AND id = ANY($1)
		AND `+Payable+` RETURNING id`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func (r *houseRepository) Prices(ctx context.Context, id int64) (*model.PriceSet, error) {
	var p *model.PriceSet
	err := r.db.QueryRow(ctx, `SELECT prices FROM houses WHERE id = $1`, id).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (r *houseRepository) SetPrices(ctx context.Context, id int64, p model.PriceSet) error {
	return r.exec(ctx, `UPDATE houses SET prices = $2 WHERE id = $1`, id, p)
}

func (r *houseRepository) RepriceIf(ctx context.Context, id, from, to int64) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE houses SET amount = $3 WHERE id = $1 AND amount = $2 AND status IN ('cho_duyet', 'da_duyet')`,
		id, from, to)
	return err == nil && tag.RowsAffected() > 0, err
}

// NextPending: hồ sơ chờ duyệt kế tiếp sau id (vòng lại từ đầu) và số hồ sơ chờ duyệt còn lại, không kể hồ sơ id.
// desc: theo thứ tự hàng chờ mặc định (mới nhất trước) thì kế tiếp là hồ sơ cũ hơn; không thì cũ -> mới.
func (r *houseRepository) NextPending(ctx context.Context, after int64, desc bool) (*int64, int, error) {
	var left int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM houses WHERE status = 'cho_duyet' AND id <> $1`, after).Scan(&left); err != nil {
		return nil, 0, err
	}
	// hồ sơ kế tiếp theo đúng thứ tự admin đang duyệt ở hàng chờ (ngày tạo, rồi mã), hết thì vòng lại đầu
	q := `
		WITH c AS (SELECT COALESCE((SELECT created_at FROM houses WHERE id = $1), '-infinity'::timestamptz) AS ca)
		SELECT h.id FROM houses h, c WHERE h.status = 'cho_duyet' AND h.id <> $1
		ORDER BY (h.created_at, h.id) > (c.ca, $1) DESC, h.created_at, h.id LIMIT 1`
	if desc {
		q = `
		WITH c AS (SELECT COALESCE((SELECT created_at FROM houses WHERE id = $1), 'infinity'::timestamptz) AS ca)
		SELECT h.id FROM houses h, c WHERE h.status = 'cho_duyet' AND h.id <> $1
		ORDER BY (h.created_at, h.id) < (c.ca, $1) DESC, h.created_at DESC, h.id DESC LIMIT 1`
	}
	var id int64
	err := r.db.QueryRow(ctx, q, after).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, left, nil
	}
	if err != nil {
		return nil, 0, err
	}
	return &id, left, nil
}

func (r *houseRepository) QueuePos(ctx context.Context, id int64, desc bool) (int, error) {
	cmp := "<"
	if desc {
		cmp = ">"
	}
	var pos int
	err := r.db.QueryRow(ctx, `WITH c AS (SELECT created_at AS ca FROM houses WHERE id = $1 AND status = 'cho_duyet')
		SELECT CASE WHEN EXISTS (SELECT 1 FROM c) THEN 1 + (SELECT COUNT(*) FROM houses h, c
			WHERE h.status = 'cho_duyet' AND (h.created_at, h.id) `+cmp+` (c.ca, $1)) ELSE 0 END`, id).Scan(&pos)
	return pos, err
}

func (r *houseRepository) SetAIState(ctx context.Context, id int64, state string) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET ai_state = $2 WHERE id = $1`, id, state)
	return err
}

func (r *houseRepository) ApplyAI(ctx context.Context, id int64, got model.HouseFields, ok bool) error {
	state := model.AIDone
	var js any
	if !ok {
		state = model.AIFailed
	} else {
		floors := 0
		if got.Floors != nil {
			floors = *got.Floors
		}
		js = map[string]any{"address": got.Address, "contractor_name": got.ContractorName,
			"contractor_phone": got.ContractorPhone, "floors": floors, "stage": got.Stage}
	}
	_, err := r.db.Exec(ctx, `UPDATE houses SET
		address = CASE WHEN address = '' THEN $2 ELSE address END,
		contractor_name = CASE WHEN contractor_name = '' THEN $3 ELSE contractor_name END,
		contractor_phone = CASE WHEN contractor_phone = '' THEN $4 ELSE contractor_phone END,
		floors = CASE WHEN COALESCE(floors, 0) = 0 THEN $5 ELSE floors END,
		stage = CASE WHEN stage = '' THEN $6 ELSE stage END,
		ai_state = $7, ai_json = $8
		WHERE id = $1`, id, got.Address, got.ContractorName, got.ContractorPhone, got.Floors, got.Stage, state, js)
	return err
}

func (r *houseRepository) ApplyAIPart(ctx context.Context, id int64, got model.HouseFields, state string) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET
		address = CASE WHEN address = '' THEN $2 ELSE address END,
		contractor_name = CASE WHEN contractor_name = '' THEN $3 ELSE contractor_name END,
		contractor_phone = CASE WHEN contractor_phone = '' THEN $4 ELSE contractor_phone END,
		floors = CASE WHEN COALESCE(floors, 0) = 0 THEN $5 ELSE floors END,
		stage = CASE WHEN stage = '' THEN $6 ELSE stage END, ai_state = $7
		WHERE id = $1`, id, got.Address, got.ContractorName, got.ContractorPhone, got.Floors, got.Stage, state)
	return err
}

func (r *houseRepository) AIReading(ctx context.Context) ([]model.House, error) {
	// kèm hồ sơ nháp / trả lại của app AI đọc lỗi trong 7 ngày: khởi động lại thì đọc lại (19/12/2026: Gemini hết
	// tiền 402, hồ sơ kẹt "AI lỗi" không có tên, SĐT nhà thầu)
	return r.listWhere(ctx, `h.ai_state = 'dang_doc' OR (h.ai_state = 'loi' AND h.status IN ('nhap', 'tra_lai')
		AND h.source <> 'inbox' AND h.updated_at > NOW() - INTERVAL '7 days')`)
}

func (r *houseRepository) DriveQueue(ctx context.Context) ([]model.House, error) {
	return r.listWhere(ctx, `h.drive = 'cho'`)
}

func (r *houseRepository) listWhere(ctx context.Context, cond string) ([]model.House, error) {
	rows, err := r.db.Query(ctx, `SELECT `+houseCols+houseFrom+`WHERE `+cond+` ORDER BY h.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.House{}
	for rows.Next() {
		h, err := scanHouse(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *h)
	}
	return out, rows.Err()
}

func (r *houseRepository) SetDrive(ctx context.Context, id int64, folder string) error {
	_, err := r.db.Exec(ctx, `UPDATE houses SET drive = $2 WHERE id = $1 AND drive = 'cho'`, id, folder)
	return err
}

func (r *houseRepository) CTVMoney(ctx context.Context, ctvID int64) (model.Money, error) {
	var m model.Money
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount) FILTER (WHERE status = 'da_chi'), 0),
			COALESCE(SUM(amount) FILTER (WHERE status = 'da_duyet' AND `+Payable+`), 0),
			COUNT(*) FILTER (WHERE status = 'da_duyet' AND `+Payable+`),
			COALESCE(SUM(amount) FILTER (WHERE status = 'cho_duyet'), 0)
		FROM houses h WHERE ctv_id = $1`, ctvID).Scan(&m.Paid, &m.Owed, &m.Approved, &m.Reviewing)
	if err != nil {
		return m, err
	}
	var pend, paid int64
	err = r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(a.amount) FILTER (WHERE a.batch_id IS NULL), 0),
			COALESCE(SUM(a.amount) FILTER (WHERE b.status = 'da_chi'), 0)
		FROM adjustments a LEFT JOIN batches b ON b.id = a.batch_id WHERE a.ctv_id = $1`, ctvID).Scan(&pend, &paid)
	m.Owed += pend
	m.Paid += paid
	return m, err
}

func (r *houseRepository) CTVTodo(ctx context.Context, ctvID int64) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM houses WHERE ctv_id = $1 AND status IN ('nhap', 'tra_lai')`, ctvID).Scan(&n)
	return n, err
}

func (r *houseRepository) CTVStatusCounts(ctx context.Context, ctvID int64) (map[string]int, error) {
	return r.CountByStatus(ctx, HouseFilter{CTVID: ctvID})
}

func (r *houseRepository) CTVSummaries(ctx context.Context, ids []int64) (map[int64]CTVSummary, error) {
	out := map[int64]CTVSummary{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `SELECT u.id, u.name, h.status, COUNT(h.id) FROM users u LEFT JOIN houses h ON h.ctv_id = u.id
		WHERE u.id = ANY($1) GROUP BY u.id, u.name, h.status`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		var status *string
		var n int
		if err := rows.Scan(&id, &name, &status, &n); err != nil {
			return nil, err
		}
		s, ok := out[id]
		if !ok {
			s = CTVSummary{Name: name, Counts: map[string]int{}}
		}
		if status != nil {
			s.Counts[*status] = n
		}
		out[id] = s
	}
	return out, rows.Err()
}

// HouseIDQuery: ô tìm kiếm là mã hồ sơ? Nhận "2229", "#2229", "HS-02229", "HS2229", "hs 2229" (bỏ khoảng trắng,
// dấu chấm / gạch, "#" và tiền tố "HS" không phân biệt hoa thường). Chữ khác (địa chỉ...) trả false.
func HouseIDQuery(q string) (int64, bool) {
	s := strings.TrimPrefix(spacesRE.ReplaceAllString(strings.TrimSpace(q), ""), "#")
	if len(s) >= 2 && strings.EqualFold(s[:2], "HS") {
		s = strings.TrimPrefix(s[2:], "#")
	}
	if s == "" || len(s) > 9 {
		return 0, false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}
