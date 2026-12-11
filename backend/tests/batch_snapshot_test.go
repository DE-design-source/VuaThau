package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/service"
)

// Audit 13: CTV Messenger chưa có SĐT (đăng nhập bằng mã "mess_...") không bị lộ mã ở danh sách trả tiền,
// file chuyển khoản, phiếu chi, báo cáo.
// Audit 14a-e: phiếu chi giữ tài khoản nhận lúc lập; huỷ phiếu vẫn giữ danh sách / số hồ sơ; 1 tổng chờ thanh toán
// cho /houses, /batches, /accounting; số việc của kế toán theo cùng quy tắc; phiếu đã huỷ không nhận biên lai.
func TestBatchSnapshotAndOwedConsistency(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV Messenger")
	ctv2 := e.register(t, "CTV Âm")
	kt := e.staff(t, model.RoleKetoan)
	admin := e.staff(t, model.RoleAdmin)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const oldBank = "Agribank · 1234567899152 · NGUYEN VAN A"
	exec(`UPDATE users SET username = 'mess_testabc123', inbox_info = NULL, bank = $2 WHERE id = $1`, ctv.User.ID, oldBank)
	for range 5 {
		exec(`INSERT INTO houses (ctv_id, status, amount) VALUES ($1, 'da_duyet', 50000)`, ctv.User.ID)
	}
	exec(`INSERT INTO adjustments (ctv_id, amount, note) VALUES ($1, 10000, 'thưởng')`, ctv.User.ID)
	// CTV 2: đủ 5 hồ sơ nhưng bị trừ hết tiền -> chưa đủ điều kiện (trước đây vẫn được đếm ở số việc / tiêu đề)
	for range 5 {
		exec(`INSERT INTO houses (ctv_id, status, amount) VALUES ($1, 'da_duyet', 10000)`, ctv2.User.ID)
	}
	exec(`INSERT INTO adjustments (ctv_id, amount, note) VALUES ($1, -60000, 'trừ')`, ctv2.User.ID)
	const owedAll = 5*50000 + 10000 + 5*10000 - 60000

	// /accounting
	r := e.do(t, http.MethodGet, "/api/v1/accounting", kt.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var acc service.Accounting
	decodeData(t, r, &acc)
	if len(acc.Ready) != 1 || acc.Ready[0].CTVID != ctv.User.ID || acc.Ready[0].Phone != "" || len(acc.Waiting) != 1 ||
		acc.Total != 260000 || acc.Owed.Amount != owedAll || acc.Owed.ReadyAmount != 260000 || acc.Owed.ReadyCTVs != 1 {
		t.Fatalf("accounting: %s", r.Raw)
	}
	// /houses và /batches: cùng tổng chờ thanh toán, cùng số CTV đủ điều kiện
	r = e.do(t, http.MethodGet, "/api/v1/houses", admin.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var ov service.Overview
	decodeData(t, r, &ov)
	if ov.Owed != acc.Owed || ov.ReadyCTVs != 1 {
		t.Fatalf("houses owed %+v != accounting %+v (ready_ctvs %d)", ov.Owed, acc.Owed, ov.ReadyCTVs)
	}
	r = e.do(t, http.MethodGet, "/api/v1/batches", kt.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var bl service.BatchList
	decodeData(t, r, &bl)
	if bl.Owed != acc.Owed {
		t.Fatalf("batches owed %+v != accounting %+v", bl.Owed, acc.Owed)
	}
	// số việc kế toán (badge): cùng quy tắc, CTV tổng <= 0 không tính
	r = e.do(t, http.MethodGet, "/api/v1/me", kt.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var me service.MeResult
	decodeData(t, r, &me)
	if me.Todo != 1 {
		t.Fatalf("todo kế toán = %d, muốn 1", me.Todo)
	}

	// File chuyển khoản: không có "mess_", nội dung CK dùng mã số CTV
	raw := e.getRaw(t, "/api/v1/accounting/export?format=csv", kt.AccessToken)
	if raw.Status != http.StatusOK || strings.Contains(string(raw.Raw), "mess_") ||
		!strings.Contains(string(raw.Raw), fmt.Sprintf("VUATHAU NGHIEM THU CTV%d 5 HS", ctv.User.ID)) {
		t.Fatalf("csv: %d %s", raw.Status, raw.Raw)
	}

	// Trang trả 1 CTV + lập phiếu
	r = e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID), kt.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var po service.PayoutPage
	decodeData(t, r, &po)
	if po.Phone != "" || strings.Contains(po.Memo, "mess_") {
		t.Fatalf("payout: %s", r.Raw)
	}
	hids, aids := []int64{}, []int64{}
	for _, h := range po.Rows {
		hids = append(hids, h.ID)
	}
	for _, a := range po.Adjustments {
		aids = append(aids, a.ID)
	}
	r = e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID), kt.AccessToken,
		map[string]any{"house_ids": hids, "adjustment_ids": aids})
	expectStatus(t, r, http.StatusCreated)
	var paid struct {
		BatchID int64 `json:"batch_id"`
	}
	decodeData(t, r, &paid)

	// CTV đổi ngân hàng sau khi trả: phiếu vẫn hiện tài khoản lúc lập
	exec(`UPDATE users SET bank = 'Vietcombank · 999999999 · NGUOI KHAC' WHERE id = $1`, ctv.User.ID)
	batchURL := fmt.Sprintf("/api/v1/batches/%d", paid.BatchID)
	r = e.do(t, http.MethodGet, batchURL, kt.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var bd service.BatchDetail
	decodeData(t, r, &bd)
	if bd.Batch.CTVBank != oldBank || bd.Batch.CTVPhone != "" || bd.Batch.HouseCount != 5 || len(bd.Rows) != 5 {
		t.Fatalf("batch: %s", r.Raw)
	}
	// Báo cáo theo CTV: không hiện mã mess_
	r = e.do(t, http.MethodGet, "/api/v1/reports", kt.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var rep struct {
		PerCTV []repository.PerCTV `json:"per_ctv"`
	}
	decodeData(t, r, &rep)
	if len(rep.PerCTV) != 1 || rep.PerCTV[0].Phone != "" {
		t.Fatalf("report per_ctv: %s", r.Raw)
	}

	// Huỷ phiếu: vẫn giữ 5 hồ sơ ở phiếu chi và danh sách
	r = e.do(t, http.MethodPost, batchURL+"/cancel", kt.AccessToken, map[string]string{"reason": "ghi nhầm"})
	expectStatus(t, r, http.StatusOK)
	r = e.do(t, http.MethodGet, batchURL, kt.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	bd = service.BatchDetail{}
	decodeData(t, r, &bd)
	if bd.Batch.Status != model.BatchCanceled || bd.Batch.HouseCount != 5 || len(bd.Rows) != 5 || bd.Total != 260000 ||
		bd.Batch.CTVBank != oldBank {
		t.Fatalf("batch đã huỷ: %s", r.Raw)
	}
	for _, h := range bd.Rows {
		if h.Status != model.StatusApproved {
			t.Fatalf("hồ sơ #%d phải về chờ thanh toán, đang %s", h.ID, h.Status)
		}
	}
	r = e.do(t, http.MethodGet, "/api/v1/batches", kt.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	bl = service.BatchList{}
	decodeData(t, r, &bl)
	if len(bl.Rows) != 1 || bl.Rows[0].HouseCount != 5 || bl.Rows[0].Status != model.BatchCanceled {
		t.Fatalf("batches sau huỷ: %s", r.Raw)
	}

	// Phiếu đã huỷ: không tải biên lai
	r = e.upload(t, batchURL+"/receipt", kt.AccessToken, "file", [][]byte{photo(t, 4242)}, nil)
	expectStatus(t, r, http.StatusForbidden)
	if !strings.Contains(string(r.Raw), "đã huỷ") {
		t.Fatalf("receipt on canceled: %s", r.Raw)
	}
}
