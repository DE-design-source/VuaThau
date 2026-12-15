// Ô chọn khoảng ngày: bấm mở khung có mốc nhanh (Hôm nay, 7 ngày...) và 2 ô ngày. from / to dạng YYYY-MM-DD.
// onChange({ from, to }): luôn gửi đủ 2 đầu.
import { useEffect, useRef, useState } from 'react'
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

/** 1 ô ngày: gõ bàn phím thì giữ chữ đang gõ, ngừng gõ hoặc rời ô mới báo ra (không gọi máy chủ theo từng chữ số,
 *  không báo năm gõ dở như 0002, 0020). */
function DayInput({ value, onCommit, ...rest }) {
  const [v, setV] = useState(value)
  const [from, setFrom] = useState(value)
  const wait = useRef(0)
  if (from !== value) {
    setFrom(value)
    setV(value)
  }
  const commit = (x) => {
    clearTimeout(wait.current)
    if (x !== value && (!x || x >= '2000')) onCommit(x)
  }
  useEffect(() => () => clearTimeout(wait.current), [])
  return (
    <input
      className="input"
      type="date"
      {...rest}
      value={v}
      onChange={(e) => {
        const x = e.target.value
        setV(x)
        clearTimeout(wait.current)
        wait.current = setTimeout(() => commit(x), 800)
      }}
      onBlur={(e) => commit(e.target.value)}
    />
  )
}

/** single: chỉ chọn "Từ ngày" (tới nay), không có ô Đến ngày. */
export default function DateRange({ label = 'Ngày', from = '', to = '', onChange, all = 'Mọi ngày', clearable = true, single = false, className = '' }) {
  const [open, setOpen] = useState(false)
  const btn = useRef(null)
  const close = (focus) => {
    setOpen(false)
    if (focus) btn.current?.focus()
  }
  const list = open ? presets().filter(([, , b], _, all) => !single || b === all[0][2]) : [] // single: bỏ mốc không kéo tới hôm nay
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
                className={a === from && (single || b === to) ? 'on' : ''}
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
              <DayInput value={from} max={to || undefined} onCommit={(x) => onChange({ from: x, to })} />
            </label>
            {!single && (
              <label>
                <span>Đến ngày</span>
                <DayInput value={to} min={from || undefined} onCommit={(x) => onChange({ from, to: x })} />
              </label>
            )}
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
