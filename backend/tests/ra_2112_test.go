package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

type fakeNotifier struct{ n atomic.Int32 }

func (f *fakeNotifier) Notify(_ context.Context, token, kind, title, text string) error {
	if token == "" || kind != "remind_bank" || title == "" || text == "" {
		return fmt.Errorf("thiếu nội dung")
	}
	f.n.Add(1)
	return nil
}

func ctAccounting(t *testing.T, e *testEnv, tok, q string) service.Accounting {
	t.Helper()
	r := e.do(t, http.MethodGet, "/api/v1/accounting"+q, tok, nil)
	expectStatus(t, r, http.StatusOK)
	var a service.Accounting
	decodeData(t, r, &a)
	return a
}

// Slide Mai 19/12/2026 mục 16: nhắc CTV chưa có tài khoản qua thông báo app; "Chờ từ". Mục 2 (không lập được phiếu)
// bỏ ngày 22/12/2026: chưa có STK trong hệ thống vẫn trả được, kể cả trả ngoại lệ (kế toán có STK ở danh sách riêng).
func TestPayWithoutBankAndRemind(t *testing.T) {
	t.Parallel()
	push := &fakeNotifier{}
	e := newTestEnv(t, withNotifier(push))
	ctv, admin, kt := e.register(t, "CTV thiếu tài khoản"), e.staff(t, model.RoleAdmin), e.staff(t, model.RoleKetoan)
	id := e.newHouse(t, ctv, 5, 21120, 10.41)
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
	e.roExec(t, `UPDATE house_logs SET at = NOW() - INTERVAL '9 days' WHERE house_id = $1 AND action = 'Duyệt'`, id)
	a := ctAccounting(t, e, kt.AccessToken, "")
	if len(a.Waiting) != 1 || a.Waiting[0].WaitSince == nil {
		t.Fatalf("chờ thanh toán: %+v", a)
	}
	if d := a.Waiting[0].WaitSince; roOne[bool](t, e, `SELECT $1::timestamptz > NOW() - INTERVAL '8 days'`, *d) {
		t.Fatalf("chờ từ phải là ngày duyệt: %v", d)
	}
	remind := fmt.Sprintf("/api/v1/ctvs/%d/remind-bank", ctv.User.ID)
	expectStatus(t, e.do(t, http.MethodPost, remind, kt.AccessToken, nil), http.StatusConflict) // đã có tài khoản

	e.roExec(t, `UPDATE users SET bank = '' WHERE id = $1`, ctv.User.ID)
	expectStatus(t, e.do(t, http.MethodPost, remind, kt.AccessToken, nil), http.StatusConflict) // chưa có máy nào
	e.roExec(t, `INSERT INTO app_installs (install_id, user_id, push_token) VALUES ('ra-2112', $1, 'tok')`, ctv.User.ID)
	expectStatus(t, e.do(t, http.MethodPost, remind, kt.AccessToken, nil), http.StatusOK)
	if push.n.Load() != 1 || ctAccounting(t, e, kt.AccessToken, "").Waiting[0].BankRemindedAt == nil {
		t.Fatal("chưa gửi thông báo hoặc chưa ghi ngày nhắc")
	}
	expectStatus(t, e.do(t, http.MethodPost, remind, ctv.AccessToken, nil), http.StatusForbidden)

	p := raGetPayout(t, e, kt.AccessToken, ctv.User.ID)
	path := fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID)
	body := raPayBody(p, map[string]any{"exception": true, "reason": "trả sớm"})
	// 22/12/2026: chưa có STK trong hệ thống vẫn ghi nhận đã trả (kế toán có STK ở danh sách riêng)
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, body), http.StatusCreated)
	if n := roOne[int](t, e, `SELECT COUNT(*) FROM houses WHERE id = $1 AND status = 'da_chi'`, id); n != 1 {
		t.Fatal("hồ sơ chưa sang đã chi")
	}
}

