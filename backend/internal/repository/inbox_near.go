package repository

import (
	"context"
	"time"
)

// NearHouse: 1 hồ sơ Messenger có toạ độ (InboxNear).
type NearHouse struct {
	ID        int64
	Lat, Lng  float64
	CreatedAt time.Time
}

func (r *houseRepository) InboxNear(ctx context.Context, ctvID int64, from, to time.Time) ([]NearHouse, error) {
	rows, err := r.db.Query(ctx, `SELECT id, lat, lng, created_at FROM houses
		WHERE source = 'inbox' AND ctv_id = $1 AND status = 'cho_duyet' AND ext_id IS NOT NULL AND ext_id NOT LIKE 'msg:%'
		  AND lat IS NOT NULL AND lng IS NOT NULL AND created_at BETWEEN $2 AND $3
		ORDER BY created_at`, ctvID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NearHouse{}
	for rows.Next() {
		var h NearHouse
		if err := rows.Scan(&h.ID, &h.Lat, &h.Lng, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
