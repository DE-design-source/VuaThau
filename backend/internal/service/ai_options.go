package service

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"vuathau/backend/internal/integration/ai"
	"vuathau/backend/internal/model"
)

// Cấu hình AI (góp ý slide 16/12/2026 "Phần AI cần làm kĩ - tuỳ chọn cấu hình nhiều hơn"): admin / người kiểm duyệt
// chọn mô hình, thời gian chờ 1 lần gọi AI, số lần thử lại, bật / tắt AI kiểm từng ảnh lúc CTV chụp trên app và thời
// gian app chờ kết quả đó. Lưu ở sync_state (khoá ai_options, JSON) như quy tắc duyệt ảnh; chưa lưu thì giữ đúng
// hành vi cũ (mặc định dưới đây).

const aiOptionsKey = "ai_options"

// Giới hạn cấu hình AI (máy chủ kiểm, trang Cấu hình hiện theo).
const (
	AIMinTimeout   = 30  // giây
	AIMaxTimeout   = 600 // giây: lượt đọc hồ sơ nhiều ảnh có khi mất vài phút
	AIMaxRetries   = 5
	AIMaxCheckWait = 60 // giây: app chờ tải lên ít nhất 3 phút, đủ chỗ cho 60 giây chờ AI
)

// AIOptions: cấu hình AI đã lưu. Model "": mô hình mặc định của máy chủ (AI_MODEL / GEMINI_MODEL).
type AIOptions struct {
	Model     string `json:"model"`
	Timeout   int    `json:"timeout"`    // giây chờ tối đa 1 lần gọi AI
	Retries   int    `json:"retries"`    // số lần thử lại khi lỗi mạng / quá tải
	Check     bool   `json:"check"`      // AI kiểm từng ảnh lúc CTV chụp / chọn trên app
	CheckWait int    `json:"check_wait"` // giây app chờ AI kiểm 1 ảnh rồi trả lời trước (AI đọc tiếp ở nền)

	saved bool // admin đã lưu (chưa lưu: giữ đúng giới hạn thời gian cũ của từng lượt)
}

// DefaultAIOptions: đúng các giá trị trước đây viết cứng trong mã.
var DefaultAIOptions = AIOptions{
	Timeout:   int(ai.DefaultTimeout / time.Second),
	Retries:   ai.DefaultRetries,
	Check:     true,
	CheckWait: int(CheckAIWait / time.Second),
}

// AIOptionsInfo: cấu hình hiện tại kèm danh sách mô hình chọn được và giới hạn (trang Cấu hình).
type AIOptionsInfo struct {
	AIOptions
	Models       []string `json:"models"`
	DefaultModel string   `json:"default_model"`
	MinTimeout   int      `json:"min_timeout"`
	MaxTimeout   int      `json:"max_timeout"`
	MaxRetries   int      `json:"max_retries"`
	MaxCheckWait int      `json:"max_check_wait"`
}

// nhớ tạm 30 giây như quy tắc: mỗi lượt kiểm ảnh không phải hỏi CSDL
type aiOptionsCache struct {
	mu    sync.Mutex
	v     AIOptions
	saved bool
	at    time.Time
}

// aiOptions: cấu hình đang dùng; saved false: admin chưa lưu lần nào (mặc định).
func (s *houseService) aiOptions(ctx context.Context) (AIOptions, bool) {
	if s.sync == nil {
		return DefaultAIOptions, false
	}
	c := &s.aiOpts
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && time.Since(c.at) < 30*time.Second {
		return c.v, c.saved
	}
	raw, _, err := s.sync.Get(ctx, aiOptionsKey)
	if err != nil {
		if c.at.IsZero() {
			return DefaultAIOptions, false
		}
		return c.v, c.saved // CSDL lỗi: dùng bản cũ
	}
	c.v, c.saved = parseAIOptions(raw)
	c.at = time.Now()
	return c.v, c.saved
}

// parseAIOptions: giá trị lưu hỏng / thiếu ô thì lấy mặc định ô đó.
func parseAIOptions(raw string) (AIOptions, bool) {
	o := DefaultAIOptions
	if strings.TrimSpace(raw) == "" || json.Unmarshal([]byte(raw), &o) != nil {
		return DefaultAIOptions, false
	}
	if o.Timeout < AIMinTimeout || o.Timeout > AIMaxTimeout {
		o.Timeout = DefaultAIOptions.Timeout
	}
	if o.Retries < 0 || o.Retries > AIMaxRetries {
		o.Retries = DefaultAIOptions.Retries
	}
	if o.CheckWait < 1 || o.CheckWait > AIMaxCheckWait {
		o.CheckWait = DefaultAIOptions.CheckWait
	}
	o.saved = true
	return o, true
}

