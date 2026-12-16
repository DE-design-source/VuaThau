package service

import (
	"context"
	"log"
	"regexp"
	"slices"
	"strings"
	"time"

	"vuathau/backend/internal/integration/lark"
	"vuathau/backend/internal/province"
)

// Danh sách nhà thầu xuống Lark Base (góp ý 16/12/2026): mỗi ngày 1 lần ghi danh sách trang Nhà thầu (bỏ dòng chưa có tên)
// vào bảng "Danh sách nhà thầu từ CTV Vua Thầu". Khớp dòng cũ theo SĐT, không có SĐT thì theo tên; chỉ ghi các cột
// Vua Thầu có dữ liệu (tên, người đại diện, loại hình, SĐT, vai trò), cột người nhập tay (Năm sinh, Có Zalo...) giữ nguyên.
// Dòng trống sẵn trong bảng được dùng trước khi thêm dòng mới. Nhà thầu không còn trong danh sách thì không xoá.

// LarkNTExport: bảng Lark đọc / ghi được (app Lark có base:record:retrieve, create, update và quyền sửa Base).
type LarkNTExport interface {
	Fields(ctx context.Context) ([]lark.Field, error)
	Records(ctx context.Context) ([]lark.Record, error)
	AddRecords(ctx context.Context, rows []map[string]any) error
	UpdateRecords(ctx context.Context, rows []lark.Record) error
}

// ntExportCols: tên cột (bỏ dấu, chữ thường) theo thứ tự ưu tiên khi khớp.
var ntExportCols = struct{ name, contact, kind, phone, role string }{"ten nha thau", "nguoi dai dien", "loai hinh", "so dien thoai", "vai tro"}

// ntExportPlan: các dòng cần thêm và cần sửa để bảng khớp danh sách nhà thầu.
type ntExportPlan struct {
	Add    []map[string]any
	Update []lark.Record
}

// planNTExport: so danh sách nhà thầu với bảng Lark. Ô chọn 1 chỉ điền khi giá trị có sẵn trong lựa chọn của cột.
func planNTExport(cols []lark.Field, have []lark.Record, rows []ContractorRow) ntExportPlan {
	col := func(key string) *lark.Field {
		for i := range cols {
			if province.Key(cols[i].Name) == key {
				return &cols[i]
			}
		}
		for i := range cols {
			if strings.Contains(province.Key(cols[i].Name), key) {
				return &cols[i]
			}
		}
		return nil
	}
	cName, cContact, cKind, cPhone, cRole := col(ntExportCols.name), col(ntExportCols.contact), col(ntExportCols.kind), col(ntExportCols.phone), col(ntExportCols.role)
	ours := []*lark.Field{cName, cContact, cKind, cPhone, cRole}
	fill := func(m map[string]any, f *lark.Field, v string) {
		if f == nil {
			return
		}
		v = strings.TrimSpace(v)
		switch f.Type {
		case larkPhone:
			// ô SĐT của Lark từ chối chuỗi rỗng, khoảng trắng, 2 số trong 1 ô: chỉ ghi 1 số dạng toàn chữ số
			if p := larkPhoneOf(v); p != "" {
				m[f.Name] = p
			}
		case larkText:
			m[f.Name] = v
		case larkSelect:
			if v == "" {
				m[f.Name] = nil
				return
			}
			for _, o := range f.Options() {
				if province.Key(o) == province.Key(v) {
					m[f.Name] = o
					return
				}
			}
		}
	}
	cell := func(r lark.Record, f *lark.Field) string {
		if f == nil {
			return ""
		}
		return strings.TrimSpace(lark.Text(r.Fields[f.Name]))
	}
	keyOf := func(phone, name string) string {
		if d := larkPhoneOf(phone); d != "" {
			return "p:" + d
		}
		if n := province.Key(name); n != "" {
			return "n:" + n
		}
		return ""
	}
	byKey := map[string]lark.Record{}
	blank := []lark.Record{}
	for _, r := range have {
		empty := true
		for _, f := range ours {
			if cell(r, f) != "" {
				empty = false
				break
			}
		}
		if empty {
			blank = append(blank, r)
			continue
		}
		if k := keyOf(cell(r, cPhone), cell(r, cName)); k != "" {
			if _, dup := byKey[k]; !dup {
				byKey[k] = r
			}
		}
	}
	plan := ntExportPlan{}
	seen := map[string]bool{}
	for _, r := range rows {
		k := keyOf(r.Phone, r.Name)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		want := map[string]any{}
		fill(want, cName, sentenceName(r.Name)) // viết thường, hoa chữ đầu và tên riêng (góp ý 16/12/2026)
		fill(want, cContact, sentenceName(r.Contact))
		fill(want, cKind, r.Kind)
		fill(want, cPhone, r.Phone)
		fill(want, cRole, r.Role)
		if len(want) == 0 {
			continue
		}
		old, ok := byKey[k]
		if !ok {
			if len(blank) > 0 {
				old, blank = blank[0], blank[1:]
				plan.Update = append(plan.Update, lark.Record{ID: old.ID, Fields: want})
				continue
			}
			plan.Add = append(plan.Add, want)
			continue
		}
		diff := map[string]any{}
		for name, v := range want {
			s, _ := v.(string)
			if strings.TrimSpace(lark.Text(old.Fields[name])) != s {
				diff[name] = v
			}
		}
		if len(diff) > 0 {
			plan.Update = append(plan.Update, lark.Record{ID: old.ID, Fields: diff})
		}
	}
	return plan
}

