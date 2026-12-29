// Bản đồ công trình (góp ý 19/11): mọi công trình là ghim giọt nước, màu theo việc cần làm:
// vàng: CTV đã chụp, chưa tới lúc chụp lại; xanh lá: cần chụp (quá hạn); xanh dương: công trình Dezon chưa CTV nào chụp;
// đỏ: hồ sơ mới xuất hiện (thời gian thực); navy: đang chọn / rê chuột. Ghim chỉ có hình, KHÔNG có chữ tên / mã bên cạnh
// (góp ý 30/11/2026): thông tin xem ở thẻ khi rê chuột / bấm; ghim to nhỏ theo mức phóng (pinScale). Ghim hồ sơ có khoá = id, ghim Dezon khoá = "dz" + id (trùng khoá thẻ trong danh sách).
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import L from 'leaflet'
import { stepWheelZoom } from '@/utils/wheelZoom'
import { addBasemap } from '@/utils/basemap'
import { VN_MAINLAND, VN_MAP_OPTIONS, lockVietnam } from '@/utils/vnBounds'
import 'leaflet/dist/leaflet.css'
import MapSearch from '@/components/MapSearch'
import { dezonTip, fillCover, stageLabel } from '@/utils/siteTip'
import { distM, distText, esc, hsId, isStale } from '@/utils/format'
import { ctvBadge, cusBadge } from './pins'

const VN_CENTER = [16.0, 106.2]
// Cỡ ghim theo mức phóng: xa thì nhỏ cho đỡ chồng, gần thì to dần. [mức phóng, tỉ lệ], giữa 2 mốc chia đều.
const SCALES = [
  [5, 0.42],
  [8, 0.55],
  [11, 0.72],
  [13, 0.88],
  [15, 1.05],
  [17, 1.25],
  [19, 1.45],
]
function pinScale(z) {
  if (z <= SCALES[0][0]) return SCALES[0][1]
  for (let i = 1; i < SCALES.length; i++) {
    const [z0, s0] = SCALES[i - 1]
    const [z1, s1] = SCALES[i]
    if (z <= z1) return s0 + ((s1 - s0) * (z - z0)) / (z1 - z0)
  }
  return SCALES.at(-1)[1]
}
const TEXT_FROM = 0.6 // ghim nhỏ hơn cỡ này: chữ CTV / SALE / KH trong ghim không đọc được, chỉ để chấm màu
const PIN_H = 38 // chiều cao ghim ở tỉ lệ 1 (thẻ mở ngay trên đầu ghim)

// Ghim định vị (vẽ bằng SVG, màu theo class qua currentColor)
const PIN =
  '<svg viewBox="0 0 32 42" width="30" height="40" aria-hidden="true">' +
  '<path d="M16 1.5C8.3 1.5 2 7.7 2 15.4 2 25.8 16 40.5 16 40.5S30 25.8 30 15.4C30 7.7 23.7 1.5 16 1.5z" fill="currentColor" stroke="rgba(0,0,0,.28)" stroke-width="1.4"/>' +
  '<circle cx="16" cy="15.4" r="6.2" fill="#fff"/></svg>'

// Kéo bản đồ khi mở thẻ: chừa góc trên trái cho bảng Lớp bản đồ đã thu gọn (cao ~44px + lề 12px), thẻ nằm trọn vùng trống
const PAD = [24, 24]
const PAD_TL = [24, 72]
const LEAVE_MS = 450 // rời ghim / thẻ: chờ chừng này mới đóng, đủ thời gian rê chuột từ ghim lên thẻ
/**
 * Gắn thẻ cho 1 ghim (góp ý 29/12/2026, thay slide 03/12/2026): rê chuột lên ghim là hiện thẻ ngay để lướt xem nhanh,
 * rời ghim / thẻ thì thẻ tự tắt; bấm ghim thì giữ thẻ, chỉ đóng khi bấm X / bấm ra ngoài bản đồ / bấm ghim khác.
 * st: { pinned } dùng chung cả bản đồ.
 * Thêm mk.showPop(giữ): mở thẻ từ ngoài (bấm ở danh sách, vẽ lại lớp ghim).
 */
