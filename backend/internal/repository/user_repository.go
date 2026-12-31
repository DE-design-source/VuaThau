package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/province"
)

// CTVRow: 1 CTV trong danh sách quản lý, kèm số liệu hồ sơ và tiền.
type CTVRow struct {
	ID        int64      `json:"id"`
	Username  string     `json:"username"`
	Name      string     `json:"name"`
	Email     string     `json:"email"`
	Locked    int        `json:"locked"`
	CreatedAt time.Time  `json:"created_at"`
	Houses    int        `json:"houses"`
	Waiting   int        `json:"waiting"`
	Approved  int        `json:"approved"`
	Paid      int64      `json:"paid"`
	Owed      int64      `json:"owed"`
	LastAt    *time.Time `json:"last_at"`
	Bank      string     `json:"bank"`        // "Ngân hàng · Số TK · CHỦ TK"; danh sách trả số TK đã che (••••9152), xem service
	Region    string     `json:"region"`      // mã tỉnh: admin chọn, không thì tỉnh CTV chụp nhiều nhất, không thì theo địa chỉ ('' = chưa rõ)
	RegionAut bool       `json:"region_auto"` // Region là tự tính (admin chưa chọn)
	RegionSrc string     `json:"region_src"`  // nguồn Region: "admin" | "cong_trinh" (tỉnh chụp nhiều nhất) | "dia_chi" (đoán từ địa chỉ) | ""
	Kind      string     `json:"kind"`        // chức năng / loại CTV
	Note      string     `json:"note"`        // ghi chú nội bộ của admin
	Address   string     `json:"address"`     // địa chỉ: bên Messenger / form tuyển, không thì công trình gần nhất, khu vực
	Recent    int        `json:"recent"`      // hồ sơ gửi trong ActiveDays ngày
	Active    bool       `json:"active"`      // tích cực: Recent >= ActiveHouses
	Appraiser bool       `json:"appraiser"`   // có quyền thẩm định (app, góp ý 16/12/2026)
	Phone     string     `json:"phone"`       // SĐT gọi được: tên đăng nhập nếu là SĐT, không thì SĐT bên Messenger ('' = chưa có)
	Messenger bool       `json:"messenger"`   // CTV đã ghép với người gửi bên Messenger
	InboxTel  string     `json:"-"`           // SĐT bên Messenger (thô), service chuẩn hoá vào Phone
	Switched  bool       `json:"switched"`    // đã chuyển sang nhà thầu (vẫn hiện vì còn hồ sơ / tiền CTV); app, web cũ bỏ qua được
}

// CTV tích cực (góp ý 21/11/2026): từ ActiveHouses công trình trong ActiveDays ngày gần nhất; còn lại là "đã đăng ký".
const (
	ActiveHouses = 10
	ActiveDays   = 30
)

// CTVFilter: bộ lọc danh sách CTV. Region: mã tỉnh, "-" = chưa rõ khu vực. Bank: "co" | "chua".
// Status: "tich_cuc" | "dang_ky" (xem ActiveHouses). From, To: ngày đăng ký (users.created_at) trong [From, To).
type CTVFilter struct {
	Q, Region, Kind, Bank, Status string
	From, To                      *time.Time
}

// InboxCTV: CTV có liên kết Messenger và các ô có thể điền từ Messenger.
type InboxCTV struct {
	ID                                 int64
	Login, Contact, Region, Note, Bank string
}

// CTVProfile: khu vực, chức năng, ghi chú của 1 CTV (admin sửa). RegionAuto: tỉnh tự tính (gợi ý khi chưa chọn).
type CTVProfile struct {
	Region     string `json:"region"`
	RegionAuto string `json:"region_auto"`
	Kind       string `json:"kind"`
	Note       string `json:"note"`
}

