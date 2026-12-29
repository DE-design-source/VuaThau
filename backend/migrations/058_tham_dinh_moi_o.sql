-- CTV có quyền thẩm định vào app bằng ô nào cũng là thẩm định viên (góp ý 29/12/2026, riêng từng tài khoản).
-- Tắt (mặc định): như 18/12/2026, chỉ phiên ô Thẩm định viên có mục Thẩm định, ghi âm và SĐT nhà thầu. Idempotent.
ALTER TABLE users ADD COLUMN IF NOT EXISTS appraise_always BOOLEAN NOT NULL DEFAULT FALSE;
