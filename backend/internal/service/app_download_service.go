package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"

	"vuathau/backend/internal/integration/lark"
	"vuathau/backend/internal/pkg/safe"
	"vuathau/backend/internal/repository"
)

// AppDownload: 1 lượt tải xong app Android ở trang /tai-app.
type AppDownload struct {
	App     string // tên app hiện trong lời báo
	File    string // tên file APK trên máy chủ
	Version string
	Code    int
	Size    int64
	At      time.Time     // lúc tải xong
	Took    time.Duration // thời gian tải; 0: không rõ (tải nối tiếp)
	Client  AppClient
}

// AppDownloadService đếm lượt tải app và báo từng lượt vào nhóm Lark.
type AppDownloadService struct {
	repo    repository.AppDownloadRepository
	hook    *lark.Webhook // nil: chỉ đếm, không báo
	limit   *rate.Limiter
	skipped atomic.Int64 // lượt chưa báo riêng (quá dồn, hoặc gửi Lark không được): tin sau nhắc lại
	wg      sync.WaitGroup
}

func NewAppDownloadService(repo repository.AppDownloadRepository, hook *lark.Webhook) *AppDownloadService {
	// link tải là công khai: dồn dập thì báo 5 tin liền (Lark nhận tối đa 5 tin/giây) rồi 10 giây 1 tin, để nhóm không bị ngập
	return &AppDownloadService{repo: repo, hook: hook, limit: rate.NewLimiter(rate.Every(10*time.Second), 5)}
}

// Record cộng 1 lượt rồi báo Lark ở nền. Lỗi chỉ ghi nhật ký, không ảnh hưởng người tải.
func (s *AppDownloadService) Record(ctx context.Context, d AppDownload) {
	// người tải đóng kết nối ngay khi nhận đủ file: vẫn phải ghi được
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	d.At = d.At.In(VN)
	var count *repository.AppDownloadCount
	if c, err := s.repo.Add(ctx, d.File, d.At.Format(time.DateOnly)); err != nil {
		log.Printf("đếm lượt tải app: %v", err)
	} else {
		count = &c
	}
	if s.hook == nil {
		return
	}
	if !s.limit.Allow() {
		s.skipped.Add(1)
		return
	}
	skipped := s.skipped.Swap(0)
	title, fields := appDownloadCard(d, count, skipped)
	s.wg.Add(1)
	safe.Go("báo lượt tải app", func() {
		defer s.wg.Done()
		if err := s.send(title, fields); err != nil {
			log.Printf("báo lượt tải app: %v", err)
			s.skipped.Add(skipped + 1)
		}
	})
}

// Wait chờ các lời báo đang gửi dở (lúc tắt máy chủ).
func (s *AppDownloadService) Wait() { s.wg.Wait() }

// send gửi tối đa 3 lần trong 8 giây (API chờ việc này khi tắt, Docker chỉ cho 40 giây kể cả 30 giây chờ request).
// Hết giờ chờ câu trả lời thì không gửi lại: tin có thể đã vào nhóm.
func (s *AppDownloadService) send(title string, fields []lark.CardField) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	for wait := time.Second; ; wait *= 3 {
		err := s.hook.SendCard(ctx, title, fields)
		if err == nil || !errors.Is(err, lark.ErrNotPosted) || wait > 3*time.Second {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(wait):
		}
	}
}

var weekdays = [...]string{"Chủ nhật", "Thứ hai", "Thứ ba", "Thứ tư", "Thứ năm", "Thứ sáu", "Thứ bảy"}

// appDownloadCard: nội dung lời báo. count nil: không đếm được (CSDL lỗi), vẫn báo có người tải.
func appDownloadCard(d AppDownload, count *repository.AppDownloadCount, skipped int64) (string, []lark.CardField) {
	device, browser := d.Client.describe()
	fields := []lark.CardField{
		{Name: "Tải lúc", Value: d.At.Format("15:04:05") + ", " + weekdays[d.At.Weekday()] + " " + d.At.Format("02/01/2006")},
		{Name: "Phiên bản", Value: fmt.Sprintf("%s (mã %d)", d.Version, d.Code)},
	}
	if count != nil {
		fields = append(fields,
			lark.CardField{Name: "Tổng lượt tải", Value: Number(count.Total)},
			lark.CardField{Name: "Hôm nay", Value: Number(count.Today) + " lượt"},
			lark.CardField{Name: "Riêng bản này", Value: Number(count.File) + " lượt"})
	} else {
		fields = append(fields, lark.CardField{Name: "Tổng lượt tải", Value: "Chưa đọc được"})
	}
	fields = append(fields,
		lark.CardField{Name: "Dung lượng", Value: strings.Replace(fmt.Sprintf("%.1f MB", float64(d.Size)/1e6), ".", ",", 1)},
		lark.CardField{Name: "Thiết bị", Value: device},
		lark.CardField{Name: "Tải bằng", Value: browser})
	if d.Took > 0 {
		fields = append(fields, lark.CardField{Name: "Thời gian tải", Value: tookText(d.Took)})
	}
	if skipped > 0 {
		fields = append(fields, lark.CardField{Name: "Chưa báo riêng", Value: Number(skipped) + " lượt trước đó"})
	}
	return "Có người vừa tải app " + d.App, fields
}

func tookText(d time.Duration) string {
	s := int(d.Round(time.Second) / time.Second)
	switch {
	case s < 1:
		return "Dưới 1 giây"
	case s < 60:
		return fmt.Sprintf("%d giây", s)
	case s%60 == 0:
		return fmt.Sprintf("%d phút", s/60)
	}
	return fmt.Sprintf("%d phút %d giây", s/60, s%60)
}
