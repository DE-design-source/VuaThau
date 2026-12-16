package tests

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"vuathau/backend/internal/model"
)

// Rà lỗi 15/12/2026 (slide 28, 30, 31, 32, 33, 44, 45, 46).

type raHouse struct {
	ID              int64             `json:"id"`
	CTVBank         string            `json:"ctv_bank"`
	CTVPhone        string            `json:"ctv_phone"`
	ContractorPhone string            `json:"contractor_phone"`
	Address         string            `json:"address"`
	ContractorName  string            `json:"contractor_name"`
	Stage           string            `json:"stage"`
	Amount          int64             `json:"amount"`
	Status          string            `json:"status"`
	AIDiff          map[string]string `json:"ai_diff"`
}

type raDetail struct {
	House    raHouse          `json:"house"`
	Pay      int64            `json:"pay"`
	PayScope map[string]int64 `json:"pay_scope"`
	Valid    int              `json:"valid"`
	MediaSig string           `json:"media_sig"`
	Logs     []struct {
		Action string `json:"action"`
		Note   string `json:"note"`
	} `json:"logs"`
	Steps []struct {
		Title string `json:"title"`
	} `json:"steps"`
	Photos []struct {
		ID int64 `json:"id"`
	} `json:"photos"`
	EditUntil *time.Time `json:"edit_until"`
}

func raGet(t *testing.T, e *testEnv, tok string, id int64) raDetail {
	t.Helper()
	r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", id), tok, nil)
	expectStatus(t, r, http.StatusOK)
	var d raDetail
	decodeData(t, r, &d)
	return d
}

func raReview(t *testing.T, e *testEnv, tok string, id int64, body map[string]any) apiResp {
	t.Helper()
	return e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/review", id), tok, body)
}

type raPayout struct {
	Rows []struct {
		ID int64 `json:"id"`
	} `json:"rows"`
	Adjustments []struct {
		ID int64 `json:"id"`
	} `json:"adjustments"`
	Total int64 `json:"total"`
}

func raGetPayout(t *testing.T, e *testEnv, tok string, ctvID int64) raPayout {
	t.Helper()
	r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/payouts/%d", ctvID), tok, nil)
	expectStatus(t, r, http.StatusOK)
	var p raPayout
	decodeData(t, r, &p)
	return p
}

