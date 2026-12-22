package service

import (
	"strings"
	"testing"
	"unicode/utf8"

	"vuathau/backend/internal/model"
)

// Slide 30: câu cảnh báo bị cắt giữa chữ ("chủ đầu tư Trun").
func TestClipCutsAtWordBoundary(t *testing.T) {
	s := "Gần hồ sơ HS-00012, AI so ảnh thấy khác công trình: biển hiệu ghi chủ đầu tư Trung"
	got := clip(s, 80)
	if !strings.HasSuffix(got, "tư…") {
		t.Fatalf("clip = %q, muốn kết thúc bằng %q", got, "tư…")
	}
	if utf8.RuneCountInString(got) > 80 {
		t.Fatalf("clip dài %d > 80", utf8.RuneCountInString(got))
	}
	if clip("ngắn", 80) != "ngắn" {
		t.Fatal("chuỗi ngắn phải giữ nguyên")
	}
}

// Slide 26: ảnh biển báo (đã che SĐT) đứng đầu dải ảnh hàng chờ.
func TestPickThumbsSignFirst(t *testing.T) {
	ps := []model.Photo{{ID: 1}, {ID: 2}, {ID: 3, Masked: 1}, {ID: 4}}
	ids, sign := pickThumbs(ps, 3)
	if len(ids) != 3 || ids[0] != 3 || !sign {
		t.Fatalf("thumbs = %v, sign = %v", ids, sign)
	}
	if ids, sign = pickThumbs(ps[:1], 3); len(ids) != 1 || sign {
		t.Fatalf("1 ảnh: %v %v", ids, sign)
	}
}
