import { Link, useNavigate } from 'react-router-dom'
import { lastSeen } from '@/hooks/useKeep'

/** Link về trang danh sách / bản đồ `to`, giữ bộ lọc của lần xem gần nhất. */
export default function BackLink({ to, children, ...rest }) {
  const navigate = useNavigate()
  return (
    <Link
      {...rest}
      to={to}
      onClick={(e) => {
        if (e.ctrlKey || e.metaKey || e.shiftKey || e.button) return // mở tab mới: để trình duyệt lo
        const l = lastSeen(to)
        if (!l) return
        e.preventDefault()
        navigate(l.url, { state: { restore: l.key } })
      }}
    >
      {children}
    </Link>
  )
}
