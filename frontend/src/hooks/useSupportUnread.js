import { useEffect, useSyncExternalStore } from 'react'
import supportApi from '@/api/supportApi'

// Số câu hỏi hỗ trợ có tin chưa xem (số trên menu Hỗ trợ): hỏi lại mỗi 45 giây khi đang có người dùng số này.
const EVERY = 45_000
let count = 0
let users = 0
let timer = null
const subs = new Set()
const subscribe = (f) => {
  subs.add(f)
  return () => subs.delete(f)
}

/** Hỏi lại ngay (vd vừa mở 1 câu hỏi). Lỗi thì giữ số cũ, không báo. */
export function refreshSupportUnread() {
  return supportApi.unread().then(
    (r) => {
      const n = r?.data?.count || 0
      if (n !== count) {
        count = n
        subs.forEach((f) => f())
      }
    },
    () => {},
  )
}

/** on: vai trò được xem trang Hỗ trợ. Trả số câu hỏi chưa xem (0 khi tắt). */
export default function useSupportUnread(on) {
  useEffect(() => {
    if (!on) return
    users++
    if (users === 1) {
      refreshSupportUnread()
      timer = setInterval(() => !document.hidden && refreshSupportUnread(), EVERY)
    }
    return () => {
      users--
      if (!users) {
        clearInterval(timer)
        timer = null
      }
    }
  }, [on])
  const n = useSyncExternalStore(subscribe, () => count)
  return on ? n : 0
}
