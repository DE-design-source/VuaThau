package repository

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Ô tìm kiếm (trang Hồ sơ, sale, bản đồ): so chữ không dấu, không phân biệt hoa thường; SĐT viết 0... / +84... / có dấu
// cách đều khớp; "%" và "_" người dùng gõ là chữ thường, không phải ký tự thay thế của LIKE.

// vnLetters: mọi chữ có dấu tiếng Việt theo chữ gốc, để bỏ dấu ngay trong SQL (không cần extension unaccent).
var vnLetters = map[string]string{"a": "àáảãạăằắẳẵặâầấẩẫậ", "e": "èéẻẽẹêềếểễệ", "i": "ìíỉĩị", "o": "òóỏõọôồốổỗộơờớởỡợ",
	"u": "ùúủũụưừứửữự", "y": "ỳýỷỹỵ", "d": "đ"}

var foldFrom, foldTo = func() (string, string) {
	from, to := "", ""
	for _, base := range []string{"a", "e", "i", "o", "u", "y", "d"} {
		all := vnLetters[base] + strings.ToUpper(vnLetters[base])
		from += all
		to += strings.Repeat(base, len([]rune(all)))
	}
	return from, to
}()

// foldSQL: biểu thức SQL bỏ dấu + viết thường của cột col.
func foldSQL(col string) string {
	return "lower(translate(" + col + ", '" + foldFrom + "', '" + foldTo + "'))"
}

// foldVN: như foldSQL cho chữ người dùng gõ.
func foldVN(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r == 'đ':
			b.WriteRune('d')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// likeEsc: chữ người dùng gõ để trong mẫu LIKE ("%", "_" là chữ thường).
func likeEsc(s string) string { return likeEscaper.Replace(s) }

// textPattern: mẫu LIKE "có chứa q" so với foldSQL.
func textPattern(q string) string { return "%" + likeEsc(foldVN(q)) + "%" }

// phoneSQL: SĐT của cột col chỉ còn chữ số, 84... đổi về 0...
func phoneSQL(col string) string {
	return `regexp_replace(regexp_replace(` + col + `, '\D', '', 'g'), '^84(\d{9,10})$', '0\1')`
}

var phone84RE = regexp.MustCompile(`^84(\d{9,10})$`)

// phonePattern: mẫu LIKE so với phoneSQL khi q là 1 phần SĐT (từ 3 chữ số); ok = false: q không phải SĐT.
func phonePattern(q string) (string, bool) {
	d := strings.TrimPrefix(spacesRE.ReplaceAllString(strings.TrimSpace(q), ""), "+")
	if len(d) < 3 || strings.Trim(d, "0123456789") != "" {
		return "", false
	}
	d = phone84RE.ReplaceAllString(d, "0$1")
	if len(d) >= 9 { // đủ số: bỏ số 0 đầu để khớp cả ô ghi nhiều SĐT dạng 84...
		d = strings.TrimPrefix(d, "0")
	}
	return "%" + d + "%", true
}
