package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// Giả lập tối thiểu cho kiểm quy tắc mật khẩu (các hàm khác của interface không được gọi).
type pwUsers struct {
	repository.UserRepository
	m       map[int64]*model.User
	updated map[int64]string
}

func (r *pwUsers) GetByID(_ context.Context, id int64) (*model.User, error) {
	if u, ok := r.m[id]; ok {
		c := *u
		return &c, nil
	}
	return nil, repository.ErrNotFound
}

func (r *pwUsers) UpdatePassword(_ context.Context, id int64, hash string) error {
	r.updated[id] = hash
	r.m[id].PasswordHash = hash
	return nil
}

type pwAuth struct {
	repository.AuthRepository
	created []*model.User
}

func (a *pwAuth) CreateUser(_ context.Context, u *model.User) error {
	a.created = append(a.created, u)
	return nil
}

type pwLogs struct{ repository.LogRepository }

func (pwLogs) Add(context.Context, int64, string, *int64, *int64, string) error { return nil }

func newPwService(t *testing.T) (*userService, *pwUsers, *pwAuth) {
	t.Helper()
	short, err := hashPassword("abc123") // mật khẩu cũ 6 ký tự, đặt trước khi có quy tắc 8
	if err != nil {
		t.Fatal(err)
	}
	users := &pwUsers{m: map[int64]*model.User{
		1: {ID: 1, Username: "admin", Name: "Admin", Role: model.RoleAdmin, PasswordHash: short},
		2: {ID: 2, Username: "ketoan", Name: "Kế toán", Role: model.RoleKetoan, PasswordHash: short},
		3: {ID: 3, Username: "0901234567", Name: "CTV", Role: model.RoleCTV, PasswordHash: short},
	}, updated: map[int64]string{}}
	auth := &pwAuth{}
	return &userService{repo: users, auth: auth, logs: pwLogs{}}, users, auth
}

func isInvalid(err error) bool { return errors.Is(err, ErrInvalidInput) }

func TestMinPassword(t *testing.T) {
	for role, want := range map[string]int{
		model.RoleAdmin: 8, model.RoleKetoan: 8, model.RoleSale: 8, model.RoleCTV: 6, model.RoleNhaThau: 6,
	} {
		if got := MinPassword(role); got != want {
			t.Errorf("MinPassword(%s) = %d, muốn %d", role, got, want)
		}
	}
	if !validNewPassword(model.RoleAdmin, "mậtkhẩu8") { // 8 ký tự có dấu (nhiều hơn 8 byte)
		t.Error("8 ký tự có dấu phải hợp lệ")
	}
	if validNewPassword(model.RoleAdmin, strings.Repeat("a", 73)) {
		t.Error("quá 72 byte phải bị từ chối")
	}
}

func TestAddStaffPasswordRule(t *testing.T) {
	s, _, auth := newPwService(t)
	ctx, by := context.Background(), &model.User{ID: 1, Role: model.RoleAdmin}
	if _, _, err := s.AddStaff(ctx, by, AddStaffInput{Login: "ketoan2", Name: "KT", Role: model.RoleKetoan, Password: "1234567"}); !isInvalid(err) {
		t.Fatalf("7 ký tự: muốn ErrInvalidInput, được %v", err)
	}
	if _, _, err := s.AddStaff(ctx, by, AddStaffInput{Login: "ketoan2", Name: "KT", Role: model.RoleKetoan, Password: "12345678"}); err != nil {
		t.Fatalf("8 ký tự: %v", err)
	}
	if len(auth.created) != 1 {
		t.Fatalf("muốn tạo 1 tài khoản, được %d", len(auth.created))
	}
}

func TestResetPasswordRule(t *testing.T) {
	s, users, _ := newPwService(t)
	ctx, by := context.Background(), &model.User{ID: 1, Role: model.RoleAdmin}
	if _, err := s.ResetPassword(ctx, by, 2, "1234567"); !isInvalid(err) {
		t.Fatalf("nhân viên 7 ký tự: muốn ErrInvalidInput, được %v", err)
	}
	if _, err := s.ResetPassword(ctx, by, 2, "12345678"); err != nil {
		t.Fatalf("nhân viên 8 ký tự: %v", err)
	}
	if _, err := s.ResetPassword(ctx, by, 3, "123456"); err != nil { // CTV giữ quy tắc app cũ
		t.Fatalf("CTV 6 ký tự: %v", err)
	}
	if len(users.updated) != 2 {
		t.Fatalf("muốn đổi 2 mật khẩu, được %d", len(users.updated))
	}
}

func TestChangePasswordRule(t *testing.T) {
	s, users, _ := newPwService(t)
	ctx := context.Background()
	u := *users.m[1]
	if _, err := s.ChangePassword(ctx, &u, "abc123", "1234567"); !isInvalid(err) {
		t.Fatalf("mới 7 ký tự: muốn ErrInvalidInput, được %v", err)
	}
	if _, err := s.ChangePassword(ctx, &u, "sai-mat-khau", "12345678"); !isInvalid(err) {
		t.Fatalf("sai mật khẩu cũ: muốn ErrInvalidInput, được %v", err)
	}
	// Mật khẩu hiện tại 6 ký tự (cũ) vẫn dùng được để đổi sang mật khẩu mới đủ 8.
	if _, err := s.ChangePassword(ctx, &u, "abc123", "12345678"); err != nil {
		t.Fatalf("đổi sang 8 ký tự: %v", err)
	}
}

// Đăng nhập không kiểm độ dài: tài khoản cũ có mật khẩu 6 ký tự vẫn vào được.
func TestShortLegacyPasswordStillChecks(t *testing.T) {
	h, err := hashPassword("abc123")
	if err != nil {
		t.Fatal(err)
	}
	if !checkPassword(h, "abc123") {
		t.Fatal("mật khẩu 6 ký tự đã đặt trước đây phải còn khớp")
	}
}

type pwLoginRepo struct {
	repository.AuthRepository
	u *model.User
}

func (r pwLoginRepo) FindByLogin(_ context.Context, login string) (*model.User, error) {
	if login == r.u.Username {
		return r.u, nil
	}
	return nil, repository.ErrNotFound
}

// Quy tắc 8 ký tự chỉ áp cho mật khẩu mới: nhân viên cũ mật khẩu 6 ký tự vẫn đăng nhập được.
func TestLoginWithShortLegacyPassword(t *testing.T) {
	h, err := hashPassword("abc123")
	if err != nil {
		t.Fatal(err)
	}
	u := &model.User{ID: 9, Username: "ketoan", Name: "KT", Role: model.RoleKetoan, PasswordHash: h}
	s := NewAuthService(pwLoginRepo{u: u}, nil, "test-secret-0123456789abcdef0123456789", time.Hour)
	res, err := s.Login(context.Background(), LoginInput{Login: "ketoan", Password: "abc123"})
	if err != nil || res == nil {
		t.Fatalf("đăng nhập bằng mật khẩu cũ 6 ký tự: %v", err)
	}
}
