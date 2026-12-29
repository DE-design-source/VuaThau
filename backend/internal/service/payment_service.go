package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/imaging"
	"vuathau/backend/internal/pkg/xlsx"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/storage"
)

type Accounting struct {
	Ready   []model.PayRow `json:"ready"`
	Waiting []model.PayRow `json:"waiting"`
	// Total: tổng của CTV đủ điều kiện trả ngay (= Owed.ReadyAmount). Tổng chờ thanh toán của mọi CTV: Owed.Amount.
	Total int64       `json:"total"`
	Owed  OwedSummary `json:"owed"`
}

type PayItem struct {
	CTVID int64 `json:"ctv_id"`
	Total int64 `json:"total"`
}

type PayManyResult struct {
	Message string  `json:"message"`
	Paid    []int64 `json:"paid"`
	Skipped int     `json:"skipped"`
}

type PayoutPage struct {
	User  *model.User `json:"user"`
	Phone string      `json:"phone"` // SĐT gọi được của CTV ("" nếu chưa có)
	// MessengerName: tên bên Messenger, để so với tên chủ tài khoản
	MessengerName string             `json:"messenger_name"`
	Bank          model.Bank         `json:"bank"`
	Rows          []model.House      `json:"rows"`
	Adjustments   []model.Adjustment `json:"adjustments"`
	Total         int64              `json:"total"`
	Memo          string             `json:"memo"`
}

type PayInput struct {
	HouseIDs []int64 `json:"house_ids"`
	// Pick: trả lẻ (19/12/2026): HouseIDs là các hồ sơ kế toán chọn (1 phần hồ sơ chờ thanh toán); không có thì HouseIDs
	// phải đủ mọi hồ sơ chờ thanh toán như trước.
	Pick          bool    `json:"pick"`
	AdjustmentIDs []int64 `json:"adjustment_ids"`
	Ref           string  `json:"ref"`
	// Trả ngoại lệ khi CTV chưa đủ số hồ sơ tối thiểu: bắt buộc ghi lý do (vào lịch sử phiếu chi)
	Exception bool   `json:"exception"`
	Reason    string `json:"reason"`
	// Total: tổng tiền kế toán đang thấy (số đã chuyển khoản). Có gửi thì máy chủ so với tổng lúc lập phiếu, lệch là báo
	// (admin vừa sửa tiền / xoá ảnh hồ sơ). nil: app / web cũ không gửi, không so.
	Total *int64 `json:"total"`
}

type BatchList struct {
	Rows      []model.Batch `json:"rows"`
	TotalPaid int64         `json:"total_paid"`
	// Limit: số phiếu tối đa trả về; Truncated: còn phiếu cũ hơn không hiện.
	Limit     int  `json:"limit"`
	Truncated bool `json:"truncated"`
	// Owed: hồ sơ đã duyệt chưa trả (chờ thanh toán), để trang Phiếu chi chỉ đường sang lập phiếu.
	Owed OwedSummary `json:"owed"`
}

// BatchSummary: khối tổng quan trang Phiếu chi theo khoảng ngày lọc (from / to rỗng: không giới hạn phía đó).
type BatchSummary struct {
	From string `json:"from"`
	To   string `json:"to"`
	repository.BatchStats
	// Months: tiền đã chi theo tháng trong khoảng, tối đa summaryMonths tháng gần nhất, tháng cũ trước.
	Months []repository.Period `json:"months"`
	// Days: tiền đã chi 7 ngày gần nhất tới hôm nay (đường nhỏ trong ô "Đã chi", slide Mai 19/12/2026 mục 18), không
	// theo khoảng lọc; ngày không chi không có dòng. Ngày cũ trước.
	Days []repository.Period `json:"days"`
}

const summaryMonths = 12

type BatchDetail struct {
	Batch       *model.Batch       `json:"batch"`
	Rows        []model.House      `json:"rows"`
	Adjustments []model.Adjustment `json:"adjustments"`
	Logs        []model.Log        `json:"logs"`
	Total       int64              `json:"total"`
}

type Flow struct {
	Submitted int `json:"submitted"`
	Approved  int `json:"approved"`
	Returned  int `json:"returned"`
	Rejected  int `json:"rejected"`
}

// FlowPeriod: luồng hồ sơ trong 1 ngày / tuần / tháng (theo lúc thao tác).
type FlowPeriod struct {
	Key string `json:"key"`
	Flow
}

