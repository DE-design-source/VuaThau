package tests

import (
	"context"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Góp ý #58: ô "Từ chối" trên trang Công trình không cộng tiền (hồ sơ từ chối không được trả).
// Góp ý #65: trang Phiếu chi biết còn bao nhiêu hồ sơ / tiền chờ thanh toán khi chưa có phiếu nào.
func TestRejectedMoneyAndOwedSummary(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV Tiền")
	admin := e.staff(t, model.RoleAdmin)
	h1 := e.newHouseP(t, ctv, 5, 8100, 10.80, "0901234561")
	h2 := e.newHouseP(t, ctv, 5, 8200, 10.90, "0901234562")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE houses SET status = 'tu_choi', amount = 35000 WHERE id = $1`, h1)
	exec(`UPDATE houses SET status = 'da_duyet', amount = 50000 WHERE id = $1`, h2)

	r := e.do(t, http.MethodGet, "/api/v1/houses", admin.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var ov service.Overview
	decodeData(t, r, &ov)
	if ov.Counts[model.StatusRejected] != 1 || ov.Amounts[model.StatusRejected] != 0 || ov.Amounts[model.StatusApproved] != 50000 {
		t.Fatalf("overview amounts: %s", r.Raw)
	}

	r = e.do(t, http.MethodGet, "/api/v1/batches", admin.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	var bl service.BatchList
	decodeData(t, r, &bl)
	if len(bl.Rows) != 0 || bl.Truncated || bl.Limit != service.ListLimit ||
		bl.Owed.Houses != 1 || bl.Owed.Amount != 50000 || bl.Owed.CTVs != 1 || bl.Owed.ReadyCTVs != 0 {
		t.Fatalf("batches owed: %s", r.Raw)
	}
}
