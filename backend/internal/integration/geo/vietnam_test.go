package geo

import "testing"

func TestInVietnamDropsForeignPlaces(t *testing.T) {
	ps := InVietnam([]Place{
		{Name: "Tây Ninh", Lat: 11.31, Lng: 106.10},
		{Name: "Svay Rieng (Campuchia)", Lat: 11.087, Lng: 105.799},
		{Name: "Viêng Chăn (Lào)", Lat: 17.975, Lng: 102.633},
		{Name: "Đà Nẵng", Lat: 16.054, Lng: 108.202},
	})
	if len(ps) != 2 || ps[0].Name != "Tây Ninh" || ps[1].Name != "Đà Nẵng" {
		t.Fatalf("InVietnam = %+v, muốn chỉ Tây Ninh, Đà Nẵng", ps)
	}
	if got := InVietnam(nil); len(got) != 0 {
		t.Fatalf("InVietnam(nil) = %+v", got)
	}
}
