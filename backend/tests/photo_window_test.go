package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"vuathau/backend/internal/model"
)

// Sửa ảnh sau khi gửi (góp ý 15/12/2026): gửi duyệt xong CTV còn 1 tiếng để thêm / xoá ảnh, video; hết giờ, admin đã
// xử lý, hay CTV khác thì không được. GET /houses/{id} trả edit_until khi còn hạn.
func TestEditPhotosAfterSubmit(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	ctv := e.register(t, "CTV sửa ảnh sau khi gửi")
	other := e.register(t, "CTV khác")
	admin := e.staff(t, model.RoleAdmin)
	ctx := context.Background()

	type detail struct {
		House struct {
			Status string `json:"status"`
		} `json:"house"`
		Photos []struct {
			ID int64 `json:"id"`
		} `json:"photos"`
		Videos []struct {
			ID int64 `json:"id"`
		} `json:"videos"`
		EditUntil     *time.Time `json:"edit_until"`
		CanEditPhotos bool       `json:"can_edit_photos"`
	}
	get := func(id int64) detail {
		var d detail
		decodeData(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/houses/%d", id), ctv.AccessToken, nil), &d)
		return d
	}
	add := func(id int64, tok string, seed uint64) apiResp {
		return e.upload(t, fmt.Sprintf("/api/v1/houses/%d/photos", id), tok, "files", [][]byte{photo(t, seed)},
			map[string]string{"meta": cameraMeta(1, 10.61)})
	}
	amount := func(id int64) int64 {
		var a int64
		if err := e.db.QueryRow(ctx, `SELECT amount FROM houses WHERE id = $1`, id).Scan(&a); err != nil {
			t.Fatal(err)
		}
		return a
	}

	// nháp: không có hạn sửa sau khi gửi
	r := e.upload(t, "/api/v1/houses", ctv.AccessToken, "files", [][]byte{photo(t, 9700)}, map[string]string{"meta": cameraMeta(1, 10.61)})
	expectStatus(t, r, http.StatusCreated)
	var up uploadRes
	decodeData(t, r, &up)
	if d := get(*up.HouseID); d.EditUntil != nil || !d.CanEditPhotos {
		t.Fatalf("nháp: edit_until %v, can_edit_photos %v", d.EditUntil, d.CanEditPhotos)
	}

	id := e.newHouse(t, ctv, 4, 9710, 10.61)
	d := get(id)
	if d.House.Status != model.StatusPending || d.EditUntil == nil || !d.CanEditPhotos {
		t.Fatalf("vừa gửi: %+v", d)
	}
	if left := time.Until(*d.EditUntil); left <= 50*time.Minute || left > model.EditAfterSubmit {
		t.Fatalf("edit_until cách giờ gửi %v, muốn ~1 tiếng", left)
	}
	before := amount(id)

	// trong hạn: thêm ảnh (vẫn kiểm trùng ảnh như lúc soạn), tiền tính lại, ghi lịch sử
	r = add(id, ctv.AccessToken, 9720)
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &up)
	if up.Added != 1 {
		t.Fatalf("thêm trong hạn: %s", r.Raw)
	}
	if a := amount(id); a <= before {
		t.Fatalf("tiền sau thêm ảnh %d, trước %d", a, before)
	}
	r = add(id, ctv.AccessToken, 9720) // ảnh đã có: bị chặn
	expectStatus(t, r, http.StatusOK)
	decodeData(t, r, &up)
	if up.Added != 0 {
		t.Fatalf("ảnh trùng vẫn nhận: %s", r.Raw)
	}
	// trong hạn: gửi video không thêm gì (bỏ video 29/12/2026); xoá video cũ, xoá ảnh
	vpath := fmt.Sprintf("/api/v1/houses/%d/videos", id)
	expectStatus(t, e.uploadVideos(t, vpath, ctv.AccessToken, []string{"a.mp4"}, [][]byte{fakeVideo(9730, 50_000)}), http.StatusOK)
	e.oldVideo(t, id, fakeVideo(9731, 50_000), "video/mp4")
	d = get(id)
	if len(d.Videos) != 1 || len(d.Photos) != 5 {
		t.Fatalf("sau thêm: %d ảnh, %d video", len(d.Photos), len(d.Videos))
	}
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("%s/%d", vpath, d.Videos[0].ID), ctv.AccessToken, nil), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/houses/%d/photos/%d", id, d.Photos[0].ID), ctv.AccessToken, nil), http.StatusOK)
	var logs int
	_ = e.db.QueryRow(ctx, `SELECT COUNT(*) FROM house_logs WHERE house_id = $1 AND action = 'CTV sửa ảnh sau khi gửi'`, id).Scan(&logs)
	if logs != 3 { // thêm ảnh, xoá video cũ, xoá ảnh (gửi video không thêm gì nên không ghi)
		t.Fatalf("lịch sử sửa ảnh: %d dòng, muốn 3", logs)
	}
	// thông tin công trình vẫn khoá
	expectStatus(t, e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/houses/%d", id), ctv.AccessToken, map[string]any{"address": "x"}), http.StatusForbidden)

	// CTV khác: không thấy hồ sơ
	expectStatus(t, add(id, other.AccessToken, 9740), http.StatusNotFound)
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/houses/%d/photos/%d", id, d.Photos[1].ID), other.AccessToken, nil), http.StatusNotFound)

	// hết hạn: không thêm / xoá được, edit_until null, câu báo rõ
	if _, err := e.db.Exec(ctx, `UPDATE houses SET sent_at = NOW() - interval '61 minutes' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	r = add(id, ctv.AccessToken, 9750)
	expectStatus(t, r, http.StatusForbidden)
	if !strings.Contains(string(r.Raw), "quá 1 tiếng") {
		t.Fatalf("câu báo hết hạn: %s", r.Raw)
	}
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/houses/%d/photos/%d", id, d.Photos[1].ID), ctv.AccessToken, nil), http.StatusForbidden)
	if d := get(id); d.EditUntil != nil || d.CanEditPhotos {
		t.Fatalf("hết hạn: edit_until %v, can_edit_photos %v", d.EditUntil, d.CanEditPhotos)
	}

	// admin đã xử lý (trả lại rồi CTV gửi lại: mở hạn mới; duyệt: hết hạn ngay, kể cả khi hoàn tác về chờ duyệt)
	id2 := e.newHouseP(t, ctv, 3, 9760, 10.91, "0912 000 222")
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/review", id2), admin.AccessToken,
		map[string]string{"action": "duyet"}), http.StatusOK)
	expectStatus(t, add(id2, ctv.AccessToken, 9770), http.StatusForbidden)
	if d := get(id2); d.EditUntil != nil || d.CanEditPhotos {
		t.Fatalf("đã duyệt: edit_until %v", d.EditUntil)
	}
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/houses/%d/undo", id2), admin.AccessToken, nil), http.StatusOK)
	if d := get(id2); d.House.Status != model.StatusPending || d.EditUntil != nil {
		t.Fatalf("hoàn tác: status %s, edit_until %v", d.House.Status, d.EditUntil)
	}
	expectStatus(t, add(id2, ctv.AccessToken, 9771), http.StatusForbidden)

	// hồ sơ đã gửi phải còn ít nhất 1 ảnh
	id3 := e.newHouseP(t, ctv, 1, 9780, 11.21, "0912 000 333")
	d = get(id3)
	expectStatus(t, e.do(t, http.MethodDelete, fmt.Sprintf("/api/v1/houses/%d/photos/%d", id3, d.Photos[0].ID), ctv.AccessToken, nil), http.StatusBadRequest)
}
