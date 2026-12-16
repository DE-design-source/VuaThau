package service

import (
	"context"
	"fmt"
	"log"
	"slices"
	"time"
)

// Merge: admin / người kiểm duyệt gộp dòng nhà thầu chỉ có từ ảnh CTV (key) vào nhà thầu khác (into), vd tên trên
// biển hiệu khác SĐT đăng ký form (slide 1 deck Mai, 16/12/2026). Lưu trong contractor_links; công trình của dòng
// key chuyển sang dòng into.
func (s *ContractorService) Merge(ctx context.Context, key, into string, by int64) (string, error) {
	if key == "" || into == "" || key == into {
		return "", fail(ErrInvalidInput, "Chọn nhà thầu khác để gộp vào.")
	}
	rs, raw, _, err := s.rows(ctx)
	if err != nil {
		return "", err
	}
	var src, dst *ContractorRow
	for i := range rs {
		switch rs[i].Key {
		case key:
			src = &rs[i]
		case into:
			dst = &rs[i]
		}
	}
	if src == nil || dst == nil {
		return "", fail(ErrNotFound, "Không tìm thấy nhà thầu.")
	}
	if src.Registered {
		return "", fail(ErrInvalidInput, "Nhà thầu này đã đăng ký form: chỉ gộp được dòng trích từ ảnh CTV vào nhà thầu khác.")
	}
	keys := []string{}
	for _, rk := range raw[key] {
		if pk := contractorKey(rk); !slices.Contains(keys, pk) {
			keys = append(keys, pk)
		}
	}
	for _, pk := range keys {
		if err := s.repo.SetLink(ctx, pk, into, by); err != nil {
			return "", err
		}
	}
	s.dropAliases()
	return fmt.Sprintf("Đã gộp %s vào %s.", rowLabel(src), rowLabel(dst)), nil
}

// Unmerge: tách nhóm ảnh CTV (from) khỏi nhà thầu key, không tự khớp theo tên nữa.
func (s *ContractorService) Unmerge(ctx context.Context, key, from string, by int64) (string, error) {
	rs, _, _, err := s.rows(ctx)
	if err != nil {
		return "", err
	}
	for _, r := range rs {
		if r.Key != key {
			continue
		}
		for _, m := range r.Merged {
			if m.Key == from {
				if err := s.repo.SetLink(ctx, from, from, by); err != nil {
					return "", err
				}
				s.dropAliases()
				return fmt.Sprintf("Đã tách %s thành nhà thầu riêng.", mergedLabel(m)), nil
			}
		}
		return "", fail(ErrNotFound, "Nhóm này không gộp vào nhà thầu đã chọn.")
	}
	return "", fail(ErrNotFound, "Không tìm thấy nhà thầu.")
}

// Aliases: khoá nhóm ảnh CTV -> khoá dòng nhà thầu đã gộp vào, để bản đồ admin (lọc theo nhà thầu, link trên thẻ
// công trình) dùng cùng khoá với trang Nhà thầu. Nhớ 1 phút. Lỗi: map rỗng (bản đồ vẫn chạy, chỉ chưa gộp).
func (s *ContractorService) Aliases(ctx context.Context) map[string]string {
	s.aliasMu.Lock()
	defer s.aliasMu.Unlock()
	if s.alias != nil && time.Since(s.aliasAt) < time.Minute {
		return s.alias
	}
	_, raw, _, err := s.rows(ctx)
	if err != nil {
		log.Printf("khoá nhà thầu đã gộp: %v", err)
		return map[string]string{}
	}
	m := map[string]string{}
	for k, rks := range raw {
		for _, rk := range rks {
			if pk := contractorKey(rk); pk != k {
				m[pk] = k
			}
		}
	}
	s.alias, s.aliasAt = m, time.Now()
	return m
}

func (s *ContractorService) dropAliases() {
	s.aliasMu.Lock()
	s.alias = nil
	s.aliasMu.Unlock()
}

func rowLabel(r *ContractorRow) string {
	if r.Name != "" {
		return r.Name
	}
	return r.Phone
}

func mergedLabel(m MergedFrom) string {
	if m.Name != "" {
		return m.Name
	}
	return m.Phone
}
