import axiosClient, { getBlob, postForm } from './axiosClient'

const accountingApi = {
  /** Tin Messenger có thể báo đã trả tiền (chỉ đọc): { rows: [{ctv_id, name, messenger_name, ..., messages}], ctvs, truncated }.
   *  fresh: đọc lại từ UniInbox (máy chủ giữ tin đã đọc vài phút). */
  messenger: (from, fresh) => axiosClient.get('/accounting/messenger', { params: { from, fresh: fresh ? 1 : undefined }, timeout: 60_000 }),

  /** { ready: [PayRow], waiting: [PayRow], total, owed }. test: tính cả tài khoản thử. */
  overview: (test) => axiosClient.get('/accounting', { params: { test: test ? 1 : undefined } }),

  /** File chuyển khoản hàng loạt (Blob). ids rỗng: mọi CTV đủ điều kiện. */
  exportFile: ({ format = 'xlsx', ids = [] } = {}) =>
    getBlob('/accounting/export', { format, ids: ids.length ? ids.join(',') : undefined }),

  /** Trả nhiều CTV: { ref, items: [{ctv_id, total}] } -> { message, paid: [batch_id], skipped } */
  payMany: ({ ref = '', items }) => axiosClient.post('/accounting/pay', { ref, items }),

  /** { user, bank, rows, adjustments, total, memo } */
  payout: (ctvId) => axiosClient.get(`/payouts/${ctvId}`),

  /** { house_ids, adjustment_ids, total, ref, exception, reason } -> { message, batch_id }. exception: CTV chưa đủ hồ sơ (bắt buộc reason).
   *  total: tổng đang hiện (số kế toán đã chuyển); máy chủ so, lệch thì 409 "Số liệu vừa đổi..." */
  pay: (ctvId, { house_ids, pick = false, adjustment_ids, total, ref = '', exception = false, reason = '' }) =>
    axiosClient.post(`/payouts/${ctvId}`, { house_ids, pick, adjustment_ids, total, ref, exception, reason }),

  /** { rows: [Batch], total_paid } */
  batches: (test) => axiosClient.get('/batches', { params: { test: test ? 1 : undefined } }),

  /** Tổng quan phiếu chi theo ngày lập (from / to: YYYY-MM-DD, rỗng = không giới hạn) ->
   *  { from, to, paid, paid_total, houses, ctvs, canceled, canceled_total, months: [{key: 'YYYY-MM', batches, ctvs, houses, total}],
   *    days: [{key: 'YYYY-MM-DD', total, ...}] (7 ngày gần nhất, ngày không chi thì không có dòng) } */
  batchSummary: ({ from, to, test } = {}) =>
    axiosClient.get('/batches/summary', { params: { from: from || undefined, to: to || undefined, test: test ? 1 : undefined } }),

  /** { batch, rows, adjustments, logs, total } */
  batch: (id) => axiosClient.get(`/batches/${id}`),

  /** Sửa mã giao dịch -> { message } */
  updateRef: (id, ref) => axiosClient.put(`/batches/${id}`, { ref }),

  /** Huỷ phiếu chi -> { message } */
  cancel: (id, reason) => axiosClient.post(`/batches/${id}/cancel`, { reason }),

  /** Tải ảnh biên lai -> { message } */
  uploadReceipt: (id, file) => {
    const fd = new FormData()
    fd.append('file', file)
    return postForm(`/batches/${id}/receipt`, fd)
  },

  /** Ảnh biên lai (Blob) */
  receipt: (id) => getBlob(`/batches/${id}/receipt`),
}

export default accountingApi
