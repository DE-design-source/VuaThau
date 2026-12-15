import axiosClient from './axiosClient'

// Bộ lọc đã lưu (góp ý slide 79): mỗi người lưu bộ lọc hay dùng; admin tạo bộ mẫu dùng chung cho sale.
const savedFilterApi = {
  /** { rows: [{ id, name, query, shared, mine, created_at }] } */
  list: (page) => axiosClient.get('/saved-filters', { params: { page } }),
  create: (body) => axiosClient.post('/saved-filters', body),
  remove: (id) => axiosClient.delete(`/saved-filters/${id}`),
}

export default savedFilterApi
