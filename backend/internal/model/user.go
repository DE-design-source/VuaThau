package model

import "time"

// Vai trò người dùng.
const (
	RoleCTV     = "ctv"     // cộng tác viên: dùng app điện thoại
	RoleAdmin   = "admin"   // duyệt hồ sơ, quản lý
	RoleKetoan  = "ketoan"  // kế toán: thanh toán
	RoleSale    = "sale"    // sale: bản đồ, dự án, nhà thầu, liên hệ CTV (không thấy tiền, thu nhập CTV)
	RoleNhaThau = "nhathau" // nhà thầu: app, tự đăng dự án + nhật ký thi công (đợt 1, 23/11/2026)
	// thẩm định viên: web, xem công trình + chấm điểm thẩm định từng bộ ảnh (15/12/2026)
	RoleThamDinh = "thamdinh"
	// người kiểm duyệt: web, duyệt hồ sơ CTV, sửa giá, lập phiếu chi, quản lý tài khoản CTV (phân quyền v0.5, 16/12/2026)
	RoleKiemDuyet = "kiemduyet"
)

// Trạng thái khoá tài khoản.
const (
	LockedNone    = 0
	LockedByAdmin = 1
	LockedDeleted = 2 // CTV tự xoá tài khoản
	// LockedUnverified: nhà thầu bị bỏ tích "Xác minh tham gia" trên form Lark (tự mở lại khi tích lại)
	LockedUnverified = 3
)

// User: CTV, admin hoặc kế toán. Username là tên đăng nhập (SĐT với CTV).
type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	Email        string    `json:"email,omitempty"`
	Bank         string    `json:"bank"`
	Locked       int       `json:"locked"`
	GoogleSub    string    `json:"-"`
	TokenVersion int       `json:"-"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	// Appraiser: CTV có quyền thẩm định (góp ý 16/12/2026: thẩm định viên = CTV + chức năng thẩm định trên app)
	Appraiser bool `json:"appraiser"`
	// AppraiseAlways: vào app bằng ô Cộng tác viên vẫn là thẩm định viên (góp ý 29/12/2026, admin bật riêng từng người)
	AppraiseAlways bool `json:"appraise_always"`
}

// IsStaff: nhân viên xử lý hồ sơ, tiền CTV (admin, kế toán, người kiểm duyệt).
func (u *User) IsStaff() bool {
	return u.Role == RoleAdmin || u.Role == RoleKetoan || u.Role == RoleKiemDuyet
}

// Appraises: chấm phiếu thẩm định: CTV được bật quyền thẩm định (và vai trò thamdinh cũ, chỉ còn trong dữ liệu thử).
func (u *User) Appraises() bool {
	return u.Role == RoleThamDinh || (u.Role == RoleCTV && u.Appraiser)
}

// Reviews: duyệt hồ sơ CTV, sửa giá, quản lý tài khoản CTV (admin, người kiểm duyệt).
func (u *User) Reviews() bool { return u.Role == RoleAdmin || u.Role == RoleKiemDuyet }

// Bank: tài khoản nhận tiền, lưu gộp trong User.Bank dạng "Ngân hàng · Số TK · CHỦ TK".
type Bank struct {
	Name  string `json:"name"`
	No    string `json:"no"`
	Owner string `json:"owner"`
}
