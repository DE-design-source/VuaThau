package province

import (
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Địa chỉ CTV gõ tự do (Messenger, form tuyển) hay chỉ ghi thành phố / quận, không ghi tỉnh: "Đà Lạt", "quận 12",
// "Q12", "Thủ Đức", "Biên Hòa"... (góp ý #61). cities: thành phố, thị xã, quận, huyện quen thuộc -> tên tỉnh (mới hoặc cũ).
// Bỏ các tên hay trùng tên phường / xã nơi khác (Tân Phú, Tân Bình, Thanh Xuân...).
// Chỉ dùng khi địa chỉ không có tên tỉnh (Guess), không đổi cách gán tỉnh công trình (FromAddress).
var cities = map[string]string{
	// TP. Hồ Chí Minh (kể cả Bình Dương, Bà Rịa - Vũng Tàu cũ)
	"sai gon": "Hồ Chí Minh", "sg": "Hồ Chí Minh", "thu duc": "Hồ Chí Minh", "go vap": "Hồ Chí Minh", "phu nhuan": "Hồ Chí Minh",
	"binh tan": "Hồ Chí Minh", "cu chi": "Hồ Chí Minh", "hoc mon": "Hồ Chí Minh", "nha be": "Hồ Chí Minh",
	"can gio": "Hồ Chí Minh", "binh chanh": "Hồ Chí Minh",
	"thu dau mot": "Bình Dương", "di an": "Bình Dương", "thuan an": "Bình Dương", "ben cat": "Bình Dương",
	"ba ria": "Bà Rịa - Vũng Tàu",
	// Hà Nội
	"cau giay": "Hà Nội", "dong da": "Hà Nội", "ha dong": "Hà Nội", "long bien": "Hà Nội", "tu liem": "Hà Nội",
	"hai ba trung": "Hà Nội", "hoan kiem": "Hà Nội", "ba dinh": "Hà Nội", "tay ho": "Hà Nội", "gia lam": "Hà Nội",
	"dong anh": "Hà Nội", "soc son": "Hà Nội",
	// Đồng Nai (kể cả Bình Phước cũ)
	"bien hoa": "Đồng Nai", "long khanh": "Đồng Nai", "nhon trach": "Đồng Nai", "trang bom": "Đồng Nai", "long thanh": "Đồng Nai",
	"dong xoai": "Bình Phước",
	// Lâm Đồng (kể cả Đắk Nông, Bình Thuận cũ)
	"da lat": "Lâm Đồng", "dalat": "Lâm Đồng", "bao loc": "Lâm Đồng", "duc trong": "Lâm Đồng", "di linh": "Lâm Đồng",
	"phan thiet": "Bình Thuận", "gia nghia": "Đắk Nông",
	// Miền Trung, Tây Nguyên
	"nha trang": "Khánh Hòa", "cam ranh": "Khánh Hòa", "phan rang": "Ninh Thuận", "hoi an": "Quảng Nam", "tam ky": "Quảng Nam",
	"hai chau": "Đà Nẵng", "son tra": "Đà Nẵng", "ngu hanh son": "Đà Nẵng", "thanh khe": "Đà Nẵng", "lien chieu": "Đà Nẵng",
	"pleiku": "Gia Lai", "quy nhon": "Bình Định", "buon ma thuot": "Đắk Lắk", "buon me thuot": "Đắk Lắk", "bmt": "Đắk Lắk",
	"tuy hoa": "Phú Yên", "dong hoi": "Quảng Bình", "sam son": "Thanh Hóa",
	// Miền Bắc
	"ha long": "Quảng Ninh", "cam pha": "Quảng Ninh", "mong cai": "Quảng Ninh", "uong bi": "Quảng Ninh",
	"viet tri": "Phú Thọ", "vinh yen": "Vĩnh Phúc", "sa pa": "Lào Cai", "sapa": "Lào Cai",
	// Miền Tây
	"ninh kieu": "Cần Thơ", "long xuyen": "An Giang", "chau doc": "An Giang", "rach gia": "Kiên Giang", "phu quoc": "Kiên Giang",
	"my tho": "Tiền Giang", "sa dec": "Đồng Tháp", "cao lanh": "Đồng Tháp",
}

// quận 1..12 (Q1, Q.12, Q 12, quận 12): chỉ TP. Hồ Chí Minh có quận đánh số.
var hcmDistrict = regexp.MustCompile(`(^| )(quan|q) ?(1[0-2]|[1-9])( |$)`)

var (
	cityOnce sync.Once
	cityTo   map[string]*Province
	cityKeys []string // khoá dài trước
)

func loadCities() {
	once.Do(load)
	cityTo = map[string]*Province{}
	for k, name := range cities {
		if p, ok := byKey[Key(name)]; ok {
			cityTo[k] = p
		}
	}
	for k := range cityTo {
		cityKeys = append(cityKeys, k)
	}
	sort.Slice(cityKeys, func(i, j int) bool { return len(cityKeys[i]) > len(cityKeys[j]) })
}

// Guess: tỉnh của 1 địa chỉ gõ tự do (chữ hoa / thường, có dấu hay không đều được). Có tên tỉnh: như FromAddress;
// không có thì theo thành phố / quận / huyện quen thuộc (Đà Lạt -> Lâm Đồng, quận 12 / Thủ Đức -> TP. Hồ Chí Minh,
// Biên Hòa -> Đồng Nai...). Không đoán được: nil.
func Guess(addr string) *Province {
	if strings.TrimSpace(addr) == "" {
		return nil
	}
	if p := FromAddress(addr); p != nil {
		return p
	}
	cityOnce.Do(loadCities)
	parts := strings.Split(addr, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		k := Key(parts[i])
		if hcmDistrict.MatchString(k) {
			return byKey["ho chi minh"]
		}
		k = " " + k + " "
		for _, key := range cityKeys {
			if strings.Contains(k, " "+key+" ") {
				return cityTo[key]
			}
		}
	}
	return nil
}
