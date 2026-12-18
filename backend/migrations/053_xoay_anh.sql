-- Admin xoay ảnh hồ sơ chụp ngang / ngược (góp ý 18/12/2026). File ảnh gốc giữ nguyên (sha256, dhash, vùng che SĐT
-- tính trên ảnh chưa xoay); máy chủ xoay lúc trả ảnh. Góc theo chiều kim đồng hồ: 0, 90, 180, 270.
ALTER TABLE photos ADD COLUMN IF NOT EXISTS rotate SMALLINT NOT NULL DEFAULT 0;
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'photos_rotate_check') THEN
        ALTER TABLE photos ADD CONSTRAINT photos_rotate_check CHECK (rotate IN (0, 90, 180, 270));
    END IF;
END $$;
