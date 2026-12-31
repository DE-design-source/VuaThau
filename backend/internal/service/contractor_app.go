package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"vuathau/backend/internal/model"
	"vuathau/backend/internal/province"
	"vuathau/backend/internal/repository"
)

// Nhà thầu tự đăng ký trong app (màn Tạo tài khoản, chọn "Nhà thầu", góp ý slide 24/11/2026): vào danh sách nhà thầu
// (bảng contractors, mã dòng "app-<SĐT>"). Từ 08/12/2026 không chờ xác minh: dòng ghi là đã xác minh, tài khoản app
// tạo ngay (EnsureFromLark), app nhận token vào thẳng; SĐT được ghi thêm vào bảng Lark (pushLark).
// Dòng cũ còn chờ (đăng ký trước 08/12) vẫn xác minh tay bằng VerifyApp.

const appRecordPrefix = "app-"

// WithUsers: kiểm SĐT đã có tài khoản chưa khi nhà thầu tự đăng ký.
func (s *ContractorService) WithUsers(users repository.AuthRepository) *ContractorService {
	s.users = users
	return s
}

type NTRegisterInput struct {
	Name       string   `json:"name"` // người liên hệ
	Phone      string   `json:"phone"`
	Company    string   `json:"company"`
	Categories []string `json:"categories"`
	Province   string   `json:"province"`
	Ward       string   `json:"ward"`
	Street     string   `json:"street"`
	// Kind: "ca_nhan" = Cá nhân (kỹ sư, giám sát, chủ nhà theo dõi tiến độ): không cần tên công ty, dùng app như
	// nhà thầu; rỗng = Doanh nghiệp. Needs: "Bạn đang cần gì?" của Cá nhân (Chụp ảnh công trình, Theo dõi công trình...).
	Kind  string   `json:"kind"`
	Needs []string `json:"needs"`
}

// NTKindPersonal: giá trị kind của tài khoản Cá nhân khi đăng ký trong app.
const NTKindPersonal = "ca_nhan"

// RegisterFromApp: lưu đăng ký nhà thầu từ app và tạo tài khoản ngay. Trả câu báo cho app.
func (s *ContractorService) RegisterFromApp(ctx context.Context, in NTRegisterInput) (string, error) {
	phone := normPhone(in.Phone)
	name, company := truncate(PersonName(in.Name), 100), truncate(CompanyName(in.Company), 200)
	personal := in.Kind == NTKindPersonal
	if personal && !ValidPhone(phone) {
		return "", fail(ErrInvalidInput, "Số điện thoại chưa đúng (10 số).")
	}
	// Cá nhân bấm "Để sau" ở màn thông tin: chưa có họ tên thì để trống (không lấy SĐT làm tên / tên công ty in
	// lên ảnh); app nhắc thêm tên ở Trang chủ, sửa trong Hồ sơ.
	if personal && company == "" {
		company = name
	}
	if !ValidPhone(phone) || (!personal && (name == "" || company == "")) {
		return "", fail(ErrInvalidInput, "Cần họ tên, số điện thoại đúng (10 số) và tên công ty.")
	}
	if s.users != nil {
		// chỉ chặn khi số đã có tài khoản nhà thầu; số đang là CTV vẫn đăng ký nhà thầu được (31/12/2026)
		if _, err := s.users.FindByLoginRole(ctx, phone, model.RoleNhaThau); err == nil {
			return "", fail(ErrConflict, "Số %s đã có tài khoản. Quay lại, nhập số này để đăng nhập.", phone)
		} else if !errors.Is(err, repository.ErrNotFound) {
			return "", err
		}
	}
	prov, ward := strings.TrimSpace(in.Province), strings.TrimSpace(in.Ward)
	if p, w, ok := province.Ward(prov, ward); ok {
		prov, ward = p, w
	}
	cats := []string{}
	for _, c := range in.Categories {
		if c = truncate(c, 40); c != "" && len(cats) < 10 {
			cats = append(cats, c)
		}
	}
	addr := province.Join(truncate(in.Street, 200), ward, prov)
	kind, note := appKind(company), "Đăng ký trong app. Địa chỉ: "+addr // app không hỏi loại hình: "Công ty" chỉ khi tên có dạng công ty
	if personal {
		needs := []string{}
		for _, n := range in.Needs {
			if n = truncate(n, 40); n != "" && len(needs) < 10 {
				needs = append(needs, n)
			}
		}
		kind, cats = "Cá nhân", needs
		note = "Đăng ký trong app (Cá nhân). Cần: " + strings.Join(needs, ", ") + ". Khu vực: " + addr
	}
	c := &repository.RegContractor{
		LarkRecord: appRecordPrefix + phone, Name: company, Phone: phone, Contact: name, Kind: kind, Role: "Nhà thầu",
		Areas: prov, Fields: cats, Verified: true, JoinedAt: time.Now(),
		Note: truncate(note, 500),
	}
	if err := s.repo.UpsertLark(ctx, c); err != nil {
		return "", err
	}
	// vào app ngay: tạo tài khoản nhà thầu (mã gắn "app-<SĐT>": lượt đồng bộ Lark không khoá).
	// SĐT từng tự xoá tài khoản: EnsureFromLark bỏ qua số đó, nên bỏ dấu trước (chính chủ số đang đăng ký lại).
	if s.users != nil {
		if err := s.users.ForgetDeletedPhone(ctx, phone, model.RoleNhaThau); err != nil {
			return "", err
		}
	}
	if s.accounts != nil {
		if _, err := s.accounts(ctx, c); err != nil {
			return "", err
		}
	}
	s.pushLark(ntLarkInfo{Phone: phone, Company: company, Contact: name, Province: prov, Address: addr, Categories: cats})
	if personal {
		who := name
		if who == "" {
			who = phone
		}
		return fmt.Sprintf("Đã tạo tài khoản cá nhân cho %s. Chào mừng bạn đến với Vua Thầu!", who), nil
	}
	return fmt.Sprintf("Đã tạo tài khoản nhà thầu %s. Chào mừng bạn đến với Vua Thầu!", company), nil
}

// VerifyApp: admin xác minh nhà thầu tự đăng ký trong app (key = SĐT) và cấp tài khoản. Dòng từ form Lark thì
// xác minh trên Lark (tích "Xác minh tham gia"), không làm ở đây.
func (s *ContractorService) VerifyApp(ctx context.Context, key string) (string, error) {
	regs, err := s.repo.List(ctx)
	if err != nil {
		return "", err
	}
	onLark := false
	for i := range regs {
		c := &regs[i]
		if ntKey(c.Phone) != key {
			continue
		}
		if !strings.HasPrefix(c.LarkRecord, appRecordPrefix) { // cùng SĐT có thể còn dòng tự đăng ký trong app: xem hết
			onLark = true
			continue
		}
		if err := s.repo.SetVerified(ctx, c.ID); err != nil {
			return "", err
		}
		c.Verified = true
		if s.accounts != nil {
			if _, err := s.accounts(ctx, c); err != nil {
				return "", err
			}
		}
		return fmt.Sprintf("Đã xác minh %s. Nhà thầu nhập số %s để vào app.", c.Name, c.Phone), nil
	}
	if onLark {
		return "", fail(ErrInvalidInput, "Nhà thầu này đăng ký qua form Lark: tích \"Xác minh tham gia\" trên Lark, 15 phút sau tài khoản tự có.")
	}
	return "", fail(ErrNotFound, "Không tìm thấy đăng ký nhà thầu.")
}
