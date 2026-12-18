package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"vuathau/backend/internal/integration/fcm"
	"vuathau/backend/internal/integration/lark"
	"vuathau/backend/internal/pkg/safe"
	"vuathau/backend/internal/repository"
)

// Máy cài app có thật sự dùng app không (18/12/2026): app báo mở / rời app (POST /public/app-usage); mỗi ngày,
// tới giờ báo cáo: ping Firebase để biết máy đã gỡ app, coi máy lâu không mở là đã bỏ, rồi báo vào nhóm Lark
// thẻ "Máy bỏ app" và thẻ "Báo cáo dùng app" của ngày hôm qua.

// AppPusher: gửi tin ngầm tới 1 máy (fcm.Client). Máy đã gỡ app: lỗi bọc fcm.ErrUnregistered.
type AppPusher interface {
	Ping(ctx context.Context, token string) error
}

// AppUsageOptions: APP_GONE_DAYS, APP_REPORT_HOUR.
type AppUsageOptions struct {
	GoneDays   int // không mở app quá số ngày này: coi là đã bỏ
	ReportHour int // giờ VN chạy việc hằng ngày
	PushBatch  int // số máy lấy ra ping mỗi lô (0: 500)
}

const (
	usageScanKey     = "app_usage_scan"   // sync_state: ngày (YYYY-MM-DD) đã ping Firebase + đánh dấu máy bỏ app
	usageReportKey   = "app_usage_report" // sync_state: ngày đã gửi thẻ báo cáo
	usageMaxFails    = 4                  // gửi Lark lỗi: thử lại ở các lượt kiểm sau trong ngày, tối đa ngần này lần
	usageCheckEvery  = 10 * time.Minute
	usagePingWorkers = 5
	// usageSuspectAll: từ ngần này máy ping có kết quả (bỏ máy lỗi tạm) trở lên mà máy nào cũng báo đã gỡ:
	// nghi lỗi cấu hình Firebase, không đánh dấu
	usageSuspectAll = 10
)

// AppUsageService: ghi hoạt động trên app và việc báo cáo hằng ngày.
type AppUsageService struct {
	repo  repository.AppUsageRepository
	state repository.SyncRepository
	hook  *lark.Webhook // nil: không báo Lark
	push  AppPusher     // nil: không dùng Firebase
	opt   AppUsageOptions
	now   func() time.Time

	mu      sync.Mutex // RunOnce chạy lần lượt
	failDay string
	fails   int
	doneDay string
	wg      sync.WaitGroup
}

func NewAppUsageService(repo repository.AppUsageRepository, state repository.SyncRepository, hook *lark.Webhook, push AppPusher,
	opt AppUsageOptions) *AppUsageService {
	if opt.GoneDays <= 0 {
		opt.GoneDays = 14
	}
	if opt.ReportHour < 0 || opt.ReportHour > 23 {
		opt.ReportHour = 8
	}
	if opt.PushBatch <= 0 {
		opt.PushBatch = 500
	}
	return &AppUsageService{repo: repo, state: state, hook: hook, push: push, opt: opt, now: time.Now}
}

// WithClock: đồng hồ khác (test).
func (s *AppUsageService) WithClock(now func() time.Time) *AppUsageService {
	s.now = now
	return s
}

// AppUsageReport: 1 lần app báo hoạt động.
type AppUsageReport struct {
	InstallID, Event                           string
	Seconds                                    float64
	Platform, AppVersion, OSVersion, PushToken string
	UserID                                     int64 // 0: không gắn tài khoản
}

var installIDRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

var usagePlatforms = map[string]bool{"android": true, "ios": true, "web": true}

