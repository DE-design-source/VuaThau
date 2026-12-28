package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AppUsageEvent: 1 lần app báo mở / rời app (đã kiểm và chuẩn hoá ở service).
type AppUsageEvent struct {
	InstallID  string
	UserID     int64 // 0: không gắn tài khoản (giữ tài khoản cũ của máy)
	Platform   string
	AppVersion string
	OSVersion  string
	PushToken  string // trống: giữ mã cũ
	Opens      int64  // 1 khi mở app, 0 khi rời app
	Seconds    int64
	At         time.Time
	Day        string // YYYY-MM-DD giờ VN
}

// AppPushTarget: máy còn dùng có mã Firebase.
type AppPushTarget struct{ InstallID, Token string }

// AppGoneBatch: máy mới bỏ app chưa báo Lark: tối đa limit máy bỏ sớm nhất, tổng số máy chưa báo
// và mốc gone_at muộn nhất trong số đó (đánh dấu đã báo tới mốc này).
type AppGoneBatch struct {
	List  []AppGoneInstall
	Total int64
	Until time.Time
}

// AppGoneInstall: máy mới bị coi là đã bỏ app, chưa báo Lark.
type AppGoneInstall struct {
	InstallID                   string
	Name, Username, Role        string // tài khoản gắn với máy ("" : chưa đăng nhập)
	Platform, AppVersion        string
	FirstSeen, LastSeen, GoneAt time.Time
	Opens, Seconds              int64
	Reason                      string // push | inactive
}

// AppUsageStats: số liệu báo cáo 1 ngày.
type AppUsageStats struct {
	DownloadsDay, DownloadsTotal int64
	NewInstalls, TotalInstalls   int64
	ActiveDay, Active7, Active30 int64
	SecondsDay                   int64
	Alive, Gone, GoneRecent      int64
	AndroidInstalls              int64
	LoggedInAlive                int64            // máy còn dùng có gắn tài khoản
	ByRole                       map[string]int64 // vai trò -> số máy còn dùng; "" : chưa đăng nhập
	ByPlatform                   map[string]AppPlatformCount
	// AndroidSince: ngày (giờ VN) máy Android đầu tiên báo hoạt động; nil: chưa có. Các bản APK trước đó không báo được
	// (chưa có chức năng, hoặc build nhầm địa chỉ máy chủ), nên tỉ lệ tải rồi mở app chỉ tính lượt tải từ ngày này.
	AndroidSince          *time.Time
	DownloadsSinceAndroid int64
}

// AppPlatformCount: số máy của 1 nền tảng (android, ios, web) trong báo cáo ngày.
type AppPlatformCount struct {
	New, Total, ActiveDay, Active7, Active30, Alive, Gone int64
}

// AppUsageRepository: máy cài app và hoạt động trên app (bảng app_installs, app_usage_days).
type AppUsageRepository interface {
	Record(ctx context.Context, e AppUsageEvent) error
	// PushTargets: tối đa limit máy còn dùng có mã Firebase, install_id sau after (lấy theo lô).
	PushTargets(ctx context.Context, after string, limit int) ([]AppPushTarget, error)
	// MarkGone: coi các máy (còn dùng) là đã bỏ app và xoá mã Firebase; chỉ máy mà mã hiện tại vẫn là mã đã ping.
	MarkGone(ctx context.Context, targets []AppPushTarget, reason string, at time.Time) (int64, error)
	// MarkInactive: máy còn dùng mà lần mở cuối trước before là đã bỏ (lý do inactive).
	MarkInactive(ctx context.Context, before, at time.Time) (int64, error)
	UnreportedGone(ctx context.Context, limit int) (AppGoneBatch, error)
	// MarkReported: đánh dấu đã báo mọi máy bỏ app chưa báo có gone_at <= until.
	MarkReported(ctx context.Context, until time.Time) error
	// Stats: số liệu ngày day (YYYY-MM-DD giờ VN, từ dayStart tới dayEnd); goneSince: mốc tính "mới bỏ".
	Stats(ctx context.Context, day string, dayStart, dayEnd, goneSince time.Time) (AppUsageStats, error)
}

type appUsageRepository struct{ db *pgxpool.Pool }

func NewAppUsageRepository(db *pgxpool.Pool) AppUsageRepository { return &appUsageRepository{db: db} }

