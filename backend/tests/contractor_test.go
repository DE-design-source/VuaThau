package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"vuathau/backend/internal/integration/lark"
	"vuathau/backend/internal/model"
)

// Trang Nhà thầu (góp ý 23/11/2026): đăng ký qua form Lark + trích từ ảnh CTV, gộp theo SĐT (84xxx = 0xxx);
// chi tiết có công trình CTV chụp; kế toán xem được, CTV không; nút Thêm nhà thầu có link form.
func TestContractors(t *testing.T) {
	t.Parallel()
	fl := &fakeLark{}
	e := newTestEnv(t, func(s *envSettings) { s.ntLark = fl })
	admin := e.staff(t, "admin")
	kt := e.staff(t, "ketoan")
	ctv := e.register(t, "CTV chụp nhà thầu")
	phone := e.newPhone()
	hid := e.newHouseP(t, ctv, 5, 9100, 10.78, phone)
	other := e.newPhone()
	e.newHouseP(t, ctv, 5, 9200, 10.79, other)

	fl.recs = []lark.Record{
		larkRec(t, `{"record_id":"n1","fields":{"Tên công ty / Cá nhân":"Công ty TNHH Hùng Phát","Số điện thoại (có Zalo)":"84`+phone[1:]+`",
			"Loại hình":"Công ty","Vai trò":"Tổng thầu","Tỉnh/thành phố nhận thi công":"TP. Hồ Chí Minh","Số năm kinh nghiệm thi công":"Trên 10 năm",
			"Giá trị công trình thường nhận":"Từ 2 đến 10 tỷ","Lĩnh vực thi công":["Xây dựng phần thô","Nội thất"],"Xác minh tham gia":true,
			"Submitted on":1794155102000,"Họ tên người liên hệ":"Anh Hùng"}}`),
		larkRec(t, `{"record_id":"n2","fields":{"Tên công ty / Cá nhân":"Tổ đội Minh","Loại hình":"Tổ đội"}}`),
		larkRec(t, `{"record_id":"n3","fields":{"Ghi chú":"dòng trống"}}`),
	}
	ctx := context.Background()
	if n, err := e.nt.SyncLark(ctx); err != nil || n != 2 {
		t.Fatalf("đồng bộ form nhà thầu: %d %v", n, err)
	}
	if n, err := e.nt.SyncLark(ctx); err != nil || n != 2 { // đọc lại: cập nhật, không thêm dòng
		t.Fatalf("đọc lại: %d %v", n, err)
	}
	var cnt int
	_ = e.db.QueryRow(ctx, `SELECT count(*) FROM contractors`).Scan(&cnt)
	if cnt != 2 {
		t.Fatalf("bảng contractors có %d dòng", cnt)
	}

	type row struct {
		Key, Name, Kind, Role, Status, Areas string
		Total                                int
		Registered, Photo                    bool
	}
	var list struct {
		Rows    []row  `json:"rows"`
		FormURL string `json:"form_url"`
	}
	// kế toán không có trang Nhà thầu (phân quyền v0.5); người kiểm duyệt xem được
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/contractors", kt.AccessToken, nil), http.StatusForbidden)
	r := e.do(t, http.MethodGet, "/api/v1/contractors", e.staff(t, model.RoleKiemDuyet).AccessToken, nil)
	if r.Status != http.StatusOK {
		t.Fatalf("người kiểm duyệt xem danh sách: %d", r.Status)
	}
	_ = json.Unmarshal(r.Body.Data, &list)
	if list.FormURL == "" {
		t.Fatal("thiếu link form Thêm nhà thầu")
	}
	byKey := map[string]row{}
	for _, x := range list.Rows {
		byKey[x.Key] = x
	}
	hp := byKey[phone]
	if !hp.Registered || !hp.Photo || hp.Total != 1 || hp.Status != "Chưa thẩm định" || hp.Name != "Công ty TNHH Hùng Phát" || hp.Role != "Tổng thầu" {
		t.Fatalf("nhà thầu đăng ký + ảnh CTV chưa gộp đúng: %+v", hp)
	}
	if o := byKey[other]; o.Registered || !o.Photo || o.Status != "Từ ảnh CTV" {
		t.Fatalf("nhà thầu chỉ có từ ảnh: %+v", o)
	}
	found := false
	for _, x := range list.Rows {
		if x.Name == "Tổ đội Minh" {
			found = x.Registered && x.Status == "Chưa thẩm định" && x.Kind == "Tổ đội"
		}
	}
	if !found {
		t.Fatal("thiếu nhà thầu đăng ký không có SĐT")
	}

	var d struct {
		Name    string `json:"name"`
		Profile *struct {
			Contact string   `json:"contact"`
			Fields  []string `json:"fields"`
		} `json:"profile"`
		Projects []struct {
			ID int64 `json:"id"`
		} `json:"projects"`
	}
	r = e.do(t, http.MethodGet, "/api/v1/contractors/"+phone, admin.AccessToken, nil)
	_ = json.Unmarshal(r.Body.Data, &d)
	if r.Status != http.StatusOK || d.Profile == nil || d.Profile.Contact != "Anh Hùng" || len(d.Profile.Fields) != 2 || len(d.Projects) != 1 || d.Projects[0].ID != hid {
		t.Fatalf("chi tiết nhà thầu: %d %+v", r.Status, d)
	}
	// Gộp nhà thầu (slide 1 deck Mai): dòng chỉ từ ảnh CTV gộp vào nhà thầu đăng ký; tách lại được
	merge := func(tok, key, into string) int {
		return e.do(t, http.MethodPost, "/api/v1/contractors/"+key+"/merge", tok, map[string]string{"into": into}).Status
	}
	if s := merge(kt.AccessToken, other, phone); s != http.StatusForbidden {
		t.Fatalf("kế toán gộp nhà thầu: %d", s)
	}
	if s := merge(admin.AccessToken, phone, other); s != http.StatusBadRequest {
		t.Fatalf("gộp nhà thầu đã đăng ký vào dòng khác: %d", s)
	}
	if s := merge(admin.AccessToken, other, phone); s != http.StatusOK {
		t.Fatalf("gộp nhà thầu: %d", s)
	}
	r = e.do(t, http.MethodGet, "/api/v1/contractors/"+phone, admin.AccessToken, nil)
	_ = json.Unmarshal(r.Body.Data, &d)
	if len(d.Projects) != 2 {
		t.Fatalf("sau khi gộp nhà thầu có %d công trình", len(d.Projects))
	}
	if r := e.do(t, http.MethodGet, "/api/v1/contractors/"+other, admin.AccessToken, nil); r.Status != http.StatusNotFound {
		t.Fatalf("dòng đã gộp còn mở được: %d", r.Status)
	}
	// bản đồ admin "Xem bản đồ" của nhà thầu: có cả công trình của nhóm đã gộp, link nhà thầu trên thẻ là khoá mới
	var mp struct {
		Points []struct {
			ContractorKey string `json:"contractor_key"`
		} `json:"points"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/map?contractor="+phone, admin.AccessToken, nil), &mp)
	if len(mp.Points) != 2 || mp.Points[0].ContractorKey != phone || mp.Points[1].ContractorKey != phone {
		t.Fatalf("bản đồ nhà thầu sau khi gộp: %+v", mp.Points)
	}
	if r := e.do(t, http.MethodPost, "/api/v1/contractors/"+phone+"/unmerge", admin.AccessToken, map[string]string{"from": other}); r.Status != http.StatusOK {
		t.Fatalf("tách nhà thầu: %d", r.Status)
	}
	r = e.do(t, http.MethodGet, "/api/v1/contractors/"+phone, admin.AccessToken, nil)
	_ = json.Unmarshal(r.Body.Data, &d)
	if len(d.Projects) != 1 {
		t.Fatalf("sau khi tách nhà thầu có %d công trình", len(d.Projects))
	}
	if r := e.do(t, http.MethodGet, "/api/v1/contractors/0000", admin.AccessToken, nil); r.Status != http.StatusNotFound {
		t.Fatalf("nhà thầu không có: %d", r.Status)
	}
	if r := e.do(t, http.MethodGet, "/api/v1/contractors", ctv.AccessToken, nil); r.Status != http.StatusForbidden {
		t.Fatalf("CTV xem trang nhà thầu: %d", r.Status)
	}

	// bản free xem chi tiết công trình (không đăng nhập): có ảnh link ký, không SĐT nhà thầu
	r = e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/public/projects/%d", hid), "", nil)
	if r.Status != http.StatusOK {
		t.Fatalf("chi tiết công khai: %d", r.Status)
	}
	var pp map[string]any
	_ = json.Unmarshal(r.Body.Data, &pp)
	if _, leak := pp["contractor_phone"]; leak {
		t.Fatal("chi tiết công khai lộ SĐT nhà thầu")
	}
	if ps, _ := pp["photos"].([]any); len(ps) != 5 {
		t.Fatalf("chi tiết công khai: %d ảnh", len(ps))
	}
	if r := e.do(t, http.MethodGet, "/api/v1/public/projects/999999", "", nil); r.Status != http.StatusNotFound {
		t.Fatalf("công trình không có: %d", r.Status)
	}

	// quy tắc xếp ảnh (trang Cấu hình): mặc định ảnh đẹp nhất làm ảnh đại diện; sai mã: 400; kế toán không sửa được
	var rules struct {
		PhotoOrder string `json:"photo_order"`
	}
	r = e.do(t, http.MethodGet, "/api/v1/settings/ai-rules", admin.AccessToken, nil)
	_ = json.Unmarshal(r.Body.Data, &rules)
	if rules.PhotoOrder != "cover_first" {
		t.Fatalf("quy tắc xếp ảnh mặc định: %q", rules.PhotoOrder)
	}
	if r := e.do(t, http.MethodPut, "/api/v1/settings/photo-order", admin.AccessToken, map[string]string{"order": "xx"}); r.Status != http.StatusBadRequest {
		t.Fatalf("sai mã: %d", r.Status)
	}
	if r := e.do(t, http.MethodPut, "/api/v1/settings/photo-order", kt.AccessToken, map[string]string{"order": "time"}); r.Status != http.StatusForbidden {
		t.Fatalf("kế toán sửa: %d", r.Status)
	}
	if r := e.do(t, http.MethodPut, "/api/v1/settings/photo-order", admin.AccessToken, map[string]string{"order": "time"}); r.Status != http.StatusOK {
		t.Fatalf("lưu quy tắc: %d", r.Status)
	}
	r = e.do(t, http.MethodGet, "/api/v1/settings/ai-rules", admin.AccessToken, nil)
	_ = json.Unmarshal(r.Body.Data, &rules)
	if rules.PhotoOrder != "time" {
		t.Fatalf("quy tắc sau khi lưu: %q", rules.PhotoOrder)
	}
	if r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", hid), admin.AccessToken, nil); r.Status != http.StatusOK {
		t.Fatalf("xem hồ sơ sau khi đổi quy tắc: %d", r.Status)
	}
}

// Đồng bộ form Lark: nhà thầu đã tích "Xác minh tham gia" tự có tài khoản app (đăng nhập bằng SĐT, hồ sơ công ty điền sẵn);
// chưa xác minh thì không có tài khoản, đăng nhập "Nhà thầu" được báo đang xác minh; SĐT của CTV không bị đổi vai trò;
// đồng bộ lại không tạo trùng, không ghi đè tên công ty nhà thầu đã tự sửa.
func TestContractorLarkAccounts(t *testing.T) {
	t.Parallel()
	fl := &fakeLark{}
	e := newTestEnv(t, func(s *envSettings) { s.ntLark = fl })
	verified, pending, ctvPhone := e.newPhone(), e.newPhone(), e.newPhone()
	ctv := e.register(t, "CTV có SĐT trùng form")
	_ = ctv
	if _, err := e.db.Exec(context.Background(), `UPDATE users SET username = $1 WHERE id = $2`, ctvPhone, ctv.User.ID); err != nil {
		t.Fatal(err)
	}
	fl.recs = []lark.Record{
		larkRec(t, `{"record_id":"a1","fields":{"Tên công ty / Cá nhân":"Công ty Smartcons","Số điện thoại (có Zalo)":"`+verified+`",
			"Họ tên người liên hệ":"Anh Hưng","Tỉnh/thành phố nhận thi công":"TP. Hồ Chí Minh","Xác minh tham gia":true}}`),
		larkRec(t, `{"record_id":"a2","fields":{"Tên công ty / Cá nhân":"Tổ đội Minh","Số điện thoại (có Zalo)":"`+pending+`"}}`),
		larkRec(t, `{"record_id":"a3","fields":{"Tên công ty / Cá nhân":"Trùng CTV","Số điện thoại (có Zalo)":"`+ctvPhone+`","Xác minh tham gia":true}}`),
	}
	ctx := context.Background()
	if _, err := e.nt.SyncLark(ctx); err != nil {
		t.Fatal(err)
	}
	phoneLogin := func(p string) apiResp {
		t.Helper()
		return e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": p, "as": "nhathau"})
	}
	// đã xác minh: vào được, hồ sơ công ty điền sẵn, có nhãn đã xác minh
	r := phoneLogin(verified)
	expectStatus(t, r, http.StatusOK)
	var lg struct {
		Registered  bool       `json:"registered"`
		AccessToken string     `json:"access_token"`
		User        model.User `json:"user"`
	}
	decodeData(t, r, &lg)
	if !lg.Registered || lg.User.Role != model.RoleNhaThau || lg.User.Name != "Anh Hưng" {
		t.Fatalf("nhà thầu đã xác minh: %s", r.Raw)
	}
	var home struct {
		Profile struct {
			Company  string `json:"company"`
			Regions  string `json:"regions"`
			Verified bool   `json:"verified"`
		} `json:"profile"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/nt/home", lg.AccessToken, nil), &home)
	if home.Profile.Company != "Công Ty Smartcons" || home.Profile.Regions != "TP. Hồ Chí Minh" || !home.Profile.Verified {
		t.Fatalf("hồ sơ công ty: %+v", home.Profile)
	}
	// chưa xác minh: chưa có tài khoản, báo đang xác minh
	r = phoneLogin(pending)
	var pd struct {
		Registered bool `json:"registered"`
		NTPending  bool `json:"nt_pending"`
	}
	decodeData(t, r, &pd)
	if pd.Registered || !pd.NTPending {
		t.Fatalf("chưa xác minh: %s", r.Raw)
	}
	// SĐT của CTV điền form nhà thầu: có thêm tài khoản nhà thầu riêng (1 SĐT nhiều vai trò, 31/12/2026), CTV giữ nguyên
	r = phoneLogin(ctvPhone)
	expectStatus(t, r, http.StatusOK)
	var both struct {
		User model.User `json:"user"`
	}
	decodeData(t, r, &both)
	if both.User.Role != model.RoleNhaThau || both.User.ID == ctv.User.ID {
		t.Fatalf("số CTV ở ô Nhà thầu: %s", r.Raw)
	}
	r = e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": ctvPhone, "as": "ctv"})
	decodeData(t, r, &both)
	if both.User.ID != ctv.User.ID {
		t.Fatalf("số CTV ở ô CTV: %s", r.Raw)
	}

	// nhà thầu tự sửa tên công ty; đồng bộ lại không ghi đè, không tạo trùng
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/nt/profile", lg.AccessToken, map[string]any{"company": "Smartcons Việt Nam"}), http.StatusOK)
	// tích xác minh cho dòng thứ 2 trên Lark -> lượt sau có tài khoản
	fl.recs[1] = larkRec(t, `{"record_id":"a2","fields":{"Tên công ty / Cá nhân":"Tổ đội Minh","Số điện thoại (có Zalo)":"`+pending+`","Xác minh tham gia":true}}`)
	if _, err := e.nt.SyncLark(ctx); err != nil {
		t.Fatal(err)
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/nt/home", lg.AccessToken, nil), &home)
	if home.Profile.Company != "Smartcons Việt Nam" {
		t.Fatalf("đồng bộ lại ghi đè tên công ty: %q", home.Profile.Company)
	}
	var n int
	_ = e.db.QueryRow(ctx, `SELECT count(*) FROM users WHERE role = 'nhathau' AND username IN ($1, $2)`, verified, pending).Scan(&n)
	if n != 2 {
		t.Fatalf("tài khoản nhà thầu: %d", n)
	}
	decodeData(t, phoneLogin(pending), &lg)
	if !lg.Registered || lg.User.Name != "Tổ đội Minh" {
		t.Fatalf("vừa xác minh: %+v", lg)
	}

	// bỏ tích "Xác minh tham gia" của Smartcons trên Lark -> khoá, phiên đang mở hết hiệu lực, đăng nhập báo đang xác minh lại
	r = phoneLogin(verified)
	decodeData(t, r, &lg)
	oldTok := lg.AccessToken
	fl.recs[0] = larkRec(t, `{"record_id":"a1","fields":{"Tên công ty / Cá nhân":"Công ty Smartcons","Số điện thoại (có Zalo)":"`+verified+`","Họ tên người liên hệ":"Anh Hưng","Xác minh tham gia":false}}`)
	if _, err := e.nt.SyncLark(ctx); err != nil {
		t.Fatal(err)
	}
	if st := e.do(t, http.MethodGet, "/api/v1/nt/home", oldTok, nil).Status; st == http.StatusOK {
		t.Fatalf("phiên cũ vẫn dùng được sau khi khoá")
	}
	r = phoneLogin(verified)
	if r.Status == http.StatusOK || !strings.Contains(string(r.Raw), "xác minh lại") {
		t.Fatalf("bỏ tích: %d %s", r.Status, r.Raw)
	}
	// tích lại -> mở, dữ liệu vẫn còn
	fl.recs[0] = larkRec(t, `{"record_id":"a1","fields":{"Tên công ty / Cá nhân":"Công ty Smartcons","Số điện thoại (có Zalo)":"`+verified+`","Họ tên người liên hệ":"Anh Hưng","Xác minh tham gia":true}}`)
	if _, err := e.nt.SyncLark(ctx); err != nil {
		t.Fatal(err)
	}
	r = phoneLogin(verified)
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &lg)
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/nt/home", lg.AccessToken, nil), &home)
	if home.Profile.Company != "Smartcons Việt Nam" || !home.Profile.Verified {
		t.Fatalf("mở lại: %+v", home.Profile)
	}
	// cùng SĐT đăng ký thêm 1 dòng chưa tích: vẫn coi là đã xác minh, không khoá
	fl.recs = append(fl.recs, larkRec(t, `{"record_id":"a4","fields":{"Tên công ty / Cá nhân":"Smartcons (đăng ký lại)","Số điện thoại (có Zalo)":"`+verified+`"}}`))
	if _, err := e.nt.SyncLark(ctx); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, phoneLogin(verified), http.StatusOK)
	// admin khoá tay: đồng bộ (vẫn đang tích) không tự mở
	var uid int64
	_ = e.db.QueryRow(ctx, `SELECT id FROM users WHERE username = $1`, verified).Scan(&uid)
	if _, err := e.db.Exec(ctx, `UPDATE users SET locked = 1 WHERE id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.nt.SyncLark(ctx); err != nil {
		t.Fatal(err)
	}
	if r := phoneLogin(verified); r.Status == http.StatusOK {
		t.Fatalf("đồng bộ mở khoá của admin: %s", r.Raw)
	}
}

// fakeLarkWriter: bảng Lark nhà thầu ghi được; failOn: ô có tên này làm lần ghi lỗi (giả lập sai kiểu cột).
type fakeLarkWriter struct {
	fakeLark
	cols   []lark.Field
	failOn string
	mu     sync.Mutex
	rows   []map[string]any
}

func (f *fakeLarkWriter) Fields(context.Context) ([]lark.Field, error) { return f.cols, nil }

func (f *fakeLarkWriter) AddRecord(_ context.Context, row map[string]any) (string, error) {
	if _, bad := row[f.failOn]; bad && f.failOn != "" {
		return "", fmt.Errorf("lark: mã 1254060 TextFieldConvFail")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rows = append(f.rows, row)
	return fmt.Sprintf("rec%d", len(f.rows)), nil
}

// waitRow: chờ lượt ghi Lark chạy nền xong.
func (f *fakeLarkWriter) waitRow(t *testing.T) map[string]any {
	t.Helper()
	for i := 0; i < 100; i++ {
		f.mu.Lock()
		if len(f.rows) > 0 {
			r := f.rows[len(f.rows)-1]
			f.mu.Unlock()
			return r
		}
		f.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("chưa ghi dòng nào vào Lark")
	return nil
}

func larkCols(t *testing.T) []lark.Field {
	t.Helper()
	var cols []lark.Field
	if err := json.Unmarshal([]byte(`[
		{"field_name":"Tên công ty / Cá nhân","type":1},
		{"field_name":"Số điện thoại (có Zalo)","type":13},
		{"field_name":"Họ tên người liên hệ","type":1},
		{"field_name":"Vai trò","type":3,"property":{"options":[{"name":"Nhà thầu"},{"name":"Tư vấn"}]}},
		{"field_name":"Lĩnh vực thi công","type":4,"property":{"options":[{"name":"Biệt thự"},{"name":"Nhà phố"}]}},
		{"field_name":"Tỉnh/thành phố nhận thi công","type":4,"property":{"options":[{"name":"TP. Hồ Chí Minh"}]}},
		{"field_name":"Xác minh tham gia","type":7},
		{"field_name":"Submitted on","type":1001},
		{"field_name":"Ghi chú","type":1}]`), &cols); err != nil {
		t.Fatal(err)
	}
	return cols
}

// Màn Tạo tài khoản 3 lựa chọn (góp ý slide 24/11): Tổ đội đăng ký như CTV (vào ngay, loại "Tổ đội", công ty + hạng mục
// ở ghi chú). Nhà thầu đăng ký (góp ý 08/12/2026): vào app ngay, không chờ xác minh; SĐT ghi thêm vào bảng Lark.
func TestRegisterRoles(t *testing.T) {
	t.Parallel()
	fl := &fakeLarkWriter{cols: larkCols(t)}
	e := newTestEnv(t, func(s *envSettings) { s.ntLark = fl })
	admin := e.staff(t, model.RoleAdmin)
	ctx := context.Background()

	// tổ đội
	td := e.newPhone()
	body := map[string]any{"name": "Đội anh Tâm", "phone": td, "bank_name": "Vietcombank", "bank_no": "0123456789", "bank_owner": "NGUYEN VAN TAM",
		"role": "todoi", "company": "Tổ đội Tâm", "categories": []string{"Nhà phố", "Sửa chữa"}, "province": "TP. Hồ Chí Minh", "ward": "Phường An Khánh", "street": "1 Lê Lợi"}
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/register", "", body), http.StatusCreated)
	var kind, region, note string
	if err := e.db.QueryRow(ctx, `SELECT kind, region, note FROM users WHERE username = $1`, td).Scan(&kind, &region, &note); err != nil {
		t.Fatal(err)
	}
	if kind != "Tổ đội" || region != "VN79" || !strings.Contains(note, "Công ty: Tổ đội Tâm") || !strings.Contains(note, "Hạng mục: Nhà phố, Sửa chữa") {
		t.Fatalf("tổ đội: %q %q %q", kind, region, note)
	}

	// nhà thầu: đăng ký -> nhận token, vào app ngay, hồ sơ công ty điền sẵn
	nt := e.newPhone()
	reg := map[string]any{"name": "Anh Bình", "phone": nt, "company": "Cty xd Hồng Phát", "categories": []string{"Biệt thự", "Kho xưởng"},
		"province": "TP. Hồ Chí Minh", "street": "5 Lê Lợi"}
	rr := e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", reg)
	expectStatus(t, rr, http.StatusCreated)
	var rg struct {
		Message     string     `json:"message"`
		AccessToken string     `json:"access_token"`
		User        model.User `json:"user"`
	}
	decodeData(t, rr, &rg)
	if rg.AccessToken == "" || rg.User.Role != model.RoleNhaThau || rg.User.Name != "Anh Bình" || rg.Message == "" {
		t.Fatalf("đăng ký nhà thầu: %s", rr.Raw)
	}
	var home struct {
		Profile struct {
			Company string `json:"company"`
		} `json:"profile"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/nt/home", rg.AccessToken, nil), &home)
	if home.Profile.Company != "Công Ty XD Hồng Phát" {
		t.Fatalf("hồ sơ: %+v", home)
	}
	// SĐT đăng ký về bảng Lark: đúng cột, ô chọn chỉ lấy giá trị có sẵn, phần thiếu vào Ghi chú, tích xác minh
	row := fl.waitRow(t)
	note, _ = row["Ghi chú"].(string)
	if row["Số điện thoại (có Zalo)"] != nt || row["Tên công ty / Cá nhân"] != "Công Ty XD Hồng Phát" || row["Họ tên người liên hệ"] != "Anh Bình" ||
		row["Vai trò"] != "Nhà thầu" || row["Xác minh tham gia"] != true || fmt.Sprint(row["Lĩnh vực thi công"]) != "[Biệt thự]" ||
		fmt.Sprint(row["Tỉnh/thành phố nhận thi công"]) != "[TP. Hồ Chí Minh]" || !strings.Contains(note, "Kho xưởng") ||
		!strings.Contains(note, "5 Lê Lợi") || row["Submitted on"] != nil {
		t.Fatalf("dòng Lark: %+v", row)
	}
	// đăng nhập lại bằng SĐT: vào được
	r := e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": nt, "as": "nhathau"})
	expectStatus(t, r, http.StatusOK)
	var lg struct {
		AccessToken string     `json:"access_token"`
		User        model.User `json:"user"`
	}
	decodeData(t, r, &lg)
	if lg.User.Role != model.RoleNhaThau || lg.AccessToken == "" {
		t.Fatalf("đăng nhập lại: %s", r.Raw)
	}
	// lượt đồng bộ Lark đọc lại dòng vừa ghi mà admin đã bỏ tích (dòng khác vẫn tích): tài khoản tạo trong app không bị khoá
	fl.recs = []lark.Record{
		larkRec(t, `{"record_id":"rec1","fields":{"Tên công ty / Cá nhân":"Cty xd Hồng Phát","Số điện thoại (có Zalo)":"`+nt+`","Xác minh tham gia":false}}`),
		larkRec(t, `{"record_id":"other","fields":{"Tên công ty / Cá nhân":"Khác","Số điện thoại (có Zalo)":"`+e.newPhone()+`","Xác minh tham gia":true}}`),
	}
	if _, err := e.nt.SyncLark(ctx); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": nt, "as": "nhathau"}), http.StatusOK)
	// danh sách nhà thầu của admin: có dòng tự đăng ký trong app
	var list struct {
		Rows []struct {
			Key     string `json:"key"`
			FromApp bool   `json:"from_app"`
			Status  string `json:"status"`
		} `json:"rows"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/contractors", admin.AccessToken, nil), &list)
	found := false
	for _, r := range list.Rows {
		if r.Key == nt && r.FromApp && r.Status == "Chưa thẩm định" { // xác minh tài khoản không ra nhãn Đã thẩm định (slide 29/12/2026)
			found = true
		}
	}
	if !found {
		t.Fatalf("danh sách nhà thầu: %+v", list.Rows)
	}
	// đăng ký lại số đã có tài khoản -> 409; CTV không xác minh được
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", reg), http.StatusConflict)
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/contractors/"+nt+"/verify", e.register(t, "CTV").AccessToken, map[string]string{}), http.StatusForbidden)
}

// Ghi Lark lỗi vì kiểu cột (vd cột Vai trò không nhận giá trị): ghi lại bản rút gọn (SĐT, tên, người liên hệ, ghi chú);
// đăng ký vẫn thành công.
func TestRegisterNTLarkFallback(t *testing.T) {
	t.Parallel()
	fl := &fakeLarkWriter{cols: larkCols(t), failOn: "Vai trò"}
	e := newTestEnv(t, func(s *envSettings) { s.ntLark = fl })
	nt := e.newPhone()
	reg := map[string]any{"name": "Chị Lan", "phone": nt, "company": "Cty Lan Anh", "categories": []string{"Nhà phố"}, "province": "TP. Hồ Chí Minh"}
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", reg), http.StatusCreated)
	row := fl.waitRow(t)
	note, _ := row["Ghi chú"].(string)
	if row["Số điện thoại (có Zalo)"] != nt || row["Tên công ty / Cá nhân"] != "Công Ty Lan Anh" || row["Vai trò"] != nil ||
		row["Xác minh tham gia"] != nil || !strings.Contains(note, "Nhà phố") || !strings.Contains(note, "TP. Hồ Chí Minh") {
		t.Fatalf("dòng Lark rút gọn: %+v", row)
	}
}

// Cá nhân đăng ký trong app: không cần tên công ty, vào app như nhà thầu, hồ sơ mang tên người, loại Cá nhân.
func TestRegisterNTPersonal(t *testing.T) {
	t.Parallel()
	fl := &fakeLarkWriter{cols: larkCols(t)}
	e := newTestEnv(t, func(s *envSettings) { s.ntLark = fl })
	nt := e.newPhone()
	reg := map[string]any{"name": "Nguyễn Văn A", "phone": nt, "kind": "ca_nhan",
		"needs": []string{"Chụp ảnh công trình", "Theo dõi công trình"}, "province": "TP. Hồ Chí Minh"}
	rr := e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", reg)
	expectStatus(t, rr, http.StatusCreated)
	var rg struct {
		Message     string     `json:"message"`
		AccessToken string     `json:"access_token"`
		User        model.User `json:"user"`
	}
	decodeData(t, rr, &rg)
	if rg.AccessToken == "" || rg.User.Role != model.RoleNhaThau || !strings.Contains(rg.Message, "cá nhân") {
		t.Fatalf("đăng ký cá nhân: %s", rr.Raw)
	}
	var home struct {
		Profile struct {
			Company string `json:"company"`
		} `json:"profile"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/nt/home", rg.AccessToken, nil), &home)
	if home.Profile.Company != "Nguyễn Văn A" {
		t.Fatalf("hồ sơ cá nhân: %+v", home)
	}
	row := fl.waitRow(t)
	note, _ := row["Ghi chú"].(string)
	if row["Tên công ty / Cá nhân"] != "Nguyễn Văn A" || !strings.Contains(note, "Theo dõi công trình") {
		t.Fatalf("dòng Lark cá nhân: %+v", row)
	}
	// "Để sau": chưa có họ tên vẫn tạo được, tên và tên công ty để trống (không lấy SĐT in lên ảnh);
	// SĐT sai -> 400; doanh nghiệp vẫn bắt buộc tên công ty
	later := e.newPhone()
	rr = e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", map[string]any{"phone": later, "kind": "ca_nhan"})
	expectStatus(t, rr, http.StatusCreated)
	decodeData(t, rr, &rg)
	if rg.User.Name != "" || rg.AccessToken == "" || !strings.Contains(rg.Message, later) {
		t.Fatalf("cá nhân để sau: %s", rr.Raw)
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/nt/home", rg.AccessToken, nil), &home)
	if home.Profile.Company != "" {
		t.Fatalf("cá nhân để sau: tên công ty phải trống, có %q", home.Profile.Company)
	}
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", map[string]any{"phone": "123", "kind": "ca_nhan"}), http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", map[string]any{"name": "B", "phone": e.newPhone()}), http.StatusBadRequest)
}

// SĐT từng tự xoá tài khoản rồi đăng ký lại trong app: phải có token vào app ngay (trước đây chỉ trả câu
// "Đã tạo tài khoản" mà không có tài khoản, app đứng ở màn Bước 2/2).
func TestRegisterNTAfterSelfDelete(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t, func(s *envSettings) { s.ntLark = &fakeLarkWriter{cols: larkCols(t)} })
	phone := e.newPhone()
	reg := map[string]any{"name": "Mai", "phone": phone, "kind": "ca_nhan", "needs": []string{"Chụp ảnh công trình"}}
	var rg struct {
		AccessToken string `json:"access_token"`
	}
	rr := e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", reg)
	expectStatus(t, rr, http.StatusCreated)
	decodeData(t, rr, &rg)
	expectStatus(t, e.do(t, http.MethodDelete, "/api/v1/me", rg.AccessToken, nil), http.StatusOK)

	rg.AccessToken = ""
	rr = e.do(t, http.MethodPost, "/api/v1/auth/register-nt", "", reg)
	expectStatus(t, rr, http.StatusCreated)
	decodeData(t, rr, &rg)
	if rg.AccessToken == "" {
		t.Fatalf("đăng ký lại sau khi xoá: không có token: %s", rr.Raw)
	}
	expectStatus(t, e.do(t, http.MethodGet, "/api/v1/me", rg.AccessToken, nil), http.StatusOK)
}
