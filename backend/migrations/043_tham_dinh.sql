-- Thẩm định viên (15/12/2026): tài khoản web, xem công trình và chấm điểm thẩm định từng bộ ảnh.
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('ctv', 'admin', 'ketoan', 'sale', 'nhathau', 'thamdinh', 'kiemduyet'));

-- Phiếu thẩm định: mỗi thẩm định viên 1 phiếu / hồ sơ. scores: {"ve_sinh": 3, ...} (key theo model.AppraisalCriteria, 1-4 sao).
CREATE TABLE IF NOT EXISTS house_appraisals (
    house_id   BIGINT NOT NULL REFERENCES houses(id) ON DELETE CASCADE,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    scores     JSONB NOT NULL DEFAULT '{}',
    note       TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (house_id, user_id)
);
