package tests

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// 22/12/2026: CTV chỉ nộp ảnh chụp bằng máy ảnh trong app (app gửi kèm giờ chụp "t"). Ảnh chọn từ thư viện
// (Timemark...) không có "t" thì bị từ chối, lúc tạo hồ sơ lẫn lúc thêm ảnh. Admin thêm ảnh trên web vẫn được.
func TestCTVOnlyAppCameraPhotos(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv, admin := e.register(t, "CTV chọn ảnh thư viện"), e.staff(t, model.RoleAdmin)

	// Tạo hồ sơ bằng ảnh thư viện: không ảnh nào nhận, không tạo hồ sơ.
	r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{photo(t, 22120), photo(t, 22121)}, nil)
	expectStatus(t, r, http.StatusOK)
	var up uploadRes
	decodeData(t, r, &up)
	if up.HouseID != nil || len(up.Messages) != 2 || !strings.Contains(up.Messages[0], service.ErrNotAppCamera) {
		t.Fatalf("ảnh thư viện phải bị từ chối: %s", r.Raw)
	}

	// Ảnh máy ảnh app (có "t") nhận; lẫn 1 ảnh không có "t" thì chỉ ảnh đó bị từ chối.
	now := time.Now().In(service.VN).Format("2006-01-02 15:04")
	meta := `[{"t":"` + now + `","lat":10.22,"lng":106.7},{}]`
	r = e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{photo(t, 22122), photo(t, 22123)}, map[string]string{"meta": meta})
	expectStatus(t, r, http.StatusCreated)
	decodeData(t, r, &up)
	if up.HouseID == nil || up.Added != 1 || len(up.Messages) != 1 || !strings.Contains(up.Messages[0], service.ErrNotAppCamera) {
		t.Fatalf("muốn nhận 1 ảnh app, từ chối 1 ảnh thư viện: %s", r.Raw)
	}
	hid := *up.HouseID

	// Thêm ảnh thư viện vào hồ sơ đã có: từ chối.
	r = e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos", hid), ctv.AccessToken, "files", [][]byte{photo(t, 22124)}, nil)
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &up)
	if up.Added != 0 || len(up.Messages) != 1 || !strings.Contains(up.Messages[0], service.ErrNotAppCamera) {
		t.Fatalf("thêm ảnh thư viện phải bị từ chối: %s", r.Raw)
	}

	// Admin thêm ảnh trên web (không có "t"): vẫn nhận.
	r = e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos/admin", hid), admin.AccessToken, "files", [][]byte{photo(t, 22125)}, nil)
	expectStatus(t, r, http.StatusOK)
	if n := roOne[int](t, e, `SELECT count(*) FROM photos WHERE house_id = $1`, hid); n != 2 {
		t.Fatalf("%d ảnh trong hồ sơ (muốn 2: 1 ảnh app + 1 ảnh admin)", n)
	}
}

