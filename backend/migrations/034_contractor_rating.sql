-- Độ phối hợp của nhà thầu (góp ý slide Mai 03/12/2026): lấy từ cột "Độ nhiệt tình" (1..4 sao) của form Lark
-- "Form Đăng ký nhà thầu - Vua Thầu". 0: chưa chấm. Trang Nhà thầu lọc theo số sao và xếp 4 sao lên trước.
ALTER TABLE contractors ADD COLUMN IF NOT EXISTS rating SMALLINT NOT NULL DEFAULT 0;