// Mục 3: hồ sơ đã duyệt từ trước mà còn Chờ phân loại không vào thanh toán, kể cả lúc lập phiếu.
func TestLooseHouseNotPayable(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv, admin, kt := e.register(t, "CTV chờ phân loại"), e.staff(t, model.RoleAdmin), e.staff(t, model.RoleKetoan)
	a, b := e.newHouse(t, ctv, 5, 21220, 10.42), e.newHouse(t, ctv, 5, 21320, 10.43)
	for _, id := range []int64{a, b} {
		expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
	}
	e.roExec(t, `UPDATE houses SET dup = $2 WHERE id = $1`, b, model.LooseLabel+": admin điền")
	p := raGetPayout(t, e, kt.AccessToken, ctv.User.ID)
	if len(p.Rows) != 1 || p.Total != e.roAmount(t, a) {
		t.Fatalf("phiếu gồm cả hồ sơ chờ phân loại: %+v", p)
	}
	if w := ctAccounting(t, e, kt.AccessToken, "").Waiting; len(w) != 1 || w[0].HouseCount != 1 || w[0].Total != p.Total {
		t.Fatalf("trang Thanh toán: %+v", w)
	}
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID), kt.AccessToken,
		raPayBody(p, map[string]any{"exception": true, "reason": "x"})), http.StatusCreated)
	if s := roOne[string](t, e, `SELECT status FROM houses WHERE id = $1`, b); s != model.StatusApproved {
		t.Fatalf("hồ sơ chờ phân loại bị trả: %s", s)
	}
}

// Mục 4, 5, 6: thắc mắc tiền, thưởng / trừ gắn hồ sơ, bảng tách cách tính.
func TestComplaintAndPriceLines(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv, other := e.register(t, "CTV thắc mắc"), e.register(t, "CTV khác nữa")
	admin := e.staff(t, model.RoleAdmin)
	id := e.newHouse(t, ctv, 5, 21420, 10.44)
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
	cp := fmt.Sprintf("/api/v1/ctvs/%d/complaints", ctv.User.ID)
	expectStatus(t, e.do(t, http.MethodPost, cp, admin.AccessToken, map[string]any{"house_id": id, "note": " "}), http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/ctvs/%d/complaints", other.User.ID), admin.AccessToken,
		map[string]any{"house_id": id, "note": "x"}), http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodPost, cp, admin.AccessToken, map[string]any{"house_id": id, "note": "CTV cho là 60.000đ"}), http.StatusOK)
	if w := ctAccounting(t, e, admin.AccessToken, "").Waiting; len(w) != 1 || w[0].Complaints != 1 {
		t.Fatalf("chưa hiện thắc mắc: %+v", w)
	}
	cid := roOne[int64](t, e, `SELECT id FROM complaints WHERE house_id = $1`, id)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/complaints/%d/resolve", cid), admin.AccessToken, nil), http.StatusOK)
	if w := ctAccounting(t, e, admin.AccessToken, "").Waiting; w[0].Complaints != 0 {
		t.Fatalf("đã xử lý mà còn nhãn: %+v", w)
	}

	adj := fmt.Sprintf("/api/v1/ctvs/%d/adjustments", ctv.User.ID)
	expectStatus(t, e.do(t, http.MethodPost, adj, admin.AccessToken, map[string]any{"amount": 15000, "reason": "bù", "house_id": id}), http.StatusCreated)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/ctvs/%d/adjustments", other.User.ID), admin.AccessToken,
		map[string]any{"amount": 15000, "reason": "bù", "house_id": id}), http.StatusBadRequest)

	price := func(tok string) service.HousePrice {
		r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d/price", id), tok, nil)
		expectStatus(t, r, http.StatusOK)
		var p service.HousePrice
		decodeData(t, r, &p)
		var sum int64
		for _, l := range p.Lines {
			sum += l.Amount
		}
		if sum != p.Total || p.Total != p.Amount+15000 || p.Amount != e.roAmount(t, id) {
			t.Fatalf("các dòng không cộng ra tổng: %+v", p)
		}
		return p
	}
	price(ctv.AccessToken)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/amount", id), admin.AccessToken,
		map[string]any{"amount": 61000, "reason": "sửa"}), http.StatusOK)
	if p := price(admin.AccessToken); !strings.Contains(fmt.Sprint(p.Lines), "Admin sửa tay") {
		t.Fatalf("thiếu dòng sửa tay: %+v", p.Lines)
	}
	r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d/price", id), other.AccessToken, nil)
	if r.Status == http.StatusOK {
		t.Fatal("CTV khác xem được tiền hồ sơ")
	}
}

