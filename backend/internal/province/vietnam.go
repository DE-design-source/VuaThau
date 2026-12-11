package province

import "sync"

// Khung bao lãnh thổ đất liền + đảo gần bờ của Việt Nam (không gồm Hoàng Sa, Trường Sa: không có công trình CTV chụp).
const (
	vnMinLat, vnMaxLat = 8.18, 23.39
	vnMinLng, vnMaxLng = 102.14, 109.47
)

// vnNear: ranh giới tỉnh đã rút gọn ~200m, điểm sát bờ biển / bờ sông biên giới có thể rơi ra ngoài đa giác:
// nhận điểm có 1 điểm cách chừng 1km (0,01°) nằm trong 1 tỉnh. Điểm sâu trong Campuchia / Lào vẫn bị loại.
const vnNear = 0.01

var (
	vnMu    sync.Mutex
	vnCache = map[[2]float64]bool{}
)

// InVietnam: toạ độ nằm trong Việt Nam (trong khung bao và trong / sát 1 tỉnh). Điểm trong khung bao nhưng ngoài mọi tỉnh
// (Campuchia, Lào, biển xa bờ): false. Kết quả được nhớ theo toạ độ (bản đồ gọi cho vài chục nghìn điểm mỗi lần).
func InVietnam(lat, lng float64) bool {
	if lat < vnMinLat || lat > vnMaxLat || lng < vnMinLng || lng > vnMaxLng {
		return false
	}
	k := [2]float64{lat, lng}
	vnMu.Lock()
	v, ok := vnCache[k]
	vnMu.Unlock()
	if ok {
		return v
	}
	v = At(lat, lng) != nil
	for _, d := range [][2]float64{{vnNear, 0}, {-vnNear, 0}, {0, vnNear}, {0, -vnNear}} {
		if v {
			break
		}
		v = At(lat+d[0], lng+d[1]) != nil
	}
	vnMu.Lock()
	if len(vnCache) > 200000 {
		clear(vnCache)
	}
	vnCache[k] = v
	vnMu.Unlock()
	return v
}
