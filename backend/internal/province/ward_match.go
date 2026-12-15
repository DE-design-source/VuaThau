package province

import (
	"regexp"
	"strings"
	"sync"
)

// Tìm phường / xã mới (sau sắp xếp 2025, đúng tên trong wards.json) của 1 công trình theo chữ trong địa chỉ.
// Chỉ nhận khi chắc: có chữ "phường / xã / đặc khu / P. / X." đứng trước tên, hoặc tên đứng riêng 1 đoạn giữa
// 2 dấu phẩy. Tên đường trùng tên phường ("12 Bình Thới") không khớp. Tên cũ đã bỏ sau 2025 không có trong danh
// sách nên không khớp (việc nền tra toạ độ, xem service ward_fill.go).

type wardEntry struct {
	name string   // tên đúng như wards.json: "Phường Thủ Đức"
	kind string   // phuong | xa | dac khu
	base []string // tên bỏ chữ loại, đã Key, tách từ: ["thu", "duc"]
}

var (
	wardOnce  sync.Once
	wardIndex map[string][]wardEntry // tên tỉnh (Division.Name) -> phường / xã
)

// loại đơn vị trong wards.json (đã Key)
var wardKinds = []string{"dac khu", "phuong", "xa"}

// cách viết loại đơn vị trong địa chỉ (đã Key, từ dài trước) -> loại
var wardMarks = []struct {
	words []string
	kind  string
}{
	{[]string{"dac", "khu"}, "dac khu"}, {[]string{"phuong"}, "phuong"}, {[]string{"xa"}, "xa"},
	{[]string{"ph"}, "phuong"}, {[]string{"p"}, "phuong"}, {[]string{"x"}, "xa"}, {[]string{"dk"}, "dac khu"},
}

// chữ hành chính đứng ngay sau tên phường (không phải phần của tên): "Phường Thủ Đức TP HCM", "Xã An Phú huyện..."
var adminWords = map[string]bool{
	"quan": true, "q": true, "huyen": true, "tp": true, "tinh": true, "tx": true, "tt": true, "vn": true, "vietnam": true,
}

// adminStart: rest bắt đầu bằng chữ hành chính ("quận", "TP", "thành phố", "thị xã", "thị trấn").
func adminStart(rest []string) bool {
	if adminWords[rest[0]] {
		return true
	}
	return len(rest) > 1 && (rest[0] == "thanh" && rest[1] == "pho" || rest[0] == "thi" && (rest[1] == "xa" || rest[1] == "tran"))
}

func loadWards() {
	wardIndex = map[string][]wardEntry{}
	for _, d := range Divisions() {
		es := make([]wardEntry, 0, len(d.Wards))
		for _, w := range d.Wards {
			k := Key(w)
			for _, kind := range wardKinds {
				if rest, ok := strings.CutPrefix(k, kind+" "); ok {
					es = append(es, wardEntry{name: w, kind: kind, base: strings.Fields(rest)})
					break
				}
			}
		}
		wardIndex[d.Name] = es
	}
}

// divisionName: tên tỉnh trong wards.json của mã tỉnh mới (VN79 -> "TP. Hồ Chí Minh"), "" nếu không có.
func divisionName(code string) string {
	p := ByCode(code)
	if p == nil {
		return ""
	}
	for _, d := range Divisions() {
		if d.Name == p.Name || SameProvince(d.Name, p.Name) {
			return d.Name
		}
	}
	return ""
}

func wardsOf(code string) []wardEntry {
	wardOnce.Do(loadWards)
	return wardIndex[divisionName(code)]
}

var segSplit = regexp.MustCompile(`[,;\n]+`)

// hasPrefix: ws bắt đầu bằng p.
func hasPrefix(ws, p []string) bool {
	if len(p) == 0 || len(ws) < len(p) {
		return false
	}
	for i := range p {
		if ws[i] != p[i] {
			return false
		}
	}
	return true
}

func sameWords(a, b []string) bool { return len(a) == len(b) && hasPrefix(a, b) }

// MatchWard: phường / xã mới của tỉnh (mã VN..) có tên trong địa chỉ; "" nếu không chắc. Nhiều chỗ khớp: ưu tiên
// có chữ loại đơn vị đứng trước, rồi đoạn sau cùng, rồi tên dài nhất.
func MatchWard(code, addr string) string {
	es := wardsOf(code)
	if len(es) == 0 || strings.TrimSpace(addr) == "" {
		return ""
	}
	type hit struct {
		name          string
		marked        bool
		seg, pos, len int
	}
	var best *hit
	better := func(h hit) bool {
		if best == nil {
			return true
		}
		if h.marked != best.marked {
			return h.marked
		}
		if h.seg != best.seg {
			return h.seg > best.seg
		}
		if h.pos != best.pos {
			return h.pos > best.pos
		}
		return h.len > best.len
	}
	for si, seg := range segSplit.Split(addr, -1) {
		ws := strings.Fields(Key(seg))
		if len(ws) == 0 {
			continue
		}
		// 1. "Phường Thủ Đức", "P.Thủ Đức", "xã An Phú", "Đặc khu Phú Quốc"
		for j := range ws {
			for _, m := range wardMarks {
				if !hasPrefix(ws[j:], m.words) {
					continue
				}
				after := ws[j+len(m.words):]
				for _, e := range es {
					if e.kind != m.kind || !hasPrefix(after, e.base) {
						continue
					}
					rest := after[len(e.base):]
					if len(rest) > 0 && !adminStart(rest) && Guess(strings.Join(rest, " ")) == nil {
						continue // tên còn kéo dài: "Phường An Phú Đông" không phải "Phường An Phú"
					}
					if h := (hit{e.name, true, si, j, len(e.base)}); better(h) {
						best = &h
					}
				}
			}
		}
		// 2. tên đứng riêng 1 đoạn: ", Thủ Đức," (bỏ tên tỉnh / thành phố, quận cũ: "Bình Dương", "Thủ Dầu Một")
		if Guess(seg) != nil {
			continue
		}
		var only *wardEntry
		n := 0
		for i := range es {
			if sameWords(ws, es[i].base) {
				only, n = &es[i], n+1
			}
		}
		if n == 1 { // trùng tên cả phường lẫn xã: không biết là cái nào
			if h := (hit{only.name, false, si, 0, len(only.base)}); better(h) {
				best = &h
			}
		}
	}
	if best == nil {
		return ""
	}
	return best.name
}

// WardByName: phường / xã của tỉnh khớp 1 trong các tên (tên đầy đủ "Phường Chợ Quán", hoặc tên ngắn "Chợ Quán" nếu
// chỉ 1 đơn vị mang tên đó). Dùng cho kết quả tra toạ độ. "" nếu không có.
func WardByName(code string, names ...string) string {
	es := wardsOf(code)
	for _, nm := range names {
		k := Key(nm)
		if k == "" {
			continue
		}
		for _, e := range es {
			if Key(e.name) == k {
				return e.name
			}
		}
	}
	for _, nm := range names {
		ws := strings.Fields(Key(nm))
		if len(ws) == 0 {
			continue
		}
		found, n := "", 0
		for _, e := range es {
			if sameWords(ws, e.base) {
				found, n = e.name, n+1
			}
		}
		if n == 1 {
			return found
		}
	}
	return ""
}
