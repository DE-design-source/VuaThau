package service

import "testing"

// Luật viết hoa tên riêng (18/12/2026): tên nhà thầu viết hoa chữ đầu mỗi tiếng, viết tắt giữ hoa (giống web, app).
func TestCompanyName(t *testing.T) {
	for in, want := range map[string]string{
		"ĐẤT MỘC": "Đất Mộc",
		"CÔNG TY TNHH XÂY DỰNG SMARTCONS TECH": "Công Ty TNHH Xây Dựng Smartcons Tech",
		"công ty tnhh xd hùng phát":            "Công Ty TNHH XD Hùng Phát",
		"cty  CP  đầu tư":                      "Công Ty CP Đầu Tư",
		"Công ty TK XD Tam Nguyên Đạt":         "Công Ty TK XD Tam Nguyên Đạt",
		"Xây dựng MEP-Việt (HCM)":              "Xây Dựng MEP-Việt (HCM)",
		"Xây dựng ABC":                         "Xây Dựng ABC",
		"Xây Dựng Tư Nhân PHÚ QUÍ":             "Xây Dựng Tư Nhân Phú Quí",
		"cty TNHH THIẾT KẾ XÂY DỰNG AN PHÚ":    "Công Ty TNHH Thiết Kế Xây Dựng An Phú",
		"SmartCons xây dựng":                   "SmartCons Xây Dựng",
		"0903 888 389":                         "0903 888 389",
		"":                                     "",
	} {
		if got := CompanyName(in); got != want {
			t.Errorf("CompanyName(%q) = %q, muốn %q", in, got, want)
		}
		if again := CompanyName(CompanyName(in)); again != CompanyName(in) {
			t.Errorf("chạy lại phải không đổi: %q -> %q", in, again)
		}
	}
}
