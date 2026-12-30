package service

import (
	"context"
	"strconv"
	"time"

	"vuathau/backend/internal/repository"
)

// Trang Nhà thầu gộp thêm tài khoản app (30/12/2026): mỗi dòng có tài khoản nhà thầu thì kèm số dự án, nhật ký,
// lần mở app gần nhất và trạng thái hoạt động; tài khoản chưa khớp dòng nào (thêm tay ở tab Nhà thầu dùng app) thành dòng mới.

// Trạng thái hoạt động: theo lần mở app hoặc ghi nhật ký gần nhất.
const (
	NTActive   = "Đang hoạt động"  // trong 7 ngày
	NTLowUse   = "Ít hoạt động"    // trong 30 ngày
	NTInactive = "Ngừng hoạt động" // quá 30 ngày
	NTNeverApp = "Chưa dùng app"   // có tài khoản, chưa từng mở app hay ghi nhật ký
)

// activityOf: trạng thái hoạt động theo lần hoạt động gần nhất.
func activityOf(last *time.Time, now time.Time) string {
	if last == nil {
		return NTNeverApp
	}
	switch d := now.Sub(*last); {
	case d <= 7*24*time.Hour:
		return NTActive
	case d <= 30*24*time.Hour:
		return NTLowUse
	default:
		return NTInactive
	}
}

// latest: mốc mới hơn trong 2 mốc (nil: chưa có).
func latest(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.After(*a)) {
		return b
	}
	return a
}

// WithApps: list đọc mọi tài khoản nhà thầu (NTService.Contractors); data đọc dự án + nhật ký 1 tài khoản (NTService.Account).
func (s *ContractorService) WithApps(list func(ctx context.Context) ([]repository.NTContractor, error),
	data func(ctx context.Context, uid int64) ([]repository.NTProject, []NTAccountLog, error)) *ContractorService {
	s.apps, s.appData = list, data
	return s
}

// attachAccounts: gắn tài khoản app vào dòng cùng SĐT; tài khoản chưa có dòng thì thêm dòng mới. Xếp lại thứ tự.
func attachAccounts(out []ContractorRow, accs []repository.NTContractor, now time.Time) []ContractorRow {
	idx := make(map[string]int, len(out))
	for i := range out {
		idx[out[i].Key] = i
	}
	// SĐT của nhóm ảnh CTV đã gộp vào dòng khác: tài khoản đó thuộc dòng nhận gộp, không thêm dòng trùng
	for i := range out {
		for _, m := range out[i].Merged {
			if _, ok := idx[m.Key]; !ok {
				idx[m.Key] = i
			}
		}
	}
	for _, a := range accs {
		k := ntKey(a.Phone)
		if len(k) < 9 {
			k = "app:" + strconv.FormatInt(a.ID, 10)
		}
		i, ok := idx[k]
		if !ok {
			name := a.Company
			if !hasName(name) {
				name = a.Name
			}
			out = append(out, ContractorRow{Key: k, Name: collapseRepeat(name), Phone: a.Phone, Status: NTUnverified,
				NoName: !hasName(name), Joined: a.CreatedAt, Updated: a.CreatedAt})
			i = len(out) - 1
			idx[k] = i
		}
		acc := a
		r := &out[i]
		r.Account = &acc
		r.LastActive = latest(a.LastLog, a.LastSeen)
		r.Activity = activityOf(r.LastActive, now)
	}
	sortContractors(out)
	return out
}
