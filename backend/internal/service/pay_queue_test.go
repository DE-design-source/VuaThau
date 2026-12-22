package service

import (
	"strings"
	"testing"

	"vuathau/backend/internal/model"
)

// Nội dung chuyển khoản (chốt 22/12/2026): cố định, không dấu, không in mã "mess_..." (audit 13), vừa 50 ký tự.
func TestTransferNoteFixed(t *testing.T) {
	if TransferNote != "Vua Thau chuyen khoan nghiem thu cong trinh" || len(TransferNote) > 50 || strings.Contains(TransferNote, "mess_") {
		t.Errorf("nội dung: %q", TransferNote)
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
		{CTVID: 1, Username: "0912345678", HouseCount: 5, Total: 250000},                       // đủ
		{CTVID: 2, Username: "mess_abc", InboxTel: "0933547039", HouseCount: 6, Total: -10000}, // đủ hồ sơ nhưng tổng âm: chưa
		{CTVID: 3, Username: "mess_def", HouseCount: 2, Total: 70000},                          // thiếu hồ sơ
		{CTVID: 4, Username: "0987654321", HouseCount: 5, Total: 0},                            // tổng 0: chưa
	}
	ready, waiting := splitReady(rows, 5, false)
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
