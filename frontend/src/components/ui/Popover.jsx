// Khung nổi dưới 1 nút (dropdown, chọn ngày): vẽ thẳng vào body nên không bị thẻ / bảng cắt; thiếu chỗ dưới thì mở lên;
// màn hẹp thì trượt lên từ đáy. Bấm ra ngoài hoặc Esc: đóng.
import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import './filters.css'

const GAP = 6
const EDGE = 10

export default function Popover({ anchor, onClose, title, minWidth = 220, className = '', children }) {
  const box = useRef(null)
  const [pos, setPos] = useState(null)
  const close = useEffectEvent((focus) => onClose(focus))

  useLayoutEffect(() => {
    const place = () => {
      const a = anchor.current?.getBoundingClientRect()
      if (!a) return
      const vw = window.innerWidth
      const vh = window.innerHeight
      if (vw <= 600) {
        setPos({ sheet: true })
        return
      }
      const w = Math.min(Math.max(a.width, minWidth), vw - 2 * EDGE)
      const below = vh - a.bottom - GAP - EDGE
      const above = a.top - GAP - EDGE
      const up = below < 260 && above > below
      setPos({
        left: Math.max(EDGE, Math.min(a.left, vw - w - EDGE)),
        width: w,
        maxHeight: Math.min(400, Math.max(160, up ? above : below)),
        ...(up ? { bottom: vh - a.top + GAP } : { top: a.bottom + GAP }),
      })
    }
    place()
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => {
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place, true)
    }
  }, [anchor, minWidth])

  useEffect(() => {
    const down = (e) => !box.current?.contains(e.target) && !anchor.current?.contains(e.target) && close(false)
    const key = (e) => {
      if (e.key !== 'Escape') return
      e.stopPropagation()
      close(true)
    }
    document.addEventListener('mousedown', down)
    document.addEventListener('keydown', key, true)
    return () => {
      document.removeEventListener('mousedown', down)
      document.removeEventListener('keydown', key, true)
    }
  }, [anchor])

  if (!pos) return null
  const { sheet, ...style } = pos
  return createPortal(
    <div className="pop-root" data-popover="" onClick={(e) => e.stopPropagation()}>
      {sheet && <div className="pop-scrim" onMouseDown={() => onClose(false)} />}
      <div ref={box} className={`pop ${sheet ? 'pop-sheet' : ''} ${className}`.trim()} style={sheet ? undefined : style}>
        {sheet && title && <div className="pop-title">{title}</div>}
        {children}
      </div>
    </div>,
    document.body,
  )
}
