package model

import "time"

// Complaint: thắc mắc tiền của CTV (slide Mai 19/12/2026 mục 4), admin ghi lại; hiện nhãn ở Thanh toán và trang hồ sơ
// tới khi bấm "Đã xử lý".
type Complaint struct {
	ID             int64      `json:"id"`
	CTVID          int64      `json:"ctv_id"`
	HouseID        *int64     `json:"house_id"`
	Note           string     `json:"note"`
	CreatedBy      *int64     `json:"-"`
	ByName         string     `json:"by_name"`
	CreatedAt      time.Time  `json:"created_at"`
	ResolvedByName string     `json:"resolved_by_name"`
	ResolvedAt     *time.Time `json:"resolved_at"`
}
