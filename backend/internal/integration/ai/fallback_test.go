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
	r := WithFallback(gem, cl)
	got, err := r.ReadPhotos(context.Background(), [][]byte{{1}})
	if err != nil || got != cl.read || gem.calls != 1 || cl.calls != 1 {
		t.Fatalf("Gemini lỗi phải đọc bằng Claude: %v %v %d %d", got, err, gem.calls, cl.calls)
	}

	gem.err, gem.read = nil, &Read{}
	if got, _ := r.ReadPhotos(context.Background(), nil); got != gem.read || cl.calls != 1 {
		t.Fatalf("Gemini đọc được thì không gọi Claude")
	}

	if WithFallback(gem, disabled{}) != Reader(gem) || WithFallback(gem, nil) != Reader(gem) {
		t.Fatalf("không có Claude thì giữ nguyên Gemini")
	}
}
