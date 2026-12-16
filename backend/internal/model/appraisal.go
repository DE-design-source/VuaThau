package model

import "time"

// Thẩm định công trình (15/12/2026): thẩm định viên chấm 1-4 sao từng tiêu chí + ghi chú cho mỗi bộ ảnh (hồ sơ).
// Mỗi thẩm định viên 1 phiếu / hồ sơ.

type Criterion struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// AppraisalCriteria: key lưu trong CSDL, không đổi; thêm tiêu chí mới thì thêm key mới.
var AppraisalCriteria = []Criterion{
	{"ve_sinh", "Vệ Sinh Công Trình"},
	{"be_tong", "Độ Nét Bê Tông"},
	{"tuong_xay", "Độ Nét Tường Xây"},
	{"an_toan", "An Toàn Lao Động"},
	{"mep", "Độ Nét Mep"},
	{"bao_che", "Biện Pháp Bao Che"},
	{"ht_tuong", "Gđ Hoàn Thiện (Cơ Bản): Tường"},
	{"ht_san", "Gđ Hoàn Thiện (Cơ Bản): Sàn"},
	{"ht_tran", "Gđ Hoàn Thiện (Cơ Bản): Trần"},
}

const AppraisalMaxStars = 4

// AppraisalBy: phiếu đã lưu kèm tên thẩm định viên (admin, sale xem điểm).
type AppraisalBy struct {
	Appraisal
	By string `json:"by"`
}

type Appraisal struct {
	HouseID   int64          `json:"house_id"`
	UserID    int64          `json:"-"`
	Scores    map[string]int `json:"scores"` // key tiêu chí -> 1..4 sao; tiêu chí chưa chấm không có trong map
	Note      string         `json:"note"`
	UpdatedAt *time.Time     `json:"updated_at"` // nil: chưa lưu lần nào
}
