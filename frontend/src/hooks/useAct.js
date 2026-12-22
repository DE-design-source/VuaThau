import { useCallback, useState } from 'react'
import { useDispatch } from 'react-redux'
import { useLocation, useNavigate } from 'react-router-dom'
import { refreshTodo } from '@/redux/slices/authSlice'
import { toast } from '@/services/toast'

/**
 * Gửi thao tác ghi lên API: báo data.message (1 câu hoặc mảng câu), rồi đi tới trang `go` (nếu có) hoặc tải lại trang đang xem.
 *   act(what, () => api.call(...), { go: (data) => '/batches/' + data.batch_id })
 * what: tên nút đang bận (busy). go: chuỗi hoặc hàm (data) => chuỗi | falsy. Trả data, lỗi trả null.
 * fresh: máy chủ báo số liệu vừa đổi (409) thì tải lại trang ngay để lần bấm sau dùng số mới
 * (không tải lại thì trang giữ số cũ, bấm mấy lần cũng bị từ chối).
 */
export default function useAct(reload) {
  const [busy, setBusy] = useState('')
  const navigate = useNavigate()
  const dispatch = useDispatch()
  const { pathname } = useLocation()

  const act = useCallback(
    async (what, call, { go, fresh } = {}) => {
      setBusy(what)
      try {
        const res = await call()
        const data = res?.data ?? {}
        toast(data.message)
        const to = typeof go === 'function' ? go(data) : go
        if (to && to !== pathname) navigate(to)
        else reload?.()
        dispatch(refreshTodo())
        return data
      } catch (e) {
        toast(e.message)
        if (fresh && e.status === 409) reload?.()
        return null
      } finally {
        setBusy('')
      }
    },
    [navigate, dispatch, pathname, reload],
  )
  return [act, busy]
}