function hoverPop(mk, html, opts, st) {
  mk.bindPopup(html, opts)
  mk.off('click', mk._openPopup, mk) // bỏ kiểu mặc định của Leaflet (bấm lần 2 thì tắt)
  const pop = mk.getPopup()
  let t = null
  const stop = () => clearTimeout(t)
  const show = (keep) => {
    stop()
    pop.options.autoPan = keep // mở do rê chuột: không kéo bản đồ (ghim chạy khỏi chuột)
    if (keep) {
      st.pinned = mk
      st.onPin?.() // bấm ghim: thu gọn bảng Lớp bản đồ để thẻ không bị che (góp ý 01/12/2026)
      // chừa đủ chỗ dưới các bảng nổi đang mở (vd hộp Công trình khách cao ~290px), không chỉ bảng Lớp bản đồ thu gọn
      const top = Math.max(PAD_TL[1], (st.floatH?.() || 0) + 12)
      pop.options.autoPanPaddingTopLeft = [PAD_TL[0], top]
    } else if (st.pinned && st.pinned !== mk) {
      st.pinned = null // rê sang ghim khác: thẻ đang giữ nhường chỗ
    }
    if (!mk.isPopupOpen()) mk.openPopup()
  }
  const leave = () => {
    stop()
    t = setTimeout(() => st.pinned !== mk && mk.closePopup(), LEAVE_MS)
  }
  mk.on('mouseover', () => {
    if (!mk.isPopupOpen()) show(false)
    else stop()
  })
  mk.on('mouseout', leave)
  mk.on('click', (e) => {
    L.DomEvent.stop(e)
    show(true)
  })
  mk.on('popupopen', () => {
    const el = pop.getElement()
    st.onOpen?.(mk, el) // ghi khoảng cách tới công trình khách (nếu đang chọn)
    if (el && !el.dataset.hover) {
      el.dataset.hover = '1'
      el.addEventListener('mouseenter', stop)
      el.addEventListener('mouseleave', leave)
    }
  })
  mk.on('popupclose', () => {
    stop()
    if (st.pinned === mk) st.pinned = null
  })
  mk.on('remove', stop)
  mk.showPop = show
  return mk
}

// Vẽ lại 1 lớp ghim (tự tải lại mỗi 15 giây, đổi lớp...): nhớ thẻ đang mở của lớp đó để mở lại, không tắt ngang khi đang xem
function openOf(marks, own, st) {
  for (const [k, mk] of marks) if (own(String(k)) && mk.isPopupOpen()) return { k, keep: st.pinned === mk }
  return null
}
function reopen(marks, o) {
  const mk = o && marks.get(o.k)
  if (mk?.showPop) mk.showPop(o.keep)
}
const isProj = (k) => !/^(ctv|kh)/.test(k) // ghim công trình (hồ sơ CTV + Dezon), vẽ chung 1 lớp gom cụm
const CLUSTER_UNTIL = 16 // từ mức phóng này hiện từng ghim, không gom cụm
const CELL = 64 // ô gom cụm (px màn hình)

function cssVar(name, fallback) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback
}

// Ranh giới 34 tỉnh: tải được thì dùng lại khi đổi trang; lỗi mạng / máy chủ thì không nhớ, lần mở bản đồ sau tải lại
let provincesGeo = null
function loadProvinces() {
  if (!provincesGeo) {
    const p = fetch('/api/v1/geo/provinces')
      .then((r) => (r.ok ? r.json() : null))
      .catch(() => null)
      .then((g) => {
        if (!g && provincesGeo === p) provincesGeo = null
        return g
      })
    provincesGeo = p
  }
  return provincesGeo
}

const FULL_ICON =
  '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
  '<path class="fs-in" d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/><path class="fs-out" d="M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5"/></svg>'

