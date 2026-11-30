package model

import "encoding/json"

// CoverUnscored: điểm nền của ảnh AI chưa chấm: trên ảnh AI chấm 0..3 (xấu), dưới ảnh AI chấm từ 4.
const CoverUnscored = 35

// CoverRank: độ hợp làm ảnh đại diện, 0..100. AI đã chấm: điểm x 10. Chưa chấm: đoán từ dữ liệu có sẵn, không phải công
// trình thì 0; có SĐT (biển báo, bảng hiệu) hoặc nhiều chữ trên ảnh (biển báo, ảnh màn hình) thì trừ.
func (p *Photo) CoverRank() int {
	if p.CoverScored {
		return p.CoverScore * 10
	}
	if p.IsSite != nil && !*p.IsSite {
		return 0
	}
	r := CoverUnscored
	if p.Masked > 0 {
		r -= 10
	}
	return r - min(20, int(textArea(p.TextMask)*100))
}

// textArea: phần diện tích ảnh là chữ (0..1), theo vùng chữ OCR tìm được.
func textArea(mask []byte) float64 {
	var boxes []struct {
		W float64 `json:"w"`
		H float64 `json:"h"`
	}
	if len(mask) == 0 || json.Unmarshal(mask, &boxes) != nil {
		return 0
	}
	a := 0.0
	for _, b := range boxes {
		a += b.W * b.H
	}
	return min(a, 1)
}
