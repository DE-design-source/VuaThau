package service

import (
	"regexp"
	"slices"

	"vuathau/backend/internal/model"
)

// Thẩm định viên (rà lỗi 15/12/2026, slide 28): chỉ cần ảnh + thông tin công trình để chấm phiếu thẩm định. Không nhận
// số tài khoản, SĐT CTV, tiền hồ sơ / chờ thanh toán, lịch sử chi; SĐT nhà thầu che như trên ảnh (ảnh của vai trò này đã
// là bản che SĐT, xem seesOriginal). Admin, kế toán giữ nguyên dữ liệu đầy đủ.

// hiddenPhone: SĐT đã che (cùng dạng chữ che của web, frontend/src/utils/privacy.js; isMasked chặn lưu ngược lên).
const hiddenPhone = "•••• ••• •••"

func isAppraiser(u *model.User) bool { return u != nil && u.Role == model.RoleThamDinh }

// appraiserStatuses: hồ sơ thẩm định viên được thấy (như saleVisible của bản đồ / app).
var appraiserStatuses = []string{model.StatusPending, model.StatusReturned, model.StatusApproved, model.StatusPaid}

// appraiserHouse: bỏ ngân hàng, SĐT CTV, tiền; che SĐT nhà thầu (cả giá trị AI đọc khác).
func appraiserHouse(h *model.House) {
	h.CTVBank, h.CTVPhone, h.Amount = "", "", 0
	if h.ContractorPhone != "" {
		h.ContractorPhone = hiddenPhone
	}
	if _, ok := h.AIDiff["contractor_phone"]; ok {
		h.AIDiff["contractor_phone"] = hiddenPhone
	}
	h.Note = hideInNote(h.Note)
}

// payActs: thao tác về tiền / phiếu chi, thẩm định viên không thấy trong lịch sử hồ sơ.
var payActs = []string{ActPaid, ActCancel, ActUnpay, ActReceipt, ActRef, ActAdjust, ActAdjDel, ActAmount}

var (
	moneyInNote = regexp.MustCompile(`-?\d{1,3}(?:\.\d{3})*đ`)
	phoneInNote = regexp.MustCompile(`(?:\+?84|0)(?:[\s.-]?\d){8,10}`)
)

// hideInNote: che số tiền, SĐT lẫn trong ghi chú (lý do trả lại, lịch sử "tiền A → B"...).
func hideInNote(s string) string {
	s = moneyInNote.ReplaceAllString(s, "•••đ")
	return phoneInNote.ReplaceAllString(s, hiddenPhone)
}

// appraiserLogs: lịch sử hồ sơ bỏ phần phiếu chi / tiền, che tiền và SĐT trong ghi chú còn lại.
func appraiserLogs(logs []model.Log) []model.Log {
	out := make([]model.Log, 0, len(logs))
	for _, l := range logs {
		if l.BatchID != nil || slices.Contains(payActs, l.Action) {
			continue
		}
		l.Note = hideInNote(l.Note)
		out = append(out, l)
	}
	return out
}

// appraiserDetail: chi tiết hồ sơ cho thẩm định viên.
func appraiserDetail(d *HouseDetail) {
	appraiserHouse(d.House)
	d.Pay, d.VideoBonus, d.PayScope = 0, 0, map[string]int64{}
	d.Logs = appraiserLogs(d.Logs)
	// bước "Thanh toán" (thời điểm trả, số hồ sơ chờ trả của CTV) không dành cho thẩm định viên
	d.Steps = slices.DeleteFunc(d.Steps, func(s model.Step) bool { return s.Who == "Kế toán" })
}

// appraiserOverview: danh sách hồ sơ cho thẩm định viên: bỏ tiền theo trạng thái, chờ thanh toán.
func appraiserOverview(o *Overview) {
	for i := range o.Rows {
		appraiserHouse(&o.Rows[i])
	}
	o.Amounts = map[string]int64{}
	o.Owed, o.ReadyCTVs = OwedSummary{}, 0
}
