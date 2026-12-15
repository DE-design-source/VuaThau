// Tìm địa điểm trên bản đồ: địa chỉ (vd "123 Lê Lợi, Huế") -> chọn kết quả -> bản đồ phóng tới đó,
// vẽ vòng bán kính và đếm bao nhiêu công trình trong vòng (bao nhiêu cái cần cập nhật).
// Có `handle` (useRef): thanh tìm phía trên trang gọi handle.current.find(chữ); ở đây chỉ hiện kết quả nổi trên bản đồ.
// Không có `handle`: tự có ô nhập riêng.
// Công trình khách (góp ý a Tuấn 02/12/2026): điểm đang chọn là "công trình khách" (ghim đỏ hình nhà). Định vị chính xác:
// dán toạ độ / link Google Maps vào ô tìm (máy chủ đọc), hoặc chuột phải (giữ lâu trên điện thoại) lên bản đồ ->
// "Đặt làm công trình khách". Rê chuột lên công trình / nhà thầu: thẻ ghi cách công trình khách bao xa (SiteMap).
import { useEffect, useImperativeHandle, useRef, useState } from 'react'
import L from 'leaflet'
import mapApi from '@/api/mapApi'
import { Icon, Select } from '@/components/ui'
import { esc, isStale } from '@/utils/format'

const RADII = [500, 1000, 2000, 5000]
const km = (m) => (m >= 1000 ? `${m / 1000} km` : `${m} m`)
// ghim công trình khách: giọt nước đỏ, hình ngôi nhà trắng
const HOME_PIN =
  '<svg viewBox="0 0 32 42" width="34" height="45" aria-hidden="true">' +
  '<path d="M16 1.5C8.3 1.5 2 7.7 2 15.4 2 25.8 16 40.5 16 40.5S30 25.8 30 15.4C30 7.7 23.7 1.5 16 1.5z" fill="#dc2626" stroke="#fff" stroke-width="1.6"/>' +
  '<path d="M9.5 15.6 16 9.8l6.5 5.8M11.6 14v6.6h8.8V14" fill="none" stroke="#fff" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"/></svg>'

/** getMap(): bản đồ Leaflet; points: [{lat, lng, last_at?}]; staleDays: quá bấy nhiêu ngày là cần cập nhật.
 *  initial: vị trí đang chọn lúc rời trang (bấm Lùi về). onPlaceOff(): vừa bỏ vị trí có được từ ô tìm.
 *  onPlace({ name, lat, lng, radius } | null): vị trí đang chọn (trang lọc danh sách công trình quanh vị trí). */
