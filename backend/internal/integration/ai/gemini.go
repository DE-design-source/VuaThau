package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// GeminiBaseURL: máy chủ Gemini API của Google.
const GeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"

// geminiReader: đọc ảnh bằng Gemini (GEMINI_API_KEY), cùng lời dặn và schema với Claude.
type geminiReader struct {
	key, model, base string
	http             *http.Client
}

// NewGemini: AI đọc ảnh bằng Gemini. key trống: tắt AI. base trống: GeminiBaseURL.
func NewGemini(key, modelID, base string) Reader {
	if strings.TrimSpace(key) == "" {
		return disabled{}
	}
	if base == "" {
		base = GeminiBaseURL
	}
	return &geminiReader{
		key:   strings.TrimSpace(key),
		model: strings.TrimPrefix(modelID, "models/"),
		base:  strings.TrimRight(base, "/"),
		http:  &http.Client{}, // thời gian chờ theo Options.Timeout (mỗi lần gọi)
	}
}

func (g *geminiReader) Enabled() bool { return true }

// WithComparer: đọc ảnh bằng r, so 2 hồ sơ có cùng công trình không bằng c (Claude).
// c nil: giữ nguyên r (không so bằng AI, người gọi chỉ dựa vào toạ độ + SĐT nhà thầu).
func WithComparer(r Reader, c Comparer) Reader {
	if c == nil {
		return r
	}
	return readerComparer{Reader: r, Comparer: c}
}

type readerComparer struct {
	Reader
	Comparer
}

type geminiPart struct {
	Text       string            `json:"text,omitempty"`
	InlineData *geminiInlineData `json:"inlineData,omitempty"`
}

type geminiInlineData struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiResponse struct {
	Candidates []struct {
		Content      geminiContent `json:"content"`
		FinishReason string        `json:"finishReason"`
	} `json:"candidates"`
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
	} `json:"usageMetadata"`
	ModelVersion string `json:"modelVersion"`
	Error        *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

func (g *geminiReader) ReadPhotos(ctx context.Context, images [][]byte) (*Read, error) {
	if len(images) == 0 {
		return &Read{}, nil
	}
	parts := make([]geminiPart, 0, len(images)+1)
	for _, b := range images {
		parts = append(parts, geminiPart{InlineData: &geminiInlineData{MimeType: "image/jpeg", Data: base64.StdEncoding.EncodeToString(b)}})
	}
	parts = append(parts, geminiPart{Text: "Đọc các ảnh trên theo hướng dẫn."})

	sys := []geminiPart{{Text: prompt}}
	if rules := RulesFrom(ctx); rules != "" {
		sys = append(sys, geminiPart{Text: "Quy tắc thêm của admin Vua Thầu khi đọc và duyệt ảnh. " +
			"Làm theo các quy tắc này; nếu mâu thuẫn với hướng dẫn ở trên thì ưu tiên quy tắc này. Vẫn trả đúng JSON theo schema.\n\n" + rules})
	}
	body, err := json.Marshal(map[string]any{
		"systemInstruction": geminiContent{Parts: sys},
		"contents":          []geminiContent{{Role: "user", Parts: parts}},
		"generationConfig": map[string]any{
			"responseMimeType":   "application/json",
			"responseJsonSchema": schema,
		},
	})
	if err != nil {
		return nil, err
	}
	out, err := g.generate(ctx, body)
	if err != nil {
		return nil, err
	}
	if out.PromptFeedback.BlockReason != "" {
		return nil, fmt.Errorf("AI từ chối: %s", out.PromptFeedback.BlockReason)
	}
	u := out.UsageMetadata
	log.Printf("AI %d ảnh [%s]: vào %d token, ra %d token", len(images), out.ModelVersion, u.PromptTokenCount, u.CandidatesTokenCount)
	if len(out.Candidates) == 0 {
		return nil, errors.New("AI không trả nội dung")
	}
	c := out.Candidates[0]
	if c.FinishReason != "STOP" {
		return nil, fmt.Errorf("AI dừng: %s", c.FinishReason)
	}
	var text strings.Builder
	for _, p := range c.Content.Parts {
		text.WriteString(p.Text)
	}
	var read Read
	if err := json.Unmarshal([]byte(text.String()), &read); err != nil {
		return nil, fmt.Errorf("AI trả dữ liệu không đọc được: %w", err)
	}
	return &read, nil
}

