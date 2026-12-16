// Package lark đọc bảng Lark Base "Form Tuyển CTV" (Open API của Lark, bản quốc tế open.larksuite.com):
// lấy tenant token bằng app id / secret, đổi trang wiki ra mã Base, rồi đọc toàn bộ bản ghi của 1 bảng.
// App Lark cần quyền đọc Base (bitable:app:readonly hoặc base:record:retrieve) và được thêm vào Base đó.
// Ghi dòng mới (nhà thầu tự đăng ký trong app) cần thêm base:record:create và quyền sửa Base.
package lark

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Client struct {
	api, appID, secret string
	wiki, table        string
	http               *http.Client

	mu       sync.Mutex
	token    string
	tokenExp time.Time
	appToken string // mã Base (đổi từ trang wiki 1 lần)
}

// New: thiếu app id / secret thì trả nil (tắt). base: mã Base (link /base/<mã>); có thì không cần đổi từ trang wiki
// (app không cần quyền đọc Wiki), trống thì đổi từ wiki.
func New(api, appID, secret, wiki, base, table string) *Client {
	if strings.TrimSpace(appID) == "" || strings.TrimSpace(secret) == "" || (wiki == "" && base == "") || table == "" {
		return nil
	}
	return &Client{api: strings.TrimRight(api, "/"), appID: strings.TrimSpace(appID), secret: strings.TrimSpace(secret),
		wiki: wiki, table: table, appToken: strings.TrimSpace(base), http: &http.Client{Timeout: 30 * time.Second}}
}

type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func (c *Client) do(ctx context.Context, method, path string, body any, auth bool, out any) error {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.api+"/open-apis"+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if auth {
		tok, err := c.tenantToken(ctx)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var raw json.RawMessage
	if err := json.NewDecoder(res.Body).Decode(&raw); err != nil {
		return fmt.Errorf("lark %s: HTTP %d", path, res.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return err
		}
	}
	var e envelope
	_ = json.Unmarshal(raw, &e)
	if e.Code != 0 {
		return fmt.Errorf("lark %s: mã %d %s", path, e.Code, e.Msg)
	}
	return nil
}

func (c *Client) tenantToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.token != "" && time.Now().Before(c.tokenExp) {
		t := c.token
		c.mu.Unlock()
		return t, nil
	}
	c.mu.Unlock()
	var r struct {
		Code   int    `json:"code"`
		Msg    string `json:"msg"`
		Token  string `json:"tenant_access_token"`
		Expire int    `json:"expire"`
	}
	if err := c.do(ctx, http.MethodPost, "/auth/v3/tenant_access_token/internal", map[string]string{"app_id": c.appID, "app_secret": c.secret}, false, &r); err != nil {
		return "", err
	}
	if r.Token == "" {
		return "", errors.New("lark: không lấy được tenant token (kiểm tra LARK_APP_ID / LARK_APP_SECRET)")
	}
	c.mu.Lock()
	c.token, c.tokenExp = r.Token, time.Now().Add(time.Duration(max(r.Expire-300, 60))*time.Second)
	c.mu.Unlock()
	return r.Token, nil
}

