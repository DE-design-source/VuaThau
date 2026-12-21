// Package fcm: gửi tin dữ liệu ngầm qua Firebase Cloud Messaging (HTTP v1) để biết máy còn cài app không.
// Đăng nhập Google bằng khoá service account (tự ký JWT RS256, chỉ dùng thư viện chuẩn).
package fcm

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	scope      = "https://www.googleapis.com/auth/firebase.messaging"
	defaultAPI = "https://fcm.googleapis.com"
	defaultTok = "https://oauth2.googleapis.com/token"
)

// ErrUnregistered: mã Firebase của máy không còn dùng được (app đã bị gỡ, hoặc mã sai).
var ErrUnregistered = errors.New("fcm: máy không còn nhận tin (đã gỡ app)")

// Client gửi tin FCM bằng 1 service account.
type Client struct {
	email, project, tokenURL, api string
	key                           *rsa.PrivateKey
	http                          *http.Client
	now                           func() time.Time

	mu     sync.Mutex
	access string
	expiry time.Time
}

type credentials struct {
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	ProjectID   string `json:"project_id"`
	TokenURI    string `json:"token_uri"`
}

// Load đọc file JSON khoá service account (FCM_CREDENTIALS).
func Load(path string) (*Client, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("fcm: đọc khoá: %w", err)
	}
	return Parse(b)
}

// Parse dựng Client từ nội dung JSON khoá service account.
func Parse(b []byte) (*Client, error) {
	var c credentials
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, errors.New("fcm: file khoá không phải JSON service account")
	}
	if c.ClientEmail == "" || c.PrivateKey == "" || c.ProjectID == "" {
		return nil, errors.New("fcm: file khoá thiếu client_email, private_key hoặc project_id")
	}
	key, err := parseKey(c.PrivateKey)
	if err != nil {
		return nil, err
	}
	if c.TokenURI == "" {
		c.TokenURI = defaultTok
	}
	return &Client{email: c.ClientEmail, project: c.ProjectID, tokenURL: c.TokenURI, api: defaultAPI, key: key,
		http: &http.Client{Timeout: 20 * time.Second}, now: time.Now}, nil
}

// WithAPI đổi địa chỉ máy chủ FCM (test).
func (c *Client) WithAPI(base string) *Client {
	c.api = strings.TrimRight(base, "/")
	return c
}

// Project: mã dự án Firebase.
func (c *Client) Project() string { return c.project }

func parseKey(s string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(s))
	if block == nil {
		return nil, errors.New("fcm: private_key không phải PEM")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rk, ok := k.(*rsa.PrivateKey); ok {
			return rk, nil
		}
		return nil, errors.New("fcm: private_key không phải khoá RSA")
	}
	if rk, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return rk, nil
	}
	return nil, errors.New("fcm: không đọc được private_key")
}

// signJWT: lời xin access token (RFC 7523) ký RS256.
func (c *Client) signJWT(now time.Time) (string, error) {
	enc := base64.RawURLEncoding
	head, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{"iss": c.email, "scope": scope, "aud": c.tokenURL,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix()})
	unsigned := enc.EncodeToString(head) + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return unsigned + "." + enc.EncodeToString(sig), nil
}

// token: access token còn hạn, hết (hoặc còn dưới 2 phút) thì xin mới.
func (c *Client) token(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if c.access != "" && now.Before(c.expiry.Add(-2*time.Minute)) {
		return c.access, nil
	}
	assertion, err := c.signJWT(now)
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("fcm: xin access token: %w", err)
	}
	defer res.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if res.StatusCode != http.StatusOK || json.Unmarshal(raw, &out) != nil || out.AccessToken == "" {
		return "", fmt.Errorf("fcm: xin access token: HTTP %d %.200s", res.StatusCode, raw)
	}
	if out.ExpiresIn <= 0 {
		out.ExpiresIn = 3600
	}
	c.access, c.expiry = out.AccessToken, now.Add(time.Duration(out.ExpiresIn)*time.Second)
	return c.access, nil
}

func (c *Client) dropToken() {
	c.mu.Lock()
	c.access = ""
	c.mu.Unlock()
}

// Ping gửi tin dữ liệu ngầm {type: ping} tới máy có mã token. Mã không còn dùng được: ErrUnregistered.
func (c *Client) Ping(ctx context.Context, token string) error {
	return c.send(ctx, map[string]any{"token": token, "data": map[string]string{"type": "ping"},
		"android": map[string]string{"priority": "normal"}})
}

// Notify gửi thông báo hiện trên máy (tiêu đề + nội dung), kèm data {type: kind}. Mã không còn dùng được: ErrUnregistered.
func (c *Client) Notify(ctx context.Context, token, kind, title, text string) error {
	return c.send(ctx, map[string]any{"token": token, "notification": map[string]string{"title": title, "body": text},
		"data": map[string]string{"type": kind}, "android": map[string]string{"priority": "high"}})
}

func (c *Client) send(ctx context.Context, msg map[string]any) error {
	body, _ := json.Marshal(map[string]any{"message": msg})
	for try := 0; ; try++ {
		access, err := c.token(ctx)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.api+"/v1/projects/"+url.PathEscape(c.project)+"/messages:send",
			bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("Authorization", "Bearer "+access)
		res, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("fcm: gửi tin: %w", err)
		}
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
		res.Body.Close()
		if res.StatusCode == http.StatusUnauthorized && try == 0 { // access token bị thu hồi: xin lại 1 lần
			c.dropToken()
			continue
		}
		return sendError(res.StatusCode, raw)
	}
}

// sendError đọc câu trả lời của FCM: nil khi gửi được, ErrUnregistered khi máy đã gỡ app / mã sai.
func sendError(status int, raw []byte) error {
	if status >= 200 && status < 300 {
		return nil
	}
	var out struct {
		Error struct {
			Status  string `json:"status"`
			Message string `json:"message"`
			Details []struct {
				ErrorCode       string `json:"errorCode"`
				FieldViolations []struct {
					Field string `json:"field"`
				} `json:"fieldViolations"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &out)
	e := out.Error
	codes, aboutToken := []string{e.Status}, strings.Contains(strings.ToLower(e.Message), "token")
	for _, d := range e.Details {
		codes = append(codes, d.ErrorCode)
		for _, f := range d.FieldViolations {
			aboutToken = aboutToken || strings.Contains(strings.ToLower(f.Field), "token")
		}
	}
	has := func(code string) bool {
		for _, c := range codes {
			if c == code {
				return true
			}
		}
		return false
	}
	switch {
	case has("UNREGISTERED"): // 404 không kèm mã này (vd sai project_id) không phải máy đã gỡ app
		return fmt.Errorf("%w (HTTP %d)", ErrUnregistered, status)
	case status == http.StatusBadRequest && has("INVALID_ARGUMENT") && aboutToken:
		return fmt.Errorf("%w (mã không hợp lệ)", ErrUnregistered)
	}
	if len(raw) > 200 {
		raw = raw[:200]
	}
	return fmt.Errorf("fcm: HTTP %d %s", status, raw)
}