var phoneRun = regexp.MustCompile(`\+?\d[\d .-]{7,14}\d`)

// larkPhoneOf: SĐT đầu tiên trong chuỗi, chỉ chữ số, 84xxx đổi về 0xxx; không có số 9-11 chữ số thì trả chuỗi rỗng.
func larkPhoneOf(s string) string {
	d := digitsOnly(phoneRun.FindString(s))
	if strings.HasPrefix(d, "84") && len(d) >= 11 {
		d = "0" + d[2:]
	}
	if len(d) < 9 || len(d) > 11 {
		return ""
	}
	return d
}

func digitsOnly(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b = append(b, s[i])
		}
	}
	return string(b)
}

// ExportLark: ghi danh sách nhà thầu xuống bảng Lark 1 lần. Trả số dòng thêm, số dòng sửa.
func (s *ContractorService) ExportLark(ctx context.Context, to LarkNTExport) (added, updated int, err error) {
	rows, err := s.List(ctx, false)
	if err != nil {
		return 0, 0, err
	}
	cols, err := to.Fields(ctx)
	if err != nil {
		return 0, 0, err
	}
	have, err := to.Records(ctx)
	if err != nil {
		return 0, 0, err
	}
	plan := planNTExport(cols, have, rows)
	for part := range slices.Chunk(plan.Update, lark.MaxBatch) {
		if err := to.UpdateRecords(ctx, part); err != nil {
			return added, updated, err
		}
		updated += len(part)
	}
	for part := range slices.Chunk(plan.Add, lark.MaxBatch) {
		if err := to.AddRecords(ctx, part); err != nil {
			return added, updated, err
		}
		added += len(part)
	}
	return added, updated, nil
}

// ntExportHour: giờ chạy mỗi ngày (giờ Việt Nam), lúc ít người dùng.
const ntExportHour = 2

// nextNTExport: lần chạy kế tiếp sau now (ntExportHour giờ VN).
func nextNTExport(now time.Time) time.Time {
	t := now.In(VN)
	next := time.Date(t.Year(), t.Month(), t.Day(), ntExportHour, 0, 0, 0, VN)
	if !next.After(t) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// RunLarkExport: chạy nền tới khi ctx huỷ: ghi 1 lần sau khi khởi động (bảng có dữ liệu ngay sau mỗi lần cập nhật máy chủ),
// rồi mỗi ngày lúc ntExportHour giờ. Lỗi chỉ ghi log: thử lại sau 30 phút (tối đa 3 lần), rồi chờ ngày sau.
func (s *ContractorService) RunLarkExport(ctx context.Context, to LarkNTExport) {
	wait, fails := 2*time.Minute, 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		a, u, err := s.ExportLark(ctx, to)
		wait = time.Until(nextNTExport(time.Now()))
		if err != nil {
			log.Printf("ghi danh sách nhà thầu xuống Lark: %v (đã thêm %d, sửa %d)", err, a, u)
			// lỗi mạng thoáng qua: 30 phút sau thử lại, tối đa 3 lần rồi chờ lần chạy hằng ngày
			if fails++; fails <= 3 {
				wait = min(wait, 30*time.Minute)
			}
		} else {
			fails = 0
			log.Printf("ghi danh sách nhà thầu xuống Lark: thêm %d, sửa %d", a, u)
		}
	}
}
