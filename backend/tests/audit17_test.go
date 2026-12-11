package tests

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"vuathau/backend/internal/model"
)

// Audit 11/12/2026 slide 17: trang CTV phân trang hồ sơ (không dừng ở 200), có tổng số thật; trang quá số trang về trang cuối.
func TestAudit17CTVHousesPaged(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	ctv := e.register(t, "CTV nhiều hồ sơ")
	if _, err := e.db.Exec(context.Background(), `INSERT INTO houses (ctv_id, status, amount)
		SELECT $1, 'da_duyet', 100000 FROM generate_series(1, 60)`, ctv.User.ID); err != nil {
		t.Fatal(err)
	}
	type detail struct {
		Rows  []struct{ ID int64 } `json:"rows"`
		Found int                  `json:"found"`
		Page  int                  `json:"page"`
		Pages int                  `json:"pages"`
	}
	get := func(qs string) detail {
		t.Helper()
		var d detail
		r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/ctvs/%d%s", ctv.User.ID, qs), admin.AccessToken, nil)
		expectStatus(t, r, http.StatusOK)
		decodeData(t, r, &d)
		return d
	}
	for _, tc := range []struct {
		qs                string
		rows, page, pages int
	}{
		{"", 50, 1, 2},
		{"?page=2", 10, 2, 2},
		{"?page=9", 10, 2, 2}, // quá số trang: về trang cuối
		{"?page=-1", 50, 1, 2},
	} {
		d := get(tc.qs)
		if len(d.Rows) != tc.rows || d.Found != 60 || d.Page != tc.page || d.Pages != tc.pages {
			t.Fatalf("%q: %d hồ sơ, found %d, trang %d/%d; muốn %d, 60, %d/%d", tc.qs, len(d.Rows), d.Found, d.Page, d.Pages, tc.rows, tc.page, tc.pages)
		}
	}
	a, b := get(""), get("?page=2")
	seen := map[int64]bool{}
	for _, r := range append(a.Rows, b.Rows...) {
		if seen[r.ID] {
			t.Fatalf("hồ sơ #%d nằm ở cả hai trang", r.ID)
		}
		seen[r.ID] = true
	}
}

