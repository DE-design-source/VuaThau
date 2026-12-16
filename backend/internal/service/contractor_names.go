package service

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
)

// collapseRepeat: tên lặp nguyên văn 2 lần (form / biển hiệu ghép 2 ô cùng tên) -> 1 lần:
// "Công Ty XD Hồng Phát Công Ty XD Hồng Phát" -> "Công Ty XD Hồng Phát" (audit 12/2026). Không lặp: giữ nguyên.
func collapseRepeat(s string) string {
	w := strings.Fields(norm.NFC.String(s))
	n := len(w)
	for len(w) >= 2 && len(w)%2 == 0 {
		h := len(w) / 2
		if !strings.EqualFold(strings.Join(w[:h], " "), strings.Join(w[h:], " ")) {
			break
		}
		w = w[:h]
	}
	if len(w) == n {
		return s
	}
	return strings.Join(w, " ")
}

// companyWords: tên có các chữ này mới coi là công ty (đã bỏ dấu, chữ thường, xem province.Key).
var companyWords = []string{"cong ty", "cty", "tnhh", "co phan", "jsc", "ltd", "corp", "company", "doanh nghiep", "dntn", "tap doan"}

// matchName: tên để tự khớp nhà thầu đăng ký với tên trên biển hiệu ảnh CTV: bỏ dấu, hoa thường, các chữ loại hình
// công ty, chỉ giữ chữ và số ("Công ty TNHH Hải Mộc" và "HẢI MỘC" -> "haimoc"). Dưới 4 ký tự: chuỗi rỗng (không khớp).
func matchName(name string) string {
	f := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return ' '
	}, foldVN(collapseRepeat(name)))
	w := " " + strings.Join(strings.Fields(f), " ") + " "
	for prev := ""; prev != w; {
		prev = w
		for _, c := range companyWords {
			w = strings.ReplaceAll(w, " "+c+" ", " ")
		}
	}
	w = strings.ReplaceAll(w, " ", "")
	if utf8.RuneCountInString(w) < 4 || !hasName(w) {
		return ""
	}
	return w
}

// looksCompany: tên có dạng tên công ty ("Công ty TNHH ...", "Cty CP ...", "... JSC").
func looksCompany(name string) bool {
	k := " " + province.Key(name) + " "
	for _, w := range companyWords {
		if strings.Contains(k, " "+w+" ") {
			return true
		}
	}
	return false
}

// appKind: loại nhà thầu khi tự đăng ký trong app (không phải Cá nhân). App không hỏi loại hình nên trước đây ghi cứng
// "Công ty" cho mọi tên ("Khải Vinh House" cũng thành Công ty, audit 12/2026): chỉ ghi khi tên có dạng công ty.
func appKind(company string) string {
	if looksCompany(company) {
		return "Công ty"
	}
	return ""
}

// contractorKind: loại hiển thị của 1 lần đăng ký. Form Lark: như nhà thầu chọn. Tự đăng ký trong app (dữ liệu cũ ghi
// cứng "Công ty"): theo tên như appKind.
func contractorKind(c *repository.RegContractor) string {
	if strings.HasPrefix(c.LarkRecord, appRecordPrefix) && c.Kind == "Công ty" {
		return appKind(c.Name)
	}
	return c.Kind
}

// normAreas: ô khu vực thi công (nhiều tỉnh cách dấu phẩy) -> tên tỉnh chuẩn, bỏ trùng ("TP HCM, Hồ Chí Minh, Bình Dương"
// -> "TP. Hồ Chí Minh"); phần không nhận ra tỉnh ("Toàn quốc", "Miền Nam") giữ nguyên.
func normAreas(s string) string {
	out := []string{}
	seen := map[string]bool{}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		part = strings.TrimSpace(norm.NFC.String(part))
		if part == "" {
			continue
		}
		if p := province.ByCode(province.Code(part)); p != nil {
			part = p.Name
		}
		if !seen[part] {
			seen[part] = true
			out = append(out, part)
		}
	}
	return strings.Join(out, ", ")
}
