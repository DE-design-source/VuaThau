package router

import (
	"net/http/httptest"
	"testing"
)

// File tĩnh và ảnh không qua giới hạn tốc độ chung; API dữ liệu và mọi lệnh ghi vẫn qua.
func TestFreeRead(t *testing.T) {
	cases := []struct {
		method, path string
		free         bool
	}{
		{"GET", "/app/main.dart.js", true},
		{"GET", "/assets/index-abc.js", true},
		{"GET", "/api/v1/photos/12", true},
		{"GET", "/api/v1/nt/photos/7", true},
		{"GET", "/api/v1/public/photos/3", true},
		{"GET", "/api/v1/public/nt/ab12/photos/9", true},
		{"GET", "/api/v1/public/bc/xy/photos/4", true},
		{"POST", "/api/v1/photos/12", false},
		{"POST", "/app/x", false},
		{"GET", "/api/v1/houses", false},
		{"GET", "/health", false},
		{"GET", "/tai-app/buildmap.apk", false},
		{"GET", "/api/v1/nt/home", false},
		{"GET", "/api/v1/photos/12/extra", false},
		{"GET", "/api/v1/houses/5/photos", false},
	}
	for _, c := range cases {
		if got := freeRead(httptest.NewRequest(c.method, c.path, nil)); got != c.free {
			t.Errorf("%s %s: free=%v, muốn %v", c.method, c.path, got, c.free)
		}
	}
}
