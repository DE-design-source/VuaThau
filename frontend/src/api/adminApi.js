import axiosClient, { cleanParams } from './axiosClient'

const adminApi = {
  /**
   * Hồ sơ chờ duyệt -> { rows: [HouseRow], total, offset, more }. params { limit, offset, sort: 'moi' | 'cu' }:
   * phân trang theo ngày tạo; không truyền: kiểu cũ (200 hồ sơ mới nhất).
   */
  queue: (params) => axiosClient.get('/admin/queue', { params }),

  /** Duyệt nhiều -> { message, approved } */
  approve: (ids) => axiosClient.post('/admin/approve', { ids }),

  /** Đánh giá app: { items: [{ id, name, phone, role, stars, comment, photos, version, platform, created_at }], count, avg, stars[0..5] } */
  feedback: () => axiosClient.get('/admin/feedback'),

  /** { rows: [User] } admin, kế toán, sale, người kiểm duyệt; role 'thamdinh': chỉ thẩm định viên */
  staff: (role) => axiosClient.get('/staff', { params: role ? { role } : undefined }),

  /** { login, name, role, password } -> { message, user } */
  addStaff: ({ login, name, role, password }) => axiosClient.post('/staff', { login, name, role, password }),

  /** Nhật ký thao tác (admin): user id nhân viên, day YYYY-MM-DD (mặc định hôm nay giờ VN)
   *  -> { rows: [{ id, house_id, batch_id, user_name, action, note, at }], day } (tối đa 500 dòng, mới nhất trước) */
  activity: ({ user, day } = {}) => axiosClient.get('/admin/activity', { params: cleanParams({ user, day }) }),
}

export default adminApi
