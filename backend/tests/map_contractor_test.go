package tests

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"vuathau/backend/internal/model"
)

// Góp ý 01/12/2026: "Xem bản đồ" của nhà thầu / "Công trình của CTV" hiện đủ số công trình, kể cả công trình chưa có toạ độ
// (không có ghim, chỉ trong danh sách); thẻ công trình có khoá mở trang chi tiết nhà thầu.
func TestMapByContractorAndCTV(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newTestEnv(t)
	a, b := e.register(t, "CTV A"), e.register(t, "CTV B")
	admin := e.staff(t, model.RoleAdmin)
	h1 := e.newHouseP(t, a, 5, 7100, 10.80, "0901234501")
	h2 := e.newHouseP(t, b, 5, 7200, 10.90, "0901234501")
	h3 := e.newHouseP(t, b, 5, 7300, 11.00, "0901234501") // mất toạ độ
	h4 := e.newHouseP(t, a, 5, 7400, 11.10, "0909999999") // nhà thầu khác
	h5 := e.newHouseP(t, a, 5, 7500, 11.20, "0901234501") // bị từ chối: trang Nhà thầu không tính
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE houses SET contractor_name = 'Công ty Đông Cường' WHERE id = ANY($1)`, []int64{h1, h2, h3})
	exec(`UPDATE houses SET contractor_phone = '84901234501' WHERE id = $1`, h2) // cùng nhà thầu, ghi 84...
	exec(`UPDATE houses SET lat = NULL, lng = NULL WHERE id = $1`, h3)
	exec(`UPDATE houses SET status = 'tu_choi' WHERE id = $1`, h5)

	type pt struct {
		ID            int64    `json:"id"`
		Lat           *float64 `json:"lat"`
		ContractorKey string   `json:"contractor_key"`
	}
	type mapRes struct {
		Points         []pt   `json:"points"`
		NoPos          []pt   `json:"no_pos"`
		ContractorName string `json:"contractor_name"`
	}
	get := func(query string) (m mapRes) {
		t.Helper()
		r := e.do(t, http.MethodGet, "/api/v1/map?"+query, admin.AccessToken, nil)
		expectStatus(t, r, http.StatusOK)
		decodeData(t, r, &m)
		return m
	}
	ids := func(ps []pt) string {
		m := map[int64]bool{}
		for _, p := range ps {
			m[p.ID] = true
		}
		return fmt.Sprint(m)
	}
	set := func(xs ...int64) string {
		m := map[int64]bool{}
		for _, x := range xs {
			m[x] = true
		}
		return fmt.Sprint(m)
	}

	// không lọc: như cũ, không kèm công trình chưa có toạ độ; hồ sơ bị từ chối không có khoá nhà thầu
	m := get("")
	if ids(m.Points) != set(h1, h2, h4, h5) || len(m.NoPos) != 0 {
		t.Fatalf("không lọc: %+v", m)
	}
	for _, p := range m.Points {
		want := map[int64]string{h1: "0901234501", h2: "0901234501", h4: "0909999999", h5: ""}[p.ID]
		if p.ContractorKey != want {
			t.Fatalf("khoá nhà thầu của #%d: %q, cần %q", p.ID, p.ContractorKey, want)
		}
	}

	// theo nhà thầu: tổng đúng bằng trang chi tiết nhà thầu
	m = get("contractor=0901234501")
	if ids(m.Points) != set(h1, h2) || ids(m.NoPos) != set(h3) || m.NoPos[0].Lat != nil || m.ContractorName != "Công ty Đông Cường" {
		t.Fatalf("theo nhà thầu: %+v", m)
	}
	var d struct {
		Total    int `json:"total"`
		Projects []struct {
			ID int64 `json:"id"`
		} `json:"projects"`
	}
	r := e.do(t, http.MethodGet, "/api/v1/contractors/0901234501", admin.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &d)
	if d.Total != 3 || len(d.Projects) != len(m.Points)+len(m.NoPos) {
		t.Fatalf("trang nhà thầu %d / %d, bản đồ %d + %d", d.Total, len(d.Projects), len(m.Points), len(m.NoPos))
	}
	// nhà thầu + CTV; nhà thầu không có
	if m = get(fmt.Sprintf("contractor=0901234501&ctv=%d", a.User.ID)); ids(m.Points) != set(h1) || len(m.NoPos) != 0 {
		t.Fatalf("nhà thầu + CTV: %+v", m)
	}
	if m = get("contractor=0000"); len(m.Points)+len(m.NoPos) != 0 {
		t.Fatalf("nhà thầu không có: %+v", m)
	}
	// nhà thầu không có SĐT: khoá theo tên
	exec(`UPDATE houses SET contractor_phone = '', contractor_name = 'Tổ Đội Năm' WHERE id = $1`, h4)
	var key string
	if err := e.db.QueryRow(ctx, `SELECT 'ten:' || lower(btrim(contractor_name)) FROM houses WHERE id = $1`, h4).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if m = get("contractor=" + url.QueryEscape(key)); ids(m.Points) != set(h4) || m.Points[0].ContractorKey != key {
		t.Fatalf("theo tên: %+v", m)
	}

	// theo CTV: công trình duy nhất chưa có toạ độ vẫn phải hiện (trước đây ra 0 công trình)
	exec(`UPDATE houses SET lat = NULL, lng = NULL WHERE id = $1`, h2)
	if m = get(fmt.Sprintf("ctv=%d", b.User.ID)); len(m.Points) != 0 || ids(m.NoPos) != set(h2, h3) {
		t.Fatalf("theo CTV: %+v", m)
	}
}

// Trang Cộng tác viên (góp ý 01/12/2026): lọc ngày đăng ký theo ngày Việt Nam, mới đăng ký lên trước.
func TestCTVListRegisteredFilter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	a, b, c := e.register(t, "CTV cũ"), e.register(t, "CTV giữa"), e.register(t, "CTV mới")
	e.newHouse(t, a, 5, 8100, 10.71) // CTV cũ vừa gửi hồ sơ: vẫn xếp theo ngày đăng ký
	at := func(id int64, s string) {
		t.Helper()
		tm, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.db.Exec(ctx, `UPDATE users SET created_at = $2 WHERE id = $1`, id, tm); err != nil {
			t.Fatal(err)
		}
	}
	at(a.User.ID, "2026-10-01T10:00:00+07:00")
	at(b.User.ID, "2026-11-20T00:10:00+07:00") // 19/11 theo giờ UTC, 20/11 theo giờ Việt Nam
	at(c.User.ID, "2026-11-25T23:50:00+07:00")

	for _, v := range []struct {
		query string
		want  []int64
	}{
		{"", []int64{c.User.ID, b.User.ID, a.User.ID}},
		{"from=2026-11-20", []int64{c.User.ID, b.User.ID}},
		{"from=2026-11-21", []int64{c.User.ID}},
		{"to=2026-11-19", []int64{a.User.ID}},
		{"from=2026-11-20&to=2026-11-25", []int64{c.User.ID, b.User.ID}},
		{"from=2026-11-20&to=2026-11-24", []int64{b.User.ID}},
		{"from=sai&to=sai", []int64{c.User.ID, b.User.ID, a.User.ID}},
	} {
		var l struct {
			Rows []struct {
				ID        int64     `json:"id"`
				CreatedAt time.Time `json:"created_at"`
			} `json:"rows"`
			Found int `json:"found"`
		}
		r := e.do(t, http.MethodGet, "/api/v1/ctvs?"+v.query, admin.AccessToken, nil)
		expectStatus(t, r, http.StatusOK)
		decodeData(t, r, &l)
		got := []int64{}
		for _, x := range l.Rows {
			got = append(got, x.ID)
		}
		if fmt.Sprint(got) != fmt.Sprint(v.want) || l.Found != len(v.want) {
			t.Fatalf("%q: %v (found %d), cần %v", v.query, got, l.Found, v.want)
		}
	}
}
