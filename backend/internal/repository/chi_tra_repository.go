package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vuathau/backend/internal/model"
)

// ChiTraRepository: phần thêm cho Chi trả CTV (slide Mai 19/12/2026): cờ tài khoản thử, nhắc bổ sung tài khoản nhận
// tiền, thắc mắc tiền của CTV.
type ChiTraRepository interface {
	// Flags: cờ tài khoản thử, lần nhắc bổ sung tài khoản gần nhất.
	Flags(ctx context.Context, ctvID int64) (isTest bool, remindedAt *time.Time, err error)
	SetTest(ctx context.Context, ctvID int64, on bool) error
	MarkBankReminded(ctx context.Context, ctvID int64, at time.Time) error
	// PushTokens: mã Firebase của các máy còn dùng app đang đăng nhập tài khoản này.
	PushTokens(ctx context.Context, userID int64) ([]string, error)

	AddComplaint(ctx context.Context, c *model.Complaint) error
	Complaint(ctx context.Context, id int64) (*model.Complaint, error)
	// ResolveComplaint: false nếu đã xử lý từ trước.
	ResolveComplaint(ctx context.Context, id, by int64) (bool, error)
	// Complaints: của 1 CTV (ctvID > 0) hoặc 1 hồ sơ (houseID > 0); openOnly: chỉ chưa xử lý. Mới trước.
	Complaints(ctx context.Context, ctvID, houseID int64, openOnly bool, limit int) ([]model.Complaint, error)
}

type chiTraRepository struct{ db *pgxpool.Pool }

func NewChiTraRepository(db *pgxpool.Pool) ChiTraRepository { return &chiTraRepository{db: db} }

func (r *chiTraRepository) Flags(ctx context.Context, ctvID int64) (bool, *time.Time, error) {
	var on bool
	var at *time.Time
	err := r.db.QueryRow(ctx, `SELECT is_test, bank_reminded_at FROM users WHERE id = $1`, ctvID).Scan(&on, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, ErrNotFound
	}
	return on, at, err
}

func (r *chiTraRepository) SetTest(ctx context.Context, ctvID int64, on bool) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET is_test = $2 WHERE id = $1`, ctvID, on)
	return err
}

func (r *chiTraRepository) MarkBankReminded(ctx context.Context, ctvID int64, at time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET bank_reminded_at = $2 WHERE id = $1`, ctvID, at)
	return err
}

func (r *chiTraRepository) PushTokens(ctx context.Context, userID int64) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT push_token FROM app_installs
		WHERE user_id = $1 AND gone_at IS NULL AND push_token IS NOT NULL AND push_token <> '' ORDER BY last_seen DESC LIMIT 5`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (r *chiTraRepository) AddComplaint(ctx context.Context, c *model.Complaint) error {
	return r.db.QueryRow(ctx, `INSERT INTO complaints (ctv_id, house_id, note, created_by) VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`, c.CTVID, c.HouseID, c.Note, c.CreatedBy).Scan(&c.ID, &c.CreatedAt)
}

const complaintSelect = `SELECT c.id, c.ctv_id, c.house_id, c.note, COALESCE(k.name, ''), c.created_at, COALESCE(x.name, ''), c.resolved_at
	FROM complaints c LEFT JOIN users k ON k.id = c.created_by LEFT JOIN users x ON x.id = c.resolved_by `

func (r *chiTraRepository) complaints(ctx context.Context, q string, args ...any) ([]model.Complaint, error) {
	rows, err := r.db.Query(ctx, complaintSelect+q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Complaint{}
	for rows.Next() {
		var c model.Complaint
		if err := rows.Scan(&c.ID, &c.CTVID, &c.HouseID, &c.Note, &c.ByName, &c.CreatedAt, &c.ResolvedByName, &c.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *chiTraRepository) Complaint(ctx context.Context, id int64) (*model.Complaint, error) {
	list, err := r.complaints(ctx, `WHERE c.id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

func (r *chiTraRepository) ResolveComplaint(ctx context.Context, id, by int64) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE complaints SET resolved_at = NOW(), resolved_by = $2 WHERE id = $1 AND resolved_at IS NULL`, id, by)
	return err == nil && tag.RowsAffected() > 0, err
}

func (r *chiTraRepository) Complaints(ctx context.Context, ctvID, houseID int64, openOnly bool, limit int) ([]model.Complaint, error) {
	return r.complaints(ctx, `WHERE ($1 = 0 OR c.ctv_id = $1) AND ($2 = 0 OR c.house_id = $2) AND (NOT $3 OR c.resolved_at IS NULL)
		ORDER BY c.resolved_at IS NOT NULL, c.id DESC LIMIT $4`, ctvID, houseID, openOnly, limit)
}
