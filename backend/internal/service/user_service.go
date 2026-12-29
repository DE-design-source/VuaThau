package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
)

// MeResult: GET /me.
type MeResult struct {
	User  *model.User  `json:"user"`
	Bank  model.Bank   `json:"bank"`
	Money *model.Money `json:"money,omitempty"`
	Todo  int          `json:"todo"`
}

// CTVDetail: 1 CTV cho admin / kế toán.
type CTVDetail struct {
	User        *model.User            `json:"user"`
	Bank        model.Bank             `json:"bank"`
	Money       model.Money            `json:"money"`
	Rows        []model.House          `json:"rows"`
	Found       int                    `json:"found"` // tổng số hồ sơ của CTV (Rows chỉ là trang Page)
	Page        int                    `json:"page"`
	Pages       int                    `json:"pages"`
	Counts      map[string]int         `json:"counts"`
	Pays        []model.Payout         `json:"pays"`
	Adjustments []model.Adjustment     `json:"adjustments"`
	Profile     *repository.CTVProfile `json:"profile"`
	// Inbox: thông tin CTV bên Messenger (tên, SĐT, email, nhãn, ghi chú, nhu cầu, khu vực, số tài khoản...); null nếu
	// CTV không đến từ Messenger. InboxAt: lần đồng bộ gần nhất.
	Inbox   json.RawMessage `json:"inbox"`
	InboxAt *time.Time      `json:"inbox_at"`
	// LoginPhone: tên đăng nhập đã là SĐT (CTV tạo từ Messenger chưa có SĐT: false, admin cần nhập)
	LoginPhone bool `json:"login_phone"`
	// Phone: SĐT gọi được (tên đăng nhập nếu là SĐT, không thì SĐT bên Messenger); "" nếu chưa có. Không là mã "mess_...".
	Phone string `json:"phone"`
}

