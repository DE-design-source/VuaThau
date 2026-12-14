package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AppDownloadRepository: số lượt tải app Android ở trang /tai-app.
type AppDownloadRepository interface {
	// Add cộng 1 lượt tải cho file APK.
	Add(ctx context.Context, file string) error
	// Total: tổng lượt tải của mọi phiên bản.
	Total(ctx context.Context) (int64, error)
}

type appDownloadRepository struct {
	db *pgxpool.Pool
}

func NewAppDownloadRepository(db *pgxpool.Pool) AppDownloadRepository {
	return &appDownloadRepository{db: db}
}

func (r *appDownloadRepository) Add(ctx context.Context, file string) error {
	_, err := r.db.Exec(ctx, `INSERT INTO app_downloads (file, count) VALUES ($1, 1)
		ON CONFLICT (file) DO UPDATE SET count = app_downloads.count + 1, updated_at = NOW()`, file)
	return err
}

func (r *appDownloadRepository) Total(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.QueryRow(ctx, `SELECT COALESCE(SUM(count), 0)::bigint FROM app_downloads`).Scan(&n)
	return n, err
}
