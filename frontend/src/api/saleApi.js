import axiosClient, { cleanParams } from './axiosClient'

// Trang sale: thông tin công trình + nhà thầu + ảnh. Không có tiền.
const saleApi = {
  /** { points: [{id, lat, lng, address, contractor, stage, province, at}], provinces: [{code, name, merged, total}], province,
   *  ctv_pins, customers (chỉ khi vai trò sale, cùng dạng GET /map) } */
  map: ({ province, ctv } = {}) => axiosClient.get('/sale/map', { params: cleanParams({ province, ctv }) }),

  /** { rows: [{id, address, lat, lng, province, province_name, floors, stage, contractor_name, contractor_phone, at, cover_id, photos}], found, page, pages } */
  projects: ({ q, province, contractor, page } = {}) =>
    axiosClient.get('/sale/projects', { params: cleanParams({ q, province, contractor, page }) }),

  /** 1 dự án + photo_list: [{id, time, lat, lng}] */
  project: (id) => axiosClient.get(`/sale/projects/${id}`),

  /** { rows: [{key, name, phone, total, provinces, last}] } */
  contractors: ({ q } = {}) => axiosClient.get('/sale/contractors', { params: cleanParams({ q }) }),

  /** Nhà thầu tiềm năng trên dezon.vn: { rows: [{name, url, cover, province, projects, years, tags, featured}], at, source, stale } */
  dezonContractors: () => axiosClient.get('/sale/dezon-contractors'),
}

export default saleApi
