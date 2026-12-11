package service

import (
	"slices"
	"testing"
	"time"

	"golang.org/x/text/unicode/norm"

	"vuathau/backend/internal/repository"
)

// Audit 12/2026 (slide 4): khu vực CTV lưu dạng tên -> mã tỉnh chuẩn; giá trị không nhận ra giữ nguyên (không xoá dữ liệu).
func TestRegionFixes(t *testing.T) {
	fix, unknown := regionFixes([]string{"VN79", "TP HCM", "TPHCM", "TP. Hồ Chí Minh", norm.NFD.String("TP. Hồ Chí Minh"),
		"Đắk Lắk", norm.NFD.String("Đắk Lắk"), "Không rõ"})
	if _, ok := fix["VN79"]; ok {
		t.Fatal("mã chuẩn không cần đổi")
	}
	for _, v := range []string{"TP HCM", "TPHCM", "TP. Hồ Chí Minh", norm.NFD.String("TP. Hồ Chí Minh")} {
		if fix[v] != "VN79" {
			t.Errorf("%q -> %q, muốn VN79", v, fix[v])
		}
	}
	if fix["Đắk Lắk"] == "" || fix["Đắk Lắk"] != fix[norm.NFD.String("Đắk Lắk")] {
		t.Errorf("Đắk Lắk NFC / NFD ra 2 mã khác nhau: %q / %q", fix["Đắk Lắk"], fix[norm.NFD.String("Đắk Lắk")])
	}
	if !slices.Equal(unknown, []string{"Không rõ"}) {
		t.Errorf("unknown = %q", unknown)
	}
}

// Ô lọc Khu vực xếp theo chữ cái tiếng Việt: Đ sau D, trước E (trước đây Đ... nằm sau V...).
func TestSortFacetsVI(t *testing.T) {
	fs := []Facet{{Label: "Vĩnh Long"}, {Label: "Đồng Nai"}, {Label: "Đà Nẵng"}, {Label: "Điện Biên"}, {Label: "An Giang"}, {Label: "Gia Lai"}, {Label: "Cần Thơ"}}
	sortFacetsVI(fs)
	got := []string{}
	for _, f := range fs {
		got = append(got, f.Label)
	}
	want := []string{"An Giang", "Cần Thơ", "Đà Nẵng", "Điện Biên", "Đồng Nai", "Gia Lai", "Vĩnh Long"}
	if !slices.Equal(got, want) {
		t.Errorf("thứ tự %q, muốn %q", got, want)
	}
}

// Slide 6: mã hồ sơ trong câu cảnh báo như web / app.
func TestHsID(t *testing.T) {
	for id, want := range map[int64]string{7: "HS-00007", 977: "HS-00977", 1326: "HS-01326", 123456: "HS-123456"} {
		if got := hsID(id); got != want {
			t.Errorf("hsID(%d) = %q, muốn %q", id, got, want)
		}
	}
}

// Slide 11: nhà thầu app / SĐT phụ: đúng 10 số.
func TestValidMobile(t *testing.T) {
	for in, want := range map[string]bool{
		"0912345678": true, "+84912345678": true, "84912345678": true, "0912 345 678": true,
		"09000000999": false, "091234567": false, "1912345678": false, "": false,
	} {
		if got := ValidMobile(normPhone(in)); got != want {
			t.Errorf("ValidMobile(normPhone(%q)) = %v, muốn %v", in, got, want)
		}
	}
}

// Slide 8: tên lặp, loại hình, khu vực thi công.
func TestContractorNames(t *testing.T) {
	for in, want := range map[string]string{
		"Công Ty XD Hồng Phát Công Ty XD Hồng Phát": "Công Ty XD Hồng Phát",
		"Hồng Phát hồng phát":                       "Hồng Phát",
		"A A A A":                                   "A",
		"Công ty Hồng Phát":                         "Công ty Hồng Phát",
		"Nhà Nhà Đẹp":                               "Nhà Nhà Đẹp",
		"":                                          "",
	} {
		if got := collapseRepeat(in); got != want {
			t.Errorf("collapseRepeat(%q) = %q, muốn %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"Khải Vinh House": "", "Công ty TNHH Khải Vinh": "Công ty", "CTY CP XD An Phú": "Công ty", "An Phú JSC": "Công ty",
	} {
		if got := appKind(in); got != want {
			t.Errorf("appKind(%q) = %q, muốn %q", in, got, want)
		}
	}
	lark := repository.RegContractor{LarkRecord: "rec1", Name: "Khải Vinh House", Kind: "Công ty"}
	if contractorKind(&lark) != "Công ty" {
		t.Error("form Lark: giữ loại hình nhà thầu chọn")
	}
	app := repository.RegContractor{LarkRecord: appRecordPrefix + "0912345678", Name: "Khải Vinh House", Kind: "Công ty"}
	if k := contractorKind(&app); k != "" {
		t.Errorf("tự đăng ký app, tên không phải công ty: loại %q, muốn trống", k)
	}
	if got := normAreas("TP HCM, Hồ Chí Minh; Bình Dương, Toàn quốc, " + norm.NFD.String("Đồng Nai")); got != "TP. Hồ Chí Minh, Toàn quốc, Đồng Nai" {
		t.Errorf("normAreas = %q", got)
	}
}

func TestMergeContractorsNames(t *testing.T) {
	now := time.Now()
	regs := []repository.RegContractor{
		{ID: 1, LarkRecord: appRecordPrefix + "0901000001", Name: "Khải Vinh House", Kind: "Công ty", Contact: "Anh Vinh",
			Phone: "0901000001", Areas: "TPHCM", JoinedAt: now, UpdatedAt: now},
	}
	photo := []repository.Contractor{
		{Key: "0901000002", Name: "Công Ty XD Hồng Phát Công Ty XD Hồng Phát", Phone: "0901000002", Total: 1, Last: now},
	}
	out, _, _ := mergeContractors(regs, photo)
	by := map[string]ContractorRow{}
	for _, r := range out {
		by[r.Key] = r
	}
	if r := by["0901000001"]; r.Kind != "" || r.Contact != "Anh Vinh" || r.Areas != "TP. Hồ Chí Minh" {
		t.Errorf("dòng app: %+v", r)
	}
	if r := by["0901000002"]; r.Name != "Công Ty XD Hồng Phát" {
		t.Errorf("tên ảnh CTV: %q", r.Name)
	}
}
