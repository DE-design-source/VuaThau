package service

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/scrypt"

	"vuathau/backend/internal/integration/google"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/token"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
)

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timing-equalizer"), bcrypt.DefaultCost)

// RegisterInput: CTV đăng ký trên app. IDToken (Google) không bắt buộc.
type RegisterInput struct {
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Password  string `json:"password"`
	BankName  string `json:"bank_name"`
	BankNo    string `json:"bank_no"`
	BankOwner string `json:"bank_owner"`
	IDToken   string `json:"id_token"`
	// Màn Tạo tài khoản (góp ý slide 24/11): bạn là CTV / Tổ đội (nhà thầu đăng ký riêng, chờ xác minh)
	Role       string   `json:"role"` // "ctv" (mặc định) | "todoi"
	Company    string   `json:"company"`
	Categories []string `json:"categories"` // hạng mục thực hiện: Nhà phố, Biệt thự, Sửa chữa...
	Province   string   `json:"province"`
	Ward       string   `json:"ward"`
	Street     string   `json:"street"`
}

// PhoneResult: app đăng nhập bằng SĐT. Registered = false: SĐT chưa có tài khoản, app sang Đăng ký (điền sẵn SĐT).
type PhoneResult struct {
	*AuthResult
	Registered bool   `json:"registered"`
	Phone      string `json:"phone"`
	// NTPending: chọn "Nhà thầu", SĐT đã đăng ký form nhà thầu nhưng Vua Thầu chưa xác minh
	NTPending bool `json:"nt_pending,omitempty"`
	// Name: chưa có tài khoản ở vai trò này nhưng SĐT đã có tài khoản vai trò khác: tên để app điền sẵn khi đăng ký
	Name string `json:"name,omitempty"`
}

type LoginInput struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	// IP: IP thật của người gửi (handler điền, middleware.ClientIP). Đếm sai mật khẩu theo cặp (tên đăng nhập, IP).
	IP string `json:"-"`
}

type AuthResult struct {
	User        *model.User `json:"user"`
	AccessToken string      `json:"access_token"`
	ExpiresIn   int64       `json:"expires_in"` // seconds
	Message     string      `json:"message,omitempty"`
}

// GoogleResult: Google đã có tài khoản thì kèm AuthResult; chưa thì Registered = false để app sang Đăng ký.
type GoogleResult struct {
	*AuthResult
	Registered bool             `json:"registered"`
	Google     *google.Identity `json:"google,omitempty"`
}

type AuthService interface {
	Register(ctx context.Context, in RegisterInput) (*AuthResult, error)
	Login(ctx context.Context, in LoginInput) (*AuthResult, error)
	Google(ctx context.Context, idToken string) (*GoogleResult, error)
	// PhoneLogin: CTV vào app chỉ bằng SĐT (góp ý 20/11/2026), không mật khẩu.
	// as: vai trò người dùng chọn ở màn đăng nhập ("ctv" | "nhathau"); trống: không kiểm (app cũ).
	PhoneLogin(ctx context.Context, phone, as string) (*PhoneResult, error)
	// Issue cấp token mới cho người dùng (sau khi đổi mật khẩu).
	Issue(u *model.User) (*AuthResult, error)
	// SwitchRole: tài khoản app tự chuyển giữa Cộng tác viên và Nhà thầu (doanh nghiệp) trên cùng SĐT.
	SwitchRole(ctx context.Context, u *model.User, in SwitchRoleInput) (*AuthResult, error)
}

// SwitchRoleInput: POST /auth/switch-role.
type SwitchRoleInput struct {
	Role string `json:"role"` // vai trò muốn chuyển sang: "ctv" | "nhathau"
	// Company: tên công ty khi sang nhà thầu (không bắt buộc; đã có hồ sơ công ty thì giữ tên cũ)
	Company string `json:"company"`
}

// GoogleVerifier: xác minh id_token Google Sign-In.
type GoogleVerifier interface {
	Verify(ctx context.Context, idToken string) *google.Identity
}

type authService struct {
	repo      repository.AuthRepository
	google    GoogleVerifier
	jwtSecret string
	jwtExpiry time.Duration

	mu    sync.Mutex
	fails map[string]failCount // chống dò mật khẩu, theo cặp tên đăng nhập + IP (failKey)

	upgrade func(ctx context.Context, id int64, hash string) error
}

type failCount struct {
	n     int
	since time.Time
}

