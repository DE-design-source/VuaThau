package service

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"vuathau/backend/internal/integration/lark"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/repository"
)

// usageGoneTop: số máy liệt kê trong thẻ "Máy bỏ app".
const usageGoneTop = 15

var usageRoles = map[string]string{
	model.RoleCTV: "Cộng tác viên", model.RoleNhaThau: "Nhà thầu", model.RoleAdmin: "Quản trị", model.RoleKetoan: "Kế toán",
	model.RoleSale: "Sale", model.RoleThamDinh: "Thẩm định viên", model.RoleKiemDuyet: "Người kiểm duyệt", "": "Chưa đăng nhập",
}

var usagePlatformNames = map[string]string{"android": "Android", "ios": "iOS", "web": "Web", "": "Không rõ"}

var usagePhoneRE = regexp.MustCompile(`^\+?\d{9,12}$`)

// larkName: tên người dùng tự đặt, đưa vào thẻ Lark: giữ chữ (cả tiếng Việt có dấu), số, dấu cách, gạch nối;
// bỏ mọi ký tự khác để không chèn được link, @all hay markdown.
func larkName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.Is(unicode.Mn, r), r == '-':
			return r
		case unicode.IsSpace(r):
			return ' '
		}
		return -1
	}, s)
	s = truncate(strings.Join(strings.Fields(s), " "), 40)
	if s == "" {
		return "Không tên"
	}
	return s
}

func usageRole(role string) string {
	if l, ok := usageRoles[role]; ok {
		return l
	}
	return larkName(role)
}

// usageText: thời gian dùng app.
// usagePlatform: tên nền tảng trong thẻ; giá trị lạ đi qua larkName.
func usagePlatform(p string) string {
	if n, ok := usagePlatformNames[p]; ok {
		return n
	}
	return larkName(p)
}

