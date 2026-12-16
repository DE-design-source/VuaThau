import { useLocation } from 'react-router-dom'
import useAuth from '@/hooks/useAuth'

// Tab Thẩm định của admin (/tham-dinh, góp ý 16/12/2026): xem hồ sơ và chấm phiếu như thẩm định viên, không thấy tiền
// (axiosClient gửi X-Web-View, máy chủ trả bản đã bỏ tiền). td: đang xem kiểu thẩm định (cả thẩm định viên).
// base: đường dẫn danh sách / chi tiết hồ sơ của tab đang mở.
export const TD_TAB = /^\/tham-dinh(\/|$)/

export default function useTdView() {
  const { role } = useAuth()
  const { pathname } = useLocation()
  const tab = role === 'admin' && TD_TAB.test(pathname)
  return { td: role === 'thamdinh' || tab, tab, base: tab ? '/tham-dinh' : '/houses' }
}
