package service

import "testing"

func TestSentenceName(t *testing.T) {
	for in, want := range map[string]string{
		"CÔNG TY TNHH XÂY DỰNG HÙNG PHÁT":              "Công ty TNHH xây dựng Hùng Phát",
		"CÔNG TY THIẾT KẾ KIẾN TRÚC VÀ XÂY DỰNG AN CƯ": "Công ty thiết kế kiến trúc và xây dựng An Cư",
		"CTy TNHH THIẾT KẾ VÀ XÂY DỰNG SAO VIỆT":       "Công ty TNHH thiết kế và xây dựng Sao Việt",
		"Công ty Cổ phần Nhà Việt Nam":                 "Công ty cổ phần nhà Việt Nam",
		"Thảo Nguyễn Hữu":                              "Thảo Nguyễn Hữu",
		"anh bảy":                                      "Anh Bảy",
		"CÔNG TY TNHH XDTM DỊCH VỤ   PHÚ QUÍ":          "Công ty TNHH XDTM dịch vụ Phú Quí",
		"0909 123 456":                                 "0909 123 456",
		"Công Ty TNHH Thương mại Nội thất Quang Minh":  "Công ty TNHH thương mại nội thất Quang Minh",
	} {
		if got := sentenceName(in); got != want {
			t.Errorf("sentenceName(%q) = %q, muốn %q", in, got, want)
		}
	}
}
