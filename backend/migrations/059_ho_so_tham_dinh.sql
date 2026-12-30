-- Hồ sơ thẩm định viên tự chụp (30/12/2026): thẩm định viên tới công trình CTV đã chụp, chụp ảnh (hoặc chọn ảnh có sẵn) và nộp.
-- Nộp là ghi nhận (Đã duyệt), không tính tiền CTV, không chạy AI; gắn với hồ sơ CTV gần nhất cùng công trình (nếu có).
ALTER TABLE houses ADD COLUMN IF NOT EXISTS by_appraiser BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE houses ADD COLUMN IF NOT EXISTS appraised_house BIGINT REFERENCES houses(id) ON DELETE SET NULL;
