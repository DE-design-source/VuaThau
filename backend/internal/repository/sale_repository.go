package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Trang sale: chỉ công trình thật (đã gửi duyệt, không bị từ chối), chỉ thông tin công trình + nhà thầu.
// KHÔNG join bảng users, KHÔNG lấy tiền: sale không được thấy CTV và tiền.
const saleVisible = `h.status IN ('cho_duyet', 'tra_lai', 'da_duyet', 'da_chi')`

// saleApproved: tài khoản sale chỉ thấy công trình đã duyệt (phân quyền v0.5); bản đồ công khai, bản đồ CTV vẫn dùng saleVisible.
const saleApproved = `h.status IN ('da_duyet', 'da_chi')`

// SalePoint: 1 công trình trên bản đồ sale.
type SalePoint struct {
	ID         int64     `json:"id"`
	Lat        float64   `json:"lat"`
	Lng        float64   `json:"lng"`
	Address    string    `json:"address"`
	Contractor string    `json:"contractor"`
	Stage      string    `json:"stage"`
	Province   string    `json:"province"`
	Approx     bool      `json:"approx"` // vị trí gần đúng (tra từ địa chỉ)
	CTVID      int64     `json:"-"`
	CTVName    string    `json:"ctv_name"` // chỉ tên CTV (sale lọc theo CTV); không SĐT, tiền, ngân hàng
	At         time.Time `json:"at"`
	LastAt     time.Time `json:"last_at"`             // lần chụp gần nhất ở công trình này (service điền)
	CoverID    *int64    `json:"cover_id"`            // hình đại diện: ảnh đầu của lần chụp gần nhất (service điền)
	CoverURL   string    `json:"cover_url,omitempty"` // bản đồ công khai: link ảnh đại diện có chữ ký (không cần đăng nhập)
	// Kind, Floors (0 = chưa rõ), Ward: như MapPoint. FoundAt: lần chụp sớm nhất của công trình (service điền).
	Kind    string    `json:"kind"`
	Floors  int       `json:"floors"`
	Ward    string    `json:"ward"`
	FoundAt time.Time `json:"found_at"`
	// Verified: hồ sơ đã được admin duyệt (da_duyet, da_chi). Không kèm tiền.
	Verified bool `json:"verified"`
	// ContractorKey: khoá trang Nhà thầu như MapPoint (service chuẩn hoá); bản đồ công khai bỏ trống (là SĐT nhà thầu)
	ContractorKey string `json:"contractor_key,omitempty"`
}

// SaleCTV: 1 CTV trong ô lọc của sale: chỉ tên và số công trình.
type SaleCTV struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Total int    `json:"total"`
}

// SaleProject: 1 dự án (công trình) trong danh sách / chi tiết của sale.
type SaleProject struct {
	ID              int64     `json:"id"`
	Address         string    `json:"address"`
	Lat             *float64  `json:"lat"`
	Lng             *float64  `json:"lng"`
	Province        string    `json:"province"`
	ProvinceName    string    `json:"province_name"`
	Floors          *int      `json:"floors"`
	Stage           string    `json:"stage"`
	ContractorName  string    `json:"contractor_name"`
	ContractorPhone string    `json:"contractor_phone"`
	At              time.Time `json:"at"`
	CoverID         *int64    `json:"cover_id"`
	Photos          int       `json:"photos"`
	Appraised       bool      `json:"appraised,omitempty"` // CTV thẩm định: mình đã lưu phiếu (app, mục Thẩm định)
	// Dist: mét từ vị trí thẩm định viên tới công trình, chỉ khi quét quanh tôi (SaleFilter.Near)
	Dist *int `json:"dist,omitempty"`
}

// SaleNear: quét công trình quanh 1 vị trí (app, mục Thẩm định, 25/12/2026): toạ độ GPS trên ảnh, trong M mét.
type SaleNear struct {
	Lat, Lng float64
	M        int
}

// distSQL: mét từ (lat, lng) tới toạ độ GPS của công trình (haversine). Số đã qua ParseFloat nên ghi thẳng vào câu.
func (n SaleNear) distSQL() string {
	return fmt.Sprintf(`(6371000 * 2 * asin(sqrt(least(1, power(sin(radians(h.lat - %[1]f) / 2), 2) + `+
		`cos(radians(%[1]f)) * cos(radians(h.lat)) * power(sin(radians(h.lng - %[2]f) / 2), 2)))))`, n.Lat, n.Lng)
}

// SaleFilter: lọc danh sách dự án của sale.
type SaleFilter struct {
	Q          string // địa chỉ, nhà thầu, SĐT nhà thầu, mã
	Province   string
	Contractor string // khoá nhà thầu (Contractor.Key)
	CTVID      int64  // chỉ công trình của 1 CTV (bản đồ sale)
	Approved   bool   // chỉ công trình đã duyệt (tài khoản sale)
	// ScoredBy > 0: mục Thẩm định trên app lọc theo phiếu của người này (25/12/2026): Scored "da" đã chấm, "chua" chưa chấm
	ScoredBy int64
	Scored   string
	Near     *SaleNear // có: chỉ công trình trong bán kính, gần nhất trước
}

