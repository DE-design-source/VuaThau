package geo

import (
	"slices"

	"vuathau/backend/internal/province"
)

// InVietnam: chỉ giữ địa điểm nằm trong Việt Nam. Tra địa chỉ đôi khi ra chỗ trùng tên bên Campuchia / Lào
// (góp ý 11/12/2026: một ghim công trình nằm trong Campuchia); mọi nơi dùng Search đều chỉ cần địa điểm trong nước.
func InVietnam(ps []Place) []Place {
	return slices.DeleteFunc(ps, func(p Place) bool { return !province.InVietnam(p.Lat, p.Lng) })
}
