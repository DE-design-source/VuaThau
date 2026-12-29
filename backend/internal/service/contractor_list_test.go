package service

import (
	"testing"
	"time"

	"vuathau/backend/internal/repository"
)

func TestHasName(t *testing.T) {
	for in, want := range map[string]bool{
		"":                         false,
		"   ":                      false,
		"0908 111 222":             false,
		"+84 908-111-222":          false,
		"Xây Dựng Tư Nhân PHÚ QUÍ": true,
		"Đ":                        true,
	} {
		if got := hasName(in); got != want {
			t.Errorf("hasName(%q) = %v, want %v", in, got, want)
		}
	}
}

// Góp ý #63: dòng chỉ có SĐT không đứng đầu, nhà thầu đã thẩm định / có tên lên trước
// (tích Xác minh Lark không còn tính là Đã thẩm định, slide 29/12/2026).
func TestMergeContractorsOrder(t *testing.T) {
	now := time.Now()
	regs := []repository.RegContractor{ // List xếp mới trước
		{ID: 1, Name: "0901000001", Phone: "0901000001", JoinedAt: now, UpdatedAt: now},                                                          // tên chỉ là SĐT
		{ID: 2, Name: "", Phone: "0901000002", JoinedAt: now, UpdatedAt: now},                                                                    // chưa điền tên
		{ID: 3, Name: "Công ty B", Phone: "0901000003", JoinedAt: now, UpdatedAt: now.Add(-time.Hour)},                                           // chưa xác minh
		{ID: 4, Name: "", Phone: "0901000004", JoinedAt: now, UpdatedAt: now},                                                                    // lần mới chỉ có SĐT...
		{ID: 5, Name: "Công ty A", Phone: "0901000004", Verified: true, JoinedAt: now.Add(-48 * time.Hour), UpdatedAt: now.Add(-48 * time.Hour)}, // ...lần cũ có tên
		{ID: 6, Name: "Công ty C", Phone: "0901000006", Verified: true, Rating: 4, UpdatedAt: now.Add(-72 * time.Hour)},
	}
	photo := []repository.Contractor{
		{Key: "0901000007", Name: "Tổ đội D", Phone: "0901000007", Total: 3, Last: now.Add(-24 * time.Hour)},
		{Key: "0901000002", Name: "Biển Hiệu E", Phone: "0901000002", Total: 1, Last: now.Add(-24 * time.Hour)}, // ảnh có tên: không còn NoName
	}
	out, _, prof := mergeContractors(regs, photo)
	var got []string
	for _, r := range out {
		got = append(got, r.Key)
	}
	want := []string{"0901000006", "0901000007", "0901000002", "0901000003", "0901000004", "0901000001"}
	if len(got) != len(want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
	byKey := map[string]ContractorRow{}
	for _, r := range out {
		byKey[r.Key] = r
	}
	if r := byKey["0901000004"]; r.Name != "Công ty A" || r.NoName || r.Status != NTUnverified || prof["0901000004"].ID != 5 {
		t.Errorf("lần đăng ký có tên phải thắng lần chỉ có SĐT: %+v", r)
	}
	if r := byKey["0901000002"]; r.NoName || r.Name != "Biển Hiệu E" {
		t.Errorf("tên từ ảnh CTV lấp tên trống: %+v", r)
	}
	if r := byKey["0901000001"]; !r.NoName {
		t.Errorf("tên chỉ là SĐT phải là NoName: %+v", r)
	}
}
