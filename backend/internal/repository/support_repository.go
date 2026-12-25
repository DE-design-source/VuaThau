package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vuathau/backend/internal/model"
)

// SupportFilter: lọc danh sách câu hỏi. UserID > 0: của 1 người hỏi. Topics: chỉ các chủ đề này (trống: mọi chủ đề).
type SupportFilter struct {
	UserID int64
	Topics []string
	Status string // "", open, closed
	Q      string
	Limit  int
	Staff  bool // đếm tin chưa đọc theo phía nhân viên
}

// SupportMoney: tiền và hồ sơ của 1 CTV, cho AI trả lời.
type SupportMoney struct {
	Waiting                    int // hồ sơ chờ duyệt
	Returned                   int // bị trả lại
	Approved                   int // đã duyệt, chờ chuyển
	ApprovedAmount, PaidAmount int64
	Bank                       bool
	LastPaidAt                 *time.Time
}

type SupportRepository interface {
	Threads(ctx context.Context, f SupportFilter) ([]model.SupportThread, error)
	Thread(ctx context.Context, id int64, staff bool) (*model.SupportThread, error)
	Create(ctx context.Context, userID int64, topic string, houseID *int64, title string) (int64, error)
	Messages(ctx context.Context, threadID int64) ([]model.SupportMessage, error)
	Message(ctx context.Context, id int64) (*model.SupportMessage, error)
	// Add: thêm tin, cập nhật last_at; staff: ghi người trả lời; mở lại câu hỏi đã đóng khi người hỏi nhắn tiếp.
	Add(ctx context.Context, threadID int64, sender string, senderID *int64, body, photo string) (*model.SupportMessage, error)
	MarkRead(ctx context.Context, threadID int64, staff bool) error
	SetStatus(ctx context.Context, threadID int64, status string, by *int64) error
	Rate(ctx context.Context, threadID int64, rating int, note string) error
	// Unread: số câu hỏi có tin chưa đọc của người hỏi + câu hỏi mới nhất có tin chưa đọc.
	Unread(ctx context.Context, userID int64) (int, *model.SupportThread, error)
	StaffUnread(ctx context.Context, topics []string) (int, error)
	Hours(ctx context.Context) (model.SupportHours, error)
	SaveHours(ctx context.Context, h model.SupportHours) error
	Houses(ctx context.Context, ctvID int64, limit int) ([]model.SupportHouse, error)
	House(ctx context.Context, id int64) (*model.SupportHouse, int64, string, error)
	Money(ctx context.Context, ctvID int64) (SupportMoney, error)
	Verified(ctx context.Context, userID int64) (company string, verified bool, err error)
	PushTokens(ctx context.Context, userID int64) ([]string, error)
}

type supportRepository struct{ db *pgxpool.Pool }

func NewSupportRepository(db *pgxpool.Pool) SupportRepository { return &supportRepository{db: db} }

const supportThreadSelect = `SELECT t.id, t.user_id, u.name, u.username, u.role, t.topic, t.title, t.status, t.rating, t.rating_note,
	COALESCE(s.name, ''), t.last_at, t.closed_at, t.created_at,
	h.id, h.status, h.address, (SELECT COUNT(*) FROM photos p WHERE p.house_id = h.id),
	COALESCE(m.body, ''), COALESCE(m.sender, ''), COALESCE(m.photo IS NOT NULL, FALSE),
	(SELECT COUNT(*) FROM support_messages x WHERE x.thread_id = t.id AND
		CASE WHEN $1 THEN x.sender = 'user' AND x.created_at > t.staff_read_at
		ELSE x.sender IN ('staff', 'ai') AND x.created_at > t.user_read_at END)
	FROM support_threads t JOIN users u ON u.id = t.user_id
	LEFT JOIN users s ON s.id = t.staff_id
	LEFT JOIN houses h ON h.id = t.house_id
	LEFT JOIN LATERAL (SELECT body, sender, photo FROM support_messages WHERE thread_id = t.id ORDER BY id DESC LIMIT 1) m ON TRUE`