// Report ghi 1 lần mở / rời app.
func (s *AppUsageService) Report(ctx context.Context, in AppUsageReport) error {
	if !installIDRE.MatchString(in.InstallID) {
		return fail(ErrInvalidInput, "Mã máy không hợp lệ.")
	}
	var opens, secs int64
	switch in.Event {
	case "open":
		opens = 1
	case "close":
		secs = int64(min(max(in.Seconds, 0), 86400))
	default:
		return fail(ErrInvalidInput, "Sự kiện không hợp lệ (open hoặc close).")
	}
	platform := strings.ToLower(strings.TrimSpace(in.Platform))
	if !usagePlatforms[platform] {
		platform = ""
	}
	push := strings.TrimSpace(in.PushToken)
	if len(push) > 4096 || strings.ContainsAny(push, " \t\r\n") {
		push = ""
	}
	now := s.now().In(VN)
	return s.repo.Record(ctx, repository.AppUsageEvent{InstallID: in.InstallID, UserID: max(in.UserID, 0), Platform: platform,
		AppVersion: versionText(in.AppVersion, 20), OSVersion: versionText(in.OSVersion, 30), PushToken: push,
		Opens: opens, Seconds: secs, At: now, Day: now.Format(time.DateOnly)})
}

// versionText: số phiên bản do app gửi (hiện trong thẻ Lark): chỉ giữ chữ, số và vài dấu, không chèn được markdown.
func versionText(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', strings.ContainsRune(" .+-()", r):
			return r
		}
		return -1
	}, s)
	return truncate(s, n)
}

