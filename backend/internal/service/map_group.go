package service

import (
	"strings"
	"time"
	"unicode"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// Gộp thẻ trên bản đồ admin (góp ý #56, 10/12/2026): "Bùi Điển, Khu phố 46" hiện 3 thẻ (cùng CTV, cùng ngày). oneCardPerSite
// chỉ gộp hồ sơ có toạ độ GPS ảnh (SiteDates), nên hồ sơ có vị trí tra từ địa chỉ (Messenger, ảnh không GPS) không được gộp.
// Ở đây 2 hồ sơ là cùng 1 công trình khi:
//   - cùng công trình theo GPS (SiteInfo.Near: trong bán kính chặn trùng), hoặc
//   - cùng CTV + cùng tỉnh + cùng địa chỉ (bỏ dấu, viết đủ chữ tắt) và vị trí đủ gần (sameAddrM; vị trí tra từ địa chỉ: approxAddrM).
// Chỉ là hiển thị: không đổi hồ sơ, tiền, chặn trùng.

// mapVisible: hồ sơ bị từ chối không lên bản đồ admin (góp ý #77, 10/12/2026: thẻ đầu danh sách mở ra hồ sơ "Từ chối"),
// cả ghim, thẻ và các số đếm; chỉ hiện khi lọc đúng trạng thái Từ chối.
func mapVisible(p repository.MapPoint, status string) bool {
	return p.Status != model.StatusRejected || status == model.StatusRejected
}

// sameAddrM: 2 hồ sơ cùng CTV, cùng địa chỉ, có GPS: cách nhau tới đây vẫn là 1 công trình (GPS điện thoại lệch).
const sameAddrM = 150

// approxAddrM: như sameAddrM khi 1 trong 2 hồ sơ có vị trí tra từ địa chỉ (kém chính xác); cả 2 đều tra từ địa chỉ: luôn gộp.
const approxAddrM = 500

// addrKey: khoá so địa chỉ: viết đủ chữ tắt, bỏ dấu, chỉ giữ chữ + số. Quá ngắn (không đủ để nhận ra công trình): "".
func addrKey(s string) string {
	f := foldVN(normAddr(s))
	var b strings.Builder
	sp := false
	for _, r := range f {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if sp && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			sp = false
		} else {
			sp = true
		}
	}
	if len([]rune(b.String())) < 6 {
		return ""
	}
	return b.String()
}

// siteGroups: nhóm công trình của từng điểm có toạ độ (chỉ số nhóm, theo thứ tự ps).
func siteGroups(ps []repository.MapPoint, idx map[int64]SiteInfo) []int {
	parent := make([]int, len(ps))
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int) {
		if ra, rb := find(a), find(b); ra != rb {
			parent[rb] = ra
		}
	}
	at := make(map[int64]int, len(ps))
	for i, p := range ps {
		at[p.ID] = i
	}
	type ak struct {
		ctv  int64
		prov string
		addr string
	}
	byAddr := map[ak][]int{}
	for i, p := range ps {
		for _, n := range idx[p.ID].Near {
			if j, ok := at[n]; ok {
				union(i, j)
			}
		}
		if k := addrKey(p.Address); k != "" && p.CTVID > 0 {
			byAddr[ak{p.CTVID, p.Province, k}] = append(byAddr[ak{p.CTVID, p.Province, k}], i)
		}
	}
	for _, is := range byAddr {
		for x, i := range is {
			for _, j := range is[x+1:] {
				a, b := ps[i], ps[j]
				if sameAddrSite(a, b) {
					union(i, j)
				}
			}
		}
	}
	out := make([]int, len(ps))
	for i := range ps {
		out[i] = find(i)
	}
	return out
}

// newer: a chụp sau b (cùng giờ: id lớn hơn).
func newer(a, b repository.MapPoint) bool {
	return a.At.After(b.At) || (a.At.Equal(b.At) && a.ID > b.ID)
}

// oneCardPerGroup: mỗi nhóm (group[i]) trong các điểm keep(i) còn 1 thẻ: lần chụp gần nhất, Captures = số hồ sơ của nhóm
// đang hiện, LastAt = lần chụp gần nhất của nhóm, FoundAt = lần chụp sớm nhất của nhóm. Giữ thứ tự ps (theo thẻ được giữ).
func oneCardPerGroup(ps []repository.MapPoint, group []int, keep func(int) bool) []repository.MapPoint {
	best, n := map[int]int{}, map[int]int{}
	first := map[int]time.Time{}
	for i := range ps {
		if !keep(i) {
			continue
		}
		g := group[i]
		n[g]++
		if f, ok := first[g]; !ok || ps[i].At.Before(f) {
			first[g] = ps[i].At
		}
		if b, ok := best[g]; !ok || newer(ps[i], ps[b]) {
			best[g] = i
		}
	}
	out := make([]repository.MapPoint, 0, len(best))
	for i := range ps {
		g := group[i]
		if b, ok := best[g]; !ok || b != i {
			continue
		}
		p := ps[i]
		p.Captures, p.LastAt, p.FoundAt = n[g], p.At, first[g]
		out = append(out, p)
	}
	return out
}

// sameAddrSite: 2 hồ sơ có toạ độ, cùng CTV + cùng địa chỉ, có đủ gần để là 1 công trình không.
func sameAddrSite(a, b repository.MapPoint) bool {
	switch {
	case a.Approx && b.Approx:
		return true
	case a.Approx || b.Approx:
		return distM(a.Lat, a.Lng, b.Lat, b.Lng) <= approxAddrM
	default:
		return distM(a.Lat, a.Lng, b.Lat, b.Lng) <= sameAddrM
	}
}
