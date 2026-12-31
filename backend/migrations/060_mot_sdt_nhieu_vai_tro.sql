-- 1 SĐT nhiều vai trò (31/12/2026): cùng 1 SĐT có thể có 1 tài khoản CTV và 1 tài khoản nhà thầu riêng (tiền, hồ sơ,
-- dự án không lẫn). Khoá trùng đổi từ tên đăng nhập sang tên đăng nhập + nhóm vai trò; nhân viên web (admin, kế toán,
-- sale, kiểm duyệt, thẩm định) vẫn 1 tài khoản / tên đăng nhập. Dữ liệu cũ không đổi (đang duy nhất theo tên đăng nhập).
-- Chạy lại không đổi gì thêm.
CREATE UNIQUE INDEX IF NOT EXISTS users_username_role_key
    ON users (username, (CASE WHEN role IN ('ctv', 'nhathau') THEN role ELSE 'staff' END));

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_username_key;
