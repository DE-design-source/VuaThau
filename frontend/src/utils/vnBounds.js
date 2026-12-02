// Giới hạn bản đồ trong lãnh thổ Việt Nam (góp ý 30/11/2026): khung nhìn luôn nằm gọn trong Việt Nam (gồm Hoàng Sa,
// Trường Sa), không thu nhỏ / kéo ra ngoài được; nền chỉ ghi tên địa danh trong nước. Dùng cho bản đồ Leaflet.

/** Đất liền: khung thấy trọn cả nước. */
export const VN_MAINLAND = [
  [8.3, 102.1],
  [23.4, 109.6],
]
/** Lãnh thổ gồm cả Hoàng Sa, Trường Sa: giới hạn kéo và thu nhỏ. */
const VN_ALL = [
  [6.0, 101.6],
  [23.9, 117.8],
]

/** Tuỳ chọn L.map đi kèm lockVietnam: mức phóng lẻ để thu nhỏ vừa khít lãnh thổ, chạm biên là dừng. */
export const VN_MAP_OPTIONS = { zoomSnap: 0.25, zoomDelta: 1, maxBoundsViscosity: 1 }

/** Gắn vào map Leaflet (sau setView). minZoom: mức thu nhỏ tối thiểu riêng của trang (vd bản đồ quy hoạch), nếu cao hơn. */
export function lockVietnam(m, minZoom = 0) {
  m.setMaxBounds(VN_ALL)
  const fit = () => {
    const size = m.getSize()
    if (size.x && size.y) m.setMinZoom(Math.max(minZoom, m.getBoundsZoom(VN_ALL, true)))
  }
  fit()
  m.on('resize', fit) // đổi cỡ màn hình: tính lại
}

const rect = (w, s, e, n) => [[[w, s], [e, s], [e, n], [w, n], [w, s]]] // prettier-ignore
/** Hoàng Sa, Trường Sa: khung chữ nhật (đảo nhỏ, không cần nét bờ). */
const ISLANDS = [rect(111, 15.6, 113.2, 17.3), rect(111.4, 6.8, 117.4, 12)]

/** Ranh giới tỉnh rút gọn (bỏ đảo lẻ, bỏ bớt điểm sát nhau): lọc nhãn bằng ranh giới đủ 44 nghìn điểm làm bản đồ treo. */
function outline(geo) {
  const out = []
  for (const f of geo?.features || []) {
    for (const poly of f.geometry.type === 'Polygon' ? [f.geometry.coordinates] : f.geometry.coordinates) {
      const ring = []
      for (const p of poly[0]) {
        const q = ring.at(-1)
        if (!q || Math.hypot(p[0] - q[0], p[1] - q[1]) > 0.04) ring.push(p)
      }
      if (ring.length < 5) continue // đảo lẻ
      out.push([[...ring, ring[0]]])
    }
  }
  return out
}

/** Nền vector OpenFreeMap (gl: bản đồ MapLibre): bỏ tên địa danh nước ngoài, tên biển ghi tiếng Việt. geo: ranh giới 34 tỉnh. */
export function onlyVietnamLabels(gl, geo) {
  const inside = { type: 'MultiPolygon', coordinates: [...outline(geo), ...ISLANDS] }
  for (const l of gl.getStyle()?.layers || []) {
    if (l.type !== 'symbol') continue
    if (l['source-layer'] === 'water_name') gl.setLayoutProperty(l.id, 'text-field', ['coalesce', ['get', 'name:vi'], ['get', 'name']])
    else if (['place', 'aerodrome_label', 'poi'].includes(l['source-layer']) && inside.coordinates.length > ISLANDS.length)
      gl.setFilter(l.id, l.filter ? ['all', l.filter, ['within', inside]] : ['within', inside])
  }
}

/** Hoàng Sa, Trường Sa: nền bản đồ chỉ ghi "Biển Đông", 2 quần đảo không có tên (góp ý 01/12/2026) -> tự thêm 1 lớp nhãn.
 *  Cùng vị trí và chữ với app (lib/vn_map.dart, vnIslandLabels). */
export const VN_ISLAND_LABELS = [
  { at: [16.45, 112.1], text: 'QĐ. Hoàng Sa<br>(Việt Nam)' },
  { at: [9.9, 114.3], text: 'QĐ. Trường Sa<br>(Việt Nam)' },
]

/** Thêm nhãn 2 quần đảo lên bản đồ Leaflet (L: thư viện leaflet). Nhãn không bấm được, nằm dưới ghim. */
export function addIslandLabels(L, m) {
  const pane = m.createPane('vn-islands')
  pane.style.zIndex = 380 // trên lớp tô tỉnh (350), dưới ghim (600)
  pane.style.pointerEvents = 'none'
  for (const { at, text } of VN_ISLAND_LABELS)
    L.marker(at, {
      pane: 'vn-islands',
      interactive: false,
      keyboard: false,
      icon: L.divIcon({ className: 'vn-island', html: `<span>${text}</span>`, iconSize: null }),
    }).addTo(m)
}
