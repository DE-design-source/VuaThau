import axiosClient from './axiosClient'

// Nhà thầu (admin, kế toán): đăng ký qua form Lark + trích từ ảnh CTV chụp công trình.
const contractorApi = {
  /**
   * { rows: [{ key, name, kind, role, phone, areas, exp, value_range, total, status, registered, photo, no_name, joined, updated }], form_url }.
   * params.no_name=1: trả cả dòng chưa có Tên công ty / Cá nhân (no_name: true, xếp cuối); mặc định máy chủ bỏ các dòng đó.
   */
  list: (params) => axiosClient.get('/contractors', { params }),

  /** { ...row, profile: { contact, email, staff, fields, note... } | null, projects: [{ id, address, province_name, stage, at, cover_id, photos }] } */
  get: (key) => axiosClient.get(`/contractors/${encodeURIComponent(key)}`),

  /** Xác minh nhà thầu tự đăng ký trong app (key = SĐT) và cấp tài khoản app: { message } */
  verify: (key) => axiosClient.post(`/contractors/${encodeURIComponent(key)}/verify`),

  /** Gộp dòng chỉ có từ ảnh CTV (key) vào nhà thầu khác (into): { message } */
  merge: (key, into) => axiosClient.post(`/contractors/${encodeURIComponent(key)}/merge`, { into }),

  /** Tách nhóm ảnh CTV (from, khoá trong row.merged) khỏi nhà thầu key: { message } */
  unmerge: (key, from) => axiosClient.post(`/contractors/${encodeURIComponent(key)}/unmerge`, { from }),

  /** Đọc lại form Lark ngay: { synced } */
  sync: () => axiosClient.post('/contractors/sync'),
}

export default contractorApi
