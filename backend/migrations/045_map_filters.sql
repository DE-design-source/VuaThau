-- Bộ lọc bản đồ (góp ý sale 12/2026): loại công trình, phường / xã (sau sắp xếp 2025), bộ lọc đã lưu. Idempotent.

-- 1. Loại công trình (model.Kinds): nha_pho | biet_thu | nha_xuong | can_ho | toa_nha | khac; '' = chưa rõ.
--    Không đặt CHECK: danh sách nằm ở model.Kinds, service kiểm khi lưu (đổi danh sách không cần migration).
ALTER TABLE houses ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT '';

-- 2. Phường / xã mới (đúng tên trong internal/province/wards.json của tỉnh đó) và nguồn:
--    '' = chưa tra, 'addr' = khớp chữ trong địa chỉ, 'geo' = tra toạ độ (Vietmap), 'none' = không tìm được.
ALTER TABLE houses ADD COLUMN IF NOT EXISTS ward TEXT NOT NULL DEFAULT '';
ALTER TABLE houses ADD COLUMN IF NOT EXISTS ward_src TEXT NOT NULL DEFAULT '';
-- việc nền tìm hồ sơ chưa tra phường
CREATE INDEX IF NOT EXISTS idx_houses_ward_todo ON houses (id) WHERE ward_src = '';

-- Đổi địa chỉ / toạ độ / vị trí bản đồ / tỉnh (admin sửa, CTV lưu, gửi duyệt, tra vị trí...): tra lại phường.
-- Câu UPDATE tự ghi ward_src (việc nền điền phường) thì giữ nguyên giá trị nó ghi.
CREATE OR REPLACE FUNCTION houses_ward_reset() RETURNS TRIGGER AS $$
BEGIN
    IF NEW.ward_src IS NOT DISTINCT FROM OLD.ward_src AND (
        NEW.address IS DISTINCT FROM OLD.address OR NEW.lat IS DISTINCT FROM OLD.lat OR NEW.lng IS DISTINCT FROM OLD.lng
        OR NEW.map_lat IS DISTINCT FROM OLD.map_lat OR NEW.map_lng IS DISTINCT FROM OLD.map_lng
        OR NEW.province IS DISTINCT FROM OLD.province) THEN
        NEW.ward := '';
        NEW.ward_src := '';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_houses_ward_reset ON houses;
CREATE TRIGGER trg_houses_ward_reset
    BEFORE UPDATE ON houses
    FOR EACH ROW
    EXECUTE FUNCTION houses_ward_reset();

-- 3. Bộ lọc đã lưu (trang Bản đồ...): query là chuỗi tham số URL của trang; shared = admin chia sẻ cho mọi người.
CREATE TABLE IF NOT EXISTS saved_filters (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT REFERENCES users (id) ON DELETE CASCADE,
    page       TEXT        NOT NULL,
    name       TEXT        NOT NULL,
    query      TEXT        NOT NULL,
    shared     BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_saved_filters_user ON saved_filters (user_id, page);
CREATE INDEX IF NOT EXISTS idx_saved_filters_shared ON saved_filters (page) WHERE shared;
