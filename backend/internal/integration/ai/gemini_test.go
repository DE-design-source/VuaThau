package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func geminiServer(t *testing.T, status int, reply string, check func(r *http.Request, body map[string]any)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("thân yêu cầu không phải JSON: %v", err)
		}
		if check != nil {
			check(r, body)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestNewGeminiTatKhiKhongCoKey(t *testing.T) {
	if NewGemini(" ", "gemini-3.8-flash", "").Enabled() {
		t.Fatal("không có key thì phải tắt AI")
	}
}

func TestGeminiReadPhotos(t *testing.T) {
	reply := `{"candidates":[{"content":{"parts":[{"text":"{\"photos\":[{\"index\":0,\"time\":\"2026-12-02 09:15\",\"address\":\"12 Lê Lợi\",\"lat\":0,\"lng\":0,\"is_site\":true,\"inside\":false,\"cover\":7}],"},{"text":"\"contractor_name\":\"CÔNG TY A\",\"contractor_phone\":\"0909123456\",\"floors\":3,\"stage\":\"\"}"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5},"modelVersion":"gemini-3.8-flash"}`
	base := geminiServer(t, http.StatusOK, reply, func(r *http.Request, body map[string]any) {
		if r.URL.Path != "/models/gemini-3.8-flash:generateContent" {
			t.Errorf("đường dẫn %q", r.URL.Path)
		}
		if r.Header.Get("x-goog-api-key") != "khoa-thu" {
			t.Error("thiếu khoá trong header")
		}
		if strings.Contains(r.URL.RawQuery, "khoa-thu") {
			t.Error("không được đặt khoá trên URL")
		}
		parts := body["contents"].([]any)[0].(map[string]any)["parts"].([]any)
		if len(parts) != 3 || parts[0].(map[string]any)["inlineData"] == nil {
			t.Errorf("phải gửi 2 ảnh + 1 câu lệnh, nhận %d phần", len(parts))
		}
		sys := body["systemInstruction"].(map[string]any)["parts"].([]any)
		if len(sys) != 2 || !strings.Contains(sys[1].(map[string]any)["text"].(string), "không lấy số hotline") {
			t.Errorf("thiếu quy tắc admin: %v", sys)
		}
		gen := body["generationConfig"].(map[string]any)
		if gen["responseMimeType"] != "application/json" || gen["responseJsonSchema"] == nil {
			t.Errorf("thiếu schema JSON: %v", gen)
		}
	})
	r := NewGemini("khoa-thu", "models/gemini-3.8-flash", base)
	ctx := WithRules(context.Background(), "không lấy số hotline")
	got, err := r.ReadPhotos(ctx, [][]byte{{1}, {2}})
	if err != nil {
		t.Fatal(err)
	}
	if got.ContractorName != "CÔNG TY A" || got.ContractorPhone != "0909123456" || got.Floors != 3 || len(got.Photos) != 1 || !got.Photos[0].IsSite {
		t.Fatalf("kết quả sai: %+v", got)
	}
}

func TestGeminiLoi(t *testing.T) {
	cases := []struct {
		name, reply, want string
		status            int
	}{
		{"giới hạn tốc độ", `{"error":{"code":429,"message":"quota","status":"RESOURCE_EXHAUSTED"}}`, "giới hạn tốc độ", http.StatusTooManyRequests},
		{"khoá sai", `{"error":{"code":400,"message":"API key not valid","status":"INVALID_ARGUMENT"}}`, "AI lỗi 400", http.StatusBadRequest},
		{"bị chặn", `{"promptFeedback":{"blockReason":"SAFETY"}}`, "từ chối", http.StatusOK},
		{"dừng giữa chừng", `{"candidates":[{"content":{"parts":[{"text":"{"}]},"finishReason":"MAX_TOKENS"}]}`, "AI dừng", http.StatusOK},
		{"JSON hỏng", `{"candidates":[{"content":{"parts":[{"text":"không phải json"}]},"finishReason":"STOP"}]}`, "không đọc được", http.StatusOK},
		{"không có nội dung", `{"candidates":[]}`, "không trả nội dung", http.StatusOK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := NewGemini("k", "gemini-3.8-flash", geminiServer(t, c.status, c.reply, nil))
			if _, err := r.ReadPhotos(context.Background(), [][]byte{{1}}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("lỗi %v, muốn chứa %q", err, c.want)
			}
		})
	}
}

type fakeComparer struct{ calls int }

func (f *fakeComparer) SameSite(context.Context, [][]byte, [][]byte) (*SameSite, error) {
	f.calls++
	return &SameSite{Same: true, Confidence: 0.9}, nil
}

func TestGeminiVanSoCongTrinhBangClaude(t *testing.T) {
	g := NewGemini("k", "gemini-3.8-flash", "http://127.0.0.1:1")
	if _, ok := WithComparer(g, nil).(Comparer); ok {
		t.Fatal("không có bộ so thì không được nhận là Comparer")
	}
	fc := &fakeComparer{}
	r := WithComparer(g, fc)
	cmp, ok := r.(Comparer)
	if !ok || !r.Enabled() {
		t.Fatal("phải vừa đọc ảnh bằng Gemini vừa so công trình được")
	}
	if s, err := cmp.SameSite(context.Background(), nil, nil); err != nil || !s.Same || fc.calls != 1 {
		t.Fatalf("so công trình: %+v, %v, %d lượt", s, err, fc.calls)
	}
	if _, isClaude := New(false, "", "").(Comparer); isClaude {
		t.Fatal("AI tắt thì không có bộ so")
	}
}

func TestGeminiKhongAnhKhongGoi(t *testing.T) {
	r := NewGemini("k", "gemini-3.8-flash", "http://127.0.0.1:1")
	if got, err := r.ReadPhotos(context.Background(), nil); err != nil || got == nil {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestGeminiTranscribe(t *testing.T) {
	reply := `{"candidates":[{"content":{"parts":[{"text":" Tường xây thẳng, "},{"text":"bê tông còn rỗ ở cột tầng 2. "}]},"finishReason":"STOP"}]}`
	base := geminiServer(t, http.StatusOK, reply, func(r *http.Request, body map[string]any) {
		parts := body["contents"].([]any)[0].(map[string]any)["parts"].([]any)
		in, _ := parts[0].(map[string]any)["inlineData"].(map[string]any)
		if in == nil || in["mimeType"] != "audio/webm" || in["data"] != "YWJj" {
			t.Errorf("phải gửi đoạn ghi âm đúng loại: %v", parts[0])
		}
		if body["generationConfig"] != nil {
			t.Error("chép lời trả chữ thường, không dùng schema JSON")
		}
	})
	tr, ok := NewGemini("khoa-thu", "gemini-3.8-flash", base).(Transcriber)
	if !ok {
		t.Fatal("Gemini phải chép lời được")
	}
	got, err := tr.Transcribe(context.Background(), []byte("abc"), "audio/webm")
	if err != nil {
		t.Fatal(err)
	}
	if got != "Tường xây thẳng, bê tông còn rỗ ở cột tầng 2." {
		t.Errorf("chữ chép lời %q", got)
	}
}

func TestGeminiTranscribeLoi(t *testing.T) {
	base := geminiServer(t, http.StatusBadRequest, `{"error":{"code":400,"message":"bad audio"}}`, nil)
	tr := NewGemini("khoa-thu", "gemini-3.8-flash", base).(Transcriber)
	if _, err := tr.Transcribe(context.Background(), []byte("abc"), "audio/webm"); err == nil || !strings.Contains(err.Error(), "bad audio") {
		t.Errorf("phải báo lỗi AI, nhận %v", err)
	}
}
