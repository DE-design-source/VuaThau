package tests

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// 18/12/2026 (slide Mai mục 65 + yêu cầu anh Hưng): admin xem và lập phiếu chi như kế toán.
// Tải file chuyển khoản hàng loạt vẫn chỉ kế toán.
func TestAdminLapPhieuChi(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV Trả")
	admin := e.staff(t, model.RoleAdmin)
	if _, err := e.db.Exec(ctx, `UPDATE users SET bank = 'Vietcombank · 0123456789 · NGUYEN VAN A' WHERE id = $1`, ctv.User.ID); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if _, err := e.db.Exec(ctx, `INSERT INTO houses (ctv_id, status, amount) VALUES ($1, 'da_duyet', 50000)`, ctv.User.ID); err != nil {
			t.Fatal(err)
		}
	}

	r := e.do(t, http.MethodGet, "/api/v1/accounting", admin.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var acc service.Accounting
	decodeData(t, r, &acc)
	if len(acc.Ready) != 1 || acc.Ready[0].CTVID != ctv.User.ID || acc.Total != 250000 {
		t.Fatalf("accounting: %s", r.Raw)
	}

	r = e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID), admin.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var po service.PayoutPage
	decodeData(t, r, &po)
	hids := []int64{}
	for _, h := range po.Rows {
		hids = append(hids, h.ID)
	}
	r = e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID), admin.AccessToken,
		map[string]any{"house_ids": hids, "adjustment_ids": []int64{}, "total": 250000, "ref": "FT-ADMIN-1"})
	expectStatus(t, r, http.StatusCreated)

	r = e.do(t, http.MethodGet, "/api/v1/batches", admin.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var bl service.BatchList
	decodeData(t, r, &bl)
	if len(bl.Rows) != 1 || bl.Rows[0].CTVID == nil || *bl.Rows[0].CTVID != ctv.User.ID || bl.Rows[0].Total != 250000 || bl.Owed.Houses != 0 {
		t.Fatalf("batches: %s", r.Raw)
	}
	var paid int
	if err := e.db.QueryRow(ctx, `SELECT count(*) FROM houses WHERE ctv_id = $1 AND status = 'da_chi'`, ctv.User.ID).Scan(&paid); err != nil {
		t.Fatal(err)
	}
	if paid != 5 {
		t.Fatalf("hồ sơ đã chi = %d, muốn 5", paid)
	}

	expectStatus(t, e.getRaw(t, "/api/v1/accounting/export?format=csv", admin.AccessToken), http.StatusForbidden)
}
