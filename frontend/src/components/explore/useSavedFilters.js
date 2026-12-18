// Bộ lọc đã lưu của trang Bản đồ: tải 1 lần, dùng chung cho SavedList và SaveButton (SavedFilters.jsx).
import { useEffect, useState } from 'react'
import savedFilterApi from '@/api/savedFilterApi'

export const SAVED_PAGE = 'map'

/** Danh sách bộ lọc đã lưu, dùng chung cho SavedList và SaveButton. on = false: không tải (khách chưa đăng nhập). */
export function useSavedFilters(on = true) {
  const [rows, setRows] = useState(null)
  const load = () =>
    savedFilterApi.list(SAVED_PAGE).then(
      (r) => setRows(r?.data?.rows || []),
      () => setRows([]), // chưa có API / lỗi mạng: chỉ ẩn phần này
    )
  useEffect(() => {
    if (on) load()
  }, [on])
  return { rows, setRows, load }
}
