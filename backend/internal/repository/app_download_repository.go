package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AppDownloadCount: số lượt tải app ngay sau 1 lượt mới.
type AppDownloadCount struct {
	File  int64 // phiên bản vừa tải
	Today int64 // trong ngày, mọi phiên bản
	Total int64 // từ trước tới nay, mọi phiên bản
}

// AppDownloadRepository: số lượt tải app Android ở trang /tai-app.
type AppDownloadRepository interface {
	// Add cộng 1 lượt tải cho file APK trong ngày day (YYYY-MM-DD), trả về số lượt sau khi cộng.
	Add(ctx context.Context, file, day string) (AppDownloadCount, error)
}

type appDownloadRepository struct {
	db *pgxpool.Pool
}

func NewAppDownloadRepository(db *pgxpool.Pool) AppDownloadRepository {
	return &appDownloadRepository{db: db}
}

func (r *appDownloadRepository) Add(ctx context.Context, file, day string) (AppDownloadCount, error) {
	var c AppDownloadCount
	err := r.db.QueryRow(ctx, `WITH f AS (
			INSERT INTO app_downloads (file, count) VALUES ($1, 1)
			ON CONFLICT (file) DO UPDATE SET count = app_downloads.count + 1, updated_at = NOW() RETURNING count
		), d AS (
			INSERT INTO app_download_days (day, count) VALUES ($2::text::date, 1)
			ON CONFLICT (day) DO UPDATE SET count = app_download_days.count + 1 RETURNING count
		)
		SELECT f.count, d.count, f.count + COALESCE((SELECT SUM(count) FROM app_downloads WHERE file <> $1), 0)::bigint
		FROM f, d`, file, day).Scan(&c.File, &c.Today, &c.Total)
	return c, err
}
