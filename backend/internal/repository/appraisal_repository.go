package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vuathau/backend/internal/model"
)

// Phiếu thẩm định công trình (migration 035).

type AppraisalRepository interface {
	// Get: phiếu của thẩm định viên uid cho hồ sơ hid (chưa lưu: Scores rỗng, UpdatedAt nil). Không có hồ sơ: ErrNotFound.
	Get(ctx context.Context, hid, uid int64) (*model.Appraisal, error)
	// Save: tạo hoặc ghi đè phiếu. Không có hồ sơ: ErrNotFound.
	Save(ctx context.Context, a *model.Appraisal) error
	// ForHouse: mọi phiếu đã lưu của hồ sơ hid kèm tên thẩm định viên, mới nhất trước. saleOnly: hồ sơ phải là hồ sơ sale
	// được xem (saleApproved: đã duyệt), không thì ErrNotFound. Không có hồ sơ: ErrNotFound.
	ForHouse(ctx context.Context, hid int64, saleOnly bool) ([]model.AppraisalBy, error)
	// Visible: hồ sơ thẩm định viên được chấm (saleVisible: chờ duyệt, trả lại, đã duyệt, đã chi).
	Visible(ctx context.Context, hid int64) (bool, error)
	// Scope: loại chụp hiệu lực của hồ sơ (EffScope), để ẩn tiêu chí không áp dụng.
	Scope(ctx context.Context, hid int64) (string, error)
}

type appraisalRepository struct{ db *pgxpool.Pool }

func NewAppraisalRepository(db *pgxpool.Pool) AppraisalRepository {
	return &appraisalRepository{db: db}
}

func (r *appraisalRepository) Get(ctx context.Context, hid, uid int64) (*model.Appraisal, error) {
	a := &model.Appraisal{HouseID: hid, UserID: uid}
	err := r.db.QueryRow(ctx, `SELECT COALESCE(a.scores, '{}'), COALESCE(a.note, ''), a.updated_at
		FROM houses h LEFT JOIN house_appraisals a ON a.house_id = h.id AND a.user_id = $2
		WHERE h.id = $1`, hid, uid).Scan(&a.Scores, &a.Note, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return a, err
}

func (r *appraisalRepository) ForHouse(ctx context.Context, hid int64, saleOnly bool) ([]model.AppraisalBy, error) {
	var ok bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM houses h WHERE h.id = $1 AND (NOT $2 OR `+saleApproved+`))`,
		hid, saleOnly).Scan(&ok); err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	rows, err := r.db.Query(ctx, `SELECT a.house_id, a.user_id, COALESCE(u.name, ''), a.scores, a.note, a.updated_at
		FROM house_appraisals a LEFT JOIN users u ON u.id = a.user_id WHERE a.house_id = $1 ORDER BY a.updated_at DESC`, hid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.AppraisalBy{}
	for rows.Next() {
		var a model.AppraisalBy
		if err := rows.Scan(&a.HouseID, &a.UserID, &a.By, &a.Scores, &a.Note, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *appraisalRepository) Save(ctx context.Context, a *model.Appraisal) error {
	err := r.db.QueryRow(ctx, `INSERT INTO house_appraisals (house_id, user_id, scores, note) VALUES ($1, $2, $3, $4)
		ON CONFLICT (house_id, user_id) DO UPDATE SET scores = EXCLUDED.scores, note = EXCLUDED.note, updated_at = NOW()
		RETURNING updated_at`, a.HouseID, a.UserID, a.Scores, a.Note).Scan(&a.UpdatedAt)
	if pgErrCode(err) == pgForeignKeyViolation {
		return ErrNotFound
	}
	return err
}

func (r *appraisalRepository) Visible(ctx context.Context, hid int64) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM houses h WHERE h.id = $1 AND `+saleVisible+`)`, hid).Scan(&ok)
	return ok, err
}

// Scope: loại chụp hiệu lực của hồ sơ (như model.House.EffScope). Không có hồ sơ: ErrNotFound.
func (r *appraisalRepository) Scope(ctx context.Context, hid int64) (string, error) {
	h := &model.House{}
	err := r.db.QueryRow(ctx, `SELECT COALESCE(scope, ''), COALESCE(scope_ai, ''), COALESCE(source, '') FROM houses WHERE id = $1`,
		hid).Scan(&h.Scope, &h.ScopeAI, &h.Source)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return h.EffScope(), err
}
