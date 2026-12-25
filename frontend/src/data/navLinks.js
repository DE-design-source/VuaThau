import { hsId } from '@/utils/format'

// Menu theo vai trò. roles: ai thấy mục này. badge: mục ứng với số việc chờ `todo` của GET /me. icon: tên trong Icon.jsx.
// group: nhóm trên thanh bên. Mỗi vai trò chỉ thấy mỗi đường dẫn 1 lần (key theo `to`).
// badge: true = mọi vai trò của mục; mảng = chỉ các vai trò đó. count: 'support' = số câu hỏi hỗ trợ chưa xem.
// Phân quyền v0.5: thêm Người kiểm duyệt (kiemduyet); kế toán bỏ Bản đồ, Xem quy hoạch, Nhà thầu.
const navLinks = [
  { to: '/houses', label: 'Công trình', icon: 'houses', roles: ['admin', 'ketoan', 'kiemduyet'], group: 'Vận hành' },
  // Góp ý 17/12/2026: menu Thẩm định chỉ hiện công trình đã chấm phiếu (admin: của mọi thẩm định viên); chấm ở trang Công trình
  { to: '/tham-dinh', label: 'Thẩm định', icon: 'check', roles: ['admin'], group: 'Vận hành' },
  { to: '/map', label: 'Bản đồ', icon: 'map', roles: ['admin', 'kiemduyet'], group: 'Vận hành' },
  { to: '/quy-hoach', label: 'Xem quy hoạch', icon: 'layers', roles: ['admin', 'kiemduyet'], group: 'Vận hành' },
  { to: '/ctvs', label: 'Cộng tác viên', icon: 'users', roles: ['admin', 'ketoan', 'kiemduyet'], group: 'Vận hành' },
  { to: '/contractors', label: 'Nhà thầu', icon: 'staff', roles: ['admin', 'kiemduyet'], group: 'Vận hành', also: ['/nha-thau-app'] },
  // Chat hỗ trợ trong app (25/12/2026): kế toán trả lời chủ đề tiền, admin thấy hết. count: số câu hỏi chưa xem (useSupportUnread)
  { to: '/ho-tro', label: 'Hỗ trợ', icon: 'help', roles: ['admin', 'ketoan'], group: 'Vận hành', count: 'support' },
  // Slide (Mai) 18/12: Duyệt công trình xuống nhóm Tài chính. Slide 19/12: Thanh toán + Phiếu chi gộp thành Chi trả CTV (3 tab, PayTabs)
  { to: '/queue', label: 'Duyệt công trình', icon: 'queue', roles: ['admin', 'kiemduyet'], badge: true, group: 'Tài chính' },
  { to: '/accounting', label: 'Thanh toán CTV', icon: 'wallet', roles: ['admin', 'ketoan', 'kiemduyet'], badge: ['ketoan'], group: 'Tài chính', also: ['/batches', '/payouts'] },
  { to: '/reports', label: 'Báo cáo', icon: 'chart', roles: ['admin', 'ketoan'], group: 'Tài chính' },
  { to: '/sale/map', label: 'Bản đồ', icon: 'map', roles: ['sale'], group: 'Sale' },
  { to: '/quy-hoach', label: 'Xem quy hoạch', icon: 'layers', roles: ['sale'], group: 'Sale' },
  { to: '/sale/projects', label: 'Dự án', icon: 'houses', roles: ['sale'], group: 'Sale' },
  { to: '/sale/contractors', label: 'Nhà thầu', icon: 'users', roles: ['sale'], group: 'Sale', also: ['/nha-thau-app'] },
  // Sale liên hệ CTV (không thấy tiền) và thêm nhà thầu dùng app
  { to: '/ctvs', label: 'Cộng tác viên', icon: 'users', roles: ['sale'], group: 'Sale' },
  // Slide (Mai) "Có hai mục nhà thầu": Nhà thầu dùng app thành tab trong trang Nhà thầu (NtTabs), không còn mục riêng trên menu.
  { to: '/nha-thau-app', label: 'Nhà thầu', icon: 'staff', roles: ['sale', 'admin'], group: 'Sale', hidden: true },
  // Thẩm định viên (slide 16/12/2026): giao diện kiểu admin, các mục Công trình, Thẩm định (công trình mình đã chấm), Bản đồ, Cộng tác viên, Nhà thầu.
  // Cộng tác viên xem như sale (không thấy tiền); bản đồ dự án (/sale/map), nhà thầu chỉ xem.
  { to: '/houses', label: 'Công trình', icon: 'houses', roles: ['thamdinh'], group: 'Vận hành' },
  { to: '/tham-dinh', label: 'Thẩm định', icon: 'check', roles: ['thamdinh'], group: 'Vận hành' },
  { to: '/sale/map', label: 'Bản đồ', icon: 'map', roles: ['thamdinh'], group: 'Vận hành' },
  { to: '/ctvs', label: 'Cộng tác viên', icon: 'users', roles: ['thamdinh'], group: 'Vận hành' },
  { to: '/contractors', label: 'Nhà thầu', icon: 'staff', roles: ['thamdinh'], group: 'Vận hành' },
  { to: '/danh-gia', label: 'Đánh giá app', icon: 'chat', roles: ['admin'], group: 'Hệ thống' },
  { to: '/staff', label: 'Nhân viên', icon: 'staff', roles: ['admin'], group: 'Hệ thống' },
  { to: '/nhat-ky', label: 'Nhật ký thao tác', icon: 'clock', roles: ['admin'], group: 'Hệ thống' },
  { to: '/settings', label: 'Cấu hình', icon: 'settings', roles: ['admin', 'kiemduyet'], group: 'Hệ thống' },
]

// Người chưa đăng nhập (góp ý 20/11/2026): xem được Bản đồ (công khai) và Xem quy hoạch.
// Góp ý 23/11/2026: ẩn hẳn nhóm "Cần đăng nhập" (không hiện mục khoá); muốn xem thêm thì bấm Đăng nhập.
export const guestLinks = [
  { to: '/ban-do', label: 'Bản đồ', icon: 'map', group: 'Xem tự do' },
  { to: '/quy-hoach', label: 'Xem quy hoạch', icon: 'layers', group: 'Xem tự do' },
]

/** Tên trang theo đường dẫn. links: menu đang hiện (ưu tiên). Đường dẫn lạ (trang 404): "Không tìm thấy trang". */
export function pageLabel(pathname, links = []) {
  const at = (to) => pathname === to || pathname.startsWith(`${to}/`)
  return (
    [...links, ...navLinks, ...guestLinks].find((l) => at(l.to))?.label ||
    (at('/me') ? 'Tài khoản' : at('/payouts') || at('/batches') ? 'Thanh toán CTV' : at('/login') ? 'Đăng nhập' : pathname === '/' ? 'Tổng quan' : 'Không tìm thấy trang')
  )
}

/** Tên tab trình duyệt: kèm mã hồ sơ / phiếu chi khi đang xem chi tiết, để phân biệt nhiều tab. */
export function pageTitle(pathname) {
  const m = /^\/(houses|ban-do|sale\/projects|batches)\/(\d+)$/.exec(pathname)
  if (!m) return pageLabel(pathname)
  return m[1] === 'batches' ? `Phiếu chi #${m[2]}` : `Công trình ${hsId(Number(m[2]))}`
}

export default navLinks