const (
	maxFails   = 5
	failWindow = 5 * time.Minute
)

func NewAuthService(repo repository.AuthRepository, g GoogleVerifier, jwtSecret string, jwtExpiry time.Duration) AuthService {
	s := &authService{repo: repo, google: g, jwtSecret: jwtSecret, jwtExpiry: jwtExpiry, fails: map[string]failCount{}}
	if up, ok := repo.(interface {
		RehashPassword(ctx context.Context, id int64, hash string) error
	}); ok {
		s.upgrade = up.RehashPassword
	}
	return s
}

func hashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(b), nil
}

func checkPassword(hash, pw string) bool {
	if isLegacyHash(hash) {
		return checkLegacy(hash, pw)
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// Mật khẩu chuyển từ máy chủ Python cũ: "<salt>$<hex scrypt(n=2^14, r=8, p=1, 64 byte)>".
func isLegacyHash(h string) bool {
	return !strings.HasPrefix(h, "$2") && strings.Count(h, "$") == 1
}

func checkLegacy(hash, pw string) bool {
	salt, want, _ := strings.Cut(hash, "$")
	got, err := scrypt.Key([]byte(pw), []byte(salt), 1<<14, 8, 1, 64)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(got)), []byte(want)) == 1
}

// failKey: khoá đếm sai mật khẩu. Theo cặp (tên đăng nhập, IP): người lạ biết tên đăng nhập của admin gõ sai liên tục
// chỉ khoá chính IP của họ, chủ tài khoản ở IP khác vẫn vào được (trước đây khoá theo tên đăng nhập, ai cũng khoá được admin).
// Dò nhiều mật khẩu từ 1 IP vẫn bị chặn (thêm giới hạn /auth/ theo IP ở router).
func failKey(login, ip string) string { return login + "|" + ip }

// reserveAttempt: còn được thử (chưa sai maxFails lần trong failWindow) thì cộng 1 lần thử và trả true.
// Dọn các mục đã hết hạn khi bảng lớn (tên đăng nhập ngẫu nhiên không làm bảng phình mãi).
func (s *authService) reserveAttempt(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if len(s.fails) > 5000 {
		for k, v := range s.fails {
			if now.Sub(v.since) >= failWindow {
				delete(s.fails, k)
			}
		}
	}
	f := s.fails[key]
	if now.Sub(f.since) >= failWindow {
		f = failCount{}
	}
	if f.n >= maxFails {
		return false
	}
	s.fails[key] = failCount{n: f.n + 1, since: now}
	return true
}

func (s *authService) Login(ctx context.Context, in LoginInput) (*AuthResult, error) {
	login := LoginID(in.Login)
	if p := normPhone(in.Login); ValidPhone(p) { // +84 9xx / 84 9xx: cùng tài khoản với 09xx
		login = p
	}
	// Giữ chỗ 1 lần thử trước khi kiểm mật khẩu (tính là sai cho tới khi đúng): gửi song song nhiều lần đoán
	// không vượt được maxFails như khi kiểm rồi mới cộng.
	key := failKey(login, in.IP)
	if !s.reserveAttempt(key) {
		return nil, ErrTooManyAttempts
	}

	u, err := s.repo.FindByLogin(ctx, login)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, fmt.Errorf("find user: %w", err)
	}
	if u == nil || u.Locked == model.LockedDeleted || !checkPassword(u.PasswordHash, in.Password) {
		if u == nil {
			// Tốn cùng thời gian bcrypt để không lộ tên đăng nhập nào tồn tại
			_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(in.Password))
		}
		return nil, ErrInvalidCredentials
	}
	s.mu.Lock()
	delete(s.fails, key)
	s.mu.Unlock()
	if u.Locked != model.LockedNone {
		return nil, ErrLocked
	}
	if isLegacyHash(u.PasswordHash) && s.upgrade != nil { // nâng mật khẩu cũ lên bcrypt, giữ nguyên token_version
		if h, err := hashPassword(in.Password); err == nil {
			_ = s.upgrade(ctx, u.ID, h)
		}
	}
	return s.Issue(u)
}