// Góp ý 23/12/2026: admin thêm ảnh tự do, ảnh gần giống ảnh hồ sơ khác không bị đánh dấu trùng (vẫn tính tiền).
// CTV nộp ảnh gần giống thì vẫn bị đánh dấu trùng như cũ.
func TestAdminAddPhotosNoDupMark(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	a, b, admin := e.register(t, "CTV hồ sơ gốc"), e.register(t, "CTV hồ sơ khác"), e.staff(t, model.RoleAdmin)
	orig := photo(t, 23120)
	r := e.upload(t, "/api/v1/houses", a.AccessToken, "files", [][]byte{orig}, map[string]string{"meta": cameraMeta(1, 10.31)})
	expectStatus(t, r, http.StatusCreated)
	r = e.upload(t, "/api/v1/houses", b.AccessToken, "files", [][]byte{photo(t, 23121)}, map[string]string{"meta": cameraMeta(1, 10.32)})
	expectStatus(t, r, http.StatusCreated)
	var up uploadRes
	decodeData(t, r, &up)
	hid := *up.HouseID

	// CTV nộp bản sao gần giống: vẫn bị đánh dấu trùng.
	r = e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos", hid), b.AccessToken, "files", [][]byte{reencode(t, orig)}, map[string]string{"meta": cameraMeta(1, 10.32)})
	expectStatus(t, r, http.StatusOK)
	if n := roOne[int](t, e, `SELECT count(*) FROM photos WHERE house_id = $1 AND dup_of IS NOT NULL`, hid); n != 1 {
		t.Fatalf("ảnh CTV gần giống phải bị đánh dấu trùng: %d ảnh trùng", n)
	}

	// Admin thêm bản sao gần giống khác: nhận, không đánh dấu trùng.
	again := reencode(t, reencode(t, orig))
	r = e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos/admin", hid), admin.AccessToken, "files", [][]byte{again}, nil)
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &up)
	if up.Added != 1 {
		t.Fatalf("admin thêm ảnh phải nhận: %s", r.Raw)
	}
	if n := roOne[int](t, e, `SELECT count(*) FROM photos WHERE house_id = $1 AND dup_of IS NOT NULL`, hid); n != 1 {
		t.Fatalf("ảnh admin thêm không được đánh dấu trùng: %d ảnh trùng (muốn 1, của CTV)", n)
	}

	// Đúng y file đã có ở hồ sơ khác: CTV bị chặn, admin thêm được; thêm lần 2 vào cùng hồ sơ thì báo đã có.
	r = e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos", hid), b.AccessToken, "files", [][]byte{orig}, map[string]string{"meta": cameraMeta(1, 10.32)})
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &up)
	if up.Added != 0 || len(up.Messages) != 1 || !strings.Contains(up.Messages[0], "đã nộp ở hồ sơ") {
		t.Fatalf("CTV nộp lại đúng file hồ sơ khác phải bị chặn: %s", r.Raw)
	}
	for i, want := range []string{"", "đã có trong hồ sơ"} {
		r = e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos/admin", hid), admin.AccessToken, "files", [][]byte{orig}, nil)
		expectStatus(t, r, http.StatusOK)
		decodeData(t, r, &up)
		if (want == "" && up.Added != 1) || (want != "" && (up.Added != 0 || len(up.Messages) != 1 || !strings.Contains(up.Messages[0], want))) {
			t.Fatalf("admin thêm đúng file hồ sơ khác, lần %d: %s", i+1, r.Raw)
		}
	}
	if n := roOne[int](t, e, `SELECT count(*) FROM photos WHERE sha256 = $1`, fmt.Sprintf("%x", sha256.Sum256(orig))); n != 2 {
		t.Fatalf("file phải nằm ở 2 hồ sơ: %d dòng", n)
	}
}

