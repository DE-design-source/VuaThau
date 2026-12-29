import axiosClient from './axiosClient'

const configApi = {
  /** Hằng số chung với app: { statuses, status_order, min_photos, max_photos, pay_min, pay, stages, banks, reasons, google_client_id } */
  get: () => axiosClient.get('/config'),

  /** Admin: { price_min, price_more, min_photos, pay_min } */
  getSettings: () => axiosClient.get('/settings'),

  /** Admin: cùng dạng -> { message, settings } */
  saveSettings: (s) => axiosClient.put('/settings', s),

  /** Admin: quy tắc duyệt ảnh cho AI -> { rules, at, default_prompt, max } */
  getAiRules: () => axiosClient.get('/settings/ai-rules'),

  /** Admin: lưu quy tắc ('' = bỏ, dùng lời dặn mặc định) -> { message, rules } */
  saveAiRules: (rules) => axiosClient.put('/settings/ai-rules', { rules }),

  /** Admin: cấu hình AI -> { model, timeout, retries, check, check_wait, models, default_model, min_timeout, max_timeout, max_retries, max_check_wait } */
  getAiOptions: () => axiosClient.get('/settings/ai-options'),

  /** Admin: lưu cấu hình AI { model, timeout, retries, check, check_wait } -> { message, options } */
  saveAiOptions: (o) => axiosClient.put('/settings/ai-options', o),

  /** Quy tắc xếp thứ tự ảnh công trình: sign_first | time | sent */
  savePhotoOrder: (order) => axiosClient.put('/settings/photo-order', { order }),

  /** Admin: danh sách chức năng CTV -> { message, kinds } */
  /** Admin, người kiểm duyệt: bật / tắt mục Xem quy hoạch trên menu nhân viên -> { message, on } */
  savePlanMenu: (on) => axiosClient.put('/settings/plan-menu', { on }),
  saveKinds: (kinds) => axiosClient.put('/ctv-kinds', { kinds }),
  /** Câu mẫu ghi chú thẩm định { good: [], care: [] } (slide 31, admin) */
  saveTips: (tips) => axiosClient.put('/appraisal-tips', tips),
  /** Lý do mẫu trả lại / từ chối { tra_lai: [], tu_choi: [] } (admin, người kiểm duyệt; sửa ngay ở trang duyệt) -> { message, reasons } */
  saveReasons: (reasons) => axiosClient.put('/review-reasons', reasons, { quiet: true }),
}

export default configApi
