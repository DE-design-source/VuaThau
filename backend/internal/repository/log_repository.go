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
	// Flow: số hồ sơ (không trùng) có thao tác trong khoảng thời gian, theo nhóm (FlowAction.Bucket).
	Flow(ctx context.Context, actions []FlowAction, from, to time.Time) (map[string]int, error)
	// FlowBy: như Flow nhưng chia theo nhóm thời gian (keySQL là biểu thức trên l.at, đã kiểm, không lấy từ người dùng).
	FlowBy(ctx context.Context, keySQL string, actions []FlowAction, from, to time.Time) ([]FlowCount, error)
	// FlowByCTV: như Flow nhưng chia theo CTV chủ hồ sơ (không phải người bấm duyệt).
	FlowByCTV(ctx context.Context, actions []FlowAction, from, to time.Time) ([]FlowCTVCount, error)
	// Activity: nhật ký thao tác của nhân viên (vai trò trong roles) trong [from, to), mới nhất trước; userID > 0: chỉ người đó.
	Activity(ctx context.Context, roles []string, userID int64, from, to time.Time, limit int) ([]model.Log, error)
}

// FlowAction: dòng nhật ký có Action (và ghi chú bắt đầu bằng NotePrefix, nếu có) được đếm vào nhóm Bucket.
// Nhiều thao tác cùng nhóm (vd. "Gửi duyệt" và "Nhận hồ sơ từ Messenger") chỉ đếm 1 lần mỗi hồ sơ.
type FlowAction struct {
	Action     string
	NotePrefix string
	Bucket     string
}

// flowArgs: tách FlowAction thành 3 mảng cho unnest ($3, $4, $5).
func flowArgs(actions []FlowAction) ([]string, []string, []string) {
	a, p, b := make([]string, len(actions)), make([]string, len(actions)), make([]string, len(actions))
	for i, x := range actions {
		a[i], p[i], b[i] = x.Action, x.NotePrefix, x.Bucket
	}
	return a, p, b
}

// flowJoin: ghép house_logs l với bảng nhóm m dựng từ $3, $4, $5.
const flowJoin = ` JOIN unnest($3::text[], $4::text[], $5::text[]) AS m(action, prefix, bucket)
		ON m.action = l.action AND left(l.note, length(m.prefix)) = m.prefix `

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
		CASE WHEN l.user_id IS NULL THEN 'Hệ thống' ELSE COALESCE(u.name, '') END, COALESCE(u.role, ''), l.action, l.note, l.at
		FROM house_logs l LEFT JOIN users u ON u.id = l.user_id WHERE `+where+` ORDER BY l.at, l.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Log{}
	for rows.Next() {
		var l model.Log
		if err := rows.Scan(&l.ID, &l.HouseID, &l.BatchID, &l.UserID, &l.UserName, &l.UserRole, &l.Action, &l.Note, &l.At); err != nil {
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

func (r *logRepository) Activity(ctx context.Context, roles []string, userID int64, from, to time.Time, limit int) ([]model.Log, error) {
	rows, err := r.db.Query(ctx, `SELECT l.id, l.house_id, l.batch_id, l.user_id, COALESCE(u.name, ''), u.role, l.action, l.note, l.at
		FROM house_logs l JOIN users u ON u.id = l.user_id
		WHERE u.role = ANY($1) AND ($2 = 0 OR l.user_id = $2) AND l.at >= $3 AND l.at < $4
		ORDER BY l.at DESC, l.id DESC LIMIT $5`, roles, userID, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Log{}
	for rows.Next() {
		var l model.Log
		if err := rows.Scan(&l.ID, &l.HouseID, &l.BatchID, &l.UserID, &l.UserName, &l.UserRole, &l.Action, &l.Note, &l.At); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *logRepository) ForBatch(ctx context.Context, batchID int64) ([]model.Log, error) {
	return r.list(ctx, `l.batch_id = $1 AND l.house_id IS NULL`, batchID)
}

func (r *logRepository) Flow(ctx context.Context, actions []FlowAction, from, to time.Time) (map[string]int, error) {
	a, p, b := flowArgs(actions)
	rows, err := r.db.Query(ctx, `SELECT m.bucket, COUNT(DISTINCT l.house_id) FROM house_logs l`+flowJoin+`
		WHERE l.at >= $1 AND l.at < $2 GROUP BY m.bucket`, from, to, a, p, b)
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

func (r *logRepository) FlowBy(ctx context.Context, keySQL string, actions []FlowAction, from, to time.Time) ([]FlowCount, error) {
	a, p, b := flowArgs(actions)
	rows, err := r.db.Query(ctx, `SELECT `+keySQL+` AS k, m.bucket, COUNT(DISTINCT l.house_id) FROM house_logs l`+flowJoin+`
		WHERE l.at >= $1 AND l.at < $2 AND l.house_id IS NOT NULL GROUP BY k, m.bucket`, from, to, a, p, b)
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

func (r *logRepository) FlowByCTV(ctx context.Context, actions []FlowAction, from, to time.Time) ([]FlowCTVCount, error) {
	a, p, b := flowArgs(actions)
	rows, err := r.db.Query(ctx, `SELECT h.ctv_id, COALESCE(u.name, ''), COALESCE(u.username, ''), m.bucket, COUNT(DISTINCT l.house_id)
		FROM house_logs l`+flowJoin+`JOIN houses h ON h.id = l.house_id LEFT JOIN users u ON u.id = h.ctv_id
		WHERE l.at >= $1 AND l.at < $2
		GROUP BY h.ctv_id, u.name, u.username, m.bucket`, from, to, a, p, b)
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
