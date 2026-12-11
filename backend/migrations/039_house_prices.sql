-- Bảng giá của hồ sơ lúc gửi duyệt (audit 11/12/2026): trang Cấu hình hứa "hồ sơ đã gửi giữ giá cũ", nhưng đổi loại
-- chụp / xoá / thêm ảnh, video lại tính tiền theo giá hiện tại. Lưu {price_min, price_more, min_photos, price_out,
-- video_bonus} lúc gửi duyệt (app và Messenger) để tính lại theo đúng giá đó. NULL: hồ sơ gửi trước bản sửa, tính
-- theo giá hiện tại như cũ.
ALTER TABLE houses ADD COLUMN IF NOT EXISTS prices JSONB;
