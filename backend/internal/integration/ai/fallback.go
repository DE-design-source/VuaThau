package ai

import (
	"context"
	"log"
)

// WithFallback: đọc ảnh bằng primary (Gemini); primary lỗi (hết tiền 402, quá tải, sai khoá...) thì đọc lại bằng
// fallback (Claude), để hồ sơ CTV không kẹt "AI lỗi" (19/12/2026: Gemini trả 402 từ 18/12, hồ sơ không có tên,
// SĐT nhà thầu, CTV không gửi duyệt được). fallback nil hoặc tắt: giữ nguyên primary.
func WithFallback(primary, fallback Reader) Reader {
	if fallback == nil || !fallback.Enabled() {
		return primary
	}
	return readerFallback{primary: primary, fallback: fallback}
}

type readerFallback struct{ primary, fallback Reader }

func (r readerFallback) Enabled() bool { return true }

func (r readerFallback) ReadPhotos(ctx context.Context, images [][]byte) (*Read, error) {
	out, err := r.primary.ReadPhotos(ctx, images)
	if err == nil || ctx.Err() != nil {
		return out, err
	}
	log.Printf("AI đọc ảnh: Gemini lỗi (%v), đọc bằng Claude", err)
	return r.fallback.ReadPhotos(ctx, images)
}
