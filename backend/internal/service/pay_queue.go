package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// ---------- Chờ thanh toán: 1 cách tính chung (audit 14c, 14d) ----------
//
// "Chờ thanh toán" ở mọi trang (/houses, /batches, /accounting, số việc của kế toán) đều lấy từ payQueue:
// hồ sơ đã duyệt chưa vào phiếu chi của CTV chưa xoá tài khoản, cộng thưởng/trừ chưa trả.
// "Đủ điều kiện trả ngay" là tập con: đủ PayMin hồ sơ VÀ tổng tiền > 0 (payReady), đúng điều kiện lập phiếu.

// payReady: CTV được trả ngay (không cần trả ngoại lệ).
func payReady(r model.PayRow, payMin int) bool { return r.HouseCount >= payMin && r.Total > 0 }

// payQueue: CTV đang có tiền chờ, chia đủ điều kiện / chưa. Điền Phone (SĐT thật, không lộ mã "mess_...").
// Tài khoản thử (slide Mai 19/12/2026 mục 15) không tính, trừ khi withTest (ô "Hiện tài khoản thử" ở trang Thanh toán).
func payQueue(ctx context.Context, payments repository.PaymentRepository, settings repository.SettingsRepository, withTest bool) (
	ready, waiting []model.PayRow, err error) {
	st, err := settings.Get(ctx)
	if err != nil {
		return nil, nil, err
	}
	rows, err := payments.Owed(ctx, 0)
	if err != nil {
		return nil, nil, err
	}
	ready, waiting = splitReady(rows, st.PayMin, withTest)
	return ready, waiting, nil
}

func splitReady(rows []model.PayRow, payMin int, withTest bool) (ready, waiting []model.PayRow) {
	ready, waiting = []model.PayRow{}, []model.PayRow{}
	for _, r := range rows {
		if r.IsTest && !withTest {
			continue
		}
		r.Phone = ctvPhone(r.Username, r.InboxTel)
		if payReady(r, payMin) {
			ready = append(ready, r)
		} else {
			waiting = append(waiting, r)
		}
	}
	return ready, waiting
}

// OwedSummary: tổng đang chờ thanh toán (hồ sơ đã duyệt chưa vào phiếu chi, kèm thưởng/trừ).
type OwedSummary struct {
	Houses      int   `json:"houses"`       // số hồ sơ chờ thanh toán
	Amount      int64 `json:"amount"`       // tổng tiền chờ thanh toán (mọi CTV, đã cộng thưởng/trừ)
	CTVs        int   `json:"ctvs"`         // số CTV có tiền chờ
	ReadyCTVs   int   `json:"ready_ctvs"`   // CTV đủ điều kiện trả ngay
	ReadyAmount int64 `json:"ready_amount"` // tổng tiền của CTV đủ điều kiện trả ngay
}

func owedSummary(ready, waiting []model.PayRow) OwedSummary {
	o := OwedSummary{ReadyCTVs: len(ready), CTVs: len(ready) + len(waiting)}
	for _, r := range ready {
		o.Houses += r.HouseCount
		o.Amount += r.Total
		o.ReadyAmount += r.Total
	}
	for _, r := range waiting {
		o.Houses += r.HouseCount
		o.Amount += r.Total
	}
	return o
}

// owedNow: tổng chờ thanh toán hiện tại (dùng chung cho các trang).
func owedNow(ctx context.Context, payments repository.PaymentRepository, settings repository.SettingsRepository) (OwedSummary, error) {
	ready, waiting, err := payQueue(ctx, payments, settings, repository.ShowsTest(ctx))
	if err != nil {
		return OwedSummary{}, err
	}
	return owedSummary(ready, waiting), nil
}

// ---------- SĐT / mã CTV hiển thị (audit 13) ----------

// inboxTel: SĐT thô trong thông tin Messenger của CTV (users.inbox_info->>'phone').
func inboxTel(info []byte) string {
	var v struct {
		Phone string `json:"phone"`
	}
	if len(info) == 0 || json.Unmarshal(info, &v) != nil {
		return ""
	}
	return v.Phone
}

// transferNote: nội dung chuyển khoản. Dùng SĐT thật của CTV; chưa có SĐT thì mã số CTV ("CTV123"),
// không bao giờ in mã đăng nhập "mess_..." của CTV Messenger.
func transferNote(phone string, ctvID int64, n int) string {
	who := phone
	if who == "" {
		who = fmt.Sprintf("CTV%d", ctvID)
	}
	return fmt.Sprintf("VUATHAU NGHIEM THU %s %d HS", who, n)
}

// errReceiptCanceled: phiếu chi đã huỷ thì không nhận ảnh biên lai (audit 14e).
var errReceiptCanceled = fail(ErrForbidden, "Phiếu chi đã huỷ, không tải hoặc thay ảnh biên lai được.")

// withBatchPhone: điền SĐT gọi được của CTV vào phiếu chi.
func withBatchPhone(b *model.Batch) {
	b.CTVPhone = ctvPhone(b.CTVLogin, b.CTVInboxTel)
}

// perCTV: báo cáo chi theo CTV, kèm SĐT thật.
func (s *paymentService) perCTV(ctx context.Context, from, to time.Time) ([]repository.PerCTV, error) {
	rows, err := s.payments.PerCTV(ctx, from, to)
	for i := range rows {
		rows[i].Phone = ctvPhone(rows[i].Username, rows[i].InboxTel)
	}
	return rows, err
}
