package repository

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vuathau/backend/internal/model"
)

// Payable: hồ sơ đã duyệt được vào phiếu chi (bảng houses đặt tên h). Hồ sơ Messenger còn nhãn "Chờ phân loại" (chưa
// điền địa chỉ, nhà thầu) không được trả, kể cả hồ sơ đã duyệt trước khi có quy tắc này (slide Mai 19/12/2026 mục 3).
// hồ sơ thẩm định viên tự chụp (by_appraiser) không tính tiền CTV: không vào phiếu chi
const Payable = `h.dup NOT LIKE '` + model.LooseLabel + `%' AND NOT h.by_appraiser`

type showTestKey struct{}

// ShowTest: số liệu chi trả tính cả tài khoản thử (ô "Hiện tài khoản thử"). Mặc định chỉ tính CTV thật
// (slide Mai 19/12/2026 mục 15).
func ShowTest(ctx context.Context, on bool) context.Context {
	return context.WithValue(ctx, showTestKey{}, on)
}

// ShowsTest: ctx có tính tài khoản thử không.
func ShowsTest(ctx context.Context) bool {
	on, _ := ctx.Value(showTestKey{}).(bool)
	return on
}

// realCTV: điều kiện SQL bỏ phiếu chi (bảng batches đặt tên b) của tài khoản thử; rỗng khi ShowTest.
func realCTV(ctx context.Context) string {
	if ShowsTest(ctx) {
		return ""
	}
	return ` AND NOT EXISTS (SELECT 1 FROM users tu WHERE tu.id = b.ctv_id AND tu.is_test)`
}

// Lỗi khi lập phiếu chi.
var (
	ErrStale      = errors.New("danh sách hồ sơ hoặc thưởng/trừ vừa thay đổi")
	ErrNotEnough  = errors.New("chưa đủ số hồ sơ đã duyệt")
	ErrZeroTotal  = errors.New("tổng tiền phải lớn hơn 0")
	ErrNotPayable = errors.New("phiếu chi đã huỷ")
)

// PayInput: những gì kế toán nhìn thấy lúc bấm trả. Nil = không đối chiếu.
type PayInput struct {
	CTVID    int64
	By       int64
	Ref      string
	PayMin   int
	HouseIDs []int64
	// Pick: chỉ trả HouseIDs (phải là hồ sơ chờ thanh toán của CTV này, không trùng); còn lại vẫn chờ thanh toán
	Pick      bool
	AdjIDs    []int64
	SeenTotal *int64
	// Reason: lý do trả ngoại lệ khi CTV chưa đủ PayMin hồ sơ (phiếu vẫn cần ít nhất 1 hồ sơ hay 1 khoản thưởng/trừ).
	// Rỗng = theo PayMin.
	Reason string
}

// Period: 1 dòng báo cáo theo ngày / tuần / tháng.
type Period struct {
	Key     string `json:"key"`
	Batches int    `json:"batches"`
	CTVs    int    `json:"ctvs"`
	Houses  int    `json:"houses"`
	Total   int64  `json:"total"`
}

// BatchStats: tổng quan phiếu chi trong 1 khoảng (trang Phiếu chi). Tiền = cộng batches.total như TotalPaid / Periods.
type BatchStats struct {
	Paid          int   `json:"paid"`           // số phiếu đã chi
	PaidTotal     int64 `json:"paid_total"`     // tổng tiền phiếu đã chi
	Houses        int   `json:"houses"`         // hồ sơ trong phiếu đã chi (như Periods)
	CTVs          int   `json:"ctvs"`           // số CTV đã nhận tiền
	Canceled      int   `json:"canceled"`       // số phiếu đã huỷ
	CanceledTotal int64 `json:"canceled_total"` // tiền các phiếu đã huỷ (không tính vào đã chi)
}

