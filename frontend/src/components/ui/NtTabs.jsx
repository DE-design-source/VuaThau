// Slide (Mai) "Có hai mục nhà thầu": menu chỉ còn 1 mục Nhà thầu; trong trang có 2 tab, giữ nguyên dữ liệu của cả hai trang.
// Chỉ vai trò vào được trang Nhà thầu dùng app (admin, sale) mới thấy tab.
import { NavLink } from 'react-router-dom'
import useAuth from '@/hooks/useAuth'
import './ntTabs.css'

const TABS = {
  admin: [
    { to: '/contractors', label: 'Nhà thầu' },
    { to: '/nha-thau-app', label: 'Nhà thầu dùng app' },
  ],
  sale: [
    { to: '/sale/contractors', label: 'Nhà thầu' },
    { to: '/nha-thau-app', label: 'Nhà thầu dùng app' },
  ],
}

export default function NtTabs() {
  const { role } = useAuth()
  const tabs = TABS[role]
  if (!tabs) return null
  return (
    <nav className="nt-tabs" role="tablist">
      {tabs.map((t) => (
        <NavLink key={t.to} to={t.to} end role="tab" className={({ isActive }) => (isActive ? 'on' : '')}>
          {t.label}
        </NavLink>
      ))}
    </nav>
  )
}
