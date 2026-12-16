package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"vuathau/backend/internal/model"
)

// fakeRater: chấm ảnh đại diện (ảnh thứ 4 đẹp nhất).
type fakeRater struct{ scores []int }

func (f *fakeRater) RateCovers(_ context.Context, images [][]byte) ([]int, error) {
	out := make([]int, len(images))
	copy(out, f.scores)
	return out, nil
}

// Ảnh đại diện (góp ý 30/11/2026): chấm nền ảnh chưa có điểm, kể cả hồ sơ không qua AI; mọi nơi dùng ảnh điểm cao nhất.
func TestCoverScan(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV ảnh đại diện")
	sale := e.staff(t, model.RoleSale)
	hid := e.newHouseP(t, ctv, 5, 9700, 10.78, e.newPhone())
	e.house.Wait()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := e.db.Exec(ctx, `UPDATE photos SET cover_at = NULL, cover_score = 0 WHERE house_id = $1`, hid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(ctx, `UPDATE houses SET ai_state = 'xong' WHERE id = $1`, hid); err != nil {
		t.Fatal(err)
	}
	var best int64
	if err := e.db.QueryRow(ctx, `SELECT id FROM photos WHERE house_id = $1 ORDER BY id OFFSET 3 LIMIT 1`, hid).Scan(&best); err != nil {
		t.Fatal(err)
	}
	var before string
	const snap = `SELECT status || amount || address || stage FROM houses WHERE id = $1`
	_ = e.db.QueryRow(ctx, snap, hid).Scan(&before)

	go e.house.RunCoverScan(ctx, &fakeRater{scores: []int{1, 0, 4, 9, 2}})
	left := -1
	for i := 0; i < 100 && left != 0; i++ {
		time.Sleep(100 * time.Millisecond)
		_ = e.db.QueryRow(ctx, `SELECT count(*) FROM photos WHERE house_id = $1 AND cover_at IS NULL`, hid).Scan(&left)
	}
	if left != 0 {
		t.Fatalf("còn %d ảnh chưa chấm", left)
	}
	var after string
	_ = e.db.QueryRow(ctx, snap, hid).Scan(&after)
	if before != after {
		t.Fatalf("chấm ảnh không được đổi hồ sơ: %q -> %q", before, after)
	}

	// sale: danh sách, chi tiết và bản đồ cùng ảnh điểm cao nhất (sale chỉ thấy công trình đã duyệt)
	e.roExec(t, `UPDATE houses SET status = 'da_duyet' WHERE id = $1`, hid)
	var list struct {
		Rows []struct {
			ID      int64 `json:"id"`
			CoverID int64 `json:"cover_id"`
		} `json:"rows"`
	}
	r := e.do(t, http.MethodGet, "/api/v1/sale/projects", sale.AccessToken, nil)
	_ = json.Unmarshal(r.Body.Data, &list)
	if len(list.Rows) != 1 || list.Rows[0].CoverID != best {
		t.Fatalf("danh sách sale, muốn ảnh %d: %s", best, r.Raw)
	}
	var one struct {
		CoverID   int64 `json:"cover_id"`
		PhotoList []struct {
			ID int64 `json:"id"`
		} `json:"photo_list"`
	}
	r = e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/sale/projects/%d", hid), sale.AccessToken, nil)
	_ = json.Unmarshal(r.Body.Data, &one)
	if one.CoverID != best {
		t.Fatalf("chi tiết sale: %s", r.Raw)
	}
	var mp struct {
		Points []struct {
			CoverID int64 `json:"cover_id"`
		} `json:"points"`
	}
	r = e.do(t, http.MethodGet, "/api/v1/sale/map", sale.AccessToken, nil)
	_ = json.Unmarshal(r.Body.Data, &mp)
	if len(mp.Points) != 1 || mp.Points[0].CoverID != best {
		t.Fatalf("bản đồ sale: %s", r.Raw)
	}
}