// FlowCTV: luồng hồ sơ của 1 CTV (chủ hồ sơ) trong khoảng.
type FlowCTV struct {
	CTVID    *int64 `json:"ctv_id"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Flow
}

type Report struct {
	From    string              `json:"from"`
	To      string              `json:"to"`
	Group   string              `json:"group"`
	Periods []repository.Period `json:"periods"`
	PerCTV  []repository.PerCTV `json:"per_ctv"`
	Flow    Flow                `json:"flow"`
	NewCTVs int                 `json:"new_ctvs"`
	Total   int64               `json:"total"`
	Batches int                 `json:"batches"`
	Houses  int                 `json:"houses"`
	// Luồng hồ sơ (gửi / duyệt / trả lại / từ chối) theo nhóm thời gian và theo CTV:
	// web vẽ khi khoảng này chưa chi khoản nào.
	FlowPeriods []FlowPeriod `json:"flow_periods"`
	FlowPerCTV  []FlowCTV    `json:"flow_per_ctv"`
}

// Config: hằng số chung cho app và web (GET /config).
type Config struct {
	Statuses       map[string]model.StatusInfo `json:"statuses"`
	StatusOrder    []string                    `json:"status_order"`
	MinPhotos      int                         `json:"min_photos"`
	MaxPhotos      int                         `json:"max_photos"`
	PayMin         int                         `json:"pay_min"`
	Pay            []int64                     `json:"pay"`
	Stages         []string                    `json:"stages"`
	Banks          []string                    `json:"banks"`
	Reasons        map[string][]string         `json:"reasons"`
	GoogleClientID string                      `json:"google_client_id"`
	// 34 tỉnh, thành từ 1/7/2025 (mã, tên, tỉnh cũ nhập vào)
	Provinces []province.Province `json:"provinces"`
	// Chức năng / loại CTV (admin sửa ở Cấu hình)
	CTVKinds []string `json:"ctv_kinds"`
	// Thưởng hồ sơ có video: luôn 0 từ 29/12/2026 (bỏ video); giữ trường để app bản cũ đọc được, không hiện tiền video
	VideoBonus int64 `json:"video_bonus"`
	// Loại công trình (ô chọn trên app, ô lọc bản đồ): [{key, label}]. Khác ctv_kinds (chức năng CTV).
	Kinds []model.Kind `json:"kinds"`
	// Câu mẫu ghi chú thẩm định (slide 31), admin sửa ở Cấu hình.
	AppraisalTips model.AppraisalTips `json:"appraisal_tips"`
	// PlanMenu: hiện mục Xem quy hoạch trên menu nhân viên (admin bật tắt ở Cấu hình)
	PlanMenu bool `json:"plan_menu"`
}

type PaymentService interface {
	Config(ctx context.Context, googleClientID string) (*Config, error)
	Settings(ctx context.Context) (model.Settings, error)
	SaveSettings(ctx context.Context, by *model.User, in model.SettingsInput) (string, model.Settings, error)
	// SavePlanMenu: bật / tắt mục Xem quy hoạch trên menu nhân viên.
	SavePlanMenu(ctx context.Context, by *model.User, on bool) (string, error)

	// Accounting: withTest: tính cả tài khoản thử (slide Mai 19/12/2026 mục 15)
	Accounting(ctx context.Context, withTest bool) (*Accounting, error)
	Export(ctx context.Context, format string, ids []int64) ([]byte, string, string, error)
	PayMany(ctx context.Context, by *model.User, ref string, items []PayItem) (*PayManyResult, error)
	Payout(ctx context.Context, ctvID int64) (*PayoutPage, error)
	Pay(ctx context.Context, by *model.User, ctvID int64, in PayInput) (string, int64, error)

	Batches(ctx context.Context) (*BatchList, error)
	BatchSummary(ctx context.Context, from, to string) (*BatchSummary, error)
	Batch(ctx context.Context, u *model.User, id int64) (*BatchDetail, error)
	SetRef(ctx context.Context, by *model.User, id int64, ref string) (string, error)
	Cancel(ctx context.Context, by *model.User, id int64, reason string) (string, error)
	UploadReceipt(ctx context.Context, by *model.User, id int64, data []byte) (string, error)
	Receipt(ctx context.Context, u *model.User, id int64) ([]byte, error)

	// AddAdjustment: houseID: hồ sơ liên quan (tuỳ chọn, phải là hồ sơ của CTV này)
	AddAdjustment(ctx context.Context, by *model.User, ctvID, amount int64, reason string, houseID *int64) (string, error)
	DeleteAdjustment(ctx context.Context, by *model.User, id int64) (string, error)

	Report(ctx context.Context, from, to, group string) (*Report, error)
	ReportExport(ctx context.Context, from, to string) ([]byte, string, error)
}

type paymentService struct {
	payments repository.PaymentRepository
	houses   repository.HouseRepository
	photos   repository.PhotoRepository
	users    repository.UserRepository
	logs     repository.LogRepository
	settings repository.SettingsRepository
	files    *storage.Files
	now      func() time.Time
}

func NewPaymentService(payments repository.PaymentRepository, houses repository.HouseRepository, photos repository.PhotoRepository,
	users repository.UserRepository, logs repository.LogRepository, settings repository.SettingsRepository, files *storage.Files) PaymentService {
	return &paymentService{payments: payments, houses: houses, photos: photos, users: users, logs: logs, settings: settings,
		files: files, now: time.Now}
}

func (s *paymentService) logBatch(ctx context.Context, by *model.User, action string, bid int64, text string) {
	_ = s.logs.Add(ctx, by.ID, action, nil, &bid, text)
}

// ---------- Cấu hình ----------

func (s *paymentService) Config(ctx context.Context, googleClientID string) (*Config, error) {
	st, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	kinds, err := s.settings.Kinds(ctx)
	if err != nil {
		return nil, err
	}
	tips, err := s.settings.Tips(ctx)
	if err != nil {
		return nil, err
	}
	reasons, err := s.settings.Reasons(ctx)
	if err != nil {
		return nil, err
	}
	if reasons == nil {
		reasons = Reasons
	}
	pay := make([]int64, model.MaxPhotos+1)
	for n := range pay {
		pay[n] = st.Amount(n)
	}
	return &Config{Statuses: model.Statuses, StatusOrder: model.StatusOrder, MinPhotos: st.MinPhotos, MaxPhotos: model.MaxPhotos,
		PayMin: st.PayMin, Pay: pay, Stages: model.Stages, Banks: Banks, Reasons: reasons, GoogleClientID: googleClientID, Provinces: province.All(),
		CTVKinds: kinds, VideoBonus: 0, Kinds: model.Kinds, AppraisalTips: tips, PlanMenu: st.PlanMenu}, nil
}

func (s *paymentService) SavePlanMenu(ctx context.Context, by *model.User, on bool) (string, error) {
	if err := s.settings.SaveFlag(ctx, "plan_menu", on); err != nil {
		return "", err
	}
	msg := "Đã tắt mục Xem quy hoạch."
	if on {
		msg = "Đã bật mục Xem quy hoạch."
	}
	_ = s.logs.Add(ctx, by.ID, ActSettings, nil, nil, msg)
	return msg, nil
}

func (s *paymentService) Settings(ctx context.Context) (model.Settings, error) {
	return s.settings.Get(ctx)
}

func (s *paymentService) SaveSettings(ctx context.Context, by *model.User, in model.SettingsInput) (string, model.Settings, error) {
	old, err := s.settings.Get(ctx)
	if err != nil {
		return "", old, err
	}
	if in.PriceMin == nil || in.PriceMore == nil {
		return "", old, fail(ErrInvalidInput, "Chưa lưu: chưa nhập đủ tiền 1 hồ sơ (ô tiền đang trống).")
	}
	n := model.Settings{PriceMin: *in.PriceMin, PriceMore: *in.PriceMore, MinPhotos: in.MinPhotos, PayMin: in.PayMin,
		DupDays: in.DupDays, DupRadiusM: in.DupRadiusM, PriceOut: old.PriceOut, VideoBonus: old.VideoBonus}
	if in.PriceOut != nil { // trang cấu hình bản cũ không gửi 2 ô này: giữ nguyên
		n.PriceOut = *in.PriceOut
	}
	if in.VideoBonus != nil {
		n.VideoBonus = *in.VideoBonus
	}
	if n.DupDays == 0 { // trang cấu hình bản cũ không gửi 2 ô này: giữ nguyên
		n.DupDays = old.DupDays
	}
	if n.DupRadiusM == 0 {
		n.DupRadiusM = old.DupRadiusM
	}
	switch {
	case n.DupDays < 1 || n.DupDays > 365:
		return "", old, fail(ErrInvalidInput, "Chưa lưu: số ngày chặn chụp trùng phải từ 1 đến 365.")
	case n.DupRadiusM < 10 || n.DupRadiusM > 1000:
		return "", old, fail(ErrInvalidInput, "Chưa lưu: bán kính coi là cùng công trình phải từ 10 đến 1000 m.")
	case n.MinPhotos < 1 || n.MinPhotos > model.MaxPhotos:
		return "", old, fail(ErrInvalidInput, "Chưa lưu: số ảnh đạt tối thiểu phải từ 1 đến %d.", model.MaxPhotos)
	case n.PriceMin < 0 || n.PriceMin > 10_000_000 || n.PriceMore < 0 || n.PriceMore > 10_000_000:
		return "", old, fail(ErrInvalidInput, "Chưa lưu: tiền 1 hồ sơ phải từ 0 đến 10.000.000đ.")
	case n.PriceOut < 0 || n.PriceOut > n.PriceMore:
		return "", old, fail(ErrInvalidInput, "Chưa lưu: tiền hồ sơ chỉ chụp ngoài phải từ 0 đến tiền hồ sơ đủ ảnh cao nhất (%d).", n.PriceMore)
	case n.VideoBonus < 0 || n.VideoBonus > 1_000_000:
		return "", old, fail(ErrInvalidInput, "Chưa lưu: thưởng video phải từ 0 đến 1.000.000đ.")
	case n.PayMin < 1 || n.PayMin > 100:
		return "", old, fail(ErrInvalidInput, "Chưa lưu: số hồ sơ để được thanh toán phải từ 1 đến 100.")
	}
	if n == old {
		return "Không có gì thay đổi.", old, nil
	}
	if err := s.settings.Save(ctx, n); err != nil {
		return "", old, err
	}
	diff := []string{}
	add := func(label string, a, b int64) {
		if a != b {
			diff = append(diff, fmt.Sprintf("%s: %d → %d", label, a, b))
		}
	}
	add(fmt.Sprintf("Tiền 1 hồ sơ đủ %d ảnh đạt", old.MinPhotos), old.PriceMin, n.PriceMin)
	add(fmt.Sprintf("Tiền 1 hồ sơ từ %d ảnh đạt", old.MinPhotos+1), old.PriceMore, n.PriceMore)
	add("Số ảnh đạt tối thiểu", int64(old.MinPhotos), int64(n.MinPhotos))
	add("Số hồ sơ để được thanh toán", int64(old.PayMin), int64(n.PayMin))
	add("Số ngày chặn chụp trùng", int64(old.DupDays), int64(n.DupDays))
	add("Bán kính cùng công trình (m)", int64(old.DupRadiusM), int64(n.DupRadiusM))
	add("Tiền tối đa hồ sơ chỉ chụp ngoài", old.PriceOut, n.PriceOut)
	add("Thưởng hồ sơ có video", old.VideoBonus, n.VideoBonus)
	_ = s.logs.Add(ctx, by.ID, ActSettings, nil, nil, strings.Join(diff, "; "))
	return "Đã lưu cấu hình. Giá mới áp dụng cho hồ sơ gửi duyệt từ bây giờ, hồ sơ đã gửi giữ giá cũ.", n, nil
}

// ---------- Kế toán ----------

// split: CTV đủ điều kiện trả ngay / chưa đủ, và tổng của nhóm đủ điều kiện (quy tắc chung: payQueue).
func (s *paymentService) split(ctx context.Context, withTest bool) ([]model.PayRow, []model.PayRow, int64, error) {
	ready, waiting, err := payQueue(ctx, s.payments, s.settings, withTest)
	if err != nil {
		return nil, nil, 0, err
	}
	return ready, waiting, owedSummary(ready, waiting).ReadyAmount, nil
}

func (s *paymentService) Accounting(ctx context.Context, withTest bool) (*Accounting, error) {
	ready, waiting, total, err := s.split(ctx, withTest)
	return &Accounting{Ready: ready, Waiting: waiting, Total: total, Owed: owedSummary(ready, waiting)}, err
}

// Export: file chuyển khoản hàng loạt cho CTV đủ điều kiện (ids rỗng: tất cả). Trả nội dung, kiểu, tên file.
func (s *paymentService) Export(ctx context.Context, format string, ids []int64) ([]byte, string, string, error) {
	ready, _, _, err := s.split(ctx, false)
	if err != nil {
		return nil, "", "", err
	}
	pick := map[int64]bool{}
	if len(ids) > 0 { // CTV chọn tay: có thể là tài khoản thử
		if ready, _, _, err = s.split(ctx, true); err != nil {
			return nil, "", "", err
		}
	}
	for _, id := range ids {
		pick[id] = true
	}
	rows := []model.PayRow{}
	for _, r := range ready {
		if (len(ids) == 0 || pick[r.CTVID]) && strings.TrimSpace(r.Bank) != "" { // chưa có tài khoản: không chuyển được
			rows = append(rows, r)
		}
	}
	if format == "csv" {
		var buf bytes.Buffer
		buf.Write([]byte{0xEF, 0xBB, 0xBF}) // BOM: Excel mở đúng tiếng Việt
		w := csv.NewWriter(&buf)
		_ = w.Write([]string{"CTV", "SĐT", "Ngân hàng", "Số tài khoản", "Chủ tài khoản", "Số hồ sơ", "Số tiền", "Nội dung CK"})
		for _, r := range rows {
			b := BankParts(r.Bank)
			_ = w.Write([]string{r.Name, r.Phone, b.Name, b.No, b.Owner, fmt.Sprint(r.HouseCount), fmt.Sprint(r.Total),
				TransferNote})
		}
		w.Flush()
		return buf.Bytes(), "text/csv; charset=utf-8", "can-thanh-toan.csv", w.Error()
	}
	table := [][]any{{"STT", "Số tài khoản", "Tên người thụ hưởng", "Ngân hàng", "Số tiền", "Nội dung chuyển khoản", "CTV", "SĐT"}}
	for k, r := range rows {
		b := BankParts(r.Bank)
		owner := b.Owner
		if owner == "" {
			owner = r.Name
		}
		table = append(table, []any{k + 1, b.No, owner, b.Name, r.Total, TransferNote, r.Name, r.Phone})
	}
	data, err := xlsx.Build(table)
	return data, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		fmt.Sprintf("chuyen-khoan-%s.xlsx", s.now().In(VN).Format("20060102")), err
}

func payError(err error) error {
	switch {
	case errors.Is(err, repository.ErrStale):
		return fail(ErrConflict, "Chưa ghi nhận: danh sách hồ sơ hoặc khoản cộng / khấu trừ vừa thay đổi, kiểm tra lại.")
	case errors.Is(err, repository.ErrNotEnough):
		return fail(ErrInvalidInput, "Chưa ghi nhận: CTV chưa đủ số hồ sơ đã duyệt để thanh toán.")
	case errors.Is(err, repository.ErrZeroTotal):
		return fail(ErrInvalidInput, "Chưa ghi nhận: tổng tiền phải lớn hơn 0đ.")
	}
	return err
}

func (s *paymentService) PayMany(ctx context.Context, by *model.User, ref string, items []PayItem) (*PayManyResult, error) {
	st, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	ref = truncate(ref, 100)
	res := &PayManyResult{Paid: []int64{}}
	var sum int64
	for _, it := range items {
		bid, total, err := s.payments.Pay(ctx, repository.PayInput{CTVID: it.CTVID, By: by.ID, Ref: ref, PayMin: st.PayMin,
			SeenTotal: ptr(it.Total)})
		if err != nil {
			if pe := payError(err); errors.Is(pe, ErrConflict) || errors.Is(pe, ErrInvalidInput) {
				res.Skipped++
				continue
			}
			return nil, err
		}
		res.Paid = append(res.Paid, bid)
		sum += total
	}
	res.Message = "Chưa ghi nhận phiếu chi nào."
	if len(res.Paid) > 0 {
		res.Message = fmt.Sprintf("Đã ghi nhận %d phiếu chi, tổng %s.", len(res.Paid), Money(sum))
	}
	if res.Skipped > 0 {
		res.Message += fmt.Sprintf(" Bỏ qua %d CTV vì số liệu vừa thay đổi hoặc chưa đủ điều kiện, kiểm tra lại.", res.Skipped)
	}
	return res, nil
}

func (s *paymentService) ctv(ctx context.Context, id int64) (*model.User, error) {
	u, err := s.users.GetByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && u.Role != model.RoleCTV) {
		return nil, fail(ErrNotFound, "Không tìm thấy cộng tác viên.")
	}
	return u, err
}

func (s *paymentService) Payout(ctx context.Context, ctvID int64) (*PayoutPage, error) {
	u, err := s.ctv(ctx, ctvID)
	if err != nil {
		return nil, err
	}
	p := &PayoutPage{User: u, Bank: BankParts(u.Bank)}
	if p.Rows, err = s.houses.List(ctx, repository.HouseFilter{CTVID: ctvID, Statuses: []string{model.StatusApproved}}, 1000, 0); err != nil {
		return nil, err
	}
	p.Rows = slices.DeleteFunc(p.Rows, func(h model.House) bool { return strings.HasPrefix(h.Dup, model.LooseLabel) }) // chưa được trả
	if err := withStats(ctx, s.photos, p.Rows); err != nil {
		return nil, err
	}
	if p.Adjustments, err = s.payments.Adjustments(ctx, ctvID, true); err != nil {
		return nil, err
	}
	for _, h := range p.Rows {
		p.Total += h.Amount
	}
	for _, a := range p.Adjustments {
		p.Total += a.Amount
	}
	info, _, err := s.users.InboxInfo(ctx, ctvID)
	if err != nil {
		return nil, err
	}
	p.Phone = ctvPhone(u.Username, inboxTel(info))
	var who struct {
		Name string `json:"name"`
	}
	if len(info) > 0 && json.Unmarshal(info, &who) == nil {
		p.MessengerName = who.Name
	}
	p.Memo = TransferNote
	return p, nil
}

func (s *paymentService) Pay(ctx context.Context, by *model.User, ctvID int64, in PayInput) (string, int64, error) {
	if _, err := s.ctv(ctx, ctvID); err != nil {
		return "", 0, err
	}
	reason := truncate(strings.TrimSpace(in.Reason), 300) // thanh toán ngoại lệ: lý do không bắt buộc (22/12/2026)
	st, err := s.settings.Get(ctx)
	if err != nil {
		return "", 0, err
	}
	if in.HouseIDs == nil {
		in.HouseIDs = []int64{}
	}
	if in.AdjustmentIDs == nil {
		in.AdjustmentIDs = []int64{}
	}
	bid, total, err := s.payments.Pay(ctx, repository.PayInput{CTVID: ctvID, By: by.ID, Ref: truncate(in.Ref, 100),
		PayMin: st.PayMin, HouseIDs: in.HouseIDs, Pick: in.Pick, AdjIDs: in.AdjustmentIDs, Reason: reason, SeenTotal: in.Total})
	if err != nil {
		if errors.Is(err, repository.ErrStale) && in.Total != nil {
			return "", 0, fail(ErrConflict, "Chưa ghi nhận: số liệu vừa đổi, trang đã tải lại số mới. Kiểm lại rồi bấm lần nữa.")
		}
		return "", 0, payError(err)
	}
	return fmt.Sprintf("Đã ghi nhận thanh toán %s.", Money(total)), bid, nil
}

func (s *paymentService) Batches(ctx context.Context) (*BatchList, error) {
	rows, err := s.payments.Batches(ctx, ListLimit+1) // lấy dư 1 để biết còn phiếu cũ hơn
	if err != nil {
		return nil, err
	}
	for i := range rows {
		withBatchPhone(&rows[i])
	}
	res := &BatchList{Rows: rows, Limit: ListLimit}
	if len(rows) > ListLimit {
		res.Rows, res.Truncated = rows[:ListLimit], true
	}
	if res.TotalPaid, err = s.payments.TotalPaid(ctx); err != nil {
		return nil, err
	}
	if res.Owed, err = owedNow(ctx, s.payments, s.settings); err != nil {
		return nil, err
	}
	return res, nil
}

func (s *paymentService) BatchSummary(ctx context.Context, from, to string) (*BatchSummary, error) {
	if !ValidDay(from) {
		from = ""
	}
	if !ValidDay(to) {
		to = ""
	}
	if from != "" && to != "" && from > to {
		from, to = to, from
	}
	f := time.Date(2000, 1, 1, 0, 0, 0, 0, VN)
	t := time.Date(3000, 1, 1, 0, 0, 0, 0, VN)
	if from != "" {
		f, _ = time.ParseInLocation("2006-01-02", from, VN)
	}
	if to != "" {
		t, _ = time.ParseInLocation("2006-01-02", to, VN)
		t = t.AddDate(0, 0, 1)
	}
	st, err := s.payments.BatchStats(ctx, f, t)
	if err != nil {
		return nil, err
	}
	months, err := s.payments.Periods(ctx, groupSQL["month"], f, t) // tháng mới trước
	if err != nil {
		return nil, err
	}
	if len(months) > summaryMonths {
		months = months[:summaryMonths]
	}
	for i, j := 0, len(months)-1; i < j; i, j = i+1, j-1 {
		months[i], months[j] = months[j], months[i]
	}
	today := s.now().In(VN)
	d1 := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, VN).AddDate(0, 0, 1)
	days, err := s.payments.Periods(ctx, groupSQL["day"], d1.AddDate(0, 0, -7), d1)
	if err != nil {
		return nil, err
	}
	slices.Reverse(days)
	return &BatchSummary{From: from, To: to, BatchStats: st, Months: months, Days: days}, nil
}

// batchOf: phiếu chi + quyền xem. Nhân viên xem cả phiếu đã huỷ, CTV chỉ phiếu chưa huỷ có hồ sơ của mình.
func (s *paymentService) batchOf(ctx context.Context, u *model.User, id int64) (*model.Batch, error) {
	b, err := s.payments.Batch(ctx, id)
	notFound := fail(ErrNotFound, "Không tìm thấy khoản thanh toán.")
	if errors.Is(err, repository.ErrNotFound) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	if u.Role == model.RoleCTV && (b.Status != model.BatchPaid || b.CTVID == nil || *b.CTVID != u.ID) {
		return nil, notFound
	}
	withBatchPhone(b)
	return b, nil
}

func (s *paymentService) Batch(ctx context.Context, u *model.User, id int64) (*BatchDetail, error) {
	b, err := s.batchOf(ctx, u, id)
	if err != nil {
		return nil, err
	}
	d := &BatchDetail{Batch: b, Logs: []model.Log{}}
	// InBatch (batch_houses): phiếu đã huỷ vẫn liệt kê hồ sơ từng nằm trong phiếu (web đánh dấu "đã huỷ")
	f := repository.HouseFilter{InBatch: id}
	var onlyCTV int64
	if u.Role == model.RoleCTV {
		f.CTVID, onlyCTV = u.ID, u.ID
	}
	if d.Rows, err = s.houses.List(ctx, f, 1000, 0); err != nil {
		return nil, err
	}
	if err := withStats(ctx, s.photos, d.Rows); err != nil {
		return nil, err
	}
	// tiền từng hồ sơ: như lúc lập phiếu (huỷ phiếu rồi sửa tiền hồ sơ không làm phiếu cộng sai)
	paid, err := s.payments.BatchAmounts(ctx, id)
	if err != nil {
		return nil, err
	}
	for i := range d.Rows {
		if a, ok := paid[d.Rows[i].ID]; ok {
			d.Rows[i].Amount = a
		}
	}
	AccountantRows(u, d.Rows)
	if d.Adjustments, err = s.payments.BatchAdjustments(ctx, id, onlyCTV); err != nil {
		return nil, err
	}
	if u.IsStaff() { // lịch sử phiếu chi chỉ cho nhân viên
		if d.Logs, err = s.logs.ForBatch(ctx, id); err != nil {
			return nil, err
		}
	}
	if b.Status == model.BatchPaid {
		for _, h := range d.Rows {
			d.Total += h.Amount
		}
		for _, a := range d.Adjustments {
			d.Total += a.Amount
		}
	} else {
		d.Total = b.Total
	}
	return d, nil
}

func (s *paymentService) SetRef(ctx context.Context, by *model.User, id int64, ref string) (string, error) {
	b, err := s.batchOf(ctx, by, id)
	if err != nil {
		return "", err
	}
	ref = truncate(ref, 100)
	if err := s.payments.SetRef(ctx, id, ref); err != nil {
		if errors.Is(err, repository.ErrNotPayable) {
			return "", fail(ErrForbidden, "Phiếu chi đã huỷ, không sửa được.")
		}
		return "", err
	}
	orEmpty := func(s string) string {
		if s == "" {
			return "(trống)"
		}
		return s
	}
	s.logBatch(ctx, by, ActRef, id, orEmpty(b.Ref)+" → "+orEmpty(ref))
	return "Đã sửa mã giao dịch.", nil
}

func (s *paymentService) Cancel(ctx context.Context, by *model.User, id int64, reason string) (string, error) {
	reason = truncate(reason, 300)
	if reason == "" {
		return "", fail(ErrInvalidInput, "Huỷ phiếu chi cần ghi lý do.")
	}
	if _, err := s.batchOf(ctx, by, id); err != nil {
		return "", err
	}
	hids, err := s.payments.Cancel(ctx, id)
	if errors.Is(err, repository.ErrNotPayable) {
		return "", fail(ErrConflict, "Phiếu chi này đã huỷ rồi.")
	}
	if err != nil {
		return "", err
	}
	tags := make([]string, len(hids))
	for i, h := range hids {
		tags[i] = fmt.Sprintf("#%d", h)
		_ = s.logs.Add(ctx, by.ID, ActUnpay, &hids[i], nil, fmt.Sprintf("phiếu chi #%d: %s", id, reason))
	}
	s.logBatch(ctx, by, ActCancel, id, reason+" · hồ sơ "+strings.Join(tags, ", "))
	return fmt.Sprintf("Đã huỷ phiếu chi #%d. %d hồ sơ về lại chờ thanh toán.", id, len(hids)), nil
}

func (s *paymentService) UploadReceipt(ctx context.Context, by *model.User, id int64, data []byte) (string, error) {
	b, err := s.batchOf(ctx, by, id)
	if err != nil {
		return "", err
	}
	if b.Status != model.BatchPaid {
		return "", errReceiptCanceled
	}
	if len(data) > MaxFileBytes {
		return "", fail(ErrInvalidInput, "Chưa lưu: chỉ nhận ảnh JPG/PNG dưới 20MB (chụp hoặc chụp màn hình biên lai).")
	}
	img, _, _, err := imaging.Open(data)
	if err != nil {
		return "", fail(ErrInvalidInput, "Chưa lưu: chỉ nhận ảnh JPG/PNG dưới 20MB (chụp hoặc chụp màn hình biên lai).")
	}
	jpg, err := imaging.SmallJPEG(img, ReceiptSide)
	if err != nil {
		return "", err
	}
	rnd := make([]byte, 4)
	_, _ = rand.Read(rnd)
	name := fmt.Sprintf("%d-%s.jpg", id, hex.EncodeToString(rnd))
	if err := s.files.SaveReceipt(name, jpg); err != nil {
		return "", err
	}
	if err := s.payments.SetReceipt(ctx, id, name); err != nil {
		s.files.DeleteReceipt(name)
		if errors.Is(err, repository.ErrNotPayable) { // phiếu vừa bị huỷ giữa chừng
			return "", errReceiptCanceled
		}
		return "", err
	}
	if b.Receipt != "" {
		s.files.DeleteReceipt(b.Receipt)
	}
	s.logBatch(ctx, by, ActReceipt, id, "")
	return "Đã lưu ảnh biên lai.", nil
}

func (s *paymentService) Receipt(ctx context.Context, u *model.User, id int64) ([]byte, error) {
	b, err := s.batchOf(ctx, u, id)
	if err != nil {
		return nil, err
	}
	if b.Receipt == "" {
		return nil, fail(ErrNotFound, "Chưa có ảnh biên lai.")
	}
	data, err := s.files.ReadReceipt(b.Receipt)
	if err != nil {
		return nil, fail(ErrNotFound, "Không tìm thấy file biên lai.")
	}
	return data, nil
}

func (s *paymentService) AddAdjustment(ctx context.Context, by *model.User, ctvID, amount int64, reason string, houseID *int64) (string, error) {
	u, err := s.ctv(ctx, ctvID)
	if err != nil {
		return "", err
	}
	reason = truncate(reason, 300)
	if amount == 0 || amount > 99_999_999 || amount < -99_999_999 || reason == "" {
		return "", fail(ErrInvalidInput, "Chưa thêm: chọn khoản cộng hoặc khấu trừ, nhập số tiền và lý do.")
	}
	if houseID != nil && *houseID == 0 {
		houseID = nil
	}
	var hid *int64
	if houseID != nil {
		h, err := s.houses.Get(ctx, *houseID)
		if errors.Is(err, repository.ErrNotFound) || (err == nil && h.CTVID != ctvID) {
			return "", fail(ErrInvalidInput, "Chưa thêm: hồ sơ liên quan không phải của CTV này.")
		}
		if err != nil {
			return "", err
		}
		hid = &h.ID
	}
	if err := s.payments.AddAdjustment(ctx, &model.Adjustment{CTVID: ctvID, Amount: amount, Note: reason, CreatedBy: &by.ID, HouseID: hid}); err != nil {
		return "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActAdjust, nil, nil, fmt.Sprintf("%s: %s, %s", u.Name, Money(amount), reason))
	word := "cộng"
	if amount < 0 {
		word, amount = "khấu trừ", -amount
	}
	return fmt.Sprintf("Đã %s %s cho %s, tính vào lần thanh toán tới.", word, Money(amount), u.Name), nil
}

func (s *paymentService) DeleteAdjustment(ctx context.Context, by *model.User, id int64) (string, error) {
	a, err := s.payments.Adjustment(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return "", fail(ErrNotFound, "Không tìm thấy khoản cộng / khấu trừ.")
	}
	if err != nil {
		return "", err
	}
	if a.BatchID != nil {
		return "", fail(ErrForbidden, "Khoản này đã được thanh toán, không xoá được.")
	}
	if err := s.payments.DeleteAdjustment(ctx, id); err != nil {
		return "", err
	}
	name := ""
	if u, err := s.users.GetByID(ctx, a.CTVID); err == nil {
		name = u.Name
	}
	_ = s.logs.Add(ctx, by.ID, ActAdjDel, nil, nil, fmt.Sprintf("%s: %s, %s", name, Money(a.Amount), a.Note))
	return "Đã xoá khoản cộng / khấu trừ.", nil
}

// ---------- Báo cáo ----------

// Biểu thức nhóm theo giờ Việt Nam (cố định, không lấy từ người dùng).
var groupSQL = map[string]string{
	"day":   `to_char(b.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD')`,
	"week":  `to_char(b.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'IYYY-"W"IW')`,
	"month": `to_char(b.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM')`,
}

// Như groupSQL nhưng theo lúc thao tác trên hồ sơ (house_logs l).
var flowGroupSQL = map[string]string{
	"day":   `to_char(l.at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM-DD')`,
	"week":  `to_char(l.at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'IYYY-"W"IW')`,
	"month": `to_char(l.at AT TIME ZONE 'Asia/Ho_Chi_Minh', 'YYYY-MM')`,
}

// InboxNewPrefix: ghi chú ActInbox lúc tạo hồ sơ mới từ Messenger (inbox_sync.go, inbox_loose.go).
// Các dòng ActInbox khác chỉ là sửa hồ sơ đã có (địa chỉ, tiền, gộp/gỡ ảnh), không tính là "gửi".
const InboxNewPrefix = "Fanpage Messenger"

// flowActions: thao tác đếm vào báo cáo luồng hồ sơ. Hồ sơ nhận từ Messenger tính là "gửi",
// hồ sơ hệ thống tự từ chối vì trùng công trình tính là "từ chối" (mỗi hồ sơ 1 lần mỗi nhóm).
var flowActions = []repository.FlowAction{
	{Action: ActSubmit, Bucket: ActSubmit},
	{Action: ActInbox, NotePrefix: InboxNewPrefix, Bucket: ActSubmit},
	{Action: ActApprove, Bucket: ActApprove},
	{Action: ActReturn, Bucket: ActReturn},
	{Action: ActReject, Bucket: ActReject},
	{Action: ActAutoDup, Bucket: ActReject},
}

// addFlow: cộng n hồ sơ của thao tác action vào f (thao tác khác bỏ qua).
func addFlow(f *Flow, action string, n int) {
	switch action {
	case ActSubmit:
		f.Submitted += n
	case ActApprove:
		f.Approved += n
	case ActReturn:
		f.Returned += n
	case ActReject:
		f.Rejected += n
	}
}

// pivotFlowPeriods: gộp các dòng (nhóm, thao tác, số) thành 1 dòng mỗi nhóm, mới nhất trước (như Periods).
func pivotFlowPeriods(rows []repository.FlowCount) []FlowPeriod {
	idx := map[string]int{}
	out := []FlowPeriod{}
	for _, r := range rows {
		i, ok := idx[r.Key]
		if !ok {
			i = len(out)
			idx[r.Key] = i
			out = append(out, FlowPeriod{Key: r.Key})
		}
		addFlow(&out[i].Flow, r.Action, r.N)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key > out[j].Key })
	return out
}

