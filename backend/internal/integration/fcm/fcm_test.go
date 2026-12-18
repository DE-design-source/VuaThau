package fcm

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeGoogle: máy chủ token + FCM giả. Kiểm chữ ký JWT bằng khoá công khai; trả lỗi theo mã máy.
func fakeGoogle(t *testing.T) (*Client, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	var tokens, sends atomic.Int32
	var tokSrv *httptest.Server
	tokSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		parts := strings.Split(r.PostForm.Get("assertion"), ".")
		if r.PostForm.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || len(parts) != 3 {
			t.Errorf("xin token sai dạng: %v", r.PostForm)
			w.WriteHeader(400)
			return
		}
		sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
		sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
			t.Errorf("chữ ký JWT sai: %v", err)
		}
		var head, claims map[string]any
		h, _ := base64.RawURLEncoding.DecodeString(parts[0])
		c, _ := base64.RawURLEncoding.DecodeString(parts[1])
		_ = json.Unmarshal(h, &head)
		_ = json.Unmarshal(c, &claims)
		if head["alg"] != "RS256" || claims["iss"] != "bot@du-an.iam.gserviceaccount.com" || claims["scope"] != scope ||
			claims["aud"] != tokSrv.URL+"/token" || claims["exp"].(float64)-claims["iat"].(float64) != 3600 {
			t.Errorf("JWT sai: %v %v", head, claims)
		}
		n := tokens.Add(1)
		_, _ = io.WriteString(w, `{"access_token":"at-`+string(rune('0'+n))+`","expires_in":3600,"token_type":"Bearer"}`)
	}))
	t.Cleanup(tokSrv.Close)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sends.Add(1)
		if r.URL.Path != "/v1/projects/du-an/messages:send" {
			t.Errorf("đường gửi sai: %s", r.URL.Path)
		}
		var m struct {
			Message struct {
				Token   string            `json:"token"`
				Data    map[string]string `json:"data"`
				Android struct{ Priority string }
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&m)
		if m.Message.Data["type"] != "ping" || m.Message.Android.Priority != "normal" {
			t.Errorf("tin sai: %+v", m)
		}
		auth := r.Header.Get("Authorization")
		switch m.Message.Token {
		case "het-han":
			if auth == "Bearer at-1" {
				w.WriteHeader(401)
				return
			}
		case "go":
			w.WriteHeader(404)
			_, _ = io.WriteString(w, `{"error":{"code":404,"message":"Requested entity was not found.","status":"NOT_FOUND",
				"details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`)
			return
		case "sai":
			w.WriteHeader(400)
			_, _ = io.WriteString(w, `{"error":{"code":400,"message":"The registration token is not a valid FCM registration token",
				"status":"INVALID_ARGUMENT","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"INVALID_ARGUMENT"}]}}`)
			return
		case "loi":
			w.WriteHeader(503)
			_, _ = io.WriteString(w, `{"error":{"code":503,"status":"UNAVAILABLE"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"name":"projects/du-an/messages/1"}`)
	}))
	t.Cleanup(api.Close)
	creds, _ := json.Marshal(map[string]string{"type": "service_account", "project_id": "du-an", "client_email": "bot@du-an.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": tokSrv.URL + "/token"})
	c, err := Parse(creds)
	if err != nil {
		t.Fatal(err)
	}
	return c.WithAPI(api.URL), &tokens, &sends
}

func TestPing(t *testing.T) {
	c, tokens, sends := fakeGoogle(t)
	now := time.Now()
	c.now = func() time.Time { return now }
	for _, tok := range []string{"ok-1", "ok-2"} {
		if err := c.Ping(t.Context(), tok); err != nil {
			t.Fatalf("%s: %v", tok, err)
		}
	}
	if tokens.Load() != 1 {
		t.Fatalf("access token phải dùng lại, xin %d lần", tokens.Load())
	}
	for _, tok := range []string{"go", "sai"} {
		if err := c.Ping(t.Context(), tok); !errors.Is(err, ErrUnregistered) {
			t.Fatalf("%s: muốn ErrUnregistered, có %v", tok, err)
		}
	}
	if err := c.Ping(t.Context(), "loi"); err == nil || errors.Is(err, ErrUnregistered) {
		t.Fatalf("lỗi máy chủ không phải máy đã gỡ: %v", err)
	}
	// access token bị thu hồi (401): xin lại 1 lần rồi gửi lại
	if err := c.Ping(t.Context(), "het-han"); err != nil || tokens.Load() != 2 {
		t.Fatalf("401: %v, xin token %d lần", err, tokens.Load())
	}
	// gần hết hạn thì xin token mới
	now = now.Add(59 * time.Minute)
	if err := c.Ping(t.Context(), "ok-3"); err != nil || tokens.Load() != 3 {
		t.Fatalf("gần hết hạn: %v, xin token %d lần", err, tokens.Load())
	}
	if sends.Load() != 8 {
		t.Fatalf("số lần gửi: %d", sends.Load())
	}
}

func TestSendError(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		gone   bool
	}{
		{200, `{}`, false},
		{404, `{"error":{"status":"NOT_FOUND"}}`, false},
		{400, `{"error":{"status":"INVALID_ARGUMENT","details":[{"errorCode":"UNREGISTERED"}]}}`, true},
		{400, `{"error":{"status":"INVALID_ARGUMENT","message":"Invalid value","details":[{"fieldViolations":[{"field":"message.token"}]}]}}`, true},
		{400, `{"error":{"status":"INVALID_ARGUMENT","message":"Invalid JSON payload received."}}`, false},
		{403, `{"error":{"status":"PERMISSION_DENIED","details":[{"errorCode":"SENDER_ID_MISMATCH"}]}}`, false},
		{500, `lỗi`, false},
	} {
		err := sendError(c.status, []byte(c.body))
		if errors.Is(err, ErrUnregistered) != c.gone || (c.status == 200) != (err == nil) {
			t.Errorf("%d %s: %v", c.status, c.body, err)
		}
	}
}

func TestParse(t *testing.T) {
	for _, b := range []string{`không phải json`, `{"client_email":"a","project_id":"b"}`,
		`{"client_email":"a","project_id":"b","private_key":"-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"}`} {
		if _, err := Parse([]byte(b)); err == nil {
			t.Errorf("%s: phải lỗi", b)
		}
	}
}
