package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"vuathau/backend/internal/model"
)

type LogRepository interface {
	Add(ctx context.Context, userID int64, action string, houseID, batchID *int64, note string) error
	// ForHouse: lịch sử 1 hồ sơ, kèm lịch sử phiếu chi của hồ sơ (nếu có), theo thời gian.
	ForHouse(ctx context.Context, houseID int64, batchID *int64) ([]model.Log, error)
	ForBatch(ctx context.Context, batchID int64) ([]model.Log, error)
	// Flow: số hồ sơ có thao tác trong khoảng thời gian, theo tên thao tác.
	Flow(ctx context.Context, actions []string, from, to time.Time) (map[string]int, error)
	// FlowBy: như Flow nhưng chia theo nhóm thời gian (keySQL là biểu thức trên l.at, đã kiểm, không lấy từ người dùng).
	FlowBy(ctx context.Context, keySQL string, actions []string, from, to time.Time) ([]FlowCount, error)
	// FlowByCTV: như Flow nhưng chia theo CTV chủ hồ sơ (không phải người bấm duyệt).
	FlowByCTV(ctx context.Context, actions []string, from, to time.Time) ([]FlowCTVCount, error)
}

// FlowCount: số hồ sơ (không trùng) có thao tác Action trong nhóm Key.
type FlowCount struct {
	Key    string
	Action string
	N      int
}

// FlowCTVCount: số hồ sơ (không trùng) của 1 CTV có thao tác Action.
type FlowCTVCount struct {
	CTVID    *int64
	Name     string
	Username string
	Action   string
	N        int
}

type logRepository struct {
	db *pgxpool.Pool
}

func NewLogRepository(db *pgxpool.Pool) LogRepository {
	return &logRepository{db: db}
}

func (r *logRepository) Add(ctx context.Context, userID int64, action string, houseID, batchID *int64, note string) error {
	// userID 0: hệ thống làm (đồng bộ Messenger, tự từ chối hồ sơ trùng)
	_, err := r.db.Exec(ctx, `INSERT INTO house_logs (user_id, action, house_id, batch_id, note) VALUES (NULLIF($1, 0), $2, $3, $4, $5)`,
		userID, action, houseID, batchID, note)
	return err
}

func (r *logRepository) list(ctx context.Context, where string, args ...any) ([]model.Log, error) {
	rows, err := r.db.Query(ctx, `SELECT l.id, l.house_id, l.batch_id, l.user_id,
		CASE WHEN l.user_id IS NULL THEN 'Hệ thống' ELSE COALESCE(u.name, '') END, l.action, l.note, l.at
		FROM house_logs l LEFT JOIN users u ON u.id = l.user_id WHERE `+where+` ORDER BY l.at, l.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Log{}
	for rows.Next() {
		var l model.Log
		if err := rows.Scan(&l.ID, &l.HouseID, &l.BatchID, &l.UserID, &l.UserName, &l.Action, &l.Note, &l.At); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *logRepository) ForHouse(ctx context.Context, houseID int64, batchID *int64) ([]model.Log, error) {
	if batchID != nil {
		return r.list(ctx, `l.house_id = $1 OR (l.batch_id = $2 AND l.house_id IS NULL)`, houseID, *batchID)
	}
	return r.list(ctx, `l.house_id = $1`, houseID)
}

func (r *logRepository) ForBatch(ctx context.Context, batchID int64) ([]model.Log, error) {
	return r.list(ctx, `l.batch_id = $1 AND l.house_id IS NULL`, batchID)
}

func (r *logRepository) Flow(ctx context.Context, actions []string, from, to time.Time) (map[string]int, error) {
	rows, err := r.db.Query(ctx, `SELECT action, COUNT(DISTINCT house_id) FROM house_logs
		WHERE at >= $1 AND at < $2 AND action = ANY($3) GROUP BY action`, from, to, actions)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var a string
		var n int
		if err := rows.Scan(&a, &n); err != nil {
			return nil, err
		}
		out[a] = n
	}
	return out, rows.Err()
}

func (r *logRepository) FlowBy(ctx context.Context, keySQL string, actions []string, from, to time.Time) ([]FlowCount, error) {
	rows, err := r.db.Query(ctx, `SELECT `+keySQL+` AS k, l.action, COUNT(DISTINCT l.house_id) FROM house_logs l
		WHERE l.at >= $1 AND l.at < $2 AND l.action = ANY($3) AND l.house_id IS NOT NULL GROUP BY k, l.action`, from, to, actions)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FlowCount{}
	for rows.Next() {
		var c FlowCount
		if err := rows.Scan(&c.Key, &c.Action, &c.N); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *logRepository) FlowByCTV(ctx context.Context, actions []string, from, to time.Time) ([]FlowCTVCount, error) {
	rows, err := r.db.Query(ctx, `SELECT h.ctv_id, COALESCE(u.name, ''), COALESCE(u.username, ''), l.action, COUNT(DISTINCT l.house_id)
		FROM house_logs l JOIN houses h ON h.id = l.house_id LEFT JOIN users u ON u.id = h.ctv_id
		WHERE l.at >= $1 AND l.at < $2 AND l.action = ANY($3)
		GROUP BY h.ctv_id, u.name, u.username, l.action`, from, to, actions)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FlowCTVCount{}
	for rows.Next() {
		var c FlowCTVCount
		if err := rows.Scan(&c.CTVID, &c.Name, &c.Username, &c.Action, &c.N); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
