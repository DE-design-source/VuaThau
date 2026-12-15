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

func (r *appraisalRepository) Save(ctx context.Context, a *model.Appraisal) error {
	err := r.db.QueryRow(ctx, `INSERT INTO house_appraisals (house_id, user_id, scores, note) VALUES ($1, $2, $3, $4)
		ON CONFLICT (house_id, user_id) DO UPDATE SET scores = EXCLUDED.scores, note = EXCLUDED.note, updated_at = NOW()
		RETURNING updated_at`, a.HouseID, a.UserID, a.Scores, a.Note).Scan(&a.UpdatedAt)
	if pgErrCode(err) == pgForeignKeyViolation {
		return ErrNotFound
	}
	return err
}
