package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"vuathau/backend/internal/integration/geo"
	"vuathau/backend/internal/pkg/imaging"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/storage"
)

// Bản đồ công khai (góp ý 20/11/2026): người chưa đăng nhập xem menu Bản đồ và Xem quy hoạch.
// Dữ liệu như bản đồ sale (công trình sale được xem, ảnh đại diện đã che SĐT) nhưng KHÔNG tên CTV, không ô lọc CTV.
// Ảnh đại diện đi qua link có chữ ký (/api/v1/public/photos/{id}?s=): chỉ ảnh đại diện máy chủ đã phát mới mở được,
// không dò được ảnh khác theo số.

const publicMapTTL = 2 * time.Minute // người ngoài xem nhiều: tính lại tối đa 2 phút 1 lần mỗi tỉnh

// publicMapCache: bản đồ công khai theo tỉnh. Khoá chỉ là mã tỉnh có thật hoặc "" (cả nước): tối đa 35 khoá
// (trước đây lấy nguyên chuỗi ?province= gõ vào làm khoá, mỗi chuỗi rác tính lại cả nước và cất thêm 1 bản vào RAM).
// Nhiều người cùng hỏi 1 tỉnh lúc bộ đệm hết hạn: chỉ 1 lượt tính, các lượt khác chờ lấy chung kết quả.
type publicMapCache struct {
	mu   sync.Mutex
	data map[string]publicMapEntry
	busy map[string]*publicMapCall // lượt tính đang chạy theo khoá
}

type publicMapEntry struct {
	at time.Time
	d  *SaleMapData
}

type publicMapCall struct {
	done chan struct{}
	d    *SaleMapData
	err  error
}

// publicMapKey: mã tỉnh có thật, không thì "" (cả nước, như SaleMap tự đổi).
func publicMapKey(prov string) string {
	if province.ByCode(prov) == nil {
		return ""
	}
	return prov
}

