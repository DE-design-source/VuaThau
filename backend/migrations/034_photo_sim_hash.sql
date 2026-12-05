-- Không cho nộp 2 ảnh quá giống nhau trong cùng hồ sơ (HS-01234: 2 ảnh cùng khung hình cách nhau vài giây).
-- sim_hash: dHash bỏ phần chữ app in lên ảnh (imaging.SimHash); '' = ảnh cũ / chưa băm -> không so.
ALTER TABLE photos ADD COLUMN IF NOT EXISTS sim_hash TEXT NOT NULL DEFAULT '';
