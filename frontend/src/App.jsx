import { lazy, Suspense, useEffect } from 'react'
import { Navigate, Route, Routes, useLocation, useParams } from 'react-router-dom'
import MainLayout from '@/components/layout/MainLayout'
import { PageState, Toasts } from '@/components/ui'
import { useDispatch } from 'react-redux'
import useAuth from '@/hooks/useAuth'
import { STAFF_HOME, refreshTodo } from '@/redux/slices/authSlice'
import { phoneGoesToApp } from '@/utils/phone'
import LoginPage from '@/pages/LoginPage'
import NotFoundPage from '@/pages/NotFoundPage'
import QueuePage from '@/pages/QueuePage'
import HousePage from '@/pages/HousePage'
import OverviewPage from '@/pages/OverviewPage'
import CtvListPage from '@/pages/CtvListPage'
import CtvPage from '@/pages/CtvPage'
import StaffPage from '@/pages/StaffPage'
import FeedbackPage from '@/pages/FeedbackPage'
import ActivityPage from '@/pages/ActivityPage'
import SettingsPage from '@/pages/SettingsPage'
import AccountingPage from '@/pages/AccountingPage'
import PayPage from '@/pages/PayPage'
import PaymentsPage from '@/pages/PaymentsPage'
import BatchPage from '@/pages/BatchPage'
import ReportPage from '@/pages/ReportPage'
import AccountPage from '@/pages/AccountPage'
import SupportPage from '@/pages/SupportPage'
import SaleProjectsPage from '@/pages/sale/SaleProjectsPage'
import SaleProjectPage from '@/pages/sale/SaleProjectPage'
import ContractorsPage from '@/pages/sale/ContractorsPage'
// Bản đồ (Leaflet) tải riêng khi mở trang, không làm nặng các trang khác
const MapPage = lazy(() => import('@/pages/MapPage'))
const PlanPage = lazy(() => import('@/pages/PlanPage'))
const PublicMapPage = lazy(() => import('@/pages/PublicMapPage'))
const PublicProjectPage = lazy(() => import('@/pages/PublicProjectPage'))
const PublicReportPage = lazy(() => import('@/pages/PublicReportPage'))
const PortfolioPage = lazy(() => import('@/pages/PortfolioPage'))
const ContractorListPage = lazy(() => import('@/pages/ContractorListPage'))
const ContractorPage = lazy(() => import('@/pages/ContractorPage'))
const NtPage = lazy(() => import('@/pages/NtPage'))
const SaleMapPage = lazy(() => import('@/pages/sale/SaleMapPage'))

/** Chỉ cho vào khi đã đăng nhập, và đúng vai trò nếu có roles. */
function Guard({ roles, children }) {
  const { isAuthenticated, user, error, fetchMe } = useAuth()
  const location = useLocation()
  if (!isAuthenticated) return <Navigate to="/login" replace state={{ from: location }} />
  if (!user) return <PageState err={error || ''} retry={() => fetchMe().catch(() => {})} />
  if (roles && !roles.includes(user.role)) return <Navigate to={STAFF_HOME[user.role] || '/me'} replace />
  return children
}

function Home() {
  const { user } = useAuth()
  return <Navigate to={STAFF_HOME[user?.role] || '/me'} replace />
}

/** Khách trên điện thoại: sang app (/app/), giao diện khách theo thiết kế "App Chưa đăng nhập".
 * Link chung web và app (17/12/2026): to = trang tương ứng trong app (vd /app/?site=5). */
function ToApp({ to = '/app/' }) {
  useEffect(() => {
    window.location.replace(to)
  }, [to])
  return <PageState err="" />
}

/** Trang chủ: đã đăng nhập thì về trang theo vai trò; khách trên điện thoại sang app,
 * trên máy tính xem Bản đồ công khai (khách dùng tự do; trang Đăng nhập có nút về bản đồ). */
function Index() {
  const { isAuthenticated } = useAuth()
  if (!isAuthenticated && phoneGoesToApp()) return <ToApp />
  if (!isAuthenticated) return <Navigate to="/ban-do" replace />
  return (
    <Guard>
      <Home />
    </Guard>
  )
}

