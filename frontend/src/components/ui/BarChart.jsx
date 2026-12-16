// Biểu đồ cột (không dùng thư viện). Cột đứng: trục số bên trái, nhãn dưới (tự thưa nhãn khi hẹp); horizontal: mỗi dòng 1 tên,
// thanh ngang và số ở cuối. Nhiều dãy số (series) thì có chú thích màu. Rê chuột / chạm vào cột: khung nổi ghi số từng dãy.
//   labels: nhãn ngắn trên trục; tips: nhãn đầy đủ trong khung nổi (mặc định = labels)
//   series: [{ name, color: 'var(--tone-ok)', values: [số] }]; format: số -> chữ (vd money), dùng cho trục, khung nổi, số cuối thanh
import { useLayoutEffect, useRef, useState } from 'react'
import './charts.css'

/** Vạch chia trục: 0..max chia `count` khoảng tròn số; integer: bước là số nguyên (đếm hồ sơ, phiếu). */
function niceTicks(max, count = 4, integer = false) {
  if (!(max > 0)) return [0]
  const raw = max / count
  const mag = 10 ** Math.floor(Math.log10(raw))
  const n = raw / mag
  let step = (n <= 1 ? 1 : n <= 2 ? 2 : n <= 2.5 ? 2.5 : n <= 5 ? 5 : 10) * mag
  if (integer) step = Math.max(1, Math.ceil(step))
  const top = Math.ceil(max / step) * step
  const out = []
  for (let v = 0; v <= top + step / 2; v += step) out.push(Math.round(v * 1000) / 1000)
  return out
}

function Legend({ series }) {
  return (
    <ul className="chart-legend">
      {series.map((s) => (
        <li key={s.name}>
          <i className="chart-sw" style={{ background: s.color }} />
          {s.name}
        </li>
      ))}
    </ul>
  )
}

function Tip({ title, series, i, format, style }) {
  return (
    <div className="chart-tip" style={style} role="status">
      <strong>{title}</strong>
      {series.map((s) => (
        <span key={s.name} className="chart-tip-row">
          <i className="chart-sw" style={{ background: s.color }} />
          {s.name}
          <b>{format(s.values[i] || 0)}</b>
        </span>
      ))}
    </div>
  )
}

export default function BarChart({ labels = [], tips, series = [], format = String, integer = false, height = 200, horizontal = false, label }) {
  const [on, setOn] = useState(-1)
  const plot = useRef(null)
  const [w, setW] = useState(0)
  useLayoutEffect(() => {
    const el = plot.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(([e]) => setW(e.contentRect.width))
    ro.observe(el)
    return () => ro.disconnect()
  }, [horizontal])

  const n = labels.length
  const full = tips || labels
  const max = Math.max(0, ...series.flatMap((s) => s.values.map((v) => v || 0)))
  const legend = series.length > 1 && <Legend series={series} />
  // chuột: rời thì tắt; chạm: giữ tới lần chạm khác
  const enter = (i) => () => setOn(i)
  const leave = (e) => e.pointerType === 'mouse' && setOn(-1)

  if (horizontal) {
    const top = max || 1
    return (
      <div className="chart" role="group" aria-label={label}>
        {legend}
        <ul className="hb" onPointerLeave={leave}>
          {labels.map((name, i) => (
            <li key={`${i}-${name}`} className={`hb-row ${on === i ? 'on' : ''}`} onPointerEnter={enter(i)} onClick={enter(i)}>
              <span className="hb-name" title={full[i]}>
                {name}
              </span>
              <span className="hb-track">
                {series.map((s) => (
                  <i key={s.name} className="hb-bar" style={{ width: `${((s.values[i] || 0) / top) * 100}%`, background: s.color }} />
                ))}
              </span>
              <span className="hb-val">{series.map((s) => format(s.values[i] || 0)).join(' · ')}</span>
              {on === i && <Tip title={full[i]} series={series} i={i} format={format} style={{ right: 0, bottom: 'calc(100% + 4px)' }} />}
            </li>
          ))}
        </ul>
      </div>
    )
  }

  const ticks = niceTicks(max, 4, integer)
  const top = ticks[ticks.length - 1] || 1
  // thưa nhãn trục dưới cho vừa bề rộng: mỗi nhãn cần ~7px / ký tự
  const longest = Math.max(1, ...labels.map((s) => String(s).length))
  const fit = w ? Math.max(1, Math.floor(w / (longest * 7 + 10))) : n
  const step = Math.max(1, Math.ceil(n / fit))
  // khung nổi ngay trên cột cao nhất của nhóm đang chọn; nhóm ở hai mép thì canh theo mép để không tràn khung
  const tipPos =
    on < 0
      ? null
      : {
          bottom: `calc(${(Math.max(0, ...series.map((s) => s.values[on] || 0)) / top) * 100}% + 6px)`,
          ...((on + 0.5) / n < 0.2
            ? { left: `${(on / n) * 100}%` }
            : (on + 0.5) / n > 0.8
              ? { right: `${((n - on - 1) / n) * 100}%` }
              : { left: `${((on + 0.5) / n) * 100}%`, transform: 'translateX(-50%)' }),
        }

  return (
    <div className="chart" role="group" aria-label={label}>
      {legend}
      <div className="bc" style={{ '--bc-h': `${height}px` }}>
        <div className="bc-y" aria-hidden="true">
          {[...ticks].reverse().map((t) => (
            <span key={t}>{format(t)}</span>
          ))}
        </div>
        <div className="bc-plot" ref={plot} onPointerLeave={leave}>
          {ticks.slice(1).map((t) => (
            <i key={t} className="bc-grid" style={{ bottom: `${(t / top) * 100}%` }} />
          ))}
          <div className="bc-cols">
            {labels.map((l, i) => (
              <div
                key={`${i}-${l}`}
                className={`bc-col ${on === i ? 'on' : ''}`}
                onPointerEnter={enter(i)}
                onClick={enter(i)}
                aria-label={`${full[i]}: ${series.map((s) => `${s.name} ${format(s.values[i] || 0)}`).join(', ')}`}
              >
                {series.map((s) => (
                  <i
                    key={s.name}
                    className={`bc-bar ${on >= 0 && on !== i ? 'chart-dim' : ''}`}
                    style={{ height: `${((s.values[i] || 0) / top) * 100}%`, background: s.color }}
                  />
                ))}
              </div>
            ))}
          </div>
          {on >= 0 && on < n && <Tip title={full[on]} series={series} i={on} format={format} style={tipPos} />}
        </div>
        <div className="bc-x" aria-hidden="true">
          {labels.map((l, i) => (
            <span key={`${i}-${l}`}>{i % step === 0 ? l : ''}</span>
          ))}
        </div>
      </div>
    </div>
  )
}
