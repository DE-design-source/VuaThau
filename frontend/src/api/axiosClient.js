import axios from 'axios'
import storageService from '@/services/storageService'
import { maskResponse, photoParams, privacyOn } from '@/utils/privacy'
import { toast } from '@/services/toast'

// Every backend response has the shape: { success: boolean, data?: any, error?: string }
// Binary endpoints (ảnh, biên lai, Excel) dùng responseType 'blob' và resolve thẳng ra Blob.
const axiosClient = axios.create({
  baseURL: import.meta.env.VITE_API_URL || '/api/v1',
  headers: { 'Content-Type': 'application/json' },
  timeout: 15_000,
})

let onUnauthorized = null

/** Register a callback fired on any 401 response (e.g. dispatch logout). Receives the server message. */
export function setUnauthorizedHandler(handler) {
  onUnauthorized = handler
}

/** Bỏ tham số rỗng ('' / null / undefined) khỏi query. */
export function cleanParams(params = {}) {
  return Object.fromEntries(Object.entries(params).filter(([, v]) => v !== '' && v !== null && v !== undefined))
}

/** Body JSON của response lỗi; với request blob thì đọc Blob ra text rồi parse. */
async function errorBody(data) {
  if (typeof Blob !== 'undefined' && data instanceof Blob) {
    try {
      return JSON.parse(await data.text())
    } catch {
      return null
    }
  }
  return data && typeof data === 'object' ? data : null
}

// Mọi thao tác ghi (POST / PUT / PATCH / DELETE) đều báo 1 câu ngắn: câu máy chủ trả (data.message), không có thì câu mặc định
// dưới đây; lỗi thì báo câu lỗi. Thao tác tự chạy (không do người dùng bấm) gửi kèm config { quiet: true } để không báo.
// Báo ngay khi có kết quả, trước khi nơi gọi chạy tiếp: nơi gọi tự toast() câu khác sau đó thì câu của nơi gọi thay chỗ.
const WRITE = new Set(['post', 'put', 'patch', 'delete'])
const isWrite = (config) => WRITE.has(String(config?.method || '').toLowerCase()) && !config?.quiet

/** Body JSON đã gửi (axios lưu dạng chuỗi), không đọc được thì {}. */
function sentBody(config) {
  try {
    return typeof config.data === 'string' ? JSON.parse(config.data) || {} : {}
  } catch {
    return {}
  }
}

// Câu mặc định theo đường dẫn (khớp phần cuối url), dòng đầu tiên khớp được dùng.
const DONE = [
  [/\/auth\/login$/, () => 'Đăng nhập thành công.'],
  [/\/houses\/\d+\/review$/, (b) => ({ duyet: 'Đã duyệt hồ sơ.', tra_lai: 'Đã trả lại hồ sơ.', tu_choi: 'Đã từ chối hồ sơ.' })[b.action]],
  [/\/admin\/approve$/, () => 'Đã duyệt các hồ sơ đã chọn.'],
  [/\/undo$/, () => 'Đã đưa hồ sơ về Chờ duyệt.'],
  [/\/photos\/\d+\/remove$/, () => 'Đã xoá ảnh.'],
  [/\/photos\/admin$/, () => 'Đã thêm ảnh.'],
  [/\/videos\/admin$/, () => 'Đã thêm video.'],
  [/\/split$/, () => 'Đã tách ra hồ sơ mới.'],
  [/\/houses\/\d+\/info$/, () => 'Đã lưu thông tin công trình.'],
  [/\/houses\/\d+\/amount$/, () => 'Đã sửa số tiền.'],
  [/\/houses\/\d+\/scope$/, () => 'Đã đổi loại chụp.'],
  [/\/appraisal$/, () => 'Đã lưu phiếu thẩm định.'],
  [/\/accounting\/pay$/, () => 'Đã tạo phiếu chi.'],
  [/\/payouts\/\d+$/, () => 'Đã tạo phiếu chi.'],
  [/\/batches\/\d+\/cancel$/, () => 'Đã huỷ phiếu chi.'],
  [/\/batches\/\d+\/receipt$/, () => 'Đã tải biên lai lên.'],
  [/\/batches\/\d+$/, () => 'Đã lưu mã giao dịch.'],
  [/\/users\/\d+\/lock$/, (b) => (b.locked ? 'Đã khoá tài khoản.' : 'Đã mở khoá tài khoản.')],
  [/\/password$/, () => 'Đã đổi mật khẩu.'],
  [/\/ctvs\/\d+\/profile$/, (b) => (b.only_region ? 'Đã lưu khu vực.' : 'Đã lưu hồ sơ CTV.')],
  [/\/ctvs\/\d+\/login$/, () => 'Đã đổi SĐT đăng nhập.'],
  [/\/ctvs\/\d+\/appraiser$/, (b) => (b.on ? 'Đã bật quyền thẩm định.' : 'Đã tắt quyền thẩm định.')],
  [/\/ctvs\/\d+\/bank$/, () => 'Đã lưu tài khoản ngân hàng.'],
  [/\/ctvs\/\d+\/adjustments$/, () => 'Đã thêm khoản điều chỉnh.'],
  [/\/adjustments\/\d+$/, () => 'Đã xoá khoản điều chỉnh.'],
  [/\/ctvs$/, () => 'Đã tạo tài khoản CTV.'],
  [/\/staff$/, () => 'Đã tạo tài khoản nhân viên.'],
  [/\/admin\/nt$/, () => 'Đã thêm nhà thầu.'],
  [/\/alt-phones$/, () => 'Đã lưu SĐT phụ.'],
  [/\/contractors\/[^/]+\/verify$/, () => 'Đã xác minh nhà thầu.'],
  [/\/contractors\/sync$/, () => 'Đã đồng bộ nhà thầu.'],
  [/\/inbox\/sync$/, () => 'Đã đồng bộ Messenger.'],
  [/\/saved-filters$/, () => 'Đã lưu bộ lọc.'],
  [/\/saved-filters\/\d+$/, () => 'Đã xoá bộ lọc.'],
  [/\/settings\/ai-rules$/, () => 'Đã lưu quy tắc AI.'],
  [/\/settings\/photo-order$/, () => 'Đã đổi thứ tự ảnh.'],
  [/\/ctv-kinds$/, () => 'Đã lưu danh sách chức năng CTV.'],
  [/\/settings$/, () => 'Đã lưu cài đặt.'],
]
const BY_METHOD = { post: 'Đã gửi.', put: 'Đã lưu.', patch: 'Đã lưu.', delete: 'Đã xoá.' }

