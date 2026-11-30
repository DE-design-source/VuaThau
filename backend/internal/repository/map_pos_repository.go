package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Vị trí chỉ để hiện trên bản đồ (map_lat / map_lng, migration 033) của hồ sơ chưa có toạ độ.

// mapPosRetry: tra không ra thì bấy lâu sau mới tra lại (bản đồ mở có thêm dữ liệu).
const mapPosRetry = 7 * 24 * time.Hour

// MapPosTodo: hồ sơ cần tra vị trí bản đồ.
type MapPosTodo struct {
	ID       int64
	Address  string
	Province string
}

// NoMapPos: hồ sơ đang hiện trên bản đồ (saleVisible) chưa có toạ độ, chưa tra / đã đổi địa chỉ / tra không ra đã lâu.
func (r *houseRepository) NoMapPos(ctx context.Context, now time.Time, limit int) ([]MapPosTodo, error) {
	rows, err := r.db.Query(ctx, `SELECT h.id, h.address, COALESCE(h.province, '') FROM houses h
		WHERE `+saleVisible+` AND (h.lat IS NULL OR h.lng IS NULL)
			AND (h.map_at IS NULL OR h.map_q <> h.address OR (h.map_lat IS NULL AND h.map_at < $1))
		ORDER BY h.id DESC LIMIT $2`, now.Add(-mapPosRetry), limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (MapPosTodo, error) {
		var t MapPosTodo
		err := row.Scan(&t.ID, &t.Address, &t.Province)
		return t, err
	})
}

// SetMapPos: ghi vị trí bản đồ (lat nil: tra không ra). q: địa chỉ đã tra.
func (r *houseRepository) SetMapPos(ctx context.Context, id int64, lat, lng *float64, src, q string, at time.Time) error {
	return r.exec(ctx, `UPDATE houses SET map_lat = $2, map_lng = $3, map_src = $4, map_q = $5, map_at = $6 WHERE id = $1`,
		id, lat, lng, src, q, at)
}
