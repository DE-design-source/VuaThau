package service

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
)

// Trang sale: bản đồ, dự án, nhà thầu. Chỉ thông tin công trình, không có CTV, không có tiền.

const salePageSize = 30

// saleNearPageSize: quét quanh tôi hiện 1 lần tới 100 công trình gần nhất (ghim trên bản đồ)
const saleNearPageSize = 100

// SaleMapData: công trình trên bản đồ + số công trình đủ 34 tỉnh.
type SaleMapData struct {
	Points    []repository.SalePoint `json:"points"`
	Provinces []ProvinceSites        `json:"provinces"`
	Province  string                 `json:"province"`
	CTV       int64                  `json:"ctv"`
	CTVs      []repository.SaleCTV   `json:"ctvs"`       // ô lọc CTV: chỉ tên + số công trình
	StaleDays int                    `json:"stale_days"` // lần chụp gần nhất quá bấy nhiêu ngày: cần cập nhật công trình
	// Lớp Cộng tác viên, Khách hàng: chỉ sale (SaleMapLayers); thẩm định viên, bản đồ công khai: không có
	CTVPins   []CTVPin              `json:"ctv_pins,omitempty"`
	Customers []repository.Customer `json:"customers,omitempty"`
}

func (s *houseService) SaleMapLayers(ctx context.Context, u *model.User, d *SaleMapData) error {
	if !isSale(u) {
		return nil
	}
	var err error
	if d.CTVPins, err = s.ctvPins(ctx, 0); err != nil {
		return err
	}
	d.Customers = []repository.Customer{}
	if s.customers != nil {
		d.Customers, err = s.customers.List(ctx)
	}
	return err
}

type SaleProjectList struct {
	Rows  []repository.SaleProject `json:"rows"`
	Found int                      `json:"found"`
	Page  int                      `json:"page"`
	Pages int                      `json:"pages"`
	// Pending: tài khoản sale tìm đúng mã 1 hồ sơ chưa duyệt (chờ duyệt / trả lại): báo mã đó chưa duyệt thay vì "không có" (24/12/2026)
	Pending int64 `json:"pending,omitempty"`
}

// SalePhoto: ảnh công trình, chỉ giờ chụp và vị trí.
type SalePhoto struct {
	ID   int64    `json:"id"`
	Time string   `json:"time"`
	Lat  *float64 `json:"lat"`
	Lng  *float64 `json:"lng"`
}

type SaleProjectDetail struct {
	*repository.SaleProject
	PhotoList []SalePhoto `json:"photo_list"`
	// AppraiserPhotos: ảnh thẩm định viên chụp tại công trình (hồ sơ thẩm định gắn vào công trình này)
	AppraiserPhotos []SalePhoto `json:"appraiser_photos"`
}

func provinceName(code string) string {
	if p := province.ByCode(code); p != nil {
		return p.Name
	}
	return ""
}

// sameSiteM: công trình Dezon cách hồ sơ CTV dưới chừng này là đã có CTV chụp, bản đồ không hiện riêng
// (web: SAME_SITE_M trong Explorer.jsx, 2 chỗ phải bằng nhau).
const sameSiteM = 60

type sitePos struct{ lat, lng float64 }

// dezonByProvince: số công trình dezon.vn hiện thêm trên bản đồ mỗi tỉnh (bỏ công trình đã có CTV chụp).
func (s *houseService) dezonByProvince(ctx context.Context, sites []sitePos) (map[string]int, error) {
	out := map[string]int{}
	if s.dezon == nil {
		return out, nil
	}
	ps, err := s.dezon.Points(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		if p.Lat == nil || p.Lng == nil || slices.ContainsFunc(sites, func(t sitePos) bool {
			return math.Abs(t.lat-*p.Lat) < 0.001 && distM(*p.Lat, *p.Lng, t.lat, t.lng) < sameSiteM
		}) {
			continue
		}
		out[p.Province]++
	}
	return out, nil
}

