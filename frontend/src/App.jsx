import { lazy, Suspense, useEffect } from 'react'
import { Navigate, Route, Routes, useLocation } from 'react-router-dom'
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
import SettingsPage from '@/pages/SettingsPage'
import AccountingPage from '@/pages/AccountingPage'
import PayPage from '@/pages/PayPage'
import PaymentsPage from '@/pages/PaymentsPage'
import BatchPage from '@/pages/BatchPage'
import ReportPage from '@/pages/ReportPage'
import AccountPage from '@/pages/AccountPage'
import SaleProjectsPage from '@/pages/sale/SaleProjectsPage'
import SaleProjectPage from '@/pages/sale/SaleProjectPage'
import ContractorsPage from '@/pages/sale/ContractorsPage'
// Bản đồ (Leaflet) tải riêng khi mở trang, không làm nặng các trang khác
const MessengerPaidPage = lazy(() => import('@/pages/MessengerPaidPage'))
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

/** Khách trên điện thoại: sang app (/app/), giao diện khách theo thiết kế "App Chưa đăng nhập". */
function ToApp() {
  useEffect(() => {
    window.location.replace('/app/')
  }, [])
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
  if (isAuthenticated && user) return <Navigate to={user.role === 'sale' ? '/sale/map' : STAFF.includes(user.role) ? '/map' : '/me'} replace />
  if (!isAuthenticated && phoneGoesToApp()) return <ToApp />
  return (
    <Suspense fallback={<PageState err="" />}>
      <PublicMapPage />
    </Suspense>
  )
}

const STAFF = ['admin', 'ketoan']
// Trang sale: không có CTV, không có tiền. Admin vào được để xem sale thấy gì.
const SALE = ['sale', 'admin']
// Công trình: thẩm định viên xem để chấm điểm (không duyệt, không sửa)
const HOUSES = [...STAFF, 'thamdinh']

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

  const g = (el, roles = STAFF) => <Guard roles={roles}>{el}</Guard>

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
          <Route path="ban-do/:id" element={<Suspense fallback={<PageState err="" />}><PublicProjectPage /></Suspense>} />
          <Route path="login" element={<LoginPage />} />
          <Route path="queue" element={g(<QueuePage />, ['admin'])} />
          <Route path="houses/:id" element={g(<HousePage />, HOUSES)} />
          <Route path="houses" element={g(<OverviewPage />, HOUSES)} />
          <Route path="ctvs" element={g(<CtvListPage />)} />
          <Route path="ctvs/:id" element={g(<CtvPage />)} />
          <Route path="contractors" element={g(<Suspense fallback={<PageState err="" />}><ContractorListPage /></Suspense>)} />
          <Route path="contractors/:key" element={g(<Suspense fallback={<PageState err="" />}><ContractorPage /></Suspense>)} />
          <Route path="map" element={g(<Suspense fallback={<PageState err="" />}><MapPage /></Suspense>)} />
          <Route path="quy-hoach" element={<Suspense fallback={<PageState err="" />}><PlanPage /></Suspense>} />
          <Route path="sale/map" element={g(<Suspense fallback={<PageState err="" />}><SaleMapPage /></Suspense>, SALE)} />
          <Route path="sale/projects" element={g(<SaleProjectsPage />, SALE)} />
          <Route path="sale/projects/:id" element={g(<SaleProjectPage />, SALE)} />
          <Route path="sale/contractors" element={g(<ContractorsPage />, SALE)} />
          <Route path="staff" element={g(<StaffPage />, ['admin'])} />
          <Route path="tham-dinh-vien" element={g(<StaffPage key="thamdinh" appraisers />, ['admin'])} />
          <Route path="danh-gia" element={g(<FeedbackPage />, ['admin'])} />
          <Route path="nha-thau-app" element={g(<Suspense fallback={<PageState err="" />}><NtPage /></Suspense>, ['admin'])} />
          <Route path="settings" element={g(<SettingsPage />, ['admin'])} />
          <Route path="accounting" element={g(<AccountingPage />, ['ketoan'])} />
          <Route path="payouts/:ctvId" element={g(<PayPage />, ['ketoan'])} />
          <Route path="batches" element={g(<PaymentsPage />)} />
          <Route path="doi-chieu-messenger" element={g(<Suspense fallback={<PageState err="" />}><MessengerPaidPage /></Suspense>)} />
          <Route path="batches/:id" element={g(<BatchPage />)} />
          <Route path="reports" element={g(<ReportPage />)} />
          <Route path="me" element={g(<AccountPage />, [...STAFF, 'sale', 'thamdinh'])} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>
      </Routes>
    </>
  )
}
