package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// CoverRater: chấm 0..10 từng ảnh, độ hợp làm ảnh đại diện công trình. Kết quả đủ và đúng thứ tự ảnh gửi.
type CoverRater interface {
	RateCovers(ctx context.Context, images [][]byte) ([]int, error)
}

// ErrCoverMissing: AI trả thiếu điểm vài ảnh (lỗi riêng của lượt này, không phải AI hỏng).
var ErrCoverMissing = errors.New("AI chấm ảnh thiếu điểm")

// coverGuide: tiêu chí chấm ảnh đại diện, dùng chung cho lượt đọc ảnh (prompt) và lượt chấm riêng (RateCovers).
const coverGuide = `điểm 0..10 ảnh này hợp làm ẢNH ĐẠI DIỆN công trình đến đâu.
    Cao (8-10): thấy TỔNG THỂ công trình trong bối cảnh xung quanh: cả căn nhà / mặt tiền nhìn từ ngoài đường, đủ các tầng, rõ nét, đủ sáng, đúng chiều; nhìn là biết công trình đang xây. Bảng hiệu nhỏ treo trên công trình không sao.
    Vừa (4-7): thấy phần lớn căn nhà nhưng bị cắt bớt, hơi xa, hơi tối, hoặc có xe, cây, người che một phần.
    Thấp (1-3): chụp sát một góc tường, sàn, trần, cột; chụp bên trong; không thấy rõ bối cảnh công trình; mờ, nhoè, lem nhem, tối, ngược sáng, xoay ngang, lộn ngược; biển báo công trình / bảng hiệu / băng rôn / giấy phép chiếm phần lớn khung hình.
    0: ảnh chụp màn hình (app, tin nhắn, bản đồ, thông báo), ảnh ghép, ảnh chụp lại ảnh, giấy tờ, hoặc không thấy công trình nào.`

const coverPrompt = `Các ảnh dưới đây là ảnh nghiệm thu của MỘT công trình nhà đang xây ở Việt Nam. Chấm từng ảnh để chọn ảnh đại diện hiện trên bản đồ và danh sách công trình.
Dải chữ ngày giờ / địa chỉ do app chụp in ở góc ảnh là bình thường, không trừ điểm.
Trả JSON: scores là mảng, mỗi ảnh một phần tử, index bắt đầu từ 0 theo thứ tự ảnh gửi; cover: ` + coverGuide + `
Chấm độc lập từng ảnh; không ảnh nào tốt thì tất cả đều thấp.`

var coverSchema = map[string]any{
	"type": "object", "additionalProperties": false,
	"required": []string{"scores"},
	"properties": map[string]any{
		"scores": map[string]any{"type": "array", "items": map[string]any{
			"type": "object", "additionalProperties": false,
			"required":   []string{"index", "cover"},
			"properties": map[string]any{"index": map[string]any{"type": "integer"}, "cover": map[string]any{"type": "integer"}},
		}},
	},
}

// NewCoverRater: model riêng cho việc chấm ảnh đại diện (nhiều ảnh, việc đơn giản: dùng model rẻ). Nil: AI chưa bật.
func NewCoverRater(enabled bool, modelID, workspace string) CoverRater {
	r, _ := New(enabled, modelID, workspace).(CoverRater)
	return r
}

func (c *claudeReader) RateCovers(ctx context.Context, images [][]byte) ([]int, error) {
	if len(images) == 0 {
		return nil, nil
	}
	// ghi số trước từng ảnh: model nhỏ hay đếm sót khi có nhiều ảnh (30/11/2026: 11/12)
	content := []anthropic.BetaContentBlockParamUnion{}
	for i, b := range images {
		content = append(content, imageBlocks(fmt.Sprintf("Ảnh index %d:", i), [][]byte{b})...)
	}
	content = append(content, anthropic.NewBetaTextBlock(fmt.Sprintf("Chấm đủ %d ảnh, index 0 đến %d, theo hướng dẫn.", len(images), len(images)-1)))
	params := anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: 8000,
		System: []anthropic.BetaTextBlockParam{{
			Text:         coverPrompt,
			CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
		}},
		// Phân loại đơn giản, chạy nền nhiều ảnh: effort thấp cho rẻ
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: anthropic.BetaOutputConfigEffortLow,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: coverSchema},
		},
		Messages: []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(content...)},
	}
	if !strings.Contains(c.model, "haiku") {
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}
	msg, err := c.client.Beta.Messages.New(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("AI chấm ảnh: %w", err)
	}
	log.Printf("AI chấm ảnh đại diện %d ảnh [%s]: vào %d token, ra %d token, đệm đọc %d", len(images), msg.Model,
		msg.Usage.InputTokens, msg.Usage.OutputTokens, msg.Usage.CacheReadInputTokens)
	if msg.StopReason != anthropic.BetaStopReasonEndTurn {
		return nil, fmt.Errorf("AI chấm ảnh dừng: %s", msg.StopReason)
	}
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			return parseCovers(t.Text, len(images))
		}
	}
	return nil, errors.New("AI chấm ảnh không trả nội dung")
}

// parseCovers: thiếu điểm của ảnh nào thì coi là lỗi (chấm lại sau), không ghi 0 oan cho ảnh đó.
func parseCovers(text string, n int) ([]int, error) {
	var out struct {
		Scores []struct {
			Index int `json:"index"`
			Cover int `json:"cover"`
		} `json:"scores"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return nil, fmt.Errorf("AI chấm ảnh trả dữ liệu không đọc được: %w", err)
	}
	got := make([]int, n)
	seen := map[int]bool{}
	for _, s := range out.Scores {
		if s.Index >= 0 && s.Index < n {
			got[s.Index] = max(0, min(s.Cover, 10))
			seen[s.Index] = true
		}
	}
	if len(seen) != n {
		return nil, fmt.Errorf("%w: %d/%d ảnh", ErrCoverMissing, len(seen), n)
	}
	return got, nil
}
