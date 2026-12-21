import axiosClient, { cleanParams } from './axiosClient'

const ctvApi = {
  /** Lọc: q, region (mã tỉnh, "-" = chưa rõ), kind (chức năng), bank ("co" | "chua") -> { rows, found, page, pages, facets }
   *  Mỗi dòng: bank đã che số TK (••••9152), phone (SĐT gọi được, '' = chưa có), messenger, region_src ('admin' | 'cong_trinh' | 'dia_chi') */
  /** status: 'tich_cuc' (từ 10 công trình trong 30 ngày) | 'dang_ky' */
  /** from, to: ngày đăng ký (YYYY-MM-DD, giờ Việt Nam); danh sách xếp mới đăng ký lên trước */
  list: ({ q, region, kind, bank, status, from, to, page } = {}) =>
    axiosClient.get('/ctvs', { params: cleanParams({ q, region, kind, bank, status, from, to, page }) }),

  /** Admin: khu vực (mã tỉnh, '' = tự tính), chức năng, ghi chú; changes: CHỈ các ô đã đổi -> { message }.
   *  Máy chủ ghi đủ 3 ô: ô không đổi lấy giá trị thật đang lưu (màn hình có thể đang che SĐT trong ghi chú). */
  setProfile: async (id, changes) => {
    const p = (await axiosClient.get(`/ctvs/${id}`, { raw: true }))?.data?.profile
    if (!p) throw new Error('Chưa đọc được hồ sơ CTV, thử lại nhé.')
    const { region, kind, note } = { ...p, ...changes }
    return axiosClient.put(`/ctvs/${id}/profile`, { region, kind, note })
  },

  /** Admin sửa nhanh khu vực ở bảng danh sách (mã tỉnh, '' = tự tính), giữ chức năng + ghi chú -> { message } */
  setRegion: (id, region) => axiosClient.put(`/ctvs/${id}/profile`, { region, only_region: true }),

  /** Admin tạo tài khoản CTV (đăng nhập app bằng SĐT) -> { message, user } */
  add: ({ name, phone, password, bank_name, bank_no, bank_owner }) =>
    axiosClient.post('/ctvs', { name, phone, password, bank_name, bank_no, bank_owner }),

  /** { user, bank, money, rows (trang page, 50 hồ sơ), found, page, pages, counts, pays, adjustments, profile: { region, region_auto, kind, note },
   *  inbox: thông tin bên Messenger { name, phone, email, tags, notes, fields, labels } | null, inbox_at, login_phone } */
  get: (id, page) => axiosClient.get(`/ctvs/${id}`, { params: page > 1 ? { page } : {} }),

  /** Admin đặt SĐT làm tên đăng nhập app -> { message } */
  setLogin: (id, phone) => axiosClient.put(`/ctvs/${id}/login`, { phone }),

  /** Admin đổi tài khoản nhận tiền (CTV không tự đổi được khi đã có, vì app vào chỉ bằng SĐT) -> { message } */
  setBank: (id, { bank_name, bank_no, bank_owner }) => axiosClient.put(`/ctvs/${id}/bank`, { bank_name, bank_no, bank_owner }),

  /** Thưởng (> 0) / trừ (< 0), house_id: hồ sơ liên quan (tuỳ chọn) -> { message } */
  addAdjustment: (ctvId, { amount, reason, house_id }) => axiosClient.post(`/ctvs/${ctvId}/adjustments`, { amount, reason, house_id: house_id || undefined }),

  /** Phần chi trả của CTV -> { is_test, bank_reminded_at, complaints: [{id, house_id, note, by_name, created_at, resolved_at, resolved_by_name}] } */
  payState: (id) => axiosClient.get(`/ctvs/${id}/chi-tra`),

  /** Đánh dấu / bỏ tài khoản thử -> { message } */
  setTest: (id, on) => axiosClient.put(`/ctvs/${id}/test`, { on: Boolean(on) }),

  /** Gửi thông báo app nhắc CTV bổ sung tài khoản nhận tiền -> { message } */
  remindBank: (id) => axiosClient.post(`/ctvs/${id}/remind-bank`),

  /** Ghi thắc mắc tiền của CTV -> { message } */
  addComplaint: (id, { house_id, note }) => axiosClient.post(`/ctvs/${id}/complaints`, { house_id: house_id || undefined, note }),

  /** Đã xử lý thắc mắc -> { message } */
  resolveComplaint: (id) => axiosClient.post(`/complaints/${id}/resolve`),

  /** Thắc mắc chưa xử lý của 1 hồ sơ -> { rows } */
  houseComplaints: (houseId) => axiosClient.get('/complaints', { params: { house_id: houseId } }),

  /** Bảng tách cách tính tiền hồ sơ -> { lines: [{label, amount, group}], amount, adjust, total, priced_at } */
  housePrice: (houseId) => axiosClient.get(`/houses/${houseId}/price`),

  /** Xoá khoản chưa trả -> { message } */
  deleteAdjustment: (id) => axiosClient.delete(`/adjustments/${id}`),
}

export default ctvApi
