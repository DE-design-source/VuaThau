-- Người kiểm duyệt (phân quyền v0.5, 16/12/2026): tài khoản web duyệt hồ sơ CTV, sửa giá, lập phiếu chi, quản lý CTV.
-- 006, 020, 043 cũng đặt lại ràng buộc này (deploy chạy lại mọi migration) nên đều đã gồm 'kiemduyet'.
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('ctv', 'admin', 'ketoan', 'sale', 'nhathau', 'thamdinh', 'kiemduyet'));

-- Nhật ký thao tác (admin xem theo người, theo ngày)
CREATE INDEX IF NOT EXISTS idx_house_logs_user_at ON house_logs (user_id, at DESC);
