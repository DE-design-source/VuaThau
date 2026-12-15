import axiosClient, { cleanParams, getBlob, postForm } from './axiosClient'

const houseApi = {
  /** Tổng quan: { rows, found, page, pages, counts, amounts, chips, ctv_total, ready_ctvs, ctv_name, filter } */
  list: ({ status, q, ctv, province, from, to, page } = {}) =>
    axiosClient.get('/houses', { params: cleanParams({ status, q, ctv, province, from, to, page }) }),

  /** { house, photos, logs, steps, checklist, todo, bad_fields, issues, ai_fields, valid, pay, editable, queue_left, queue_next }
   *  order: desc (duyệt lần lượt theo hàng chờ mới nhất trước) | asc: thứ tự tính queue_next */
  get: (id, { order } = {}) => axiosClient.get(`/houses/${id}`, { params: cleanParams({ order }) }),

  /** Admin: action duyet | tra_lai | tu_choi -> { message, next_id, left }; order như get (next_id theo thứ tự đang duyệt) */
  review: (id, { action, reason = '', order }) => axiosClient.post(`/houses/${id}/review`, { action, reason, order }),

  /** Admin: đưa về chờ duyệt -> { message } */
  undo: (id) => axiosClient.post(`/houses/${id}/undo`),

  /** Admin: sửa thông tin công trình; changes: CHỈ các ô đã đổi -> { message }.
   *  Máy chủ ghi đủ 5 ô (ô không gửi thành trống), nên đọc giá trị thật đang lưu rồi ghép ô đã đổi vào: ô không sửa
   *  không bao giờ bị ghi đè bằng chữ đã che ("Ẩn thông tin") hay giá trị cũ trên màn hình. */
  updateInfo: async (id, changes) => {
    const h = (await axiosClient.get(`/houses/${id}`, { raw: true }))?.data?.house
    if (!h) throw new Error('Chưa đọc được hồ sơ, thử lại nhé.')
    const { address, floors, stage, contractor_name, contractor_phone } = { ...h, ...changes }
    // kind (loại công trình): chỉ gửi khi admin đổi; bỏ trống trường thì máy chủ giữ giá trị cũ
    const kind = 'kind' in changes ? { kind: changes.kind } : {}
    return axiosClient.put(`/houses/${id}/info`, { address, floors, stage, contractor_name, contractor_phone, ...kind })
  },

  /** Admin + kế toán: sửa tiền hồ sơ đã duyệt -> { message } */
  setAmount: (id, { amount, reason }) => axiosClient.put(`/houses/${id}/amount`, { amount, reason }),

  /** Admin: loại chụp ngoai | trong_ngoai (tiền tính lại) -> { message } */
  setScope: (id, scope) => axiosClient.put(`/houses/${id}/scope`, { scope }),
  /** Admin tách ảnh / video công trình khác ra hồ sơ mới -> { message, new_id } */
  // admin xoá 1 ảnh không đạt (bắt buộc lý do, CTV thấy trong lịch sử)
  removePhoto: (id, pid, reason) => axiosClient.post(`/houses/${id}/photos/${pid}/remove`, { reason }),
  // admin thêm ảnh vào hồ sơ (mọi trạng thái) -> { message, messages, added }
  adminAddPhotos: (id, files) => {
    const fd = new FormData()
    for (const f of files) fd.append('files', f)
    return postForm(`/houses/${id}/photos/admin`, fd, { quiet: true }) // quiet: AddPhotos gộp kết quả ảnh + video, báo 1 lần
  },
  adminAddVideos: (id, files) => {
    const fd = new FormData()
    for (const f of files) fd.append('files', f)
    return axiosClient.post(`/houses/${id}/videos/admin`, fd, { headers: { 'Content-Type': 'multipart/form-data' }, timeout: 600_000, quiet: true })
  },
  split: (id, { photos, videos, address }) => axiosClient.post(`/houses/${id}/split`, { photos, videos, address }),

  /** Thẩm định viên: phiếu của mình { criteria: [{ key, label }], max_stars, scores: { key: 1..4 }, note, updated_at } */
  appraisal: (id) => axiosClient.get(`/houses/${id}/appraisal`),
  /** Thẩm định viên lưu phiếu: scores { key: 0..4 } (0: bỏ chấm) -> { message, appraisal } */
  saveAppraisal: (id, { scores, note }) => axiosClient.put(`/houses/${id}/appraisal`, { scores, note }),

  /** Ảnh JPEG (Blob); original: ảnh gốc. */
  photo: (pid, { original = false } = {}) => getBlob(`/photos/${pid}`, original ? { original: 1 } : undefined),
}

export default houseApi
