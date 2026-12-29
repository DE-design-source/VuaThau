// Giao diện luôn sáng (chốt 29/12/2026: bỏ chế độ tối, kể cả khi máy đặt tối hay trước đây đã chọn tối).
// Vẫn giữ context { theme, setTheme, toggleTheme } để chỗ khác không phải sửa; theme luôn là 'light'.
import { useEffect, useMemo } from 'react'
import { ThemeContext } from './ThemeContext'
import storageService, { STORAGE_KEYS } from '@/services/storageService'

const noop = () => {}

export default function ThemeProvider({ children }) {
  useEffect(() => {
    document.documentElement.dataset.theme = 'light'
    storageService.remove?.(STORAGE_KEYS.THEME)
  }, [])

  const value = useMemo(() => ({ theme: 'light', setTheme: noop, toggleTheme: noop }), [])

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
}
