package lark

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWebhookErrors(t *testing.T) {
	if NewWebhook("  ") != nil {
		t.Error("chưa có địa chỉ thì tắt")
	}
	for reply, want := range map[string]string{
		`{"code":0,"msg":"success"}`:                 "",
		`{"code":19024,"msg":"Key Words Not Found"}`: "lark webhook: tin chưa được đăng: mã 19024 Key Words Not Found",
		`<html>`: "lark webhook: HTTP 200",
		`{}`:     "lark webhook: HTTP 200",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, reply) }))
		got := ""
		if err := NewWebhook(srv.URL).SendCard(t.Context(), "x", nil); err != nil {
			got = err.Error()
		}
		srv.Close()
		if got != want {
			t.Errorf("%s: %q, muốn %q", reply, got, want)
		}
	}
	// không kết nối được: lỗi ghi vào nhật ký không được lộ địa chỉ webhook
	err := NewWebhook("http://127.0.0.1:1/hook/bi-mat").SendCard(t.Context(), "x", nil)
	if !errors.Is(err, ErrNotPosted) || strings.Contains(err.Error(), "bi-mat") {
		t.Errorf("lỗi kết nối: %v", err)
	}
	// hết giờ chờ: tin có thể đã vào nhóm, không được coi là chưa đăng
	done := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-done }))
	defer slow.Close()
	defer close(done)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := NewWebhook(slow.URL+"/bi-mat").SendCard(ctx, "x", nil); err == nil || errors.Is(err, ErrNotPosted) || strings.Contains(err.Error(), "bi-mat") {
		t.Errorf("hết giờ: %v", err)
	}
	// chuyển hướng: không gửi gì sang máy khác
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("đã đi theo chuyển hướng: %s", r.Referer())
	}))
	defer other.Close()
	moved := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer moved.Close()
	if err := NewWebhook(moved.URL+"/bi-mat").SendCard(t.Context(), "x", nil); err == nil || err.Error() != "lark webhook: HTTP 307" {
		t.Errorf("chuyển hướng: %v", err)
	}
}
