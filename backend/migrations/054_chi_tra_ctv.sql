-- Chi trả CTV (slide Mai 19/12/2026). Idempotent, không đổi dữ liệu cũ.
--
-- is_test: tài khoản thử nghiệm (slide 15), thay cho ghi "(Thử)" vào tên; mặc định ẩn khỏi Thanh toán, Phiếu chi.
-- bank_reminded_at: lần gần nhất nhắc CTV bổ sung tài khoản nhận tiền (slide 2).
ALTER TABLE users ADD COLUMN IF NOT EXISTS is_test BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS bank_reminded_at TIMESTAMPTZ;

-- Thưởng / trừ gắn với 1 hồ sơ (tuỳ chọn, slide 6): bảng tách cách tính tiền hồ sơ hiện khoản này (slide 5).
ALTER TABLE adjustments ADD COLUMN IF NOT EXISTS house_id BIGINT REFERENCES houses (id) ON DELETE SET NULL;

-- Thắc mắc tiền của CTV (slide 4): admin ghi lại, nhãn hiện ở Thanh toán và trang hồ sơ tới khi bấm "Đã xử lý".
CREATE TABLE IF NOT EXISTS complaints (
    id          BIGSERIAL   PRIMARY KEY,
    ctv_id      BIGINT      NOT NULL REFERENCES users (id),
    house_id    BIGINT      REFERENCES houses (id) ON DELETE SET NULL,
    note        TEXT        NOT NULL,
    created_by  BIGINT      REFERENCES users (id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_by BIGINT      REFERENCES users (id),
    resolved_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_complaints_open ON complaints (ctv_id) WHERE resolved_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_complaints_house ON complaints (house_id) WHERE resolved_at IS NULL;