func raPayBody(p raPayout, extra map[string]any) map[string]any {
	hs, as := []int64{}, []int64{}
	for _, h := range p.Rows {
		hs = append(hs, h.ID)
	}
	for _, a := range p.Adjustments {
		as = append(as, a.ID)
	}
	b := map[string]any{"house_ids": hs, "adjustment_ids": as, "exception": true, "reason": "trả thử"}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

// Slide 28: thẩm định viên không nhận số tài khoản, SĐT CTV, SĐT nhà thầu (che), tiền, lịch sử chi, tổng nợ.
func TestAppraiserGetsRedactedHouse(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV thẩm định")
	admin := e.staff(t, model.RoleAdmin)
	kt := e.staff(t, model.RoleKetoan)
	td := e.staff(t, model.RoleThamDinh)
	id := e.newHouseP(t, ctv, 5, 12800, 10.31, "0901 234 567")
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
	// trả tiền: hồ sơ có lịch sử phiếu chi
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID), kt.AccessToken,
		raPayBody(raGetPayout(t, e, kt.AccessToken, ctv.User.ID), nil)), http.StatusCreated)
	// thêm hồ sơ đã duyệt chưa trả: có tổng chờ thanh toán
	id2 := e.newHouseP(t, ctv, 5, 12810, 10.41, "0901 234 568")
	expectStatus(t, raReview(t, e, admin.AccessToken, id2, map[string]any{"action": "duyet"}), http.StatusOK)

	// admin vẫn thấy đủ
	ad := raGet(t, e, admin.AccessToken, id)
	if ad.House.CTVBank == "" || ad.House.CTVPhone == "" || ad.House.Amount == 0 || ad.House.ContractorPhone != "0901234567" {
		t.Fatalf("admin thiếu dữ liệu: %+v", ad.House)
	}
	money := regexp.MustCompile(`\d{1,3}(\.\d{3})+đ`)
	d := raGet(t, e, td.AccessToken, id)
	if d.House.CTVBank != "" || d.House.CTVPhone != "" || d.House.Amount != 0 || strings.Contains(d.House.ContractorPhone, "0901") ||
		d.House.ContractorPhone == "" {
		t.Fatalf("thẩm định viên nhận dữ liệu riêng: %+v", d.House)
	}
	if d.Pay != 0 || len(d.PayScope) != 0 {
		t.Fatalf("thẩm định viên nhận tiền: pay %d, pay_scope %v", d.Pay, d.PayScope)
	}
	for _, s := range d.Steps {
		if s.Title == "Thanh toán" {
			t.Fatalf("thẩm định viên nhận bước thanh toán: %+v", d.Steps)
		}
	}
	for _, l := range d.Logs {
		if l.Action == "Đã thanh toán" || money.MatchString(l.Note) {
			t.Fatalf("thẩm định viên nhận lịch sử chi / tiền: %+v", d.Logs)
		}
	}

	var ov struct {
		Rows    []raHouse        `json:"rows"`
		Amounts map[string]int64 `json:"amounts"`
		Owed    struct {
			Amount int64 `json:"amount"`
		} `json:"owed"`
	}
	r := e.do(t, http.MethodGet, "/api/v1/houses", td.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &ov)
	if len(ov.Rows) != 2 || ov.Owed.Amount != 0 {
		t.Fatalf("danh sách thẩm định: %s", r.Raw)
	}
	for _, v := range ov.Amounts {
		if v != 0 {
			t.Fatalf("thẩm định viên nhận tiền theo trạng thái: %v", ov.Amounts)
		}
	}
	for _, h := range ov.Rows {
		if h.CTVBank != "" || h.CTVPhone != "" || h.Amount != 0 || strings.Contains(h.ContractorPhone, "0901") {
			t.Fatalf("dòng danh sách thẩm định: %+v", h)
		}
	}
	// admin: danh sách vẫn đủ tiền, nợ
	r = e.do(t, http.MethodGet, "/api/v1/houses", admin.AccessToken, nil)
	decodeData(t, r, &ov)
	if ov.Owed.Amount == 0 || ov.Rows[0].Amount == 0 || ov.Rows[0].CTVBank == "" {
		t.Fatalf("danh sách admin: %s", r.Raw)
	}
}

// Slide 30: trả 1 CTV gửi kèm tổng đang thấy; tiền đổi giữa chừng thì báo, không ghi phiếu theo tổng mới.
func TestPayOneChecksSeenTotal(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV trả theo tổng")
	admin := e.staff(t, model.RoleAdmin)
	kt := e.staff(t, model.RoleKetoan)
	id := e.newHouse(t, ctv, 5, 12900, 10.32)
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
	seen := raGetPayout(t, e, kt.AccessToken, ctv.User.ID)
	// admin sửa tiền trong lúc kế toán đang chuyển khoản
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/amount", id), admin.AccessToken,
		map[string]any{"amount": seen.Total + 15000, "reason": "sửa tay"}), http.StatusOK)
	path := fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID)
	r := e.do(t, http.MethodPost, path, kt.AccessToken, raPayBody(seen, map[string]any{"total": seen.Total}))
	expectStatus(t, r, http.StatusConflict)
	if !strings.Contains(r.Body.Error, "Số liệu vừa đổi") {
		t.Fatalf("câu báo: %s", r.Raw)
	}
	var n int
	_ = e.db.QueryRow(context.Background(), `SELECT COUNT(*) FROM batches`).Scan(&n)
	if n != 0 {
		t.Fatalf("vẫn lập %d phiếu", n)
	}
	now := raGetPayout(t, e, kt.AccessToken, ctv.User.ID)
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, raPayBody(now, map[string]any{"total": now.Total})), http.StatusCreated)
	var total int64
	_ = e.db.QueryRow(context.Background(), `SELECT total FROM batches`).Scan(&total)
	if total != seen.Total+15000 {
		t.Fatalf("phiếu ghi %d, muốn %d", total, seen.Total+15000)
	}
}

