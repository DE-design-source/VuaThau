import axiosClient, { cleanParams, getBlob, postForm } from './axiosClient'

// Chat hỗ trợ trong app: CTV, nhà thầu hỏi; admin, kế toán (chủ đề tiền) trả lời ở web (trang Hỗ trợ).
const supportApi = {
  /** status: open | closed | '' (tất cả), q: tìm theo câu hỏi -> [Thread] mới nhất trước */
  threads: (params) => axiosClient.get('/support/threads', { params: cleanParams(params) }),

  /** -> { thread, messages, hours }; máy chủ đánh dấu đã đọc cho nhân viên đang mở */
  thread: (id) => axiosClient.get(`/support/threads/${id}`),

  /** Gửi tin: chữ, ảnh (File) hoặc cả hai -> Message. quiet: chat không báo "Đã gửi." mỗi tin, nơi gọi tự báo lỗi. */
  send: (id, text, photo) => {
    if (!photo) return axiosClient.post(`/support/threads/${id}/messages`, { text }, { quiet: true })
    const fd = new FormData()
    fd.append('text', text)
    fd.append('photo', photo)
    return postForm(`/support/threads/${id}/messages`, fd, { quiet: true })
  },

  /** Nhân viên đóng câu hỏi (đã giải quyết xong) */
  close: (id) => axiosClient.post(`/support/threads/${id}/close`),

  /** -> { count, latest }: nhân viên: số câu hỏi có tin của người hỏi chưa xem */
  unread: () => axiosClient.get('/support/unread'),

  /** -> { open_min, close_min, days, text, open_now, next_open } */
  hours: () => axiosClient.get('/support/hours'),

  /** Admin: { open_min, close_min, days } (days: bit 0 = CN ... bit 6 = T7) -> Hours */
  saveHours: (h) => axiosClient.put('/settings/support-hours', h),

  /** Ảnh trong tin nhắn (cần đăng nhập) -> Blob */
  photo: (id, small) => getBlob(`/support/messages/${id}/photo`, small ? { small: 1 } : undefined),
}

export default supportApi
