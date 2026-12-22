package tests

import (
	"bytes"
	"context"
	"fmt"
	"image/jpeg"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"vuathau/backend/internal/model"
)

// reencode: cùng nội dung nhìn thấy nhưng khác byte (như ảnh lưu lại từ Zalo / Messenger).
func reencode(t *testing.T, b []byte) []byte {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 75}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func waitAI(t *testing.T, e *testEnv, hid int64) string {
	t.Helper()
	var state string
	deadline := time.Now().Add(20 * time.Second)
	for {
		if err := e.db.QueryRow(context.Background(), `SELECT ai_state FROM houses WHERE id = $1`, hid).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state == model.AIDone || state == model.AIFailed || time.Now().After(deadline) {
			return state
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Ảnh trùng ảnh đã nộp: không gửi AI đọc (đỡ tốn tiền), chỉ báo trùng.
func TestAIBoQuaAnhTrung(t *testing.T) {
	t.Parallel()
	fa := &fakeAI{}
	e := newTestEnv(t, func(s *envSettings) { s.ai = fa })
	first := e.register(t, "CTV nộp trước")
	second := e.register(t, "CTV nộp ảnh trùng")

	files := make([][]byte, 5)
	for i := range files {
		files[i] = bigPhoto(t, 9300+uint64(i))
	}
	r := e.upload(t, "/api/v1/houses", first.AccessToken, "files", files, map[string]string{"meta": cameraMeta(5, 10.51)})
	expectStatus(t, r, http.StatusCreated)
	var up uploadRes
	decodeData(t, r, &up)
	if st := waitAI(t, e, *up.HouseID); st != model.AIDone {
		t.Fatalf("hồ sơ đầu: AI %q", st)
	}
	firstHouse := *up.HouseID

	fa.mu.Lock()
	sent := len(fa.sizes)
	fa.mu.Unlock()

	copies := make([][]byte, len(files))
	for i, f := range files {
		copies[i] = reencode(t, f)
	}
	// kiểm 1 ảnh trùng lúc chọn: không gọi AI, chỉ báo trùng
	r = e.upload(t, "/api/v1/photos/check", second.AccessToken, "file", copies[:1], nil)
	expectStatus(t, r, http.StatusOK)
	var c struct {
		Problems []string `json:"problems"`
		AI       bool     `json:"ai"`
	}
	decodeData(t, r, &c)
	want := []string{fmt.Sprintf("Trùng ảnh đã nộp (hồ sơ HS-%05d)", firstHouse)}
	if c.AI || !slices.Equal(c.Problems, want) {
		t.Fatalf("kiểm ảnh trùng: ai=%v, lỗi %v", c.AI, c.Problems)
	}

	r = e.upload(t, "/api/v1/houses", second.AccessToken, "files", copies, map[string]string{"meta": cameraMeta(len(copies), 10.52)})
	expectStatus(t, r, http.StatusCreated)
	decodeData(t, r, &up)
	if st := waitAI(t, e, *up.HouseID); st != model.AIDone {
		t.Fatalf("hồ sơ ảnh trùng: AI %q", st)
	}
	fa.mu.Lock()
	extra := len(fa.sizes) - sent
	fa.mu.Unlock()
	if extra != 0 {
		t.Fatalf("AI vẫn nhận %d ảnh trùng", extra)
	}

	var d struct {
		Photos []struct {
			Problems []string `json:"problems"`
		} `json:"photos"`
	}
	decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", *up.HouseID), second.AccessToken, nil), &d)
	if len(d.Photos) != len(copies) {
		t.Fatalf("nhận %d ảnh", len(d.Photos))
	}
	for i, p := range d.Photos {
		if !slices.Equal(p.Problems, want) {
			t.Fatalf("ảnh %d: lỗi %s", i+1, strings.Join(p.Problems, "; "))
		}
	}
}
