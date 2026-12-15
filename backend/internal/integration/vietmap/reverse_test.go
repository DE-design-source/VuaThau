package vietmap

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestParseReverse(t *testing.T) {
	body := `[{"lat":10.75,"lng":106.66,"ref_id":"x","distance":0.01,"address":"Phường Chợ Quán,Thành Phố Hồ Chí Minh",
		"name":"3 Trần Nhân Tôn","display":"3 Trần Nhân Tôn Phường Chợ Quán,Thành Phố Hồ Chí Minh",
		"boundaries":[{"type":2,"id":1,"name":"Chợ Quán","prefix":"Phường","full_name":"Phường Chợ Quán"},
			{"type":0,"id":2,"name":"Hồ Chí Minh","prefix":"Thành Phố","full_name":"Thành Phố Hồ Chí Minh"}]}]`
	got, err := parseReverse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"Phường Chợ Quán", "Chợ Quán"}) {
		t.Fatalf("tên phường: %q", got)
	}
	if _, err := parseReverse([]byte(`{"code":"ERROR"}`)); err == nil {
		t.Fatal("kết quả không phải mảng: phải báo lỗi")
	}
}

// Lỗi không được lộ khoá API (đường dẫn có ?apikey=).
func TestReverseKeyNotLeaked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apikey") != "BI-MAT" || r.URL.Query().Get("display_type") != "1" {
			t.Errorf("query: %s", r.URL.RawQuery)
		}
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c := New("BI-MAT").WithBase(srv.URL)
	if _, err := c.Reverse(context.Background(), 10.7, 106.6); err == nil || strings.Contains(err.Error(), "BI-MAT") {
		t.Fatalf("lỗi HTTP: %v", err)
	}
	c = New("BI-MAT").WithBase("http://127.0.0.1:1/khong-co")
	if _, err := c.Reverse(context.Background(), 10.7, 106.6); err == nil || strings.Contains(err.Error(), "BI-MAT") {
		t.Fatalf("lỗi mạng: %v", err)
	}
	if New("  ") != nil {
		t.Fatal("chưa có khoá: nil")
	}
}
