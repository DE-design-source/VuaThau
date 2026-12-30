package service

import (
	"context"
	"log"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"vuathau/backend/internal/integration/lark"
	"vuathau/backend/internal/pkg/safe"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
)

// Nhà thầu (góp ý 23/11/2026, trang admin /contractors): 2 nguồn gộp lại, khớp theo SĐT
//   - đăng ký qua Lark Base "Form Đăng ký nhà thầu - Vua Thầu" (đồng bộ mỗi 15 phút vào bảng contractors);
//   - trích từ ảnh CTV chụp công trình (tên / SĐT nhà thầu trên bảng hiệu, houses.contractor_*).
// Thêm nhà thầu: nút "Thêm nhà thầu" mở form Lark, dòng mới tự về sau lượt đồng bộ kế tiếp.

// ContractorRow: 1 dòng trang Nhà thầu.
type ContractorRow struct {
	Key        string   `json:"key"` // SĐT (chỉ số) / "ten:<tên>" (ảnh CTV không có SĐT) / "nt:<id>" (đăng ký không có SĐT)
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`    // Công ty / Tổ đội / Cá nhân (đăng ký); trống: chưa rõ
	Contact    string   `json:"contact"` // người đại diện / liên hệ (form đăng ký): ô tìm trang Nhà thầu tìm cả tên này
	Role       string   `json:"role"`
	Phone      string   `json:"phone"`
	Areas      string   `json:"areas"`
	Exp        string   `json:"exp"`
	ValueRange string   `json:"value_range"`
	Total      int      `json:"total"`  // số công trình CTV đã chụp
	Rating     int      `json:"rating"` // độ phối hợp (cột Độ nhiệt tình trên form), 1..4 sao; 0: chưa chấm
	Status     string   `json:"status"`
	Registered bool     `json:"registered"`       // có đăng ký qua form
	FromApp    bool     `json:"from_app"`         // tự đăng ký trong app (admin xác minh trên web)
	Photo      bool     `json:"photo"`            // có công trình từ ảnh CTV
	NoName     bool     `json:"no_name"`          // chưa điền Tên công ty / Cá nhân (tên trống / chỉ là SĐT)
	Stages     []string `json:"stages,omitempty"` // giai đoạn các công trình CTV chụp (bộ lọc công trình, góp ý 16/12/2026)
	Kinds      []string `json:"kinds,omitempty"`  // loại công trình (mã houses.kind)
	// Merged: nhóm ảnh CTV khác SĐT đã gộp vào dòng này (tự khớp theo tên hoặc admin bấm Gộp)
	Merged  []MergedFrom `json:"merged,omitempty"`
	Joined  time.Time    `json:"joined"`
	Updated time.Time    `json:"updated"`
	// Account: tài khoản app nhà thầu cùng SĐT (nil: chưa có); Activity: trạng thái hoạt động (NTActive...),
	// LastActive: lần mở app hoặc ghi nhật ký gần nhất
	Account    *repository.NTContractor `json:"account,omitempty"`
	Activity   string                   `json:"activity,omitempty"`
	LastActive *time.Time               `json:"last_active,omitempty"`
}

// MergedFrom: 1 nhóm ảnh CTV được gộp vào nhà thầu khác.
type MergedFrom struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Total int    `json:"total"`
	By    string `json:"by"` // "ten": tự khớp theo tên; "tay": admin gộp
}

// ContractorDetail: trang chi tiết 1 nhà thầu.
type ContractorDetail struct {
	ContractorRow
	Profile  *repository.RegContractor `json:"profile"` // nil: chỉ có từ ảnh CTV
	Projects []repository.SaleProject  `json:"projects"`
	// có tài khoản app: dự án nhà thầu tự đăng và nhật ký thi công (mới trước)
	AppProjects []repository.NTProject `json:"app_projects"`
	Logs        []NTAccountLog         `json:"logs"`
}

const (
	// Nhãn trạng thái (slide 29/12/2026): Đã thẩm định khi có ít nhất 1 công trình đã được thẩm định viên chấm
	// (nằm trong danh sách Thẩm định); tích Xác minh trên form Lark chỉ để cấp tài khoản app, không còn ra nhãn.
	NTVerified   = "Đã thẩm định"
	NTUnverified = "Chưa thẩm định"
	NTFromPhoto  = "Từ ảnh CTV"
)

type ContractorService struct {
	syncMu sync.Mutex // 1 lượt đồng bộ Lark một lúc (vòng 15 phút và nút Đồng bộ của admin)
	repo   repository.ContractorRepository
	houses repository.HouseRepository
	lark   LarkCTVSource // nil: không đồng bộ form
	// accounts: tạo / mở lại tài khoản app cho nhà thầu đã xác minh (NTService.EnsureFromLark); nil: không tạo
	accounts func(ctx context.Context, c *repository.RegContractor) (bool, error)
	// revoke: SĐT không còn dòng nào được tích xác minh -> khoá tài khoản (NTService.RevokeFromLark); nil: không khoá
	revoke func(ctx context.Context, phone string) (bool, error)
	users  repository.AuthRepository // nhà thầu tự đăng ký trong app: kiểm SĐT đã có tài khoản (nil: không kiểm)
	// aliases: bản nhớ 1 phút của Aliases (bản đồ admin gọi mỗi lần tải); Merge / Unmerge xoá
	aliasMu sync.Mutex
	alias   map[string]string
	aliasAt time.Time
	// appraised: bản nhớ 1 phút của AppraisedKeys (nhãn Đã thẩm định)
	appraised appraisedCache
	// apps / appData: tài khoản app nhà thầu (WithApps); nil: không gộp
	apps    func(ctx context.Context) ([]repository.NTContractor, error)
	appData func(ctx context.Context, uid int64) ([]repository.NTProject, []NTAccountLog, error)
	now     func() time.Time
}

// WithAccounts: mỗi lượt đồng bộ form, nhà thầu đã tích "Xác minh tham gia" tự có tài khoản app;
// bỏ tích thì tài khoản (gắn với form) bị khoá, tích lại thì mở.
func (s *ContractorService) WithAccounts(ensure func(ctx context.Context, c *repository.RegContractor) (bool, error),
	revoke func(ctx context.Context, phone string) (bool, error)) *ContractorService {
	s.accounts, s.revoke = ensure, revoke
	return s
}

// Pending: SĐT đã đăng ký form nhà thầu nhưng chưa dòng nào được xác minh (màn đăng nhập báo "đang xác minh").
func (s *ContractorService) Pending(ctx context.Context, phone string) bool {
	k := ntKey(phone)
	if len(k) < 9 {
		return false
	}
	regs, err := s.repo.List(ctx)
	if err != nil {
		return false
	}
	found := false
	for _, c := range regs {
		if ntKey(c.Phone) != k {
			continue
		}
		if c.Verified {
			return false
		}
		found = true
	}
	return found
}

func NewContractorService(repo repository.ContractorRepository, houses repository.HouseRepository, src LarkCTVSource) *ContractorService {
	return &ContractorService{repo: repo, houses: houses, lark: src, now: time.Now}
}

var nonDigit = regexp.MustCompile(`\D`)

// ntKey: SĐT chuẩn hoá (84xxx -> 0xxx) để khớp đăng ký với ảnh CTV.
func ntKey(phone string) string {
	d := nonDigit.ReplaceAllString(phone, "")
	if strings.HasPrefix(d, "84") && len(d) == 11 {
		d = "0" + d[2:]
	}
	return d
}

// contractorKey: khoá SQL của nhóm nhà thầu từ ảnh CTV (SĐT chỉ số / "ten:<tên>") -> khoá trang Nhà thầu (ContractorRow.Key).
func contractorKey(raw string) string {
	if raw == "" || strings.HasPrefix(raw, "ten:") {
		return raw
	}
	return ntKey(raw)
}

// SyncLark: 1 lượt đọc form đăng ký nhà thầu. Trả số dòng đã lưu.
func (s *ContractorService) SyncLark(ctx context.Context) (int, error) {
	if s.lark == nil {
		return 0, nil
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	recs, err := s.lark.Records(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	byPhone := map[string]*repository.RegContractor{}
	sawCol, anyVerified := false, false // cột "Xác minh tham gia" có đọc được không
	for _, r := range recs {
		f := r.Fields
		name := truncate(lark.Text(col(f, "ten cong ty")), 200)
		phone := normPhone(lark.Text(col(f, "so dien thoai")))
		if name == "" && phone == "" {
			continue
		}
		fields := []string{}
		if xs, ok := f["Lĩnh vực thi công"].([]any); ok {
			for _, x := range xs {
				if t := lark.Text(x); t != "" {
					fields = append(fields, t)
				}
			}
		}
		if other := lark.Text(f["Lĩnh vực thi công-Khác-Văn bản"]); other != "" {
			fields = append(fields, other)
		}
		vr := col(f, "xac minh")
		if _, ok := f["Xác minh tham gia"]; ok || vr != nil {
			sawCol = true
		}
		// ô "Xác minh tham gia": tích, hoặc chọn giá trị khác "chưa / không"
		t := strings.ToLower(lark.Text(vr))
		verified := lark.Checked(vr) || (t != "" && !strings.Contains(t, "chưa") && !strings.Contains(t, "không"))
		joined := time.Now()
		if ms, ok := col(f, "submitted on").(float64); ok && ms > 0 {
			joined = time.UnixMilli(int64(ms))
		}
		c := &repository.RegContractor{
			LarkRecord: r.ID, Name: name, Phone: phone,
			Kind:       truncate(lark.Text(col(f, "loai hinh")), 60),
			Role:       truncate(lark.Text(col(f, "vai tro")), 60),
			Contact:    truncate(lark.Text(col(f, "nguoi lien he")), 100),
			Email:      truncate(lark.Text(f["Email"]), 120),
			Areas:      truncate(lark.Text(col(f, "nhan thi cong")), 200),
			Exp:        truncate(lark.Text(col(f, "kinh nghiem")), 60),
			Staff:      truncate(lark.Text(col(f, "quy mo nhan su")), 60),
			ValueRange: truncate(lark.Text(col(f, "gia tri cong trinh")), 60),
			Fields:     fields, Verified: verified, Rating: ratingOf(col(f, "do nhiet tinh", "do phoi hop")),
			Note:     truncate(lark.Text(f["Ghi chú"]), 500),
			JoinedAt: joined,
		}
		anyVerified = anyVerified || verified
		if err := s.repo.UpsertLark(ctx, c); err != nil {
			return n, err
		}
		n++
		// gộp theo SĐT: 1 số đăng ký nhiều lần, chỉ cần 1 dòng được tích là coi như đã xác minh (không khoá / mở qua lại)
		if k := ntKey(c.Phone); len(k) >= 9 {
			if cur, ok := byPhone[k]; !ok || (c.Verified && !cur.Verified) {
				byPhone[k] = c
			}
		}
	}
	// Cột xác minh đổi tên / mất quyền đọc (mọi dòng đọc ra "chưa xác minh"): không khoá ai, tránh khoá cả loạt nhà thầu
	// vì lỗi cấu hình bảng Lark
	revokeOK := sawCol && anyVerified
	if !revokeOK && len(byPhone) > 0 {
		log.Printf("Nhà thầu từ form Lark: không đọc được cột \"Xác minh tham gia\" (hoặc không dòng nào được tích), bỏ qua bước khoá")
	}
	for _, c := range byPhone {
		// lỗi 1 số (SĐT trùng kiểu lạ...) không chặn cả lượt đồng bộ
		switch {
		case c.Verified && s.accounts != nil:
			if created, err := s.accounts(ctx, c); err != nil {
				log.Printf("Nhà thầu từ form Lark: không tạo được tài khoản %s: %v", c.Phone, err)
			} else if created {
				log.Printf("Nhà thầu từ form Lark: tạo tài khoản app %s (%s)", c.Phone, c.Name)
			}
		case !c.Verified && s.revoke != nil && revokeOK:
			if locked, err := s.revoke(ctx, c.Phone); err != nil {
				log.Printf("Nhà thầu từ form Lark: không khoá được %s: %v", c.Phone, err)
			} else if locked {
				log.Printf("Nhà thầu từ form Lark: bỏ tích xác minh, khoá tài khoản %s (%s)", c.Phone, c.Name)
			}
		}
	}
	return n, nil
}

// StartLarkSync: đọc form đăng ký nhà thầu mỗi every (không có app Lark: không chạy).
func (s *ContractorService) StartLarkSync(every time.Duration) {
	if s.lark == nil {
		return
	}
	log.Printf("Nhà thầu từ form Lark: bật, mỗi %s", every)
	go func() {
		for {
			safe.Run("đồng bộ nhà thầu Lark", func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				defer cancel()
				if _, err := s.SyncLark(ctx); err != nil {
					log.Printf("Nhà thầu từ form Lark: %v", err)
				}
			})
			time.Sleep(every)
		}
	}()
}

// ratingOf: ô "Độ nhiệt tình" của form Lark (trường Đánh giá trả số; trường chữ có thể là "4", "4 sao" hay "★★★★"), kẹp 0..4.
func ratingOf(v any) int {
	n := 0
	switch x := v.(type) {
	case float64:
		n = int(x + 0.5)
	default:
		t := lark.Text(v)
		if c := strings.Count(t, "★") + strings.Count(t, "⭐"); c > 0 {
			n = c
		} else {
			for _, r := range t {
				if r >= '0' && r <= '9' {
					n = int(r - '0')
					break
				}
			}
		}
	}
	return max(0, min(4, n))
}

func provNames(codes []string) string {
	out := []string{}
	for _, c := range codes {
		if p := province.ByCode(c); p != nil {
			out = append(out, p.Name)
		}
	}
	return strings.Join(out, ", ")
}

// rows: gộp 2 nguồn. raw: khoá SQL của các nhóm ảnh CTV theo khoá chuẩn hoá (để lấy công trình); prof: hồ sơ đăng ký.
func (s *ContractorService) rows(ctx context.Context) ([]ContractorRow, map[string][]string, map[string]*repository.RegContractor, error) {
	regs, err := s.repo.List(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	photo, err := s.houses.Contractors(ctx, "", false)
	if err != nil {
		return nil, nil, nil, err
	}
	links, err := s.repo.Links(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	out, raw, prof := mergeLinked(regs, photo, links)
	// Khu vực thi công: form không ghi, không có ảnh CTV -> tỉnh của các dự án nhà thầu tự đăng trong app
	if app, err := s.repo.AppProvinces(ctx); err == nil {
		byPhone := map[string][]string{}
		for phone, ps := range app {
			byPhone[ntKey(phone)] = ps
		}
		for i := range out {
			if out[i].Areas == "" {
				out[i].Areas = normAreas(strings.Join(byPhone[out[i].Key], ", "))
			}
		}
	} else {
		log.Printf("tỉnh dự án nhà thầu app: %v", err)
	}
	if s.apps != nil {
		accs, err := s.apps(ctx)
		if err != nil {
			return nil, nil, nil, err
		}
		out = attachAccounts(out, accs, s.now())
	}
	return out, raw, prof, nil
}

// hasName: tên có ít nhất 1 chữ cái. Tên trống hay chỉ là SĐT là chưa điền Tên công ty / Cá nhân (vd Cá nhân bấm
// "Để sau" khi đăng ký trong app được tạm lấy SĐT làm tên, dòng đó còn được ghi sang form Lark).
func hasName(name string) bool {
	for _, r := range name {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

// mergeContractors: gộp đăng ký (regs, mới trước) với nhà thầu trích từ ảnh CTV theo SĐT, rồi xếp thứ tự hiển thị.
func mergeContractors(regs []repository.RegContractor, photo []repository.Contractor) ([]ContractorRow, map[string][]string, map[string]*repository.RegContractor) {
	return mergeLinked(regs, photo, nil)
}

// mergeLinked: như mergeContractors, thêm gộp nhóm ảnh CTV khác SĐT (slide 1 deck Mai, 16/12/2026):
//   - links (bảng contractor_links): admin bấm Gộp / Tách;
//   - chưa có link, SĐT trên ảnh không trùng đăng ký nào: tự khớp khi tên trên biển hiệu trùng tên đúng 1 nhà thầu
//     đăng ký (bỏ dấu, hoa thường, chữ "Công ty / TNHH / ..."), vd "HẢI MỘC" -> "Hải Mộc".
func mergeLinked(regs []repository.RegContractor, photo []repository.Contractor, links map[string]string) ([]ContractorRow, map[string][]string, map[string]*repository.RegContractor) {
	byKey := map[string]*ContractorRow{}
	order := []string{}
	raw := map[string][]string{}
	prof := map[string]*repository.RegContractor{}
	// 2 lượt: lần đăng ký có tên trước, chưa có tên sau, để 1 lần đăng ký mới chỉ có SĐT không che lần cũ đã điền tên.
	for _, named := range []bool{true, false} {
		for i := range regs {
			c := &regs[i]
			if hasName(c.Name) != named {
				continue
			}
			k := ntKey(c.Phone)
			if len(k) < 9 {
				k = "nt:" + strconv.FormatInt(c.ID, 10)
			}
			if cur, dup := byKey[k]; dup {
				// cùng SĐT đăng ký nhiều lần: giữ lần mới nhất (List xếp mới trước); 1 lần tự đăng ký trong app / 1 lần
				// được xác minh là đủ (nhà thầu đăng ký trong app có thêm dòng trên bảng Lark)
				cur.FromApp = cur.FromApp || strings.HasPrefix(c.LarkRecord, appRecordPrefix)
				continue
			}
			st := NTUnverified
			// chưa điền cột Tên công ty / Cá nhân (góp ý 03/12/2026 và #63: các dòng chỉ có SĐT bị đẩy lên đầu danh sách):
			// NoName, danh sách mặc định không hiện (lọc "Chưa có tên" mới thấy). Vẫn lưu trong bảng contractors để
			// tạo / khoá tài khoản app theo cột Xác minh.
			byKey[k] = &ContractorRow{Key: k, Name: collapseRepeat(c.Name), Kind: contractorKind(c), Contact: c.Contact, Role: c.Role,
				Phone: c.Phone, Areas: normAreas(c.Areas), Exp: c.Exp,
				ValueRange: c.ValueRange, Rating: c.Rating, Status: st, Registered: true, FromApp: strings.HasPrefix(c.LarkRecord, appRecordPrefix),
				NoName: !named, Joined: c.JoinedAt, Updated: c.UpdatedAt}
			prof[k] = c
			order = append(order, k)
		}
	}
	byName := map[string]string{} // tên chuẩn hoá -> khoá đăng ký; chuỗi rỗng khi nhiều nhà thầu cùng tên
	known, isReg := map[string]bool{}, map[string]bool{}
	for _, k := range order {
		known[k], isReg[k] = true, true
		if n := matchName(byKey[k].Name); n != "" {
			if _, dup := byName[n]; dup {
				byName[n] = ""
			} else {
				byName[n] = k
			}
		}
	}
	for _, p := range photo {
		known[contractorKey(p.Key)] = true
	}
	for _, p := range photo {
		pk := contractorKey(p.Key)
		k, by := resolveLink(pk, links, known), ""
		if k != pk {
			by = "tay"
		} else if _, set := links[pk]; !set && !isReg[pk] {
			if t := byName[matchName(p.Name)]; t != "" {
				k, by = t, "ten"
			}
		}
		raw[k] = append(raw[k], p.Key)
		r, ok := byKey[k]
		if !ok {
			r = &ContractorRow{Key: k, Name: collapseRepeat(p.Name), Phone: p.Phone, Status: NTFromPhoto, Joined: p.Last}
			byKey[k] = r
			order = append(order, k)
		}
		if by != "" {
			r.Merged = addMerged(r.Merged, MergedFrom{Key: pk, Name: collapseRepeat(p.Name), Phone: p.Phone, Total: p.Total, By: by})
		}
		r.Photo = true
		if p.Appraised { // thẩm định viên đã tới thẩm định công trình -> Đã thẩm định
			r.Status = NTVerified
		}
		r.Total += p.Total
		r.Stages = addUniq(r.Stages, p.Stages...)
		r.Kinds = addUniq(r.Kinds, p.Kinds...)
		if !hasName(r.Name) && hasName(p.Name) {
			r.Name = collapseRepeat(p.Name) // tên trên biển hiệu ảnh CTV
		}
		r.NoName = !hasName(r.Name)
		if r.Areas == "" {
			r.Areas = provNames(p.Provinces)
		}
		if p.Last.After(r.Updated) {
			r.Updated = p.Last
		}
		if r.Joined.IsZero() || p.Last.Before(r.Joined) {
			r.Joined = p.Last
		}
	}
	out := make([]ContractorRow, 0, len(order))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	sortContractors(out)
	return out, raw, prof
}

// resolveLink: dòng nhận nhóm ảnh pk theo bảng contractor_links (đi theo chuỗi A -> B -> C, tối đa 5 bước);
// đích không còn trong danh sách thì bỏ qua link đó.
func resolveLink(pk string, links map[string]string, known map[string]bool) string {
	k := pk
	for range 5 {
		t, ok := links[k]
		if !ok || t == k || !known[t] {
			break
		}
		k = t
	}
	return k
}

// addMerged: cộng dồn các nhóm ảnh cùng khoá (SĐT 84xx / 0xx).
func addMerged(list []MergedFrom, m MergedFrom) []MergedFrom {
	for i := range list {
		if list[i].Key == m.Key {
			list[i].Total += m.Total
			return list
		}
	}
	return append(list, m)
}

// addUniq: thêm các giá trị chưa có (giữ thứ tự).
func addUniq(list []string, vs ...string) []string {
	for _, v := range vs {
		if v != "" && !slices.Contains(list, v) {
			list = append(list, v)
		}
	}
	return list
}

// sortContractors (góp ý #63: dòng chỉ có SĐT đứng đầu, nhà thầu đã xác minh bị đẩy xuống cuối trang): có tên trước
// chưa có tên; độ phối hợp 4 sao -> 1 sao -> chưa chấm (góp ý 03/12); đã xác minh trước; nhiều công trình trước;
// còn lại mới cập nhật trước.
func sortContractors(out []ContractorRow) {
	sort.SliceStable(out, func(i, j int) bool {
		a, b := &out[i], &out[j]
		if a.NoName != b.NoName {
			return !a.NoName
		}
		if a.Rating != b.Rating {
			return a.Rating > b.Rating
		}
		if av, bv := a.Status == NTVerified, b.Status == NTVerified; av != bv {
			return av
		}
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		return a.Updated.After(b.Updated)
	})
}

// List: danh sách trang Nhà thầu. Mặc định bỏ dòng chưa có Tên công ty / Cá nhân (NoName);
// withNoName: trả cả các dòng đó (bộ lọc "Chưa có tên" của web), xếp sau cùng.
func (s *ContractorService) List(ctx context.Context, withNoName bool) ([]ContractorRow, error) {
	rs, _, _, err := s.rows(ctx)
	if err != nil || withNoName {
		return rs, err
	}
	out := make([]ContractorRow, 0, len(rs))
	for _, r := range rs {
		if !r.NoName {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *ContractorService) Get(ctx context.Context, key string) (*ContractorDetail, error) {
	rs, raw, prof, err := s.rows(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if r.Key != key {
			continue
		}
		d := &ContractorDetail{ContractorRow: r, Profile: prof[key], Projects: []repository.SaleProject{},
			AppProjects: []repository.NTProject{}, Logs: []NTAccountLog{}}
		if r.Account != nil && s.appData != nil {
			if d.AppProjects, d.Logs, err = s.appData(ctx, r.Account.ID); err != nil {
				return nil, err
			}
		}
		for _, rk := range raw[key] {
			ps, _, err := s.houses.SaleProjects(ctx, repository.SaleFilter{Contractor: rk}, 500, 0)
			if err != nil {
				return nil, err
			}
			for i := range ps {
				ps[i].ProvinceName = provinceName(ps[i].Province)
			}
			d.Projects = append(d.Projects, ps...)
		}
		sort.SliceStable(d.Projects, func(i, j int) bool { return d.Projects[i].At.After(d.Projects[j].At) })
		return d, nil
	}
	return nil, fail(ErrNotFound, "Không tìm thấy nhà thầu.")
}
