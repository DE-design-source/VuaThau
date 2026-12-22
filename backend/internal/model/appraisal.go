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
	{"ve_sinh", "Vệ sinh công trình"},
	{"be_tong", "Độ nét bê tông"},
	{"tuong_xay", "Độ nét tường xây"},
	{"an_toan", "An toàn lao động"},
	{"mep", "Độ nét MEP"},
	{"bao_che", "Biện pháp bao che"},
	{"ht_tuong", "Gđ hoàn thiện (cơ bản): tường"},
	{"ht_san", "Gđ hoàn thiện (cơ bản): sàn"},
	{"ht_tran", "Gđ hoàn thiện (cơ bản): trần"},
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

// AppraisalNA: tiêu chí không áp dụng theo loại chụp (slide 23, 22/12/2026): hồ sơ chỉ chụp ngoài không thấy bê tông,
// MEP, sàn, trần nên không chấm, không tính vào điểm.
func AppraisalNA(scope string) []string {
	if scope == ScopeOut {
		return []string{"be_tong", "mep", "ht_san", "ht_tran"}
	}
	return []string{}
}

// AppraisalTips: câu mẫu bấm để thêm vào ghi chú thẩm định (slide 31), admin sửa ở Cấu hình.
type AppraisalTips struct {
	Good []string `json:"good"` // điểm tốt
	Care []string `json:"care"` // cần lưu ý
}