// Start chạy việc hằng ngày ở nền tới khi ctx huỷ: mỗi 10 phút kiểm 1 lần.
func (s *AppUsageService) Start(ctx context.Context) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		t := time.NewTicker(usageCheckEvery)
		defer t.Stop()
		for {
			safe.Run("báo cáo dùng app", func() {
				if err := s.RunOnce(ctx, s.now()); err != nil && ctx.Err() == nil {
					log.Printf("báo cáo dùng app: %v", err)
				}
			})
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// Wait chờ việc hằng ngày dừng hẳn (lúc tắt máy chủ, sau khi huỷ ctx của Start).
func (s *AppUsageService) Wait() { s.wg.Wait() }

// RunOnce: tới giờ báo cáo (giờ VN của now) mà hôm nay chưa chạy xong thì chạy. Đã xong / chưa tới giờ: không làm gì.
func (s *AppUsageService) RunOnce(ctx context.Context, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now = now.In(VN)
	today := now.Format(time.DateOnly)
	if now.Hour() < s.opt.ReportHour || s.doneDay == today || (s.failDay == today && s.fails >= usageMaxFails) {
		return nil
	}
	err := s.daily(ctx, now, today)
	if err != nil {
		if s.failDay != today {
			s.failDay, s.fails = today, 0
		}
		s.fails++
		return err
	}
	s.doneDay = today
	return nil
}

func (s *AppUsageService) daily(ctx context.Context, now time.Time, today string) error {
	done, _, err := s.state.Get(ctx, usageScanKey)
	if err != nil {
		return err
	}
	if done != today {
		if err := s.scan(ctx, now); err != nil {
			return err
		}
		if err := s.state.Set(ctx, usageScanKey, today); err != nil {
			return err
		}
	}
	if s.hook == nil {
		return nil
	}
	var errs []error
	if err := s.reportGone(ctx); err != nil {
		errs = append(errs, fmt.Errorf("thẻ máy bỏ app: %w", err))
	}
	if sent, _, err := s.state.Get(ctx, usageReportKey); err != nil {
		errs = append(errs, err)
	} else if sent != today {
		if err := s.sendReport(ctx, now); err != nil {
			errs = append(errs, fmt.Errorf("thẻ báo cáo: %w", err))
		} else if err := s.state.Set(ctx, usageReportKey, today); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// scan: máy đã gỡ app (Firebase báo), rồi máy lâu không mở app.
func (s *AppUsageService) scan(ctx context.Context, now time.Time) error {
	if s.push != nil {
		// ping theo lô; đánh dấu sau khi ping hết (lô sau lấy tiếp từ install_id cuối của lô trước)
		var gone []repository.AppPushTarget
		var total, failed int
		for after := ""; ; {
			targets, err := s.repo.PushTargets(ctx, after, s.opt.PushBatch)
			if err != nil {
				return err
			}
			g, f := s.pingAll(ctx, targets)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			gone, total, failed = append(gone, g...), total+len(targets), failed+f
			if len(targets) < s.opt.PushBatch {
				break
			}
			after = targets[len(targets)-1].InstallID
		}
		switch ok := total - failed; {
		case ok >= usageSuspectAll && len(gone) == ok:
			log.Printf("báo cáo dùng app: cả %d máy ping được đều báo đã gỡ app, nghi sai cấu hình Firebase: bỏ qua", len(gone))
		default:
			if _, err := s.repo.MarkGone(ctx, gone, "push", now); err != nil {
				return err
			}
		}
		if failed > 0 {
			log.Printf("báo cáo dùng app: %d máy ping Firebase không được (thử lại ngày mai)", failed)
		}
	}
	_, err := s.repo.MarkInactive(ctx, now.AddDate(0, 0, -s.opt.GoneDays), now)
	return err
}

// pingAll ping song song tối đa usagePingWorkers máy; trả các máy đã gỡ app (kèm mã đã ping) và số máy ping lỗi khác.
func (s *AppUsageService) pingAll(ctx context.Context, targets []repository.AppPushTarget) (gone []repository.AppPushTarget, failed int) {
	var mu sync.Mutex
	jobs := make(chan repository.AppPushTarget)
	var wg sync.WaitGroup
	for range min(usagePingWorkers, len(targets)) {
		wg.Go(func() {
			for t := range jobs {
				pctx, cancel := context.WithTimeout(ctx, 20*time.Second)
				err := s.push.Ping(pctx, t.Token)
				cancel()
				mu.Lock()
				switch {
				case errors.Is(err, fcm.ErrUnregistered):
					gone = append(gone, t)
				case err != nil:
					failed++
				}
				mu.Unlock()
			}
		})
	}
	for _, t := range targets {
		if ctx.Err() != nil {
			break
		}
		jobs <- t
	}
	close(jobs)
	wg.Wait()
	return gone, failed
}

// reportGone: thẻ "Máy bỏ app" cho các máy mới bỏ chưa báo. Gửi được mới đánh dấu đã báo.
func (s *AppUsageService) reportGone(ctx context.Context) error {
	b, err := s.repo.UnreportedGone(ctx, usageGoneTop)
	if err != nil || b.Total == 0 {
		return err
	}
	title, fields := goneCard(b.List, b.Total, s.opt.GoneDays)
	if err := s.send(ctx, title, fields); err != nil {
		return err
	}
	return s.repo.MarkReported(ctx, b.Until)
}

// sendReport: thẻ báo cáo của ngày hôm qua (giờ VN).
func (s *AppUsageService) sendReport(ctx context.Context, now time.Time) error {
	y := now.AddDate(0, 0, -1)
	start := time.Date(y.Year(), y.Month(), y.Day(), 0, 0, 0, 0, VN)
	// "Mới phát hiện bỏ app": máy lượt kiểm sáng nay mới phát hiện đã bỏ (mỗi máy chỉ tính ở 1 báo cáo)
	today := start.AddDate(0, 0, 1)
	st, err := s.repo.Stats(ctx, start.Format(time.DateOnly), start, today, today)
	if err != nil {
		return err
	}
	title, fields := usageReportCard(start, st, s.opt.GoneDays)
	return s.send(ctx, title, fields)
}

// send: tắt máy chủ giữa chừng vẫn gửi trọn thẻ (tránh tin đã vào nhóm mà chưa ghi dấu).
func (s *AppUsageService) send(ctx context.Context, title string, fields []lark.CardField) error {
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	return s.hook.SendCard(sctx, title, fields)
}
