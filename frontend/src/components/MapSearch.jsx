// Công trình khách trên bản đồ (góp ý a Tuấn 02/12/2026): điểm đang chọn vẽ ghim đỏ hình nhà + vòng bán kính.
// Từ 12/12/2026 (slide 86, 97) điểm và bán kính do trang giữ (ô tìm có gợi ý, chip Bán kính, Gần tôi); ở đây chỉ vẽ,
// đếm công trình trong vòng và cho chấm vị trí bằng chuột phải / giữ lâu lên bản đồ.
import { useEffect, useRef, useState } from 'react'
import L from 'leaflet'
import mapApi from '@/api/mapApi'
import { esc, isStale } from '@/utils/format'
import Icon from '@/components/ui/Icon'

const km = (m) => (m >= 1000 ? `${m / 1000} km` : `${m} m`)
// ghim công trình khách: giọt nước đỏ, hình ngôi nhà trắng
const HOME_PIN =
  '<svg viewBox="0 0 32 42" width="34" height="45" aria-hidden="true">' +
  '<path d="M16 1.5C8.3 1.5 2 7.7 2 15.4 2 25.8 16 40.5 16 40.5S30 25.8 30 15.4C30 7.7 23.7 1.5 16 1.5z" fill="#dc2626" stroke="#fff" stroke-width="1.6"/>' +
  '<path d="M9.5 15.6 16 9.8l6.5 5.8M11.6 14v6.6h8.8V14" fill="none" stroke="#fff" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"/></svg>'

/** getMap(): bản đồ Leaflet; place: { name, lat, lng, radius } | null; onPlace(p | null); points (đếm trong vòng);
 *  prog(): báo SiteMap lần di chuyển kế tiếp do máy (không phải người dùng kéo). */
export default function MapSearch({ getMap, points, staleDays, place, onPlace, prog }) {
  const [map, setMap] = useState(null) // có sau khi SiteMap tạo xong bản đồ
  const [open, setOpen] = useState(false) // hộp mặc định thu gọn cho bản đồ thoáng (góp ý 29/12/2026)
  const layer = useRef(null)
  const cur = useRef(place)
  const onPick = useRef(onPlace)
  useEffect(() => {
    cur.current = place
    onPick.current = onPlace
  })
  const radius = place?.radius || 1000

  // Vẽ vòng + phóng tới (chỉ khi đổi điểm / bán kính)
  useEffect(() => {
    const m = getMap()
    if (!m) return
    layer.current?.remove()
    layer.current = null
    if (!place) return
    const g = L.layerGroup().addTo(m)
    const c = L.circle([place.lat, place.lng], { radius, color: '#2563eb', weight: 2, fillColor: '#2563eb', fillOpacity: 0.06, interactive: false })
    c.addTo(g)
    L.marker([place.lat, place.lng], {
      icon: L.divIcon({ className: 'home-pin', html: HOME_PIN, iconSize: [34, 45], iconAnchor: [17, 44], tooltipAnchor: [0, -40] }),
      keyboard: false,
      zIndexOffset: 2000,
    })
      .bindTooltip(`<b>Công trình khách</b><br>${esc(place.name)}`, { direction: 'top', className: 'home-tip' })
      .addTo(g)
    layer.current = g
    prog?.()
    m.fitBounds(c.getBounds(), { padding: [24, 24] })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [place?.lat, place?.lng, radius, getMap, map])

  useEffect(() => () => layer.current?.remove(), [])

  // bản đồ tạo sau ô này (effect của SiteMap chạy sau effect con): chờ tới khi getMap() có
  useEffect(() => {
    if (map) return
    const t = setInterval(() => {
      const m = getMap()
      if (m) setMap(m)
    }, 200)
    return () => clearInterval(t)
  }, [map, getMap])

  // Chuột phải / giữ lâu trên bản đồ: "Đặt làm công trình khách" tại điểm đó
  useEffect(() => {
    if (!map) return
    const pick = async (lat, lng) => {
      onPick.current?.({ name: `Điểm chấm trên bản đồ (${lat.toFixed(5)}, ${lng.toFixed(5)})`, lat, lng })
      try {
        const d = (await mapApi.searchPlace(`${lat.toFixed(6)}, ${lng.toFixed(6)}`))?.data || {}
        const p = d.places?.[0]
        const c = cur.current
        if (p?.name && !p.name.startsWith('Toạ độ') && c && c.lat === lat && c.lng === lng) onPick.current?.({ name: p.name, lat, lng })
      } catch {
        /* không tra được địa chỉ: giữ tên toạ độ */
      }
    }
    const onMenu = (e) => {
      const { lat, lng } = e.latlng
      const box = document.createElement('div')
      box.className = 'pick-box'
      const b = document.createElement('button')
      b.type = 'button'
      b.className = 'btn btn-primary btn-sm'
      b.textContent = 'Đặt làm công trình khách'
      const small = document.createElement('small')
      small.className = 'muted d-block'
      small.textContent = `${lat.toFixed(6)}, ${lng.toFixed(6)}`
      box.append(b, small)
      const pop = L.popup({ className: 'pick-pop', closeButton: false, offset: [0, -4] }).setLatLng(e.latlng).setContent(box).openOn(map)
      b.addEventListener('click', () => {
        map.closePopup(pop)
        pick(lat, lng)
      })
    }
    map.on('contextmenu', onMenu)
    return () => map.off('contextmenu', onMenu)
  }, [map])

  if (!place) return null
  let count = 0
  let stale = 0
  const at = L.latLng(place.lat, place.lng)
  for (const p of points) {
    if (at.distanceTo([p.lat, p.lng]) <= radius) {
      count++
      if (p.last_at && isStale(p.last_at, staleDays)) stale++
    }
  }
  if (!open)
    return (
      <div className="map-search headless" onClick={(e) => e.stopPropagation()}>
        <button type="button" className="map-search-chip" aria-expanded="false" title={place.name} onClick={() => setOpen(true)}>
          Công trình khách · <b>{count}</b>
          <Icon name="down" size={14} />
        </button>
      </div>
    )
  return (
    <div className="map-search headless" onClick={(e) => e.stopPropagation()}>
      <div className="map-search-pop">
        <div className="map-search-box">
          <span className="map-search-acts">
            <button type="button" className="map-search-x" aria-label="Thu gọn" aria-expanded="true" onClick={() => setOpen(false)}>
              <Icon name="minus" size={14} />
            </button>
            <button type="button" className="map-search-x" aria-label="Bỏ lọc quanh địa điểm" onClick={() => onPlace(null)}>
              ✕
            </button>
          </span>
          <div className="map-search-group">Công trình khách</div>
          <div className="map-search-name">{place.name}</div>
          <div className="map-search-count">
            Trong {km(radius)}: <b>{count}</b> công trình
            {stale > 0 && (
              <>
                {' '}
                · <b className="text-ok">{stale}</b> cần cập nhật
              </>
            )}
          </div>
          <small className="muted d-block">Đổi bán kính ở ô Bán kính. Sai vị trí: chuột phải lên bản đồ để chấm lại.</small>
        </div>
      </div>
    </div>
  )
}