func (r *appUsageRepository) Record(ctx context.Context, e AppUsageEvent) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// khoá dòng máy tới hết giao dịch: các lần báo của 1 máy chạy lần lượt (tính đúng số giây được nhận)
		if _, err := tx.Exec(ctx, `INSERT INTO app_installs (install_id, user_id, platform, app_version, os_version, push_token,
				first_seen, last_seen, opens)
			VALUES ($1, NULLIF($2::bigint, 0), $3, $4, $5, NULLIF($6, ''), $7, $7, $8)
			ON CONFLICT (install_id) DO UPDATE SET
				user_id = COALESCE(EXCLUDED.user_id, app_installs.user_id),
				platform = COALESCE(NULLIF(EXCLUDED.platform, ''), app_installs.platform),
				app_version = COALESCE(NULLIF(EXCLUDED.app_version, ''), app_installs.app_version),
				os_version = COALESCE(NULLIF(EXCLUDED.os_version, ''), app_installs.os_version),
				push_token = COALESCE(EXCLUDED.push_token, app_installs.push_token),
				last_seen = GREATEST(app_installs.last_seen, EXCLUDED.last_seen),
				opens = app_installs.opens + EXCLUDED.opens,
				returns = app_installs.returns + (app_installs.gone_at IS NOT NULL)::int,
				gone_at = NULL, gone_reason = NULL, gone_reported = FALSE`,
			e.InstallID, e.UserID, e.Platform, e.AppVersion, e.OSVersion, e.PushToken, e.At, e.Opens); err != nil {
			return err
		}
		// 1 ngày tối đa 86400 giây; tổng của máy chỉ cộng phần ngày nhận thêm
		_, err := tx.Exec(ctx, `WITH old AS (SELECT seconds FROM app_usage_days WHERE install_id = $1 AND day = $2::text::date),
			up AS (INSERT INTO app_usage_days (install_id, day, opens, seconds) VALUES ($1, $2::text::date, $3, LEAST($4::bigint, 86400))
				ON CONFLICT (install_id, day) DO UPDATE SET opens = app_usage_days.opens + EXCLUDED.opens,
					seconds = LEAST(app_usage_days.seconds + EXCLUDED.seconds, 86400)
				RETURNING seconds)
			UPDATE app_installs SET seconds = seconds + (SELECT seconds FROM up) - COALESCE((SELECT seconds FROM old), 0)
			WHERE install_id = $1`, e.InstallID, e.Day, e.Opens, e.Seconds)
		return err
	})
}

func (r *appUsageRepository) PushTargets(ctx context.Context, after string, limit int) ([]AppPushTarget, error) {
	rows, err := r.db.Query(ctx, `SELECT install_id, push_token FROM app_installs
		WHERE gone_at IS NULL AND push_token IS NOT NULL AND push_token <> '' AND install_id > $1 ORDER BY install_id LIMIT $2`,
		after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (AppPushTarget, error) {
		var t AppPushTarget
		return t, row.Scan(&t.InstallID, &t.Token)
	})
}

func (r *appUsageRepository) MarkGone(ctx context.Context, targets []AppPushTarget, reason string, at time.Time) (int64, error) {
	if len(targets) == 0 {
		return 0, nil
	}
	ids := make([]string, len(targets))
	toks := make([]string, len(targets))
	for i, t := range targets {
		ids[i], toks[i] = t.InstallID, t.Token
	}
	// mã đã đổi trong lúc ping (máy gỡ rồi cài lại, mở app): không đánh dấu
	tag, err := r.db.Exec(ctx, `UPDATE app_installs i SET gone_at = $4, gone_reason = $3, gone_reported = FALSE, push_token = NULL
		FROM unnest($1::text[], $2::text[]) AS g(install_id, token)
		WHERE i.install_id = g.install_id AND i.push_token = g.token AND i.gone_at IS NULL`, ids, toks, reason, at)
	return tag.RowsAffected(), err
}

func (r *appUsageRepository) MarkInactive(ctx context.Context, before, at time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, `UPDATE app_installs SET gone_at = $2, gone_reason = 'inactive', gone_reported = FALSE
		WHERE gone_at IS NULL AND last_seen < $1`, before, at)
	return tag.RowsAffected(), err
}

func (r *appUsageRepository) UnreportedGone(ctx context.Context, limit int) (AppGoneBatch, error) {
	var b AppGoneBatch
	var until *time.Time
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*), MAX(gone_at) FROM app_installs WHERE gone_at IS NOT NULL AND NOT gone_reported`).
		Scan(&b.Total, &until); err != nil || b.Total == 0 || until == nil {
		return AppGoneBatch{}, err
	}
	b.Until = *until
	rows, err := r.db.Query(ctx, `SELECT i.install_id, COALESCE(u.name, ''), COALESCE(u.username, ''), COALESCE(u.role, ''),
			i.platform, i.app_version, i.first_seen, i.last_seen, i.gone_at, i.opens, i.seconds, i.gone_reason
		FROM app_installs i LEFT JOIN users u ON u.id = i.user_id
		WHERE i.gone_at IS NOT NULL AND NOT i.gone_reported AND i.gone_at <= $1 ORDER BY i.gone_at, i.install_id LIMIT $2`, b.Until, limit)
	if err != nil {
		return AppGoneBatch{}, err
	}
	b.List, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (AppGoneInstall, error) {
		var g AppGoneInstall
		return g, row.Scan(&g.InstallID, &g.Name, &g.Username, &g.Role, &g.Platform, &g.AppVersion,
			&g.FirstSeen, &g.LastSeen, &g.GoneAt, &g.Opens, &g.Seconds, &g.Reason)
	})
	return b, err
}

func (r *appUsageRepository) MarkReported(ctx context.Context, until time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE app_installs SET gone_reported = TRUE WHERE gone_at IS NOT NULL AND NOT gone_reported AND gone_at <= $1`,
		until)
	return err
}

