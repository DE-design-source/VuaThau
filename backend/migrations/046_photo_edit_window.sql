-- Sửa ảnh sau khi gửi (góp ý 15/12/2026): CTV bấm Gửi duyệt xong còn 1 tiếng để thêm / xoá ảnh, video. Idempotent.

-- Lúc CTV gửi duyệt gần nhất từ app (mỗi lần gửi / gửi lại đều ghi), khác submitted_at (giữ lần gửi đầu tiên).
-- NULL = không có cửa sổ sửa: hồ sơ cũ, hồ sơ Messenger, hồ sơ tách, hay admin đã xử lý (trigger dưới xoá).
ALTER TABLE houses ADD COLUMN IF NOT EXISTS sent_at TIMESTAMPTZ;

-- Hồ sơ rời trạng thái chờ duyệt (duyệt, trả lại, từ chối...) theo bất kỳ đường nào: hết cửa sổ sửa ngay,
-- admin hoàn tác về chờ duyệt cũng không mở lại.
CREATE OR REPLACE FUNCTION houses_sent_reset() RETURNS TRIGGER AS $$
BEGIN
    IF OLD.status = 'cho_duyet' AND NEW.status <> 'cho_duyet' THEN
        NEW.sent_at := NULL;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_houses_sent_reset ON houses;
CREATE TRIGGER trg_houses_sent_reset BEFORE UPDATE OF status ON houses
    FOR EACH ROW EXECUTE FUNCTION houses_sent_reset();
