package ai

import (
	"context"
	"errors"
	"testing"
)

type stubReader struct {
	read  *Read
	err   error
	calls int
}

func (s *stubReader) Enabled() bool { return true }

func (s *stubReader) ReadPhotos(context.Context, [][]byte) (*Read, error) {
	s.calls++
	return s.read, s.err
}

func TestWithFallback(t *testing.T) {
	gem := &stubReader{err: errors.New("gemini: HTTP 402 Payment Required")}
	cl := &stubReader{read: &Read{}}
	w := &watch{}
	r := WithFallback(gem, cl, w)
	got, err := r.ReadPhotos(context.Background(), [][]byte{{1}})
	if err != nil || got != cl.read || gem.calls != 1 || cl.calls != 1 {
		t.Fatalf("Gemini lỗi phải đọc bằng Claude: %v %v %d %d", got, err, gem.calls, cl.calls)
	}

	if len(w.failed) != 1 || w.failed[0] != "Gemini" || len(w.worked) != 1 || w.worked[0] != "Claude" {
		t.Fatalf("báo nguồn: %v %v", w.failed, w.worked)
	}

	gem.err, gem.read = nil, &Read{}
	if got, _ := r.ReadPhotos(context.Background(), nil); got != gem.read || cl.calls != 1 {
		t.Fatalf("Gemini đọc được thì không gọi Claude")
	}

	if WithFallback(gem, disabled{}, nil) != Reader(gem) || WithFallback(gem, nil, nil) != Reader(gem) {
		t.Fatalf("không có Claude thì giữ nguyên Gemini")
	}
}

type watch struct{ failed, worked []string }

func (w *watch) Failed(src string, _ error) { w.failed = append(w.failed, src) }
func (w *watch) Worked(src string)          { w.worked = append(w.worked, src) }
