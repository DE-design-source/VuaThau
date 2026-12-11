package tests

import (
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
)

// "Chuyển về Đang thi công": dự án hoàn thành (100%) mở lại không giữ tiến độ 100%.
func TestNhaThauReopenProgress(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	phone := e.newPhone()
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/nt", admin.AccessToken, map[string]string{"phone": phone, "name": "A", "company": "Xây dựng Mở Lại"}), http.StatusOK)
	r := e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": phone})
	expectStatus(t, r, http.StatusOK)
	var lg struct {
		AccessToken string `json:"access_token"`
	}
	decodeData(t, r, &lg)
	tok := lg.AccessToken
	r = e.do(t, http.MethodPost, "/api/v1/nt/projects", tok, map[string]any{"name": "Nhà phố Thủ Đức", "address": "5 Võ Văn Ngân, Thủ Đức", "progress": 40})
	expectStatus(t, r, http.StatusCreated)
	type proj struct {
		Project struct {
			ID       int64  `json:"id"`
			Status   string `json:"status"`
			Progress int    `json:"progress"`
		} `json:"project"`
	}
	var cp proj
	decodeData(t, r, &cp)
	path := fmt.Sprintf("/api/v1/nt/projects/%d", cp.Project.ID)
	put := func(body map[string]any) proj {
		t.Helper()
		r := e.do(t, http.MethodPut, path, tok, body)
		expectStatus(t, r, http.StatusOK)
		var p proj
		decodeData(t, r, &p)
		return p
	}
	if p := put(map[string]any{"name": "Nhà phố Thủ Đức", "status": "hoan_thanh"}); p.Project.Progress != 100 {
		t.Fatalf("hoàn thành: %+v", p.Project)
	}
	if p := put(map[string]any{"name": "Nhà phố Thủ Đức", "status": "dang_thi_cong"}); p.Project.Status != "dang_thi_cong" || p.Project.Progress >= 100 {
		t.Fatalf("chuyển về đang thi công vẫn 100%%: %+v", p.Project)
	}
	// nhà thầu gửi kèm tiến độ thì dùng đúng số đó
	put(map[string]any{"name": "Nhà phố Thủ Đức", "status": "hoan_thanh"})
	if p := put(map[string]any{"name": "Nhà phố Thủ Đức", "status": "dang_thi_cong", "progress": 75}); p.Project.Progress != 75 {
		t.Fatalf("mở lại kèm tiến độ: %+v", p.Project)
	}
}