func (r *appUsageRepository) Stats(ctx context.Context, day string, dayStart, dayEnd, goneSince time.Time) (AppUsageStats, error) {
	s := AppUsageStats{ByRole: map[string]int64{}, ByPlatform: map[string]AppPlatformCount{}}
	err := r.db.QueryRow(ctx, `SELECT
			COALESCE((SELECT count FROM app_download_days WHERE day = $1::text::date), 0)::bigint,
			COALESCE((SELECT SUM(count) FROM app_downloads), 0)::bigint,
			(SELECT COUNT(*) FROM app_installs WHERE first_seen >= $2 AND first_seen < $3),
			(SELECT COUNT(*) FROM app_installs),
			(SELECT COUNT(*) FROM app_usage_days WHERE day = $1::text::date),
			(SELECT COUNT(DISTINCT install_id) FROM app_usage_days WHERE day > $1::text::date - 7 AND day <= $1::text::date),
			(SELECT COUNT(DISTINCT install_id) FROM app_usage_days WHERE day > $1::text::date - 30 AND day <= $1::text::date),
			COALESCE((SELECT SUM(seconds) FROM app_usage_days WHERE day = $1::text::date), 0)::bigint,
			(SELECT COUNT(*) FROM app_installs WHERE gone_at IS NULL),
			(SELECT COUNT(*) FROM app_installs WHERE gone_at IS NOT NULL),
			(SELECT COUNT(*) FROM app_installs WHERE gone_at >= $4),
			(SELECT COUNT(*) FROM app_installs WHERE platform = 'android'),
			(SELECT COUNT(*) FROM app_installs WHERE gone_at IS NULL AND user_id IS NOT NULL)`, day, dayStart, dayEnd, goneSince).Scan(
		&s.DownloadsDay, &s.DownloadsTotal, &s.NewInstalls, &s.TotalInstalls, &s.ActiveDay, &s.Active7, &s.Active30,
		&s.SecondsDay, &s.Alive, &s.Gone, &s.GoneRecent, &s.AndroidInstalls, &s.LoggedInAlive)
	if err != nil {
		return s, err
	}
	rows, err := r.db.Query(ctx, `SELECT COALESCE(u.role, ''), COUNT(*) FROM app_installs i LEFT JOIN users u ON u.id = i.user_id
		WHERE i.gone_at IS NULL GROUP BY 1`)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var role string
		var n int64
		if err := rows.Scan(&role, &n); err != nil {
			return s, err
		}
		s.ByRole[role] = n
	}
	if err := rows.Err(); err != nil {
		return s, err
	}
	rows.Close()
	used := func(from string) string {
		return `COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM app_usage_days d WHERE d.install_id = i.install_id AND d.day ` + from +
			` AND d.day <= $1::text::date))`
	}
	prows, err := r.db.Query(ctx, `SELECT i.platform,
			COUNT(*) FILTER (WHERE i.first_seen >= $2 AND i.first_seen < $3), COUNT(*),
			`+used("= $1::text::date")+`, `+used("> $1::text::date - 7")+`, `+used("> $1::text::date - 30")+`,
			COUNT(*) FILTER (WHERE i.gone_at IS NULL), COUNT(*) FILTER (WHERE i.gone_at IS NOT NULL)
		FROM app_installs i GROUP BY 1`, day, dayStart, dayEnd)
	if err != nil {
		return s, err
	}
	defer prows.Close()
	for prows.Next() {
		var p string
		var c AppPlatformCount
		if err := prows.Scan(&p, &c.New, &c.Total, &c.ActiveDay, &c.Active7, &c.Active30, &c.Alive, &c.Gone); err != nil {
			return s, err
		}
		s.ByPlatform[p] = c
	}
	if err := prows.Err(); err != nil {
		return s, err
	}
	err = r.db.QueryRow(ctx, `SELECT x.d, COALESCE((SELECT SUM(count) FROM app_download_days WHERE day >= x.d), 0)::bigint
		FROM (SELECT (MIN(first_seen) AT TIME ZONE 'Asia/Ho_Chi_Minh')::date AS d FROM app_installs WHERE platform = 'android') x`).
		Scan(&s.AndroidSince, &s.DownloadsSinceAndroid)
	return s, err
}
