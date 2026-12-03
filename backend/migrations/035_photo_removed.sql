-- Ảnh admin xoá khỏi hồ sơ vì không đạt tiêu chuẩn (03/12/2026). Dòng ảnh bị xoá khỏi bảng photos (không còn ở đâu:
-- hồ sơ, bản đồ, ảnh đại diện, nhật ký, tính tiền), còn file ảnh vẫn giữ trên đĩa theo sha256 để khôi phục bằng tay khi cần.
-- Bảng này ghi ai xoá, lúc nào, lý do, và chặn nộp lại đúng ảnh đó (CTV gửi lại / đồng bộ Messenger kéo lại).
CREATE TABLE IF NOT EXISTS photo_removed (
    id         BIGSERIAL PRIMARY KEY,
    house_id   BIGINT NOT NULL,
    photo_id   BIGINT NOT NULL,
    sha256     TEXT NOT NULL,
    reason     TEXT NOT NULL DEFAULT '',
    removed_by BIGINT,
    removed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_photo_removed_sha ON photo_removed (sha256);
CREATE INDEX IF NOT EXISTS idx_photo_removed_house ON photo_removed (house_id);
