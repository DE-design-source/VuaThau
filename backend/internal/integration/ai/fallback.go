package ai

import (
	"context"
	"log"
)

// KeyWatch: nhận kết quả từng lượt gọi để báo khi khoá API hết tiền (service.KeyAlert). nil: không báo.
type KeyWatch interface {
	Failed(src string, err error)
	Worked(src string)
}

// WithFallback: đọc ảnh bằng primary (Gemini); primary lỗi (hết tiền 402, quá tải, sai khoá...) thì đọc lại bằng
// fallback (Claude), để hồ sơ CTV không kẹt "AI lỗi" (19/12/2026: Gemini trả 402 từ 18/12, hồ sơ không có tên,
// SĐT nhà thầu, CTV không gửi duyệt được). fallback nil hoặc tắt: giữ nguyên primary. watch nhận kết quả từng nguồn.
func WithFallback(primary, fallback Reader, watch KeyWatch) Reader {
	if fallback == nil || !fallback.Enabled() {
		return primary
	}
	return readerFallback{primary: primary, fallback: fallback, watch: watch}
}

type readerFallback struct {
	primary, fallback Reader
	watch             KeyWatch
}

func (r readerFallback) Enabled() bool { return true }

func (r readerFallback) note(src string, err error) {
	switch {
	case r.watch == nil:
	case err == nil:
		r.watch.Worked(src)
	default:
		r.watch.Failed(src, err)
	}
}

func (r readerFallback) ReadPhotos(ctx context.Context, images [][]byte) (*Read, error) {
	out, err := r.primary.ReadPhotos(ctx, images)
	if ctx.Err() != nil {
		return out, err
	}
	r.note("Gemini", err)
	if err == nil {
		return out, nil
	}
	log.Printf("AI đọc ảnh: Gemini lỗi (%v), đọc bằng Claude", err)
	out, err = r.fallback.ReadPhotos(ctx, images)
	if ctx.Err() == nil {
		r.note("Claude", err)
	}
	return out, err
}
