import { useCallback, useEffect, useState } from 'react'

/**
 * Toàn màn hình cho 1 khung (khung tự phủ kín cửa sổ bằng CSS khi full = true). Trình duyệt cho phép thì ẩn luôn thanh
 * trình duyệt; không cho (iPhone...) thì chỉ phủ kín cửa sổ. Phóng cả trang (documentElement) chứ không phóng riêng khung:
 * dropdown, thông báo vẽ ở body vẫn hiện. Esc: thoát. Trả [full, setFull(bật)].
 */
export default function useFullscreen() {
  const [full, setState] = useState(false)

  const set = useCallback((on) => {
    setState(on)
    if (on) document.documentElement.requestFullscreen?.()?.catch(() => {})
    else if (document.fullscreenElement) document.exitFullscreen?.()?.catch(() => {})
  }, [])

  useEffect(() => {
    if (!full) return
    const root = document.documentElement
    root.classList.add('no-scroll')
    const change = () => !document.fullscreenElement && setState(false)
    const key = (e) => e.key === 'Escape' && set(false)
    document.addEventListener('fullscreenchange', change)
    document.addEventListener('keydown', key)
    return () => {
      root.classList.remove('no-scroll')
      document.removeEventListener('fullscreenchange', change)
      document.removeEventListener('keydown', key)
    }
  }, [full, set])

  // rời trang khi đang toàn màn hình
  useEffect(
    () => () => {
      if (document.fullscreenElement) document.exitFullscreen?.()?.catch(() => {})
    },
    [],
  )

  return [full, set]
}