func (s *houseService) SaleMap(ctx context.Context, prov string, ctv int64, approved bool) (*SaleMapData, error) {
	if province.ByCode(prov) == nil {
		prov = ""
	}
	res := &SaleMapData{Province: prov, CTV: max(ctv, 0), Points: []repository.SalePoint{}, CTVs: []repository.SaleCTV{}}
	// Số trong ô Tỉnh và ô CTV đếm từ chính các điểm trên bản đồ (xem Map)
	all, err := s.houses.SalePoints(ctx, repository.SaleFilter{Approved: approved})
	if err != nil {
		return nil, err
	}
	// bỏ ghim ngoài Việt Nam / tra địa chỉ ra sai tỉnh (map_vn.go): không hiện, không đếm
	all = slices.DeleteFunc(all, func(p repository.SalePoint) bool { return !onVNMap(p.Lat, p.Lng, p.Approx, p.Address) })
	idx, days, err := s.sites(ctx)
	if err != nil {
		return nil, err
	}
	res.StaleDays = days
	// Mỗi công trình 1 thẻ, số trong ô đếm công trình (nhóm) như bản đồ admin, khớp số thẻ
	pool := make([]repository.MapPoint, len(all))
	for i, p := range all {
		pool[i] = repository.MapPoint{ID: p.ID, Lat: p.Lat, Lng: p.Lng, Approx: p.Approx, CTVID: p.CTVID, Address: p.Address, Province: p.Province, At: p.At}
	}
	group := siteGroups(pool, idx)
	inCTV := func(i int) bool { return res.CTV == 0 || all[i].CTVID == res.CTV }
	inProv := func(i int) bool { return prov == "" || all[i].Province == prov }
	byProv, byCTV := map[string]map[int]bool{}, map[int64]map[int]bool{}
	names := map[int64]string{}
	sites := make([]sitePos, len(all))
	for i, p := range all {
		sites[i] = sitePos{p.Lat, p.Lng}
		if inCTV(i) {
			if byProv[p.Province] == nil {
				byProv[p.Province] = map[int]bool{}
			}
			byProv[p.Province][group[i]] = true
		}
		if inProv(i) || p.CTVID == res.CTV { // CTV đang chọn luôn có trong ô, kể cả 0 công trình ở tỉnh này
			if byCTV[p.CTVID] == nil {
				byCTV[p.CTVID], names[p.CTVID] = map[int]bool{}, p.CTVName
			}
			if inProv(i) {
				byCTV[p.CTVID][group[i]] = true
			}
		}
	}
	at := make(map[int64]int, len(all))
	for i, p := range all {
		at[p.ID] = i
	}
	for _, c := range oneCardPerGroup(pool, group, func(i int) bool { return inCTV(i) && inProv(i) }) {
		p := all[at[c.ID]]
		p.FoundAt = c.FoundAt
		p.ContractorKey = contractorKey(p.ContractorKey)
		res.Points = append(res.Points, p)
	}
	var dz map[string]int
	if res.CTV == 0 { // lọc theo CTV thì bản đồ không hiện Dezon
		if dz, err = s.dezonByProvince(ctx, sites); err != nil {
			return nil, err
		}
	}
	for _, p := range province.All() {
		res.Provinces = append(res.Provinces, ProvinceSites{Code: p.Code, Name: p.Name, Merged: p.Merged, Total: len(byProv[p.Code]), Dezon: dz[p.Code]})
	}
	for id, gs := range byCTV {
		res.CTVs = append(res.CTVs, repository.SaleCTV{ID: id, Name: names[id], Total: len(gs)})
	}
	slices.SortFunc(res.CTVs, func(a, b repository.SaleCTV) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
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
		res.Points[i].LastAt = res.Points[i].At
		if in, ok := idx[res.Points[i].ID]; ok {
			res.Points[i].LastAt = in.LastAt
			if in.FirstAt.Before(res.Points[i].FoundAt) {
				res.Points[i].FoundAt = in.FirstAt
			}
		}
	}
	return res, nil
}

func (s *houseService) SaleProjects(ctx context.Context, f repository.SaleFilter, page int) (*SaleProjectList, error) {
	if province.ByCode(f.Province) == nil {
		f.Province = ""
	}
	page = max(page, 1)
	size := salePageSize
	if f.Near != nil {
		size = saleNearPageSize
	}
	rows, total, err := s.houses.SaleProjects(ctx, f, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].ProvinceName = provinceName(rows[i].Province)
		if n := f.Near; n != nil && rows[i].Lat != nil && rows[i].Lng != nil {
			rows[i].Dist = ptr(int(math.Round(haversineKm(n.Lat, n.Lng, *rows[i].Lat, *rows[i].Lng) * 1000)))
		}
	}
	res := &SaleProjectList{Rows: rows, Found: total, Page: page, Pages: max(1, (total+size-1)/size)}
	if id, ok := repository.HouseIDQuery(f.Q); ok && f.Approved && total == 0 {
		if h, err := s.houses.Get(ctx, id); err == nil && (h.Status == model.StatusPending || h.Status == model.StatusReturned) {
			res.Pending = id
		}
	}
	return res, nil
}

// AppraiserProjects: dự án cho CTV có quyền thẩm định (mục Thẩm định trên app). SĐT nhà thầu hiện như thẩm định viên
// (góp ý 18/12/2026; chỉ phiên đăng nhập ô Thẩm định viên mới tới đây, xem middleware.AppRoleHeader); Appraised: mình đã lưu phiếu. Vai trò khác: không đổi gì.
func (s *houseService) AppraiserProjects(ctx context.Context, u *model.User, rows []repository.SaleProject) error {
	if u == nil || u.Role != model.RoleCTV || len(rows) == 0 {
		return nil
	}
	ids := make([]int64, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	mine, err := s.houses.AppraisedBy(ctx, u.ID, ids)
	if err != nil {
		return err
	}
	for i := range rows {
		rows[i].Appraised = mine[rows[i].ID]
	}
	return nil
}

func (s *houseService) SaleProject(ctx context.Context, id int64, approved bool) (*SaleProjectDetail, error) {
	p, err := s.houses.SaleProject(ctx, id, approved)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fail(ErrNotFound, "Không tìm thấy dự án.")
	}
	if err != nil {
		return nil, err
	}
	p.ProvinceName = provinceName(p.Province)
	ps, err := s.photos.ListByHouse(ctx, id)
	if err != nil {
		return nil, err
	}
	sortPhotos(ps, s.photoOrder(ctx))
	d := &SaleProjectDetail{SaleProject: p, PhotoList: []SalePhoto{}}
	for _, ph := range ps {
		t := ph.ExifTime
		if t == "" {
			t = ph.AITime
		}
		d.PhotoList = append(d.PhotoList, SalePhoto{ID: ph.ID, Time: t, Lat: ph.Lat, Lng: ph.Lng})
	}
	if d.AppraiserPhotos, err = s.appraiserPhotos(ctx, id); err != nil {
		return nil, err
	}
	return d, nil
}

func (s *houseService) Contractors(ctx context.Context, q string, approved bool) ([]repository.Contractor, error) {
	cs, err := s.houses.Contractors(ctx, q, approved)
	if err != nil {
		return nil, err
	}
	for i := range cs {
		names := []string{}
		for _, code := range cs[i].Provinces {
			if n := provinceName(code); n != "" {
				names = append(names, n)
			}
		}
		cs[i].Provinces = names
	}
	return cs, nil
}
