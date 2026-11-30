package service

import (
	"context"
	"errors"
	"log"
	"time"

	"vuathau/backend/internal/integration/ai"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/pkg/safe"
	"vuathau/backend/internal/repository"
)

// Ảnh đại diện công trình (góp ý 30/11/2026): phải thấy tổng thể công trình; tránh ảnh biển báo, ảnh lem nhem,
// ảnh chụp màn hình. Điểm mỗi ảnh: model.Photo.CoverRank.
//   - ảnh CTV nộp từ app: AI chấm cùng lượt đọc ảnh (runAI);
//   - ảnh cũ và ảnh Messenger (không qua runAI): chấm nền ở đây, CHỈ lấy điểm ảnh đại diện, không đụng giờ chụp,
//     địa chỉ, tiền, trạng thái của hồ sơ. Tốn tiền AI nên chỉ chạy khi bật COVER_AI=1.

// coverLow: điểm thấp hơn mức này là chưa có ảnh đại diện tốt, tìm thêm ở các lần chụp khác của cùng công trình.
const coverLow = model.CoverUnscored

// bestCover: vị trí ảnh hợp làm ảnh đại diện nhất; bằng nhau thì ảnh đứng trước.
func bestCover(ps []model.Photo) int {
	b := 0
	for i := range ps {
		if ps[i].CoverRank() > ps[b].CoverRank() {
			b = i
		}
	}
	return b
}

// pickCovers: hồ sơ id -> ảnh đại diện. Lần chụp gần nhất (last) không có ảnh tốt (bảng hiệu, ảnh màn hình...)
// thì lấy ảnh tốt nhất trong các lần chụp khác của cùng công trình (near).
func pickCovers(ids []int64, last map[int64]int64, near map[int64][]int64, covers map[int64]repository.Cover) map[int64]int64 {
	out := make(map[int64]int64, len(ids))
	for _, id := range ids {
		c, ok := covers[last[id]]
		if !ok || c.Rank < coverLow {
			for _, h := range append([]int64{id}, near[id]...) {
				if o, has := covers[h]; has && (!ok || o.Rank > c.Rank) {
					c, ok = o, true
				}
			}
		}
		if ok {
			out[id] = c.PhotoID
		}
	}
	return out
}

// RunCoverScan: chấm nền ảnh chưa có điểm đại diện, từng hồ sơ, mới nhất trước. Chạy tới khi ctx huỷ.
func (s *houseService) RunCoverScan(ctx context.Context, rater ai.CoverRater) {
	safe.Run("chấm ảnh đại diện", func() { s.runCoverScan(ctx, rater) })
}

func (s *houseService) runCoverScan(ctx context.Context, rater ai.CoverRater) {
	if rater == nil {
		log.Printf("Chấm ảnh đại diện: tắt (AI chưa bật)")
		return
	}
	log.Printf("Chấm ảnh đại diện: bật")
	skip := []int64{} // hồ sơ lỗi 3 lần: bỏ qua tới lần khởi động sau
	fails := map[int64]int{}
	for {
		n, hid, err := s.scoreNextHouse(ctx, rater, skip)
		wait := time.Second
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			log.Printf("chấm ảnh đại diện hồ sơ #%d: %v", hid, err)
			if fails[hid]++; hid > 0 && fails[hid] >= 3 {
				skip = append(skip, hid)
			}
			wait = 2 * time.Minute // AI hết hạn mức / mất mạng: không gọi dồn
			if errors.Is(err, ai.ErrCoverMissing) {
				wait = time.Second // lỗi riêng hồ sơ này: không bắt cả hàng đợi chờ
			}
		case n == 0:
			wait = time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// maxCoverBatch: số ảnh tối đa gửi AI trong 1 lượt chấm.
const maxCoverBatch = 12

// scoreNextHouse: chấm 1 hồ sơ còn ảnh chưa chấm. Trả số ảnh đã xử lý (0: hết việc) và hồ sơ đó.
func (s *houseService) scoreNextHouse(ctx context.Context, rater ai.CoverRater, skip []int64) (int, int64, error) {
	hid, todo, err := s.photos.NoCover(ctx, skip, maxCoverBatch)
	if err != nil || len(todo) == 0 {
		return 0, 0, err
	}
	sent := []repository.CoverTodo{}
	images := [][]byte{}
	for _, t := range todo {
		b, err := s.files.ReadCard(t.SHA256) // cỡ thẻ đủ để chấm, rẻ hơn ảnh 1568px
		if err != nil {
			// mất file: không làm ảnh đại diện được, không quét lại mãi
			if err := s.photos.SetCover(ctx, t.ID, 0); err != nil {
				return 0, hid, err
			}
			continue
		}
		sent = append(sent, t)
		images = append(images, b)
	}
	if len(images) == 0 {
		return len(todo), hid, nil
	}
	actx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	scores, err := rater.RateCovers(actx, images)
	if err != nil {
		return 0, hid, err
	}
	for i, t := range sent {
		if err := s.photos.SetCover(ctx, t.ID, scores[i]); err != nil {
			return 0, hid, err
		}
	}
	return len(todo), hid, nil
}
