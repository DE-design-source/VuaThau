package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"vuathau/backend/internal/model"
)

// Góp ý 19/12/2026: kế toán trả lẻ, chọn hồ sơ (vd chỉ hồ sơ hôm nay, chưa trả hồ sơ tháng trước). Hồ sơ không chọn
// vẫn chờ thanh toán; dưới số hồ sơ tối thiểu là thanh toán ngoại lệ (từ 22/12/2026 không bắt buộc lý do).
func TestPayPickedHouses(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV trả lẻ")
	other := e.register(t, "CTV khác")
	admin := e.staff(t, model.RoleAdmin)
	kt := e.staff(t, model.RoleKetoan)
	ids := []int64{}
	for i := range 3 {
		id := e.newHouse(t, ctv, 5, uint64(19120+i*100), 10.19+float64(i)/100)
		expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
		ids = append(ids, id)
	}
	foreign := e.newHouse(t, other, 5, 19520, 10.25)
	expectStatus(t, raReview(t, e, admin.AccessToken, foreign, map[string]any{"action": "duyet"}), http.StatusOK)

	p := raGetPayout(t, e, kt.AccessToken, ctv.User.ID)
	if len(p.Rows) != 3 {
		t.Fatalf("chờ thanh toán: %+v", p)
	}
	one := e.roAmount(t, ids[0])
	path := fmt.Sprintf("/api/v1/payouts/%d", ctv.User.ID)
	body := func(hs []int64, total int64, reason string) map[string]any {
		return map[string]any{"house_ids": hs, "pick": true, "adjustment_ids": []int64{}, "total": total, "exception": true, "reason": reason}
	}
	// hồ sơ của CTV khác, hồ sơ trùng: từ chối
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, body([]int64{ids[0], foreign}, one+e.roAmount(t, foreign), "x")), http.StatusConflict)
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, body([]int64{ids[0], ids[0]}, 2*one, "x")), http.StatusConflict)
	// tổng không khớp hồ sơ đã chọn: từ chối
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, body([]int64{ids[0]}, p.Total, "x")), http.StatusConflict)
	// trả lẻ 1 hồ sơ, dưới tối thiểu, không ghi lý do (22/12/2026: không bắt buộc)
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, body([]int64{ids[0]}, one, "")), http.StatusCreated)
	if n := roOne[string](t, e, `SELECT note FROM house_logs WHERE batch_id IS NOT NULL ORDER BY id DESC LIMIT 1`); !strings.Contains(n, "thanh toán ngoại lệ") {
		t.Fatalf("lịch sử phiếu chi: %q", n)
	}
	if s := roOne[string](t, e, `SELECT status FROM houses WHERE id = $1`, ids[0]); s != model.StatusPaid {
		t.Fatalf("hồ sơ đã chọn: %s", s)
	}
	left := raGetPayout(t, e, kt.AccessToken, ctv.User.ID)
	if len(left.Rows) != 2 || left.Total != p.Total-one {
		t.Fatalf("hồ sơ không chọn phải còn chờ thanh toán: %+v", left)
	}
	// không gửi pick (app / web cũ): vẫn phải gửi đủ mọi hồ sơ như trước
	old := raPayBody(left, map[string]any{"house_ids": []int64{ids[1]}})
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, old), http.StatusConflict)
	expectStatus(t, e.do(t, http.MethodPost, path, kt.AccessToken, raPayBody(left, nil)), http.StatusCreated)
}

// Luật viết hoa tên riêng (18-19/12/2026): tên nhà thầu, tên CTV đã lưu được chuẩn hoá lúc khởi động, giờ cập nhật hồ sơ giữ nguyên;
// tên mới lưu cũng chuẩn hoá luôn.
func TestNormalizeContractorNames(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV tên nhà thầu")
	id := e.newHouse(t, ctv, 5, 19620, 10.31)
	e.roExec(t, `UPDATE houses SET contractor_name = 'CÔNG TY TNHH ĐẤT MỘC' WHERE id = $1`, id)
	e.roExec(t, `UPDATE users SET name = 'KIM HAO LE' WHERE id = $1`, ctv.User.ID)
	before := roOne[time.Time](t, e, `SELECT updated_at FROM houses WHERE id = $1`, id)
	time.Sleep(20 * time.Millisecond)
	n, err := e.house.NormalizeContractorNames(context.Background())
	if err != nil || n == 0 {
		t.Fatalf("chuẩn hoá: %d %v", n, err)
	}
	if name := roOne[string](t, e, `SELECT contractor_name FROM houses WHERE id = $1`, id); name != "Công Ty TNHH Đất Mộc" {
		t.Fatalf("tên sau chuẩn hoá: %q", name)
	}
	if name := roOne[string](t, e, `SELECT name FROM users WHERE id = $1`, ctv.User.ID); name != "Kim Hao Le" {
		t.Fatalf("tên CTV sau chuẩn hoá: %q", name)
	}
	if at := roOne[time.Time](t, e, `SELECT updated_at FROM houses WHERE id = $1`, id); !at.Equal(before) {
		t.Fatalf("giờ cập nhật bị đổi: %v", at)
	}
	if n, err := e.house.NormalizeContractorNames(context.Background()); err != nil || n != 0 {
		t.Fatalf("chạy lại phải không đổi gì: %d %v", n, err)
	}
	// trigger giờ cập nhật bật lại sau khi chuẩn hoá
	e.roExec(t, `UPDATE houses SET floors = 2 WHERE id = $1`, id)
	if at := roOne[time.Time](t, e, `SELECT updated_at FROM houses WHERE id = $1`, id); !at.After(before) {
		t.Fatal("trigger giờ cập nhật chưa bật lại")
	}
}

// Gemini hết tiền (402) làm hồ sơ nháp "AI lỗi": máy chủ khởi động lại thì AI đọc lại; hồ sơ đã gửi không đọc lại.
func TestFailedAIDraftsReadAgain(t *testing.T) {
	t.Parallel()
	fa := &roAI{}
	e := newTestEnv(t, func(s *envSettings) { s.ai = fa })
	ctv := e.register(t, "CTV AI lỗi")
	r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{photo(t, 62000), photo(t, 62001)}, map[string]string{"meta": cameraMeta(2, 10.80)})
	var up uploadRes
	decodeData(t, r, &up)
	e.house.Wait()
	sent := e.roHouseAI(t, ctv, 5, 62100, 11.80)
	e.roExec(t, `UPDATE houses SET ai_state = 'loi'`)

	if err := e.house.ResumeAI(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.house.Wait()
	if s := roOne[string](t, e, `SELECT ai_state FROM houses WHERE id = $1`, *up.HouseID); s != model.AIDone {
		t.Fatalf("hồ sơ nháp AI lỗi chưa được đọc lại: %q", s)
	}
	if s := roOne[string](t, e, `SELECT ai_state FROM houses WHERE id = $1`, sent); s != model.AIFailed {
		t.Fatalf("hồ sơ đã gửi bị đọc lại: %q", s)
	}
}