// errRetry: lỗi đáng thử lại (mất kết nối, quá thời gian, quá tải 429 / 5xx).
type errRetry struct{ error }

func (e errRetry) Unwrap() error { return e.error }

// generate: gọi Gemini, mỗi lần chờ tối đa Options.Timeout, lỗi tạm thời thì thử lại tối đa Options.Retries lần.
func (g *geminiReader) generate(ctx context.Context, body []byte) (*geminiResponse, error) {
	o := OptionsFrom(ctx)
	retries := 0 // chưa lưu cấu hình AI: như trước, Gemini không thử lại
	if _, set := ctx.Value(optionsKey{}).(Options); set {
		retries = o.retries()
	}
	for try := 0; ; try++ {
		out, err := g.once(ctx, body, o.timeout())
		var re errRetry
		if err == nil || try >= retries || !errors.As(err, &re) || ctx.Err() != nil {
			return out, err
		}
		select {
		case <-time.After(time.Duration(1<<try) * time.Second):
		case <-ctx.Done():
			return nil, err
		}
	}
}

func (g *geminiReader) once(ctx context.Context, body []byte, limit time.Duration) (*geminiResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base+"/models/"+g.model+":generateContent", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.key)

	res, err := g.http.Do(req)
	if err != nil {
		return nil, errRetry{fmt.Errorf("AI mất kết nối: %w", err)}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, errRetry{fmt.Errorf("AI mất kết nối: %w", err)}
	}
	var out geminiResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		err = fmt.Errorf("AI lỗi %d: phản hồi không đọc được", res.StatusCode)
		if res.StatusCode >= 500 {
			return nil, errRetry{err}
		}
		return nil, err
	}
	if res.StatusCode != http.StatusOK || out.Error != nil {
		msg := ""
		if out.Error != nil {
			msg = out.Error.Message
		}
		if res.StatusCode == http.StatusTooManyRequests {
			return nil, errRetry{fmt.Errorf("AI bị giới hạn tốc độ: %s", msg)}
		}
		err := fmt.Errorf("AI lỗi %d: %s", res.StatusCode, msg)
		if res.StatusCode >= 500 {
			return nil, errRetry{err}
		}
		return nil, err
	}
	return &out, nil
}

// Transcriber: chép lời nói trong đoạn ghi âm thành chữ (ghi chú thẩm định đọc bằng giọng, góp ý 16/12/2026).
type Transcriber interface {
	Transcribe(ctx context.Context, audio []byte, mime string) (string, error)
}

const transcribePrompt = "Chép lại nguyên văn lời nói tiếng Việt trong đoạn ghi âm, có dấu và dấu câu đầy đủ. " +
	"Không thêm lời bình, không tóm tắt. Không nghe thấy lời nói thì trả về chuỗi rỗng."

// TranscribeTimeout: thời gian chờ 1 lượt chép lời (người dùng đang đứng chờ).
const TranscribeTimeout = 90 * time.Second

func (g *geminiReader) Transcribe(ctx context.Context, audio []byte, mime string) (string, error) {
	body, err := json.Marshal(map[string]any{
		"systemInstruction": geminiContent{Parts: []geminiPart{{Text: transcribePrompt}}},
		"contents": []geminiContent{{Role: "user", Parts: []geminiPart{
			{InlineData: &geminiInlineData{MimeType: mime, Data: base64.StdEncoding.EncodeToString(audio)}},
			{Text: "Chép lời đoạn ghi âm trên."},
		}}},
	})
	if err != nil {
		return "", err
	}
	out, err := g.once(ctx, body, TranscribeTimeout)
	if err != nil {
		return "", err
	}
	if out.PromptFeedback.BlockReason != "" {
		return "", fmt.Errorf("AI từ chối: %s", out.PromptFeedback.BlockReason)
	}
	if len(out.Candidates) == 0 {
		return "", errors.New("AI không trả nội dung")
	}
	var text strings.Builder
	for _, p := range out.Candidates[0].Content.Parts {
		text.WriteString(p.Text)
	}
	return strings.TrimSpace(text.String()), nil
}