// Audit slide 17: ô số liệu /houses theo cùng bộ lọc tỉnh / ngày / tìm với các chip (bỏ lọc trạng thái).
func TestAudit17OverviewKpiFollowsFilter(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	ctv := e.register(t, "CTV ô số liệu")
	ctx := context.Background()
	for _, ins := range []struct {
		prov, status string
		amount, n    int
	}{
		{"VN79", "da_duyet", 100000, 3},
		{"VN79", "cho_duyet", 50000, 2},
		{"VN01", "da_duyet", 70000, 4},
		{"VN01", "tu_choi", 90000, 1},
	} {
		if _, err := e.db.Exec(ctx, `INSERT INTO houses (ctv_id, status, amount, province)
			SELECT $1, $2, $3, $4 FROM generate_series(1, $5::int)`, ctv.User.ID, ins.status, ins.amount, ins.prov, ins.n); err != nil {
			t.Fatal(err)
		}
	}
	var d struct {
		Counts  map[string]int   `json:"counts"`
		Amounts map[string]int64 `json:"amounts"`
		Chips   map[string]int   `json:"chips"`
		Found   int              `json:"found"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/houses?province=VN79&status=da_duyet", admin.AccessToken, nil), &d)
	if d.Found != 3 || d.Counts["da_duyet"] != 3 || d.Counts["cho_duyet"] != 2 || d.Counts["tu_choi"] != 0 {
		t.Fatalf("VN79: found %d counts %v", d.Found, d.Counts)
	}
	if fmt.Sprint(d.Counts) != fmt.Sprint(d.Chips) {
		t.Fatalf("ô số liệu %v khác chip %v", d.Counts, d.Chips)
	}
	if d.Amounts["da_duyet"] != 300000 || d.Amounts["cho_duyet"] != 100000 || d.Amounts["tu_choi"] != 0 {
		t.Fatalf("VN79: tiền %v", d.Amounts)
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/houses", admin.AccessToken, nil), &d)
	if d.Counts["da_duyet"] != 7 || d.Amounts["da_duyet"] != 580000 || d.Counts["tu_choi"] != 1 || d.Amounts["tu_choi"] != 0 {
		t.Fatalf("không lọc: counts %v tiền %v", d.Counts, d.Amounts)
	}
}

// Audit slide 17: "Xem thêm" ở hàng chờ tải tiếp theo con trỏ (created_at, id) của hồ sơ cuối đã có: hồ sơ trang trước
// được người khác duyệt giữa hai lần tải không làm bỏ sót hồ sơ (offset thì bỏ sót).
func TestAudit17QueueKeyset(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	ctv := e.register(t, "CTV hàng chờ con trỏ")
	a := e.newHouse(t, ctv, 5, 9800, 10.81)
	b := e.newHouse(t, ctv, 5, 9810, 10.83)
	c := e.newHouse(t, ctv, 5, 9820, 10.85)
	ctx := context.Background()
	for id, day := range map[int64]string{a: "2026-11-18 10:00", b: "2026-11-19 10:00", c: "2026-11-17 10:00"} {
		if _, err := e.db.Exec(ctx, `UPDATE houses SET created_at = $2::timestamptz WHERE id = $1`, id, day+"+07"); err != nil {
			t.Fatal(err)
		}
	}
	type page struct {
		Rows []struct {
			ID        int64  `json:"id"`
			CreatedAt string `json:"created_at"`
		} `json:"rows"`
		Total int  `json:"total"`
		More  bool `json:"more"`
	}
	get := func(qs string) (page, []int64) {
		t.Helper()
		var p page
		r := e.do(t, http.MethodGet, "/api/v1/admin/queue"+qs, admin.AccessToken, nil)
		expectStatus(t, r, http.StatusOK)
		decodeData(t, r, &p)
		ids := []int64{}
		for _, x := range p.Rows {
			ids = append(ids, x.ID)
		}
		return p, ids
	}
	cursor := func(p page) string {
		last := p.Rows[len(p.Rows)-1]
		return fmt.Sprintf("&after_at=%s&after_id=%d", url.QueryEscape(last.CreatedAt), last.ID)
	}
	// mới nhất trước: trang 1 = b; người khác duyệt b; trang 2 theo con trỏ = a (offset=1 sẽ ra c, bỏ sót a)
	p1, ids := get("?limit=1")
	if fmt.Sprint(ids) != fmt.Sprint([]int64{b}) || !p1.More {
		t.Fatalf("trang 1: %v more %v", ids, p1.More)
	}
	r := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/review", b), admin.AccessToken, map[string]string{"action": "duyet"})
	expectStatus(t, r, http.StatusOK)
	p2, ids := get("?limit=1" + cursor(p1))
	if fmt.Sprint(ids) != fmt.Sprint([]int64{a}) || p2.Total != 2 || !p2.More {
		t.Fatalf("trang 2 (con trỏ): %v total %d more %v, muốn [%d] 2 true", ids, p2.Total, p2.More, a)
	}
	p3, ids := get("?limit=1" + cursor(p2))
	if fmt.Sprint(ids) != fmt.Sprint([]int64{c}) {
		t.Fatalf("trang 3: %v", ids)
	}
	if p4, ids := get("?limit=1" + cursor(p3)); len(ids) != 0 || p4.More {
		t.Fatalf("hết: %v more %v", ids, p4.More)
	}
	// cũ nhất trước
	q1, ids := get("?sort=cu&limit=5")
	if fmt.Sprint(ids) != fmt.Sprint([]int64{c, a}) {
		t.Fatalf("cũ trước: %v", ids)
	}
	if _, ids := get("?sort=cu&limit=5&after_at=" + url.QueryEscape(q1.Rows[0].CreatedAt) + fmt.Sprintf("&after_id=%d", c)); fmt.Sprint(ids) != fmt.Sprint([]int64{a}) {
		t.Fatalf("cũ trước sau c: %v", ids)
	}
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/admin/queue?after_at=yesterday", admin.AccessToken, nil), http.StatusBadRequest)
}
