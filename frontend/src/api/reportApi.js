import axiosClient, { cleanParams, getBlob } from './axiosClient'

const reportApi = {
  /** group: day | week | month -> { from, to, group, periods, per_ctv, flow, new_ctvs, total, batches, houses } */
  /** test: '1' = tính cả tài khoản thử */
  get: ({ from, to, group, test } = {}) => axiosClient.get('/reports', { params: cleanParams({ from, to, group, test }) }),

  /** File Excel chi tiết (Blob) */
  exportFile: ({ from, to, test } = {}) => getBlob('/reports/export', { from, to, test: test || undefined }),
}

export default reportApi
