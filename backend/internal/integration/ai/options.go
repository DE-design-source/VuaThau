package ai

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Cấu hình AI admin chỉnh ở trang Cấu hình (góp ý slide 16/12/2026: chọn mô hình, giới hạn thời gian trả lời),
// gắn vào ctx từng lượt như quy tắc admin. Không gắn: giữ mặc định lúc khởi động (AI_MODEL, 5 phút, thử lại 2 lần).

const (
	DefaultTimeout = 5 * time.Minute // thời gian chờ 1 lần gọi AI (trước đây cố định ở option.WithRequestTimeout)
	DefaultRetries = 2               // số lần thử lại khi lỗi mạng / quá tải (trước đây option.WithMaxRetries(2))
)

// ClaudeModels: mô hình Claude chọn được ở trang Cấu hình (hằng số của SDK, cùng đời 5.5 đang dùng).
// Cả ba nhận adaptive thinking, effort và JSON schema như lượt đọc ảnh đang gửi.
var ClaudeModels = []string{
	string(anthropic.ModelClaudeOpus5_5),
	string(anthropic.ModelClaudeSonnet5_5),
	string(anthropic.ModelClaudeHaiku5_5),
}

// Options: cấu hình 1 lượt gọi AI. Model "": mô hình mặc định của Reader; Timeout 0: DefaultTimeout;
// Retries < 0: DefaultRetries.
type Options struct {
	Model   string
	Timeout time.Duration
	Retries int
}

type optionsKey struct{}

// WithOptions: gắn cấu hình AI vào ctx cho lượt đọc / so ảnh.
func WithOptions(ctx context.Context, o Options) context.Context {
	return context.WithValue(ctx, optionsKey{}, o)
}

// OptionsFrom: cấu hình đã gắn; không gắn thì mặc định.
func OptionsFrom(ctx context.Context) Options {
	if o, ok := ctx.Value(optionsKey{}).(Options); ok {
		return o
	}
	return Options{Retries: -1}
}

func (o Options) timeout() time.Duration {
	if o.Timeout <= 0 {
		return DefaultTimeout
	}
	return o.Timeout
}

func (o Options) retries() int {
	if o.Retries < 0 {
		return DefaultRetries
	}
	return o.Retries
}

// ModelLister: Reader cho biết các mô hình chọn được và mô hình mặc định (trang Cấu hình hiện danh sách này).
type ModelLister interface {
	Models() []string
	DefaultModel() string
}

func (c *claudeReader) DefaultModel() string { return c.model }

// Models: mô hình Claude của SDK, kèm mô hình đặt ở AI_MODEL nếu khác.
func (c *claudeReader) Models() []string {
	if slices.Contains(ClaudeModels, c.model) {
		return slices.Clone(ClaudeModels)
	}
	return append([]string{c.model}, ClaudeModels...)
}

func (g *geminiReader) DefaultModel() string { return g.model }

// Models: chỉ mô hình đặt ở GEMINI_MODEL (đổi mô hình Gemini qua biến môi trường).
func (g *geminiReader) Models() []string { return []string{g.model} }

// call: mô hình + tuỳ chọn gọi API của lượt này. Mô hình không phải Claude (vd mô hình Gemini) thì giữ mặc định.
func (c *claudeReader) call(ctx context.Context) (string, []option.RequestOption) {
	o := OptionsFrom(ctx)
	m := c.model
	if strings.HasPrefix(o.Model, "claude-") {
		m = o.Model
	}
	return m, []option.RequestOption{option.WithRequestTimeout(o.timeout()), option.WithMaxRetries(o.retries())}
}

// readerComparer (Gemini đọc ảnh + Claude so ảnh): danh sách mô hình theo phần đọc ảnh.
func (r readerComparer) Models() []string {
	if l, ok := r.Reader.(ModelLister); ok {
		return l.Models()
	}
	return nil
}

func (r readerComparer) DefaultModel() string {
	if l, ok := r.Reader.(ModelLister); ok {
		return l.DefaultModel()
	}
	return ""
}
