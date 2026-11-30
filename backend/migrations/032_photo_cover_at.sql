-- Ảnh đại diện công trình (góp ý 30/11/2026): phân biệt "AI chấm 0" với "chưa chấm".
-- cover_at: lúc AI chấm điểm đại diện; NULL = chưa chấm (ảnh cũ, ảnh Messenger) -> chấm nền khi bật COVER_AI=1.
ALTER TABLE photos ADD COLUMN IF NOT EXISTS cover_at TIMESTAMPTZ;
UPDATE photos SET cover_at = now() WHERE cover_at IS NULL AND cover_score > 0;
CREATE INDEX IF NOT EXISTS idx_photos_no_cover ON photos (house_id) WHERE cover_at IS NULL;