type UserRepository interface {
	GetByID(ctx context.Context, id int64) (*model.User, error)
	// SwitchedCTV: tài khoản đã chuyển sang nhà thầu còn lịch sử CTV (hồ sơ đã gửi, thưởng / trừ), xem switchedCTVSQL
	SwitchedCTV(ctx context.Context, id int64) (bool, error)
	ByInboxContact(ctx context.Context, contact string) (*model.User, error)
	SetInboxContact(ctx context.Context, id int64, contact string) error
	// ClearInboxContact: gỡ ghép Messenger khỏi tài khoản đã xoá
	ClearInboxContact(ctx context.Context, id int64) error

	UpdateBank(ctx context.Context, id int64, bank string) error
	// UpdatePassword đổi mật khẩu và tăng token_version (token cũ hết hiệu lực).
	UpdatePassword(ctx context.Context, id int64, hash string) error
	// SetLocked khoá / mở khoá và tăng token_version.
	SetLocked(ctx context.Context, id int64, locked int) error
	// SetAppraiser bật / tắt quyền thẩm định của 1 CTV (ErrNotFound: không phải CTV).
	SetAppraiser(ctx context.Context, id int64, on bool) error
	// Anonymize: CTV tự xoá tài khoản. Xoá tên, SĐT, email, Google, ngân hàng; hồ sơ, phiếu chi giữ lại.
	Anonymize(ctx context.Context, id int64, hash string) error

	ListStaff(ctx context.Context, roles []string) ([]model.User, error)
	// ListAppraisers: CTV có quyền thẩm định (trang Nhân viên)
	ListAppraisers(ctx context.Context) ([]model.User, error)
	// SamePhone: các tài khoản khác (mọi vai trò) cùng tên đăng nhập login, trừ tài khoản except (1 SĐT nhiều vai trò)
	SamePhone(ctx context.Context, login string, except int64) ([]model.User, error)
	ListCTVs(ctx context.Context, f CTVFilter, limit, offset int) ([]CTVRow, int, error)
	// CTVFacets: số CTV theo khu vực (mã tỉnh, '' = chưa rõ) và theo chức năng, cho ô lọc.
	CTVFacets(ctx context.Context) (regions, kinds map[string]int, err error)
	Profile(ctx context.Context, id int64) (*CTVProfile, error)
	SetProfile(ctx context.Context, id int64, region, kind, note string) error
	// InboxCTVs: CTV đã ghép với người gửi bên Messenger (để đồng bộ thông tin).
	InboxCTVs(ctx context.Context) ([]InboxCTV, error)
	// SetInboxInfo: lưu bản thông tin Messenger (JSON) của CTV.
	SetInboxInfo(ctx context.Context, id int64, info []byte) error
	// FillProfileIfEmpty: điền khu vực / ghi chú khi ô đó còn trống (không ghi đè admin).
	FillProfileIfEmpty(ctx context.Context, id int64, region, note string) error
	// InboxInfo: bản thông tin Messenger đã lưu (nil nếu chưa có) + lúc đồng bộ.
	InboxInfo(ctx context.Context, id int64) ([]byte, *time.Time, error)
	// SetLogin: đổi tên đăng nhập CTV (SĐT). Trùng người khác: ErrDuplicate.
	SetLogin(ctx context.Context, id int64, login string) error
	CountCTVs(ctx context.Context) (int, error)
	CountNewCTVs(ctx context.Context, from, to time.Time) (int, error)
	// CountDeletedCTVs: số tài khoản CTV đã tự xoá (vẫn có trong danh sách /ctvs, không tính ở Công trình / Bản đồ).
	CountDeletedCTVs(ctx context.Context) (int, error)
	// RegionValues: các giá trị cột users.region khác rỗng đang có (mã tỉnh, hoặc tên tỉnh app cũ lưu thẳng).
	RegionValues(ctx context.Context) ([]string, error)
	// RenameRegion: đổi mọi users.region = from thành to. Trả số dòng đã đổi.
	RenameRegion(ctx context.Context, from, to string) (int64, error)
}

