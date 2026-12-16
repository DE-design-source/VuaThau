package service

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Tên nhà thầu ghi ra ngoài (bảng Lark, thẻ báo cáo; góp ý 16/12/2026): viết thường, chỉ viết hoa chữ đầu và tên riêng.
// "CÔNG TY TNHH XÂY DỰNG HÙNG PHÁT" -> "Công ty TNHH xây dựng Hùng Phát". Chữ chung của ngành (công ty, xây dựng, thiết kế...)
// viết thường; viết tắt (TNHH, XD, chữ không nguyên âm) viết hoa; chữ còn lại coi là tên riêng, viết hoa chữ đầu,
// và mọi chữ sau tên riêng cũng viết hoa ("Hùng Phát", "An Cư" dù "phát", "cư" là chữ chung).

var nameUpWords = map[string]bool{"TNHH": true, "MTV": true, "CP": true, "CTCP": true, "TM": true, "DV": true, "XD": true, "SX": true,
	"XNK": true, "ĐT": true, "KT": true, "TK": true, "KTS": true, "PCCC": true, "TP": true, "HCM": true, "HN": true, "VN": true,
	"JSC": true, "LTD": true, "DNTN": true, "HTX": true, "TMDV": true, "TMXD": true, "XDTM": true, "DVTM": true, "SXTM": true,
	"TMSX": true, "ĐTXD": true, "XDDD": true, "KTXD": true, "NT": true, "MEP": true, "ICT": true, "ID": true, "IT": true}

// nameCommon: chữ chung (không phải tên riêng), so ở dạng viết thường.
var nameCommon = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`công ty cổ phần trách nhiệm hữu hạn một thành viên xây dựng thiết kế kiến trúc nội ngoại thất
		thương mại dịch vụ đầu tư phát triển sản xuất kỹ kĩ thuật vật liệu tư vấn tổng hợp nhà thầu tổ đội cơ điện lạnh nước
		môi trường công trình dân dụng nghiệp giao thông thủy thuỷ lợi hạ tầng bất động sản trang trí cảnh quan và các của
		xuất nhập khẩu thi hoàn thiện sửa chữa ở phố chung cư biệt thự kinh doanh nhôm kính sơn gỗ cửa trần vách thạch cao
		văn phòng đại diện chi nhánh doanh tư nhân hộ cá thể giải pháp năng lượng mặt trời thép tiền chế kết cấu móng cọc
		khoan nền đá thiết bị lắp đặt bảo trì chống thấm tầng hầm anh chị chú cô bác ông bà em kiến tạo không gian
		quản lý dự án group mộc đất địa ốc`) {
		m[w] = true
	}
	return m
}()

var nameWord = regexp.MustCompile(`[\p{L}\p{M}]+`)

func hasVowel(w string) bool {
	for _, r := range norm.NFD.String(strings.ToLower(w)) {
		if strings.ContainsRune("aeiouy", r) {
			return true
		}
	}
	return false
}

func upperFirst(w string) string {
	r, n := utf8.DecodeRuneInString(w)
	return string(unicode.ToUpper(r)) + w[n:]
}

// sentenceName: tên viết thường, hoa chữ đầu, tên riêng và viết tắt. Tên không có chữ cái (chỉ SĐT) trả nguyên.
func sentenceName(s string) string {
	t := strings.Join(strings.Fields(norm.NFC.String(s)), " ")
	first, proper := true, false
	return nameWord.ReplaceAllStringFunc(t, func(w string) string {
		up, lo := strings.ToUpper(w), strings.ToLower(w)
		atStart := first
		first = false
		switch {
		case up == "CTY":
			if atStart {
				return "Công ty"
			}
			return "công ty"
		case nameUpWords[up] || (utf8.RuneCountInString(w) >= 2 && !hasVowel(w)):
			return up
		case atStart:
			proper = !nameCommon[lo] // tên bắt đầu bằng tên riêng (Hải Mộc)
			return upperFirst(lo)
		case nameCommon[lo] && !proper:
			return lo
		default:
			proper = true // tên riêng thường đứng cuối: từ đây viết hoa hết (Hùng Phát, An Cư)
			return upperFirst(lo)
		}
	})
}
