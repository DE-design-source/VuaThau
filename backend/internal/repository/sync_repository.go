package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SyncRepository: trạng thái đồng bộ (bảng sync_state), vd con trỏ hồ sơ Messenger đã lấy.
type SyncRepository interface {
	Get(ctx context.Context, k string) (string, time.Time, error)
	Set(ctx context.Context, k, v string) error
	// SeenMedia: ảnh Messenger nào trong keys đã nhập (khoá -> hồ sơ đã nhận, 0 nếu không rõ).
	SeenMedia(ctx context.Context, keys []string) (map[string]int64, error)
	// MarkMedia: ghi các ảnh Messenger đã xử lý (houseID 0: không thuộc hồ sơ nào, vd ảnh đã có ở hồ sơ khác).
	MarkMedia(ctx context.Context, keys []string, houseID int64) error
}

type syncRepository struct{ db *pgxpool.Pool }

func NewSyncRepository(db *pgxpool.Pool) SyncRepository { return &syncRepository{db: db} }

// Get: chưa có khoá thì trả "" (không lỗi).
func (r *syncRepository) Get(ctx context.Context, k string) (string, time.Time, error) {
	var v string
	var at time.Time
	err := r.db.QueryRow(ctx, `SELECT v, at FROM sync_state WHERE k = $1`, k).Scan(&v, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, nil
	}
	return v, at, err
}

func (r *syncRepository) Set(ctx context.Context, k, v string) error {
	_, err := r.db.Exec(ctx, `INSERT INTO sync_state (k, v, at) VALUES ($1, $2, NOW())
		ON CONFLICT (k) DO UPDATE SET v = EXCLUDED.v, at = NOW()`, k, v)
	return err
}

func (r *syncRepository) SeenMedia(ctx context.Context, keys []string) (map[string]int64, error) {
	out := map[string]int64{}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `SELECT k, COALESCE(house_id, 0) FROM inbox_media WHERE k = ANY($1)`, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var h int64
		if err := rows.Scan(&k, &h); err != nil {
			return nil, err
		}
		out[k] = h
	}
	return out, rows.Err()
}

func (r *syncRepository) MarkMedia(ctx context.Context, keys []string, houseID int64) error {
	if len(keys) == 0 {
		return nil
	}
	_, err := r.db.Exec(ctx, `INSERT INTO inbox_media (k, house_id) SELECT unnest($1::text[]), NULLIF($2::bigint, 0)
		ON CONFLICT (k) DO NOTHING`, keys, houseID)
	return err
}