// Slide 31: CTV chỉ còn thưởng/trừ chưa trả vẫn ở danh sách chờ thanh toán và lập được phiếu chỉ gồm thưởng/trừ.
func TestOwedAdjustmentOnly(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV chỉ có thưởng")
	admin := e.staff(t, model.RoleAdmin)
	kt := e.staff(t, model.RoleKetoan)
	id := e.newHouse(t, ctv, 5, 13000, 10.33)
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
	path := fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID)
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, raPayBody(raGetPayout(t, e, kt.AccessToken, ctv.User.ID), nil)),
		http.StatusCreated)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/ctvs/%d/adjustments", ctv.User.ID), admin.AccessToken,
		map[string]any{"amount": 200000, "reason": "thưởng tháng"}), http.StatusCreated)

	var acc struct {
		Ready, Waiting []struct {
			CTVID int64 `json:"ctv_id"`
			Total int64 `json:"total"`
		}
		Owed struct {
			Amount int64 `json:"amount"`
			CTVs   int   `json:"ctvs"`
		} `json:"owed"`
	}
	r := e.do(t, http.MethodGet, "/api/v1/accounting", kt.AccessToken, nil)
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &acc)
	found := false
	for _, row := range append(acc.Ready, acc.Waiting...) {
		if row.CTVID == ctv.User.ID && row.Total == 200000 {
			found = true
		}
	}
	if !found || acc.Owed.Amount != 200000 || acc.Owed.CTVs != 1 {
		t.Fatalf("chờ thanh toán thiếu CTV chỉ có thưởng: %s", r.Raw)
	}
	p := raGetPayout(t, e, kt.AccessToken, ctv.User.ID)
	if len(p.Rows) != 0 || len(p.Adjustments) != 1 || p.Total != 200000 {
		t.Fatalf("trang trả: %+v", p)
	}
	r = e.do(t, http.MethodPost, path, kt.AccessToken, raPayBody(p, map[string]any{"total": p.Total}))
	expectStatus(t, r, http.StatusCreated)
	r = e.do(t, http.MethodGet, "/api/v1/accounting", kt.AccessToken, nil)
	decodeData(t, r, &acc)
	if acc.Owed.Amount != 0 {
		t.Fatalf("sau khi trả vẫn nợ: %s", r.Raw)
	}
}

// Slide 32: hoàn tác "Trả lại" đưa hồ sơ về chờ duyệt nhưng không mở lại 1 giờ sửa ảnh.
func TestUndoReturnKeepsPhotosLocked(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV hoàn tác trả lại")
	admin := e.staff(t, model.RoleAdmin)
	id := e.newHouse(t, ctv, 3, 13100, 10.34)
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "tra_lai", "reason": "thiếu ảnh"}), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/undo", id), admin.AccessToken, nil), http.StatusOK)
	d := raGet(t, e, ctv.AccessToken, id)
	if d.House.Status != model.StatusPending || d.EditUntil != nil {
		t.Fatalf("sau hoàn tác: status %s, edit_until %v", d.House.Status, d.EditUntil)
	}
	r := e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos", id), ctv.AccessToken, "files", [][]byte{photo(t, 13110)},
		map[string]string{"meta": cameraMeta(1, 10.34)})
	expectStatus(t, r, http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/houses/%d/photos/%d", id, d.Photos[0].ID), ctv.AccessToken, nil),
		http.StatusForbidden)
}

