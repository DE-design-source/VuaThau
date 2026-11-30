// Dropdown dùng chung cho mọi ô chọn trên web (thay <select> của trình duyệt).
//   options: [{ value, label }], nhãn kết thúc "(12)" thì số 12 hiện thành cột riêng bên phải;
//   label: nhãn nhỏ nằm trong ô; variant: 'field' (ô chữ nhật) | 'pill' (viên thuốc) | 'seg' (trong thanh tìm bản đồ) | 'cell' (không viền)
//   Từ 9 lựa chọn trở lên có ô tìm (gõ không dấu cũng được). Bàn phím: mũi tên, Enter, Esc, Home, End.
import { useEffect, useId, useRef, useState } from 'react'
import Icon from './Icon'
import Popover from './Popover'
import { fold } from '@/utils/mapLayers'

const SEARCH_FROM = 9
const split = (label) => {
  const m = /^(.*) \((\d[\d.]*)\)$/.exec(String(label))
  return m ? [m[1], m[2]] : [String(label), '']
}

export default function Select({ value, options, onChange, label, ariaLabel, variant = 'field', size = '', className = '', placeholder = 'Chọn', disabled = false }) {
  const [open, setOpen] = useState(false)
  const btn = useRef(null)
  const id = useId()
  const cur = options.find((o) => o.value === value)
  const on = value !== '' && value != null && variant !== 'cell'
  const close = (focus) => {
    setOpen(false)
    if (focus) btn.current?.focus()
  }
  return (
    <>
      <button
        ref={btn}
        type="button"
        className={`sel sel-${variant} ${size ? `sel-${size}` : ''} ${on ? 'on' : ''} ${open ? 'open' : ''} ${className}`.replace(/\s+/g, ' ').trim()}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        aria-label={`${ariaLabel || label || ''}: ${cur ? split(cur.label)[0] : placeholder}`}
        disabled={disabled}
        onClick={() => setOpen(!open)}
        onKeyDown={(e) => {
          if (!open && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
            e.preventDefault()
            setOpen(true)
          }
        }}
      >
        <span className="sel-text">
          {label && <span className="sel-label">{label}</span>}
          <span className="sel-value">{cur ? split(cur.label)[0] : value || placeholder}</span>
        </span>
        <Icon name="down" size={16} className="sel-arrow" />
      </button>
      {open && (
        <Popover anchor={btn} onClose={close} title={label || ariaLabel}>
          <Menu
            id={id}
            label={ariaLabel || label}
            options={options}
            value={value}
            onPick={(v) => {
              close(true)
              if (v !== value) onChange(v)
            }}
            onTab={() => close(true)}
          />
        </Popover>
      )}
    </>
  )
}

function Menu({ id, label, options, value, onPick, onTab }) {
  const [q, setQ] = useState('')
  const k = fold(q.trim())
  const list = k ? options.filter((o) => fold(String(o.label)).includes(k)) : options
  const [at, setAt] = useState(() => Math.max(0, options.findIndex((o) => o.value === value)))
  const i = Math.min(at, list.length - 1)
  const ul = useRef(null)
  const box = useRef(null)
  const withSearch = options.length >= SEARCH_FROM
  useEffect(() => {
    // màn cảm ứng: không tự bật bàn phím che danh sách
    const touch = window.matchMedia?.('(pointer: coarse)').matches
    ;(withSearch && !touch ? box.current : ul.current)?.focus({ preventScroll: true })
  }, [withSearch])
  useEffect(() => {
    ul.current?.children[i]?.scrollIntoView({ block: 'nearest' })
  }, [i])

  const onKeyDown = (e) => {
    const n = list.length
    const go = (x) => {
      e.preventDefault()
      if (n) setAt((x + n) % n)
    }
    if (e.key === 'ArrowDown') go(i + 1)
    else if (e.key === 'ArrowUp') go(i - 1)
    else if (e.key === 'Home' && !withSearch) go(0)
    else if (e.key === 'End' && !withSearch) go(n - 1)
    else if (e.key === 'Enter') {
      e.preventDefault()
      if (list[i]) onPick(list[i].value)
    } else if (e.key === 'Tab') {
      e.preventDefault()
      onTab()
    }
  }

  return (
    <div className="menu" onKeyDown={onKeyDown}>
      {withSearch && (
        <div className="menu-search">
          <Icon name="search" size={16} />
          <input
            ref={box}
            value={q}
            onChange={(e) => {
              setQ(e.target.value)
              setAt(0)
            }}
            placeholder="Tìm nhanh…"
            aria-label={`Tìm trong ${label || 'danh sách'}`}
            role="combobox"
            aria-expanded="true"
            aria-controls={id}
            aria-activedescendant={list[i] ? `${id}-${i}` : undefined}
          />
        </div>
      )}
      <ul ref={ul} id={id} role="listbox" aria-label={label} tabIndex={-1} aria-activedescendant={list[i] ? `${id}-${i}` : undefined}>
        {list.map((o, n) => {
          const [text, count] = split(o.label)
          const picked = o.value === value
          return (
            <li
              key={o.value}
              id={`${id}-${n}`}
              role="option"
              aria-selected={picked}
              className={`${picked ? 'picked' : ''} ${n === i ? 'at' : ''}`.trim()}
              onMouseMove={() => n !== at && setAt(n)}
              onClick={() => onPick(o.value)}
            >
              <span className="menu-text">{text}</span>
              {count && <span className="menu-count">{count}</span>}
              <Icon name="check" size={16} className="menu-check" />
            </li>
          )
        })}
      </ul>
      {!list.length && <p className="menu-empty">Không có lựa chọn khớp “{q}”</p>}
    </div>
  )
}
