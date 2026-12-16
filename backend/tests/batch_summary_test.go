package tests

import (
	"context"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Slide "Khi vào tab phiếu chi hiện ra thông tin tổng quan": GET /api/v1/batches/summary?from=&to=
// đếm phiếu đã chi / đã huỷ, tiền, hồ sơ, CTV theo ngày lập phiếu (giờ Việt Nam), cùng tổng với /batches và /reports.
func TestBatchSummary(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newTestEnv(t)
	a := e.register(t, "CTV A")
	b := e.register(t, "CTV B")
	kt := e.staff(t, model.RoleKetoan)
	kd := e.staff(t, model.RoleKiemDuyet)
	ctv := e.register(t, "CTV C")

	batch := func(ctvID int64, status string, total int64, at string, houses int) {
		t.Helper()
		var id int64
		if err := e.db.QueryRow(ctx, `INSERT INTO batches (ctv_id, status, total, created_at) VALUES ($1, $2, $3, $4::timestamptz)
			RETURNING id`, ctvID, status, total, at).Scan(&id); err != nil {
			t.Fatal(err)
		}
		// phiếu đã huỷ: hồ sơ về chờ thanh toán (batch_id NULL), chỉ còn trong batch_houses
		hs, bid := "da_chi", &id
		if status == model.BatchCanceled {
			hs, bid = "da_duyet", nil
		}
		for range houses {
			var hid int64
			if err := e.db.QueryRow(ctx, `INSERT INTO houses (ctv_id, status, amount, batch_id) VALUES ($1, $2, 1, $3) RETURNING id`,
				ctvID, hs, bid).Scan(&hid); err != nil {
				t.Fatal(err)
			}
			if _, err := e.db.Exec(ctx, `INSERT INTO batch_houses (batch_id, house_id, amount) VALUES ($1, $2, 1)`, id, hid); err != nil {
				t.Fatal(err)
			}
		}
	}
	// 30/11 23:30 giờ VN = 30/11 16:30 UTC: thuộc tháng 11 theo giờ VN
	batch(a.User.ID, model.BatchPaid, 100000, "2026-11-30T23:30:00+07:00", 2)
	batch(a.User.ID, model.BatchPaid, 50000, "2026-12-01T00:10:00+07:00", 1)
	batch(b.User.ID, model.BatchPaid, 70000, "2026-12-05T10:00:00+07:00", 3)
	batch(b.User.ID, model.BatchCanceled, 40000, "2026-12-06T10:00:00+07:00", 2)

	get := func(q string, tok string) service.BatchSummary {
		t.Helper()
		r := e.do(t, http.MethodGet, "/api/v1/batches/summary"+q, tok, nil)
		expectStatus(t, r, http.StatusOK)
		var s service.BatchSummary
		decodeData(t, r, &s)
		return s
	}

	// không lọc: mọi phiếu, tiền đã chi bằng total_paid của /batches
	all := get("", kt.AccessToken)
	if all.Paid != 3 || all.PaidTotal != 220000 || all.Houses != 6 || all.CTVs != 2 || all.Canceled != 1 || all.CanceledTotal != 40000 {
		t.Fatalf("summary all: %+v", all)
	}
	if len(all.Months) != 2 || all.Months[0].Key != "2026-11" || all.Months[0].Total != 100000 ||
		all.Months[1].Key != "2026-12" || all.Months[1].Total != 120000 || all.Months[1].Batches != 2 {
		t.Fatalf("summary months: %+v", all.Months)
	}
	r := e.do(t, http.MethodGet, "/api/v1/batches", kt.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var bl service.BatchList
	decodeData(t, r, &bl)
	if bl.TotalPaid != all.PaidTotal {
		t.Fatalf("total_paid %d != summary %d", bl.TotalPaid, all.PaidTotal)
	}

	// lọc tháng 12 (ngày theo giờ VN, đến hết ngày "to"); ngược from/to vẫn đúng
	for _, q := range []string{"?from=2026-12-01&to=2026-12-31", "?from=2026-12-31&to=2026-12-01"} {
		dec := get(q, kd.AccessToken)
		if dec.From != "2026-12-01" || dec.To != "2026-12-31" || dec.Paid != 2 || dec.PaidTotal != 120000 || dec.Houses != 4 ||
			dec.CTVs != 2 || dec.Canceled != 1 || len(dec.Months) != 1 {
			t.Fatalf("summary %s: %+v", q, dec)
		}
		// cùng số với báo cáo cùng khoảng
		r = e.do(t, http.MethodGet, "/api/v1/reports?from=2026-12-01&to=2026-12-31", kt.AccessToken, nil)
		expectStatus(t, r, http.StatusOK)
		var rep service.Report
		decodeData(t, r, &rep)
		if rep.Total != dec.PaidTotal || rep.Batches != dec.Paid || rep.Houses != dec.Houses {
			t.Fatalf("report %+v != summary %+v", rep, dec)
		}
	}
	// chỉ "to": đến hết 30/11
	if s := get("?to=2026-11-30", kt.AccessToken); s.Paid != 1 || s.PaidTotal != 100000 || s.From != "" {
		t.Fatalf("summary to: %+v", s)
	}
	// ngày sai: bỏ qua, coi như không lọc
	if s := get("?from=abc", kt.AccessToken); s.Paid != 3 || s.From != "" {
		t.Fatalf("summary bad from: %+v", s)
	}
	// khoảng không có phiếu
	if s := get("?from=2025-01-01&to=2025-01-31", kt.AccessToken); s.Paid != 0 || s.PaidTotal != 0 || len(s.Months) != 0 {
		t.Fatalf("summary empty: %+v", s)
	}
	// CTV không xem được
	r = e.do(t, http.MethodGet, "/api/v1/batches/summary", ctv.AccessToken, nil)
	expectStatus(t, r, http.StatusForbidden)
}
