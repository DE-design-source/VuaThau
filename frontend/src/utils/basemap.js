import L from 'leaflet'
import { maplibreGL } from '@maplibre/maplibre-gl-leaflet'
import '@vietmap/vietmap-gl-js/dist/vietmap-gl.css'

const VIETMAP =
  '&copy; <a href="https://vietmap.vn" target="_blank" rel="noreferrer">VIETMAP</a> &copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>'

function hasWebGL() {
  try {
    const c = document.createElement('canvas')
    return !!(c.getContext('webgl2') || c.getContext('webgl'))
  } catch {
    return false
  }
}

// Nền bản đồ Vietmap (Hoàng Sa, Trường Sa đúng chủ quyền), giống maps.vietmap.vn:
// vector (Vietmap GL, chữ nét ở mọi mức phóng) với kiểu /map-style/vn.json, ô /tiles/vt (khóa ở máy chủ).
// Máy không có WebGL, hoặc chưa vẽ được ô nào mà đã lỗi (chưa có khóa, Vietmap lỗi): ô ảnh /tiles/vn.
// Ô ảnh nằm dưới các lớp ảnh phủ (zIndex 0), vd lớp quy hoạch. Trả hàm gọi khi bỏ bản đồ.
export function addBasemap(m, { extra = '', maxZoom = 19 } = {}) {
  const attribution = extra ? `${VIETMAP} · ${extra}` : VIETMAP
  let layer = null
  let gone = false
  const raster = () => {
    if (gone) return
    if (layer) m.removeLayer(layer)
    layer = L.tileLayer('/tiles/vn/{z}/{x}/{y}.png', { maxZoom, maxNativeZoom: 19, zIndex: 0, attribution }).addTo(m)
  }
  if (!hasWebGL()) {
    raster()
    return () => (gone = true)
  }
  try {
    const vec = maplibreGL({
      style: '/map-style/vn.json',
      attributionControl: { customAttribution: attribution },
      // kiểu bản đồ ghi đường dẫn ô tương đối (/tiles/vt/...): ghép tên miền để luồng phụ tải được
      transformRequest: (url) => ({ url: new URL(url, location.href).href }),
    }).addTo(m)
    layer = vec
    let ok = false
    const gl = vec.getMaplibreMap()
    gl.on('data', (e) => e.dataType === 'source' && e.tile && (ok = true))
    gl.on('error', () => !ok && layer === vec && raster())
  } catch {
    raster()
  }
  return () => (gone = true)
}