type AddStaffInput struct {
	Login    string `json:"login"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Password string `json:"password"`
}

// AddCTVInput: admin tạo tài khoản CTV (đăng nhập app bằng SĐT + mật khẩu). Ngân hàng không bắt buộc:
// bỏ trống cả 3 ô thì CTV tự thêm trong app (Tài khoản) trước khi nhận tiền.
type AddCTVInput struct {
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Password  string `json:"password"`
	BankName  string `json:"bank_name"`
	BankNo    string `json:"bank_no"`
	BankOwner string `json:"bank_owner"`
}

type UserService interface {
	// CTV từ form tuyển trên Lark (dòng tích Duyệt tham gia)
	SetLarkSource(src LarkCTVSource)
	SyncLarkCTVs(ctx context.Context) (created, approved int, err error)
	StartLarkCTVSync(every time.Duration)
	Me(ctx context.Context, u *model.User) (*MeResult, error)
	UpdateBank(ctx context.Context, u *model.User, name, no, owner string) (*model.User, error)
	ChangePassword(ctx context.Context, u *model.User, old, new string) (*model.User, error)
	DeleteSelf(ctx context.Context, u *model.User) (string, error)

	// ListStaff: admin, kế toán, sale, người kiểm duyệt; appraisers: chỉ thẩm định viên (trang Thẩm định viên)
	ListStaff(ctx context.Context, appraisers bool) ([]model.User, error)
	// Activity: nhật ký thao tác của nhân viên trong 1 ngày (trả lại ngày đã dùng, YYYY-MM-DD)
	Activity(ctx context.Context, userID int64, day string) ([]model.Log, string, error)
	AddStaff(ctx context.Context, by *model.User, in AddStaffInput) (*model.User, string, error)
	AddCTV(ctx context.Context, by *model.User, in AddCTVInput) (*model.User, string, error)
	// SetLocked: reason: lý do khoá (ghi vào nhật ký thao tác, slide Mai 19/12/2026 mục 7), không bắt buộc khi mở khoá.
	SetLocked(ctx context.Context, by *model.User, id int64, locked bool, reason string) (string, error)
	SetAppraiser(ctx context.Context, by *model.User, id int64, on bool) (string, error)
	SetAppraiseAlways(ctx context.Context, by *model.User, id int64, on bool) (string, error)
	ResetPassword(ctx context.Context, by *model.User, id int64, pw string) (string, error)

	ListCTVs(ctx context.Context, f repository.CTVFilter, page int) ([]repository.CTVRow, int, int, error)
	CTVFacets(ctx context.Context) (*CTVFacets, error)
	// CTV: chi tiết 1 CTV; hồ sơ phân trang PageSize mỗi trang (page từ 1), Found = tổng số hồ sơ.
	CTV(ctx context.Context, id int64, page int) (*CTVDetail, error)
	SetCTVProfile(ctx context.Context, by *model.User, id int64, in CTVProfileInput) (string, error)
	SetCTVLogin(ctx context.Context, by *model.User, id int64, phone string) (string, error)
	SetCTVBank(ctx context.Context, by *model.User, id int64, name, no, owner string) (string, error)
	SaveKinds(ctx context.Context, by *model.User, kinds []string) ([]string, string, error)
	// SaveTips: admin sửa câu mẫu ghi chú thẩm định (slide 31).
	SaveTips(ctx context.Context, by *model.User, in model.AppraisalTips) (model.AppraisalTips, string, error)
	SaveReasons(ctx context.Context, by *model.User, in map[string][]string) (map[string][]string, string, error)
	// NormalizeRegions: đổi khu vực CTV lưu dạng tên ("TP HCM", "Đắk Lắk" NFD...) về mã tỉnh chuẩn (chạy lúc khởi động).
	NormalizeRegions(ctx context.Context) (int, error)
}

// CTVFacets: lựa chọn của các ô lọc trang Cộng tác viên, kèm số CTV mỗi lựa chọn.
type CTVFacets struct {
	Regions []Facet `json:"regions"` // tỉnh có CTV (theo tên); value "-" = chưa rõ khu vực
	Kinds   []Facet `json:"kinds"`   // danh sách chức năng + loại cũ CTV còn mang
	// Deleted: số tài khoản CTV đã tự xoá. Danh sách /ctvs vẫn hiện (còn hồ sơ, tiền), trang Công trình / Bản đồ không
	// đếm: tiêu đề ghi rõ để 2 số khớp nhau (audit 12/2026: 181 người ở /ctvs, 180 CTV ở /houses, /map).
	Deleted int `json:"deleted"`
}

type Facet struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// CTVProfileInput: admin sửa khu vực (mã tỉnh, ” = tự tính), chức năng, ghi chú của 1 CTV.
type CTVProfileInput struct {
	Region string `json:"region"`
	Kind   string `json:"kind"`
	Note   string `json:"note"`
	// OnlyRegion: chỉ đổi khu vực, giữ chức năng + ghi chú (sửa nhanh ở bảng danh sách CTV, góp ý #61)
	OnlyRegion bool `json:"only_region"`
}

type userService struct {
	lark     LarkCTVSource // form tuyển CTV trên Lark (nil: tắt)
	repo     repository.UserRepository
	auth     repository.AuthRepository
	houses   repository.HouseRepository
	photos   repository.PhotoRepository
	payments repository.PaymentRepository
	logs     repository.LogRepository
	settings repository.SettingsRepository
}

func NewUserService(repo repository.UserRepository, auth repository.AuthRepository, houses repository.HouseRepository,
	photos repository.PhotoRepository, payments repository.PaymentRepository, logs repository.LogRepository,
	settings repository.SettingsRepository) UserService {
	return &userService{repo: repo, auth: auth, houses: houses, photos: photos, payments: payments, logs: logs, settings: settings}
}

func (s *userService) SetLarkSource(src LarkCTVSource) { s.lark = src }

// Todo: số việc đang chờ vai trò này (CTV: nháp + trả lại; admin: chờ duyệt; kế toán: CTV đủ điều kiện).
func todoOf(ctx context.Context, u *model.User, houses repository.HouseRepository, payments repository.PaymentRepository,
	settings repository.SettingsRepository) (int, error) {
	switch u.Role {
	case model.RoleAdmin, model.RoleKiemDuyet:
		return houses.Count(ctx, repository.HouseFilter{Statuses: []string{model.StatusPending}})
	case model.RoleKetoan: // CTV đủ điều kiện trả ngay: cùng quy tắc với trang Thanh toán (payQueue)
		ready, _, err := payQueue(ctx, payments, settings, false)
		return len(ready), err
	case model.RoleSale, model.RoleThamDinh:
		return 0, nil
	default:
		return houses.CTVTodo(ctx, u.ID)
	}
}

func (s *userService) Me(ctx context.Context, u *model.User) (*MeResult, error) {
	res := &MeResult{User: u, Bank: BankParts(u.Bank)}
	var err error
	if res.Todo, err = todoOf(ctx, u, s.houses, s.payments, s.settings); err != nil {
		return nil, err
	}
	if u.Role == model.RoleCTV {
		m, err := s.houses.CTVMoney(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		res.Money = &m
	}
	return res, nil
}

func (s *userService) UpdateBank(ctx context.Context, u *model.User, name, no, owner string) (*model.User, error) {
	if u.Role != model.RoleCTV {
		return nil, ErrForbidden
	}
	// App vào bằng SĐT (ai biết SĐT cũng vào được): đã có tài khoản nhận tiền thì CTV không tự đổi, nhờ admin đổi trên web.
	// Chữ bot Messenger ghi mà không có số tài khoản ("gửi sau") thì coi như chưa có
	if hasBankNo(u.Bank) {
		return nil, fail(ErrForbidden, "Tài khoản ngân hàng đã lưu. Muốn đổi, liên hệ admin Vua Thầu để đổi giúp.")
	}
	bank := BankFrom(name, no, owner)
	if bank == "" {
		return nil, fail(ErrInvalidInput, "Chưa lưu: cần đủ ngân hàng, số tài khoản (6-20 chữ số) và tên chủ tài khoản.")
	}
	if err := s.repo.UpdateBank(ctx, u.ID, bank); err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, u.ID)
}

// SetCTVBank: admin đổi tài khoản nhận tiền cho CTV (CTV không tự đổi được khi đã có).
func (s *userService) SetCTVBank(ctx context.Context, by *model.User, id int64, name, no, owner string) (string, error) {
	u, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && u.Role != model.RoleCTV) {
		return "", fail(ErrNotFound, "Không tìm thấy cộng tác viên.")
	}
	if err != nil {
		return "", err
	}
	bank := BankFrom(name, no, owner)
	if bank == "" {
		return "", fail(ErrInvalidInput, "Chưa lưu: cần đủ ngân hàng, số tài khoản (6-20 chữ số) và tên chủ tài khoản.")
	}
	if bank == u.Bank {
		return "Tài khoản ngân hàng không đổi.", nil
	}
	if err := s.repo.UpdateBank(ctx, id, bank); err != nil {
		return "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActCTVBank, nil, nil, fmt.Sprintf("%s: %s -> %s", u.Name, u.Bank, bank))
	return fmt.Sprintf("Đã đổi tài khoản nhận tiền của %s.", u.Name), nil
}

// MinStaffPassword: mật khẩu nhân viên web (admin, kế toán, sale) đặt mới cần ít nhất ngần này ký tự.
// Chỉ kiểm khi đặt / đổi mật khẩu, không kiểm lúc đăng nhập: tài khoản cũ mật khẩu ngắn hơn vẫn vào được.
const MinStaffPassword = 8

// minAppPassword: CTV, nhà thầu dùng app (app cũ vẫn gợi ý "từ 6 ký tự").
const minAppPassword = 6

// MinPassword: độ dài tối thiểu của mật khẩu mới theo vai trò chủ tài khoản.
func MinPassword(role string) int {
	if role == model.RoleCTV || role == model.RoleNhaThau {
		return minAppPassword
	}
	return MinStaffPassword
}

// validNewPassword: đủ độ dài tối thiểu theo vai trò, không quá 72 byte (giới hạn bcrypt).
func validNewPassword(role, pw string) bool {
	return utf8.RuneCountInString(pw) >= MinPassword(role) && len(pw) <= 72
}

func (s *userService) ChangePassword(ctx context.Context, u *model.User, old, new string) (*model.User, error) {
	if !checkPassword(u.PasswordHash, old) {
		return nil, fail(ErrInvalidInput, "Chưa đổi được: mật khẩu hiện tại sai.")
	}
	if !validNewPassword(u.Role, new) {
		return nil, fail(ErrInvalidInput, "Chưa đổi được: mật khẩu mới cần ít nhất %d ký tự.", MinPassword(u.Role))
	}
	hash, err := hashPassword(new)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdatePassword(ctx, u.ID, hash); err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, u.ID)
}

func randomSecret() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// DeleteSelf: CTV tự xoá tài khoản (CH Play bắt buộc). Hồ sơ, phiếu chi giữ dưới tên ẩn danh để đối soát.
func (s *userService) DeleteSelf(ctx context.Context, u *model.User) (string, error) {
	if u.Role != model.RoleCTV && u.Role != model.RoleNhaThau { // CH Play: người dùng app tự xoá được tài khoản
		return "", ErrForbidden
	}
	var m model.Money
	if u.Role == model.RoleCTV {
		var err error
		if m, err = s.houses.CTVMoney(ctx, u.ID); err != nil {
			return "", err
		}
	}
	hash, err := hashPassword(randomSecret())
	if err != nil {
		return "", err
	}
	if err := s.repo.Anonymize(ctx, u.ID, hash); err != nil {
		return "", err
	}
	note := ""
	if m.Owed > 0 {
		note = "còn " + Money(m.Owed) + " chưa trả"
	}
	_ = s.logs.Add(ctx, u.ID, ActSelfDel, nil, nil, note)
	return "Đã xoá tài khoản và thông tin cá nhân của bạn. Cảm ơn bạn đã cộng tác với Vua Thầu.", nil
}

// ListStaff: trang Nhân viên = nhân viên + thẩm định viên (CTV có quyền thẩm định, 16/12/2026; user.appraiser = true).
// appraisers: chỉ thẩm định viên (cả vai trò thamdinh cũ).
func (s *userService) ListStaff(ctx context.Context, appraisers bool) ([]model.User, error) {
	roles := StaffRoles
	if appraisers {
		roles = []string{model.RoleThamDinh}
	}
	staff, err := s.repo.ListStaff(ctx, roles)
	if err != nil {
		return nil, err
	}
	ctvs, err := s.repo.ListAppraisers(ctx)
	if err != nil {
		return nil, err
	}
	return append(staff, ctvs...), nil
}

var roleLabel = map[string]string{model.RoleCTV: "cộng tác viên", model.RoleAdmin: "admin", model.RoleKetoan: "kế toán", model.RoleSale: "sale",
	model.RoleThamDinh: "thẩm định viên", model.RoleKiemDuyet: "người kiểm duyệt"}

func (s *userService) AddStaff(ctx context.Context, by *model.User, in AddStaffInput) (*model.User, string, error) {
	login, name := LoginID(in.Login), truncate(in.Name, 100)
	if p := normPhone(in.Login); ValidPhone(p) { // như Login: +84 9xx lưu thành 09xx
		login = p
	}
	if in.Role == model.RoleThamDinh {
		return s.addAppraiser(ctx, by, in.Login, name)
	}
	if !slices.Contains(StaffRoles, in.Role) || name == "" || !validNewPassword(in.Role, in.Password) ||
		!(ValidPhone(login) || staffLogin.MatchString(login)) {
		return nil, "", fail(ErrInvalidInput, "Chưa thêm: tên đăng nhập 3-30 ký tự a-z, 0-9, _ (hoặc SĐT), có họ tên, mật khẩu từ 8 ký tự.")
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		return nil, "", err
	}
	u := &model.User{Username: login, Name: name, Role: in.Role, PasswordHash: hash}
	if err := s.auth.CreateUser(ctx, u); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, "", fail(ErrConflict, "Tên đăng nhập %s đã có người dùng.", login)
		}
		return nil, "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActAddStaff, nil, nil, fmt.Sprintf("%s (%s, %s)", name, login, roleLabel[in.Role]))
	return u, fmt.Sprintf("Đã thêm %s %s, đăng nhập bằng %s.", roleLabel[in.Role], name, login), nil
}

// addAppraiser: admin thêm thẩm định viên ở trang Nhân viên bằng SĐT (16/12/2026). Thẩm định viên = tài khoản CTV +
// quyền thẩm định, đăng nhập app bằng SĐT (ô Thẩm định viên), không có mật khẩu. SĐT đã là CTV: bật quyền cho CTV đó.
func (s *userService) addAppraiser(ctx context.Context, by *model.User, raw, name string) (*model.User, string, error) {
	phone := normPhone(raw)
	if !ValidPhone(phone) || name == "" {
		return nil, "", fail(ErrInvalidInput, "Chưa thêm: thẩm định viên cần họ tên và SĐT hợp lệ (10 số, bắt đầu bằng 0).")
	}
	if old, err := s.auth.FindByLogin(ctx, phone); err == nil {
		if old.Role != model.RoleCTV || old.Locked == model.LockedDeleted {
			return nil, "", fail(ErrConflict, "SĐT %s đã được dùng cho một tài khoản khác (%s).", phone, roleLabel[old.Role])
		}
		if err := s.repo.SetAppraiser(ctx, old.ID, true); err != nil {
			return nil, "", err
		}
		old.Appraiser = true
		_ = s.logs.Add(ctx, by.ID, ActAppraiserOn, nil, nil, fmt.Sprintf("%s (%s)", old.Name, old.Username))
		return old, fmt.Sprintf("SĐT %s đã là CTV %s: đã bật quyền thẩm định, đăng nhập app bằng SĐT này.", phone, old.Name), nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, "", err
	}
	// không mật khẩu: chuỗi không phải bcrypt, chỉ vào được bằng SĐT (như CTV tạo từ Messenger)
	u := &model.User{Username: phone, Name: name, Role: model.RoleCTV, PasswordHash: "!thamdinh:" + randomSecret()}
	if err := s.auth.CreateUser(ctx, u); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, "", fail(ErrConflict, "SĐT %s đã được dùng cho một tài khoản khác.", phone)
		}
		return nil, "", err
	}
	if err := s.repo.SetAppraiser(ctx, u.ID, true); err != nil {
		return nil, "", err
	}
	u.Appraiser = true
	_ = s.logs.Add(ctx, by.ID, ActAddStaff, nil, nil, fmt.Sprintf("%s (%s, thẩm định viên)", name, phone))
	return u, fmt.Sprintf("Đã thêm thẩm định viên %s. Đăng nhập app bằng SĐT %s, chọn \"Thẩm định viên\".", name, phone), nil
}

func (s *userService) AddCTV(ctx context.Context, by *model.User, in AddCTVInput) (*model.User, string, error) {
	phone, name := normPhone(in.Phone), truncate(PersonName(in.Name), 100)
	if name == "" || !ValidPhone(phone) {
		return nil, "", fail(ErrInvalidInput, "Chưa tạo: cần họ tên và SĐT hợp lệ (10-11 số, bắt đầu bằng 0).")
	}
	// CTV đăng nhập app bằng SĐT, không cần mật khẩu: bỏ trống thì máy chủ tự đặt mật khẩu ngẫu nhiên (18/12/2026)
	if in.Password == "" {
		in.Password = randomSecret()
	} else if utf8.RuneCountInString(in.Password) < 6 || len(in.Password) > 72 {
		return nil, "", fail(ErrInvalidInput, "Chưa tạo: mật khẩu cần ít nhất 6 ký tự.")
	}
	bank := ""
	if strings.TrimSpace(in.BankName+in.BankNo+in.BankOwner) != "" {
		if bank = BankFrom(in.BankName, in.BankNo, in.BankOwner); bank == "" {
			return nil, "", fail(ErrInvalidInput, "Chưa tạo: ngân hàng cần đủ tên ngân hàng, số tài khoản (chỉ số) và tên chủ tài khoản, hoặc bỏ trống cả 3 ô.")
		}
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		return nil, "", err
	}
	u := &model.User{Username: phone, Name: name, Role: model.RoleCTV, PasswordHash: hash, Bank: bank}
	if err := s.auth.CreateUser(ctx, u); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			if old, e := s.auth.FindByLogin(ctx, phone); e == nil && old.Role == model.RoleCTV {
				return nil, "", fail(ErrConflict, "SĐT %s đã có tài khoản CTV %s. Mở trang CTV đó để đặt mật khẩu mới.", phone, old.Name)
			}
			return nil, "", fail(ErrConflict, "SĐT %s đã được dùng cho một tài khoản khác.", phone)
		}
		return nil, "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActAddCTV, nil, nil, fmt.Sprintf("%s (%s)", name, phone))
	return u, fmt.Sprintf("Đã tạo tài khoản CTV %s. Đăng nhập app bằng SĐT %s và mật khẩu vừa đặt.", name, phone), nil
}

func (s *userService) target(ctx context.Context, by *model.User, id int64) (*model.User, error) {
	x, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fail(ErrNotFound, "Không tìm thấy tài khoản.")
	}
	if err != nil {
		return nil, err
	}
	if x.Locked == model.LockedDeleted {
		return nil, fail(ErrForbidden, "CTV đã tự xoá tài khoản này.")
	}
	return x, nil
}

func (s *userService) SetLocked(ctx context.Context, by *model.User, id int64, locked bool, reason string) (string, error) {
	if id == by.ID {
		return "", fail(ErrForbidden, "Không tự khoá tài khoản của chính mình.")
	}
	x, err := s.target(ctx, by, id)
	if err != nil {
		return "", err
	}
	// người kiểm duyệt chỉ khoá / mở khoá tài khoản CTV; nhân viên, nhà thầu: admin
	if by.Role != model.RoleAdmin && x.Role != model.RoleCTV {
		return "", fail(ErrForbidden, "Bạn chỉ khoá / mở khoá được tài khoản cộng tác viên.")
	}
	v, act, word := model.LockedNone, ActUnlock, "mở khoá"
	if locked {
		v, act, word = model.LockedByAdmin, ActLock, "khoá"
	}
	if err := s.repo.SetLocked(ctx, id, v); err != nil {
		return "", err
	}
	note := fmt.Sprintf("%s (%s)", x.Name, x.Username)
	if reason = truncate(reason, 300); reason != "" {
		note += ": " + reason
	}
	_ = s.logs.Add(ctx, by.ID, act, nil, nil, note)
	return fmt.Sprintf("Đã %s tài khoản %s.", word, x.Name), nil
}

// SetAppraiser: bật / tắt quyền thẩm định của 1 CTV (góp ý 16/12/2026: thẩm định viên = CTV + chức năng thẩm định
// trên app). Admin, người kiểm duyệt (router).
func (s *userService) SetAppraiser(ctx context.Context, by *model.User, id int64, on bool) (string, error) {
	x, err := s.target(ctx, by, id)
	if err != nil {
		return "", err
	}
	if x.Role != model.RoleCTV {
		return "", fail(ErrInvalidInput, "Chỉ bật quyền thẩm định cho tài khoản cộng tác viên.")
	}
	if err := s.repo.SetAppraiser(ctx, id, on); err != nil {
		return "", err
	}
	act, word := ActAppraiserOff, "Đã tắt"
	if on {
		act, word = ActAppraiserOn, "Đã bật"
	}
	_ = s.logs.Add(ctx, by.ID, act, nil, nil, fmt.Sprintf("%s (%s)", x.Name, x.Username))
	return fmt.Sprintf("%s quyền thẩm định cho %s.", word, x.Name), nil
}

// SetAppraiseAlways: CTV có quyền thẩm định vào app bằng ô nào cũng là thẩm định viên (góp ý 29/12/2026: anh Phong
// không phải đăng xuất để đổi ô). Admin, người kiểm duyệt (router).
func (s *userService) SetAppraiseAlways(ctx context.Context, by *model.User, id int64, on bool) (string, error) {
	x, err := s.target(ctx, by, id)
	if err != nil {
		return "", err
	}
	if x.Role != model.RoleCTV || !x.Appraiser {
		return "", fail(ErrInvalidInput, "Bật quyền thẩm định cho CTV này trước.")
	}
	if err := s.repo.SetAppraiseAlways(ctx, id, on); err != nil {
		return "", err
	}
	act, word := ActAlwaysOff, "Đã tắt"
	if on {
		act, word = ActAlwaysOn, "Đã bật"
	}
	_ = s.logs.Add(ctx, by.ID, act, nil, nil, fmt.Sprintf("%s (%s)", x.Name, x.Username))
	return fmt.Sprintf("%s vào ô nào cũng là thẩm định viên cho %s.", word, x.Name), nil
}

func (s *userService) ResetPassword(ctx context.Context, by *model.User, id int64, pw string) (string, error) {
	x, err := s.target(ctx, by, id)
	if err != nil {
		return "", err
	}
	if !validNewPassword(x.Role, pw) {
		return "", fail(ErrInvalidInput, "Mật khẩu mới cần ít nhất %d ký tự.", MinPassword(x.Role))
	}
	hash, err := hashPassword(pw)
	if err != nil {
		return "", err
	}
	if err := s.repo.UpdatePassword(ctx, id, hash); err != nil {
		return "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActResetPW, nil, nil, fmt.Sprintf("%s (%s)", x.Name, x.Username))
	return fmt.Sprintf("Đã đặt mật khẩu mới cho %s. Báo họ đăng nhập lại bằng mật khẩu này.", x.Name), nil
}

func pages(found int) int { return max(1, (found+PageSize-1)/PageSize) }

func (s *userService) ListCTVs(ctx context.Context, f repository.CTVFilter, page int) ([]repository.CTVRow, int, int, error) {
	page = max(1, page)
	f.Q = strings.TrimSpace(f.Q)
	if f.Bank != "co" && f.Bank != "chua" {
		f.Bank = ""
	}
	if f.Status != "tich_cuc" && f.Status != "dang_ky" {
		f.Status = ""
	}
	rows, found, err := s.repo.ListCTVs(ctx, f, PageSize, (page-1)*PageSize)
	for i := range rows {
		rows[i].Bank = MaskBankNo(rows[i].Bank)
		rows[i].Phone = ctvPhone(rows[i].Username, rows[i].InboxTel)
	}
	return rows, found, page, err
}

// ctvPhone: SĐT gọi được của CTV trong danh sách (góp ý #60): tên đăng nhập nếu là SĐT (CTV Messenger chưa có SĐT
// đăng nhập bằng mã "mess_..."), không thì SĐT bên Messenger; không có: "".
func ctvPhone(login, inboxTel string) string {
	if p := normPhone(login); ValidPhone(p) {
		return login
	}
	for _, s := range phoneSep.Split(inboxTel, -1) {
		if p := normPhone(s); ValidPhone(p) {
			return p
		}
	}
	return ""
}

var longDigits = regexp.MustCompile(`\d[\d\s.-]{3,}\d`)

// MaskBankNo: che số tài khoản trong chuỗi ngân hàng, chỉ để 4 số cuối ("Agribank · ••••9152 · NGUYEN VAN A").
// Danh sách CTV dùng (góp ý #62: mở trang / chụp màn hình là lộ số TK); số đầy đủ chỉ ở trang 1 CTV và lúc lập phiếu chi.
func MaskBankNo(bank string) string {
	return longDigits.ReplaceAllStringFunc(bank, func(m string) string {
		d := CleanPhone(m)
		if len(d) < 5 {
			return m
		}
		return "••••" + d[len(d)-4:]
	})
}

func (s *userService) CTVFacets(ctx context.Context) (*CTVFacets, error) {
	regions, kinds, err := s.repo.CTVFacets(ctx)
	if err != nil {
		return nil, err
	}
	res := &CTVFacets{Regions: []Facet{}, Kinds: []Facet{}}
	for code, n := range regions {
		if code == "" {
			continue
		}
		label := code
		if p := province.ByCode(code); p != nil {
			label = p.Name
		}
		res.Regions = append(res.Regions, Facet{Value: code, Label: label, Count: n})
	}
	sortFacetsVI(res.Regions) // "Đ..." sau "D...", trước "E..." (không xếp theo mã byte: Đ sau V)
	if res.Deleted, err = s.repo.CountDeletedCTVs(ctx); err != nil {
		return nil, err
	}
	if n := regions[""]; n > 0 {
		res.Regions = append(res.Regions, Facet{Value: "-", Label: "Chưa rõ khu vực", Count: n})
	}
	list, err := s.settings.Kinds(ctx)
	if err != nil {
		return nil, err
	}
	for _, k := range list {
		res.Kinds = append(res.Kinds, Facet{Value: k, Label: k, Count: kinds[k]})
	}
	for k, n := range kinds { // loại đã bỏ khỏi danh sách nhưng còn CTV mang
		if !slices.Contains(list, k) {
			res.Kinds = append(res.Kinds, Facet{Value: k, Label: k, Count: n})
		}
	}
	return res, nil
}

func (s *userService) SetCTVProfile(ctx context.Context, by *model.User, id int64, in CTVProfileInput) (string, error) {
	u, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && u.Role != model.RoleCTV) {
		return "", fail(ErrNotFound, "Không tìm thấy cộng tác viên.")
	}
	if err != nil {
		return "", err
	}
	old, err := s.repo.Profile(ctx, id)
	if err != nil {
		return "", err
	}
	if in.OnlyRegion {
		in.Kind, in.Note = old.Kind, old.Note
	}
	in.Region, in.Kind, in.Note = strings.TrimSpace(in.Region), strings.TrimSpace(in.Kind), strings.TrimSpace(in.Note)
	if c := province.Code(in.Region); c != "" {
		in.Region = c // tên tỉnh / viết tắt gửi lên: lưu mã chuẩn
	}
	if in.Region != "" && province.ByCode(in.Region) == nil {
		return "", fail(ErrInvalidInput, "Khu vực không hợp lệ.")
	}
	if in.Kind == "" {
		in.Kind = old.Kind
	}
	if in.Kind != old.Kind {
		kinds, err := s.settings.Kinds(ctx)
		if err != nil {
			return "", err
		}
		if !slices.Contains(kinds, in.Kind) {
			return "", fail(ErrInvalidInput, "Chức năng không có trong danh sách (sửa danh sách ở trang \"Cấu hình\").")
		}
	}
	if utf8.RuneCountInString(in.Note) > 1000 {
		return "", fail(ErrInvalidInput, "Ghi chú dài quá 1000 ký tự.")
	}
	if err := s.repo.SetProfile(ctx, id, in.Region, in.Kind, in.Note); err != nil {
		return "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActCTVProfile, nil, nil, fmt.Sprintf("%s (%s): khu vực %s, chức năng %s", u.Name, u.Username,
		regionText(in.Region), in.Kind))
	return fmt.Sprintf("Đã lưu thông tin %s.", u.Name), nil
}

// SetCTVLogin: admin đặt SĐT làm tên đăng nhập app cho CTV (CTV tạo từ Messenger chưa có SĐT, hoặc đổi số).
// Mật khẩu vẫn do admin đặt riêng (Đặt lại mật khẩu).
func (s *userService) SetCTVLogin(ctx context.Context, by *model.User, id int64, phone string) (string, error) {
	u, err := s.repo.GetByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && u.Role != model.RoleCTV) {
		return "", fail(ErrNotFound, "Không tìm thấy cộng tác viên.")
	}
	if err != nil {
		return "", err
	}
	p := normPhone(phone)
	if !ValidPhone(p) {
		return "", fail(ErrInvalidInput, "SĐT 10-11 số, bắt đầu bằng 0 hoặc +84.")
	}
	if p == u.Username {
		return "SĐT không đổi.", nil
	}
	if other, err := s.auth.FindByLogin(ctx, p); err == nil && other.ID != id {
		return "", fail(ErrConflict, "SĐT %s đã là tài khoản của %s.", p, other.Name)
	} else if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return "", err
	}
	if err := s.repo.SetLogin(ctx, id, p); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return "", fail(ErrConflict, "SĐT %s đã có người dùng.", p)
		}
		return "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActCTVLogin, nil, nil, fmt.Sprintf("%s: %s -> %s", u.Name, u.Username, p))
	return fmt.Sprintf("Đã đặt SĐT đăng nhập cho %s: %s. CTV mở app, nhập SĐT này là vào được.", u.Name, p), nil
}

func regionText(code string) string {
	if p := province.ByCode(code); p != nil {
		return p.Name
	}
	return "tự tính"
}

// SaveKinds: admin sửa danh sách chức năng CTV (bỏ trùng, bỏ ô trống, tối đa 20 loại, mỗi loại tối đa 40 ký tự).
func (s *userService) SaveKinds(ctx context.Context, by *model.User, in []string) ([]string, string, error) {
	kinds := []string{}
	for _, k := range in {
		k = strings.Join(strings.Fields(k), " ")
		if k == "" || slices.Contains(kinds, k) {
			continue
		}
		if utf8.RuneCountInString(k) > 40 {
			return nil, "", fail(ErrInvalidInput, "Tên chức năng dài quá 40 ký tự: %s", k)
		}
		kinds = append(kinds, k)
	}
	if len(kinds) == 0 {
		return nil, "", fail(ErrInvalidInput, "Cần ít nhất 1 chức năng.")
	}
	if len(kinds) > 20 {
		return nil, "", fail(ErrInvalidInput, "Tối đa 20 chức năng.")
	}
	if err := s.settings.SaveKinds(ctx, kinds); err != nil {
		return nil, "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActSettings, nil, nil, "Chức năng CTV: "+strings.Join(kinds, ", "))
	return kinds, "Đã lưu danh sách chức năng.", nil
}

// cleanTips: bỏ trùng, bỏ ô trống; tối đa 20 câu mỗi nhóm, mỗi câu tối đa 60 ký tự.
func cleanTips(in []string, group string) ([]string, error) {
	out := []string{}
	for _, t := range in {
		t = strings.Join(strings.Fields(t), " ")
		if t == "" || slices.Contains(out, t) {
			continue
		}
		if utf8.RuneCountInString(t) > 60 {
			return nil, fail(ErrInvalidInput, "Câu mẫu dài quá 60 ký tự: %s", t)
		}
		out = append(out, t)
	}
	if len(out) > 20 {
		return nil, fail(ErrInvalidInput, "Tối đa 20 câu mẫu %s.", group)
	}
	return out, nil
}

func (s *userService) SaveTips(ctx context.Context, by *model.User, in model.AppraisalTips) (model.AppraisalTips, string, error) {
	var t model.AppraisalTips
	var err error
	if t.Good, err = cleanTips(in.Good, "điểm tốt"); err != nil {
		return t, "", err
	}
	if t.Care, err = cleanTips(in.Care, "cần lưu ý"); err != nil {
		return t, "", err
	}
	if err := s.settings.SaveTips(ctx, t); err != nil {
		return t, "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActSettings, nil, nil, "Câu mẫu thẩm định: "+strings.Join(append(slices.Clone(t.Good), t.Care...), ", "))
	return t, "Đã lưu câu mẫu.", nil
}

// SaveReasons: lý do mẫu trả lại / từ chối (góp ý 28/12/2026: thêm, sửa, xoá ngay ở trang duyệt). Mỗi nhóm tối đa 20 câu, 60 ký tự.
func (s *userService) SaveReasons(ctx context.Context, by *model.User, in map[string][]string) (map[string][]string, string, error) {
	out := map[string][]string{}
	for k, group := range map[string]string{model.StatusReturned: "trả lại", model.StatusRejected: "từ chối"} {
		list, err := cleanTips(in[k], group)
		if err != nil {
			return nil, "", err
		}
		out[k] = list
	}
	if err := s.settings.SaveReasons(ctx, out); err != nil {
		return nil, "", err
	}
	_ = s.logs.Add(ctx, by.ID, ActSettings, nil, nil, "Lý do mẫu: trả lại "+strings.Join(out[model.StatusReturned], ", ")+"; từ chối "+strings.Join(out[model.StatusRejected], ", "))
	return out, "Đã lưu lý do mẫu.", nil
}

func (s *userService) CTV(ctx context.Context, id int64, page int) (*CTVDetail, error) {
	u, err := s.repo.GetByID(ctx, id)
	isCTV := err == nil && u.Role == model.RoleCTV
	if err == nil && u.Role == model.RoleNhaThau { // đã chuyển sang nhà thầu: còn lịch sử CTV thì vẫn mở được (tra tiền đã chi)
		isCTV, err = s.repo.SwitchedCTV(ctx, id)
	}
	if errors.Is(err, repository.ErrNotFound) || (err == nil && !isCTV) {
		return nil, fail(ErrNotFound, "Không tìm thấy cộng tác viên.")
	}
	if err != nil {
		return nil, err
	}
	d := &CTVDetail{User: u, Bank: BankParts(u.Bank)}
	if d.Money, err = s.houses.CTVMoney(ctx, id); err != nil {
		return nil, err
	}
	hf := repository.HouseFilter{CTVID: id}
	if d.Found, err = s.houses.Count(ctx, hf); err != nil {
		return nil, err
	}
	d.Pages = pages(d.Found)
	d.Page = min(max(page, 1), d.Pages) // trang quá số trang (hồ sơ vừa bớt): về trang cuối
	if d.Rows, err = s.houses.List(ctx, hf, PageSize, (d.Page-1)*PageSize); err != nil {
		return nil, err
	}
	if err := withStats(ctx, s.photos, d.Rows); err != nil {
		return nil, err
	}
	if d.Counts, err = s.houses.CTVStatusCounts(ctx, id); err != nil {
		return nil, err
	}
	if d.Pays, err = s.payments.Payouts(ctx, id); err != nil {
		return nil, err
	}
	if d.Adjustments, err = s.payments.Adjustments(ctx, id, false); err != nil {
		return nil, err
	}
	if d.Profile, err = s.repo.Profile(ctx, id); err != nil {
		return nil, err
	}
	info, at, err := s.repo.InboxInfo(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(info) > 0 {
		d.Inbox, d.InboxAt = info, at
	}
	d.LoginPhone = ValidPhone(u.Username)
	d.Phone = ctvPhone(u.Username, inboxTel(info))
	return d, nil
}

var viCollator = struct {
	sync.Mutex
	c *collate.Collator
}{c: collate.New(language.Vietnamese)}

// sortFacetsVI: xếp lựa chọn ô lọc theo thứ tự chữ cái tiếng Việt (A Ă Â B C D Đ E...).
func sortFacetsVI(fs []Facet) {
	viCollator.Lock() // Collator không an toàn khi dùng song song
	defer viCollator.Unlock()
	slices.SortStableFunc(fs, func(a, b Facet) int { return viCollator.c.CompareString(a.Label, b.Label) })
}

// regionFixes: giá trị users.region cần đổi -> mã tỉnh chuẩn. Đã là mã tỉnh: bỏ qua; không nhận ra tỉnh: giữ nguyên
// (không xoá dữ liệu, admin chọn lại ở /ctvs).
func regionFixes(values []string) (fix map[string]string, unknown []string) {
	fix = map[string]string{}
	for _, v := range values {
		if province.ByCode(v) != nil {
			continue
		}
		if code := province.Code(v); code != "" {
			fix[v] = code
		} else {
			unknown = append(unknown, v)
		}
	}
	return fix, unknown
}

func (s *userService) NormalizeRegions(ctx context.Context) (int, error) {
	values, err := s.repo.RegionValues(ctx)
	if err != nil {
		return 0, err
	}
	fix, unknown := regionFixes(values)
	n := 0
	for from, to := range fix {
		k, err := s.repo.RenameRegion(ctx, from, to)
		if err != nil {
			return n, err
		}
		n += int(k)
	}
	if len(unknown) > 0 {
		log.Printf("khu vực CTV: %d giá trị không nhận ra tỉnh, giữ nguyên: %q", len(unknown), unknown)
	}
	return n, nil
}