func (r *userRepository) CountDeletedCTVs(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role = 'ctv' AND locked = $1`, model.LockedDeleted).Scan(&n)
	return n, err
}

func (r *userRepository) RegionValues(ctx context.Context) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT DISTINCT region FROM users WHERE region <> '' ORDER BY region`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *userRepository) RenameRegion(ctx context.Context, from, to string) (int64, error) {
	tag, err := r.db.Exec(ctx, `UPDATE users SET region = $2 WHERE region = $1`, from, to)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

type userRepository struct {
	db *pgxpool.Pool
}

func NewUserRepository(db *pgxpool.Pool) UserRepository {
	return &userRepository{db: db}
}

const userCols = `id, username, name, role, COALESCE(email, ''), bank, locked, COALESCE(google_sub, ''), token_version,
	password_hash, created_at, updated_at, appraiser`

func scanUser(row pgx.Row) (*model.User, error) {
	var u model.User
	err := row.Scan(&u.ID, &u.Username, &u.Name, &u.Role, &u.Email, &u.Bank, &u.Locked, &u.GoogleSub, &u.TokenVersion,
		&u.PasswordHash, &u.CreatedAt, &u.UpdatedAt, &u.Appraiser)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *userRepository) GetByID(ctx context.Context, id int64) (*model.User, error) {
	return scanUser(r.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

// ByInboxContact: CTV đã ghép với liên hệ Messenger (contacts.id bên dezon-inbox).
func (r *userRepository) ByInboxContact(ctx context.Context, contact string) (*model.User, error) {
	return scanUser(r.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE inbox_contact = $1`, contact))
}

func (r *userRepository) ClearInboxContact(ctx context.Context, id int64) error {
	return r.exec(ctx, `UPDATE users SET inbox_contact = NULL WHERE id = $1`, id)
}

func (r *userRepository) SetInboxContact(ctx context.Context, id int64, contact string) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET inbox_contact = $2 WHERE id = $1`, id, contact)
	if pgErrCode(err) == pgUniqueViolation {
		return ErrDuplicate
	}
	return err
}

func (r *userRepository) many(ctx context.Context, q string, args ...any) ([]model.User, error) {
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := make([]model.User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, *u)
	}
	return users, rows.Err()
}

func (r *userRepository) exec(ctx context.Context, q string, args ...any) error {
	tag, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *userRepository) UpdateBank(ctx context.Context, id int64, bank string) error {
	return r.exec(ctx, `UPDATE users SET bank = $2 WHERE id = $1`, id, bank)
}

func (r *userRepository) UpdatePassword(ctx context.Context, id int64, hash string) error {
	return r.exec(ctx, `UPDATE users SET password_hash = $2, token_version = token_version + 1 WHERE id = $1`, id, hash)
}

func (r *userRepository) SetLocked(ctx context.Context, id int64, locked int) error {
	return r.exec(ctx, `UPDATE users SET locked = $2, token_version = token_version + 1 WHERE id = $1`, id, locked)
}

func (r *userRepository) SetAppraiser(ctx context.Context, id int64, on bool) error {
	return r.exec(ctx, `UPDATE users SET appraiser = $2, updated_at = NOW() WHERE id = $1 AND role = 'ctv'`, id, on)
}

func (r *userRepository) Anonymize(ctx context.Context, id int64, hash string) error {
	// ghi dấu SĐT đã xoá (deleted_phones, migration 028) trước khi đổi tên đăng nhập: đồng bộ Lark không tạo lại;
	// dấu theo vai trò ("ctv:<SĐT>", 31/12/2026): xoá tài khoản CTV không chặn tài khoản nhà thầu cùng số
	// CTV ghép Messenger: gỡ ghép để hồ sơ gửi sau này không vào tài khoản đã xoá, ghi dấu cả mã khách để đọc lùi
	// bản ghi cũ không tạo lại tài khoản (DeletedSince)
	// nhà thầu: bỏ SĐT phụ (công trình CTV ghi số đó không còn hiện cho tài khoản đã xoá)
	// nhà thầu: xoá tên công ty, nhãn in ảnh; dòng tự đăng ký trong app (contractors "app-<SĐT>") bỏ tên, SĐT, ghi chú
	return r.exec(ctx, `
		WITH mark AS (
			INSERT INTO deleted_phones (phone_hash) SELECT encode(sha256(convert_to(role || ':' || k, 'UTF8')), 'hex')
			FROM users, unnest(ARRAY[username, inbox_contact]) k WHERE id = $1 AND k IS NOT NULL
			ON CONFLICT (phone_hash) DO UPDATE SET deleted_at = NOW()
		), alt AS (
			UPDATE nt_profiles SET alt_phones = '{}', company = '', brand = '', logo_sha = '', updated_at = NOW() WHERE user_id = $1
		), reg AS (
			UPDATE contractors SET name = $6, contact = '', phone = '', email = '', note = '', verified = false,
				lark_record = 'xoa-u' || id_of.id, updated_at = NOW()
			FROM (SELECT id, username, role FROM users WHERE id = $1) id_of
			WHERE lark_record = 'app-' || id_of.username AND id_of.role = 'nhathau'
		)
		UPDATE users SET name = CASE WHEN role = 'nhathau' THEN $6 ELSE $2 END, username = $3, email = NULL, google_sub = NULL,
			bank = '', inbox_contact = NULL, inbox_info = NULL, inbox_at = NULL, note = '', region = '',
			password_hash = $4, locked = $5, token_version = token_version + 1
		WHERE id = $1`,
		id, fmt.Sprintf("CTV đã xoá #%d", id), fmt.Sprintf("xoa-%d", id), hash, model.LockedDeleted, fmt.Sprintf("Nhà thầu đã xoá #%d", id))
}

func (r *userRepository) ListStaff(ctx context.Context, roles []string) ([]model.User, error) {
	return r.many(ctx, `SELECT `+userCols+` FROM users WHERE role = ANY($1) ORDER BY role, name`, roles)
}

func (r *userRepository) SamePhone(ctx context.Context, login string, except int64) ([]model.User, error) {
	return r.many(ctx, `SELECT `+userCols+` FROM users WHERE username = $1 AND id <> $2 ORDER BY id`, login, except)
}

func (r *userRepository) ListAppraisers(ctx context.Context) ([]model.User, error) {
	return r.many(ctx, `SELECT `+userCols+` FROM users WHERE role = 'ctv' AND appraiser AND locked <> 2 ORDER BY name`)
}

// Tiền thưởng/trừ: đã trả (nằm trong phiếu chi chưa huỷ) và chờ trả (chưa vào phiếu nào).
const (
	adjPaidSQL = `COALESCE((SELECT SUM(a.amount) FROM adjustments a JOIN batches b ON b.id = a.batch_id
		WHERE a.ctv_id = u.id AND b.status = 'da_chi'), 0)`
	adjPendSQL = `COALESCE((SELECT SUM(a.amount) FROM adjustments a WHERE a.ctv_id = u.id AND a.batch_id IS NULL), 0)`
)

// autoRegionSQL: tỉnh CTV (cột ctv) chụp nhiều công trình nhất (hồ sơ đã gửi, không tính bị từ chối); hoà thì tỉnh mới hơn.
func autoRegionSQL(ctv string) string {
	return `(SELECT h.province FROM houses h WHERE h.ctv_id = ` + ctv + ` AND COALESCE(h.province, '') <> ''
		AND h.status NOT IN ('nhap', 'tu_choi') GROUP BY h.province ORDER BY COUNT(*) DESC, MAX(h.id) DESC LIMIT 1)`
}

// switchedCTVSQL: tài khoản (cột id) đã chuyển sang nhà thầu mà còn lịch sử CTV (hồ sơ đã gửi, khoản thưởng / trừ):
// admin, kế toán vẫn cần tra tiền đã chi của họ ở trang CTV.
func switchedCTVSQL(id string) string {
	return `(EXISTS (SELECT 1 FROM houses h WHERE h.ctv_id = ` + id + ` AND h.status <> 'nhap')
		OR EXISTS (SELECT 1 FROM adjustments a WHERE a.ctv_id = ` + id + `))`
}

// ctvBase: bảng tạm c0 = CTV kèm khu vực admin chọn / tự tính theo công trình (reg0), cờ admin đã chọn (manual), địa chỉ.
// Gồm cả người đã chuyển sang nhà thầu còn lịch sử CTV (switched = true).
var ctvBase = `c0 AS (
	SELECT u.id, u.username, u.name, COALESCE(u.email, '') AS email, u.locked, u.created_at, u.bank, u.kind, u.note,
		u.region <> '' AS manual, COALESCE(NULLIF(u.region, ''), ` + autoRegionSQL("u.id") + `, '') AS reg0,
		COALESCE(NULLIF(u.inbox_info->'fields'->>'dia_chi', ''),
			(SELECT h.address FROM houses h WHERE h.ctv_id = u.id AND h.address <> '' AND h.status NOT IN ('nhap', 'tu_choi')
				ORDER BY h.submitted_at DESC NULLS LAST, h.id DESC LIMIT 1),
			NULLIF(u.inbox_info->'fields'->>'khu_vuc', ''), '') AS addr,
		(SELECT COUNT(*) FROM houses h WHERE h.ctv_id = u.id AND h.status NOT IN ('nhap', 'tu_choi')
			AND h.submitted_at >= NOW() - make_interval(days => ` + fmt.Sprint(ActiveDays) + `))::int AS recent,
		u.inbox_contact IS NOT NULL AS messenger, COALESCE(u.inbox_info->>'phone', '') AS inbox_tel, u.role <> 'ctv' AS switched, u.appraiser
	FROM users u WHERE u.role = 'ctv' OR (u.role = 'nhathau' AND ` + switchedCTVSQL("u.id") + `))`

// ctvCTE: bảng tạm c = c0 + khu vực đang dùng (reg): admin chọn, không thì tỉnh chụp nhiều nhất, không thì tỉnh đoán
// từ địa chỉ (góp ý #61; $p = mảng id CTV, $p+1 = mảng mã tỉnh tương ứng, xem addrRegions); by_addr: reg đoán từ địa chỉ.
func ctvCTE(p int) string {
	return `WITH ` + ctvBase + `, c AS (
	SELECT c0.*, CASE WHEN c0.reg0 <> '' THEN c0.reg0 ELSE COALESCE(g.code, '') END AS reg,
		c0.reg0 = '' AND COALESCE(g.code, '') <> '' AS by_addr
	FROM c0 LEFT JOIN unnest($` + fmt.Sprint(p) + `::bigint[], $` + fmt.Sprint(p+1) + `::text[]) AS g(id, code) ON g.id = c0.id) `
}

// addrRegions: tỉnh đoán từ địa chỉ (province.Guess: "Đà Lạt", "quận 12", "Biên Hòa"...) cho các CTV chưa có khu vực.
// Địa chỉ gõ tự do, có dấu / không dấu nên đoán bằng Go rồi đưa vào SQL dạng 2 mảng.
func (r *userRepository) addrRegions(ctx context.Context) ([]int64, []string, error) {
	rows, err := r.db.Query(ctx, `WITH `+ctvBase+` SELECT id, addr FROM c0 WHERE reg0 = '' AND addr <> ''`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ids, codes := []int64{}, []string{}
	for rows.Next() {
		var id int64
		var addr string
		if err := rows.Scan(&id, &addr); err != nil {
			return nil, nil, err
		}
		if p := province.Guess(addr); p != nil {
			ids, codes = append(ids, id), append(codes, p.Code)
		}
	}
	return ids, codes, rows.Err()
}

func (r *userRepository) ListCTVs(ctx context.Context, f CTVFilter, limit, offset int) ([]CTVRow, int, error) {
	where := `($1 = '' OR ` + foldSQL(`c.name || E'\n' || c.email || E'\n' || c.note || E'\n' || c.addr`) + ` LIKE '%' || $1 || '%'
		OR c.username LIKE $2 OR ` + phoneSQL("c.username") + ` LIKE $2 OR ` + phoneSQL("c.inbox_tel") + ` LIKE $2)
		AND ($3 = '' OR c.reg = $3 OR ($3 = '-' AND c.reg = ''))
		AND ($4 = '' OR c.kind = $4)
		AND ($5 = '' OR ($5 = 'co') = (c.bank <> ''))
		AND ($6 = '' OR ($6 = 'tich_cuc') = (c.recent >= ` + fmt.Sprint(ActiveHouses) + `))
		AND ($7::timestamptz IS NULL OR c.created_at >= $7) AND ($8::timestamptz IS NULL OR c.created_at < $8)`
	q := f.Q
	// SĐT (từ 3 chữ số, +84 / 84 / 0, có dấu cách): so với SĐT đã chuẩn hoá như ô tìm trang Hồ sơ (phonePattern).
	// Không phải SĐT: so tên đăng nhập như cũ (bỏ dấu cách, chấm, gạch).
	phone, isPhone := phonePattern(q)
	if !isPhone {
		digits := spacesRE.ReplaceAllString(q, "")
		if digits == "" {
			digits = q
		}
		phone = "%" + likeEsc(digits) + "%"
	}
	ids, codes, err := r.addrRegions(ctx)
	if err != nil {
		return nil, 0, err
	}
	args := []any{likeEsc(foldVN(q)), phone, f.Region, f.Kind, f.Bank, f.Status, f.From, f.To, ids, codes}
	var found int
	if err := r.db.QueryRow(ctx, ctvCTE(9)+`SELECT COUNT(*) FROM c WHERE `+where, args...).Scan(&found); err != nil {
		return nil, 0, err
	}
	paid := strings.ReplaceAll(adjPaidSQL, "u.id", "c.id")
	pend := strings.ReplaceAll(adjPendSQL, "u.id", "c.id")
	rows, err := r.db.Query(ctx, ctvCTE(9)+`
		SELECT c.id, c.username, c.name, c.email, c.locked, c.created_at, COUNT(h.id),
			COUNT(h.id) FILTER (WHERE h.status = 'cho_duyet'), COUNT(h.id) FILTER (WHERE h.status = 'da_duyet' AND `+Payable+`),
			COALESCE(SUM(h.amount) FILTER (WHERE h.status = 'da_chi'), 0) + `+paid+`,
			COALESCE(SUM(h.amount) FILTER (WHERE h.status = 'da_duyet' AND `+Payable+`), 0) + `+pend+`,
			MAX(h.created_at), c.bank, c.reg, c.manual, c.by_addr, c.kind, c.note, c.addr, c.recent, c.messenger, c.inbox_tel, c.switched, c.appraiser
		FROM c LEFT JOIN houses h ON h.ctv_id = c.id
		WHERE `+where+`
		GROUP BY c.id, c.username, c.name, c.email, c.locked, c.created_at, c.bank, c.reg, c.manual, c.by_addr, c.kind, c.note,
			c.addr, c.recent, c.messenger, c.inbox_tel, c.switched, c.appraiser
		ORDER BY c.created_at DESC, c.id DESC -- mới đăng ký lên trước (góp ý 01/12/2026)
		LIMIT $11 OFFSET $12`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]CTVRow, 0)
	for rows.Next() {
		var c CTVRow
		var manual, byAddr bool
		if err := rows.Scan(&c.ID, &c.Username, &c.Name, &c.Email, &c.Locked, &c.CreatedAt, &c.Houses, &c.Waiting,
			&c.Approved, &c.Paid, &c.Owed, &c.LastAt, &c.Bank, &c.Region, &manual, &byAddr, &c.Kind, &c.Note, &c.Address, &c.Recent,
			&c.Messenger, &c.InboxTel, &c.Switched, &c.Appraiser); err != nil {
			return nil, 0, err
		}
		c.Active = c.Recent >= ActiveHouses
		c.RegionAut = !manual && c.Region != ""
		switch {
		case manual:
			c.RegionSrc = "admin"
		case byAddr:
			c.RegionSrc = "dia_chi"
		case c.Region != "":
			c.RegionSrc = "cong_trinh"
		}
		out = append(out, c)
	}
	return out, found, rows.Err()
}

func (r *userRepository) CTVFacets(ctx context.Context) (map[string]int, map[string]int, error) {
	count := func(q string, args ...any) (map[string]int, error) {
		rows, err := r.db.Query(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		m := map[string]int{}
		for rows.Next() {
			var k string
			var n int
			if err := rows.Scan(&k, &n); err != nil {
				return nil, err
			}
			m[k] = n
		}
		return m, rows.Err()
	}
	ids, codes, err := r.addrRegions(ctx)
	if err != nil {
		return nil, nil, err
	}
	regions, err := count(ctvCTE(1)+`SELECT reg, COUNT(*) FROM c GROUP BY reg`, ids, codes)
	if err != nil {
		return nil, nil, err
	}
	kinds, err := count(`SELECT kind, COUNT(*) FROM users u WHERE u.role = 'ctv' OR (u.role = 'nhathau' AND ` + switchedCTVSQL("u.id") + `) GROUP BY kind`)
	return regions, kinds, err
}

func (r *userRepository) Profile(ctx context.Context, id int64) (*CTVProfile, error) {
	var p CTVProfile
	err := r.db.QueryRow(ctx, `SELECT u.region, COALESCE(`+autoRegionSQL("u.id")+`, ''), u.kind, u.note
		FROM users u WHERE u.id = $1`, id).Scan(&p.Region, &p.RegionAuto, &p.Kind, &p.Note)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *userRepository) InboxCTVs(ctx context.Context) ([]InboxCTV, error) {
	rows, err := r.db.Query(ctx, `SELECT id, username, inbox_contact, region, note, bank FROM users
		WHERE role = 'ctv' AND inbox_contact IS NOT NULL AND locked < 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InboxCTV{}
	for rows.Next() {
		var c InboxCTV
		if err := rows.Scan(&c.ID, &c.Login, &c.Contact, &c.Region, &c.Note, &c.Bank); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *userRepository) SetInboxInfo(ctx context.Context, id int64, info []byte) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET inbox_info = $2, inbox_at = NOW() WHERE id = $1`, id, info)
	return err
}

func (r *userRepository) FillProfileIfEmpty(ctx context.Context, id int64, region, note string) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET
		region = CASE WHEN region = '' THEN $2 ELSE region END,
		note = CASE WHEN note = '' THEN $3 ELSE note END
		WHERE id = $1`, id, region, note)
	return err
}

func (r *userRepository) InboxInfo(ctx context.Context, id int64) ([]byte, *time.Time, error) {
	var b []byte
	var at *time.Time
	err := r.db.QueryRow(ctx, `SELECT inbox_info, inbox_at FROM users WHERE id = $1`, id).Scan(&b, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	return b, at, err
}

func (r *userRepository) SetLogin(ctx context.Context, id int64, login string) error {
	// đổi SĐT (gán nhầm số người khác): phiên đang mở bằng số cũ hết hiệu lực
	err := r.exec(ctx, `UPDATE users SET username = $2, token_version = token_version + 1 WHERE id = $1 AND role = 'ctv'`, id, login)
	if pgErrCode(err) == pgUniqueViolation {
		return ErrDuplicate
	}
	return err
}

func (r *userRepository) SetProfile(ctx context.Context, id int64, region, kind, note string) error {
	return r.exec(ctx, `UPDATE users SET region = $2, kind = $3, note = $4 WHERE id = $1 AND role = 'ctv'`, id, region, kind, note)
}

func (r *userRepository) CountCTVs(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role = 'ctv' AND locked < 2`).Scan(&n)
	return n, err
}

func (r *userRepository) CountNewCTVs(ctx context.Context, from, to time.Time) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role = 'ctv' AND created_at >= $1 AND created_at < $2`,
		from, to).Scan(&n)
	return n, err
}

func (r *userRepository) SwitchedCTV(ctx context.Context, id int64) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users u WHERE u.id = $1 AND u.role = 'nhathau' AND `+switchedCTVSQL("u.id")+`)`, id).Scan(&ok)
	return ok, err
}