// pivotFlowCTVs: 1 dòng mỗi CTV, nhiều hồ sơ gửi + duyệt + từ chối nhất trước.
func pivotFlowCTVs(rows []repository.FlowCTVCount) []FlowCTV {
	key := func(id *int64) int64 {
		if id == nil {
			return 0
		}
		return *id
	}
	idx := map[int64]int{}
	out := []FlowCTV{}
	for _, r := range rows {
		k := key(r.CTVID)
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, FlowCTV{CTVID: r.CTVID, Name: r.Name, Username: r.Username})
		}
		addFlow(&out[i].Flow, r.Action, r.N)
	}
	sum := func(f Flow) int { return f.Submitted + f.Approved + f.Returned + f.Rejected }
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := sum(out[i].Flow), sum(out[j].Flow); a != b {
			return a > b
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// reportRange: mặc định từ đầu tháng tới hôm nay. Trả chuỗi ngày và khoảng [from, to+1 ngày).
func (s *paymentService) reportRange(from, to string) (string, string, time.Time, time.Time) {
	today := s.now().In(VN)
	if !ValidDay(from) {
		from = today.Format("2006-01") + "-01"
	}
	if !ValidDay(to) {
		to = today.Format("2006-01-02")
	}
	if from > to {
		from, to = to, from
	}
	f, _ := time.ParseInLocation("2006-01-02", from, VN)
	t, _ := time.ParseInLocation("2006-01-02", to, VN)
	return from, to, f, t.AddDate(0, 0, 1)
}

func (s *paymentService) Report(ctx context.Context, from, to, group string) (*Report, error) {
	if _, ok := groupSQL[group]; !ok {
		group = "day"
	}
	from, to, f, t := s.reportRange(from, to)
	r := &Report{From: from, To: to, Group: group}
	var err error
	if r.Periods, err = s.payments.Periods(ctx, groupSQL[group], f, t); err != nil {
		return nil, err
	}
	if r.PerCTV, err = s.perCTV(ctx, f, t); err != nil {
		return nil, err
	}
	flow, err := s.logs.Flow(ctx, flowActions, f, t)
	if err != nil {
		return nil, err
	}
	r.Flow = Flow{Submitted: flow[ActSubmit], Approved: flow[ActApprove], Returned: flow[ActReturn], Rejected: flow[ActReject]}
	byKey, err := s.logs.FlowBy(ctx, flowGroupSQL[group], flowActions, f, t)
	if err != nil {
		return nil, err
	}
	r.FlowPeriods = pivotFlowPeriods(byKey)
	byCTV, err := s.logs.FlowByCTV(ctx, flowActions, f, t)
	if err != nil {
		return nil, err
	}
	r.FlowPerCTV = pivotFlowCTVs(byCTV)
	if r.NewCTVs, err = s.users.CountNewCTVs(ctx, f, t); err != nil {
		return nil, err
	}
	for _, p := range r.Periods {
		r.Total += p.Total
		r.Batches += p.Batches
		r.Houses += p.Houses
	}
	return r, nil
}

func (s *paymentService) ReportExport(ctx context.Context, from, to string) ([]byte, string, error) {
	from, to, f, t := s.reportRange(from, to)
	lines, err := s.payments.PaidLines(ctx, f, t)
	if err != nil {
		return nil, "", err
	}
	table := [][]any{{"Ngày chi", "Phiếu chi", "CTV", "SĐT", "Ngân hàng", "Số tài khoản", "Chủ tài khoản", "Khoản",
		"Địa chỉ / lý do", "Số tiền", "Mã giao dịch"}}
	var sum int64
	for _, l := range lines {
		b := BankParts(l.Bank)
		table = append(table, []any{l.At.In(VN).Format("02/01/2006 15:04"), fmt.Sprintf("#%d", l.BatchID), l.Name, ctvPhone(l.Username, l.InboxTel),
			b.Name, b.No, b.Owner, l.Item, l.Detail, l.Amount, l.Ref})
		sum += l.Amount
	}
	table = append(table, []any{"Tổng", "", "", "", "", "", "", fmt.Sprintf("%d khoản", len(lines)), "", sum, ""})
	data, err := xlsx.Build(table)
	return data, fmt.Sprintf("bao-cao-chi-%s-den-%s.xlsx", from, to), err
}