// PerCTV: 1 dòng báo cáo theo CTV.
type PerCTV struct {
	CTVID    *int64 `json:"ctv_id"`
	Name     string `json:"name"`
	Username string `json:"username"`
	InboxTel string `json:"-"`     // SĐT bên Messenger (thô), service chuẩn hoá vào Phone
	Phone    string `json:"phone"` // SĐT gọi được ("" nếu CTV Messenger chưa có SĐT), không bao giờ là mã "mess_..."
	Batches  int    `json:"batches"`
	Houses   int    `json:"houses"`
	Total    int64  `json:"total"`
}

// PaidLine: 1 khoản đã chi (hồ sơ hoặc thưởng/trừ) cho file Excel báo cáo.
type PaidLine struct {
	At       time.Time
	BatchID  int64
	Name     string
	Username string
	InboxTel string
	Bank     string
	Item     string
	Detail   string
	Amount   int64
	Ref      string
}

type PaymentRepository interface {
	// Owed: CTV có hồ sơ đã duyệt chưa trả hoặc thưởng/trừ chưa trả (ctvID = 0: mọi CTV); tổng đã cộng thưởng/trừ.
	// Đủ điều kiện trả ngay hay chưa: service.payQueue (1 quy tắc chung cho mọi trang).
	Owed(ctx context.Context, ctvID int64) ([]model.PayRow, error)
	// Pay lập 1 phiếu chi gồm mọi hồ sơ đã duyệt + thưởng/trừ chưa trả của CTV, trong 1 giao dịch.
	Pay(ctx context.Context, in PayInput) (int64, int64, error)

	Batches(ctx context.Context, limit int) ([]model.Batch, error)
	TotalPaid(ctx context.Context) (int64, error)
	// BatchStats: số phiếu / tiền / hồ sơ / CTV của phiếu chi lập trong [from, to).
	BatchStats(ctx context.Context, from, to time.Time) (BatchStats, error)
	Batch(ctx context.Context, id int64) (*model.Batch, error)
	SetRef(ctx context.Context, id int64, ref string) error
	SetReceipt(ctx context.Context, id int64, name string) error
	// Cancel huỷ phiếu: hồ sơ về chờ thanh toán, thưởng/trừ về chưa trả. Trả id các hồ sơ.
	// Danh sách hồ sơ của phiếu vẫn giữ trong batch_houses (trang phiếu chi hiện "đã huỷ").
	Cancel(ctx context.Context, id int64) ([]int64, error)
	Payouts(ctx context.Context, ctvID int64) ([]model.Payout, error)

	Adjustments(ctx context.Context, ctvID int64, pendingOnly bool) ([]model.Adjustment, error)
	// HouseAdjustments: thưởng / trừ gắn với 1 hồ sơ.
	HouseAdjustments(ctx context.Context, houseID int64) ([]model.Adjustment, error)
	// BatchAdjustments: thưởng / trừ của phiếu; phiếu đã huỷ lấy bản chụp lúc huỷ (batch_adjustments).
	BatchAdjustments(ctx context.Context, batchID, ctvID int64) ([]model.Adjustment, error)
	// BatchAmounts: tiền từng hồ sơ lúc lập phiếu (batch_houses).
	BatchAmounts(ctx context.Context, batchID int64) (map[int64]int64, error)
	AddAdjustment(ctx context.Context, a *model.Adjustment) error
	Adjustment(ctx context.Context, id int64) (*model.Adjustment, error)
	DeleteAdjustment(ctx context.Context, id int64) error

	Periods(ctx context.Context, keySQL string, from, to time.Time) ([]Period, error)
	PerCTV(ctx context.Context, from, to time.Time) ([]PerCTV, error)
	PaidLines(ctx context.Context, from, to time.Time) ([]PaidLine, error)
}

type paymentRepository struct {
	db *pgxpool.Pool
}

func NewPaymentRepository(db *pgxpool.Pool) PaymentRepository {
	return &paymentRepository{db: db}
}

