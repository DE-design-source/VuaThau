package service

import (
	"context"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
)

// MapNoPos: công trình chưa có vị trí (chỉ hiện trong danh sách, không có ghim): lat, lng là null.
type MapNoPos struct {
	repository.MapPoint
	Lat *float64 `json:"lat"`
	Lng *float64 `json:"lng"`
}

// MapData: bản đồ công trình toàn quốc + bảng số công trình mỗi CTV đã chụp + theo 34 tỉnh, thành.
type MapData struct {
	Points []repository.MapPoint `json:"points"`
	// NoPos: xem theo 1 CTV / 1 nhà thầu thì kèm cả công trình chưa có toạ độ, cho đủ số công trình của họ (góp ý 01/12/2026)
	NoPos []MapNoPos `json:"no_pos"`
	// ContractorName: tên nhà thầu đang lọc
	ContractorName string                `json:"contractor_name"`
	CTVs           []repository.CTVSites `json:"ctvs"`
	CTVPins        []CTVPin              `json:"ctv_pins"`  // lớp Cộng tác viên: mọi CTV, vị trí, loại, trạng thái
	Customers      []repository.Customer `json:"customers"` // lớp Khách hàng (pipeline Kinh doanh Dezon Pro)
	Provinces      []ProvinceSites       `json:"provinces"` // đủ 34 tỉnh (kể cả chưa có công trình), theo bộ lọc CTV / ngày
	DupDays        int                   `json:"dup_days"`
	Filter         OverviewQuery         `json:"filter"`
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
	// Màu theo lần chụp gần nhất của công trình; VIP: chụp công trình đầu tiên. Cũng dùng để gộp thẻ cùng công trình.
	idx, _, err := s.sites(ctx)
	if err != nil {
		return nil, err
	}
	res.Points, res.NoPos = []repository.MapPoint{}, []MapNoPos{}
	// nhà thầu: cùng cách đếm với trang Nhà thầu (hồ sơ bị từ chối đã bỏ ở mapVisible)
	inContractor := func(p repository.MapPoint) bool { return q.ContractorKey == "" || p.ContractorKey == q.ContractorKey }
	// khoá như trang Nhà thầu: nhóm ảnh CTV đã gộp (theo tên / admin gộp) mang khoá nhà thầu nhận nó
	alias := map[string]string{}
	if s.ntAlias != nil {
		alias = s.ntAlias(ctx)
	}
	ntKeyOf := func(raw string) string {
		k := contractorKey(raw)
		if t, ok := alias[k]; ok {
			return t
		}
		return k
	}
	inCTV := func(p repository.MapPoint) bool { return q.CTV <= 0 || p.CTVID == q.CTV }
	inProv := func(p repository.MapPoint) bool { return q.Province == "" || p.Province == q.Province }
	sites := make([]sitePos, 0, len(all))
	pool := make([]repository.MapPoint, 0, len(all))
	for _, p := range all {
		if !mapVisible(p, q.Status) {
			continue
		}
		sites = append(sites, sitePos{p.Lat, p.Lng})
		p.ContractorKey = ntKeyOf(p.ContractorKey)
		if inContractor(p) {
			pool = append(pool, p)
		}
	}
	// Mỗi công trình 1 thẻ (góp ý #56): số trong ô Tỉnh / ô CTV đếm công trình (nhóm), khớp số thẻ.
	group := siteGroups(pool, idx)
	type count struct{ total, recent map[int]bool }
	byProv, byCTV := map[string]count{}, map[int64]map[int]bool{}
	for i, p := range pool {
		g := group[i]
		if inCTV(p) {
			c, ok := byProv[p.Province]
			if !ok {
				c = count{map[int]bool{}, map[int]bool{}}
				byProv[p.Province] = c
			}
			c.total[g] = true
			if p.Status != model.StatusRejected && !p.At.Before(since) {
				c.recent[g] = true
			}
		}
		if inProv(p) {
			if byCTV[p.CTVID] == nil {
				byCTV[p.CTVID] = map[int]bool{}
			}
			byCTV[p.CTVID][g] = true
		}
	}
	res.Points = oneCardPerGroup(pool, group, func(i int) bool { return inCTV(pool[i]) && inProv(pool[i]) })
	if q.CTV > 0 || q.ContractorKey != "" {
		f.CTVID = q.CTV
		rest, err := s.houses.MapNoPos(ctx, f)
		if err != nil {
			return nil, err
		}
		// chưa có toạ độ: không đủ để biết cùng công trình, mỗi hồ sơ 1 thẻ
		for _, p := range rest {
			p.ContractorKey = ntKeyOf(p.ContractorKey)
			if mapVisible(p, q.Status) && inContractor(p) && inProv(p) {
				res.NoPos = append(res.NoPos, MapNoPos{MapPoint: p})
			}
		}
	}
	var dz map[string]int
	if q.CTV <= 0 && q.ContractorKey == "" && q.Status == "" && q.From == "" && q.To == "" { // đang lọc hồ sơ thì bản đồ không hiện Dezon
		if dz, err = s.dezonByProvince(ctx, sites); err != nil {
			return nil, err
		}
	}
	for _, p := range province.All() {
		c := byProv[p.Code]
		res.Provinces = append(res.Provinces, ProvinceSites{Code: p.Code, Name: p.Name, Merged: p.Merged, Total: len(c.total), Recent: len(c.recent), Dezon: dz[p.Code]})
	}
	list := make([]*repository.MapPoint, 0, len(res.Points)+len(res.NoPos))
	for i := range res.Points {
		list = append(list, &res.Points[i])
	}
	for i := range res.NoPos {
		list = append(list, &res.NoPos[i].MapPoint)
	}
	ids := make([]int64, len(list))
	for i, p := range list {
		ids[i] = p.ID
	}
	covers, err := s.siteCovers(ctx, idx, ids)
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		if c, ok := covers[p.ID]; ok {
			p.CoverID = ptr(c)
		}
		in, ok := idx[p.ID]
		p.VIP = ok && in.VIP
		if p.LastAt.Before(p.At) {
			p.LastAt = p.At
		}
		if ok && in.LastAt.After(p.LastAt) {
			p.LastAt = in.LastAt // lần chụp gần nhất ở công trình (kể cả hồ sơ ngoài bộ lọc)
		}
		if p.FoundAt.IsZero() || p.FoundAt.After(p.At) {
			p.FoundAt = p.At // thẻ chưa có toạ độ (no_pos): không gộp
		}
		if ok && in.FirstAt.Before(p.FoundAt) {
			p.FoundAt = in.FirstAt // lần đầu thấy công trình (kể cả hồ sơ ngoài bộ lọc), cùng cách tính với LastAt
		}
		if q.ContractorKey != "" && res.ContractorName == "" {
			res.ContractorName = p.Contractor
		}
		if p.Status == model.StatusRejected {
			p.ContractorKey = "" // hồ sơ bị từ chối không có trong trang Nhà thầu
		}
	}
	if res.CTVs, err = s.houses.SiteCounts(ctx, since); err != nil {
		return nil, err
	}
	for i := range res.CTVs {
		res.CTVs[i].OnMap = len(byCTV[res.CTVs[i].ID])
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
