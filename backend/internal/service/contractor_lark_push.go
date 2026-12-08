package service

import (
	"context"
	"log"
	"strings"
	"time"

	"vuathau/backend/internal/integration/lark"
	"vuathau/backend/internal/pkg/safe"
	"vuathau/backend/internal/province"
)

// Nhà thầu tự đăng ký trong app (góp ý 08/12/2026): vào app ngay, không chờ xác minh; SĐT đăng ký được ghi thêm 1 dòng
// vào bảng Lark "Form Đăng ký nhà thầu" để Vua Thầu biết. Ghi chạy nền: Lark lỗi / thiếu quyền thì đăng ký vẫn xong.

// LarkNTWriter: bảng Lark ghi được (app Lark có quyền base:record:create). Nguồn đọc không có thì không ghi.
type LarkNTWriter interface {
	Fields(ctx context.Context) ([]lark.Field, error)
	AddRecord(ctx context.Context, fields map[string]any) (string, error)
}

// ntLarkInfo: thông tin 1 nhà thầu tự đăng ký, để ghi vào bảng Lark.
type ntLarkInfo struct {
	Phone, Company, Contact, Province, Address string
	Categories                                 []string
}

// Loại cột Lark.
const (
	larkText        = 1
	larkSelect      = 3
	larkMultiSelect = 4
	larkCheckbox    = 7
	larkPhone       = 13
)

// larkNTRow: các ô của dòng mới theo cột thật của bảng (khớp tên cột bỏ dấu, như lượt đọc form).
// Ô chọn chỉ điền giá trị có sẵn trong lựa chọn của cột; còn lại ghi vào Ghi chú. Tích "Xác minh tham gia" (đã vào app).
// minimal: chỉ SĐT, tên, người liên hệ, ghi chú (lần ghi thứ 2 khi lần đầu lỗi do kiểu cột).
func larkNTRow(cols []lark.Field, in ntLarkInfo, minimal bool) map[string]any {
	row := map[string]any{}
	extra := []string{}
	find := func(key string) *lark.Field {
		for i := range cols {
			if strings.Contains(province.Key(cols[i].Name), key) {
				return &cols[i]
			}
		}
		return nil
	}
	setText := func(key, v string) bool {
		f := find(key)
		if f == nil || v == "" || (f.Type != larkText && f.Type != larkPhone) {
			return false
		}
		row[f.Name] = v
		return true
	}
	pick := func(f *lark.Field, v string) string {
		for _, o := range f.Options() {
			if province.Key(o) == province.Key(v) {
				return o
			}
		}
		return ""
	}
	setChoice := func(key string, vals ...string) []string {
		f := find(key)
		if f == nil {
			return vals
		}
		if f.Type == larkText && !minimal {
			row[f.Name] = strings.Join(vals, ", ")
			return nil
		}
		if minimal || (f.Type != larkSelect && f.Type != larkMultiSelect) {
			return vals
		}
		got, miss := []string{}, []string{}
		for _, v := range vals {
			if o := pick(f, v); o != "" {
				got = append(got, o)
			} else if v != "" {
				miss = append(miss, v)
			}
		}
		switch {
		case len(got) == 0:
		case f.Type == larkSelect:
			row[f.Name] = got[0]
		default:
			row[f.Name] = got
		}
		return miss
	}
	setText("so dien thoai", in.Phone)
	setText("ten cong ty", in.Company)
	if !setText("nguoi lien he", in.Contact) && in.Contact != "" {
		extra = append(extra, "Người liên hệ: "+in.Contact)
	}
	if !minimal {
		setChoice("loai hinh", "Công ty")
		setChoice("vai tro", "Nhà thầu")
	}
	if in.Province != "" {
		if miss := setChoice("nhan thi cong", in.Province); len(miss) > 0 {
			extra = append(extra, "Khu vực: "+strings.Join(miss, ", "))
		}
	}
	if miss := setChoice("linh vuc thi cong", in.Categories...); len(miss) > 0 {
		extra = append(extra, "Lĩnh vực: "+strings.Join(miss, ", "))
	}
	if in.Address != "" {
		extra = append(extra, "Địa chỉ: "+in.Address)
	}
	if f := find("xac minh"); f != nil && f.Type == larkCheckbox && !minimal {
		row[f.Name] = true
	}
	note := "Đăng ký trong app Vua Thầu, vào app ngay (không chờ xác minh)."
	if len(extra) > 0 {
		note += " " + strings.Join(extra, ". ")
	}
	if f := find("ghi chu"); f != nil && f.Type == larkText {
		row[f.Name] = truncate(note, 1000)
	}
	return row
}

// pushLark: ghi dòng nhà thầu mới vào bảng Lark (chạy nền, lỗi chỉ ghi nhật ký).
func (s *ContractorService) pushLark(in ntLarkInfo) {
	w, ok := s.lark.(LarkNTWriter)
	if !ok {
		return
	}
	safe.Go("ghi nhà thầu vào Lark", func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		cols, err := w.Fields(ctx)
		if err != nil {
			log.Printf("Nhà thầu đăng ký trong app: không đọc được cột bảng Lark: %v", err)
			return
		}
		if _, err = w.AddRecord(ctx, larkNTRow(cols, in, false)); err == nil {
			return
		}
		log.Printf("Nhà thầu đăng ký trong app: ghi Lark lỗi (%v), ghi lại bản rút gọn", err)
		if _, err := w.AddRecord(ctx, larkNTRow(cols, in, true)); err != nil {
			log.Printf("Nhà thầu đăng ký trong app: không ghi được vào Lark: %v", err)
		}
	})
}