/** Nút toàn màn hình, nằm dưới nút + / − (góp ý 01/12/2026). */
const FullControl = L.Control.extend({
  options: { position: 'topright' },
  onAdd() {
    const box = L.DomUtil.create('div', 'leaflet-bar map-full')
    const b = L.DomUtil.create('button', '', box)
    b.type = 'button'
    b.innerHTML = FULL_ICON
    L.DomEvent.disableClickPropagation(box)
    L.DomEvent.on(b, 'click', () => this.options.onClick())
    this.btn = b
    this.setOn(false)
    return box
  },
  setOn(on) {
    const t = on ? 'Thoát toàn màn hình' : 'Xem toàn màn hình'
    this.btn.title = t
    this.btn.setAttribute('aria-label', t)
    this.btn.setAttribute('aria-pressed', String(on))
    this.btn.classList.toggle('on', on)
  },
})

/**
 * points: [{id, lat, lng, stage, last_at, cover_id, ...}]
 * pop(p): HTML thẻ khi bấm nhãn (có <img data-cover> thì tự tải ảnh). Link nội bộ: <a data-to="/đường/dẫn">.
 * active: id công trình đang rê chuột ở danh sách (nhãn đậm lên); onHover(id|null): rê chuột lên nhãn.
 * focus: { id, n } bay tới công trình và mở thẻ. fresh: Set id mới xuất hiện (thời gian thực).
 * search: tay cầm (useRef) để thanh tìm phía trên trang gọi search.current.find(chữ).
 * full, onFull(bật): bản đồ toàn màn hình. busy: đang tải dữ liệu theo bộ lọc mới (chờ xong mới canh khung).
 */
