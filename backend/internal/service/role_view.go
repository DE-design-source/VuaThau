package service

import (
	"context"
	"time"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// Che dữ liệu theo vai trò (phân quyền v0.5, 16/12/2026, trang 9): cùng một API, mỗi vai trò nhận đúng phần của mình.
// Ẩn menu trên web không đủ: trường không được xem thì máy chủ không trả về.

// StaffRoles: tài khoản nhân viên web (trang Nhân viên, nhật ký thao tác). Thẩm định viên có trang riêng.
var StaffRoles = []string{model.RoleAdmin, model.RoleKetoan, model.RoleSale, model.RoleKiemDuyet}

// ---------- Kế toán: không thấy kết quả AI, ghi chú kiểm duyệt, nhà thầu ----------

func isAccountant(u *model.User) bool { return u != nil && u.Role == model.RoleKetoan }

// accountantHouse: bỏ giá trị AI đọc khác, tên / SĐT nhà thầu.
func accountantHouse(h *model.House) {
	h.AIDiff = nil
	h.ContractorName, h.ContractorPhone = "", ""
}

// accountantDetail: chi tiết hồ sơ cho kế toán: giữ CTV, tiền, phiếu chi; bỏ kết quả AI, lỗi từng ảnh, nhà thầu.
func accountantDetail(d *HouseDetail) {
	accountantHouse(d.House)
	d.AIFields, d.Issues = []string{}, []Issue{}
	for i := range d.Photos {
		d.Photos[i].Problems = []string{}
	}
}

// AccountantRows: danh sách hồ sơ (trang chi trả, trang CTV, phiếu chi) gửi cho kế toán: bỏ nhà thầu, giá trị AI đọc khác.
func AccountantRows(u *model.User, rows []model.House) {
	if !isAccountant(u) {
		return
	}
	for i := range rows {
		accountantHouse(&rows[i])
	}
}

func accountantOverview(o *Overview) {
	for i := range o.Rows {
		accountantHouse(&o.Rows[i])
	}
}

// ---------- Sale: liên hệ CTV (tên, SĐT, STK, khu vực), không thu nhập, không hồ sơ chờ duyệt / từ chối ----------

func isSale(u *model.User) bool { return u != nil && u.Role == model.RoleSale }

// ctvAsSale: ai xem trang CTV như sale: sale và thẩm định viên (slide 16/12/2026).
func ctvAsSale(u *model.User) bool {
	return isSale(u) || (u != nil && u.Role == model.RoleThamDinh)
}

// SaleCTVRows: danh sách CTV cho sale: bỏ tiền đã trả, công nợ.
func SaleCTVRows(u *model.User, rows []repository.CTVRow) {
	if !ctvAsSale(u) {
		return
	}
	for i := range rows {
		rows[i].Paid, rows[i].Owed = 0, 0
	}
}

// SaleCTVDetail: trang 1 CTV cho sale: giữ thông tin liên hệ, số tài khoản; bỏ tiền, phiếu chi, thưởng / trừ, danh sách
// hồ sơ (có hồ sơ chờ duyệt, bị từ chối, tiền từng hồ sơ) và thông tin bên Messenger.
func SaleCTVDetail(u *model.User, d *CTVDetail) {
	if !ctvAsSale(u) || d == nil {
		return
	}
	d.Money = model.Money{}
	d.Rows, d.Found, d.Page, d.Pages = []model.House{}, 0, 1, 1
	d.Counts = map[string]int{}
	d.Pays, d.Adjustments = []model.Payout{}, []model.Adjustment{}
	d.Inbox, d.InboxAt = nil, nil
}

// HideSamePhone: tài khoản cùng SĐT chỉ admin / người kiểm duyệt xem (sửa được tài khoản CTV).
func HideSamePhone(u *model.User, d *CTVDetail) {
	if d != nil && (u == nil || (u.Role != model.RoleAdmin && u.Role != model.RoleKiemDuyet)) {
		d.SamePhone = nil
	}
}

// ---------- Nhật ký thao tác (trang 10): admin xem theo người, theo ngày ----------

const activityLimit = 500

// Activity: thao tác của nhân viên (admin, kế toán, sale, kiểm duyệt, thẩm định) trong ngày day (YYYY-MM-DD, giờ VN;
// sai / trống: hôm nay), userID > 0: chỉ người đó. Tối đa activityLimit dòng, mới nhất trước.
func (s *userService) Activity(ctx context.Context, userID int64, day string) ([]model.Log, string, error) {
	from := dayStart(day)
	if from == nil {
		t := time.Now().In(VN)
		from = ptr(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, VN))
	}
	roles := append(append([]string{}, StaffRoles...), model.RoleThamDinh)
	rows, err := s.logs.Activity(ctx, roles, max(userID, 0), *from, from.AddDate(0, 0, 1), activityLimit)
	return rows, from.Format("2006-01-02"), err
}
