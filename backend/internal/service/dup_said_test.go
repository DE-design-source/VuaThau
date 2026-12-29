package service

import (
	"testing"

	"vuathau/backend/internal/model"
)

func TestLastDupSaid(t *testing.T) {
	old := "Gần hồ sơ HS-01234 (cách khoảng 12m), có thể trùng công trình (chưa so ảnh)"
	said := model.Log{Action: ActDupSaid, Note: "Khác công trình: " + old, UserName: "Admin"}
	cases := []struct {
		name string
		dup  string
		logs []model.Log
		want string // "" = nil
	}{
		{"chưa kết luận", "", nil, ""},
		{"đã kết luận", "", []model.Log{said}, DupSaidOther},
		{"đang có cảnh báo lại", old, []model.Log{said}, ""},
		{"đã so sánh lại", "", []model.Log{said, {Action: ActDupReopen}}, ""},
		{"CTV gửi lại sau kết luận", "", []model.Log{said, {Action: ActSubmit}}, ""},
		{"cùng nhà đợt mới", "", []model.Log{{Action: ActDupSaid, Note: "Cùng nhà, đợt mới: " + old}}, DupSaidRound},
	}
	for _, c := range cases {
		got := lastDupSaid(&model.House{Dup: c.dup}, c.logs)
		if (got == nil) != (c.want == "") || (got != nil && got.Said != c.want) {
			t.Errorf("%s: got %+v, want %q", c.name, got, c.want)
		}
		if got != nil && got.Dup != old {
			t.Errorf("%s: dup cũ = %q", c.name, got.Dup)
		}
	}
}
