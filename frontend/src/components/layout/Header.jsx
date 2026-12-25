// Thanh bên điều hướng (desktop cố định bên trái, điện thoại mở bằng nút menu) + thanh trên mỏng.
import { useState } from 'react'
import { Link, NavLink, useLocation, useNavigate } from 'react-router-dom'
import navLinks, { guestLinks, pageLabel } from '@/data/navLinks'
import useAuth from '@/hooks/useAuth'
import useTheme from '@/hooks/useTheme'
import Icon from '@/components/ui/Icon'
import { ROLE_LABEL, hsId, initials } from '@/utils/format'
import { toast } from '@/services/toast'
import { privacyOn, setPrivacy } from '@/utils/privacy'
import useSupportUnread from '@/hooks/useSupportUnread'

/** Logo Vua Thầu (chữ trắng + vệt cam, nền trong: chỉ đặt trên nền tối), dùng chung với app CTV. */
export function Mark({ height = 24 }) {
  return (
    <div className="brand" style={{ '--brand-h': `${height}px` }}>
      <img src="/logo-vuathau.png" width={Math.round((height * 800) / 187)} height={height} alt="Vua Thầu" />
      <b>MAP</b>
    </div>
  )
}

export default function Header() {
  const { user, role, logout, isAuthenticated } = useAuth()
  const guest = !isAuthenticated
  const { theme, toggleTheme } = useTheme()
  const navigate = useNavigate()
  const { pathname, search } = useLocation()
  const [open, setOpen] = useState(false)

  const links = guest ? guestLinks : navLinks.filter((l) => role && l.roles.includes(role))
  // hidden: trang không có mục riêng trên menu (vẫn dùng cho tên trang); also: đường dẫn khác cũng làm sáng mục này
  const shown = links.filter((l) => !l.hidden)
  const groups = [...new Set(shown.map((l) => l.group))]
  // mở hồ sơ từ hàng chờ (?tu=hang-cho, slide 28): menu + breadcrumb giữ "Duyệt công trình"
  const qm = /^\/houses\/(\d+)$/.exec(pathname)
  const fromQueue = qm && new URLSearchParams(search).get('tu') === 'hang-cho' && links.some((l) => l.to === '/queue')
  const lit = (l, isActive) =>
    fromQueue ? l.to === '/queue' : isActive || Boolean(l.also?.some((p) => pathname === p || pathname.startsWith(`${p}/`)))
  // Tên trang trên thanh trên: so theo đoạn đường dẫn (/houses khớp /houses/12, không khớp /housesx). Trang có route
  // nhưng không nằm trong menu vai trò này: lấy tên trong menu chung; đường dẫn lạ (trang 404): "Không tìm thấy trang".
  const crumb = pageLabel(pathname, links)
  const todo = user?.todo || 0
  const support = useSupportUnread(links.some((l) => l.count === 'support'))

  const handleLogout = () => {
    if (!window.confirm('Đăng xuất khỏi web quản lý?')) return
    logout()
    navigate('/login', { replace: true })
    toast('Đã đăng xuất.')
  }

  return (
    <>
      <aside className={`side ${open ? 'side-open' : ''}`} aria-label="Điều hướng">
        <Link to="/" className="side-brand" onClick={() => setOpen(false)}>
          <Mark height={26} />
        </Link>
        <nav className="side-nav" onClick={() => setOpen(false)}>
          {groups.map((g) => (
            <div key={g} className="side-group">
              <span className="side-label">{g}</span>
              {shown
                .filter((l) => l.group === g)
                .map((l) =>
                  l.locked ? (
                    // chưa đăng nhập: mục khoá, bấm thì sang Đăng nhập rồi quay lại đúng trang
                    <Link key={l.to} to="/login" state={{ from: { pathname: l.to } }} className="side-link side-locked" title="Đăng nhập để xem">
                      <Icon name={l.icon} />
                      <span>{l.label}</span>
                      <Icon name="lock" size={14} className="side-lock" />
                    </Link>
                  ) : (
                    <NavLink key={l.to} to={l.to} className={({ isActive }) => (lit(l, isActive) ? 'side-link active' : 'side-link')}>
                      <Icon name={l.icon} />
                      <span>{l.label}</span>
                      {(l.badge === true || l.badge?.includes?.(role)) && todo > 0 && <em className="side-count">{todo}</em>}
                      {l.count === 'support' && support > 0 && <em className="side-count">{support}</em>}
                    </NavLink>
                  ),
                )}
            </div>
          ))}
        </nav>
        {guest && (
          <div className="side-user">
            <Link to="/login" className="btn btn-primary side-login" onClick={() => setOpen(false)}>
              Đăng nhập
            </Link>
          </div>
        )}
        {user && (
          <div className="side-user">
            <Link to="/me" className="side-me" onClick={() => setOpen(false)} title="Tài khoản">
              <span className="avatar">{initials(user.name)}</span>
              <span>
                <b>{user.name}</b>
                <small>{ROLE_LABEL[user.role]}</small>
              </span>
            </Link>
            <button type="button" className="side-icon" onClick={handleLogout} title="Đăng xuất" aria-label="Đăng xuất">
              <Icon name="logout" />
            </button>
          </div>
        )}
      </aside>
      {open && <div className="side-scrim" onClick={() => setOpen(false)} />}

      <header className="topbar">
        <button type="button" className="side-icon topbar-menu" aria-expanded={open} aria-label="Mở menu" onClick={() => setOpen(!open)}>
          <Icon name="menu" />
        </button>
        <div className="crumbs">
          <span>Vua Thầu Map</span>
          <Icon name="right" size={14} />
          {fromQueue ? (
            <>
              <Link to="/queue">Duyệt công trình</Link>
              <Icon name="right" size={14} />
              <b>{hsId(Number(qm[1]))}</b>
            </>
          ) : (
            <b>{crumb}</b>
          )}
        </div>
        <span className="spacer" />
        {guest ? (
          <Link to="/login" className="btn btn-secondary btn-sm">
            Đăng nhập
          </Link>
        ) : (
          <span className="live">
            <i /> Đang hoạt động
          </span>
        )}
        {['admin', 'ketoan', 'sale', 'kiemduyet', 'thamdinh'].includes(role) && (
          <label className={`pii-switch ${privacyOn() ? 'on' : ''}`} title="Ẩn tên, SĐT, ngân hàng của cộng tác viên và nhà thầu (khi chiếu màn hình, cho khách xem)">
            <input type="checkbox" role="switch" checked={privacyOn()} onChange={(e) => setPrivacy(e.target.checked)} />
            <span className="pii-track" aria-hidden="true">
              <i />
            </span>
            <span className="pii-text">Ẩn thông tin CTV, nhà thầu</span>
          </label>
        )}
        <button type="button" className="side-icon" onClick={() => (toggleTheme(), toast(theme === 'dark' ? 'Đã chuyển giao diện sáng.' : 'Đã chuyển giao diện tối.'))} aria-label="Đổi giao diện sáng/tối" title="Đổi giao diện sáng/tối">
          <Icon name={theme === 'dark' ? 'sun' : 'moon'} />
        </button>
      </header>
    </>
  )
}
