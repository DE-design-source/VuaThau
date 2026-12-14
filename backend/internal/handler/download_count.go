package handler

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"vuathau/backend/internal/service"
)

// AppDownloads lưu số lượt tải app (repository.AppDownloadRepository).
type AppDownloads interface {
	Add(ctx context.Context, file string) error
	Total(ctx context.Context) (int64, error)
}

// sentWriter ghi lại mã trả về và số byte đã gửi của 1 lần tải APK.
type sentWriter struct {
	http.ResponseWriter
	status int
	n      int64
}

func (w *sentWriter) WriteHeader(c int) {
	w.status = c
	w.ResponseWriter.WriteHeader(c)
}

func (w *sentWriter) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	w.n += int64(n)
	return n, err
}

func (w *sentWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// finished: lần gửi này tới byte cuối của file. Tải dở, HEAD, 304 không tính; trình duyệt tải nối tiếp hay
// chia nhiều đoạn (Range) thì chỉ đoạn cuối tính, nên 1 lần tải xong là 1 lượt. Đoạn cuối dưới 5% file không tính:
// đó là công cụ đọc đuôi file, người thổi số, hoặc nối lại vài byte cuối của lần tải đã tính.
func (w *sentWriter) finished(size int64) bool {
	switch w.status {
	case http.StatusOK:
		return size > 0 && w.n == size
	case http.StatusPartialContent:
		var from, to, total int64
		if _, err := fmt.Sscanf(w.Header().Get("Content-Range"), "bytes %d-%d/%d", &from, &to, &total); err != nil {
			return false
		}
		return to == size-1 && w.n == to-from+1 && w.n*20 >= size
	}
	return false
}

// countDownload cộng 1 lượt tải; lỗi chỉ ghi log, không ảnh hưởng người tải.
func (h *DownloadHandler) countDownload(ctx context.Context, file string) {
	if h.downloads == nil {
		return
	}
	// người tải đóng kết nối ngay khi nhận đủ file: vẫn phải ghi được
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := h.downloads.Add(ctx, file); err != nil {
		log.Printf("đếm lượt tải app: %v", err)
	}
}

// downloadTotal: tổng lượt tải để hiện cuối trang ("1.234"); rỗng: không đọc được thì ẩn dòng này.
func (h *DownloadHandler) downloadTotal(ctx context.Context) string {
	if h.downloads == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	n, err := h.downloads.Total(ctx)
	if err != nil {
		log.Printf("đọc lượt tải app: %v", err)
		return ""
	}
	return service.Number(n)
}
