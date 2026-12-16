// Biểu đồ tròn (vành khuyên, SVG thuần). Giữa vòng: tổng, hoặc số của phần đang rê chuột. Chú thích: màu, tên, số, tỷ lệ %.
//   data: [{ label, value, color: 'var(--tone-ok)' }]; format: số -> chữ (vd money)
import { useRef, useState } from 'react'
import './charts.css'

/** 0.333 -> "33,3%" (dấu phẩy thập phân như tiếng Việt) */
const pct = (r) => `${(Math.round(r * 1000) / 10).toFixed(1).replace(/\.0$/, '').replace('.', ',')}%`

export default function PieChart({ data = [], format = String, size = 168, label }) {
  const [on, setOn] = useState(-1)
  const [at, setAt] = useState(null)
  const box = useRef(null)
  const total = data.reduce((a, d) => a + Math.max(0, d.value || 0), 0)
  const W = 26
  const r = (size - W) / 2
  const C = 2 * Math.PI * r
  const shown = data.filter((d) => d.value > 0).length
  const lens = data.map((d) => (total ? (Math.max(0, d.value || 0) / total) * C : 0))
  const arcs = lens.map((len, i) => ({
    i,
    len: Math.max(0, len - (shown > 1 && len > 3 ? 1.5 : 0)),
    off: lens.slice(0, i).reduce((a, b) => a + b, 0),
    color: data[i].color,
  }))
  const move = (i) => (e) => {
    setOn(i)
    const b = box.current?.getBoundingClientRect()
    if (b) setAt({ x: e.clientX - b.left, y: e.clientY - b.top, w: b.width })
  }
  const leave = (e) => {
    if (e.pointerType !== 'mouse') return
    setOn(-1)
    setAt(null)
  }
  const cur = data[on]

  return (
    <div className="pc" ref={box} role="group" aria-label={label}>
      <div className="pc-svg" style={{ width: size, height: size }}>
        <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} aria-hidden="true">
          <circle cx={size / 2} cy={size / 2} r={r} fill="none" style={{ stroke: 'var(--color-sunken)' }} strokeWidth={W} />
          {arcs.map((a) =>
            a.len > 0 ? (
              <circle
                key={a.i}
                cx={size / 2}
                cy={size / 2}
                r={r}
                fill="none"
                strokeWidth={on === a.i ? W + 4 : W}
                strokeDasharray={`${a.len} ${C - a.len}`}
                strokeDashoffset={-a.off}
                transform={`rotate(-90 ${size / 2} ${size / 2})`}
                className={on >= 0 && on !== a.i ? 'chart-dim' : ''}
                style={{ stroke: a.color, cursor: 'default' }}
                onPointerMove={move(a.i)}
                onPointerLeave={leave}
                onClick={move(a.i)}
              />
            ) : null,
          )}
        </svg>
        <div className="pc-center">
          <strong>{cur ? format(cur.value || 0) : format(total)}</strong>
          {cur && <small>{total ? pct((cur.value || 0) / total) : ''}</small>}
        </div>
      </div>
      <ul className="pc-legend">
        {data.map((d, i) => (
          <li key={d.label} className={on === i ? 'on' : ''} onPointerEnter={() => setOn(i)} onPointerLeave={leave} onClick={() => setOn(i)}>
            <i className="chart-sw" style={{ background: d.color }} />
            <span className="pc-name" title={d.label}>
              {d.label}
            </span>
            <b>{format(d.value || 0)}</b>
            <span className="pc-pct">{total ? pct((d.value || 0) / total) : '0%'}</span>
          </li>
        ))}
      </ul>
      {cur && at && (
        <div className="chart-tip" role="status" style={{ left: Math.max(0, Math.min(at.x + 12, at.w - 170)), top: at.y + 12 }}>
          <span className="chart-tip-row">
            <i className="chart-sw" style={{ background: cur.color }} />
            {cur.label}
            <b>{format(cur.value || 0)}</b>
          </span>
          <span className="chart-tip-row">
            <span className="muted">{total ? pct((cur.value || 0) / total) : '0%'}</span>
          </span>
        </div>
      )}
    </div>
  )
}
