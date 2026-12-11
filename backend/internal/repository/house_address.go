package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Addresses: id + địa chỉ các hồ sơ có địa chỉ (theo id tăng dần, sau afterID). Lat / Lng để trống.
func (r *houseRepository) Addresses(ctx context.Context, afterID int64, limit int) ([]GeoRow, error) {
	rows, err := r.db.Query(ctx, `SELECT id, address FROM houses WHERE address <> '' AND id > $1 ORDER BY id LIMIT $2`, afterID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (GeoRow, error) {
		var g GeoRow
		err := row.Scan(&g.ID, &g.Address)
		return g, err
	})
}
