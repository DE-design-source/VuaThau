// Xem ảnh lớn theo đường dẫn ảnh (trang công khai /ban-do/:id, góp ý 25/12/2026): phóng to / thu nhỏ, ảnh trước / sau,
// phím ← → + - 0 Esc. Cùng khung và nút với Lightbox của trang hồ sơ, không có Ảnh gốc, giờ chụp, vị trí.
import { useCallback, useEffect, useRef, useState } from 'react'
import { boxOf, Z0, ZOOM_MAX, zoomAt } from '@/utils/zoom'
import Button from './Button'
import Icon from './Icon'
import ZoomStage from './ZoomStage'

export default function UrlLightbox({ urls, at, setAt }) {
  const url = at !== null && at >= 0 ? urls[at] : null
  const [zs, setZs] = useState({ url: null, z: Z0 })
  const z = zs.url === url ? zs.z : Z0
  const setZ = useCallback((f) => setZs((cur) => ({ url, z: typeof f === 'function' ? f(cur.url === url ? cur.z : Z0) : f })), [url])
  const stage = useRef(null)
  const step = useCallback((k) => setZ((cur) => zoomAt(cur, cur.s * k, { x: 0, y: 0 }, boxOf(stage.current))), [setZ])
  const n = urls.length
  useEffect(() => {
    if (!url) return
    const key = (e) => {
      if (e.key === 'Escape') setAt(null)
      if (e.key === 'ArrowRight') setAt((k) => Math.min(n - 1, k + 1))
      if (e.key === 'ArrowLeft') setAt((k) => Math.max(0, k - 1))
      if (e.key === '+' || e.key === '=') step(1.5)
      if (e.key === '-') step(1 / 1.5)
      if (e.key === '0') setZ(Z0)
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [url, n, setAt, step, setZ])
  if (!url) return null
  return (
    <div className="lightbox" role="dialog" aria-modal="true" onClick={() => setAt(null)}>
      <div className="lightbox-bar" onClick={(e) => e.stopPropagation()}>
        <strong>
          Ảnh {at + 1} / {n}
        </strong>
        <span className="spacer" />
        <Button variant="ghost" className="zoom-btn" disabled={z.s <= 1} onClick={() => step(1 / 1.5)} aria-label="Thu nhỏ ảnh" title="Thu nhỏ (phím -)">
          <Icon name="minus" />
        </Button>
        <button type="button" className="btn btn-ghost zoom-btn zoom-pct" onClick={() => setZ(Z0)} title="Về vừa khung (phím 0)">
          {Math.round(z.s * 100)}%
        </button>
        <Button variant="ghost" className="zoom-btn" disabled={z.s >= ZOOM_MAX} onClick={() => step(1.5)} aria-label="Phóng to ảnh" title="Phóng to (phím +, lăn chuột, nhấp đúp vào ảnh)">
          <Icon name="plus" />
        </Button>
        <Button variant="ghost" disabled={at === 0} onClick={() => setAt(at - 1)} aria-label="Ảnh trước">
          <Icon name="left" />
        </Button>
        <Button variant="ghost" disabled={at === n - 1} onClick={() => setAt(at + 1)} aria-label="Ảnh sau">
          <Icon name="right" />
        </Button>
        <Button variant="ghost" onClick={() => setAt(null)} aria-label="Đóng">
          <Icon name="x" />
        </Button>
      </div>
      <ZoomStage z={z} setZ={setZ} stageRef={stage} className="lightbox-img" onClick={(e) => e.stopPropagation()}>
        <img src={url} alt={`Ảnh ${at + 1}`} />
      </ZoomStage>
    </div>
  )
}
