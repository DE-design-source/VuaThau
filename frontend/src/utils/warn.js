// Cảnh báo trùng / AI của hồ sơ rút thành tag ngắn 1 dòng (slide 20, 22/12/2026); rê chuột xem toàn văn.
// Câu gốc do máy chủ viết (site_check.go): "Trùng công trình hồ sơ HS-x: ...", "Gần hồ sơ HS-x (cách khoảng Nm), AI so ảnh
// thấy khác công trình: ...", "Gần hồ sơ HS-x (cách khoảng Nm), có thể trùng công trình (chưa so ảnh)".
// Màu: đỏ (bad) = trùng chắc chắn, vàng (wait) = nghi trùng / gần, tím (ai) = sai lệch thông tin.
import { AI_LABEL } from '@/utils/format'
import { isLoose, looseText } from '@/utils/loose'

const NEAR = /Gần hồ sơ (HS-\d+)(?: \(cách khoảng (\d+)m\))?, /
const SAME = /Trùng công trình hồ sơ (HS-\d+)/
const DIST = /\(cách khoảng (\d+)m\)/

/** Tag chính của cảnh báo dup: { tone, text, head?, summary } (head: tiêu đề ở trang hồ sơ nếu khác text; summary: phần
 *  giải thích, tóm tắt 2 dòng ở trang hồ sơ, slide 30). */
export function dupTag(dup) {
  const s = String(dup || '').trim()
  if (!s) return null
  let m = s.match(SAME)
  if (m) {
    const d = s.match(DIST)
    const i = s.indexOf(': ')
    return { tone: 'bad', text: `Trùng ${m[1]}${d ? ` (${d[1]}m)` : ''}`, summary: i > 0 ? s.slice(i + 2) : s }
  }
  m = s.match(NEAR)
  if (m) {
    const rest = s.slice(m.index + m[0].length)
    const ai = rest.match(/^AI so ảnh thấy khác công trình: ([\s\S]*)/)
    if (ai) return { tone: 'wait', text: `Nghi khác công trình · ${m[1]}`, head: `Nghi khác công trình · gần ${m[1]}`, summary: ai[1] }
    return { tone: 'wait', text: m[2] ? `Lệch ${m[2]}m · ${m[1]}` : `Gần ${m[1]}`, summary: s }
  }
  // câu khác: cắt ở ranh giới từ
  const short = s.length > 40 ? `${s.slice(0, 40).replace(/\s+\S*$/, '')}…` : s
  return { tone: 'wait', text: short, summary: s }
}

/** Mọi tag của 1 hồ sơ: { tone, text, title }. Hồ sơ Chờ phân loại: tag "Chưa phân loại…" rồi tag cảnh báo đi kèm. */
export function houseTags(h) {
  const out = []
  if (h.dup) {
    if (isLoose(h)) {
      const t = looseText(h)
      const i = t.indexOf('. ')
      out.push({ tone: 'wait', text: i > 0 ? t.slice(0, i) : t, title: t })
      const rest = i > 0 ? dupTag(t.slice(i + 2)) : null
      if (rest) out.push({ ...rest, title: t.slice(i + 2) })
    } else {
      out.push({ ...dupTag(h.dup), title: h.dup })
    }
  }
  for (const k of Object.keys(h.ai_diff || {})) {
    const label = AI_LABEL[k] || k
    out.push({ tone: 'ai', text: `Khác ${label}`, title: `AI đọc trên ảnh khác ${label} đang lưu` })
  }
  return out
}