// Contractor: 1 nhà thầu gộp từ các công trình.
type Contractor struct {
	Key       string    `json:"key"`
	Name      string    `json:"name"`
	Phone     string    `json:"phone"`
	Total     int       `json:"total"`
	Provinces []string  `json:"provinces"`
	Last      time.Time `json:"last"`
	Stages    []string  `json:"stages"` // giai đoạn các công trình (bộ lọc công trình ở trang Nhà thầu)
	Kinds     []string  `json:"kinds"`  // loại công trình (mã houses.kind)
	// Appraised: có công trình đã được thẩm định viên chấm (nhà thầu đó có nhãn Đã thẩm định, slide 29/12/2026)
	Appraised bool `json:"appraised"`
}

func (f SaleFilter) where() (string, []any) {
	vis := saleVisible
	// Chưa chấm (25/12/2026): như web Thẩm định, chỉ hồ sơ admin đã duyệt chưa có phiếu
	if f.Approved || (f.ScoredBy > 0 && f.Scored == "chua") {
		vis = saleApproved
	}
	w, args := []string{vis}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		w = append(w, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args))))
	}
	if f.Province != "" {
		add("h.province = ?", f.Province)
	}
	if f.CTVID > 0 {
		add("h.ctv_id = ?", f.CTVID)
	}
	if f.ScoredBy > 0 && (f.Scored == "da" || f.Scored == "chua") {
		not := ""
		if f.Scored == "chua" {
			not = "NOT "
		}
		add(not+"EXISTS (SELECT 1 FROM house_appraisals a WHERE a.house_id = h.id AND a.user_id = ?)", f.ScoredBy)
	}
	if n := f.Near; n != nil {
		// khung vuông quanh điểm trước (dùng được index lat), rồi khoảng cách thật
		dLat := float64(n.M) / 111000
		w = append(w, fmt.Sprintf("h.lat BETWEEN %f AND %f AND h.lng IS NOT NULL", n.Lat-dLat, n.Lat+dLat),
			fmt.Sprintf("%s <= %d", n.distSQL(), n.M))
	}
	if f.Contractor != "" { // link cũ còn khoá dạng 84...
		add(saleContractorKey+" = ?", phone84RE.ReplaceAllString(f.Contractor, "0$1"))
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		args = append(args, textPattern(q))
		cond := fmt.Sprintf("(%[1]s LIKE $%[3]d OR %[2]s LIKE $%[3]d", foldSQL("h.address"), foldSQL("h.contractor_name"), len(args))
		if p, ok := phonePattern(q); ok {
			args = append(args, p)
			cond += fmt.Sprintf(" OR %s LIKE $%d", phoneSQL("h.contractor_phone"), len(args))
		}
		// mã dự án: 12, #12, HS-00012, HS12 (như trang Hồ sơ)
		if id, ok := HouseIDQuery(q); ok {
			args = append(args, id)
			cond += fmt.Sprintf(" OR h.id = $%d", len(args))
		}
		w = append(w, cond+")")
	}
	return strings.Join(w, " AND "), args
}

// saleContractorKey: khoá gộp nhà thầu (SĐT chỉ chữ số, +84 / 84 đổi về 0; không có thì "ten:" + tên viết thường).
// Đổi biểu thức thì đổi cả index ở migration 041.
var saleContractorKey = `COALESCE(NULLIF(` + phoneSQL("h.contractor_phone") + `, ''), 'ten:' || lower(btrim(h.contractor_name)))`

