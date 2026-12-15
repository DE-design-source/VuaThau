package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// Loại công trình: chỉ nhận khoá trong model.Kinds; ” (chưa rõ) và không gửi (app cũ) đều được.
func TestKindValidation(t *testing.T) {
	s := func(v string) *string { return &v }
	for _, k := range []*string{nil, s(""), s("nha_pho"), s("khac")} {
		if err := checkKind(model.HouseFields{Kind: k}); err != nil {
			t.Fatalf("kind %v: %v", k, err)
		}
	}
	for _, k := range []string{"nhà phố", "Nha_pho", "villa", " nha_pho"} {
		if err := checkKind(model.HouseFields{Kind: s(k)}); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("kind %q phải bị từ chối: %v", k, err)
		}
	}
	if got := CleanFields(model.HouseFields{Kind: s("biet_thu")}); got.Kind == nil || *got.Kind != "biet_thu" {
		t.Fatalf("CleanFields giữ kind: %+v", got.Kind)
	}
	if got := CleanFields(model.HouseFields{}); got.Kind != nil {
		t.Fatal("không gửi kind: giữ nil (không ghi đè giá trị đang lưu)")
	}
	if got := CleanFields(model.HouseFields{Kind: s("xyz")}); got.Kind != nil {
		t.Fatal("kind sai: bỏ")
	}
}

// Loại công trình chỉ bắt buộc khi app đã có ô này; app cũ không bị khoá nút Gửi duyệt.
func TestChecklistKind(t *testing.T) {
	floors := 3
	h := &model.House{Address: "A", ContractorName: "B", ContractorPhone: "0901234567", Floors: &floors, Stage: model.Stages[0]}
	bad := func(items []CheckItem) []string {
		out := []string{}
		for _, it := range items {
			if !it.OK {
				out = append(out, it.Key)
			}
		}
		return out
	}
	if b := bad(Checklist(h, 9, 5)); len(b) != 0 {
		t.Fatalf("app cũ: %v", b)
	}
	if b := bad(ChecklistFor(h, 9, 5, true)); !slices.Equal(b, []string{"kind"}) {
		t.Fatalf("app mới thiếu loại: %v", b)
	}
	h.Kind, h.Floors = "nha_pho", nil
	if b := bad(ChecklistFor(h, 9, 5, true)); !slices.Equal(b, []string{"floors"}) {
		t.Fatalf("app mới thiếu số tầng: %v", b)
	}
	// nhận ra app mới: có khoá kind trong body, hoặc X-App-Build >= KindAppBuild
	ctx := context.Background()
	if KindAware(ctx, false) || !KindAware(ctx, true) || !KindAware(WithAppBuild(ctx, KindAppBuild), false) ||
		KindAware(WithAppBuild(ctx, KindAppBuild-1), false) {
		t.Fatal("KindAware sai")
	}
}

// found_at: lần chụp sớm nhất của các hồ sơ gộp vào 1 thẻ; at / last_at vẫn là lần gần nhất.
func TestOneCardFoundAt(t *testing.T) {
	d := func(n int) time.Time { return time.Date(2026, 12, n, 9, 0, 0, 0, time.UTC) }
	ps := []repository.MapPoint{{ID: 1, At: d(5)}, {ID: 2, At: d(1)}, {ID: 3, At: d(9)}, {ID: 4, At: d(3)}}
	out := oneCardPerGroup(ps, []int{0, 0, 0, 3}, func(int) bool { return true })
	if len(out) != 2 || out[0].ID != 3 || !out[0].FoundAt.Equal(d(1)) || !out[0].LastAt.Equal(d(9)) || out[0].Captures != 3 {
		t.Fatalf("thẻ gộp: %+v", out)
	}
	if !out[1].FoundAt.Equal(d(3)) {
		t.Fatalf("thẻ 1 hồ sơ: %+v", out[1])
	}
}
