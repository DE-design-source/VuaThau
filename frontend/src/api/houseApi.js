import axiosClient, { cleanParams, getBlob, postForm } from './axiosClient'

const houseApi = {
  /** Tổng quan: { rows, found, page, pages, counts, amounts, chips, ctv_total, ready_ctvs, ctv_name, filter } */
  // appraised: 1 ở menu Thẩm định (chỉ công trình đã chấm phiếu)
  list: ({ status, q, ctv, province, from, to, page, appraised, phieu } = {}) =>
    axiosClient.get('/houses', { params: cleanParams({ status, q, ctv, province, from, to, page, appraised, phieu }) }),

  /** { house, photos, logs, steps, checklist, todo, bad_fields, issues, ai_fields, valid, pay, editable, queue_left, queue_next }
   *  order: desc (duyệt lần lượt theo hàng chờ mới nhất trước) | asc: thứ tự tính queue_next */
  get: (id, { order } = {}) => axiosClient.get(`/houses/${id}`, { params: cleanParams({ order }) }),

  /** Admin: action duyet | tra_lai | tu_choi -> { message, next_id, left }; order như get (next_id theo thứ tự đang duyệt).
   *  media_sig: dấu bộ ảnh / video đang xem (media_sig của get); CTV vừa đổi ảnh thì máy chủ trả 409, tải lại để xem. */
  review: (id, { action, reason = '', order, media_sig }) => axiosClient.post(`/houses/${id}/review`, { action, reason, order, media_sig }),

  /** Admin: đưa về chờ duyệt -> { message } */
  undo: (id) => axiosClient.post(`/houses/${id}/undo`),

  /** Admin: sửa thông tin công trình; changes: CHỈ các ô đã đổi -> { message }.
   *  Máy chủ giữ nguyên ô không gửi lên (ô gửi rỗng thì xoá), nên chỉ gửi ô đã đổi: ô không sửa không bao giờ bị ghi
   *  đè bằng chữ đã che ("Ẩn thông tin") hay giá trị cũ trên màn hình (admin khác / AI vừa sửa). */
  updateInfo: (id, changes) => axiosClient.put(`/houses/${id}/info`, changes),

  /** Admin + người kiểm duyệt: sửa tiền hồ sơ đã duyệt -> { message } */
  setAmount: (id, { amount, reason }) => axiosClient.put(`/houses/${id}/amount`, { amount, reason }),

  /** Admin: kết luận so sánh hồ sơ nghi trùng: said khac | dot (bỏ cảnh báo trùng), '' = So sánh lại -> { message } */
  dupSaid: (id, said) => axiosClient.post(`/houses/${id}/dup-said`, { said }),

  /** Admin: loại chụp ngoai | trong_ngoai (tiền tính lại) -> { message } */
  setScope: (id, scope) => axiosClient.put(`/houses/${id}/scope`, { scope }),
  /** Admin tách ảnh / video công trình khác ra hồ sơ mới -> { message, new_id } */
  // admin xoá 1 ảnh không đạt (bắt buộc lý do, CTV thấy trong lịch sử)
  rotatePhoto: (id, pid, deg) => axiosClient.post(`/houses/${id}/photos/${pid}/rotate`, { deg }),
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
  /** Admin, sale xem mọi phiếu thẩm định (chỉ đọc) -> { criteria: [{ key, label }], max_stars, rows: [{ house_id, scores, note,
   *  updated_at, by }], total (tổng sao trung bình, 0 nếu chưa có), max_total } */
  /** Ghi chú thẩm định đọc bằng giọng: gửi đoạn ghi âm (Blob), AI chép lời -> { text }. quiet: báo lỗi ngay trong khung ghi âm */
  transcribe: (audio) =>
    axiosClient.post('/appraisal/transcribe', audio, { headers: { 'Content-Type': audio.type || 'audio/webm' }, timeout: 120_000, quiet: true }),
  appraisals: (id) => axiosClient.get(`/houses/${id}/appraisals`),

  /** Ảnh JPEG (Blob); original: ảnh gốc. */
  photo: (pid, { original = false } = {}) => getBlob(`/photos/${pid}`, original ? { original: 1 } : undefined),
}

export default houseApi
