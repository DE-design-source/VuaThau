package service

import (
	"errors"
	"testing"
	"time"

	"vuathau/backend/internal/repository"
)

func TestLarkName(t *testing.T) {
	for in, want := range map[string]string{
		"Nguyễn Văn Ánh":                "Nguyễn Văn Ánh",
		"  **Trần** [Thị](http://x.vn)": "Trần Thịhttpxvn",
		"<at id=all></at> @all\nBình":   "at idallat all Bình",
		"***":                           "Không tên",
	} {
		if got := larkName(in); got != want {
			t.Errorf("larkName(%q) = %q, muốn %q", in, got, want)
		}
	}
	if v := versionText("1.0.24 [x](y)*", 20); v != "1.0.24 x(y)" {
		t.Errorf("versionText: %q", v)
	}
}

func TestUsageText(t *testing.T) {
	for sec, want := range map[int64]string{0: "0 giây", 59: "59 giây", 120: "2 phút", 133: "2 phút 13 giây", 3725: "1 giờ 2 phút"} {
		if got := usageText(sec); got != want {
			t.Errorf("usageText(%d) = %q, muốn %q", sec, got, want)
		}
	}
}

func TestAppUsageReportInvalid(t *testing.T) {
	s := NewAppUsageService(nil, nil, nil, nil, AppUsageOptions{})
	const id = "3f2b8c1e-9a4d-4b6f-8e2a-1c3d5e7f9a0b"
	for _, in := range []AppUsageReport{
		{InstallID: "", Event: "open"},
		{InstallID: "3F2B8C1E-9A4D-4B6F-8E2A-1C3D5E7F9A0B", Event: "open"}, // chữ hoa
		{InstallID: "3f2b8c1e-9a4d-1b6f-8e2a-1c3d5e7f9a0b", Event: "open"}, // UUID v1
		{InstallID: id + "0", Event: "open"},
		{InstallID: id, Event: "ping"},
		{InstallID: id},
	} {
		if err := s.Report(t.Context(), in); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%+v: muốn ErrInvalidInput, có %v", in, err)
		}
	}
}

// Thẻ "Máy bỏ app": chỉ nhận tối đa 15 máy, "và X máy khác" theo tổng số máy mới bỏ.
func TestGoneCardTotal(t *testing.T) {
	list := make([]repository.AppGoneInstall, usageGoneTop)
	_, fields := goneCard(list, 40, 14)
	if len(fields) != usageGoneTop+1 || fields[usageGoneTop].Value != "và 25 máy khác" {
		t.Fatalf("thẻ: %d ô, ô cuối %+v", len(fields), fields[len(fields)-1])
	}
	if _, fields = goneCard(list[:3], 3, 14); len(fields) != 3 {
		t.Fatalf("không có máy khác: %d ô", len(fields))
	}
}

func TestUsageReportByRole(t *testing.T) {
	byRole := func(m map[string]int64) string {
		_, fields := usageReportCard(time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC), repository.AppUsageStats{ByRole: m}, 14)
		for _, f := range fields {
			if f.Name == "Máy còn dùng theo tài khoản" {
				return f.Value
			}
		}
		return ""
	}
	cases := []struct {
		in   map[string]int64
		want string
	}{
		{map[string]int64{}, "Cộng tác viên: 0\nNhà thầu: 0\nChưa đăng nhập: 0"},
		{map[string]int64{"ctv": 28, "": 32}, "Cộng tác viên: 28\nNhà thầu: 0\nChưa đăng nhập: 32"},
		{map[string]int64{"": 1, "nhathau": 2, "sale": 1, "thamdinh": 3, "admin": 0, "ctv": 5},
			"Cộng tác viên: 5\nNhà thầu: 2\nThẩm định viên: 3\nSale: 1\nChưa đăng nhập: 1"},
	}
	for _, c := range cases {
		if got := byRole(c.in); got != c.want {
			t.Errorf("ByRole %v:\n%q\nmuốn\n%q", c.in, got, c.want)
		}
	}
}
