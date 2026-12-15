package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// WardRow: hồ sơ chưa tra phường / xã (houses.ward_src rỗng, migration 045).
type WardRow struct {
	ID       int64
	Address  string
	Lat, Lng *float64 // toạ độ thật (GPS ảnh), không phải vị trí tra từ địa chỉ
	Province string   // houses.province lúc đọc ('' = chưa gán tỉnh)
}

// WardTodo: hồ sơ đã gửi duyệt chưa tra phường, mới nhất trước, id < beforeID (0 = từ đầu).
func (r *houseRepository) WardTodo(ctx context.Context, beforeID int64, limit int) ([]WardRow, error) {
	rows, err := r.db.Query(ctx, `SELECT id, address, lat, lng, COALESCE(province, '') FROM houses
		WHERE ward_src = '' AND status <> 'nhap' AND ($1 = 0 OR id < $1) ORDER BY id DESC LIMIT $2`, beforeID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (WardRow, error) {
		var w WardRow
		err := row.Scan(&w.ID, &w.Address, &w.Lat, &w.Lng, &w.Province)
		return w, err
	})
}

// SetWard: ghi phường + nguồn (addr | geo | none), chỉ khi hồ sơ vẫn chưa tra và địa chỉ / toạ độ chưa đổi từ lúc đọc
// (đổi giữa chừng: trigger migration 045 đã đặt lại, lượt sau tra lại). Trả false nếu không ghi.
func (r *houseRepository) SetWard(ctx context.Context, w WardRow, ward, src string) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE houses SET ward = $2, ward_src = $3
		WHERE id = $1 AND ward_src = '' AND address = $4 AND lat IS NOT DISTINCT FROM $5 AND lng IS NOT DISTINCT FROM $6
			AND COALESCE(province, '') = $7`,
		w.ID, ward, src, w.Address, w.Lat, w.Lng, w.Province)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
