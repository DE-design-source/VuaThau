package service

import (
	"strings"
	"testing"

	"vuathau/backend/internal/model"
)

// Audit 13: nội dung chuyển khoản không in mã "mess_...": SĐT thật, không có thì mã số CTV.
func TestTransferNoteNoMessCode(t *testing.T) {
	if got := transferNote("0912345678", 7, 5); got != "VUATHAU NGHIEM THU 0912345678 5 HS" {
		t.Errorf("có SĐT: %q", got)
	}
	got := transferNote("", 42, 3)
	if got != "VUATHAU NGHIEM THU CTV42 3 HS" || strings.Contains(got, "mess_") {
		t.Errorf("chưa có SĐT: %q", got)
	}
}

func TestInboxTel(t *testing.T) {
	for in, want := range map[string]string{
		`{"phone":"0933.547.039","name":"A"}`: "0933.547.039",
		`{"name":"A"}`:                        "",
		``:                                    "",
		`not json`:                            "",
	} {
		if got := inboxTel([]byte(in)); got != want {
			t.Errorf("inboxTel(%q) = %q, muốn %q", in, got, want)
		}
	}
}

// Audit 14c, 14d: 1 quy tắc "đủ điều kiện trả ngay" (đủ hồ sơ VÀ tổng > 0) và 1 tổng chờ thanh toán cho mọi trang.
func TestSplitReadyAndOwedSummary(t *testing.T) {
	rows := []model.PayRow{
		{CTVID: 1, Username: "0912345678", HouseCount: 5, Total: 250000},                         // đủ
		{CTVID: 2, Username: "mess_abc", InboxTel: "0933547039", HouseCount: 6, Total: -10000},   // đủ hồ sơ nhưng tổng âm: chưa
		{CTVID: 3, Username: "mess_def", HouseCount: 2, Total: 70000},                            // thiếu hồ sơ
		{CTVID: 4, Username: "0987654321", HouseCount: 5, Total: 0},                              // tổng 0: chưa
	}
	ready, waiting := splitReady(rows, 5)
	if len(ready) != 1 || ready[0].CTVID != 1 || len(waiting) != 3 {
		t.Fatalf("ready=%v waiting=%v", ready, waiting)
	}
	phones := map[int64]string{}
	for _, r := range append(ready, waiting...) {
		phones[r.CTVID] = r.Phone
	}
	if phones[1] != "0912345678" || phones[2] != "0933547039" || phones[3] != "" {
		t.Errorf("phone: %v", phones)
	}
	o := owedSummary(ready, waiting)
	want := OwedSummary{Houses: 18, Amount: 310000, CTVs: 4, ReadyCTVs: 1, ReadyAmount: 250000}
	if o != want {
		t.Errorf("owedSummary = %+v, muốn %+v", o, want)
	}
}

func TestWithBatchPhone(t *testing.T) {
	b := &model.Batch{CTVLogin: "mess_97b882d6f2f7"}
	withBatchPhone(b)
	if b.CTVPhone != "" {
		t.Errorf("mess_ không được hiện: %q", b.CTVPhone)
	}
	b = &model.Batch{CTVLogin: "mess_97b882d6f2f7", CTVInboxTel: "0933.547.039"}
	withBatchPhone(b)
	if b.CTVPhone != "0933547039" {
		t.Errorf("SĐT Messenger: %q", b.CTVPhone)
	}
}
