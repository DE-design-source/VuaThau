-- Lượt tải app theo ngày (giờ Việt Nam), để lời báo Lark ghi được "hôm nay bao nhiêu lượt"
CREATE TABLE IF NOT EXISTS app_download_days (
    day   DATE PRIMARY KEY,
    count BIGINT NOT NULL DEFAULT 0
);