func (r *paymentRepository) Owed(ctx context.Context, ctvID int64) ([]model.PayRow, error) {
	// wait_since: ngày duyệt hồ sơ cũ nhất đang chờ trả (lần "Duyệt" cuối; hồ sơ không có lịch sử: lần gửi cuối)
	rows, err := r.db.Query(ctx, `
		SELECT u.id, u.name, u.username, COALESCE(u.inbox_info->>'phone', ''), u.bank, COUNT(h.id), COALESCE(SUM(h.amount), 0) + `+adjPendSQL+`,
			MIN(COALESCE((SELECT MAX(l.at) FROM house_logs l WHERE l.house_id = h.id AND l.action = 'Duyệt'), h.last_sent_at, h.created_at)),
			(SELECT COUNT(*) FROM complaints c WHERE c.ctv_id = u.id AND c.resolved_at IS NULL), u.bank_reminded_at, u.is_test,
			COALESCE(u.inbox_info->>'name', '')
		FROM users u LEFT JOIN houses h ON h.ctv_id = u.id AND h.status = 'da_duyet' AND `+Payable+`
		WHERE u.locked < 2 AND ($1 = 0 OR u.id = $1)
			AND (h.id IS NOT NULL OR EXISTS (SELECT 1 FROM adjustments a WHERE a.ctv_id = u.id AND a.batch_id IS NULL))
		GROUP BY u.id ORDER BY COUNT(h.id) DESC, 7 DESC, u.id`, ctvID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.PayRow{}
	for rows.Next() {
		var p model.PayRow
		if err := rows.Scan(&p.CTVID, &p.Name, &p.Username, &p.InboxTel, &p.Bank, &p.HouseCount, &p.Total, &p.WaitSince,
			&p.Complaints, &p.BankRemindedAt, &p.IsTest, &p.MessengerName); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *paymentRepository) Pay(ctx context.Context, in PayInput) (int64, int64, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Khoá dòng CTV: 2 lần bấm cùng lúc không trả trùng. CTV chưa có tài khoản nhận tiền trong hệ thống vẫn lập phiếu được
	// (22/12/2026: kế toán có STK ở danh sách riêng, không đợi CTV nhập trong app; trước đây chặn theo slide 19/12 mục 2).
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, in.CTVID); err != nil {
		return 0, 0, err
	}
	type item struct {
		ID     int64
		Amount int64
	}
	load := func(q string) ([]item, error) {
		rows, err := tx.Query(ctx, q, in.CTVID)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowToStructByPos[item])
	}
	houses, err := load(`SELECT id, amount FROM houses h WHERE ctv_id = $1 AND status = 'da_duyet' AND ` + Payable + ` ORDER BY id FOR UPDATE`)
	if err != nil {
		return 0, 0, err
	}
	adjs, err := load(`SELECT id, amount FROM adjustments WHERE ctv_id = $1 AND batch_id IS NULL ORDER BY id FOR UPDATE`)
	if err != nil {
		return 0, 0, err
	}
	sorted := func(s []int64) []int64 { c := slices.Clone(s); slices.Sort(c); return c }
	if in.Pick {
		want := sorted(in.HouseIDs)
		owed := map[int64]bool{}
		for _, h := range houses {
			owed[h.ID] = true
		}
		for i, id := range want {
			if !owed[id] || (i > 0 && want[i-1] == id) {
				return 0, 0, ErrStale
			}
		}
		houses = slices.DeleteFunc(houses, func(h item) bool { return !slices.Contains(want, h.ID) })
	}
	var total int64
	hids, aids := []int64{}, []int64{}
	for _, h := range houses {
		total += h.Amount
		hids = append(hids, h.ID)
	}
	for _, a := range adjs {
		total += a.Amount
		aids = append(aids, a.ID)
	}
	if (in.HouseIDs != nil && !slices.Equal(sorted(in.HouseIDs), hids)) ||
		(in.AdjIDs != nil && !slices.Equal(sorted(in.AdjIDs), aids)) ||
		(in.SeenTotal != nil && *in.SeenTotal != total) {
		return 0, 0, ErrStale
	}
	// phiếu chỉ gồm khoản cộng / khấu trừ (CTV đã được trả hết hồ sơ) cũng lập được. Chưa đủ PayMin hồ sơ: thanh toán ngoại lệ,
	// lý do không bắt buộc (22/12/2026; trước đây bắt buộc)
	early := len(houses) < in.PayMin
	if len(houses)+len(adjs) == 0 {
		return 0, 0, ErrNotEnough
	}
	if total <= 0 {
		return 0, 0, ErrZeroTotal
	}
	var bid int64
	// ctv_bank: chụp lại tài khoản nhận lúc lập phiếu (CTV đổi ngân hàng sau đó không làm sai phiếu cũ)
	if err := tx.QueryRow(ctx, `INSERT INTO batches (status, total, ref, created_by, ctv_id, ctv_bank)
		VALUES ('da_chi', $1, $2, $3, $4, (SELECT bank FROM users WHERE id = $4))
		RETURNING id`, total, in.Ref, in.By, in.CTVID).Scan(&bid); err != nil {
		return 0, 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE houses SET status = 'da_chi', batch_id = $1 WHERE id = ANY($2)`, bid, hids); err != nil {
		return 0, 0, err
	}
	// batch_houses: hồ sơ của phiếu, còn giữ sau khi huỷ phiếu (lúc đó houses.batch_id bị gỡ)
	if _, err := tx.Exec(ctx, `INSERT INTO batch_houses (batch_id, house_id, amount)
		SELECT $1, id, amount FROM houses WHERE id = ANY($2)`, bid, hids); err != nil {
		return 0, 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE adjustments SET batch_id = $1 WHERE id = ANY($2)`, bid, aids); err != nil {
		return 0, 0, err
	}
	note := pluralNote(len(hids), len(aids), total, in.Ref)
	if early {
		note += ", thanh toán ngoại lệ (chưa đủ " + itoa64(int64(in.PayMin)) + " hồ sơ)"
		if in.Reason != "" {
			note += ": " + in.Reason
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO house_logs (user_id, action, batch_id, note) VALUES ($1, 'Đã thanh toán', $2, $3)`,
		in.By, bid, note); err != nil {
		return 0, 0, err
	}
	return bid, total, tx.Commit(ctx)
}

func pluralNote(houses, adjs int, total int64, ref string) string {
	s := itoa64(int64(houses)) + " hồ sơ"
	if adjs > 0 {
		s += ", " + itoa64(int64(adjs)) + " khoản cộng / khấu trừ"
	}
	s += ", " + moneyStr(total)
	if ref != "" {
		s += ", mã giao dịch " + ref
	}
	return s
}

// batchSelect: tài khoản nhận = bản chụp lúc lập phiếu (phiếu lập trước khi có cột ctv_bank: tài khoản hiện tại của CTV);
// số hồ sơ theo batch_houses nên phiếu đã huỷ vẫn giữ số hồ sơ đã nằm trong phiếu.
const batchSelect = `SELECT b.id, b.status, b.total, b.ref, b.receipt, b.ctv_id, COALESCE(u.name, ''), COALESCE(u.username, ''),
	COALESCE(u.inbox_info->>'phone', ''), COALESCE(b.ctv_bank, u.bank, ''), b.created_by, COALESCE(k.name, ''), b.created_at,
	GREATEST((SELECT COUNT(*) FROM batch_houses WHERE batch_id = b.id), (SELECT COUNT(*) FROM houses WHERE batch_id = b.id)),
	COALESCE(u.is_test, FALSE)
	FROM batches b LEFT JOIN users u ON u.id = b.ctv_id LEFT JOIN users k ON k.id = b.created_by `

func scanBatch(row pgx.Row) (*model.Batch, error) {
	var b model.Batch
	err := row.Scan(&b.ID, &b.Status, &b.Total, &b.Ref, &b.Receipt, &b.CTVID, &b.CTVName, &b.CTVLogin, &b.CTVInboxTel, &b.CTVBank,
		&b.CreatedBy, &b.ByName, &b.CreatedAt, &b.HouseCount, &b.CTVTest)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	b.HasReceipt = b.Receipt != ""
	if b.HasReceipt {
		b.ReceiptVersion = b.Receipt
		if i := len(b.Receipt) - 12; i > 0 { // "<id>-<8 hex>.jpg": dùng phần ngẫu nhiên làm phiên bản
			b.ReceiptVersion = b.Receipt[i : len(b.Receipt)-4]
		}
	}
	return &b, nil
}

func (r *paymentRepository) Batches(ctx context.Context, limit int) ([]model.Batch, error) {
	rows, err := r.db.Query(ctx, batchSelect+`WHERE TRUE`+realCTV(ctx)+` ORDER BY b.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Batch{}
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}

func (r *paymentRepository) TotalPaid(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.QueryRow(ctx, `SELECT COALESCE(SUM(b.total), 0) FROM batches b WHERE b.status = 'da_chi'`+realCTV(ctx)).Scan(&n)
	return n, err
}

func (r *paymentRepository) BatchStats(ctx context.Context, from, to time.Time) (BatchStats, error) {
	var s BatchStats
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE b.status = 'da_chi'), COALESCE(SUM(b.total) FILTER (WHERE b.status = 'da_chi'), 0),
			COALESCE(SUM((SELECT COUNT(*) FROM houses WHERE batch_id = b.id)) FILTER (WHERE b.status = 'da_chi'), 0),
			COUNT(DISTINCT b.ctv_id) FILTER (WHERE b.status = 'da_chi'),
			COUNT(*) FILTER (WHERE b.status = 'huy'), COALESCE(SUM(b.total) FILTER (WHERE b.status = 'huy'), 0)
		FROM batches b WHERE b.created_at >= $1 AND b.created_at < $2`+realCTV(ctx), from, to).
		Scan(&s.Paid, &s.PaidTotal, &s.Houses, &s.CTVs, &s.Canceled, &s.CanceledTotal)
	return s, err
}

func (r *paymentRepository) Batch(ctx context.Context, id int64) (*model.Batch, error) {
	return scanBatch(r.db.QueryRow(ctx, batchSelect+`WHERE b.id = $1`, id))
}

func (r *paymentRepository) SetRef(ctx context.Context, id int64, ref string) error {
	tag, err := r.db.Exec(ctx, `UPDATE batches SET ref = $2 WHERE id = $1 AND status = 'da_chi'`, id, ref)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotPayable
	}
	return err
}

// SetReceipt: chỉ phiếu chưa huỷ (đã huỷ: ErrNotPayable).
func (r *paymentRepository) SetReceipt(ctx context.Context, id int64, name string) error {
	tag, err := r.db.Exec(ctx, `UPDATE batches SET receipt = $2 WHERE id = $1 AND status = 'da_chi'`, id, name)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotPayable
	}
	return err
}

func (r *paymentRepository) Cancel(ctx context.Context, id int64) ([]int64, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE batches SET status = 'huy' WHERE id = $1 AND status = 'da_chi'`, id)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotPayable
	}
	rows, err := tx.Query(ctx, `UPDATE houses SET status = 'da_duyet', batch_id = NULL WHERE batch_id = $1 RETURNING id`, id)
	if err != nil {
		return nil, err
	}
	hids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO batch_adjustments (batch_id, adjustment_id, ctv_id, amount, note, created_by, created_at)
		SELECT batch_id, id, ctv_id, amount, note, created_by, created_at FROM adjustments WHERE batch_id = $1
		ON CONFLICT DO NOTHING`, id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE adjustments SET batch_id = NULL WHERE batch_id = $1`, id); err != nil {
		return nil, err
	}
	slices.Sort(hids)
	return hids, tx.Commit(ctx)
}

