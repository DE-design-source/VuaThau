package lark

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Webhook: bot tự tạo trong nhóm Lark (Custom Bot), gửi tin vào nhóm qua 1 địa chỉ bí mật.
type Webhook struct {
	url  string
	http *http.Client
}

// ErrNotPosted: chắc chắn tin chưa vào nhóm (Lark từ chối, hoặc không mở được kết nối), gửi lại không bị trùng.
var ErrNotPosted = errors.New("tin chưa được đăng")

// NewWebhook: chưa có địa chỉ thì trả nil (tắt).
func NewWebhook(url string) *Webhook {
	if url = strings.TrimSpace(url); url == "" {
		return nil
	}
	// không đi theo chuyển hướng: Go gửi kèm địa chỉ webhook trong Referer sang máy chủ kia
	return &Webhook{url: url, http: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// CardField: 1 ô "tên: giá trị" của thẻ tin. Value là markdown của Lark: chữ từ ngoài vào phải lọc trước.
type CardField struct{ Name, Value string }

// SendCard gửi 1 thẻ tin gồm tiêu đề và các ô. Lỗi trả về không chứa địa chỉ webhook. Thời gian chờ lấy theo ctx.
func (w *Webhook) SendCard(ctx context.Context, title string, fields []CardField) error {
	items := make([]map[string]any, 0, len(fields))
	for _, f := range fields {
		items = append(items, map[string]any{"is_short": true,
			"text": map[string]string{"tag": "lark_md", "content": "**" + f.Name + "**\n" + f.Value}})
	}
	return w.Send(ctx, map[string]any{
		"config":   map[string]bool{"wide_screen_mode": true},
		"header":   map[string]any{"template": "blue", "title": map[string]string{"tag": "plain_text", "content": title}},
		"elements": []any{map[string]any{"tag": "div", "fields": items}},
	})
}

// Send gửi 1 thẻ tin Lark tự dựng (JSON của `card`). Lỗi trả về không chứa địa chỉ webhook. Thời gian chờ lấy theo ctx.
func (w *Webhook) Send(ctx context.Context, card map[string]any) error {
	body, err := json.Marshal(map[string]any{"msg_type": "interactive", "card": card})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url, bytes.NewReader(body))
	if err != nil {
		return errors.New("lark webhook: địa chỉ không hợp lệ")
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	res, err := w.http.Do(req)
	if err != nil {
		var ue *url.Error // ue.Error() có kèm địa chỉ webhook (bí mật): chỉ lấy nguyên nhân
		if errors.As(err, &ue) {
			err = ue.Err
		}
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			return fmt.Errorf("lark webhook: %w: %w", ErrNotPosted, err)
		}
		return fmt.Errorf("lark webhook: %w", err)
	}
	defer res.Body.Close()
	// Lark báo lỗi bằng code khác 0, có lúc vẫn kèm HTTP 200
	var out struct {
		Code *int   `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || out.Code == nil {
		return fmt.Errorf("lark webhook: HTTP %d", res.StatusCode)
	}
	if *out.Code != 0 {
		return fmt.Errorf("lark webhook: %w: mã %d %s", ErrNotPosted, *out.Code, out.Msg)
	}
	return nil
}
