package repository

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"vuathau/backend/internal/model"
)

var spacesRE = regexp.MustCompile(`[\s.\-]`)

type AuthRepository interface {
	CreateUser(ctx context.Context, u *model.User) error
	// FindByLogin: theo tên đăng nhập (SĐT của CTV, SĐT hoặc tên của nhân viên). 1 SĐT có thể có cả tài khoản CTV lẫn
	// nhà thầu (31/12/2026): trả nhân viên trước, rồi CTV, rồi nhà thầu. Việc theo vai trò dùng FindByLoginRole.
	FindByLogin(ctx context.Context, login string) (*model.User, error)
	// FindByLoginRole: tài khoản của SĐT ở đúng vai trò (ctv / nhathau).
	FindByLoginRole(ctx context.Context, login, role string) (*model.User, error)
	FindByGoogle(ctx context.Context, sub string) (*model.User, error)
	// PhoneDeleted: SĐT này từng có tài khoản vai trò role tự xoá (đồng bộ Lark không tự tạo lại). Dấu cũ (trước
	// 31/12/2026, không ghi vai trò) tính cho mọi vai trò.
	PhoneDeleted(ctx context.Context, phone, role string) (bool, error)
	// DeletedSince: SĐT hoặc mã khách Messenger nào trong keys có tài khoản vai trò role tự xoá từ lúc at trở đi
	DeletedSince(ctx context.Context, at time.Time, role string, keys ...string) (bool, error)
	// ForgetDeletedPhone: chủ số tự đăng ký lại vai trò role trong app: bỏ dấu đã xoá để tạo được tài khoản mới
	ForgetDeletedPhone(ctx context.Context, phone, role string) error
	LinkGoogle(ctx context.Context, id int64, sub, email string) error
	// SetInfo: khu vực / loại / ghi chú của CTV mới đăng ký (tổ đội: loại "Tổ đội", công ty + hạng mục ở ghi chú)
	SetInfo(ctx context.Context, id int64, region, kind, note string) error
	// SwitchRole: đổi vai trò tài khoản app from -> to (CTV <-> nhà thầu, cùng SĐT, cùng tài khoản). busy > 0: chưa đổi,
	// xem chú thích ở hàm. ErrNotFound: tài khoản không còn đúng vai trò from hoặc đang khoá.
	SwitchRole(ctx context.Context, id int64, from, to, company string) (u *model.User, busy int, err error)
}

type authRepository struct {
	db *pgxpool.Pool
}

func NewAuthRepository(db *pgxpool.Pool) AuthRepository {
	return &authRepository{db: db}
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (r *authRepository) CreateUser(ctx context.Context, u *model.User) error {
	if u.Role == "" {
		u.Role = model.RoleCTV
	}
	const q = `
		INSERT INTO users (username, email, password_hash, name, role, bank, google_sub)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, locked, token_version, created_at, updated_at`

	err := r.db.QueryRow(ctx, q, u.Username, nullIfEmpty(u.Email), u.PasswordHash, u.Name, u.Role, u.Bank,
		nullIfEmpty(u.GoogleSub)).Scan(&u.ID, &u.Locked, &u.TokenVersion, &u.CreatedAt, &u.UpdatedAt)
	if pgErrCode(err) == pgUniqueViolation {
		return ErrDuplicate
	}
	return err
}

func (r *authRepository) FindByLogin(ctx context.Context, login string) (*model.User, error) {
	return scanUser(r.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE username = $1
		ORDER BY CASE role WHEN 'ctv' THEN 2 WHEN 'nhathau' THEN 3 ELSE 1 END LIMIT 1`, login))
}

func (r *authRepository) FindByLoginRole(ctx context.Context, login, role string) (*model.User, error) {
	return scanUser(r.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE username = $1 AND role = $2`, login, role))
}

// deletedKeys: dấu đã xoá của khoá k: sha256("<vai trò>:k") (từ 31/12/2026) hoặc sha256(k) (dấu cũ, mọi vai trò).
const deletedKeys = `SELECT encode(sha256(convert_to(x, 'UTF8')), 'hex') FROM unnest($1::text[]) k,
	unnest(ARRAY[k, $2::text || ':' || k]) x WHERE k <> ''`

