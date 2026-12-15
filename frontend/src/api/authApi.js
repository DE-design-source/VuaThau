import axiosClient from './axiosClient'

// Resolves with { success, data: { user, access_token, expires_in } }
const authApi = {
  /** login: SĐT (CTV) hoặc tên đăng nhập (nhân viên). */
  // quiet: trang Đăng nhập tự báo (đăng nhập xong mới biết vai trò có được vào web không)
  login: ({ login, password }) => axiosClient.post('/auth/login', { login, password }, { quiet: true }),
  /** CTV / nhà thầu vào bằng SĐT: { registered, phone } (as = 'ctv' | 'nhathau'; chọn nhầm vai trò -> lỗi 409 kèm hướng dẫn). */
  phone: ({ phone, as }) => axiosClient.post('/auth/phone', { phone, as }, { quiet: true }), // chỉ kiểm tra SĐT, trang tự báo
}

export default authApi
