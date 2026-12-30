package tests

import (
	"fmt"
	"net/http"
	"testing"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

// Trang Nhà thầu gộp tài khoản app (30/12/2026): tài khoản thêm tay hiện trong danh sách kèm trạng thái hoạt động;
// trang chi tiết có dự án nhà thầu tự đăng, nhật ký (kèm tên dự án); người kiểm duyệt, thẩm định viên xem được ảnh nhật ký.
func TestContractorDetailApp(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	admin := e.staff(t, model.RoleAdmin)
	kd := e.staff(t, model.RoleKiemDuyet)
	td := e.staff(t, model.RoleThamDinh)
	sale := e.staff(t, model.RoleSale)
	const phone = "0908555666"
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/admin/nt", admin.AccessToken,
		map[string]string{"phone": phone, "name": "Anh Tâm", "company": "Xây dựng Tâm An"}), http.StatusOK)

	type row struct {
		Key      string `json:"key"`
		Activity string `json:"activity"`
		Account  *struct {
			ID       int64 `json:"id"`
			Projects int   `json:"projects"`
			Logs     int   `json:"logs"`
		} `json:"account"`
	}
	find := func() row {
		t.Helper()
		var d struct {
			Rows []row `json:"rows"`
		}
		decodeData(t, e.do(t, http.MethodGet, "/api/v1/contractors?no_name=1", kd.AccessToken, nil), &d)
		for _, r := range d.Rows {
			if r.Key == phone {
				return r
			}
		}
		t.Fatalf("danh sách Nhà thầu thiếu tài khoản app %s", phone)
		return row{}
	}
	if r := find(); r.Account == nil || r.Activity != service.NTNeverApp {
		t.Fatalf("tài khoản chưa dùng app: %+v", r)
	}

	// nhà thầu đăng 1 dự án, ghi 1 nhật ký có ảnh
	r := e.do(t, http.MethodPost, "/api/v1/auth/phone", "", map[string]string{"phone": phone})
	expectStatus(t, r, http.StatusOK)
	var lg struct {
		AccessToken string `json:"access_token"`
	}
	decodeData(t, r, &lg)
	r = e.do(t, http.MethodPost, "/api/v1/nt/projects", lg.AccessToken, map[string]string{"name": "Nhà phố Gò Vấp", "address": "12 Lê Đức Thọ"})
	expectStatus(t, r, http.StatusCreated)
	var cp struct {
		Project struct {
			ID int64 `json:"id"`
		} `json:"project"`
	}
	decodeData(t, r, &cp)
	expectStatus(t, e.upload(t, fmt.Sprintf("/api/v1/nt/projects/%d/logs", cp.Project.ID), lg.AccessToken, "files",
		[][]byte{photo(t, 8801)}, map[string]string{"note": "Đổ móng"}), http.StatusCreated)

	if r := find(); r.Account == nil || r.Account.Projects != 1 || r.Account.Logs != 1 || r.Activity != service.NTActive {
		t.Fatalf("sau khi ghi nhật ký: %+v", r)
	}

	var d struct {
		Activity    string `json:"activity"`
		AppProjects []struct {
			Name string `json:"name"`
		} `json:"app_projects"`
		Logs []struct {
			Note        string `json:"note"`
			ProjectName string `json:"project_name"`
			Media       []struct {
				ID int64 `json:"id"`
			} `json:"media"`
		} `json:"logs"`
	}
	decodeData(t, e.do(t, http.MethodGet, "/api/v1/contractors/"+phone, td.AccessToken, nil), &d)
	if d.Activity != service.NTActive || len(d.AppProjects) != 1 || d.AppProjects[0].Name != "Nhà phố Gò Vấp" ||
		len(d.Logs) != 1 || d.Logs[0].ProjectName != "Nhà phố Gò Vấp" || d.Logs[0].Note != "Đổ móng" || len(d.Logs[0].Media) != 1 {
		t.Fatalf("chi tiết nhà thầu: %+v", d)
	}
	img := fmt.Sprintf("/api/v1/nt/photos/%d?size=small", d.Logs[0].Media[0].ID)
	for _, tok := range []string{admin.AccessToken, kd.AccessToken, td.AccessToken} {
		if g := e.getRaw(t, img, tok); g.Status != http.StatusOK || len(g.Raw) == 0 {
			t.Fatalf("ảnh nhật ký: %d", g.Status)
		}
	}
	if g := e.getRaw(t, img, sale.AccessToken); g.Status != http.StatusForbidden {
		t.Fatalf("sale xem ảnh nhật ký: %d", g.Status)
	}
}