// withAI: gắn quy tắc admin + cấu hình AI (nếu admin đã lưu) vào ctx cho 1 lượt gọi AI.
func (s *houseService) withAI(ctx context.Context) context.Context {
	ctx = ai.WithRules(ctx, s.aiRules(ctx))
	if o, saved := s.aiOptions(ctx); saved {
		ctx = ai.WithOptions(ctx, o.forAI())
	}
	return ctx
}

func (o AIOptions) forAI() ai.Options {
	return ai.Options{Model: o.Model, Timeout: time.Duration(o.Timeout) * time.Second, Retries: o.Retries}
}

// budget: thời gian tối đa cho cả lượt (mọi lần thử), không ngắn hơn floor (giới hạn cũ của lượt đó). Admin chưa lưu
// cấu hình: đúng floor như trước.
func (o AIOptions) budget(floor time.Duration) time.Duration {
	if !o.saved {
		return floor
	}
	return max(floor, time.Duration(o.Timeout*(o.Retries+1))*time.Second+30*time.Second)
}

// AIWait: số giây app nên chờ (hỏi lại) kết quả AI đọc hồ sơ: bằng thời gian chờ 1 lần gọi AI (GET /config ai_wait).
func (s *houseService) AIWait(ctx context.Context) int {
	o, _ := s.aiOptions(ctx)
	return o.Timeout
}

func (s *houseService) models() (list []string, def string) {
	if l, ok := s.ai.(ai.ModelLister); ok && s.ai.Enabled() {
		return l.Models(), l.DefaultModel()
	}
	return []string{}, ""
}

func (s *houseService) AIOptions(ctx context.Context) *AIOptionsInfo {
	o, _ := s.aiOptions(ctx)
	list, def := s.models()
	return &AIOptionsInfo{AIOptions: o, Models: list, DefaultModel: def, MinTimeout: AIMinTimeout, MaxTimeout: AIMaxTimeout,
		MaxRetries: AIMaxRetries, MaxCheckWait: AIMaxCheckWait}
}

func (s *houseService) SaveAIOptions(ctx context.Context, by *model.User, in AIOptions) (string, *AIOptionsInfo, error) {
	in.Model = strings.TrimSpace(in.Model)
	list, def := s.models()
	if in.Model == def {
		in.Model = "" // chọn đúng mô hình mặc định: lưu "mặc định", đổi AI_MODEL thì theo
	}
	switch {
	case in.Model != "" && !slices.Contains(list, in.Model):
		return "", nil, fail(ErrInvalidInput, "Chưa lưu: mô hình %q không có trong danh sách máy chủ hỗ trợ.", in.Model)
	case in.Timeout < AIMinTimeout || in.Timeout > AIMaxTimeout:
		return "", nil, fail(ErrInvalidInput, "Chưa lưu: thời gian chờ phải từ %d đến %d giây.", AIMinTimeout, AIMaxTimeout)
	case in.Retries < 0 || in.Retries > AIMaxRetries:
		return "", nil, fail(ErrInvalidInput, "Chưa lưu: số lần thử lại phải từ 0 đến %d.", AIMaxRetries)
	case in.CheckWait < 1 || in.CheckWait > AIMaxCheckWait:
		return "", nil, fail(ErrInvalidInput, "Chưa lưu: thời gian chờ AI kiểm ảnh phải từ 1 đến %d giây.", AIMaxCheckWait)
	}
	if s.sync == nil {
		return "", nil, fail(ErrUnavailable, "Máy chủ chưa bật lưu cấu hình.")
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return "", nil, err
	}
	if err := s.sync.Set(ctx, aiOptionsKey, string(raw)); err != nil {
		return "", nil, err
	}
	in.saved = true
	s.aiOpts.mu.Lock()
	s.aiOpts.v, s.aiOpts.saved, s.aiOpts.at = in, true, time.Now()
	s.aiOpts.mu.Unlock()
	m := cmp.Or(in.Model, "mặc định ("+def+")")
	_ = s.logs.Add(ctx, by.ID, ActAIOptions, nil, nil, fmt.Sprintf("Mô hình %s, chờ %d giây, thử lại %d lần, kiểm ảnh trên app: %v (chờ %d giây)",
		m, in.Timeout, in.Retries, in.Check, in.CheckWait))
	return "Đã lưu cấu hình AI. Áp dụng từ lượt AI đọc ảnh tiếp theo.", s.AIOptions(ctx), nil
}

// ActAIOptions: nhật ký khi sửa cấu hình AI.
const ActAIOptions = "Sửa cấu hình AI"