export default function MapSearch({ getMap, points, staleDays, handle, onPlace, onPlaceOff, initial }) {
  const [q, setQ] = useState('')
  const [res, setRes] = useState(null) // null: chưa tìm; { sites, places }
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [place, setPlace] = useState(initial || null) // {name, lat, lng, picked: chấm tay trên bản đồ}
  const [radius, setRadius] = useState(initial?.radius || 1000)
  const [map, setMap] = useState(null) // có sau khi SiteMap tạo xong bản đồ
  const layer = useRef(null)

  // Vẽ vòng tìm + phóng tới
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
    m.fitBounds(c.getBounds(), { padding: [24, 24] })
  }, [place, radius, getMap, map])

  useEffect(() => () => layer.current?.remove(), [])

  // Chuột phải / giữ lâu trên bản đồ: "Đặt làm công trình khách" tại điểm đó. Bản đồ tạo sau ô này (effect của SiteMap
  // chạy sau effect con) nên chờ tới khi getMap() có.
  useEffect(() => {
    if (map) return
    const t = setInterval(() => {
      const m = getMap()
      if (m) setMap(m)
    }, 200)
    return () => clearInterval(t)
  }, [map, getMap])
  useEffect(() => {
    if (!map) return
    // điểm chấm tay: đặt ngay, tên lấy sau (máy chủ tra địa chỉ của toạ độ)
    const pick = async (lat, lng) => {
      const name = `Điểm chấm trên bản đồ (${lat.toFixed(5)}, ${lng.toFixed(5)})`
      setRes(null)
      setErr('')
      setPlace({ name, lat, lng, picked: true })
      try {
        const d = (await mapApi.searchPlace(`${lat.toFixed(6)}, ${lng.toFixed(6)}`))?.data || {}
        const p = d.places?.[0]
        if (p?.name && !p.name.startsWith('Toạ độ')) setPlace((cur) => (cur && cur.lat === lat && cur.lng === lng ? { ...cur, name: p.name } : cur))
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

  // Báo trang: vị trí + bán kính đang chọn
  useEffect(() => {
    onPlace?.(place ? { ...place, radius } : null)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [place, radius])

  const clear = () => {
    if (place && !place.picked) onPlaceOff?.()
    setPlace(null)
    setRes(null)
    setErr('')
    setQ('')
  }

  const run = async (text) => {
    const s = (text || '').trim()
    if (s.length < 3) return
    setBusy(true)
    setErr('')
    setPlace(null)
    try {
      const d = (await mapApi.searchPlace(s))?.data || {} // axiosClient trả phong bì { success, data }
      const sites = (d.sites || []).map((x) => ({ name: x.contractor || x.address || `Công trình #${x.id}`, sub: x.contractor ? x.address : '', lat: x.lat, lng: x.lng, site: true }))
      const places = d.places || []
      setRes({ sites, places })
      if (sites.length + places.length === 1) setPlace(sites[0] || places[0])
    } catch (ex) {
      setErr(ex.message)
    } finally {
      setBusy(false)
    }
  }

  // Thanh tìm phía trên trang gọi find(chữ) (chữ trống: xoá kết quả)
  useImperativeHandle(handle, () => ({ find: (s) => ((s || '').trim() ? run(s) : clear()), clear }))

  let count = 0
  let stale = 0
  if (place) {
    const at = L.latLng(place.lat, place.lng)
    for (const p of points) {
      if (at.distanceTo([p.lat, p.lng]) <= radius) {
        count++
        if (p.last_at && isStale(p.last_at, staleDays)) stale++
      }
    }
  }

  const close = (
    <button type="button" className="map-search-x" aria-label="Đóng" onClick={clear}>
      ✕
    </button>
  )

  return (
    <div className={`map-search ${handle ? 'headless' : ''}`} onClick={(e) => e.stopPropagation()}>
      {!handle && (
        <form
          onSubmit={(e) => {
            e.preventDefault()
            run(q)
          }}
          className="map-search-row"
        >
          <input
            className="input"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Tìm kiếm địa chỉ, số nhà, đường, phường…"
            aria-label="Tìm địa điểm"
          />
          <button className="btn btn-primary" type="submit" disabled={busy || q.trim().length < 3}>
            <Icon name="search" size={16} /> {busy ? 'Đang tìm…' : 'Tìm kiếm'}
          </button>
          {(place || res) && (
            <button className="btn btn-ghost" type="button" aria-label="Xoá tìm kiếm" onClick={clear}>
              ✕
            </button>
          )}
        </form>
      )}
      <div className="map-search-pop">
        {busy && handle && <div className="map-search-box muted">Đang tìm địa điểm…</div>}
        {err && (
          <div className="map-search-box text-bad">
            {close}
            {err}
          </div>
        )}
        {res && !place && (
          <div className="map-search-box">
            {close}
            {res.sites.length + res.places.length === 0 ? (
              <span className="muted">
                Không thấy. Thử ghi rõ hơn: số nhà, tên đường, phường, tỉnh; hoặc tên / SĐT nhà thầu. Có thể dán toạ độ / link Google Maps, hoặc chuột phải lên bản đồ để chấm vị trí.
              </span>
            ) : (
              <>
                {res.sites.length > 0 && <div className="map-search-group">Công trình trong hệ thống</div>}
                {res.sites.map((p, i) => (
                  <button key={`s${i}`} type="button" className="map-search-hit" onClick={() => setPlace(p)}>
                    <b>{p.name}</b>
                    {p.sub && <small className="d-block muted">{p.sub}</small>}
                  </button>
                ))}
                {res.places.length > 0 && <div className="map-search-group">Địa điểm</div>}
                {res.places.map((p) => (
                  <button key={`${p.lat},${p.lng}`} type="button" className="map-search-hit" onClick={() => setPlace(p)}>
                    {p.name}
                  </button>
                ))}
              </>
            )}
          </div>
        )}
        {place && (
          <div className="map-search-box">
            {close}
            <div className="map-search-group">Công trình khách</div>
            <div className="map-search-name">{place.name}</div>
            <div className="map-search-count">
              Trong bán kính{' '}
              <Select size="sm" ariaLabel="Bán kính" value={radius} onChange={setRadius} options={RADII.map((r) => ({ value: r, label: km(r) }))} />
              : <b>{count}</b> công trình
              {stale > 0 && (
                <>
                  {' '}
                  · <b className="text-ok">{stale}</b> cần cập nhật
                </>
              )}
            </div>
            <small className="muted d-block">Rê chuột lên công trình / nhà thầu để xem cách công trình khách bao xa. Sai vị trí: dán toạ độ / link Google Maps vào ô tìm, hoặc chuột phải lên bản đồ để chấm lại.</small>
            {res && res.sites.length + res.places.length > 1 && (
              <button type="button" className="map-search-hit muted" onClick={() => setPlace(null)}>
                Chọn kết quả khác ({res.sites.length + res.places.length})
              </button>
            )}
          </div>
        )}
      </div>
    </div>
  )
}
