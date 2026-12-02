package geo

import "testing"

func TestParseLatLng(t *testing.T) {
	cases := []struct {
		in       string
		lat, lng float64
		ok       bool
	}{
		{"10.7769, 106.7009", 10.7769, 106.7009, true},
		{" 10.7769 106.7009 ", 10.7769, 106.7009, true},
		{"(21.0285;105.8542)", 21.0285, 105.8542, true},
		{"https://www.google.com/maps/place/Ch%E1%BB%A3+B%E1%BA%BFn+Th%C3%A0nh/@10.7724,106.6956,17z/data=!3m1!4b1!4m6!3m5!1s0x0:0x0!8m2!3d10.772461!4d106.698055", 10.772461, 106.698055, true},
		{"https://www.google.com/maps/@16.0544,108.2022,15z", 16.0544, 108.2022, true},
		{"https://www.google.com/maps/search/?api=1&query=10.80,106.71", 10.80, 106.71, true},
		{"https://maps.google.com/?q=10.80,+106.71", 10.80, 106.71, true},
		{"48.8584, 2.2945", 0, 0, false}, // ngoài Việt Nam: dán nhầm
		{"123 Lê Lợi, Huế", 0, 0, false},
		{"12 Nguyễn Huệ 3", 0, 0, false},
		{"https://example.com/@10.77,106.70", 0, 0, false}, // không phải link Google
	}
	for _, c := range cases {
		lat, lng, ok := ParseLatLng(c.in)
		if ok != c.ok || (ok && (lat != c.lat || lng != c.lng)) {
			t.Errorf("ParseLatLng(%q) = %v,%v,%v; muốn %v,%v,%v", c.in, lat, lng, ok, c.lat, c.lng, c.ok)
		}
	}
}

func TestIsShortMapLink(t *testing.T) {
	for in, want := range map[string]bool{
		"https://maps.app.goo.gl/AbC123xyz": true,
		"maps.app.goo.gl/AbC123xyz":         true,
		"https://goo.gl/maps/AbC123":        true,
		"https://goo.gl/other":              false,
		"https://evil.com/maps.app.goo.gl/": false,
	} {
		if IsShortMapLink(in) != want {
			t.Errorf("IsShortMapLink(%q) != %v", in, want)
		}
	}
}

func TestResolveMapLinkRejectsOtherHosts(t *testing.T) {
	g := New("")
	if _, _, err := g.ResolveMapLink(t.Context(), "https://evil.example/maps"); err == nil {
		t.Fatal("phải từ chối tên miền ngoài Google")
	}
}
