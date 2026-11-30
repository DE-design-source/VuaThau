// Ô chọn khoảng ngày: bấm mở khung có mốc nhanh (Hôm nay, 7 ngày...) và 2 ô ngày. from / to dạng YYYY-MM-DD.
// onChange({ from, to }): luôn gửi đủ 2 đầu.
import { useRef, useState } from 'react'
import Icon from './Icon'
import Popover from './Popover'

/** Ngày giờ Việt Nam dạng YYYY-MM-DD, lùi back ngày. */
const vnDay = (back = 0) => new Date(Date.now() - back * 864e5).toLocaleDateString('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' })
const show = (s) => (s ? s.split('-').reverse().join('/') : '')

function presets() {
  const now = vnDay()
  const [y, m] = now.split('-').map(Number)
  const iso = (yy, mm, dd) => new Date(Date.UTC(yy, mm, dd)).toISOString().slice(0, 10)
  return [
    ['Hôm nay', now, now],
    ['7 ngày qua', vnDay(6), now],
    ['30 ngày qua', vnDay(29), now],
    ['Tháng này', iso(y, m - 1, 1), now],
    ['Tháng trước', iso(y, m - 2, 1), iso(y, m - 1, 0)],
  ]
}

export default function DateRange({ label = 'Ngày', from = '', to = '', onChange, all = 'Mọi ngày', clearable = true, className = '' }) {
  const [open, setOpen] = useState(false)
  const btn = useRef(null)
  const close = (focus) => {
    setOpen(false)
    if (focus) btn.current?.focus()
  }
  const list = open ? presets() : []
  const text = from && to ? (from === to ? show(from) : `${from.slice(0, 4) === to.slice(0, 4) ? show(from).slice(0, 5) : show(from)} – ${show(to)}`) : from ? `Từ ${show(from)}` : to ? `Đến ${show(to)}` : all
  return (
    <>
      <button
        ref={btn}
        type="button"
        className={`sel sel-field sel-date ${from || to ? 'on' : ''} ${open ? 'open' : ''} ${className}`.replace(/\s+/g, ' ').trim()}
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-label={`${label}: ${text}`}
        onClick={() => setOpen(!open)}
      >
        <span className="sel-text">
          <span className="sel-label">{label}</span>
          <span className="sel-value">{text}</span>
        </span>
        <Icon name="calendar" size={16} className="sel-arrow" />
      </button>
      {open && (
        <Popover anchor={btn} onClose={close} title={label} minWidth={300} className="dr">
          <div className="dr-presets">
            {list.map(([name, a, b]) => (
              <button
                key={name}
                type="button"
                className={a === from && b === to ? 'on' : ''}
                onClick={() => {
                  onChange({ from: a, to: b })
                  close(true)
                }}
              >
                {name}
              </button>
            ))}
          </div>
          <div className="dr-dates">
            <label>
              <span>Từ ngày</span>
              <input className="input" type="date" value={from} max={to || undefined} onChange={(e) => onChange({ from: e.target.value, to })} />
            </label>
            <label>
              <span>Đến ngày</span>
              <input className="input" type="date" value={to} min={from || undefined} onChange={(e) => onChange({ from, to: e.target.value })} />
            </label>
          </div>
          <div className="dr-foot">
            {clearable && (
              <button type="button" className="btn btn-ghost" disabled={!from && !to} onClick={() => onChange({ from: '', to: '' })}>
                Bỏ chọn ngày
              </button>
            )}
            <button type="button" className="btn btn-secondary" onClick={() => close(true)}>
              Xong
            </button>
          </div>
        </Popover>
      )}
    </>
  )
}