// usagePlatformOrder: Android, iOS, Web trước, nền tảng khác sau (theo tên).
func usagePlatformOrder(m map[string]repository.AppPlatformCount) []string {
	rank := map[string]int{"android": 0, "ios": 1, "web": 2}
	out := make([]string, 0, len(m))
	for p := range m {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b string) int {
		ra, okA := rank[a]
		rb, okB := rank[b]
		switch {
		case okA && okB:
			return cmp.Compare(ra, rb)
		case okA != okB:
			if okA {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	return out
}

func usageText(sec int64) string {
	switch {
	case sec < 60:
		return fmt.Sprintf("%d giây", max(sec, 0))
	case sec < 3600 && sec%60 == 0:
		return fmt.Sprintf("%d phút", sec/60)
	case sec < 3600:
		return fmt.Sprintf("%d phút %d giây", sec/60, sec%60)
	}
	return fmt.Sprintf("%d giờ %d phút", sec/3600, sec%3600/60)
}

// goneWho: tài khoản trên máy: "Tên · SĐT · vai trò", hoặc "Chưa đăng nhập".
func goneWho(g repository.AppGoneInstall) string {
	if g.Role == "" {
		return usageRoles[""]
	}
	parts := []string{larkName(g.Name)}
	if usagePhoneRE.MatchString(g.Username) {
		parts = append(parts, g.Username)
	}
	return strings.Join(append(parts, usageRole(g.Role)), " · ")
}

// goneCard: thẻ "Máy bỏ app", mỗi máy 1 ô, tối đa usageGoneTop máy; total: tổng số máy mới bỏ.
func goneCard(list []repository.AppGoneInstall, total int64, goneDays int) (string, []lark.CardField) {
	fields := make([]lark.CardField, 0, min(len(list), usageGoneTop)+1)
	for i, g := range list[:min(len(list), usageGoneTop)] {
		reason := fmt.Sprintf("Không mở app %d ngày", goneDays)
		if g.Reason == "push" {
			reason = "Đã gỡ app (Firebase báo)"
		}
		ver := usagePlatformNames[g.Platform]
		if g.AppVersion != "" {
			ver += " · bản " + g.AppVersion
		}
		fields = append(fields, lark.CardField{Name: fmt.Sprintf("%d. %s", i+1, goneWho(g)), Value: strings.Join([]string{
			ver,
			"Cài " + g.FirstSeen.In(VN).Format("02/01/2006") + " · mở cuối " + g.LastSeen.In(VN).Format("15:04 02/01/2006"),
			Number(g.Opens) + " lần mở · dùng " + usageText(g.Seconds),
			reason,
		}, "\n")})
	}
	if n := total - int64(min(len(list), usageGoneTop)); n > 0 {
		fields = append(fields, lark.CardField{Name: "Còn nữa", Value: "và " + Number(n) + " máy khác"})
	}
	return "Máy bỏ app", fields
}

func percentText(a, b int64) string {
	return strings.Replace(fmt.Sprintf("%.1f%%", float64(a)*100/float64(b)), ".", ",", 1)
}

// usageReportCard: thẻ "Báo cáo dùng app ngày DD/MM/YYYY".
func usageReportCard(day time.Time, st repository.AppUsageStats, goneDays int) (string, []lark.CardField) {
	machines := func(n int64) string { return Number(n) + " máy" }
	avg := "Chưa có máy dùng"
	if st.ActiveDay > 0 {
		avg = usageText(st.SecondsDay/st.ActiveDay) + " / máy"
	}
	// "63 máy (Android 7 · Web 56)": máy web mở app trên trình duyệt, không tải APK
	split := func(n int64, get func(repository.AppPlatformCount) int64) string {
		parts := make([]string, 0, len(st.ByPlatform))
		for _, p := range usagePlatformOrder(st.ByPlatform) {
			if v := get(st.ByPlatform[p]); v > 0 {
				parts = append(parts, usagePlatform(p)+" "+Number(v))
			}
		}
		if n == 0 || len(parts) == 0 {
			return machines(n)
		}
		return machines(n) + " (" + strings.Join(parts, " · ") + ")"
	}
	opened := "Chưa có máy Android báo hoạt động"
	if since := st.AndroidSince; since != nil {
		from := since.Format("02/01/2006")
		opened = fmt.Sprintf("%s máy Android, chưa có lượt tải từ %s", Number(st.AndroidInstalls), from)
		if st.DownloadsSinceAndroid > 0 {
			opened = fmt.Sprintf("%s (%s máy Android / %s lượt tải từ %s)", percentText(st.AndroidInstalls, st.DownloadsSinceAndroid),
				Number(st.AndroidInstalls), Number(st.DownloadsSinceAndroid), from)
		}
	}
	// CTV, Nhà thầu, Chưa đăng nhập luôn có dòng (kể cả 0); vai trò khác chỉ hiện khi có máy, nhiều máy trước.
	fixed := []string{model.RoleCTV, model.RoleNhaThau, ""}
	others := make([]string, 0, len(st.ByRole))
	for r, n := range st.ByRole {
		if n > 0 && !slices.Contains(fixed, r) {
			others = append(others, r)
		}
	}
	slices.SortFunc(others, func(a, b string) int {
		if st.ByRole[a] != st.ByRole[b] {
			return cmp.Compare(st.ByRole[b], st.ByRole[a])
		}
		return strings.Compare(a, b)
	})
	roles := append(append(fixed[:2:2], others...), "")
	lines := make([]string, 0, len(roles))
	for _, r := range roles {
		lines = append(lines, usageRole(r)+": "+Number(st.ByRole[r]))
	}
	return "Báo cáo dùng app ngày " + day.Format("02/01/2006"), []lark.CardField{
		{Name: "Lượt tải hôm qua", Value: Number(st.DownloadsDay)},
		{Name: "Tổng lượt tải", Value: Number(st.DownloadsTotal)},
		{Name: "Mở app lần đầu hôm qua", Value: split(st.NewInstalls, func(c repository.AppPlatformCount) int64 { return c.New })},
		{Name: "Tổng máy từng mở app", Value: split(st.TotalInstalls, func(c repository.AppPlatformCount) int64 { return c.Total })},
		{Name: "Dùng hôm qua", Value: split(st.ActiveDay, func(c repository.AppPlatformCount) int64 { return c.ActiveDay })},
		{Name: "Dùng trong 7 ngày", Value: split(st.Active7, func(c repository.AppPlatformCount) int64 { return c.Active7 })},
		{Name: "Dùng trong 30 ngày", Value: split(st.Active30, func(c repository.AppPlatformCount) int64 { return c.Active30 })},
		{Name: "Thời gian dùng TB hôm qua", Value: avg},
		{Name: "Máy còn dùng", Value: split(st.Alive, func(c repository.AppPlatformCount) int64 { return c.Alive })},
		{Name: "Máy đã bỏ", Value: split(st.Gone, func(c repository.AppPlatformCount) int64 { return c.Gone })},
		{Name: "Mới phát hiện bỏ app", Value: machines(st.GoneRecent)},
		{Name: "Tải về rồi có mở app", Value: opened},
		{Name: "Máy đã đăng nhập còn dùng", Value: machines(st.LoggedInAlive)},
		{Name: "Máy còn dùng theo tài khoản", Value: strings.Join(lines, "\n")},
		{Name: "Ghi chú", Value: fmt.Sprintf("Chỉ tính máy cài bản app có báo hoạt động. Lượt tải có thể lặp (1 người tải nhiều lần). "+
			"Bỏ app: Firebase báo đã gỡ, hoặc không mở app %d ngày. Web: mở app trên trình duyệt (map.vuathau.com.vn/app/), không tải APK. "+
			"Tỉ lệ tải rồi mở app tính từ ngày máy Android đầu tiên báo hoạt động (bản APK trước đó không báo được).", goneDays)},
	}
}
