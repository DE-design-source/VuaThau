-- Thẩm định viên trên app (góp ý 16/12/2026): tài khoản thẩm định viên = tài khoản CTV + quyền thẩm định.
-- Admin / người kiểm duyệt bật quyền này trên trang CTV; app hiện thêm mục Thẩm định.
ALTER TABLE users ADD COLUMN IF NOT EXISTS appraiser BOOLEAN NOT NULL DEFAULT false;

-- Tài khoản thẩm định viên riêng (chỉ web, 15/12) chuyển thành CTV có quyền thẩm định; phiếu đã chấm giữ nguyên
-- (theo user_id). Tăng token_version: đăng nhập lại để nhận vai trò mới. Chạy lại mỗi lần deploy: không còn dòng nào.
UPDATE users SET role = 'ctv', appraiser = true, token_version = token_version + 1, updated_at = NOW()
WHERE role = 'thamdinh';
