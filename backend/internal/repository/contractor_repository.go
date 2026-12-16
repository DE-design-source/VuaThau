package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RegContractor: nhà thầu đăng ký qua form Vua Thầu (bảng contractors).
type RegContractor struct {
	ID         int64     `json:"id"`
	LarkRecord string    `json:"-"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"`
	Role       string    `json:"role"`
	Contact    string    `json:"contact"`
	Phone      string    `json:"phone"`
	Email      string    `json:"email"`
	Areas      string    `json:"areas"`
	Exp        string    `json:"exp"`
	Staff      string    `json:"staff"`
	ValueRange string    `json:"value_range"`
	Fields     []string  `json:"fields"`
	Verified   bool      `json:"verified"`
	Rating     int       `json:"rating"` // Độ nhiệt tình trên form Lark, 1..4 sao; 0: chưa chấm
	Note       string    `json:"note"`
	JoinedAt   time.Time `json:"joined_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type ContractorRepository interface {
	List(ctx context.Context) ([]RegContractor, error)
	// UpsertLark: thêm / cập nhật theo mã dòng Lark.
	UpsertLark(ctx context.Context, c *RegContractor) error
	// SetVerified: admin xác minh nhà thầu tự đăng ký trong app (dòng lark_record "app-...")
	SetVerified(ctx context.Context, id int64) error
	// AppProvinces: SĐT đăng nhập nhà thầu app -> các tỉnh (tên chuẩn) của dự án họ đăng (cột Khu vực thi công khi
	// form không ghi).
	AppProvinces(ctx context.Context) (map[string][]string, error)
	// Links: nhóm ảnh CTV -> dòng nhà thầu nhận nó (bảng contractor_links, nút Gộp / Tách của admin).
	Links(ctx context.Context) (map[string]string, error)
	SetLink(ctx context.Context, photoKey, target string, by int64) error
}

func (r *contractorRepository) AppProvinces(ctx context.Context) (map[string][]string, error) {
	rows, err := r.db.Query(ctx, `SELECT u.username, array_agg(DISTINCT p.province ORDER BY p.province)
		FROM nt_projects p JOIN users u ON u.id = p.user_id
		WHERE p.deleted_at IS NULL AND p.province <> '' GROUP BY u.username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var phone string
		var provs []string
		if err := rows.Scan(&phone, &provs); err != nil {
			return nil, err
		}
		out[phone] = provs
	}
	return out, rows.Err()
}

type contractorRepository struct{ db *pgxpool.Pool }

func NewContractorRepository(db *pgxpool.Pool) ContractorRepository {
	return &contractorRepository{db: db}
}

func (r *contractorRepository) List(ctx context.Context) ([]RegContractor, error) {
	rows, err := r.db.Query(ctx, `SELECT id, COALESCE(lark_record, ''), name, kind, role, contact, phone, email, areas, exp, staff,
		value_range, fields, verified, rating, note, joined_at, updated_at FROM contractors ORDER BY joined_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RegContractor{}
	for rows.Next() {
		var c RegContractor
		if err := rows.Scan(&c.ID, &c.LarkRecord, &c.Name, &c.Kind, &c.Role, &c.Contact, &c.Phone, &c.Email, &c.Areas, &c.Exp,
			&c.Staff, &c.ValueRange, &c.Fields, &c.Verified, &c.Rating, &c.Note, &c.JoinedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *contractorRepository) UpsertLark(ctx context.Context, c *RegContractor) error {
	if c.Fields == nil {
		c.Fields = []string{}
	}
	_, err := r.db.Exec(ctx, `INSERT INTO contractors (lark_record, name, kind, role, contact, phone, email, areas, exp, staff,
			value_range, fields, verified, note, joined_at, rating)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (lark_record) DO UPDATE SET name = EXCLUDED.name, kind = EXCLUDED.kind, role = EXCLUDED.role,
			contact = EXCLUDED.contact, phone = EXCLUDED.phone, email = EXCLUDED.email, areas = EXCLUDED.areas, exp = EXCLUDED.exp,
			staff = EXCLUDED.staff, value_range = EXCLUDED.value_range, fields = EXCLUDED.fields, verified = EXCLUDED.verified,
			note = EXCLUDED.note, joined_at = EXCLUDED.joined_at, rating = EXCLUDED.rating,
			updated_at = CASE WHEN (contractors.name, contractors.phone, contractors.areas, contractors.verified, contractors.fields)
				IS DISTINCT FROM (EXCLUDED.name, EXCLUDED.phone, EXCLUDED.areas, EXCLUDED.verified, EXCLUDED.fields)
				THEN now() ELSE contractors.updated_at END`,
		c.LarkRecord, c.Name, c.Kind, c.Role, c.Contact, c.Phone, c.Email, c.Areas, c.Exp, c.Staff, c.ValueRange, c.Fields,
		c.Verified, c.Note, c.JoinedAt, c.Rating)
	return err
}

func (r *contractorRepository) Links(ctx context.Context) (map[string]string, error) {
	rows, err := r.db.Query(ctx, `SELECT photo_key, target_key FROM contractor_links`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, t string
		if err := rows.Scan(&k, &t); err != nil {
			return nil, err
		}
		out[k] = t
	}
	return out, rows.Err()
}

func (r *contractorRepository) SetLink(ctx context.Context, photoKey, target string, by int64) error {
	_, err := r.db.Exec(ctx, `INSERT INTO contractor_links (photo_key, target_key, created_by) VALUES ($1, $2, NULLIF($3, 0))
		ON CONFLICT (photo_key) DO UPDATE SET target_key = EXCLUDED.target_key, created_by = EXCLUDED.created_by, created_at = now()`,
		photoKey, target, by)
	return err
}

func (r *contractorRepository) SetVerified(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, `UPDATE contractors SET verified = true, updated_at = now() WHERE id = $1`, id)
	return err
}