// 23/12/2026 (HS-01176): hồ sơ Chờ phân loại, admin thêm ảnh có biển, AI đọc ra nhà thầu: đủ địa chỉ + nhà thầu thì bỏ nhãn, duyệt được.
func TestLooseClearedWhenAIFillsContractor(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t, func(s *envSettings) { s.ai = &fakeAI{} })
	ctv, admin := e.register(t, "CTV Messenger"), e.staff(t, model.RoleAdmin)
	r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{photo(t, 23230)}, map[string]string{"meta": cameraMeta(1, 10.33)})
	expectStatus(t, r, http.StatusCreated)
	var up uploadRes
	decodeData(t, r, &up)
	hid := *up.HouseID
	wait := func(cond string) bool {
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if roOne[bool](t, e, `SELECT `+cond+` FROM houses WHERE id = $1`, hid) {
				return true
			}
		}
		return false
	}
	if !wait(`ai_state IN ('` + model.AIDone + `', '` + model.AIFailed + `')`) {
		t.Fatal("AI chưa đọc xong")
	}
	e.roExec(t, `UPDATE houses SET contractor_name = '', contractor_phone = '', address = 'Đường Số 2, Bình Thủy, Cần Thơ', status = 'cho_duyet', dup = $2 WHERE id = $1`,
		hid, model.LooseLabel+": ảnh Messenger chatbot không ghi hồ sơ, admin điền nhà thầu. Gần hồ sơ HS-00001 (cách khoảng 23m)")
	r = raReview(t, e, admin.AccessToken, hid, map[string]any{"action": "duyet"})
	expectStatus(t, r, http.StatusConflict)
	if !strings.Contains(string(r.Raw), "Chờ phân loại") {
		t.Fatalf("chưa đủ nhà thầu phải chặn duyệt vì Chờ phân loại: %s", r.Raw)
	}

	r = e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos/admin", hid), admin.AccessToken, "files", [][]byte{photo(t, 23231)}, nil)
	expectStatus(t, r, http.StatusOK)
	if !wait(`contractor_name <> '' AND dup NOT LIKE '` + model.LooseLabel + `%'`) {
		t.Fatalf("AI điền nhà thầu mà còn nhãn: %q", roOne[string](t, e, `SELECT dup FROM houses WHERE id = $1`, hid))
	}
	if d := roOne[string](t, e, `SELECT dup FROM houses WHERE id = $1`, hid); !strings.HasPrefix(d, "Gần hồ sơ") {
		t.Fatalf("cảnh báo trùng công trình phải giữ lại: %q", d)
	}
	expectStatus(t, raReview(t, e, admin.AccessToken, hid, map[string]any{"action": "duyet"}), http.StatusOK)
}

// 24/12/2026 (HS-00036): sale tìm đúng mã hồ sơ chưa duyệt thì được báo mã đó chưa duyệt, không lộ hồ sơ.
func TestSaleSearchPendingHouse(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv, admin, sale := e.register(t, "CTV chờ duyệt"), e.staff(t, model.RoleAdmin), e.staff(t, model.RoleSale)
	id := e.newHouse(t, ctv, 5, 24120, 10.51)
	search := func(tok string) service.SaleProjectList {
		r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/sale/projects?q=HS-%05d", id), tok, nil)
		expectStatus(t, r, http.StatusOK)
		var l service.SaleProjectList
		decodeData(t, r, &l)
		return l
	}
	if l := search(sale.AccessToken); len(l.Rows) != 0 || l.Pending != id {
		t.Fatalf("sale tìm hồ sơ chờ duyệt: %+v", l)
	}
	if l := search(admin.AccessToken); len(l.Rows) != 1 || l.Pending != 0 {
		t.Fatalf("admin thấy cả hồ sơ chờ duyệt: %+v", l)
	}
	expectStatus(t, raReview(t, e, admin.AccessToken, id, map[string]any{"action": "duyet"}), http.StatusOK)
	if l := search(sale.AccessToken); len(l.Rows) != 1 || l.Pending != 0 {
		t.Fatalf("duyệt xong sale phải thấy: %+v", l)
	}
}

// 24/12/2026 (góp ý 22/12, anh Phong vừa chụp vừa thẩm định): danh sách hồ sơ của admin đánh dấu hồ sơ đã có phiếu thẩm định.
func TestHouseListMarksAppraised(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv, admin, td := e.register(t, "CTV chụp thẩm định"), e.staff(t, model.RoleAdmin), e.staff(t, model.RoleThamDinh)
	a, b := e.newHouse(t, ctv, 5, 24410, 10.61), e.newHouse(t, ctv, 5, 24420, 10.63)
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d/appraisal", a), td.AccessToken,
		map[string]any{"scores": map[string]int{"mep": 3}, "note": "tốt"}), http.StatusOK)
	var list struct {
		Rows []model.House `json:"rows"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/houses", admin.AccessToken, nil), &list)
	got := map[int64]bool{}
	for _, h := range list.Rows {
		got[h.ID] = h.Appraised
	}
	if !got[a] || got[b] {
		t.Fatalf("nhãn thẩm định: %v (muốn %d có, %d không)", got, a, b)
	}
}
