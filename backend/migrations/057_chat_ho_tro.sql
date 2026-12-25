-- Chat hỗ trợ trong app (thiết kế "Chat hỗ trợ CTV", Kiểu 1, 25/12/2026). Idempotent, không đổi dữ liệu cũ.
--
-- Mỗi câu hỏi là 1 cuộc chat theo chủ đề: chủ đề tiền thì kế toán trả lời, còn lại admin; admin thấy hết.
-- AI trả lời trước tới khi nhân viên vào chat. Giờ làm việc lưu ở bảng settings (support_open_min...).
CREATE TABLE IF NOT EXISTS support_threads (
    id            BIGSERIAL   PRIMARY KEY,
    user_id       BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    topic         TEXT        NOT NULL,
    house_id      BIGINT      REFERENCES houses (id) ON DELETE SET NULL,
    title         TEXT        NOT NULL DEFAULT '',
    status        TEXT        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    rating        SMALLINT    CHECK (rating BETWEEN 1 AND 3),
    rating_note   TEXT        NOT NULL DEFAULT '',
    staff_id      BIGINT      REFERENCES users (id) ON DELETE SET NULL, -- nhân viên trả lời gần nhất
    closed_by     BIGINT      REFERENCES users (id) ON DELETE SET NULL,
    closed_at     TIMESTAMPTZ,
    user_read_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    staff_read_at TIMESTAMPTZ NOT NULL DEFAULT 'epoch',
    last_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_support_threads_user ON support_threads (user_id, last_at DESC);
CREATE INDEX IF NOT EXISTS idx_support_threads_last ON support_threads (last_at DESC);

-- sender: user (người hỏi), staff (admin / kế toán), ai (trợ lý), system (câu báo ngoài giờ, đóng câu hỏi)
CREATE TABLE IF NOT EXISTS support_messages (
    id         BIGSERIAL   PRIMARY KEY,
    thread_id  BIGINT      NOT NULL REFERENCES support_threads (id) ON DELETE CASCADE,
    sender     TEXT        NOT NULL CHECK (sender IN ('user', 'staff', 'ai', 'system')),
    sender_id  BIGINT      REFERENCES users (id) ON DELETE SET NULL,
    body       TEXT        NOT NULL DEFAULT '',
    photo      CHAR(64),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_support_messages_thread ON support_messages (thread_id, id);
