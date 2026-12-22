// Chi trả CTV (slide Mai 19/12/2026 mục 13): 1 mục menu, 3 tab. "Đã trả · phiếu chi" là danh sách Phiếu chi.
import { Link, useSearchParams } from 'react-router-dom'
import './ntTabs.css'
import './chiTra.css'

/** on: 'cho' | 'chua' | 'da'; counts: { cho, chua, da } (chưa biết: undefined) */
export function PayTabs({ on, counts = {} }) {
  const [sp] = useSearchParams()
  const test = sp.get('test') === '1'
  const tabs = [
    ['cho', '/accounting', 'Chờ thanh toán'],
    ['chua', '/accounting?tab=chua-du', 'Chưa đủ hồ sơ'],
    ['da', '/batches', 'Đã thanh toán'],
  ]
  return (
    <nav className="nt-tabs pay-tabs" role="tablist" aria-label="Thanh toán CTV">
      {tabs.map(([k, to, label]) => (
        <Link key={k} to={test ? `${to}${to.includes('?') ? '&' : '?'}test=1` : to} role="tab" aria-selected={on === k} className={on === k ? 'on' : ''}>
          {label}
          {counts[k] != null && ` (${counts[k]})`}
        </Link>
      ))}
    </nav>
  )
}

/** Ô "Hiện tài khoản thử" (mục 15), nằm trên URL: ?test=1 */
export function TestToggle() {
  const [sp, setSp] = useSearchParams()
  return (
    <label className="check-all">
      <input
        type="checkbox"
        checked={sp.get('test') === '1'}
        onChange={(e) => {
          const n = new URLSearchParams(sp)
          if (e.target.checked) n.set('test', '1')
          else n.delete('test')
          setSp(n)
        }}
      />{' '}
      Hiện tài khoản thử
    </label>
  )
}
