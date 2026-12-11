import { useCallback, useEffect, useEffectEvent, useRef, useState } from 'react'
import { toast } from '@/services/toast'

/**
 * Dữ liệu 1 trang từ API. fetcher() trả promise envelope {success, data}; deps: giá trị làm tải lại (vd id, bộ lọc).
 * Trả { data, err, busy, stale, reload }. Đổi deps: dữ liệu cũ vẫn hiện tới khi có dữ liệu mới, busy báo đang tải.
 * Tải lại / đổi bộ lọc bị lỗi mà đang có dữ liệu cũ: vẫn giữ dữ liệu cũ nhưng báo lỗi (toast) và stale = true
 * (dữ liệu đang hiện không ứng với deps hiện tại), để trang không lặng lẽ hiện số cũ như thể đã lọc xong.
 */
export default function usePage(fetcher, deps = []) {
  const key = JSON.stringify(deps)
  const [state, setState] = useState({ data: null, err: '', key: null, dataKey: null })
  const [n, setN] = useState(0)
  const run = useEffectEvent(() => fetcher())
  const has = useRef(false)

  useEffect(() => {
    let dead = false
    const tag = `${key}#${n}`
    run().then(
      (res) => {
        if (dead) return
        has.current = true
        setState({ data: res?.data ?? null, err: '', key: tag, dataKey: key })
      },
      (e) => {
        if (dead) return
        if (has.current) toast(`Không tải được, thử lại. ${e.message || ''} (đang hiện dữ liệu cũ)`)
        setState((s) => ({ ...s, err: e.message, key: tag }))
      },
    )
    return () => {
      dead = true
    }
  }, [key, n])

  const reload = useCallback(() => setN((k) => k + 1), [])
  return { data: state.data, err: state.err, busy: state.key !== `${key}#${n}`, stale: state.dataKey !== key, reload }
}