// Slide 33: duyệt kèm dấu bộ ảnh đã xem; CTV đổi ảnh (trong hạn sửa) sau lúc admin mở hồ sơ thì báo tải lại.
func TestReviewChecksSeenMedia(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV đổi ảnh lúc admin xem")
	admin := e.staff(t, model.RoleAdmin)
	id := e.newHouse(t, ctv, 3, 13200, 10.35)
	seen := raGet(t, e, admin.AccessToken, id).MediaSig
	if seen == "" {
		t.Fatal("chi tiết hồ sơ không có media_sig")
	}
	r := e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos", id), ctv.AccessToken, "files", [][]byte{photo(t, 13210)},
		map[string]string{"meta": cameraMeta(1, 10.35)})
	expectStatus(t, r, http.StatusOK)
	for _, act := range []map[string]any{{"action": "duyet"}, {"action": "tra_lai", "reason": "x"}, {"action": "tu_choi", "reason": "x"}} {
		act["media_sig"] = seen
		r = raReview(t, e, admin.AccessToken, id, act)
		expectStatus(t, r, http.StatusConflict)
		if !strings.Contains(r.Body.Error, "Ảnh của hồ sơ vừa thay đổi") {
			t.Fatalf("câu báo: %s", r.Raw)
		}
	}
	if d := raGet(t, e, admin.AccessToken, id); d.House.Status != model.StatusPending {
		t.Fatalf("hồ sơ đã đổi trạng thái: %s", d.House.Status)
	}
	now := raGet(t, e, admin.AccessToken, id).MediaSig
	if now == seen {
		t.Fatal("media_sig không đổi sau khi thêm ảnh")
	}
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet", "media_sig": now}), http.StatusOK)
}

// Slide 44: hồ sơ gửi lại: tuổi ảnh khi xem / tính lại theo lần gửi gần nhất, cùng mốc đã tính tiền lúc gửi.
func TestResubmitUsesLastSendForPhotoAge(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV gửi lại")
	admin := e.staff(t, model.RoleAdmin)
	ctx := context.Background()
	id := e.newHouse(t, ctv, 5, 13300, 10.36)
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "tra_lai", "reason": "chụp thêm"}), http.StatusOK)
	// ảnh cũ chụp 31 ngày trước, lần gửi đầu 7 ngày trước (lúc đó ảnh mới 24 ngày: đạt)
	if _, err := e.db.Exec(ctx, `UPDATE photos SET exif_time = to_char((NOW() AT TIME ZONE 'Asia/Ho_Chi_Minh') - interval '31 days',
		'YYYY-MM-DD HH24:MI') WHERE house_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(ctx, `UPDATE houses SET submitted_at = NOW() - interval '7 days' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	files := [][]byte{photo(t, 13310), photo(t, 13311), photo(t, 13312), photo(t, 13313), photo(t, 13314)}
	expectStatus(t, e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos", id), ctv.AccessToken, "files", files,
		map[string]string{"meta": cameraMeta(5, 10.36)}), http.StatusOK)
	r := e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d", id), ctv.AccessToken, map[string]any{"submit": true,
		"address": "12 Lê Lợi", "floors": 3, "stage": model.Stages[1], "contractor_name": "Xây dựng ABC", "contractor_phone": "0901 234 567"})
	expectStatus(t, r, http.StatusOK)
	d := raGet(t, e, admin.AccessToken, id)
	if d.House.Status != model.StatusPending {
		t.Fatalf("gửi lại: %s", r.Raw)
	}
	if d.Valid != 5 || d.Pay != d.House.Amount || d.Pay == 0 {
		t.Fatalf("sau khi gửi lại: %d ảnh đạt (muốn 5, ảnh cũ quá 30 ngày lúc gửi lại), tiền hiện %d, tiền lưu %d",
			d.Valid, d.Pay, d.House.Amount)
	}
}

