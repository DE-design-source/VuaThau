package tests

import (
	"net/http"
	"testing"
	"time"

	"vuathau/backend/internal/model"
)

type aiOptionsResp struct {
	Model        string   `json:"model"`
	Timeout      int      `json:"timeout"`
	Retries      int      `json:"retries"`
	Check        bool     `json:"check"`
	CheckWait    int      `json:"check_wait"`
	Models       []string `json:"models"`
	DefaultModel string   `json:"default_model"`
	MaxTimeout   int      `json:"max_timeout"`
}

// Cấu hình AI (góp ý slide 16/12/2026): admin / người kiểm duyệt chọn mô hình, thời gian chờ, số lần thử lại,
// bật / tắt AI kiểm ảnh lúc chụp trên app. Chưa lưu: đúng giá trị cũ; lưu rồi thì AI dùng thật.
func TestAIOptions(t *testing.T) {
	t.Parallel()
	fa := &fakeAI{}
	e := newTestEnv(t, func(s *envSettings) { s.ai = fa })
	admin := e.staff(t, model.RoleAdmin)
	kd := e.staff(t, model.RoleKiemDuyet)
	kt := e.staff(t, model.RoleKetoan)
	ctv := e.register(t, "CTV cấu hình AI")
	const path = "/api/v1/settings/ai-options"

	var g aiOptionsResp
	r := e.do(t, http.MethodGet, path, admin.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &g)
	if g.Model != "" || g.Timeout != 300 || g.Retries != 2 || !g.Check || g.CheckWait != 10 ||
		g.DefaultModel != "claude-opus-5-5" || len(g.Models) != 2 || g.MaxTimeout != 600 {
		t.Fatalf("mặc định phải đúng giá trị cũ: %s", r.Raw)
	}
	var cfg struct {
		AIWait int `json:"ai_wait"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/config", "", nil), &cfg)
	if cfg.AIWait != 300 {
		t.Fatalf("/config ai_wait mặc định %d", cfg.AIWait)
	}

	// chưa lưu: AI không nhận cấu hình (giữ mặc định của Reader)
	expectStatus(t, e.upload(t, "/api/v1/photos/check", ctv.AccessToken, "file", [][]byte{bigPhoto(t, 9910)}, nil), http.StatusOK)
	e.house.Wait()
	fa.mu.Lock()
	if fa.calls != 1 || fa.opts.Retries != -1 || fa.opts.Model != "" || fa.opts.Timeout != 0 {
		t.Fatalf("chưa lưu cấu hình: AI gọi %d lần, nhận %+v", fa.calls, fa.opts)
	}
	fa.mu.Unlock()

	good := map[string]any{"model": "claude-haiku-5-5", "timeout": 60, "retries": 1, "check": false, "check_wait": 5}
	// CTV, kế toán không sửa được
	expectStatus(t, e.do(t, http.MethodGet, path, ctv.AccessToken, nil), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodPut, path, ctv.AccessToken, good), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodPut, path, kt.AccessToken, good), http.StatusForbidden)
	// ngoài giới hạn / mô hình không hỗ trợ: không lưu
	for _, bad := range []map[string]any{
		{"model": "gpt-4o", "timeout": 60, "retries": 1, "check": true, "check_wait": 5},
		{"model": "", "timeout": 10, "retries": 1, "check": true, "check_wait": 5},
		{"model": "", "timeout": 601, "retries": 1, "check": true, "check_wait": 5},
		{"model": "", "timeout": 60, "retries": 6, "check": true, "check_wait": 5},
		{"model": "", "timeout": 60, "retries": -1, "check": true, "check_wait": 5},
		{"model": "", "timeout": 60, "retries": 1, "check": true, "check_wait": 0},
		{"model": "", "timeout": 60, "retries": 1, "check": true, "check_wait": 61},
	} {
		if r := e.do(t, http.MethodPut, path, admin.AccessToken, bad); r.Status != http.StatusBadRequest {
			t.Fatalf("%v: cần 400, nhận %d %s", bad, r.Status, r.Raw)
		}
	}

	// người kiểm duyệt lưu: tắt AI kiểm ảnh lúc chụp
	expectStatus(t, e.do(t, http.MethodPut, path, kd.AccessToken, good), http.StatusOK)
	r = e.do(t, http.MethodGet, path, admin.AccessToken, nil)
	decodeData(t, r, &g)
	if g.Model != "claude-haiku-5-5" || g.Timeout != 60 || g.Retries != 1 || g.Check || g.CheckWait != 5 {
		t.Fatalf("đã lưu: %s", r.Raw)
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/config", "", nil), &cfg)
	if cfg.AIWait != 60 {
		t.Fatalf("/config ai_wait sau khi lưu %d", cfg.AIWait)
	}
	up := e.upload(t, "/api/v1/photos/check", ctv.AccessToken, "file", [][]byte{bigPhoto(t, 9911)}, nil)
	expectStatus(t, up, http.StatusOK)
	e.house.Wait()
	fa.mu.Lock()
	if fa.calls != 1 {
		t.Fatalf("tắt AI kiểm ảnh mà AI vẫn được gọi: %d lần", fa.calls)
	}
	fa.mu.Unlock()

	// bật lại: AI nhận đúng mô hình, thời gian chờ, số lần thử lại
	good["check"] = true
	expectStatus(t, e.do(t, http.MethodPut, path, admin.AccessToken, good), http.StatusOK)
	expectStatus(t, e.upload(t, "/api/v1/photos/check", ctv.AccessToken, "file", [][]byte{bigPhoto(t, 9912)}, nil), http.StatusOK)
	e.house.Wait()
	fa.mu.Lock()
	defer fa.mu.Unlock()
	if fa.calls != 2 || fa.opts.Model != "claude-haiku-5-5" || fa.opts.Timeout != time.Minute || fa.opts.Retries != 1 {
		t.Fatalf("AI gọi %d lần, nhận %+v", fa.calls, fa.opts)
	}

	// chọn đúng mô hình mặc định: lưu là "mặc định" (đổi AI_MODEL thì theo)
	good["model"] = "claude-opus-5-5"
	expectStatus(t, e.do(t, http.MethodPut, path, admin.AccessToken, good), http.StatusOK)
	r = e.do(t, http.MethodGet, path, admin.AccessToken, nil)
	decodeData(t, r, &g)
	if g.Model != "" {
		t.Fatalf("chọn mô hình mặc định: %s", r.Raw)
	}
}
