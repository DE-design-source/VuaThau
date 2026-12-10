package service

import (
	"testing"

	"vuathau/backend/internal/repository"
)

func TestPivotFlowPeriods(t *testing.T) {
	got := pivotFlowPeriods([]repository.FlowCount{
		{Key: "2026-12-01", Action: ActSubmit, N: 4},
		{Key: "2026-12-02", Action: ActApprove, N: 10},
		{Key: "2026-12-01", Action: ActApprove, N: 3},
		{Key: "2026-12-01", Action: ActReject, N: 2},
		{Key: "2026-12-02", Action: ActReturn, N: 1},
		{Key: "2026-12-02", Action: "Ghi chú", N: 9}, // thao tác khác: bỏ qua
	})
	want := []FlowPeriod{
		{Key: "2026-12-02", Flow: Flow{Approved: 10, Returned: 1}},
		{Key: "2026-12-01", Flow: Flow{Submitted: 4, Approved: 3, Rejected: 2}},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %+v, muốn %+v", i, got[i], want[i])
		}
	}
	if out := pivotFlowPeriods(nil); out == nil || len(out) != 0 {
		t.Errorf("rỗng phải là [] (JSON), được %#v", out)
	}
}

func TestPivotFlowCTVs(t *testing.T) {
	a, b := int64(1), int64(2)
	got := pivotFlowCTVs([]repository.FlowCTVCount{
		{CTVID: &a, Name: "An", Action: ActSubmit, N: 1},
		{CTVID: &b, Name: "Bình", Action: ActApprove, N: 5},
		{CTVID: &a, Name: "An", Action: ActReject, N: 1},
		{CTVID: &b, Name: "Bình", Action: ActReject, N: 2},
	})
	if len(got) != 2 || got[0].Name != "Bình" || got[0].Approved != 5 || got[0].Rejected != 2 ||
		got[1].Name != "An" || got[1].Submitted != 1 || got[1].Rejected != 1 {
		t.Fatalf("got %+v", got)
	}
}