func (r *paymentRepository) Payouts(ctx context.Context, ctvID int64) ([]model.Payout, error) {
	rows, err := r.db.Query(ctx, `
		SELECT b.id, b.created_at, b.ref, COUNT(h.id),
			COALESCE(SUM(h.amount), 0) + COALESCE((SELECT SUM(a.amount) FROM adjustments a WHERE a.batch_id = b.id AND a.ctv_id = $1), 0)
		FROM batches b LEFT JOIN houses h ON h.batch_id = b.id AND h.ctv_id = $1
		WHERE b.status = 'da_chi' AND (b.ctv_id = $1 OR h.id IS NOT NULL)
		GROUP BY b.id ORDER BY b.id DESC`, ctvID) // phiếu chỉ có thưởng / trừ (không hồ sơ): lọc theo chủ phiếu
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Payout{}
	for rows.Next() {
		var p model.Payout
		if err := rows.Scan(&p.ID, &p.CreatedAt, &p.Ref, &p.HouseCount, &p.Total); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

const adjSelect = `SELECT a.id, a.ctv_id, a.amount, a.note, a.batch_id, a.created_by, COALESCE(k.name, ''), a.created_at, a.house_id
	FROM adjustments a LEFT JOIN users k ON k.id = a.created_by `

// batchAdjSelect: khoản đang gắn phiếu + bản chụp của phiếu đã huỷ (huỷ xong thì adjustments.batch_id về NULL).
const batchAdjSelect = `SELECT a.id, a.ctv_id, a.amount, a.note, a.batch_id, a.created_by, COALESCE(k.name, ''), a.created_at, a.house_id
	FROM (SELECT id, ctv_id, amount, note, batch_id, created_by, created_at, house_id FROM adjustments WHERE batch_id = $1
		UNION ALL SELECT s.adjustment_id, s.ctv_id, s.amount, s.note, s.batch_id, s.created_by, s.created_at, x.house_id
		FROM batch_adjustments s LEFT JOIN adjustments x ON x.id = s.adjustment_id WHERE s.batch_id = $1) a
	LEFT JOIN users k ON k.id = a.created_by `

func (r *paymentRepository) adjs(ctx context.Context, q string, args ...any) ([]model.Adjustment, error) {
	return r.adjRows(ctx, adjSelect+q, args...)
}

func (r *paymentRepository) adjRows(ctx context.Context, q string, args ...any) ([]model.Adjustment, error) {
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Adjustment{}
	for rows.Next() {
		var a model.Adjustment
		if err := rows.Scan(&a.ID, &a.CTVID, &a.Amount, &a.Note, &a.BatchID, &a.CreatedBy, &a.ByName, &a.CreatedAt, &a.HouseID); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *paymentRepository) Adjustments(ctx context.Context, ctvID int64, pendingOnly bool) ([]model.Adjustment, error) {
	if pendingOnly {
		return r.adjs(ctx, `WHERE a.ctv_id = $1 AND a.batch_id IS NULL ORDER BY a.id DESC`, ctvID)
	}
	return r.adjs(ctx, `WHERE a.ctv_id = $1 ORDER BY a.id DESC`, ctvID)
}

func (r *paymentRepository) HouseAdjustments(ctx context.Context, houseID int64) ([]model.Adjustment, error) {
	return r.adjs(ctx, `WHERE a.house_id = $1 ORDER BY a.id`, houseID)
}

func (r *paymentRepository) BatchAdjustments(ctx context.Context, batchID, ctvID int64) ([]model.Adjustment, error) {
	return r.adjRows(ctx, batchAdjSelect+`WHERE $2 = 0 OR a.ctv_id = $2 ORDER BY a.id`, batchID, ctvID)
}

func (r *paymentRepository) BatchAmounts(ctx context.Context, batchID int64) (map[int64]int64, error) {
	rows, err := r.db.Query(ctx, `SELECT house_id, amount FROM batch_houses WHERE batch_id = $1`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, a int64
		if err := rows.Scan(&id, &a); err != nil {
			return nil, err
		}
		out[id] = a
	}
	return out, rows.Err()
}

func (r *paymentRepository) AddAdjustment(ctx context.Context, a *model.Adjustment) error {
	return r.db.QueryRow(ctx, `INSERT INTO adjustments (ctv_id, amount, note, created_by, house_id) VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at`, a.CTVID, a.Amount, a.Note, a.CreatedBy, a.HouseID).Scan(&a.ID, &a.CreatedAt)
}

func (r *paymentRepository) Adjustment(ctx context.Context, id int64) (*model.Adjustment, error) {
	list, err := r.adjs(ctx, `WHERE a.id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

func (r *paymentRepository) DeleteAdjustment(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM adjustments WHERE id = $1 AND batch_id IS NULL`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// Periods: keySQL là biểu thức nhóm đã kiểm (không lấy từ người dùng).
func (r *paymentRepository) Periods(ctx context.Context, keySQL string, from, to time.Time) ([]Period, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+keySQL+` AS k, COUNT(*), COUNT(DISTINCT b.ctv_id),
			COALESCE(SUM((SELECT COUNT(*) FROM houses WHERE batch_id = b.id)), 0), COALESCE(SUM(b.total), 0)
		FROM batches b WHERE b.status = 'da_chi' AND b.created_at >= $1 AND b.created_at < $2`+realCTV(ctx)+`
		GROUP BY k ORDER BY k DESC`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Period{}
	for rows.Next() {
		var p Period
		if err := rows.Scan(&p.Key, &p.Batches, &p.CTVs, &p.Houses, &p.Total); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *paymentRepository) PerCTV(ctx context.Context, from, to time.Time) ([]PerCTV, error) {
	rows, err := r.db.Query(ctx, `
		SELECT b.ctv_id, COALESCE(u.name, ''), COALESCE(u.username, ''), COALESCE(MAX(u.inbox_info->>'phone'), ''), COUNT(*),
			COALESCE(SUM((SELECT COUNT(*) FROM houses WHERE batch_id = b.id)), 0), COALESCE(SUM(b.total), 0)
		FROM batches b LEFT JOIN users u ON u.id = b.ctv_id
		WHERE b.status = 'da_chi' AND b.created_at >= $1 AND b.created_at < $2`+realCTV(ctx)+`
		GROUP BY b.ctv_id, u.name, u.username ORDER BY 7 DESC`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PerCTV{}
	for rows.Next() {
		var p PerCTV
		if err := rows.Scan(&p.CTVID, &p.Name, &p.Username, &p.InboxTel, &p.Batches, &p.Houses, &p.Total); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *paymentRepository) PaidLines(ctx context.Context, from, to time.Time) ([]PaidLine, error) {
	rows, err := r.db.Query(ctx, `
		SELECT b.created_at, b.id, u.name, u.username, COALESCE(u.inbox_info->>'phone', ''), COALESCE(b.ctv_bank, u.bank),
			'Hồ sơ #' || h.id, h.address, h.amount, b.ref
		FROM batches b JOIN houses h ON h.batch_id = b.id JOIN users u ON u.id = h.ctv_id
		WHERE b.status = 'da_chi' AND b.created_at >= $1 AND b.created_at < $2`+realCTV(ctx)+`
		UNION ALL
		SELECT b.created_at, b.id, u.name, u.username, COALESCE(u.inbox_info->>'phone', ''), COALESCE(b.ctv_bank, u.bank),
			'Thưởng / trừ', a.note, a.amount, b.ref
		FROM batches b JOIN adjustments a ON a.batch_id = b.id JOIN users u ON u.id = a.ctv_id
		WHERE b.status = 'da_chi' AND b.created_at >= $1 AND b.created_at < $2`+realCTV(ctx)+`
		ORDER BY 1, 2`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PaidLine{}
	for rows.Next() {
		var l PaidLine
		if err := rows.Scan(&l.At, &l.BatchID, &l.Name, &l.Username, &l.InboxTel, &l.Bank, &l.Item, &l.Detail, &l.Amount, &l.Ref); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func itoa64(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	var b [24]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			break
		}
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// moneyStr "35.000đ" (trùng service.Money, để repository không phụ thuộc service).
func moneyStr(n int64) string {
	s := itoa64(n)
	neg := s[0] == '-'
	if neg {
		s = s[1:]
	}
	out := []byte{}
	for i := range len(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, s[i])
	}
	if neg {
		return "-" + string(out) + "đ"
	}
	return string(out) + "đ"
}
