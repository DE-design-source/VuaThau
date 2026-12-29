package service

import (
	"testing"
	"time"

	"vuathau/backend/internal/repository"
)

func TestMatchName(t *testing.T) {
	for in, want := range map[string]string{
		"Hải Mộc":              "haimoc",
		"HẢI MỘC":              "haimoc",
		"Công ty TNHH Hải Mộc": "haimoc",
		"Cty. TNHH  hải-mộc":   "haimoc",
		"Công ty TNHH":         "",
		"An":                   "",
		"0908 111 222":         "",
		"Xây Dựng Phú Quí Xây Dựng Phú Quí": "xaydungphuqui",
	} {
		if got := matchName(in); got != want {
			t.Errorf("matchName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Slide 1 deck Mai: "Hải Mộc" đăng ký form (0 công trình) và "HẢI MỘC" trên ảnh CTV (SĐT khác, 2 công trình) là 1 nhà thầu.
func TestMergeLinkedByName(t *testing.T) {
	now := time.Now()
	regs := []repository.RegContractor{
		{ID: 1, Name: "Hải Mộc", Phone: "0901000001", UpdatedAt: now},
		{ID: 2, Name: "Minh Phát", Phone: "0901000002", UpdatedAt: now},
		{ID: 3, Name: "Công ty Minh Phát", Phone: "0901000003", UpdatedAt: now}, // trùng tên: không tự khớp
	}
	photo := []repository.Contractor{
		{Key: "0909000001", Name: "HẢI MỘC", Phone: "0909000001", Total: 2, Last: now},
		{Key: "0909000002", Name: "MINH PHÁT", Phone: "0909000002", Total: 1, Last: now},
		{Key: "0901000002", Name: "Biển khác", Phone: "0901000002", Total: 1, Last: now}, // trùng SĐT: gộp như cũ
	}
	out, raw, _ := mergeLinked(regs, photo, nil)
	by := map[string]ContractorRow{}
	for _, r := range out {
		by[r.Key] = r
	}
	hm := by["0901000001"]
	if hm.Total != 2 || len(hm.Merged) != 1 || hm.Merged[0].By != "ten" || hm.Merged[0].Key != "0909000001" {
		t.Fatalf("Hải Mộc chưa gộp theo tên: %+v", hm)
	}
	if _, split := by["0909000001"]; split {
		t.Fatal("HẢI MỘC còn tách dòng riêng")
	}
	if len(raw["0901000001"]) != 1 {
		t.Fatalf("công trình của nhóm ảnh phải về dòng Hải Mộc: %v", raw)
	}
	if r, ok := by["0909000002"]; !ok || r.Total != 1 || len(by["0901000002"].Merged) != 0 {
		t.Fatalf("tên trùng 2 nhà thầu đăng ký không được tự khớp: %+v", by)
	}

	// admin tách HẢI MỘC ra, rồi gộp MINH PHÁT (ảnh) vào Công ty Minh Phát
	links := map[string]string{"0909000001": "0909000001", "0909000002": "0901000003"}
	out, _, _ = mergeLinked(regs, photo, links)
	by = map[string]ContractorRow{}
	for _, r := range out {
		by[r.Key] = r
	}
	if by["0901000001"].Total != 0 || by["0909000001"].Total != 2 {
		t.Fatalf("đã tách mà vẫn gộp: %+v", by)
	}
	mp := by["0901000003"]
	if mp.Total != 1 || len(mp.Merged) != 1 || mp.Merged[0].By != "tay" {
		t.Fatalf("gộp tay chưa đúng: %+v", mp)
	}
	if _, ok := by["0909000002"]; ok {
		t.Fatal("dòng đã gộp tay còn hiện riêng")
	}

	// đích không còn: bỏ qua link
	out, _, _ = mergeLinked(regs, photo, map[string]string{"0909000002": "0999999999"})
	found := false
	for _, r := range out {
		found = found || r.Key == "0909000002"
	}
	if !found {
		t.Fatal("link tới nhà thầu không còn làm mất dòng")
	}
}

// Slide 29/12/2026: nhãn Đã thẩm định chỉ khi có ít nhất 1 công trình đã được thẩm định viên chấm (cả dòng từ ảnh
// CTV lẫn dòng đăng ký có gộp ảnh đó). Tích Xác minh trên form Lark (cấp tài khoản) không còn ra nhãn.
func TestMergeLinkedAppraisedVerified(t *testing.T) {
	now := time.Now()
	regs := []repository.RegContractor{{ID: 1, Name: "Hải Mộc", Phone: "0901000001", UpdatedAt: now},
		{ID: 2, Name: "Tân Phú", Phone: "0901000005", Verified: true, UpdatedAt: now}}
	photo := []repository.Contractor{
		{Key: "0901000001", Name: "HẢI MỘC", Phone: "0901000001", Total: 1, Last: now, Appraised: true},
		{Key: "0909000002", Name: "Minh Phát", Phone: "0909000002", Total: 1, Last: now, Appraised: true},
		{Key: "0909000003", Name: "An Khang", Phone: "0909000003", Total: 1, Last: now},
	}
	out, _, _ := mergeLinked(regs, photo, nil)
	by := map[string]string{}
	for _, r := range out {
		by[r.Key] = r.Status
	}
	if by["0901000001"] != NTVerified || by["0909000002"] != NTVerified {
		t.Fatalf("nhà thầu đã thẩm định phải Đã thẩm định: %v", by)
	}
	if by["0901000005"] != NTUnverified {
		t.Fatalf("tích Xác minh Lark mà chưa có công trình thẩm định: %v", by["0901000005"])
	}
	if by["0909000003"] != NTFromPhoto {
		t.Fatalf("chưa thẩm định giữ nguyên: %v", by)
	}
}