// PhoneLogin: SĐT có tài khoản ở vai trò của ô đã chọn thì vào luôn; chưa có thì báo app sang Đăng ký (1 SĐT có thể có
// cả tài khoản CTV lẫn nhà thầu, 31/12/2026: ô nào vào đúng tài khoản của ô đó). Tài khoản nhân viên vẫn dùng mật khẩu.
// Ai biết SĐT cũng vào được, nên CTV không tự đổi ngân hàng khi đã có (UserService.UpdateBank), phải nhờ admin.
func (s *authService) PhoneLogin(ctx context.Context, raw, as string) (*PhoneResult, error) {
	phone := normPhone(raw)
	if !ValidPhone(phone) {
		return nil, fail(ErrInvalidInput, "Số điện thoại chưa đúng, nhập 10 số, ví dụ 0912345678.")
	}
	role := model.RoleCTV // ô Cộng tác viên, ô Thẩm định viên (CTV có quyền thẩm định)
	if as == model.RoleNhaThau {
		role = model.RoleNhaThau
	}
	var u *model.User
	var err error
	if as == "" { // app cũ chưa có ô vai trò: tài khoản nào của số này cũng được
		u, err = s.repo.FindByLogin(ctx, phone)
	} else {
		u, err = s.repo.FindByLoginRole(ctx, phone, role)
	}
	if errors.Is(err, repository.ErrNotFound) {
		other, e := s.repo.FindByLogin(ctx, phone)
		if e == nil && other.Role != model.RoleCTV && other.Role != model.RoleNhaThau {
			return nil, fail(ErrForbidden, "Tài khoản nhân viên đăng nhập trên web bằng mật khẩu.")
		}
		if as == model.RoleThamDinh {
			// thẩm định viên: admin bật quyền trên tài khoản CTV có sẵn, không tự đăng ký
			return nil, fail(ErrNotFound, "Số này chưa có tài khoản thẩm định. Liên hệ admin Vua Thầu.")
		}
		// chưa có tài khoản ở vai trò này: app sang Đăng ký đúng vai trò; số đã có tài khoản vai trò khác thì điền sẵn tên
		res := &PhoneResult{Registered: false, Phone: phone}
		if e == nil && other.Locked != model.LockedDeleted {
			res.Name = other.Name
		}
		return res, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find user: %w", err)
	}
	if u.Role != model.RoleCTV && u.Role != model.RoleNhaThau { // CTV và nhà thầu vào app bằng SĐT
		return nil, fail(ErrForbidden, "Tài khoản nhân viên đăng nhập trên web bằng mật khẩu.")
	}
	switch {
	case as == model.RoleThamDinh && !u.Appraises():
		// ô Thẩm định (16/12/2026): đăng nhập SĐT như CTV, chỉ CTV đã được admin bật quyền thẩm định
		return nil, fail(ErrConflict, "Số %s chưa được bật quyền thẩm định. Liên hệ admin Vua Thầu hoặc chọn \"Cộng tác viên\" để đăng nhập.", phone)
	}
	if u.Locked == model.LockedDeleted {
		return nil, fail(ErrLocked, "Tài khoản của số này đã xoá. Liên hệ admin Vua Thầu để mở lại.")
	}
	if u.Locked == model.LockedUnverified {
		return nil, fail(ErrLocked, "Vua Thầu đang xác minh lại hồ sơ nhà thầu của bạn. Xác minh xong, nhập lại số này để vào.")
	}
	res, err := s.signIn(u, "")
	if err != nil {
		return nil, err
	}
	return &PhoneResult{AuthResult: res, Registered: true, Phone: phone}, nil
}

