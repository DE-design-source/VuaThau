-- Admin thêm ảnh tự do (góp ý 23/12/2026): cùng một file ảnh (sha256) được nằm ở nhiều hồ sơ, mỗi hồ sơ 1 lần.
-- CTV, Messenger vẫn bị chặn ở máy chủ (HouseOfSHA). Chỉ đổi ràng buộc, không sửa dữ liệu; chạy lại không lỗi.
ALTER TABLE photos DROP CONSTRAINT IF EXISTS photos_sha256_key;
CREATE UNIQUE INDEX IF NOT EXISTS photos_house_sha256_key ON photos (house_id, sha256);
CREATE INDEX IF NOT EXISTS idx_photos_sha256 ON photos (sha256);