// base: mã Base của trang wiki.
func (c *Client) base(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.appToken != "" {
		t := c.appToken
		c.mu.Unlock()
		return t, nil
	}
	c.mu.Unlock()
	var r struct {
		Data struct {
			Node struct {
				ObjToken string `json:"obj_token"`
				ObjType  string `json:"obj_type"`
			} `json:"node"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/wiki/v2/spaces/get_node?token="+url.QueryEscape(c.wiki), nil, true, &r); err != nil {
		return "", err
	}
	if r.Data.Node.ObjToken == "" {
		return "", errors.New("lark: trang wiki không phải Base, hoặc app chưa được thêm vào Base")
	}
	c.mu.Lock()
	c.appToken = r.Data.Node.ObjToken
	c.mu.Unlock()
	return r.Data.Node.ObjToken, nil
}

// Record: 1 dòng của bảng: tên cột -> giá trị (Lark trả nhiều dạng: chữ, mảng {text}, số, đúng / sai).
type Record struct {
	ID     string         `json:"record_id"`
	Fields map[string]any `json:"fields"`
}

// Records: toàn bộ dòng của bảng.
func (c *Client) Records(ctx context.Context) ([]Record, error) {
	app, err := c.base(ctx)
	if err != nil {
		return nil, err
	}
	out := []Record{}
	page := ""
	for i := 0; i < 50; i++ { // tối đa 25.000 dòng
		q := url.Values{"page_size": {"500"}}
		if page != "" {
			q.Set("page_token", page)
		}
		var r struct {
			Data struct {
				Items     []Record `json:"items"`
				HasMore   bool     `json:"has_more"`
				PageToken string   `json:"page_token"`
			} `json:"data"`
		}
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/bitable/v1/apps/%s/tables/%s/records?%s", app, c.table, q.Encode()), nil, true, &r); err != nil {
			return nil, err
		}
		out = append(out, r.Data.Items...)
		if !r.Data.HasMore || r.Data.PageToken == "" {
			break
		}
		page = r.Data.PageToken
	}
	return out, nil
}

// Field: 1 cột của bảng. Type theo Lark: 1 chữ, 2 số, 3 chọn 1, 4 chọn nhiều, 7 ô tích, 13 SĐT...
type Field struct {
	Name     string `json:"field_name"`
	Type     int    `json:"type"`
	Property struct {
		Options []struct {
			Name string `json:"name"`
		} `json:"options"`
	} `json:"property"`
}

// Options: tên các lựa chọn của cột chọn 1 / chọn nhiều.
func (f Field) Options() []string {
	out := make([]string, 0, len(f.Property.Options))
	for _, o := range f.Property.Options {
		out = append(out, o.Name)
	}
	return out
}

// Fields: các cột của bảng (cần quyền đọc Base).
func (c *Client) Fields(ctx context.Context) ([]Field, error) {
	app, err := c.base(ctx)
	if err != nil {
		return nil, err
	}
	var r struct {
		Data struct {
			Items []Field `json:"items"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/bitable/v1/apps/%s/tables/%s/fields?page_size=100", app, c.table), nil, true, &r); err != nil {
		return nil, err
	}
	return r.Data.Items, nil
}

// AddRecord: thêm 1 dòng (tên cột -> giá trị). Cần quyền base:record:create và app có quyền sửa Base. Trả mã dòng.
func (c *Client) AddRecord(ctx context.Context, fields map[string]any) (string, error) {
	app, err := c.base(ctx)
	if err != nil {
		return "", err
	}
	var r struct {
		Data struct {
			Record Record `json:"record"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/bitable/v1/apps/%s/tables/%s/records", app, c.table), map[string]any{"fields": fields}, true, &r); err != nil {
		return "", err
	}
	return r.Data.Record.ID, nil
}

// MaxBatch: số dòng tối đa mỗi lần ghi nhiều dòng của Lark.
const MaxBatch = 500

// AddRecords: thêm nhiều dòng (tối đa MaxBatch). Cần base:record:create và quyền sửa Base.
func (c *Client) AddRecords(ctx context.Context, rows []map[string]any) error {
	return c.batch(ctx, "batch_create", rows, nil)
}

// UpdateRecords: sửa nhiều dòng theo mã dòng (tối đa MaxBatch); chỉ đổi các cột có trong fields, cột khác giữ nguyên.
func (c *Client) UpdateRecords(ctx context.Context, rows []Record) error {
	return c.batch(ctx, "batch_update", nil, rows)
}

func (c *Client) batch(ctx context.Context, op string, add []map[string]any, upd []Record) error {
	app, err := c.base(ctx)
	if err != nil {
		return err
	}
	records := make([]map[string]any, 0, len(add)+len(upd))
	for _, f := range add {
		records = append(records, map[string]any{"fields": f})
	}
	for _, r := range upd {
		records = append(records, map[string]any{"record_id": r.ID, "fields": r.Fields})
	}
	if len(records) == 0 {
		return nil
	}
	if len(records) > MaxBatch {
		return fmt.Errorf("lark: %d dòng, tối đa %d mỗi lần", len(records), MaxBatch)
	}
	return c.do(ctx, http.MethodPost, fmt.Sprintf("/bitable/v1/apps/%s/tables/%s/records/%s", app, c.table, op), map[string]any{"records": records}, true, nil)
}

// Text: giá trị 1 ô thành chữ (ô chữ, SĐT, chọn 1, mảng đoạn chữ, số).
func Text(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%f", x), "0"), ".")
	case bool:
		if x {
			return "có"
		}
		return ""
	case []any:
		parts := []string{}
		for _, it := range x {
			switch y := it.(type) {
			case map[string]any:
				for _, k := range []string{"text", "name", "full_address", "value"} {
					if s, ok := y[k].(string); ok && s != "" {
						parts = append(parts, s)
						break
					}
				}
			default:
				if s := Text(y); s != "" {
					parts = append(parts, s)
				}
			}
		}
		return strings.TrimSpace(strings.Join(parts, ""))
	case map[string]any:
		for _, k := range []string{"text", "full_address", "name", "value"} {
			if s, ok := x[k].(string); ok {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// Checked: ô tích (checkbox) đang được tích.
func Checked(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "true" || x == "1"
	}
	return false
}
