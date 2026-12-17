// Phóng to ảnh trong khung xem ảnh (góp ý 17/12/2026, anh Phong): lăn chuột, nhấp đúp, chụm 2 ngón, nút +/-;
// đã phóng thì kéo để xem chỗ khác. z = { s: tỉ lệ, x, y: độ dời tính từ tâm khung, đơn vị px }.
export const ZOOM_MAX = 5
export const Z0 = { s: 1, x: 0, y: 0 }

/** Kích thước khung xem; null khi chưa dựng. */
export function boxOf(el) {
  const r = el?.getBoundingClientRect()
  return r ? { w: r.width, h: r.height, left: r.left, top: r.top } : null
}

// Không cho kéo ảnh ra khỏi khung: ảnh to gấp s thì dời tối đa (s - 1) / 2 khung mỗi phía.
function clamp(z, box) {
  if (z.s <= 1 || !box) return Z0
  const mx = ((z.s - 1) * box.w) / 2
  const my = ((z.s - 1) * box.h) / 2
  return { s: z.s, x: Math.max(-mx, Math.min(mx, z.x)), y: Math.max(-my, Math.min(my, z.y)) }
}

/** Đổi tỉ lệ sang ns, giữ nguyên điểm m (tính từ tâm khung) dưới con trỏ / giữa 2 ngón. */
export function zoomAt(z, ns, m, box) {
  const s = Math.min(ZOOM_MAX, Math.max(1, ns))
  const k = s / z.s
  return clamp({ s, x: m.x - (m.x - z.x) * k, y: m.y - (m.y - z.y) * k }, box)
}

export function panBy(z, dx, dy, box) {
  return clamp({ s: z.s, x: z.x + dx, y: z.y + dy }, box)
}

// Toạ độ con trỏ tính từ tâm khung
export const centered = (box, x, y) => ({ x: x - box.left - box.w / 2, y: y - box.top - box.h / 2 })
