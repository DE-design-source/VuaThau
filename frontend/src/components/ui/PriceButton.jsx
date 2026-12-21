// Số tiền hồ sơ bấm được: bảng tách cách tính (slide Mai 19/12/2026 mục 5). Các dòng do máy chủ tính theo bảng giá của hồ sơ.
import { useRef, useState } from 'react'
import usePage from '@/hooks/usePage'
import ctvApi from '@/api/ctvApi'
import { hsId, money, vnDate } from '@/utils/format'
import Popover from './Popover'
import './chiTra.css'

export default function PriceButton({ id, children }) {
  const at = useRef(null)
  const [open, setOpen] = useState(false)
  return (
    <>
      <button ref={at} type="button" className="price-btn" aria-expanded={open} onClick={() => setOpen(!open)}>
        {children}
      </button>
      {open && (
        <Popover anchor={at} onClose={() => setOpen(false)} minWidth={300}>
          <Lines id={id} />
        </Popover>
      )}
    </>
  )
}

function Lines({ id }) {
  const { data: d, err } = usePage(() => ctvApi.housePrice(id), [id])
  if (!d) return <div className="price-box muted">{err || 'Đang tải…'}</div>
  return (
    <div className="price-box">
      <b>
        {hsId(id)} · {money(d.total)}
      </b>
      <dl>
        {d.lines.map((l) => (
          <div key={l.label}>
            <dt>{l.label}</dt>
            <dd>
              {l.amount > 0 && l.group !== 'base' ? '+' : ''}
              {money(l.amount)}
            </dd>
          </div>
        ))}
        <div className="price-sum">
          <dt>Tổng</dt>
          <dd>{money(d.total)}</dd>
        </div>
      </dl>
      {d.priced_at && <small className="muted">Theo bảng giá Cấu hình áp dụng ngày {vnDate(d.priced_at)}</small>}
    </div>
  )
}
