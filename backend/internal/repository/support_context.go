package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"vuathau/backend/internal/model"
)

// Giờ làm việc chat hỗ trợ: bảng settings (k, v), cùng chỗ với cấu hình giá.
func (r *supportRepository) Hours(ctx context.Context) (model.SupportHours, error) {
	h := model.DefaultSupportHours
	rows, err := r.db.Query(ctx, `SELECT k, v FROM settings WHERE k IN ('support_open_min', 'support_close_min', 'support_days')`)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var v int64
		if err := rows.Scan(&k, &v); err != nil {
			return h, err
		}
		switch k {
		case "support_open_min":
			h.OpenMin = int(v)
		case "support_close_min":
			h.CloseMin = int(v)
		case "support_days":
			h.Days = int(v)
		}
	}
	return h, rows.Err()
}

func (r *supportRepository) SaveHours(ctx context.Context, h model.SupportHours) error {
	_, err := r.db.Exec(ctx, `INSERT INTO settings (k, v) VALUES ('support_open_min', $1), ('support_close_min', $2), ('support_days', $3)
		ON CONFLICT (k) DO UPDATE SET v = EXCLUDED.v`, h.OpenMin, h.CloseMin, h.Days)
	return err
}

const supportHouseSelect = `SELECT h.id, h.status, h.address, (SELECT COUNT(*) FROM photos p WHERE p.house_id = h.id) FROM houses h`

func scanSupportHouse(row pgx.Row) (*model.SupportHouse, error) {
	var h model.SupportHouse
	if err := row.Scan(&h.ID, &h.Status, &h.Address, &h.Photos); err != nil {
		return nil, err
	}
	h.Code = fmt.Sprintf("HS-%05d", h.ID)
	return &h, nil
}

// Houses: hồ sơ của CTV để chọn khi hỏi, hồ sơ chưa xong (trả lại, chờ duyệt, nháp) lên đầu.
func (r *supportRepository) Houses(ctx context.Context, ctvID int64, limit int) ([]model.SupportHouse, error) {
	rows, err := r.db.Query(ctx, supportHouseSelect+` WHERE h.ctv_id = $1
		ORDER BY CASE h.status WHEN 'tra_lai' THEN 0 WHEN 'cho_duyet' THEN 1 WHEN 'nhap' THEN 2 ELSE 3 END, h.id DESC LIMIT $2`, ctvID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SupportHouse{}
	for rows.Next() {
		h, err := scanSupportHouse(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *h)
	}
	return out, rows.Err()
}

// House: 1 hồ sơ kèm CTV và lý do trả lại / từ chối.
func (r *supportRepository) House(ctx context.Context, id int64) (*model.SupportHouse, int64, string, error) {
	var h model.SupportHouse
	var ctv int64
	var note string
	err := r.db.QueryRow(ctx, `SELECT h.id, h.status, h.address, (SELECT COUNT(*) FROM photos p WHERE p.house_id = h.id), h.ctv_id, h.note
		FROM houses h WHERE h.id = $1`, id).Scan(&h.ID, &h.Status, &h.Address, &h.Photos, &ctv, &note)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, "", ErrNotFound
	}
	if err != nil {
		return nil, 0, "", err
	}
	h.Code = fmt.Sprintf("HS-%05d", h.ID)
	return &h, ctv, note, nil
}

func (r *supportRepository) Money(ctx context.Context, ctvID int64) (SupportMoney, error) {
	var m SupportMoney
	err := r.db.QueryRow(ctx, `SELECT
		COUNT(*) FILTER (WHERE h.status = 'cho_duyet'), COUNT(*) FILTER (WHERE h.status = 'tra_lai'),
		COUNT(*) FILTER (WHERE h.status = 'da_duyet'),
		COALESCE(SUM(h.amount) FILTER (WHERE h.status = 'da_duyet'), 0), COALESCE(SUM(h.amount) FILTER (WHERE h.status = 'da_chi'), 0),
		(SELECT COALESCE(u.bank, '') <> '' FROM users u WHERE u.id = $1),
		(SELECT MAX(b.created_at) FROM batches b WHERE b.ctv_id = $1 AND b.status = 'da_chi')
		FROM houses h WHERE h.ctv_id = $1`, ctvID).Scan(&m.Waiting, &m.Returned, &m.Approved, &m.ApprovedAmount, &m.PaidAmount, &m.Bank,
		&m.LastPaidAt)
	return m, err
}

func (r *supportRepository) Verified(ctx context.Context, userID int64) (string, bool, error) {
	var company string
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT company, verified FROM nt_profiles WHERE user_id = $1`, userID).Scan(&company, &ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return company, ok, err
}

func (r *supportRepository) PushTokens(ctx context.Context, userID int64) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT push_token FROM app_installs
		WHERE user_id = $1 AND gone_at IS NULL AND push_token IS NOT NULL AND push_token <> '' ORDER BY last_seen DESC LIMIT 5`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
