package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ChatTurn: 1 lượt trong cuộc chat hỗ trợ. Role: "user" (người hỏi) hoặc "model" (trợ lý, nhân viên).
type ChatTurn struct {
	Role string
	Text string
}

// Chatter: trả lời câu hỏi trong chat hỗ trợ (AI trả lời trước, người thật vào sau, chốt 25/12/2026).
type Chatter interface {
	Chat(ctx context.Context, system string, turns []ChatTurn) (string, error)
}

// ChatTimeout: thời gian chờ 1 câu trả lời của trợ lý.
const ChatTimeout = 40 * time.Second

func (g *geminiReader) Chat(ctx context.Context, system string, turns []ChatTurn) (string, error) {
	contents := make([]geminiContent, 0, len(turns))
	for _, t := range turns {
		role := "user"
		if t.Role == "model" {
			role = "model"
		}
		if strings.TrimSpace(t.Text) == "" {
			continue
		}
		contents = append(contents, geminiContent{Role: role, Parts: []geminiPart{{Text: t.Text}}})
	}
	if len(contents) == 0 {
		return "", errors.New("chưa có câu hỏi")
	}
	body, err := json.Marshal(map[string]any{
		"systemInstruction": geminiContent{Parts: []geminiPart{{Text: system}}},
		"contents":          contents,
		"generationConfig":  map[string]any{"temperature": 0.3, "maxOutputTokens": 600},
	})
	if err != nil {
		return "", err
	}
	out, err := g.once(ctx, body, ChatTimeout)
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
