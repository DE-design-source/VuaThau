-- Số lượt tải app Android ở trang /tai-app: mỗi file APK (mỗi phiên bản) 1 dòng, trang hiện tổng các dòng.
CREATE TABLE IF NOT EXISTS app_downloads (
    file       TEXT PRIMARY KEY,               -- tên file APK, vd buildmap-1.0.11-12.apk
    count      BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