func (s *authService) Register(ctx context.Context, in RegisterInput) (*AuthResult, error) {
	phone := normPhone(in.Phone)
	name := truncate(PersonName(in.Name), 100)
	var g *google.Identity
	if in.IDToken != "" {
		if g = s.google.Verify(ctx, in.IDToken); g == nil {
			return nil, fail(ErrInvalidInput, "Phiên Google đã hết hạn, bấm \"Đăng ký bằng Google\" lại nhé.")
		}
		if u, err := s.repo.FindByGoogle(ctx, g.Sub); err == nil {
			if u.Role == model.RoleCTV {
				return s.signIn(u, "") // Google này đã đăng ký CTV rồi: vào luôn
			}
			g = nil // Google đã gắn với tài khoản nhà thầu: tạo CTV không gắn Google (mỗi Google 1 tài khoản)
		}
		// SĐT đã có tài khoản CTV: không tự gắn Google này vào (chưa có gì chứng minh người gửi là chủ số đó,
		// gắn rồi là người lạ vào được mãi bằng Google của họ). Chủ số vào bằng SĐT như cũ.
		if _, err := s.repo.FindByLoginRole(ctx, phone, model.RoleCTV); err == nil {
			return nil, fail(ErrConflict, "Số điện thoại này đã có tài khoản. Quay lại, nhập SĐT để đăng nhập.")
		}
	}
	// tài khoản nhận tiền không bắt buộc khi đăng ký nữa (app hỏi ở lần nộp hồ sơ đầu, góp ý Lark 26/11/2026);
	// có nhập thì phải đủ 3 ô
	bank := ""
	if strings.TrimSpace(in.BankName+in.BankNo+in.BankOwner) != "" {
		if bank = BankFrom(in.BankName, in.BankNo, in.BankOwner); bank == "" {
			return nil, fail(ErrInvalidInput, "Tài khoản nhận tiền cần đủ ngân hàng, số tài khoản (chỉ số) và tên chủ tài khoản, hoặc bỏ trống cả 3 ô.")
		}
	}
	// mật khẩu không bắt buộc nữa (app vào bằng SĐT); không nhập thì đặt mật khẩu ngẫu nhiên
	pw := in.Password
	if pw == "" {
		pw = randomSecret()
	}
	if !ValidPhone(phone) || utf8.RuneCountInString(pw) < 6 || len(pw) > 72 || name == "" {
		return nil, fail(ErrInvalidInput, "Kiểm tra lại: SĐT hợp lệ và có họ tên.")
	}
	hash, err := hashPassword(pw)
	if err != nil {
		return nil, err
	}
	u := &model.User{Username: phone, Name: name, Role: model.RoleCTV, PasswordHash: hash, Bank: bank}
	if g != nil {
		u.GoogleSub, u.Email = g.Sub, g.Email
	}
	if err := s.repo.CreateUser(ctx, u); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			// trùng SĐT, hoặc email / tài khoản Google đã gắn với số khác (trước đây báo nhầm là trùng SĐT)
			if _, e := s.repo.FindByLoginRole(ctx, phone, model.RoleCTV); e != nil && g != nil {
				return nil, fail(ErrConflict, "Tài khoản Google này đã dùng cho số điện thoại khác. Đăng nhập bằng số đó, hoặc đăng ký bằng SĐT không dùng Google.")
			}
			return nil, fail(ErrConflict, "Số điện thoại này đã có tài khoản.")
		}
		return nil, fmt.Errorf("create user: %w", err)
	}
	// tài khoản đã tạo: khu vực / loại / ghi chú lưu không được thì vẫn cho vào app (trước đây báo lỗi 500, đăng ký
	// lại thì bị "đã có tài khoản"); admin bổ sung sau
	if err := s.saveInfo(ctx, u.ID, in); err != nil {
		log.Printf("đăng ký #%d: lưu khu vực / ghi chú: %v", u.ID, err)
	}
	return s.signIn(u, "Chào mừng bạn! Chụp công trình bằng camera Vua Thầu rồi nộp hồ sơ đầu tiên.")
}

// saveInfo: khu vực + loại (CTV / Tổ đội) + ghi chú (địa chỉ, công ty, hạng mục) từ màn Tạo tài khoản.
func (s *authService) saveInfo(ctx context.Context, id int64, in RegisterInput) error {
	kind := "CTV"
	if in.Role == "todoi" {
		kind = "Tổ đội"
	}
	prov, ward := strings.TrimSpace(in.Province), strings.TrimSpace(in.Ward)
	if p, w, ok := province.Ward(prov, ward); ok {
		prov, ward = p, w
	}
	notes := []string{}
	if a := province.Join(truncate(in.Street, 200), ward, prov); a != "" {
		notes = append(notes, "Địa chỉ: "+a)
	}
	if c := truncate(in.Company, 200); c != "" {
		notes = append(notes, "Công ty: "+c)
	}
	cats := []string{}
	for _, c := range in.Categories {
		if c = truncate(c, 40); c != "" && len(cats) < 10 {
			cats = append(cats, c)
		}
	}
	if len(cats) > 0 {
		notes = append(notes, "Hạng mục: "+strings.Join(cats, ", "))
	}
	if kind == "CTV" && len(notes) == 0 && prov == "" {
		return nil // app cũ: không có gì thêm
	}
	// khu vực lưu mã tỉnh chuẩn (ô lọc /ctvs chỉ có 34 tỉnh; trước đây lưu thẳng tên app gửi: "TP HCM", "TPHCM", NFD...).
	// Không nhận ra tỉnh: để trống (tự tính theo công trình / địa chỉ), tên gốc vẫn nằm trong ghi chú "Địa chỉ: ...".
	return s.repo.SetInfo(ctx, id, province.Code(prov), kind, truncate(strings.Join(notes, " · "), 500))
}