// get: bản đồ của tỉnh prov từ bộ đệm (còn hạn), không thì tính bằng compute (cùng khoá: chỉ 1 lượt tính cùng lúc).
func (c *publicMapCache) get(ctx context.Context, prov string, now func() time.Time, compute func(context.Context, string) (*SaleMapData, error)) (*SaleMapData, error) {
	key := publicMapKey(prov)
	c.mu.Lock()
	if e, ok := c.data[key]; ok && now().Sub(e.at) < publicMapTTL {
		c.mu.Unlock()
		return e.d, nil
	}
	if call := c.busy[key]; call != nil {
		c.mu.Unlock()
		select {
		case <-call.done:
			return call.d, call.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if c.busy == nil {
		c.busy = map[string]*publicMapCall{}
	}
	call := &publicMapCall{done: make(chan struct{})}
	c.busy[key] = call
	c.mu.Unlock()

	call.err = errors.New("bản đồ công khai: lượt tính bị dừng giữa chừng") // compute panic: người chờ nhận lỗi, không treo
	defer func() {
		c.mu.Lock()
		if call.err == nil {
			if c.data == nil {
				c.data = map[string]publicMapEntry{}
			}
			c.data[key] = publicMapEntry{at: now(), d: call.d}
		}
		delete(c.busy, key)
		c.mu.Unlock()
		close(call.done)
	}()
	// người hỏi đầu tiên đóng trang: vẫn tính cho xong để người đang chờ có kết quả
	call.d, call.err = compute(context.WithoutCancel(ctx), key)
	return call.d, call.err
}

func (s *houseService) publicSig(pid int64) string {
	m := hmac.New(sha256.New, s.mediaKey)
	fmt.Fprintf(m, "public-photo.%d", pid)
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// PublicMap: bản đồ cho người chưa đăng nhập.
func (s *houseService) PublicMap(ctx context.Context, prov string) (*SaleMapData, error) {
	return s.pub.get(ctx, prov, s.now, s.publicMap)
}

// publicMap: tính bản đồ công khai của tỉnh prov (đã chuẩn hoá: mã tỉnh có thật hoặc "").
func (s *houseService) publicMap(ctx context.Context, prov string) (*SaleMapData, error) {
	d, err := s.SaleMap(ctx, prov, 0, false)
	if err != nil {
		return nil, err
	}
	d.CTVs, d.CTV = []repository.SaleCTV{}, 0
	for i := range d.Provinces {
		d.Provinces[i].Dezon = 0 // bản đồ công khai không có lớp Dezon
	}
	for i := range d.Points {
		p := &d.Points[i]
		p.CTVName = ""
		p.ContractorKey, p.Verified = "", false // khoá nhà thầu là SĐT; trạng thái duyệt là việc nội bộ
		if p.CoverID != nil {
			p.CoverURL = fmt.Sprintf("/api/v1/public/photos/%d?s=%s", *p.CoverID, s.publicSig(*p.CoverID))
			p.CoverID = nil
		}
	}
	return d, nil
}

// PublicPhoto: ảnh đại diện cỡ thẻ (size=thumb: ảnh nhỏ 480px) cho bản đồ công khai; ảnh có SĐT trả bản đã che.
func (s *houseService) PublicPhoto(ctx context.Context, pid int64, sig, size string) ([]byte, error) {
	if size != storage.SizeThumb {
		size = storage.SizeCard
	}
	if !hmac.Equal([]byte(sig), []byte(s.publicSig(pid))) {
		return nil, fail(ErrNotFound, "Không tìm thấy ảnh.")
	}
	p, err := s.photos.Get(ctx, pid)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, fail(ErrNotFound, "Không tìm thấy ảnh.")
	}
	if err != nil {
		return nil, err
	}
	if ok, err := s.houses.SaleCanSeeHouse(ctx, p.HouseID, false); err != nil || !ok {
		return nil, fail(ErrNotFound, "Không tìm thấy ảnh.")
	}
	// luôn đi qua che SĐT (chưa quét thì quét ngay); lỗi quét: không trả ảnh gốc
	mb, err := s.maskedPhoto(ctx, p, size)
	if err != nil {
		return nil, fail(ErrNotFound, "Không tìm thấy ảnh.")
	}
	b := mb
	if b == nil {
		if b, err = s.files.ReadSized(p.SHA256, size); err != nil {
			return nil, fail(ErrNotFound, "Không tìm thấy file ảnh.")
		}
	}
	if p.Rotate != 0 {
		if r, err := imaging.RotateJPEG(b, p.Rotate); err == nil {
			return r, nil
		}
	}
	return b, nil
}

// PublicSearchPlace: tìm địa điểm cho người chưa đăng nhập: chỉ địa điểm, không tìm trong công trình của hệ thống.
func (s *houseService) PublicSearchPlace(ctx context.Context, q string) (*PlaceSearch, error) {
	res := &PlaceSearch{Sites: []repository.SiteHit{}, Places: []geo.Place{}}
	if len([]rune(strings.TrimSpace(q))) < 3 || s.geo == nil {
		return res, nil
	}
	if p, handled, err := s.pointPlace(ctx, q, false); handled { // toạ độ / link Google Maps đủ (link rút gọn: cần đăng nhập)
		if err != nil {
			return nil, err
		}
		res.Places = []geo.Place{*p}
		return res, nil
	}
	ps, err := s.geo.Search(ctx, q)
	if err != nil {
		return nil, fail(ErrUnavailable, "Chưa tìm được địa điểm, thử lại sau ít giây.")
	}
	res.Places = ps
	return res, nil
}

// PublicPhotoRef: 1 ảnh công trình trên trang công khai (link có chữ ký, ảnh đã che SĐT).
type PublicPhotoRef struct {
	URL  string `json:"url"`
	Time string `json:"time"`
}

// PublicProject: chi tiết 1 công trình cho người chưa đăng nhập (góp ý 23/11/2026: bản free bấm vào xem được
// chi tiết từng công trình). Như dự án của sale nhưng không SĐT nhà thầu, không CTV, không tiền.
type PublicProject struct {
	ID           int64            `json:"id"`
	Address      string           `json:"address"`
	ProvinceName string           `json:"province_name"`
	Stage        string           `json:"stage"`
	Floors       *int             `json:"floors"`
	Contractor   string           `json:"contractor"`
	At           time.Time        `json:"at"`
	Lat          *float64         `json:"lat"`
	Lng          *float64         `json:"lng"`
	Photos       []PublicPhotoRef `json:"photos"`
}

// PublicProject: chỉ công trình hiện trên bản đồ công khai (như sale được xem).
func (s *houseService) PublicProject(ctx context.Context, id int64) (*PublicProject, error) {
	p, err := s.SaleProject(ctx, id, false)
	if err != nil {
		return nil, err
	}
	out := &PublicProject{ID: p.ID, Address: p.Address, ProvinceName: p.ProvinceName, Stage: p.Stage, Floors: p.Floors,
		Contractor: p.ContractorName, At: p.At, Lat: p.Lat, Lng: p.Lng, Photos: []PublicPhotoRef{}}
	for _, ph := range p.PhotoList {
		out.Photos = append(out.Photos, PublicPhotoRef{URL: fmt.Sprintf("/api/v1/public/photos/%d?s=%s", ph.ID, s.publicSig(ph.ID)), Time: ph.Time})
	}
	return out, nil
}

// NTSite: 1 công trình CTV đã chụp có bảng hiệu ghi SĐT của nhà thầu (app nhà thầu: "Công trình Vua Thầu ghi nhận").
// Chỉ thông tin công trình như bản đồ công khai: không CTV, không tiền; ảnh qua link công khai đã che SĐT.
type NTSite struct {
	ID           int64     `json:"id"`
	Address      string    `json:"address"`
	ProvinceName string    `json:"province_name"`
	Stage        string    `json:"stage"`
	Contractor   string    `json:"contractor"`
	At           time.Time `json:"at"`
	Photos       int       `json:"photos"`
	CoverURL     string    `json:"cover_url,omitempty"`
	Lat          *float64  `json:"lat"`
	Lng          *float64  `json:"lng"`
}

// ContractorSites: công trình (đã gửi duyệt, không bị từ chối) có SĐT nhà thầu trùng phone (0xxx hay 84xxx đều khớp).
func (s *houseService) ContractorSites(ctx context.Context, phone string) ([]NTSite, error) {
	p := normPhone(phone)
	out := []NTSite{}
	if !ValidPhone(p) {
		return out, nil
	}
	keys := []string{nonDigit.ReplaceAllString(p, "")}
	if strings.HasPrefix(keys[0], "0") {
		keys = append(keys, "84"+keys[0][1:])
	}
	seen := map[int64]bool{}
	for _, k := range keys {
		rows, _, err := s.houses.SaleProjects(ctx, repository.SaleFilter{Contractor: k}, 200, 0)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			site := NTSite{ID: r.ID, Address: r.Address, ProvinceName: provinceName(r.Province), Stage: r.Stage, Contractor: r.ContractorName,
				At: r.At, Photos: r.Photos, Lat: r.Lat, Lng: r.Lng}
			if r.CoverID != nil {
				site.CoverURL = fmt.Sprintf("/api/v1/public/photos/%d?s=%s", *r.CoverID, s.publicSig(*r.CoverID))
			}
			out = append(out, site)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out, nil
}

// PublicPhotoURL: link công khai (có chữ ký, đã che SĐT) của 1 ảnh hồ sơ CTV.
func (s *houseService) PublicPhotoURL(pid int64) string {
	return fmt.Sprintf("/api/v1/public/photos/%d?s=%s", pid, s.publicSig(pid))
}
