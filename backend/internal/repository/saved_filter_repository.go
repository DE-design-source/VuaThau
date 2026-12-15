package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SavedFilter: 1 bộ lọc đã lưu của 1 trang (migration 045). Query: chuỗi tham số URL của trang (web tự đọc).
type SavedFilter struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"-"`
	Page      string    `json:"-"`
	Name      string    `json:"name"`
	Query     string    `json:"query"`
	Shared    bool      `json:"shared"`
	Mine      bool      `json:"mine"` // của người đang xem (service điền)
	CreatedAt time.Time `json:"created_at"`
}

type SavedFilterRepository interface {
	// List: bộ lọc của userID + bộ lọc chia sẻ của trang page; chia sẻ trước, rồi mới nhất trước.
	List(ctx context.Context, userID int64, page string) ([]SavedFilter, error)
	CountOwn(ctx context.Context, userID int64, page string) (int, error)
	Create(ctx context.Context, f SavedFilter) (*SavedFilter, error)
	Get(ctx context.Context, id int64) (*SavedFilter, error)
	Delete(ctx context.Context, id int64) error
}

type savedFilterRepository struct{ db *pgxpool.Pool }

func NewSavedFilterRepository(db *pgxpool.Pool) SavedFilterRepository {
	return &savedFilterRepository{db: db}
}

const savedFilterCols = `id, COALESCE(user_id, 0), page, name, query, shared, created_at`

func scanSavedFilter(row pgx.Row) (*SavedFilter, error) {
	var f SavedFilter
	err := row.Scan(&f.ID, &f.UserID, &f.Page, &f.Name, &f.Query, &f.Shared, &f.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (r *savedFilterRepository) List(ctx context.Context, userID int64, page string) ([]SavedFilter, error) {
	rows, err := r.db.Query(ctx, `SELECT `+savedFilterCols+` FROM saved_filters
		WHERE page = $2 AND (user_id = $1 OR shared) ORDER BY shared DESC, created_at DESC, id DESC LIMIT 500`, userID, page)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SavedFilter{}
	for rows.Next() {
		f, err := scanSavedFilter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}

func (r *savedFilterRepository) CountOwn(ctx context.Context, userID int64, page string) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM saved_filters WHERE user_id = $1 AND page = $2`, userID, page).Scan(&n)
	return n, err
}

func (r *savedFilterRepository) Create(ctx context.Context, f SavedFilter) (*SavedFilter, error) {
	return scanSavedFilter(r.db.QueryRow(ctx, `INSERT INTO saved_filters (user_id, page, name, query, shared)
		VALUES ($1, $2, $3, $4, $5) RETURNING `+savedFilterCols, f.UserID, f.Page, f.Name, f.Query, f.Shared))
}

func (r *savedFilterRepository) Get(ctx context.Context, id int64) (*SavedFilter, error) {
	return scanSavedFilter(r.db.QueryRow(ctx, `SELECT `+savedFilterCols+` FROM saved_filters WHERE id = $1`, id))
}

func (r *savedFilterRepository) Delete(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM saved_filters WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