/** Bản đồ công khai: người đã đăng nhập về bản đồ theo vai trò (đủ thông tin hơn). */
function PublicMap() {
  const { isAuthenticated, user } = useAuth()
  if (isAuthenticated && user) return <Navigate to={MAP_HOME[user.role] || '/me'} replace />
  if (!isAuthenticated && phoneGoesToApp()) return <ToApp />
  return (
    <Suspense fallback={<PageState err="" />}>
      <PublicMapPage />
    </Suspense>
  )
}

/** Chi tiết công trình công khai: trên điện thoại mở đúng công trình trong app. */
function PublicProject() {
  const { isAuthenticated } = useAuth()
  const { id } = useParams()
  if (!isAuthenticated && phoneGoesToApp() && /^\d+$/.test(id)) return <ToApp to={`/app/?site=${id}`} />
  return (
    <Suspense fallback={<PageState err="" />}>
      <PublicProjectPage />
    </Suspense>
  )
}

// Phân quyền v0.5 (khớp máy chủ). kiemduyet = Người kiểm duyệt: duyệt hồ sơ, sửa giá, lập phiếu chi, quản lý CTV.
const ADMIN = ['admin']
// Duyệt công trình, Bản đồ đầy đủ, Cấu hình
const REVIEW = ['admin', 'kiemduyet']
// Lập phiếu chi / thanh toán CTV
const PAY = ['admin', 'ketoan', 'kiemduyet']
// Phiếu chi, Đối chiếu Messenger
const MONEY = ['admin', 'ketoan', 'kiemduyet']
// Công trình: thẩm định viên xem để chấm điểm (không duyệt, không sửa); kế toán không thấy thông tin nhà thầu
const HOUSES = [...MONEY, 'thamdinh']
// Cộng tác viên: sale chỉ xem liên hệ (máy chủ bỏ tiền, hồ sơ)
const CTVS = [...MONEY, 'sale', 'thamdinh']
// Nhà thầu (Google Sheet + app): thẩm định viên chỉ xem
const CONTRACTORS = [...REVIEW, 'thamdinh']
// Trang sale: không có tiền. Admin vào được để xem sale thấy gì; thẩm định viên xem bản đồ, dự án.
const SALE = ['sale', 'admin']
const SALE_MAP = [...SALE, 'thamdinh']
// Menu Thẩm định: thẩm định viên xem công trình mình đã chấm, admin xem của mọi người
const APPRAISED = ['admin', 'thamdinh']
// Chat hỗ trợ: kế toán trả lời chủ đề tiền, admin thấy mọi câu hỏi
const SUPPORT = ['admin', 'ketoan']
// /ban-do khi đã đăng nhập: về bản đồ đủ thông tin theo vai trò
const MAP_HOME = { admin: '/map', kiemduyet: '/map', sale: '/sale/map', thamdinh: '/sale/map' }

// Đường dẫn cũ /tham-dinh/:id (16/12/2026): chi tiết hồ sơ giờ ở trang Công trình
function ToHouse() {
  const { id } = useParams()
  return <Navigate to={`/houses/${id}`} replace />
}

