import axiosClient from './axiosClient'

const userApi = {
  /** { user, bank, todo } */
  getMe: () => axiosClient.get('/me'),

  /** { message, access_token, expires_in }: token cũ hết hiệu lực, phải lưu token mới. */
  changePassword: ({ old, new: next }) => axiosClient.put('/me/password', { old, new: next }),

  /** Admin: khoá / mở khoá tài khoản (CTV hoặc nhân viên) -> { message } */
  lock: (id, locked, reason = '') => axiosClient.post(`/users/${id}/lock`, { locked: Boolean(locked), reason }),

  /** Admin, người kiểm duyệt: bật / tắt quyền thẩm định của CTV (chấm phiếu trên app) -> { message } */
  appraiser: (id, on) => axiosClient.put(`/ctvs/${id}/appraiser`, { on: Boolean(on) }),
  appraiseAlways: (id, on) => axiosClient.put(`/ctvs/${id}/appraise-always`, { on: Boolean(on) }),

  /** Admin: đặt lại mật khẩu -> { message } */
  setPassword: (id, password) => axiosClient.post(`/users/${id}/password`, { password }),
}

export default userApi