// Slide 45: lưu hồ sơ: ô không gửi lên giữ nguyên, ô gửi rỗng vẫn xoá được (CTV lưu nháp + admin sửa thông tin).
func TestSaveKeepsFieldsNotSent(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV lưu form cũ")
	admin := e.staff(t, model.RoleAdmin)
	ctx := context.Background()
	r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{photo(t, 13400)}, map[string]string{"meta": cameraMeta(1, 10.37)})
	expectStatus(t, r, http.StatusCreated)
	var up uploadRes
	decodeData(t, r, &up)
	id := *up.HouseID
	path := fmt.Sprintf("/api/v1/houses/%d", id)
	read := func() (addr, name, phone, stage string) {
		t.Helper()
		if err := e.db.QueryRow(ctx, `SELECT address, contractor_name, contractor_phone, stage FROM houses WHERE id = $1`, id).
			Scan(&addr, &name, &phone, &stage); err != nil {
			t.Fatal(err)
		}
		return
	}
	expectStatus(t, e.do(t, http.MethodPut, path, ctv.AccessToken, map[string]any{"address": "12 Lê Lợi", "contractor_name": "Xây dựng ABC",
		"contractor_phone": "0901234567", "floors": 3, "stage": model.Stages[1], "submit": false}), http.StatusOK)
	// chỉ gửi giai đoạn: địa chỉ, nhà thầu giữ nguyên
	expectStatus(t, e.do(t, http.MethodPut, path, ctv.AccessToken, map[string]any{"stage": model.Stages[2], "submit": false}), http.StatusOK)
	if a, n, p, s := read(); a != "12 Lê Lợi" || n != "Xây dựng ABC" || p != "0901234567" || s != model.Stages[2] {
		t.Fatalf("ô không gửi bị xoá: %q %q %q %q", a, n, p, s)
	}
	// gửi rỗng có chủ đích: xoá
	expectStatus(t, e.do(t, http.MethodPut, path, ctv.AccessToken, map[string]any{"address": "", "submit": false}), http.StatusOK)
	if a, n, _, _ := read(); a != "" || n != "Xây dựng ABC" {
		t.Fatalf("xoá địa chỉ: %q %q", a, n)
	}
	// admin sửa 1 ô: các ô khác giữ nguyên
	id2 := e.newHouse(t, ctv, 3, 13410, 10.38)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/info", id2), admin.AccessToken,
		map[string]any{"contractor_name": "Xây dựng XYZ"}), http.StatusOK)
	d := raGet(t, e, admin.AccessToken, id2)
	if d.House.Address != "12 Lê Lợi" || d.House.ContractorName != "Xây dựng XYZ" || d.House.ContractorPhone != "0901234567" {
		t.Fatalf("admin sửa 1 ô: %+v", d.House)
	}
}

// Slide 46: 2 lệnh xoá ảnh cùng lúc trên hồ sơ đã gửi (còn hạn sửa) không làm hồ sơ thiếu số ảnh tối thiểu.
func TestConcurrentPhotoDeleteKeepsMinimum(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV xoá ảnh 2 máy")
	ctx := context.Background()
	id := e.newHouse(t, ctv, 2, 13500, 10.39) // tối thiểu 1 ảnh: xoá được đúng 1
	d := raGet(t, e, ctv.AccessToken, id)
	if len(d.Photos) != 2 {
		t.Fatalf("ảnh: %d", len(d.Photos))
	}
	// giữ khoá dòng hồ sơ để 2 lệnh xoá cùng chờ ở bước khoá (như 2 lệnh tới gần như cùng lúc)
	tx, err := e.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT id FROM houses WHERE id = $1 FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, p := range d.Photos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, _ := http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/v1/houses/%d/photos/%d", e.srv.URL, id, p.ID), nil)
			req.Header.Set("Authorization", "Bearer "+ctv.AccessToken)
			if res, err := e.srv.Client().Do(req); err == nil {
				codes[i] = res.StatusCode
				_ = res.Body.Close()
			}
		}()
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		_ = e.db.QueryRow(ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).
			Scan(&waiting)
		if waiting >= 2 {
			break
		}
		if time.Now().After(deadline) {
			_ = tx.Rollback(ctx)
			wg.Wait()
			t.Fatalf("2 lệnh xoá không cùng chờ khoá (đang chờ %d), mã trả về %v", waiting, codes)
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = tx.Rollback(ctx)
	wg.Wait()
	var n int
	_ = e.db.QueryRow(ctx, `SELECT COUNT(*) FROM photos WHERE house_id = $1`, id).Scan(&n)
	if n < 1 {
		t.Fatalf("còn %d ảnh (tối thiểu 1), mã trả về %v", n, codes)
	}
	ok := 0
	for _, c := range codes {
		if c == http.StatusOK {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("muốn đúng 1 lệnh xoá thành công, mã trả về %v", codes)
	}
}
