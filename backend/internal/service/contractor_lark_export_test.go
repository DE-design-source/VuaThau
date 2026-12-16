package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"vuathau/backend/internal/integration/lark"
)

func ntCols() []lark.Field {
	sel := func(name string, opts ...string) lark.Field {
		f := lark.Field{Name: name, Type: larkSelect}
		for _, o := range opts {
			f.Property.Options = append(f.Property.Options, struct {
				Name string `json:"name"`
			}{o})
		}
		return f
	}
	return []lark.Field{
		{Name: "Tên nhà thầu", Type: larkText},
		{Name: "Người đại diện", Type: larkText},
		sel("Loại hình", "Công ty", "Tổ đội"),
		{Name: "Số điện thoại", Type: larkPhone},
		{Name: "Năm sinh", Type: 2},
		sel("Vai trò", "Thầu chính"),
		{Name: "Có Zalo", Type: larkCheckbox},
	}
}

// Góp ý 16/12/2026: ghi danh sách nhà thầu xuống bảng Lark; khớp theo SĐT rồi tên, dùng dòng trống trước, giữ cột nhập tay.
func TestPlanNTExport(t *testing.T) {
	have := []lark.Record{
		{ID: "r1", Fields: map[string]any{"Tên nhà thầu": "Việt Phú An", "Số điện thoại": "0901 234 567", "Năm sinh": 1980.0, "Có Zalo": true}},
		{ID: "r2", Fields: map[string]any{"Tên nhà thầu": "Hải Mộc", "Người đại diện": "Anh Hải"}},
		{ID: "blank1", Fields: map[string]any{"Có Zalo": false}},
	}
	rows := []ContractorRow{
		{Name: "Việt Phú An", Phone: "0901234567", Kind: "Công ty"},                   // đã có: thêm Loại hình, SĐT ghi lại dạng mới
		{Name: "Hải Mộc", Contact: "Anh Hải"},                                         // đã có, không đổi
		{Name: "Đông Hưng", Phone: "0912345678", Kind: "Cá nhân", Role: "Thầu chính"}, // mới: vào dòng trống; "Cá nhân" không có trong lựa chọn
		{Name: "Khang Hưng", Phone: "0987654321"},                                     // mới: thêm dòng
		{Name: "Trùng", Phone: "0987 654 321 / 0911111111"},                           // trùng SĐT dòng trên: bỏ
	}
	p := planNTExport(ntCols(), have, rows)
	if len(p.Add) != 1 || p.Add[0]["Tên nhà thầu"] != "Khang Hưng" || p.Add[0]["Số điện thoại"] != "0987654321" {
		t.Fatalf("thêm: %+v", p.Add)
	}
	got := map[string]map[string]any{}
	for _, u := range p.Update {
		got[u.ID] = u.Fields
	}
	if len(got) != 2 || got["r2"] != nil {
		t.Fatalf("sửa: %+v", p.Update)
	}
	r1 := got["r1"]
	if r1["Loại hình"] != "Công ty" || r1["Số điện thoại"] != "0901234567" {
		t.Fatalf("r1: %+v", r1)
	}
	if _, ok := r1["Năm sinh"]; ok {
		t.Fatal("không được đụng cột nhập tay")
	}
	b := got["blank1"]
	if b["Tên nhà thầu"] != "Đông Hưng" || b["Vai trò"] != "Thầu chính" {
		t.Fatalf("dòng trống: %+v", b)
	}
	if _, ok := b["Loại hình"]; ok {
		t.Fatalf("lựa chọn không có trong cột thì không ghi: %+v", b)
	}
}

func TestNTSchedule(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, VN)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := map[string]string{
		"2026-12-16 10:00": "2026-12-17 08:30", // thứ 4 -> thứ 5
		"2026-12-17 08:30": "2026-12-21 08:30", // đúng giờ thứ 5 -> thứ 2 tuần sau
		"2026-12-21 07:00": "2026-12-21 08:30",
	}
	for now, want := range cases {
		if got := ntReportSlot(at(now)); !got.Equal(at(want)) {
			t.Errorf("sau %s: %s, muốn %s", now, got.In(VN).Format("2006-01-02 15:04"), want)
		}
	}
	if p := ntReportPrev(at("2026-12-21 08:30")); !p.Equal(at("2026-12-17 08:30")) {
		t.Errorf("trước thứ 2: %v", p)
	}
	if p := ntReportPrev(at("2026-12-17 08:30")); !p.Equal(at("2026-12-14 08:30")) {
		t.Errorf("trước thứ 5: %v", p)
	}
	if n := nextNTExport(at("2026-12-16 01:00")); !n.Equal(at("2026-12-16 02:00")) {
		t.Errorf("ghi Lark: %v", n)
	}
	if n := nextNTExport(at("2026-12-16 02:00")); !n.Equal(at("2026-12-17 02:00")) {
		t.Errorf("ghi Lark: %v", n)
	}

	from, to := at("2026-12-14 08:30"), at("2026-12-17 08:30")
	rows := []ContractorRow{
		{Name: "A", Joined: at("2026-12-15 09:00")},                   // ảnh CTV
		{Name: "B", Joined: at("2026-12-16 09:00"), Registered: true}, // form
		{Name: "C", Joined: at("2026-12-17 08:00"), FromApp: true},    // app
		{Name: "D", Joined: at("2026-12-17 09:00")},                   // sau kỳ
		{Name: "E", Joined: at("2026-12-01 09:00")},                   // trước kỳ
	}
	st := ntReportCount(rows, from, to)
	if st.Fresh != 3 || st.Total != 5 || st.Photo != 1 || st.Form != 1 || st.App != 1 {
		t.Errorf("số liệu kỳ: %+v", st)
	}
	if len(st.Newest) != 3 || st.Newest[0].Name != "C" || st.Newest[2].Name != "A" {
		t.Errorf("mới nhất trước: %+v", st.Newest)
	}
	card := ntReportCardJSON(st, "https://map.vuathau.com.vn/contractors", true)
	b, err := json.Marshal(card)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[Gửi thử] Báo cáo nhà thầu mới", "Nhà thầu mới", "Xem danh sách nhà thầu", "3 nhà thầu mới nhất"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("thẻ thiếu %q: %s", want, b)
		}
	}
	if got := mdText("*A* [x]\n<b>"); strings.ContainsAny(got, "*[]<>\n") {
		t.Errorf("mdText: %q", got)
	}
}

func TestLarkPhoneOf(t *testing.T) {
	for in, want := range map[string]string{
		"0901 234 567":              "0901234567",
		"0901.234.567 / 0912345678": "0901234567",
		"+84 901 234 567":           "0901234567",
		"":                          "",
		"12345":                     "",
		"Anh Hải":                   "",
	} {
		if got := larkPhoneOf(in); got != want {
			t.Errorf("larkPhoneOf(%q) = %q, muốn %q", in, got, want)
		}
	}
}
