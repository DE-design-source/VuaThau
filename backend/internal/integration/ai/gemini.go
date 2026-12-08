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
		http:  &http.Client{Timeout: 5 * time.Minute},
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base+"/models/"+g.model+":generateContent", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.key)

	res, err := g.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("AI mất kết nối: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("AI mất kết nối: %w", err)
	}
	var out geminiResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("AI lỗi %d: phản hồi không đọc được", res.StatusCode)
	}
	if res.StatusCode != http.StatusOK || out.Error != nil {
		msg := ""
		if out.Error != nil {
			msg = out.Error.Message
		}
		if res.StatusCode == http.StatusTooManyRequests {
			return nil, fmt.Errorf("AI bị giới hạn tốc độ: %s", msg)
		}
		return nil, fmt.Errorf("AI lỗi %d: %s", res.StatusCode, msg)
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