export default function SiteMap({ near, onPin, full = false, onFull, busy = false, points, provinces = [], selected, onProvince, fitKey, pop, staleDays = 30, active, onHover, focus, fresh, onPlace, onView, dezon = [], ctvPins, ctvPop, customers, cusPop, overlay, ageColors = false }) {
  const progRef = useRef(0) // > now: bản đồ đang di chuyển do máy (canh khung, bay tới ghim), không phải người dùng kéo
  const prog = useCallback(() => {
    progRef.current = Date.now() + 1500
  }, [])
  const viewCb = useRef(onView)
  const renderRef = useRef(() => {}) // vẽ lại ghim công trình theo khung đang xem (gom cụm)
  const cusLayer = useRef(null) // lớp khách hàng (ghim tròn đỏ chữ KH)
  const ctvLayer = useRef(null) // lớp cộng tác viên (ghim tròn chữ CTV / SALE, nằm trên ghim công trình)
  const el = useRef(null)
  const map = useRef(null)
  const pins = useRef(null)
  const marks = useRef(new Map()) // khoá ghim (id công trình, dz.., ctv.., kh..) -> marker
  const anchor = useRef([0, -PIN_H]) // điểm neo thẻ, mọi ghim dùng chung: đổi theo cỡ ghim
  const st = useRef({ pinned: null }) // thẻ đang được giữ mở (bấm ghim), xem hoverPop
  const areas = useRef(null)
  const fitted = useRef(null)
  const onProv = useRef(onProvince)
  const hover = useRef(onHover)
  const fullCtl = useRef(null)
  const toggleFull = useRef(null)
  const isFull = useRef(full)
  const floatRef = useRef(null) // khung các bảng nổi trên bản đồ (Lớp bản đồ, hộp tìm / Công trình khách)
  const nearRef = useRef(near) // công trình khách đang chọn (MapSearch): { name, lat, lng, radius }
  const ptsRef = useRef(points)
  /**
   * Góp ý a Tuấn 02/12/2026: rê chuột lên công trình / nhà thầu thì thẻ ghi cách công trình khách bao xa.
   * Thẻ công trình có nhà thầu: thêm công trình gần nhất của nhà thầu đó (trong các công trình đang hiện).
   */
  const addDist = (mk, el) => {
    const n = nearRef.current
    const body = el?.querySelector('.site-tip-body')
    if (!body) return
    body.querySelector('.site-tip-dist')?.remove()
    if (!n) return
    const at = mk.getLatLng()
    const d = distM(n.lat, n.lng, at.lat, at.lng)
    const row = document.createElement('div')
    row.className = 'site-tip-dist'
    let html = `Cách công trình khách <b>${distText(d)}</b>`
    const ck = mk.vtContractor
    if (ck) {
      let best = null
      for (const p of ptsRef.current || []) {
        if (p.contractor_key !== ck) continue
        const m = distM(n.lat, n.lng, p.lat, p.lng)
        if (!best || m < best.m) best = { m, p }
      }
      if (best && best.p.lat !== at.lat && best.m < d)
        html += `<small>Nhà thầu này có công trình gần khách nhất: <b>${distText(best.m)}</b> (${esc(best.p.address || hsId(best.p.id))})</small>`
    }
    row.innerHTML = html
    body.querySelector('.site-tip-top')?.after(row)
  }
  const [geo, setGeo] = useState(null)
  const navigate = useNavigate()
  const getMap = useCallback(() => map.current, [])

  useEffect(() => {
    onProv.current = onProvince
    hover.current = onHover
    toggleFull.current = () => onFull?.(!full)
    isFull.current = full
    st.current.onPin = onPin
    nearRef.current = near
    ptsRef.current = points
    st.current.onOpen = addDist
    st.current.floatH = () => floatRef.current?.offsetHeight || 0
    viewCb.current = onView
  })

  useEffect(() => {
    let dead = false
    loadProvinces().then((g) => !dead && setGeo(g))
    return () => {
      dead = true
    }
  }, [])

  useEffect(() => {
    const m = L.map(el.current, { zoomControl: false, maxZoom: 19, ...VN_MAP_OPTIONS }).setView(VN_CENTER, 6)
    lockVietnam(m)
    // Hoàng Sa, Trường Sa: nền Vietmap đã ghi đúng tên quần đảo, không vẽ thêm nhãn riêng (chữ đè lên nhau)
    L.control.zoom({ position: 'topright' }).addTo(m)
    fullCtl.current = new FullControl({ onClick: () => toggleFull.current?.() }).addTo(m)
    // mỗi lần cuộn chuột chỉ 1 mức zoom; cuộn thường thì trang cuộn (giữ Ctrl / bấm vào bản đồ / toàn màn hình mới phóng)
    const unWheel = stepWheelZoom(m, { gesture: true, active: () => isFull.current })
    // Nền Vietmap vector như maps.vietmap.vn (không vẽ được thì ô ảnh), xem utils/basemap.js
    const unBase = addBasemap(m, { extra: 'Ranh giới: OCHA/HDX' })
    const pane = m.createPane('areas')
    pane.style.zIndex = 350
    const zoom = () => {
      pane.style.opacity = m.getZoom() >= 10 ? '0.06' : m.getZoom() >= 8 ? '0.4' : '1' // phóng gần: gần như ẩn lớp tô tỉnh, giữ màu nền
      size(m.getZoom())
    }
    // cỡ ghim đổi ngay khi bắt đầu phóng (cùng nhịp với bản đồ), điểm neo thẻ đổi theo
    const size = (z) => {
      const k = pinScale(z)
      el.current?.style.setProperty('--pin', k.toFixed(3))
      el.current?.classList.toggle('pin-dot', k < TEXT_FROM)
      anchor.current[1] = -Math.round(PIN_H * k)
    }
    m.on('zoomanim', (e) => size(e.zoom))
    m.on('zoomend', zoom)
    zoom()
    areas.current = L.layerGroup().addTo(m)
    pins.current = L.layerGroup().addTo(m)
    cusLayer.current = L.layerGroup().addTo(m)
    ctvLayer.current = L.layerGroup().addTo(m)
    map.current = m
    // Link trong thẻ: chuyển trang trong app (không tải lại cả trang)
    const onClick = (e) => {
      const a = e.target.closest('[data-to]')
      if (a) {
        e.preventDefault()
        if (a.dataset.new) {
          window.open(a.dataset.to, '_blank', 'noopener')
          return
        }
        // đổi bộ lọc ngay trên bản đồ (vd Công trình của CTV): đóng thẻ, không thì thẻ cũ mở lại che bản đồ
        if (new URL(a.dataset.to, location.origin).pathname === location.pathname) m.closePopup()
        navigate(a.dataset.to)
      }
    }
    // Khung đang xem (nút "Tìm trong khu vực này", slide 85) + vẽ lại ghim trong khung (gom cụm)
    m.on('moveend', () => {
      renderRef.current()
      const b = m.getBounds()
      viewCb.current?.({ s: b.getSouth(), w: b.getWest(), n: b.getNorth(), e: b.getEast() }, Date.now() > progRef.current)
    })
    m.on('popupopen', () => (progRef.current = Date.now() + 1200)) // mở thẻ tự kéo bản đồ: không tính là người dùng kéo
    const node = el.current
    node.addEventListener('click', onClick)
    return () => {
      unWheel()
      unBase()
      node.removeEventListener('click', onClick)
      m.remove()
    }
  }, [navigate])

  useEffect(() => {
    fullCtl.current?.setOn(full)
    map.current?.invalidateSize({ pan: false }) // khung đổi cỡ: vẽ lại cho kín (cửa sổ đổi cỡ thì Leaflet tự lo)
  }, [full])

  const count = useMemo(() => Object.fromEntries(provinces.map((p) => [p.code, p])), [provinces])

  // Ranh giới tỉnh: tô theo số công trình, tỉnh đang chọn viền đậm
  useEffect(() => {
    const g = areas.current
    if (!g || !geo) return
    g.clearLayers()
    const maxN = Math.max(1, ...provinces.map((p) => p.total))
    const amber = cssVar('--amber', '#f5b301')
    const line = cssVar('--navy-3', '#1d3a66')
    const layer = L.geoJSON(geo, {
      pane: 'areas',
      style: (ft) => {
        const n = count[ft.properties.code]?.total || 0
        const on = ft.properties.code === selected
        return { color: on ? amber : line, weight: on ? 2.5 : 0.8, opacity: on ? 1 : 0.45, fillColor: amber, fillOpacity: n ? 0.06 + 0.24 * (n / maxN) : 0.01 }
      },
      onEachFeature: (ft, lyr) => {
        const p = count[ft.properties.code]
        lyr.bindTooltip(`<b>${esc(ft.properties.name)}</b> · <span class="mono">${p?.total || 0}</span> công trình`, {
          sticky: true,
          direction: 'top',
          className: 'prov-tip',
        })
        lyr.on('click', () => onProv.current?.(ft.properties.code))
      },
    })
    layer.addTo(g)
  }, [geo, provinces, count, selected])

  // Chọn tỉnh: phóng tới tỉnh đó 1 lần (tách khỏi phần tô màu: tự tải lại mỗi 15 giây không kéo bản đồ về khung tỉnh)
  useEffect(() => {
    const ft = selected && geo?.features?.find((x) => x.properties.code === selected)
    if (ft) {
      prog()
      map.current?.fitBounds(L.geoJSON(ft).getBounds(), { padding: [20, 20] })
    }
  }, [geo, selected, prog])

  // Ghim công trình (hồ sơ CTV + Dezon), góp ý slide 93 (12/12/2026): trước đây vẽ riêng 561 ghim chồng lên nhau, mỗi lần
  // đổi lọc dựng lại hết (~0,7 giây). Giờ: chỉ vẽ ghim trong khung đang xem (+ viền), gần nhau thì gom 1 cụm có số đếm
  // (bấm cụm: phóng tới), phóng gần (từ mức 16) thì hiện từng ghim. Nội dung thẻ chỉ dựng khi bấm mở.
  const pool = useMemo(
    () => [...points.map((p) => ({ key: p.id, p })), ...dezon.map((d) => ({ key: `dz${d.id}`, p: d, dz: true }))],
    [points, dezon],
  )
  const poolRef = useRef(pool)
  const iconOf = (it) => {
    const p = it.p
    if (it.dz) return `<span class="site-pin dz" role="img" aria-label="${esc(p.contractor || 'Dezon')}">${PIN}</span>`
    // bản free (ageColors, góp ý 23/11/2026): vàng trong staleDays ngày, xanh lá quá staleDays, xanh dương quá 2 lần (2 tháng)
    const old = ageColors && isStale(p.last_at || p.at, staleDays * 2)
    const wait = p.status === 'cho_duyet' // chưa duyệt: ghim viền đứt + chấm tối (góp ý 01/12/2026)
    const cls = ['site-pin', old ? 'old' : isStale(p.last_at || p.at, staleDays) ? 'stale' : '', fresh?.has(p.id) ? 'new' : '', wait ? 'wait' : '', active === p.id ? 'on' : ''].join(' ')
    return `<span class="${cls}" role="img" aria-label="${hsId(p.id)} ${esc(stageLabel(p.stage))}${wait ? ' · Chờ duyệt' : ''}">${PIN}</span>`
  }
  const single = (it) => {
    const p = it.p
    const icon = L.divIcon({ className: 'site-pin-icon', html: iconOf(it), iconSize: null, popupAnchor: anchor.current })
    const mk = L.marker([p.lat, p.lng], { icon, riseOnHover: true, keyboard: false, zIndexOffset: it.dz ? -500 : 0 })
    const opts = { className: 'site-pop', minWidth: 260, maxWidth: 260, autoPanPadding: PAD, autoPanPaddingTopLeft: PAD_TL }
    if (it.dz) {
      const name = Object.fromEntries(provinces.map((x) => [x.code, x.name]))
      hoverPop(mk, () => dezonTip(p, { prov: name[p.province] }), opts, st.current)
    } else {
      mk.vtContractor = p.contractor_key || ''
      if (pop) {
        hoverPop(mk, () => pop(p), opts, st.current)
        if (p.cover_id) mk.on('popupopen', (e) => fillCover(e.popup.getElement(), p.cover_id))
      }
    }
    mk.on('mouseover', () => hover.current?.(it.key))
    mk.on('mouseout', () => hover.current?.(null))
    return mk
  }
  const rendered = useRef(new Map()) // khoá đang vẽ (id ghim / "c:..." cụm) -> marker
  useEffect(() => {
    const m = map.current
    const g = pins.current
    if (!m || !g) return
    const was = openOf(marks.current, isProj, st.current)
    // dữ liệu / lọc đổi: dựng lại từ đầu
    g.clearLayers()
    rendered.current = new Map()
    for (const k of [...marks.current.keys()]) if (isProj(String(k))) marks.current.delete(k)
    poolRef.current = pool
    const render = () => {
      const z = m.getZoom()
      const bounds = m.getBounds().pad(0.35)
      const inView = poolRef.current.filter((it) => bounds.contains([it.p.lat, it.p.lng]))
      const want = new Map() // khoá -> { it } | { members }
      if (z >= CLUSTER_UNTIL || inView.length <= 60) {
        for (const it of inView) want.set(it.key, { it })
      } else {
        const cells = new Map()
        for (const it of inView) {
          const pt = m.project([it.p.lat, it.p.lng], z)
          const ck = `${Math.floor(pt.x / CELL)}:${Math.floor(pt.y / CELL)}`
          const c = cells.get(ck) || []
          c.push(it)
          cells.set(ck, c)
        }
        for (const [ck, ms] of cells) {
          if (ms.length === 1) want.set(ms[0].key, { it: ms[0] })
          else want.set(`c:${z}:${ck}:${ms.length}:${ms[0].key}`, { members: ms })
        }
      }
      // bỏ ghim / cụm không còn (giữ ghim đang mở thẻ)
      for (const [k, mk] of rendered.current) {
        if (want.has(k) || mk.isPopupOpen?.()) continue
        g.removeLayer(mk)
        rendered.current.delete(k)
        marks.current.delete(k)
      }
      for (const [k, w] of want) {
        if (rendered.current.has(k)) continue
        let mk
        if (w.it) {
          mk = single(w.it)
          marks.current.set(k, mk)
        } else {
          const n = w.members.length
          const stale = w.members.filter((it) => !it.dz && isStale(it.p.last_at || it.p.at, staleDays)).length
          const lat = w.members.reduce((s, it) => s + it.p.lat, 0) / n
          const lng = w.members.reduce((s, it) => s + it.p.lng, 0) / n
          const sz = n >= 100 ? 46 : n >= 20 ? 40 : 34
          mk = L.marker([lat, lng], {
            icon: L.divIcon({
              className: 'cl-icon',
              html: `<span class="cl ${stale * 2 > n ? 'stale' : ''}" style="width:${sz}px;height:${sz}px" role="img" aria-label="${n} công trình, bấm để phóng tới">${n}</span>`,
              iconSize: [sz, sz],
              iconAnchor: [sz / 2, sz / 2],
            }),
            keyboard: false,
            zIndexOffset: 200,
            title: `${n} công trình${stale ? ` · ${stale} cần chụp` : ''}`,
          })
          mk.on('click', (e) => {
            L.DomEvent.stop(e)
            prog()
            m.fitBounds(L.latLngBounds(w.members.map((it) => [it.p.lat, it.p.lng])), { padding: [48, 48], maxZoom: Math.max(m.getZoom() + 2, CLUSTER_UNTIL) })
          })
        }
        mk.addTo(g)
        rendered.current.set(k, mk)
      }
    }
    renderRef.current = render
    render()
    reopen(marks.current, was)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pool, fresh?.size])

  // Canh khung theo công trình của bộ lọc mới: chờ tải xong (busy), không thì canh nhầm theo công trình của bộ lọc cũ
  useEffect(() => {
    const m = map.current
    if (selected) fitted.current = undefined // đang canh theo tỉnh: bỏ chọn tỉnh thì canh lại theo công trình
    if (!m || busy || selected || near || fitted.current === fitKey) return // đã canh theo tỉnh / quanh địa điểm / với bộ lọc này
    const first = fitted.current === null
    fitted.current = fitKey
    prog()
    if (points.length) m.fitBounds(points.map((p) => [p.lat, p.lng]), { padding: [40, 40], maxZoom: 14 })
    else if (first) m.fitBounds(VN_MAINLAND) // bộ lọc không có công trình nào có ghim: giữ nguyên chỗ đang xem
  }, [fitKey, points, busy, selected, near, prog])

  // Cộng tác viên (bộ icon 23/11/2026): ghim tròn chữ CTV cam (đặc: tích cực, viền: đã đăng ký), SALE tím (CTV kinh doanh).
  // Nằm trên ghim công trình và khách hàng.
  useEffect(() => {
    const g = ctvLayer.current
    if (!g) return
    const own = (k) => k.startsWith('ctv')
    const was = openOf(marks.current, own, st.current)
    g.clearLayers()
    for (const k of [...marks.current.keys()]) if (own(String(k))) marks.current.delete(k)
    for (const c of ctvPins || []) {
      if (c.lat == null || c.lng == null) continue
      const cls = ['ctv-pin mk-pin', c.type === 'sales' ? 'sales' : '', c.status === 'active' ? 'solid' : '', c.approx ? 'approx' : ''].join(' ')
      const icon = L.divIcon({
        className: 'site-pin-icon',
        html: `<span class="${cls}" role="img" aria-label="${esc(c.name)}">${ctvBadge(c)}</span>`,
        iconSize: null,
        popupAnchor: anchor.current,
      })
      const key = `ctv${c.id}`
      const mk = L.marker([c.lat, c.lng], { icon, riseOnHover: true, keyboard: false, zIndexOffset: c.status === 'active' ? 1100 : 1000 })
      if (ctvPop) hoverPop(mk, ctvPop(c), { className: 'site-pop', minWidth: 260, maxWidth: 280, autoPanPadding: PAD, autoPanPaddingTopLeft: PAD_TL }, st.current)
      mk.on('mouseover', () => hover.current?.(key))
      mk.on('mouseout', () => hover.current?.(null))
      mk.addTo(g)
      marks.current.set(key, mk)
    }
    reopen(marks.current, was)
  }, [ctvPins, ctvPop])

  // Khách hàng: ghim tròn chữ KH đỏ (dưới ghim CTV, trên ghim công trình)
  useEffect(() => {
    const g = cusLayer.current
    if (!g) return
    const own = (k) => k.startsWith('kh')
    const was = openOf(marks.current, own, st.current)
    g.clearLayers()
    for (const k of [...marks.current.keys()]) if (own(String(k))) marks.current.delete(k)
    for (const k of customers || []) {
      if (k.lat == null || k.lng == null) continue
      const icon = L.divIcon({
        className: 'site-pin-icon',
        html: `<span class="cus-pin mk-pin" role="img" aria-label="${esc(k.name)}">${cusBadge()}</span>`,
        iconSize: null,
        popupAnchor: anchor.current,
      })
      const key = `kh${k.id}`
      const mk = L.marker([k.lat, k.lng], { icon, riseOnHover: true, keyboard: false, zIndexOffset: 500 })
      if (cusPop) hoverPop(mk, cusPop(k), { className: 'site-pop', minWidth: 240, maxWidth: 280, autoPanPadding: PAD, autoPanPaddingTopLeft: PAD_TL }, st.current)
      mk.on('mouseover', () => hover.current?.(key))
      mk.on('mouseout', () => hover.current?.(null))
      mk.addTo(g)
      marks.current.set(key, mk)
    }
    reopen(marks.current, was)
  }, [customers, cusPop])

  // Rê chuột ở danh sách: nhãn tương ứng đậm lên, nổi lên trên
  useEffect(() => {
    for (const [id, mk] of marks.current) {
      const on = id === active
      mk.getElement()?.querySelector('.site-pin, .ctv-pin, .cus-pin')?.classList.toggle('on', on)
      if (String(id).startsWith('ctv')) mk.setZIndexOffset(on ? 1500 : 1000)
      else if (String(id).startsWith('kh')) mk.setZIndexOffset(on ? 1500 : 500)
      else mk.setZIndexOffset(on ? 1000 : 0)
    }
  }, [active, points, ctvPins, customers])

  // Bấm "Xem trên bản đồ": bay tới, mở thẻ
  useEffect(() => {
    if (!focus || !map.current) return
    let mk = marks.current.get(focus.id)
    if (!mk) {
      // ghim đang nằm trong cụm / ngoài khung: phóng tới rồi vẽ lại để có ghim riêng
      const it = poolRef.current.find((x) => x.key === focus.id)
      if (!it) return
      prog()
      map.current.setView([it.p.lat, it.p.lng], Math.max(map.current.getZoom(), CLUSTER_UNTIL), { animate: false })
      renderRef.current()
      mk = marks.current.get(focus.id)
      if (!mk) return
    } else {
      prog()
      map.current.setView(mk.getLatLng(), Math.max(map.current.getZoom(), CLUSTER_UNTIL))
    }
    if (mk.showPop) mk.showPop(true) // giữ thẻ mở tới khi bấm X / bấm ra ngoài
    else mk.openPopup()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [focus])

  return (
    <div className="site-map-wrap">
      <div ref={el} className="site-map" role="region" aria-label="Bản đồ công trình" />
      {/* 2 bảng nổi xếp cạnh nhau, thiếu chỗ thì xuống dòng: không đè lên nhau (góp ý 01/12/2026) */}
      <div className="map-float" ref={floatRef}>
        {overlay}
        <MapSearch getMap={getMap} points={points} staleDays={staleDays} place={near} onPlace={onPlace} prog={prog} />
      </div>
    </div>
  )
}