func (r *houseRepository) SalePoints(ctx context.Context, f SaleFilter) ([]SalePoint, error) {
	where, args := f.where()
	rows, err := r.db.Query(ctx, `SELECT h.id, COALESCE(h.lat, h.map_lat), COALESCE(h.lng, h.map_lng), h.address, h.contractor_name, h.stage,
		COALESCE(h.province, ''), (h.lat IS NULL AND h.map_src <> 'anh'),
		h.ctv_id, COALESCE(u.name, ''), COALESCE(h.submitted_at, h.created_at),
		h.kind, COALESCE(h.floors, 0), h.ward, h.status IN ('da_duyet', 'da_chi'),
		CASE WHEN btrim(h.contractor_name) <> '' OR btrim(h.contractor_phone) <> '' THEN `+saleContractorKey+` ELSE '' END
		FROM houses h LEFT JOIN users u ON u.id = h.ctv_id
		WHERE `+where+` AND COALESCE(h.lat, h.map_lat) IS NOT NULL AND COALESCE(h.lng, h.map_lng) IS NOT NULL
		ORDER BY h.id DESC LIMIT 20000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SalePoint{}
	for rows.Next() {
		var p SalePoint
		if err := rows.Scan(&p.ID, &p.Lat, &p.Lng, &p.Address, &p.Contractor, &p.Stage, &p.Province, &p.Approx, &p.CTVID, &p.CTVName, &p.At,
			&p.Kind, &p.Floors, &p.Ward, &p.Verified, &p.ContractorKey); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

const saleProjectCols = `h.id, h.address, h.lat, h.lng, COALESCE(h.province, ''), h.floors, h.stage, h.contractor_name, h.contractor_phone,
	COALESCE(h.submitted_at, h.created_at), (SELECT MIN(p.id) FROM photos p WHERE p.house_id = h.id),
	(SELECT COUNT(*) FROM photos p WHERE p.house_id = h.id)`

func scanSaleProject(row interface{ Scan(...any) error }) (*SaleProject, error) {
	var p SaleProject
	if err := row.Scan(&p.ID, &p.Address, &p.Lat, &p.Lng, &p.Province, &p.Floors, &p.Stage, &p.ContractorName, &p.ContractorPhone,
		&p.At, &p.CoverID, &p.Photos); err != nil {
		return nil, err
	}
	return &p, nil
}

// SaleProjects: 1 trang dự án mới nhất trước + tổng số khớp bộ lọc.
func (r *houseRepository) SaleProjects(ctx context.Context, f SaleFilter, limit, offset int) ([]SaleProject, int, error) {
	where, args := f.where()
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM houses h WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := "COALESCE(h.submitted_at, h.created_at) DESC, h.id DESC"
	if f.Near != nil {
		order = f.Near.distSQL() + " ASC, h.id"
	}
	rows, err := r.db.Query(ctx, `SELECT `+saleProjectCols+` FROM houses h WHERE `+where+
		fmt.Sprintf(` ORDER BY %s LIMIT %d OFFSET %d`, order, limit, offset), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []SaleProject{}
	for rows.Next() {
		p, err := scanSaleProject(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()
	if err := r.setSaleCovers(ctx, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// setSaleCovers: ảnh đại diện là ảnh điểm cao nhất của hồ sơ, không phải ảnh gửi đầu tiên.
func (r *houseRepository) setSaleCovers(ctx context.Context, ps []SaleProject) error {
	ids := make([]int64, len(ps))
	for i := range ps {
		ids[i] = ps[i].ID
	}
	covers, err := r.Covers(ctx, ids)
	if err != nil {
		return err
	}
	for i := range ps {
		if c, ok := covers[ps[i].ID]; ok {
			id := c.PhotoID
			ps[i].CoverID = &id
		}
	}
	return nil
}

// SaleProject: 1 dự án sale được xem; ErrNotFound nếu không có hoặc không được xem (nháp, bị từ chối).
func (r *houseRepository) SaleProject(ctx context.Context, id int64, approved bool) (*SaleProject, error) {
	vis := saleVisible
	if approved {
		vis = saleApproved
	}
	p, err := scanSaleProject(r.db.QueryRow(ctx, `SELECT `+saleProjectCols+` FROM houses h WHERE h.id = $1 AND `+vis, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	one := []SaleProject{*p}
	if err := r.setSaleCovers(ctx, one); err != nil {
		return nil, err
	}
	return &one[0], nil
}

// AppraisedBy: các hồ sơ trong ids mà người dùng uid đã lưu phiếu thẩm định.
func (r *houseRepository) AppraisedBy(ctx context.Context, uid int64, ids []int64) (map[int64]bool, error) {
	rows, err := r.db.Query(ctx, `SELECT house_id FROM house_appraisals WHERE user_id = $1 AND house_id = ANY($2)`, uid, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// SaleCanSeeHouse: sale được xem ảnh của hồ sơ này không.
func (r *houseRepository) SaleCanSeeHouse(ctx context.Context, id int64, approved bool) (bool, error) {
	vis := saleVisible
	if approved {
		vis = saleApproved
	}
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM houses h WHERE h.id = $1 AND `+vis+`)`, id).Scan(&ok)
	return ok, err
}

// Contractors: nhà thầu gộp theo SĐT (hoặc tên khi không có SĐT), nhiều công trình nhất trước.
func (r *houseRepository) Contractors(ctx context.Context, q string, approved bool) ([]Contractor, error) {
	where, args := SaleFilter{Q: q, Approved: approved}.where()
	rows, err := r.db.Query(ctx, `SELECT `+saleContractorKey+` AS k,
			(array_agg(h.contractor_name ORDER BY (h.contractor_name <> '') DESC, h.id DESC))[1],
			(array_agg(h.contractor_phone ORDER BY (h.contractor_phone <> '') DESC, h.id DESC))[1],
			COUNT(*), array_remove(array_agg(DISTINCT h.province), NULL), MAX(COALESCE(h.submitted_at, h.created_at)),
			array_remove(array_agg(DISTINCT btrim(h.stage)), ''), array_remove(array_agg(DISTINCT h.kind), ''),
			bool_or(EXISTS (SELECT 1 FROM house_appraisals a WHERE a.house_id = h.id))
		FROM houses h WHERE `+where+` AND (btrim(h.contractor_name) <> '' OR btrim(h.contractor_phone) <> '')
		GROUP BY k ORDER BY 4 DESC, 6 DESC LIMIT 2000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contractor{}
	for rows.Next() {
		var c Contractor
		if err := rows.Scan(&c.Key, &c.Name, &c.Phone, &c.Total, &c.Provinces, &c.Last, &c.Stages, &c.Kinds, &c.Appraised); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
