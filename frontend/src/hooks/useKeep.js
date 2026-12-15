import { useState } from 'react'
import { useLocation } from 'react-router-dom'

// Nhớ trạng thái màn hình (bộ lọc, tab, số dòng đã mở) theo từng mục lịch sử trình duyệt: mở chi tiết rồi bấm Lùi,
// hoặc bấm link "Danh sách..." (BackLink) thì thấy lại đúng chỗ đang xem. Chỉ nằm trong bộ nhớ, tải lại trang là mất.
const MAX = 60
const snaps = new Map() // location.key -> trạng thái
const last = new Map() // pathname -> { url, key } lần xem gần nhất

/** MainLayout gọi mỗi lần đổi địa chỉ. */
export function noteLocation({ pathname, search, key }) {
  last.set(pathname, { url: pathname + search, key })
}

/** Lần xem gần nhất của 1 trang: { url, key } | undefined */
export const lastSeen = (pathname) => last.get(pathname)

/** Trả [trạng thái đã nhớ lúc mở trang | null, lưu(v)]. */
export default function useKeep() {
  const { key, state } = useLocation()
  const [saved] = useState(() => snaps.get(key) ?? snaps.get(state?.restore) ?? null)
  const save = (v) => {
    snaps.delete(key)
    snaps.set(key, v)
    if (snaps.size > MAX) snaps.delete(snaps.keys().next().value)
  }
  return [saved, save]
}