function doneText(config) {
  const url = String(config.url || '').split('?')[0]
  const hit = DONE.find(([re]) => re.test(url))
  return (hit && hit[1](sentBody(config))) || BY_METHOD[String(config.method).toLowerCase()]
}

axiosClient.interceptors.request.use((config) => {
  const token = storageService.getToken()
  if (token) config.headers.Authorization = `Bearer ${token}`
  // web quản lý: CTV có quyền thẩm định dùng quyền thẩm định viên (máy chủ bỏ qua với tài khoản khác)
  config.headers['X-Web-Role'] = 'thamdinh'
  // tab Thẩm định của admin (hooks/useTdView): máy chủ trả hồ sơ không có tiền, cho chấm phiếu (bỏ qua với vai trò khác)
  if (/^\/tham-dinh(\/|$)/.test(window.location.pathname)) config.headers['X-Web-View'] = 'thamdinh'
  return config
})

axiosClient.interceptors.response.use(
  // Resolve with the envelope { success, data, error } (or the Blob for binary requests).
  async (response) => {
    const { data } = response
    // Request blob mà máy chủ trả JSON (envelope lỗi): báo lỗi thay vì đưa Blob JSON ra như file.
    if (data instanceof Blob && (data.type || '').includes('application/json')) {
      const body = await errorBody(data)
      if (body && body.success === false) return Promise.reject(new Error(body.error || 'Có lỗi xảy ra.'))
    }
    // chế độ ẩn thông tin CTV / nhà thầu (utils/privacy): che ngay khi nhận, mọi trang hiện bản đã che
    // raw: form sửa cần giá trị thật để gửi lại nguyên vẹn (không hiện ra màn hình)
    if (!response.config?.raw && privacyOn() && data && typeof data === 'object' && !(data instanceof Blob) && data.success && data.data) {
      maskResponse(data.data, response.config?.url || '')
    }
    if (isWrite(response.config)) {
      const m = data && typeof data === 'object' && !(data instanceof Blob) ? data.data?.message : null
      toast(m && (!Array.isArray(m) || m.length) ? m : doneText(response.config))
    }
    return data
  },
  async (error) => {
    const status = error.response?.status
    const body = await errorBody(error.response?.data)
    let message = body?.error
    if (!message) {
      if (!error.response) {
        message =
          error.code === 'ECONNABORTED'
            ? 'Máy chủ phản hồi quá lâu. Thử lại sau ít phút.'
            : 'Mất kết nối tới máy chủ. Kiểm tra mạng rồi thử lại.'
      } else if (status === 401) message = 'Hết phiên đăng nhập, đăng nhập lại nhé.'
      else message = `Có lỗi xảy ra (mã ${status}).`
    }
    if (status === 401) {
      storageService.clearToken()
      onUnauthorized?.(message)
    }
    if (isWrite(error.config)) toast(message)
    return Promise.reject(Object.assign(new Error(message), { status }))
  },
)

/** GET file cần đăng nhập (ảnh, biên lai, Excel) -> Blob. */
export const getBlob = (url, params) => {
  params = photoParams(url, params) // đang ẩn thông tin: ảnh công trình bản đã che SĐT
  return axiosClient.get(url, { params: params && cleanParams(params), responseType: 'blob', timeout: 60_000 })
}

/** POST multipart (FormData). Ghi đè Content-Type JSON mặc định để axios gửi đúng boundary. */
export const postForm = (url, formData, config = {}) =>
  axiosClient.post(url, formData, { headers: { 'Content-Type': 'multipart/form-data' }, timeout: 60_000, ...config })

export default axiosClient