func scanThread(row pgx.Row) (*model.SupportThread, error) {
	var t model.SupportThread
	var rating *int16
	var hid *int64
	var hstatus, haddr *string
	var hphotos *int
	var lastPhoto bool
	if err := row.Scan(&t.ID, &t.UserID, &t.UserName, &t.UserPhone, &t.UserRole, &t.Topic, &t.Title, &t.Status, &rating, &t.RatingNote,
		&t.StaffName, &t.LastAt, &t.ClosedAt, &t.CreatedAt, &hid, &hstatus, &haddr, &hphotos, &t.LastText, &t.LastSender, &lastPhoto,
		&t.Unread); err != nil {
		return nil, err
	}
	if rating != nil {
		r := int(*rating)
		t.Rating = &r
	}
	if hid != nil {
		t.House = &model.SupportHouse{ID: *hid, Code: fmt.Sprintf("HS-%05d", *hid), Status: supportStr(hstatus), Address: supportStr(haddr),
			Photos: supportInt(hphotos)}
	}
	if t.LastText == "" && lastPhoto {
		t.LastText = "[Ảnh]"
	}
	if t.UserRole != model.RoleCTV {
		t.UserPhone = ""
	}
	return &t, nil
}

func supportStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func supportInt(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

func (r *supportRepository) Threads(ctx context.Context, f SupportFilter) ([]model.SupportThread, error) {
	where, args := []string{"TRUE"}, []any{f.Staff}
	if f.UserID > 0 {
		args = append(args, f.UserID)
		where = append(where, fmt.Sprintf("t.user_id = $%d", len(args)))
	}
	if len(f.Topics) > 0 {
		args = append(args, f.Topics)
		where = append(where, fmt.Sprintf("t.topic = ANY($%d)", len(args)))
	}
	if f.Status != "" {
		args = append(args, f.Status)
		where = append(where, fmt.Sprintf("t.status = $%d", len(args)))
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		args = append(args, "%"+q+"%")
		n := len(args)
		where = append(where, fmt.Sprintf(`(t.title ILIKE $%d OR u.name ILIKE $%d OR u.username ILIKE $%d
			OR ('HS-' || LPAD(t.house_id::text, 5, '0')) ILIKE $%d
			OR EXISTS (SELECT 1 FROM support_messages q WHERE q.thread_id = t.id AND q.body ILIKE $%d))`, n, n, n, n, n))
	}
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := r.db.Query(ctx, supportThreadSelect+" WHERE "+strings.Join(where, " AND ")+
		fmt.Sprintf(" ORDER BY t.last_at DESC, t.id DESC LIMIT %d", limit), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SupportThread{}
	for rows.Next() {
		t, err := scanThread(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (r *supportRepository) Thread(ctx context.Context, id int64, staff bool) (*model.SupportThread, error) {
	t, err := scanThread(r.db.QueryRow(ctx, supportThreadSelect+" WHERE t.id = $2", staff, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return t, err
}

func (r *supportRepository) Create(ctx context.Context, userID int64, topic string, houseID *int64, title string) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `INSERT INTO support_threads (user_id, topic, house_id, title) VALUES ($1, $2, $3, $4) RETURNING id`,
		userID, topic, houseID, title).Scan(&id)
	return id, err
}

const supportMessageSelect = `SELECT m.id, m.thread_id, m.sender, COALESCE(u.name, ''), m.body, COALESCE(m.photo, ''), m.created_at
	FROM support_messages m LEFT JOIN users u ON u.id = m.sender_id`

func scanMessage(row pgx.Row) (*model.SupportMessage, error) {
	var m model.SupportMessage
	if err := row.Scan(&m.ID, &m.ThreadID, &m.Sender, &m.SenderName, &m.Body, &m.PhotoSHA, &m.CreatedAt); err != nil {
		return nil, err
	}
	m.Photo = m.PhotoSHA != ""
	return &m, nil
}

func (r *supportRepository) Messages(ctx context.Context, threadID int64) ([]model.SupportMessage, error) {
	rows, err := r.db.Query(ctx, supportMessageSelect+" WHERE m.thread_id = $1 ORDER BY m.id", threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.SupportMessage{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (r *supportRepository) Message(ctx context.Context, id int64) (*model.SupportMessage, error) {
	m, err := scanMessage(r.db.QueryRow(ctx, supportMessageSelect+" WHERE m.id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return m, err
}

func (r *supportRepository) Add(ctx context.Context, threadID int64, sender string, senderID *int64, body, photo string) (*model.SupportMessage, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var p *string
	if photo != "" {
		p = &photo
	}
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO support_messages (thread_id, sender, sender_id, body, photo) VALUES ($1, $2, $3, $4, $5)
		RETURNING id`, threadID, sender, senderID, body, p).Scan(&id); err != nil {
		return nil, err
	}
	switch sender {
	case model.SenderStaff:
		_, err = tx.Exec(ctx, `UPDATE support_threads SET last_at = NOW(), staff_id = $2, staff_read_at = NOW() WHERE id = $1`, threadID, senderID)
	case model.SenderUser:
		_, err = tx.Exec(ctx, `UPDATE support_threads SET last_at = NOW(), user_read_at = NOW(), status = 'open', closed_at = NULL,
			closed_by = NULL WHERE id = $1`, threadID)
	default:
		_, err = tx.Exec(ctx, `UPDATE support_threads SET last_at = NOW() WHERE id = $1`, threadID)
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.Message(ctx, id)
}

func (r *supportRepository) MarkRead(ctx context.Context, threadID int64, staff bool) error {
	col := "user_read_at"
	if staff {
		col = "staff_read_at"
	}
	_, err := r.db.Exec(ctx, `UPDATE support_threads SET `+col+` = NOW() WHERE id = $1`, threadID)
	return err
}

func (r *supportRepository) SetStatus(ctx context.Context, threadID int64, status string, by *int64) error {
	_, err := r.db.Exec(ctx, `UPDATE support_threads SET status = $2,
		closed_at = CASE WHEN $2 = 'closed' THEN NOW() END, closed_by = CASE WHEN $2 = 'closed' THEN $3::bigint END,
		rating = CASE WHEN $2 = 'open' THEN NULL ELSE rating END, rating_note = CASE WHEN $2 = 'open' THEN '' ELSE rating_note END
		WHERE id = $1`, threadID, status, by)
	return err
}

func (r *supportRepository) Rate(ctx context.Context, threadID int64, rating int, note string) error {
	_, err := r.db.Exec(ctx, `UPDATE support_threads SET rating = $2, rating_note = $3, status = 'closed',
		closed_at = COALESCE(closed_at, NOW()) WHERE id = $1`, threadID, rating, note)
	return err
}

func (r *supportRepository) Unread(ctx context.Context, userID int64) (int, *model.SupportThread, error) {
	list, err := r.Threads(ctx, SupportFilter{UserID: userID, Limit: 200})
	if err != nil {
		return 0, nil, err
	}
	n := 0
	var latest *model.SupportThread
	for i := range list {
		if list[i].Unread > 0 {
			n++
			if latest == nil {
				latest = &list[i]
			}
		}
	}
	return n, latest, nil
}

func (r *supportRepository) StaffUnread(ctx context.Context, topics []string) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM support_threads t WHERE ($1::text[] IS NULL OR t.topic = ANY($1))
		AND EXISTS (SELECT 1 FROM support_messages m WHERE m.thread_id = t.id AND m.sender = 'user' AND m.created_at > t.staff_read_at)`,
		topicsArg(topics)).Scan(&n)
	return n, err
}

func topicsArg(topics []string) []string {
	if len(topics) == 0 {
		return nil
	}
	return topics
}