// Mục 7, 15: tài khoản thử không tính vào Thanh toán, Phiếu chi, Báo cáo trừ khi bật; lý do khoá vào nhật ký.
func TestTestAccountHidden(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv, admin := e.register(t, "CTV thử"), e.staff(t, model.RoleAdmin)
	for i := range 2 {
		id := e.newHouse(t, ctv, 5, uint64(21520+i*100), 10.45+float64(i)/100)
		expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
		if i == 0 {
			p := raGetPayout(t, e, admin.AccessToken, ctv.User.ID)
			expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID), admin.AccessToken,
				raPayBody(p, map[string]any{"exception": true, "reason": "x"})), http.StatusCreated)
		}
	}
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/ctvs/%d/test", ctv.User.ID), admin.AccessToken, map[string]any{"on": true}), http.StatusOK)
	for _, c := range []struct {
		q    string
		want int
	}{{"", 0}, {"?test=1", 1}} {
		a := ctAccounting(t, e, admin.AccessToken, c.q)
		var b service.BatchList
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/batches"+c.q, admin.AccessToken, nil), &b)
		var s service.BatchSummary
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/batches/summary"+c.q, admin.AccessToken, nil), &s)
		var rp service.Report
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/reports"+c.q, admin.AccessToken, nil), &rp)
		if len(a.Waiting) != c.want || a.Owed.CTVs != c.want || len(b.Rows) != c.want || b.Owed.CTVs != c.want || (b.TotalPaid > 0) != (c.want > 0) ||
			s.Paid != c.want || len(s.Days) != c.want || rp.Batches != c.want || len(rp.PerCTV) != c.want {
			t.Fatalf("%q muốn %d: %+v %+v %+v %+v", c.q, c.want, a, b, s, rp)
		}
	}
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/users/%d/lock", ctv.User.ID), admin.AccessToken,
		map[string]any{"locked": true, "reason": "gửi ảnh mạng"}), http.StatusOK)
	if n := roOne[string](t, e, `SELECT note FROM house_logs WHERE action = 'Khoá tài khoản'`); !strings.HasSuffix(n, ": gửi ảnh mạng") {
		t.Fatalf("nhật ký khoá: %q", n)
	}
}

// Slide 22 (22/12/2026): duyệt hồ sơ của CTV chưa có tài khoản nhận tiền thì tự gửi nhắc, mỗi CTV tối đa 1 lần / ngày.
func TestApproveRemindsMissingBank(t *testing.T) {
	t.Parallel()
	push := &fakeNotifier{}
	e := newTestEnv(t, withNotifier(push))
	ctv, admin := e.register(t, "CTV chưa có STK"), e.staff(t, model.RoleAdmin)
	a, b := e.newHouse(t, ctv, 5, 22220, 10.44), e.newHouse(t, ctv, 5, 22320, 10.45)
	e.roExec(t, `UPDATE users SET bank = '' WHERE id = $1`, ctv.User.ID)
	e.roExec(t, `INSERT INTO app_installs (install_id, user_id, push_token) VALUES ('ra-2212', $1, 'tok')`, ctv.User.ID)
	for _, id := range []int64{a, b} {
		expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
		e.house.Wait()
	}
	if push.n.Load() != 1 {
		t.Fatalf("số lần nhắc: %d, muốn 1", push.n.Load())
	}
	if roOne[bool](t, e, `SELECT bank_reminded_at IS NULL FROM users WHERE id = $1`, ctv.User.ID) {
		t.Fatal("chưa ghi ngày nhắc")
	}
}
