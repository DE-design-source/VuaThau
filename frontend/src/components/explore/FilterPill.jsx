// Ô lọc dạng viên thuốc của trang Bản đồ (góp ý slide 80, 83, 95; 12/12/2026):
//   - rộng cố định, chỉ ghi "Giai đoạn · 2" (giá trị đang chọn xem ở hàng "Đang lọc"): chọn xong hàng chip không nhảy;
//   - chọn nhiều bằng ô đánh dấu, menu giữ mở tới khi bấm "Áp dụng" (single: chọn 1, đóng ngay);
//   - số bên phải mỗi dòng tính theo các bộ lọc khác; dòng 0 công trình ẩn (trừ dòng đang chọn); nhóm "Hay dùng" lên đầu;
//   - menu rộng tối thiểu 340px, tên dài xuống tối đa 2 dòng, dòng phụ (SĐT nhà thầu) nằm dưới tên.
import { useEffect, useRef, useState } from 'react'
import { Icon } from '@/components/ui'
import Popover from '@/components/ui/Popover'
import { fold } from '@/utils/mapLayers'

const SEARCH_FROM = 9

/**
 * label; values: [] (nhiều) hoặc value: '' (single); options: [{ value, label, count?, sub? }] theo đúng thứ tự hiện;
 * onChange(values | value); single: chọn 1; quick: [{ label, values }] nút chọn nhanh; pinned: [value] nhóm Hay dùng;
 * hideZero: ẩn dòng count === 0; footer: phần thêm dưới danh sách (vd chọn khoảng ngày); keepOpen(v): chọn v không đóng (single);
 * text: chữ trên nút thay "· n" (single); width: rộng nút (px).
 */
export default function FilterPill({ label, values, value, options, onChange, single = false, quick = [], pinned = [], hideZero = true, footer, keepOpen, text, width = 150, title }) {
  const [open, setOpen] = useState(false)
  const btn = useRef(null)
  const cur = single ? (value ? [value] : []) : values || []
  const on = cur.length > 0
  const shown = single ? (text ?? (on ? options.find((o) => o.value === value)?.label : '')) : on ? String(cur.length) : ''
  return (
    <>
      <button
        ref={btn}
        type="button"
        className={`sel sel-pill fp ${on ? 'on' : ''} ${open ? 'open' : ''}`}
        style={{ width }}
        aria-haspopup="dialog"
        aria-expanded={open}
        title={title || (on ? `${label}: ${cur.map((v) => options.find((o) => o.value === v)?.label || v).join(', ')}` : label)}
        onClick={() => setOpen(!open)}
      >
        <span className="sel-text">
          <span className="sel-label">{label}</span>
          {shown ? <span className="fp-val">· {shown}</span> : null}
        </span>
        <Icon name="down" size={16} className="sel-arrow" />
      </button>
      {open && (
        <Popover anchor={btn} onClose={() => setOpen(false)} title={label} minWidth={340} className="fp-pop">
          <Panel
            label={label}
            single={single}
            cur={cur}
            options={options}
            quick={quick}
            pinned={pinned}
            hideZero={hideZero}
            footer={footer}
            onApply={(v) => {
              if (!(single && keepOpen?.(v))) setOpen(false)
              onChange(single ? v : v)
            }}
            onClose={() => setOpen(false)}
          />
        </Popover>
      )}
    </>
  )
}

function Panel({ label, single, cur, options, quick, pinned, hideZero, footer, onApply, onClose }) {
  const [sel, setSel] = useState(cur)
  const [q, setQ] = useState('')
  const box = useRef(null)
  const k = fold(q.trim())
  const visible = options.filter((o) => (!hideZero || o.count == null || o.count > 0 || sel.includes(o.value)) && (!k || fold(`${o.label} ${o.sub || ''}`).includes(k)))
  const pins = !k ? visible.filter((o) => pinned.includes(o.value)) : []
  const rest = visible.filter((o) => !pins.includes(o))
  const withSearch = options.length >= SEARCH_FROM
  useEffect(() => {
    const touch = window.matchMedia?.('(pointer: coarse)').matches
    if (withSearch && !touch) box.current?.focus({ preventScroll: true })
  }, [withSearch])
  const toggle = (v) => {
    if (single) {
      onApply(v === cur[0] ? '' : v)
      return
    }
    setSel(sel.includes(v) ? sel.filter((x) => x !== v) : [...sel, v])
  }
  const row = (o) => {
    const picked = sel.includes(o.value)
    return (
      <li key={o.value}>
        <label className={`fp-row ${picked ? 'picked' : ''}`}>
          <input type={single ? 'radio' : 'checkbox'} name={label} checked={picked} onChange={() => toggle(o.value)} />
          <span className="fp-text">
            <span className="fp-name">{o.label}</span>
            {o.sub && <small className="fp-sub">{o.sub}</small>}
          </span>
          {o.count != null && <span className="fp-n">{o.count}</span>}
        </label>
      </li>
    )
  }
  const hidden = options.length - visible.length
  return (
    <div
      className="fp-panel"
      onKeyDown={(e) => {
        if (e.key === 'Enter' && !single && e.target.tagName !== 'BUTTON') {
          e.preventDefault()
          onApply(sel)
        }
      }}
    >
      {withSearch && (
        <div className="menu-search">
          <Icon name="search" size={16} />
          <input ref={box} value={q} onChange={(e) => setQ(e.target.value)} placeholder="Tìm nhanh…" aria-label={`Tìm trong ${label}`} />
        </div>
      )}
      {quick.length > 0 && (
        <div className="fp-quick">
          <span>Chọn nhanh:</span>
          {quick.map((x) => (
            <button key={x.label} type="button" className="fp-chip" onClick={() => (single ? onApply(x.values[0]) : setSel([...new Set([...sel, ...x.values])]))}>
              {x.label}
            </button>
          ))}
        </div>
      )}
      <ul className="fp-list">
        {pins.length > 0 && (
          <>
            <li className="fp-group">Hay dùng</li>
            {pins.map(row)}
            <li className="fp-group">Tất cả</li>
          </>
        )}
        {rest.map(row)}
        {!visible.length && <li className="menu-empty">{k ? `Không có lựa chọn khớp “${q}”` : 'Không có lựa chọn nào theo các bộ lọc đang bật.'}</li>}
      </ul>
      {hideZero && hidden > 0 && !k && <p className="fp-hint">Ẩn {hidden} lựa chọn không có công trình theo bộ lọc đang bật.</p>}
      {footer}
      {!single && (
        <div className="fp-foot">
          <button type="button" className="btn btn-ghost btn-sm" onClick={() => setSel([])} disabled={!sel.length}>
            Bỏ chọn
          </button>
          <span className="fp-sum">{sel.length ? `Đã chọn ${sel.length}` : ''}</span>
          <button type="button" className="btn btn-ghost btn-sm" onClick={onClose}>
            Huỷ
          </button>
          <button type="button" className="btn btn-primary btn-sm" onClick={() => onApply(sel)}>
            Áp dụng
          </button>
        </div>
      )}
    </div>
  )
}