export default function App() {
  const { token, user, fetchMe } = useAuth()

  // Mở lại trang: đã có token thì lấy lại thông tin người dùng (vai trò).
  useEffect(() => {
    if (token && !user) fetchMe().catch(() => {})
  }, [token, user, fetchMe])
  // Vừa đăng nhập: API đăng nhập không trả số việc chờ, hỏi thêm
  const dispatch = useDispatch()
  const noTodo = Boolean(token && user) && user.todo === undefined
  useEffect(() => {
    if (noTodo) dispatch(refreshTodo())
  }, [noTodo, dispatch])

  const g = (el, roles) => <Guard roles={roles}>{el}</Guard>

  // Thông báo nổi gắn 1 lần ở gốc: mọi trang (quản lý, đăng nhập, công khai /ban-do /quy-hoach /nt /bc) đều thấy, đổi trang không mất
  return (
    <>
      <Toasts />
      <Routes>
        {/* báo cáo gửi chủ nhà: trang riêng, không menu quản lý */}
        <Route path="bc/:code" element={<Suspense fallback={<PageState err="" />}><PublicReportPage /></Suspense>} />
        <Route path="nt/:code" element={<Suspense fallback={<PageState err="" />}><PortfolioPage /></Suspense>} />
        <Route element={<MainLayout />}>
          <Route index element={<Index />} />
          <Route path="ban-do" element={<PublicMap />} />
          <Route path="ban-do/:id" element={<PublicProject />} />
          <Route path="login" element={<LoginPage />} />
          <Route path="queue" element={g(<QueuePage />, REVIEW)} />
          <Route path="houses/:id" element={g(<HousePage />, HOUSES)} />
          <Route path="houses" element={g(<OverviewPage />, HOUSES)} />
          {/* menu Thẩm định: công trình đã chấm phiếu (OverviewPage), mở chi tiết ở trang Công trình */}
          <Route path="tham-dinh/:id" element={<ToHouse />} />
          <Route path="tham-dinh" element={g(<OverviewPage />, APPRAISED)} />
          <Route path="ctvs" element={g(<CtvListPage />, CTVS)} />
          <Route path="ctvs/:id" element={g(<CtvPage />, CTVS)} />
          <Route path="contractors" element={g(<Suspense fallback={<PageState err="" />}><ContractorListPage /></Suspense>, CONTRACTORS)} />
          <Route path="contractors/:key" element={g(<Suspense fallback={<PageState err="" />}><ContractorPage /></Suspense>, CONTRACTORS)} />
          <Route path="map" element={g(<Suspense fallback={<PageState err="" />}><MapPage /></Suspense>, REVIEW)} />
          <Route path="quy-hoach" element={<Suspense fallback={<PageState err="" />}><PlanPage /></Suspense>} />
          <Route path="sale/map" element={g(<Suspense fallback={<PageState err="" />}><SaleMapPage /></Suspense>, SALE_MAP)} />
          <Route path="sale/projects" element={g(<SaleProjectsPage />, SALE)} />
          <Route path="sale/projects/:id" element={g(<SaleProjectPage />, SALE_MAP)} />
          <Route path="sale/contractors" element={g(<ContractorsPage />, SALE)} />
          <Route path="staff" element={g(<StaffPage />, ADMIN)} />
          <Route path="nhat-ky" element={g(<ActivityPage />, ADMIN)} />
          {/* 16/12/2026: thẩm định viên = CTV có quyền thẩm định, thêm ở trang Nhân viên bằng SĐT */}
          <Route path="tham-dinh-vien" element={<Navigate to="/staff" replace />} />
          <Route path="danh-gia" element={g(<FeedbackPage />, ['admin'])} />
          <Route path="nha-thau-app" element={g(<Suspense fallback={<PageState err="" />}><NtPage /></Suspense>, SALE)} />
          <Route path="settings" element={g(<SettingsPage />, REVIEW)} />
          <Route path="accounting" element={g(<AccountingPage />, PAY)} />
          <Route path="payouts/:ctvId" element={g(<PayPage />, PAY)} />
          <Route path="batches" element={g(<PaymentsPage />, MONEY)} />
          {/* Slide (Mai): bỏ Đối chiếu Messenger (ảnh tải qua app, không đọc Messenger nữa); link cũ về Phiếu chi */}
          <Route path="doi-chieu-messenger" element={<Navigate to="/batches" replace />} />
          <Route path="batches/:id" element={g(<BatchPage />, MONEY)} />
          <Route path="ho-tro" element={g(<SupportPage />, SUPPORT)} />
          <Route path="ho-tro/:id" element={g(<SupportPage />, SUPPORT)} />
          <Route path="reports" element={g(<ReportPage />, ['admin', 'ketoan'])} />
          <Route path="me" element={g(<AccountPage />, [...HOUSES, 'sale'])} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
      </Routes>
    </>
  )
}
