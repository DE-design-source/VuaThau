package ai

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParseCovers(t *testing.T) {
	got, err := parseCovers(`{"scores":[{"index":1,"cover":12},{"index":0,"cover":3},{"index":9,"cover":5}]}`, 2)
	if err != nil || !slices.Equal(got, []int{3, 10}) {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := parseCovers(`{"scores":[{"index":0,"cover":3}]}`, 2); !errors.Is(err, ErrCoverMissing) {
		t.Fatal("thiếu điểm 1 ảnh phải báo lỗi")
	}
}

// Ghép coverGuide vào prompt bằng Sprintf: không được lẫn dấu % hay mất phần nào.
func TestPromptHasCoverGuide(t *testing.T) {
	if !strings.Contains(prompt, coverGuide) || strings.Contains(prompt, "%!") {
		t.Fatal("prompt đọc ảnh thiếu tiêu chí ảnh đại diện hoặc hỏng định dạng")
	}
}
