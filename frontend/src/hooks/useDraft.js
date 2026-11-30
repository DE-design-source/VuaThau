import { useState } from 'react'

/**
 * Bản nháp của bộ lọc: chọn trên thanh lọc chưa áp dụng cho tới khi bấm Tìm kiếm.
 * applied: bộ lọc đang áp dụng (từ URL / state). Bộ lọc đang áp dụng đổi (bấm Tìm, Xoá lọc, nút Back) thì nháp về đúng nó.
 * Trả [nháp, sửa(patch), khác bộ lọc đang áp dụng?].
 */
export default function useDraft(applied) {
  const key = JSON.stringify(applied)
  const [s, setS] = useState({ key, v: applied })
  const v = s.key === key ? s.v : applied
  const patch = (p) => setS((old) => ({ key, v: { ...(old.key === key ? old.v : applied), ...p } }))
  return [v, patch, JSON.stringify(v) !== key]
}
