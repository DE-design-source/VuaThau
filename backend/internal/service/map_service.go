package service

import (
	"context"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
)

// MapData: bản đồ công trình toàn quốc + bảng số công trình mỗi CTV đã chụp + theo 34 tỉnh, thành.
type MapData struct {
	Points    []repository.MapPoint `json:"points"`
	CTVs      []repository.CTVSites `json:"ctvs"`
	CTVPins   []CTVPin              `json:"ctv_pins"`  // lớp Cộng tác viên: mọi CTV, vị trí, loại, trạng thái
	Customers []repository.Customer `json:"customers"` // lớp Khách hàng (pipeline Kinh doanh Dezon Pro)
	Provinces []ProvinceSites       `json:"provinces"` // đủ 34 tỉnh (kể cả chưa có công trình), theo bộ lọc CTV / ngày
	DupDays   int                   `json:"dup_days"`
	Filter    OverviewQuery         `json:"filter"`
}

func (s *houseService) Map(ctx context.Context, q OverviewQuery) (*MapData, error) {
	f := repository.HouseFilter{CTVID: q.CTV}
	if _, ok := model.Statuses[q.Status]; ok {
		f.Statuses = []string{q.Status}
	} else {
		q.Status = ""
	}
	if t := dayStart(q.From); t != nil {
		f.From = t
	} else {
		q.From = ""
	}
	if t := dayStart(q.To); t != nil {
		f.To = ptr(t.AddDate(0, 0, 1))
	} else {
		q.To = ""
	}
	st, err := s.settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	since := s.now().AddDate(0, 0, -st.DupDays)
	res := &MapData{DupDays: st.DupDays, Filter: q}
	if province.ByCode(q.Province) == nil {
		q.Province = ""
		res.Filter.Province = ""
	}
	// Lấy mọi điểm theo ngày / trạng thái, lọc tỉnh và CTV ở đây: số trong ô Tỉnh (theo CTV đang chọn) và ô CTV
	// (theo tỉnh đang chọn) đếm từ chính các điểm này nên luôn khớp danh sách.
	f.CTVID = 0
	all, err := s.houses.MapPoints(ctx, f)
	if err != nil {
		return nil, err
	}
	type count struct{ total, recent int }
	byProv, byCTV := map[string]count{}, map[int64]int{}
	res.Points = []repository.MapPoint{}
	sites := make([]sitePos, len(all))
	for i, p := range all {
		sites[i] = sitePos{p.Lat, p.Lng}
		inCTV, inProv := q.CTV <= 0 || p.CTVID == q.CTV, q.Province == "" || p.Province == q.Province
		if inCTV {
			c := byProv[p.Province]
			c.total++
			if p.Status != model.StatusRejected && !p.At.Before(since) {
				c.recent++
			}
			byProv[p.Province] = c
		}
		if inProv {
			byCTV[p.CTVID]++
		}
		if inCTV && inProv {
			res.Points = append(res.Points, p)
		}
	}
	var dz map[string]int
	if q.CTV <= 0 && q.Status == "" && q.From == "" && q.To == "" { // đang lọc hồ sơ thì bản đồ không hiện Dezon
		if dz, err = s.dezonByProvince(ctx, sites); err != nil {
			return nil, err
		}
	}
	for _, p := range province.All() {
		c := byProv[p.Code]
		res.Provinces = append(res.Provinces, ProvinceSites{Code: p.Code, Name: p.Name, Merged: p.Merged, Total: c.total, Recent: c.recent, Dezon: dz[p.Code]})
	}
	// Màu theo lần chụp gần nhất của công trình; VIP: chụp công trình đầu tiên
	idx, _, err := s.sites(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(res.Points))
	for i, p := range res.Points {
		ids[i] = p.ID
	}
	covers, err := s.siteCovers(ctx, idx, ids)
	if err != nil {
		return nil, err
	}
	for i := range res.Points {
		if c, ok := covers[res.Points[i].ID]; ok {
			res.Points[i].CoverID = ptr(c)
		}
		in, ok := idx[res.Points[i].ID]
		res.Points[i].LastAt, res.Points[i].VIP = res.Points[i].At, ok && in.VIP
		if ok {
			res.Points[i].LastAt = in.LastAt
		}
	}
	if res.CTVs, err = s.houses.SiteCounts(ctx, since); err != nil {
		return nil, err
	}
	for i := range res.CTVs {
		res.CTVs[i].OnMap = byCTV[res.CTVs[i].ID]
	}
	if res.CTVPins, err = s.ctvPins(ctx, st.DupDays); err != nil {
		return nil, err
	}
	res.Customers = []repository.Customer{}
	if s.customers != nil {
		if res.Customers, err = s.customers.List(ctx); err != nil {
			return nil, err
		}
	}
	return res, nil
}
