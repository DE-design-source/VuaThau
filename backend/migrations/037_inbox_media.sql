-- Ảnh Messenger (khoá file bên UniInbox) đã nhập vào hồ sơ (10/12/2026): mỗi lượt đồng bộ đọc lùi lại 24 giờ để lấy
-- hồ sơ / ảnh tới trễ (ảnh tải lại sau, tin lưu chậm hơn giờ gửi), ảnh đã nhập thì bỏ qua, không tải lại.
CREATE TABLE IF NOT EXISTS inbox_media (
    k        TEXT PRIMARY KEY,
    house_id BIGINT,
    at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
