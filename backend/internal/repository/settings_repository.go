package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vuathau/backend/internal/model"
)

type SettingsRepository interface {
	Get(ctx context.Context) (model.Settings, error)
	Save(ctx context.Context, s model.Settings) error
	// SaveFlag: lưu 1 công tắc (plan_menu) vào bảng settings, 1 = bật, 0 = tắt.
	SaveFlag(ctx context.Context, k string, on bool) error
	// Kinds: danh sách chức năng / loại CTV (admin sửa ở Cấu hình), theo thứ tự.
	Kinds(ctx context.Context) ([]string, error)
	SaveKinds(ctx context.Context, kinds []string) error
	// Tips: câu mẫu ghi chú thẩm định (migration 055), theo thứ tự.
	Tips(ctx context.Context) (model.AppraisalTips, error)
	SaveTips(ctx context.Context, t model.AppraisalTips) error
	// Reasons: lý do mẫu khi trả lại / từ chối (admin sửa ngay ở trang duyệt), lưu ở sync_state khoá review_reasons.
	// nil: admin chưa sửa lần nào (dùng danh sách mặc định).
	Reasons(ctx context.Context) (map[string][]string, error)
	SaveReasons(ctx context.Context, m map[string][]string) error
}

type settingsRepository struct {
	db *pgxpool.Pool
}

func NewSettingsRepository(db *pgxpool.Pool) SettingsRepository {
	return &settingsRepository{db: db}
}

func (r *settingsRepository) Get(ctx context.Context) (model.Settings, error) {
	s := model.DefaultSettings
	rows, err := r.db.Query(ctx, `SELECT k, v FROM settings`)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var v int64
		if err := rows.Scan(&k, &v); err != nil {
			return s, err
		}
		switch k {
		case "price_min":
			s.PriceMin = v
		case "price_more":
			s.PriceMore = v
		case "min_photos":
			s.MinPhotos = int(v)
		case "pay_min":
			s.PayMin = int(v)
		case "dup_days":
			s.DupDays = int(v)
		case "dup_radius_m":
			s.DupRadiusM = int(v)
		case "price_out":
			s.PriceOut = v
		case "video_bonus":
			s.VideoBonus = v
		case "plan_menu":
			s.PlanMenu = v != 0
		}
	}
	return s, rows.Err()
}

func (r *settingsRepository) SaveFlag(ctx context.Context, k string, on bool) error {
	v := 0
	if on {
		v = 1
	}
	_, err := r.db.Exec(ctx, `INSERT INTO settings (k, v) VALUES ($1, $2) ON CONFLICT (k) DO UPDATE SET v = EXCLUDED.v`, k, v)
	return err
}

func (r *settingsRepository) Save(ctx context.Context, s model.Settings) error {
	_, err := r.db.Exec(ctx, `INSERT INTO settings (k, v) VALUES
		('price_min', $1), ('price_more', $2), ('min_photos', $3), ('pay_min', $4), ('dup_days', $5), ('dup_radius_m', $6),
		('price_out', $7), ('video_bonus', $8)
		ON CONFLICT (k) DO UPDATE SET v = EXCLUDED.v`, s.PriceMin, s.PriceMore, s.MinPhotos, s.PayMin, s.DupDays, s.DupRadiusM, s.PriceOut,
		s.VideoBonus)
	return err
}

func (r *settingsRepository) Kinds(ctx context.Context) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT name FROM ctv_kinds ORDER BY pos, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// SaveKinds thay cả danh sách (CTV đang mang loại đã bỏ giữ nguyên chữ cũ, admin đổi lại khi cần).
func (r *settingsRepository) SaveKinds(ctx context.Context, kinds []string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM ctv_kinds`); err != nil {
		return err
	}
	for i, k := range kinds {
		if _, err := tx.Exec(ctx, `INSERT INTO ctv_kinds (name, pos) VALUES ($1, $2)`, k, i); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *settingsRepository) Tips(ctx context.Context) (model.AppraisalTips, error) {
	t := model.AppraisalTips{Good: []string{}, Care: []string{}}
	rows, err := r.db.Query(ctx, `SELECT kind, text FROM appraisal_tips ORDER BY pos, text`)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, s string
		if err := rows.Scan(&k, &s); err != nil {
			return t, err
		}
		if k == "tot" {
			t.Good = append(t.Good, s)
		} else {
			t.Care = append(t.Care, s)
		}
	}
	return t, rows.Err()
}

// SaveTips thay cả danh sách câu mẫu.
func (r *settingsRepository) SaveTips(ctx context.Context, t model.AppraisalTips) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM appraisal_tips`); err != nil {
		return err
	}
	for kind, list := range map[string][]string{"tot": t.Good, "luu_y": t.Care} {
		for i, s := range list {
			if _, err := tx.Exec(ctx, `INSERT INTO appraisal_tips (kind, text, pos) VALUES ($1, $2, $3)`, kind, s, i); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

const reasonsKey = "review_reasons"

func (r *settingsRepository) Reasons(ctx context.Context) (map[string][]string, error) {
	var v string
	err := r.db.QueryRow(ctx, `SELECT v FROM sync_state WHERE k = $1`, reasonsKey).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && v == "") {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m map[string][]string
	if err := json.Unmarshal([]byte(v), &m); err != nil {
		return nil, nil // hỏng: dùng mặc định
	}
	return m, nil
}

func (r *settingsRepository) SaveReasons(ctx context.Context, m map[string][]string) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `INSERT INTO sync_state (k, v, at) VALUES ($1, $2, NOW())
		ON CONFLICT (k) DO UPDATE SET v = EXCLUDED.v, at = NOW()`, reasonsKey, string(b))
	return err
}
