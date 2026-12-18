-- Máy cài app có thật sự dùng app không (18/12/2026): mỗi máy (mã app tự sinh lúc cài, lưu trên máy) 1 dòng.
-- App báo khi mở / rời app; việc hằng ngày ping Firebase để biết máy đã gỡ app, và coi máy lâu không mở là đã bỏ.
-- Không lưu IP, không lưu User-Agent.
CREATE TABLE IF NOT EXISTS app_installs (
    install_id    TEXT PRIMARY KEY,                                   -- UUID v4 app tự sinh 1 lần
    user_id       BIGINT REFERENCES users(id) ON DELETE SET NULL,     -- tài khoản đăng nhập gần nhất trên máy
    platform      TEXT NOT NULL DEFAULT '',                           -- android | ios | web
    app_version   TEXT NOT NULL DEFAULT '',
    os_version    TEXT NOT NULL DEFAULT '',
    push_token    TEXT,                                               -- mã FCM (trống: chưa có)
    first_seen    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    opens         BIGINT NOT NULL DEFAULT 0,
    seconds       BIGINT NOT NULL DEFAULT 0,                          -- tổng thời gian ở màn hình app
    returns       INT NOT NULL DEFAULT 0,                             -- số lần bị coi là đã bỏ rồi mở lại
    gone_at       TIMESTAMPTZ,                                        -- lúc biết máy đã bỏ app (NULL: còn dùng)
    gone_reason   TEXT CHECK (gone_reason IN ('push', 'inactive')),  -- push: Firebase báo đã gỡ; inactive: lâu không mở
    gone_reported BOOLEAN NOT NULL DEFAULT FALSE                      -- đã báo "Máy bỏ app" vào Lark
);
CREATE INDEX IF NOT EXISTS app_installs_alive_idx ON app_installs (last_seen) WHERE gone_at IS NULL;
CREATE INDEX IF NOT EXISTS app_installs_unreported_idx ON app_installs (gone_at) WHERE gone_at IS NOT NULL AND NOT gone_reported;
CREATE INDEX IF NOT EXISTS app_installs_first_seen_idx ON app_installs (first_seen);
CREATE INDEX IF NOT EXISTS app_installs_user_idx ON app_installs (user_id) WHERE user_id IS NOT NULL;

-- Dùng app theo ngày (giờ Việt Nam): số lần mở và số giây của mỗi máy
CREATE TABLE IF NOT EXISTS app_usage_days (
    install_id TEXT NOT NULL REFERENCES app_installs(install_id) ON DELETE CASCADE,
    day        DATE NOT NULL,
    opens      INT NOT NULL DEFAULT 0,
    seconds    BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (install_id, day)
);
CREATE INDEX IF NOT EXISTS app_usage_days_day_idx ON app_usage_days (day);
