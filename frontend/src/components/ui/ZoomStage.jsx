// Khung xem ảnh phóng to được (cách tính ở utils/zoom.js).
import { useEffect, useRef } from 'react'
import { boxOf, centered, panBy, Z0, zoomAt } from '@/utils/zoom'

/** Khung chứa ảnh: bắt lăn chuột, nhấp đúp, kéo, chụm 2 ngón. stageRef: để nút +/- trên thanh công cụ biết cỡ khung. */
export default function ZoomStage({ z, setZ, stageRef, className, onClick, children }) {
  const pts = useRef(new Map()) // các ngón / chuột đang ấn
  const pinch = useRef(null) // { d, m }: khoảng cách và điểm giữa 2 ngón lần trước

  // lăn chuột: listener thường (React gắn onWheel kiểu passive, không chặn được trang cuộn theo)
  useEffect(() => {
    const el = stageRef.current
    if (!el) return
    const wheel = (e) => {
      e.preventDefault()
      const box = boxOf(el)
      setZ((cur) => zoomAt(cur, cur.s * Math.exp(-e.deltaY * 0.0025), centered(box, e.clientX, e.clientY), box))
    }
    el.addEventListener('wheel', wheel, { passive: false })
    return () => el.removeEventListener('wheel', wheel)
  }, [stageRef, setZ])

  const down = (e) => {
    e.currentTarget.setPointerCapture?.(e.pointerId)
    pts.current.set(e.pointerId, { x: e.clientX, y: e.clientY })
    pinch.current = null
  }
  const move = (e) => {
    const prev = pts.current.get(e.pointerId)
    if (!prev) return
    pts.current.set(e.pointerId, { x: e.clientX, y: e.clientY })
    const box = boxOf(stageRef.current)
    if (pts.current.size >= 2) {
      const [a, b] = [...pts.current.values()]
      const d = Math.hypot(a.x - b.x, a.y - b.y)
      const m = centered(box, (a.x + b.x) / 2, (a.y + b.y) / 2)
      const last = pinch.current
      pinch.current = { d, m }
      if (last && last.d > 0) setZ((cur) => panBy(zoomAt(cur, (cur.s * d) / last.d, m, box), m.x - last.m.x, m.y - last.m.y, box))
      return
    }
    setZ((cur) => (cur.s > 1 ? panBy(cur, e.clientX - prev.x, e.clientY - prev.y, box) : cur))
  }
  const up = (e) => {
    pts.current.delete(e.pointerId)
    pinch.current = null
  }
  const dbl = (e) => {
    const box = boxOf(stageRef.current)
    setZ((cur) => (cur.s > 1 ? Z0 : zoomAt(cur, 2.5, centered(box, e.clientX, e.clientY), box)))
  }

  return (
    <div
      ref={stageRef}
      className={`${className} zoom-stage${z.s > 1 ? ' zoomed' : ''}`}
      onClick={onClick}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerCancel={up}
      onDoubleClick={dbl}
    >
      <div className="zoom-layer" style={{ transform: `translate(${z.x}px, ${z.y}px) scale(${z.s})` }}>
        {children}
      </div>
    </div>
  )
}
