package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// claudeTest: claudeReader gọi máy chủ giả (không cần khoá thật).
func claudeTest(t *testing.T, h http.HandlerFunc) *claudeReader {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &claudeReader{client: anthropic.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("khoa-thu")), model: "claude-opus-5-5"}
}

const okMessage = `{"id":"msg_1","type":"message","role":"assistant","model":"claude-haiku-5-5",
"content":[{"type":"text","text":"{\"photos\":[],\"contractor_name\":\"\",\"contractor_phone\":\"\",\"floors\":2,\"stage\":\"\"}"}],
"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`

func TestClaudeDungMoHinhCauHinh(t *testing.T) {
	var body map[string]any
	c := claudeTest(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = nil
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, okMessage)
	})
	// chưa gắn cấu hình: mô hình mặc định, có dự phòng khi bị từ chối
	if _, err := c.ReadPhotos(context.Background(), [][]byte{{1}}); err != nil {
		t.Fatal(err)
	}
	if body["model"] != "claude-opus-5-5" || body["fallbacks"] == nil {
		t.Fatalf("mặc định: model %v, fallbacks %v", body["model"], body["fallbacks"])
	}
	ctx := WithOptions(context.Background(), Options{Model: "claude-haiku-5-5", Timeout: time.Minute, Retries: 0})
	r, err := c.ReadPhotos(ctx, [][]byte{{1}})
	if err != nil || r.Floors != 2 {
		t.Fatalf("đọc ảnh: %v %+v", err, r)
	}
	if body["model"] != "claude-haiku-5-5" || body["fallbacks"] != nil {
		t.Fatalf("Haiku: model %v, fallbacks %v (Haiku không có dự phòng)", body["model"], body["fallbacks"])
	}
	// mô hình không phải Claude (Gemini đang đọc ảnh): phần so ảnh Claude giữ mô hình mặc định
	ctx = WithOptions(context.Background(), Options{Model: "gemini-3.8-flash", Retries: -1})
	_, _ = c.SameSite(ctx, [][]byte{{1}}, [][]byte{{2}})
	if body["model"] != "claude-opus-5-5" {
		t.Fatalf("mô hình lạ phải bỏ qua: %v", body["model"])
	}
}

func TestClaudeSoLanThuLai(t *testing.T) {
	var hits atomic.Int32
	c := claudeTest(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After-Ms", "10")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"lỗi thử"}}`)
	})
	for _, n := range []int{0, 1, 3} {
		hits.Store(0)
		ctx := WithOptions(context.Background(), Options{Timeout: time.Minute, Retries: n})
		if _, err := c.ReadPhotos(ctx, [][]byte{{1}}); err == nil {
			t.Fatal("máy chủ lỗi mà không báo lỗi")
		}
		if got := hits.Load(); got != int32(n+1) {
			t.Fatalf("thử lại %d lần: máy chủ nhận %d lượt", n, got)
		}
	}
}

func TestClaudeThoiGianCho(t *testing.T) {
	c := claudeTest(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	})
	ctx := WithOptions(context.Background(), Options{Timeout: 200 * time.Millisecond, Retries: 0})
	start := time.Now()
	if _, err := c.ReadPhotos(ctx, [][]byte{{1}}); err == nil {
		t.Fatal("quá thời gian chờ mà không báo lỗi")
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("chờ %v, cần dừng sau ~200ms", d)
	}
}

func TestClaudeModels(t *testing.T) {
	c := &claudeReader{model: "claude-opus-5-5"}
	if len(c.Models()) != 3 || c.DefaultModel() != "claude-opus-5-5" {
		t.Fatalf("danh sách mô hình: %v", c.Models())
	}
	// AI_MODEL đặt mô hình khác: vẫn chọn lại được
	c.model = "claude-opus-4-8"
	if m := c.Models(); len(m) != 4 || m[0] != "claude-opus-4-8" {
		t.Fatalf("danh sách kèm AI_MODEL: %v", m)
	}
	g := NewGemini("k", "gemini-3.8-flash", "").(ModelLister)
	if m := g.Models(); len(m) != 1 || m[0] != "gemini-3.8-flash" {
		t.Fatalf("Gemini: %v", m)
	}
	rc := WithComparer(NewGemini("k", "gemini-3.8-flash", ""), c).(ModelLister)
	if rc.DefaultModel() != "gemini-3.8-flash" {
		t.Fatalf("Gemini đọc + Claude so: mặc định %q", rc.DefaultModel())
	}
}

func TestGeminiThuLai(t *testing.T) {
	var hits atomic.Int32
	base := geminiServer(t, http.StatusServiceUnavailable, `{"error":{"code":503,"message":"quá tải"}}`, func(*http.Request, map[string]any) { hits.Add(1) })
	g := NewGemini("k", "gemini-3.8-flash", base)
	// chưa lưu cấu hình: như trước, không thử lại
	if _, err := g.ReadPhotos(context.Background(), [][]byte{{1}}); err == nil || hits.Load() != 1 {
		t.Fatalf("mặc định: lỗi %v, %d lượt", err, hits.Load())
	}
	hits.Store(0)
	ctx := WithOptions(context.Background(), Options{Timeout: time.Minute, Retries: 1})
	if _, err := g.ReadPhotos(ctx, [][]byte{{1}}); err == nil || hits.Load() != 2 {
		t.Fatalf("thử lại 1 lần: lỗi %v, %d lượt", err, hits.Load())
	}
	// lỗi yêu cầu (400): không thử lại
	hits.Store(0)
	base = geminiServer(t, http.StatusBadRequest, `{"error":{"code":400,"message":"sai"}}`, func(*http.Request, map[string]any) { hits.Add(1) })
	if _, err := NewGemini("k", "gemini-3.8-flash", base).ReadPhotos(ctx, [][]byte{{1}}); err == nil || hits.Load() != 1 {
		t.Fatalf("400: lỗi %v, %d lượt", err, hits.Load())
	}
}
