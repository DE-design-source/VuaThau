package service

import (
	"testing"
	"time"

	"vuathau/backend/internal/repository"
)

func TestActivityOf(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, VN)
	ago := func(d time.Duration) *time.Time { x := now.Add(-d); return &x }
	day := 24 * time.Hour
	for _, c := range []struct {
		last *time.Time
		want string
	}{
		{nil, NTNeverApp},
		{ago(time.Hour), NTActive},
		{ago(7 * day), NTActive},
		{ago(7*day + time.Minute), NTLowUse},
		{ago(30 * day), NTLowUse},
		{ago(31 * day), NTInactive},
	} {
		if got := activityOf(c.last, now); got != c.want {
			t.Errorf("activityOf(%v) = %q, muốn %q", c.last, got, c.want)
		}
	}
}

// Tài khoản app gắn vào dòng cùng SĐT (84xx khớp 0xx); tài khoản chưa có dòng thành dòng mới; lấy mốc mới hơn
// giữa lần mở app và lần ghi nhật ký.
func TestAttachAccounts(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, VN)
	seen, logged := now.Add(-40*24*time.Hour), now.Add(-2*24*time.Hour)
	rows := []ContractorRow{{Key: "0908111222", Name: "Hùng Phát", Status: NTUnverified}, {Key: "0909000000", Name: "Không app"},
		{Key: "0907000000", Name: "Hải Mộc", Merged: []MergedFrom{{Key: "0907111111"}}}}
	accs := []repository.NTContractor{
		{ID: 1, Phone: "84908111222", Company: "Hùng Phát", LastSeen: &seen, LastLog: &logged},
		{ID: 2, Phone: "0908333444", Name: "Chị Lan", CreatedAt: now},
		{ID: 3, Phone: "0907111111", Company: "Hải Mộc"},
	}
	out := attachAccounts(rows, accs, now)
	if len(out) != 4 {
		t.Fatalf("số dòng = %d, muốn 4", len(out))
	}
	by := map[string]ContractorRow{}
	for _, r := range out {
		by[r.Key] = r
	}
	if r := by["0908111222"]; r.Account == nil || r.Account.ID != 1 || r.Activity != NTActive || r.LastActive == nil || !r.LastActive.Equal(logged) {
		t.Fatalf("dòng có form + app: %+v", r)
	}
	if r := by["0908333444"]; r.Account == nil || r.Name != "Chị Lan" || r.Activity != NTNeverApp || r.Status != NTUnverified {
		t.Fatalf("dòng chỉ có tài khoản app: %+v", r)
	}
	if r := by["0907000000"]; r.Account == nil || r.Account.ID != 3 {
		t.Fatalf("tài khoản có SĐT của nhóm ảnh đã gộp: %+v", r)
	}
	if r := by["0909000000"]; r.Account != nil || r.Activity != "" {
		t.Fatalf("dòng không có app: %+v", r)
	}
}
