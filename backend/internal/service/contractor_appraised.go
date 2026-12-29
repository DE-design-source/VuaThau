package service

import (
	"context"
	"sync"
	"time"
)

// Nhãn "Đã thẩm định" (slide 29/12/2026): nhà thầu có ít nhất 1 công trình đã được thẩm định viên chấm. Một nguồn cho
// trang Nhà thầu (web), hồ sơ năng lực, báo cáo gửi chủ nhà và bộ lọc Khám phá của app, gộp nhà thầu y như trang Nhà thầu.

const appraisedTTL = time.Minute

type appraisedCache struct {
	mu   sync.Mutex
	keys map[string]bool
	at   time.Time
}

// AppraisedKeys: khoá nhà thầu (SĐT chuẩn hoá như ntKey) đang có nhãn Đã thẩm định; nhớ 1 phút.
func (s *ContractorService) AppraisedKeys(ctx context.Context) (map[string]bool, error) {
	c := &s.appraised
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.keys != nil && time.Since(c.at) < appraisedTTL {
		return c.keys, nil
	}
	rs, raw, _, err := s.rows(ctx)
	if err != nil {
		return nil, err
	}
	keys := map[string]bool{}
	for _, r := range rs {
		if r.Status != NTVerified {
			continue
		}
		keys[r.Key] = true
		for _, k := range raw[r.Key] { // SĐT trên ảnh CTV đã gộp vào dòng này
			keys[contractorKey(k)] = true
		}
	}
	c.keys, c.at = keys, time.Now()
	return keys, nil
}

// appraisedFn: NTService hỏi nhãn Đã thẩm định qua hàm này (nil: không nhà thầu nào có nhãn).
type appraisedFn func(ctx context.Context) (map[string]bool, error)

// WithAppraised: nối nguồn nhãn Đã thẩm định (ContractorService.AppraisedKeys).
func (s *NTService) WithAppraised(f appraisedFn) *NTService {
	s.appraised = f
	return s
}

func (s *NTService) appraisedKeys(ctx context.Context) map[string]bool {
	if s.appraised == nil {
		return nil
	}
	keys, err := s.appraised(ctx)
	if err != nil {
		return nil // lỗi đọc: không hiện nhãn, không chặn trang
	}
	return keys
}

// isAppraised: SĐT nhà thầu này có nhãn Đã thẩm định không.
func (s *NTService) isAppraised(ctx context.Context, phone string) bool {
	return s.appraisedKeys(ctx)[ntKey(phone)]
}