func (r *authRepository) PhoneDeleted(ctx context.Context, phone, role string) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM deleted_phones WHERE phone_hash IN (`+deletedKeys+`))`,
		[]string{phone}, role).Scan(&ok)
	return ok, err
}

func (r *authRepository) DeletedSince(ctx context.Context, at time.Time, role string, keys ...string) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM deleted_phones WHERE deleted_at >= $3
		AND phone_hash IN (`+deletedKeys+`))`, keys, role, at).Scan(&ok)
	return ok, err
}

func (r *authRepository) ForgetDeletedPhone(ctx context.Context, phone, role string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM deleted_phones WHERE phone_hash IN (`+deletedKeys+`)`, []string{phone}, role)
	return err
}

func (r *authRepository) FindByGoogle(ctx context.Context, sub string) (*model.User, error) {
	return scanUser(r.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE google_sub = $1`, sub))
}

// RehashPassword: nâng hash mật khẩu cũ (scrypt) lên bcrypt sau khi đăng nhập đúng; không đổi token_version.
func (r *authRepository) RehashPassword(ctx context.Context, id int64, hash string) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, id, hash)
	return err
}

func (r *authRepository) LinkGoogle(ctx context.Context, id int64, sub, email string) error {
	tag, err := r.db.Exec(ctx, `UPDATE users SET google_sub = $2, email = $3 WHERE id = $1`, id, sub, nullIfEmpty(email))
	if pgErrCode(err) == pgUniqueViolation {
		return ErrDuplicate
	}
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (r *authRepository) SetInfo(ctx context.Context, id int64, region, kind, note string) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET region = $2, kind = $3, note = $4 WHERE id = $1`, id, region, kind, note)
	return err
}

// SwitchRole: đổi vai trò tài khoản giữa CTV và nhà thầu trong 1 giao dịch (khoá dòng user). Hồ sơ, tiền, dự án vẫn gắn
// với id tài khoản nên chuyển qua lại không mất gì; chỉ là màn hình / quyền theo vai trò mới.
// Sang nhà thầu: danh sách CTV, thu nhập, thanh toán chỉ lấy role = 'ctv', nên CTV còn hồ sơ dở (đang soạn có ảnh, trả lại,
// chờ duyệt, chờ thanh toán) hoặc thưởng / trừ chưa vào phiếu chi thì không đổi: trả số đó ở busy để báo.
// Chưa có hồ sơ công ty thì tạo (đã xác minh, như nhà thầu tự đăng ký trong app từ 08/12/2026); có rồi giữ nguyên,
// chỉ điền tên công ty nếu đang trống.
func (r *authRepository) SwitchRole(ctx context.Context, id int64, from, to, company string) (*model.User, int, error) {
	var u *model.User
	busy := 0
	err := inTx(ctx, r.db.Begin, func(tx pgx.Tx) error {
		var role string
		var locked int
		err := tx.QueryRow(ctx, `SELECT role, locked FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&role, &locked)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (role != from || locked != model.LockedNone)) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if to == model.RoleNhaThau {
			err := tx.QueryRow(ctx, `SELECT
				(SELECT COUNT(*) FROM houses h WHERE h.ctv_id = $1 AND (h.status IN ('tra_lai', 'cho_duyet', 'da_duyet')
					OR (h.status = 'nhap' AND EXISTS (SELECT 1 FROM photos p WHERE p.house_id = h.id))))
				+ (SELECT COUNT(*) FROM adjustments a WHERE a.ctv_id = $1 AND a.batch_id IS NULL)`, id).Scan(&busy)
			if err != nil || busy > 0 {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO nt_profiles (user_id, company, verified) VALUES ($1, $2, TRUE)
				ON CONFLICT (user_id) DO UPDATE SET updated_at = NOW(),
					company = CASE WHEN nt_profiles.company = '' THEN EXCLUDED.company ELSE nt_profiles.company END`,
				id, company); err != nil {
				return err
			}
		}
		// tăng token_version: máy khác đang mở giao diện vai trò cũ phải đăng nhập lại (máy này nhận token mới)
		u, err = scanUser(tx.QueryRow(ctx, `UPDATE users SET role = $2, token_version = token_version + 1, updated_at = NOW() WHERE id = $1 RETURNING `+userCols, id, to))
		return err
	})
	if err != nil || busy > 0 {
		return nil, busy, err
	}
	return u, 0, nil
}
