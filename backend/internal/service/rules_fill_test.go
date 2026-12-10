package service

import (
	"testing"
	"time"

	"vuathau/backend/internal/model"
)

// Hồ sơ đã gửi: tuổi ảnh tính tới lúc gửi (trước đây tính tới hôm nay -> hồ sơ cũ hơn 30 ngày thành 0 ảnh đạt, 0đ).
func TestFillForSubmittedHouse(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, VN)
	submitted := now.AddDate(0, 0, -40)
	lat := 10.7
	photo := func(at time.Time) model.Photo {
		return model.Photo{ExifTime: at.In(VN).Format("2006-01-02 15:04"), Lat: &lat}
	}
	ps := func() []model.Photo {
		return []model.Photo{photo(submitted.AddDate(0, 0, -5)), photo(now.Add(-time.Hour))}
	}

	approved := &model.House{Status: model.StatusApproved, SubmittedAt: &submitted}
	if got := fillFor(approved, ps(), now); got != 2 {
		t.Fatalf("hồ sơ đã duyệt: %d ảnh đạt, muốn 2 (ảnh đạt lúc gửi + ảnh admin thêm sau)", got)
	}
	if got := FillProblems(ps(), now); got != 1 {
		t.Fatalf("FillProblems theo hôm nay: %d, muốn 1", got)
	}
	draft := &model.House{Status: model.StatusDraft, SubmittedAt: &submitted}
	if got := fillFor(draft, ps(), now); got != 1 {
		t.Fatalf("hồ sơ nháp vẫn tính theo hôm nay: %d, muốn 1", got)
	}
	noTime := &model.House{Status: model.StatusApproved}
	if got := fillFor(noTime, ps(), now); got != 1 {
		t.Fatalf("chưa có submitted_at: %d, muốn 1 (như cũ)", got)
	}
	future := []model.Photo{photo(now.Add(3 * time.Hour))}
	if got := fillFor(approved, future, now); got != 0 {
		t.Fatalf("ảnh ở tương lai vẫn phải bị loại: %d", got)
	}
}
