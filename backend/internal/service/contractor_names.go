package service

import (
	"context"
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

// upWords: viết tắt pháp lý / ngành luôn viết hoa (giống displayCompanyName của web và app). Chữ không có nguyên âm
// (TNHH, CP, XD...) cũng coi là viết tắt, bộ này chỉ cần viết tắt có nguyên âm.
var upWords = map[string]bool{"TNHH": true, "MTV": true, "CP": true, "CTCP": true, "TM": true, "DV": true, "XD": true,
	"SX": true, "XNK": true, "ĐT": true, "KT": true, "TK": true, "KTS": true, "PCCC": true, "TP": true, "HCM": true, "HN": true,
	"VN": true, "JSC": true, "LTD": true, "DNTN": true, "HTX": true, "TMDV": true, "TMXD": true, "XDTM": true, "DVTM": true,
	"SXTM": true, "TMSX": true, "ĐTXD": true, "XDDD": true, "KTXD": true, "NT": true, "MEP": true, "ICT": true, "ID": true, "IT": true}

const vnVowels = "aeiouyàáạảãâầấậẩẫăằắặẳẵèéẹẻẽêềếệểễìíịỉĩòóọỏõôồốộổỗơờớợởỡùúụủũưừứựửữỳýỵỷỹ"

// CompanyName: tên nhà thầu / công ty theo luật viết hoa tên riêng (yêu cầu 18/12/2026, cùng quy tắc với web, app):
// viết hoa chữ đầu mỗi tiếng, viết tắt giữ hoa, "Cty" -> "Công Ty". "ĐẤT MỘC" -> "Đất Mộc",
// "công ty tnhh xd hùng phát" -> "Công Ty TNHH XD Hùng Phát". Tên đã viết thường lẫn hoa thì chữ đang in hoa toàn bộ
// coi là viết tắt, giữ nguyên ("Xây dựng ABC" -> "Xây Dựng ABC"); chữ hoa lẫn thường ("SmartCons") cũng giữ.
// Tên không có chữ cái (chỉ là SĐT) trả nguyên.
func CompanyName(s string) string {
	s = strings.Join(strings.Fields(norm.NFC.String(s)), " ")
	allUp := mostlyUpper(s)
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); {
		if !unicode.IsLetter(rs[i]) && !unicode.Is(unicode.M, rs[i]) {
			b.WriteRune(rs[i])
			i++
			continue
		}
		j := i
		for j < len(rs) && (unicode.IsLetter(rs[j]) || unicode.Is(unicode.M, rs[j])) {
			j++
		}
		b.WriteString(companyWord(string(rs[i:j]), allUp))
		i = j
	}
	return b.String()
}

// mostlyUpper: quá nửa số chữ (từ 2 chữ cái) viết in hoa = tên gõ kiểu viết hoa toàn bộ ("CTY TNHH XÂY DỰNG AN PHÚ"):
// khi đó mọi chữ đều đổi về viết hoa chữ đầu, kể cả "AN".
func mostlyUpper(s string) bool {
	caps, total := 0, 0
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.Is(unicode.M, r) }) {
		total++
		if utf8.RuneCountInString(w) >= 2 && w == strings.ToUpper(w) && w != strings.ToLower(w) {
			caps++
		}
	}
	return caps*2 > total
}

func companyWord(w string, allUp bool) string {
	up := strings.ToUpper(w)
	if up == "CTY" {
		return "Công Ty"
	}
	lo := strings.ToLower(w)
	if !allUp && keepAsWritten(w, up, lo) {
		return w // tên viết lẫn hoa thường: viết tắt (ABC) hoặc kiểu SmartCons giữ nguyên
	}
	if upWords[up] || (utf8.RuneCountInString(w) >= 2 && !strings.ContainsAny(lo, vnVowels)) {
		return up
	}
	r, n := utf8.DecodeRuneInString(lo)
	return string(unicode.ToUpper(r)) + lo[n:]
}

// keepAsWritten: trong tên không viết hoa toàn bộ, giữ nguyên viết tắt in hoa không dấu tới 4 chữ ("ABC")
// và chữ viết kiểu thương hiệu ("SmartCons"); chữ in hoa có dấu hay dài ("PHÚ QUÍ") vẫn đổi thành "Phú Quí".
func keepAsWritten(w, up, lo string) bool {
	if w == up {
		n := len(w)
		if n < 2 || n > 4 {
			return false
		}
		for _, r := range w {
			if r < 'A' || r > 'Z' {
				return false
			}
		}
		return true
	}
	r, n := utf8.DecodeRuneInString(w)
	return w != lo && unicode.IsUpper(r) && w[n:] != lo[len(string(unicode.ToLower(r))):]
}

// PersonName: tên người (CTV, nhà thầu cá nhân) theo luật viết hoa tên riêng: viết hoa chữ đầu mỗi tiếng
// ("KIM HAO LE" -> "Kim Hao Le", "nguyễn văn an" -> "Nguyễn Văn An"). Cùng quy tắc với CompanyName.
func PersonName(s string) string { return CompanyName(s) }

// NormalizeContractorNames: chuẩn hoá tên nhà thầu đã lưu (hồ sơ, hồ sơ công ty nhà thầu) theo CompanyName. Chạy lúc
// khởi động; chạy lại không đổi gì thêm. Trả số tên đã đổi.
func (s *houseService) NormalizeContractorNames(ctx context.Context) (int, error) {
	return s.houses.NormalizeContractorNames(ctx, CompanyName, PersonName)
}