func (s *authService) Google(ctx context.Context, idToken string) (*GoogleResult, error) {
	g := s.google.Verify(ctx, idToken)
	if g == nil {
		return nil, fail(ErrInvalidInput, "Không xác minh được tài khoản Google, thử lại nhé.")
	}
	u, err := s.repo.FindByGoogle(ctx, g.Sub)
	if errors.Is(err, repository.ErrNotFound) {
		return &GoogleResult{Registered: false, Google: g}, nil // chưa đăng ký: app sang Đăng ký, điền sẵn tên + email
	}
	if err != nil {
		return nil, err
	}
	res, err := s.signIn(u, "")
	if err != nil {
		return nil, err
	}
	return &GoogleResult{AuthResult: res, Registered: true}, nil
}

func (s *authService) signIn(u *model.User, message string) (*AuthResult, error) {
	if u.Locked != model.LockedNone {
		return nil, ErrLocked
	}
	res, err := s.Issue(u)
	if err != nil {
		return nil, err
	}
	res.Message = message
	return res, nil
}

func (s *authService) Issue(u *model.User) (*AuthResult, error) {
	tok, err := token.Generate(s.jwtSecret, u.ID, u.TokenVersion, s.jwtExpiry)
	if err != nil {
		return nil, fmt.Errorf("sign token: %w", err)
	}
	return &AuthResult{User: u, AccessToken: tok, ExpiresIn: int64(s.jwtExpiry.Seconds())}, nil
}

// SwitchRole: chuyển tài khoản giữa CTV và nhà thầu. SĐT đã có tài khoản vai trò kia (31/12/2026: 1 SĐT nhiều vai trò)
// thì vào tài khoản đó; chưa có thì đổi vai trò của chính tài khoản này như trước (hồ sơ CTV / dự án nhà thầu vẫn giữ,
// chuyển lại là thấy). Trả token mới (cùng phiên) kèm người dùng sau khi chuyển.
func (s *authService) SwitchRole(ctx context.Context, u *model.User, in SwitchRoleInput) (*AuthResult, error) {
	if u == nil || (u.Role != model.RoleCTV && u.Role != model.RoleNhaThau) {
		return nil, fail(ErrForbidden, "Chỉ tài khoản cộng tác viên hoặc nhà thầu mới chuyển đổi được.")
	}
	to := strings.TrimSpace(in.Role)
	label := map[string]string{model.RoleCTV: "Cộng tác viên", model.RoleNhaThau: "Nhà thầu"}
	if label[to] == "" {
		return nil, fail(ErrInvalidInput, "Chọn vai trò muốn chuyển: \"ctv\" (Cộng tác viên) hoặc \"nhathau\" (Nhà thầu).")
	}
	if to == u.Role {
		return nil, fail(ErrConflict, "Bạn đang dùng tài khoản %s rồi.", label[to])
	}
	if other, err := s.repo.FindByLoginRole(ctx, u.Username, to); err == nil && other.Locked == model.LockedNone {
		return s.signIn(other, fmt.Sprintf("Đã chuyển sang tài khoản %s.", label[to]))
	} else if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	nu, busy, err := s.repo.SwitchRole(ctx, u.ID, u.Role, to, truncate(in.Company, 200))
	if busy > 0 {
		return nil, fail(ErrConflict, "Bạn còn %d hồ sơ hoặc khoản thưởng / trừ chưa xong (đang soạn, cần sửa, chờ duyệt, chờ thanh toán). "+
			"Xử lý xong hết rồi chuyển sang nhà thầu để không thất lạc tiền.", busy)
	}
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fail(ErrConflict, "Tài khoản vừa thay đổi, đăng nhập lại rồi thử lại nhé.")
	}
	if err != nil {
		return nil, fmt.Errorf("switch role: %w", err)
	}
	log.Printf("tài khoản #%d (%s): chuyển %s -> %s", nu.ID, nu.Username, u.Role, to)
	return s.signIn(nu, fmt.Sprintf("Đã chuyển sang tài khoản %s.", label[to]))
}
