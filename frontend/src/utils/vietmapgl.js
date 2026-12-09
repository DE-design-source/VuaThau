// Thư viện vẽ ô vector Vietmap (bản riêng của MapLibre 4, đọc được định dạng ô của Vietmap; MapLibre thường thì không).
// vite.config.js trỏ 'maplibre-gl' về file này, để @maplibre/maplibre-gl-leaflet dùng Vietmap GL.
import * as ns from '@vietmap/vietmap-gl-js/dist/vietmap-gl.js'

// gói phát dạng UMD: tuỳ cách đóng gói mà nằm ở default hoặc biến toàn cục vietmapgl
const gl = ns.default?.Map ? ns.default : globalThis.vietmapgl
export const { Map } = gl
export default gl
