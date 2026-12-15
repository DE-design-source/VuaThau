import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useLocation, useNavigationType } from 'react-router-dom'

// Nhớ trạng thái màn hình (bộ lọc, tab, số dòng đã mở, vị trí cuộn) theo từng mục lịch sử trình duyệt: mở chi tiết rồi
// bấm Lùi, hoặc bấm link "Danh sách..." (BackLink) thì thấy lại đúng chỗ đang xem, không phải mò lại từ đầu
// (góp ý 12/12/2026: "áp dụng cho toàn bộ web"). Lưu cả vào sessionStorage: tải lại trang (F5) vẫn còn.
const MAX = 60
const STORE = 'vuathau.keep'
const SCROLL = 'vuathau.scroll'

function load(name) {
  try {
    return new Map(JSON.parse(sessionStorage.getItem(name) || '[]'))
  } catch {
    return new Map()
  }
}
const snaps = load(STORE) // location.key -> trạng thái
const scrolls = load(SCROLL) // location.key -> vị trí cuộn
const last = new Map() // pathname -> { url, key } lần xem gần nhất

let timer = null
function persist() {
  // gộp nhiều lần lưu liền nhau (trang lưu mỗi lần vẽ) thành 1 lần ghi
  if (timer) return
  timer = setTimeout(() => {
    timer = null
    try {
      sessionStorage.setItem(STORE, JSON.stringify([...snaps]))
      sessionStorage.setItem(SCROLL, JSON.stringify([...scrolls]))
    } catch {
      /* đầy bộ nhớ / chế độ riêng tư: chỉ mất ghi nhớ khi F5 */
    }
  }, 300)
}
const trim = (m) => {
  while (m.size > MAX) m.delete(m.keys().next().value)
}

/** MainLayout gọi mỗi lần đổi địa chỉ. */
export function noteLocation({ pathname, search, key }) {
  last.set(pathname, { url: pathname + search, key })
}

/** Lần xem gần nhất của 1 trang: { url, key } | undefined */
export const lastSeen = (pathname) => last.get(pathname)

/** Trả [trạng thái đã nhớ lúc mở trang | null, lưu(v)]. name: tách nhiều phần trên cùng 1 trang. */
export default function useKeep(name = '') {
  const { key, state } = useLocation()
  const k = name ? `${key}:${name}` : key
  const from = state?.restore ? (name ? `${state.restore}:${name}` : state.restore) : null
  const [saved] = useState(() => snaps.get(k) ?? (from && snaps.get(from)) ?? null)
  const save = (v) => {
    snaps.delete(k)
    snaps.set(k, v)
    trim(snaps)
    persist()
  }
  return [saved, save]
}

/** useState có nhớ (Lùi / F5 thấy lại giá trị cũ). Mỗi ô 1 tên riêng trong trang. */
export function useKeptState(name, init) {
  const [saved, save] = useKeep(`s:${name}`)
  const [v, setV] = useState(() => (saved ? saved.v : typeof init === 'function' ? init() : init))
  const first = useRef(true)
  useEffect(() => {
    if (first.current && !saved) {
      first.current = false
      return
    }
    first.current = false
    save({ v })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [v])
  return [v, setV]
}

/**
 * MainLayout: nhớ vị trí cuộn của từng mục lịch sử; Lùi / Tới / F5 / BackLink thì cuộn lại đúng chỗ.
 * Trang tải dữ liệu chậm: thử lại tới 3 giây cho tới khi trang đủ cao.
 */
export function useScrollKeep() {
  const { key, state } = useLocation()
  const nav = useNavigationType()
  useEffect(() => {
    let raf = 0
    const onScroll = () => {
      cancelAnimationFrame(raf)
      raf = requestAnimationFrame(() => {
        scrolls.delete(key)
        scrolls.set(key, Math.round(window.scrollY))
        trim(scrolls)
        persist()
      })
    }
    window.addEventListener('scroll', onScroll, { passive: true })
    return () => {
      cancelAnimationFrame(raf)
      window.removeEventListener('scroll', onScroll)
    }
  }, [key])
  useLayoutEffect(() => {
    const y = scrolls.get(key) ?? (state?.restore ? scrolls.get(state.restore) : undefined)
    if (nav !== 'POP' && !state?.restore) return // mở trang mới: trình duyệt / trang tự lo
    if (!y) return
    let tries = 0
    let t = 0
    const go = () => {
      if (document.documentElement.scrollHeight - window.innerHeight >= y - 4 || tries > 30) {
        window.scrollTo(0, y)
        return
      }
      tries++
      t = setTimeout(go, 100)
    }
    go()
    return () => clearTimeout(t)
  }, [key, nav, state?.restore])
}
