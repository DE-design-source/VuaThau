// Định dạng giống web cũ / app.
import { toast } from '@/services/toast'

export const money = (n) => {
  const v = Math.round(Number(n) || 0)
  return (v < 0 ? '-' : '') + String(Math.abs(v)).replace(/\B(?=(\d{3})+(?!\d))/g, '.') + 'đ'
}

const VN_OFFSET_MIN = 7 * 60
const pad = (n) => String(n).padStart(2, '0')

/**
 * Tách ngày giờ theo giờ Việt Nam. Nhận RFC 3339 ("2026-11-13T14:13:05+07:00", "...Z") hoặc
 * "YYYY-MM-DD HH:MM[:SS]" / "YYYY-MM-DD" (đã là giờ Việt Nam). Trả {y, mo, d, h, mi} (chuỗi 2 số) hoặc null.
 */
export function vnParts(s) {
  const m = /^(\d{4})-(\d{2})-(\d{2})(?:[T ](\d{2}):(\d{2})(?::\d{2}(?:\.\d+)?)?)?\s*(Z|[+-]\d{2}:?\d{2})?$/i.exec(String(s || '').trim())
  if (!m) return null
  const [, y, mo, d, h, mi, tz] = m
  // Không có múi giờ, hoặc đúng +07:00: dùng thẳng
  if (!tz || /^\+07:?00$/.test(tz)) return { y, mo, d, h: h ?? null, mi: mi ?? null }
  const t = new Date(String(s).trim())
  if (Number.isNaN(t.getTime())) return { y, mo, d, h: h ?? null, mi: mi ?? null }
  const v = new Date(t.getTime() + VN_OFFSET_MIN * 60_000)
  return {
    y: String(v.getUTCFullYear()),
    mo: pad(v.getUTCMonth() + 1),
    d: pad(v.getUTCDate()),
    h: pad(v.getUTCHours()),
    mi: pad(v.getUTCMinutes()),
  }
}

const WEEKDAYS = ['Chủ Nhật', 'Thứ Hai', 'Thứ Ba', 'Thứ Tư', 'Thứ Năm', 'Thứ Sáu', 'Thứ Bảy']
/** Thứ trong tuần theo giờ Việt Nam ("Thứ Hai"...), không theo múi giờ máy người xem. '' nếu không đọc được. */
export const vnWeekday = (s) => {
  const p = vnParts(s)
  return p ? WEEKDAYS[new Date(Date.UTC(+p.y, +p.mo - 1, +p.d)).getUTCDay()] : ''
}

/** "2026-11-13T14:13:05+07:00" hoặc "2026-11-06 12:54" -> "06/11/2026" */
export const vnDate = (s) => {
  const p = vnParts(s)
  return p ? `${p.d}/${p.mo}/${p.y}` : ''
}

/** "2026-11-13T14:13:05+07:00" hoặc "2026-11-06 12:54" -> "12:54 06/11/2026" */
export const vnTime = (s) => {
  const p = vnParts(s)
  if (!p) return s || ''
  return p.h ? `${p.h}:${p.mi} ${p.d}/${p.mo}/${p.y}` : `${p.d}/${p.mo}/${p.y}`
}

/** "20.000", "-20 000đ" -> 20000 / -20000 (API nhận tiền là số nguyên). Không đọc được: NaN. */
export const parseMoney = (s) => {
  const t = String(s ?? '').trim().replace(/\s*(đồng|đ)$/i, '')
  // số liền ("20000") hoặc tách đúng từng nhóm 3 số ("20.000", "20,000", "20 000"). "20k", "20.5" là sai, không đoán
  return /^-?(\d+|\d{1,3}([.,\s]\d{3})+)$/.test(t) ? Number(t.replace(/[.,\s]/g, '')) : NaN
}

export const initials =(name = '?') => {
  const w = String(name).trim().split(/\s+/).filter(Boolean)
  if (!w.length) return '?'
  return (w[0][0] + (w.length > 1 ? w[w.length - 1][0] : '')).toUpperCase()
}

/** "Vietcombank · 0123 · NGUYEN VAN A" -> {name, no, owner} (như bank_parts của máy chủ) */
export const bankParts = (s = '') => {
  const p = String(s || '').split('·').map((x) => x.trim())
  return p.length === 3 ? { name: p[0], no: p[1], owner: p[2] } : { name: s || '', no: '', owner: '' }
}

export const ROLE_LABEL = { ctv: 'Cộng tác viên', admin: 'Admin', ketoan: 'Kế toán', sale: 'Sale', thamdinh: 'Thẩm định viên', kiemduyet: 'Người kiểm duyệt' }

// Lý do mẫu khi trả lại / từ chối: dùng khi chưa tải được GET /config (config.reasons)
export const REASONS = {
  tra_lai: ['Ảnh mờ, chụp lại giúp', 'Thiếu ảnh bảng hiệu nhà thầu', 'Sai SĐT nhà thầu', 'Sai địa chỉ công trình'],
  tu_choi: ['Không phải công trình đang xây', 'Trùng nhà đã nộp', 'Ảnh chụp lại màn hình'],
}

/** Hôm nay theo giờ Việt Nam, dạng YYYY-MM-DD */
export const today = () => new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' })

/** Link Google Maps của 1 toạ độ: mở được trên máy tính, iPhone, Android (mở app Google Maps nếu có). Không cần key. */
export const gmapUrl = (lat, lng) => `https://www.google.com/maps/search/?api=1&query=${lat},${lng}`

/** Chép toạ độ + link Google Maps: dán vào Zalo, Messenger thì bấm link; dán vào ô tìm kiếm Google Maps thì Maps đọc
 *  toạ độ (ô tìm kiếm không đọc link: góp ý 23/12/2026). */
export const copyGmap = (lat, lng) =>
  copyText(`${lat}, ${lng} ${gmapUrl(lat, lng)}`, 'Đã chép toạ độ và link Google Maps, dán vào Zalo / Messenger hoặc ô tìm kiếm Google Maps.')

/** Chép chữ vào bộ nhớ tạm rồi báo; trình duyệt không cho chép thì báo cách chép tay. */
export const copyText = (text, done = 'Đã chép.') =>
  (navigator.clipboard?.writeText(String(text)) ?? Promise.reject()).then(
    () => toast(done),
    () => toast('Trình duyệt không cho chép. Bôi đen chữ rồi nhấn Ctrl + C.'),
  )

/** Công trình quá staleDays ngày chưa chụp lại (cần cập nhật). */
export const isStale = (lastAt, staleDays = 30) => !!lastAt && Date.now() - new Date(lastAt).getTime() > staleDays * 864e5
/** Khoảng cách 2 toạ độ (mét). */
export function distM(lat1, lng1, lat2, lng2) {
  const R = 6371000, r = Math.PI / 180
  const a = Math.sin(((lat2 - lat1) * r) / 2) ** 2 + Math.cos(lat1 * r) * Math.cos(lat2 * r) * Math.sin(((lng2 - lng1) * r) / 2) ** 2
  return 2 * R * Math.asin(Math.sqrt(a))
}
/** "350 m" / "1,2 km" */
export const distText = (m) => (m < 1000 ? `${Math.round(m / 10) * 10} m` : `${(m / 1000).toFixed(1).replace('.', ',')} km`)

/** Thoát ký tự HTML (chữ chèn vào popup bản đồ). */
export const esc = (s = '') => String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c])

/** Mã hồ sơ dạng HS-00081 (giống app). */
export const hsId =(id) => `HS-${String(id).padStart(5, '0')}`

/** Số hồ sơ trong chữ người dùng gõ: "02229", "HS02229", "HS 2229", "hs-2229", "HS-02229" -> "2229". Không phải mã: null. */
export function hsNumber(q) {
  const m = /^\s*(?:hs)?[\s#:_-]*0*(\d+)\s*$/i.exec(String(q ?? ''))
  return m ? String(Number(m[1])) : null
}

/** Ô thông tin AI đọc trên ảnh (khoá ai_diff của hồ sơ) → nhãn. */
export const AI_LABEL = {
  contractor_name: 'tên nhà thầu',
  contractor_phone: 'SĐT nhà thầu',
  floors: 'số tầng',
  stage: 'giai đoạn',
}

/** "tên nhà thầu, SĐT nhà thầu" từ ai_diff; '' nếu không lệch. */
export const aiDiffText = (diff) =>
  Object.keys(diff || {})
    .map((k) => AI_LABEL[k] || k)
    .join(', ')

/** Số ngày (theo lịch giờ Việt Nam) từ thời điểm s tới hôm nay: 0 hôm nay, 1 hôm qua... null nếu không đọc được. */
export function daysAgo(s) {
  const p = vnParts(s)
  if (!p) return null
  const t = vnParts(new Date().toISOString())
  return Math.round((Date.UTC(+t.y, +t.mo - 1, +t.d) - Date.UTC(+p.y, +p.mo - 1, +p.d)) / 864e5)
}

/** Nhãn thời gian trên thẻ công trình (góp ý 23/11/2026): Hôm nay, Hôm qua, N ngày trước, N tháng trước. */
export function agoLabel(s) {
  const n = daysAgo(s)
  if (n == null) return ''
  if (n <= 0) return 'Hôm nay'
  if (n === 1) return 'Hôm qua'
  if (n < 30) return `${n} ngày trước`
  if (n < 365) return `${Math.floor(n / 30)} tháng trước`
  return `${Math.floor(n / 365)} năm trước`
}

// Viết tắt pháp lý / ngành luôn viết hoa. Chữ không có nguyên âm (TNHH, CP, XD, HCM, PCCC...) cũng coi là viết tắt,
// bộ này chỉ cần thêm viết tắt có nguyên âm.
const UP_WORDS = new Set(['TNHH', 'MTV', 'CP', 'CTCP', 'TM', 'DV', 'XD', 'SX', 'XNK', 'ĐT', 'KT', 'TK', 'KTS', 'PCCC', 'TP', 'HCM', 'HN', 'VN', 'JSC', 'LTD', 'DNTN', 'HTX', 'TMDV', 'TMXD', 'XDTM', 'DVTM', 'SXTM', 'TMSX', 'ĐTXD', 'XDDD', 'KTXD', 'NT', 'MEP', 'ICT', 'ID', 'IT'])
const noVowel = (w) => !/[aeiouy]/i.test(w.normalize('NFD').replace(/\p{M}/gu, ''))

/** Tên lặp nguyên văn ("Công Ty XD Hồng Phát Công Ty XD Hồng Phát") -> 1 lần (audit 12/2026; máy chủ cũng gộp như vậy). */
const collapseRepeat = (t) => {
  let w = t.split(' ')
  while (w.length >= 2 && w.length % 2 === 0) {
    const h = w.length / 2
    if (w.slice(0, h).join(' ').toLocaleLowerCase('vi') !== w.slice(h).join(' ').toLocaleLowerCase('vi')) break
    w = w.slice(0, h)
  }
  return w.join(' ')
}

/**
 * Tên nhà thầu / công ty để hiển thị (quy tắc đã thống nhất: viết hoa chữ cái đầu mỗi chữ, góp ý #64).
 * "CÔNG TY XÂY DỰNG AN CƯ VIỆT" -> "Công Ty Xây Dựng An Cư Việt", "Xây Dựng Tư Nhân PHÚ QUÍ" -> "Xây Dựng Tư Nhân Phú Quí",
 * "công ty tnhh xd hùng phát" -> "Công Ty TNHH XD Hùng Phát" (viết tắt giữ hoa, "Cty" -> "Công Ty").
 * Chỉ đổi cách hiển thị, không đổi dữ liệu gốc. Tên không có chữ cái (chỉ là SĐT) trả nguyên.
 */
const TAX_ID =
  /[\s,;\-–(]*(?<!\p{L})(?:MSDN|MSND|MSKD|MST|MSTDN|MSDT|Mã\s*số\s*thuế|Mã\s*số\s*DN|Mã\s*số\s*doanh\s*nghiệp)(?!\p{L})\s*[:.]?\s*\d[\d\s.-]*\)?/giu

export const displayCompanyName = (s) => {
  let t = collapseRepeat(String(s ?? '').normalize('NFC').trim().replace(/\s+/g, ' '))
  if (!/\p{L}/u.test(t)) return t
  // Bỏ mã số thuế / doanh nghiệp dính trong tên ("MSDN 3703029336"), giống app.
  const stripped = t.replace(TAX_ID, '').replace(/[\s,;:\-–(]+$/u, '').trim()
  if (/\p{L}/u.test(stripped)) t = stripped
  // Tên không gõ kiểu viết hoa toàn bộ (quá nửa số chữ in hoa): viết tắt in hoa không dấu tới 4 chữ (ABC) và kiểu SmartCons giữ nguyên, giống máy chủ (CompanyName).
  const words = t.match(/[\p{L}\p{M}]+/gu) || []
  const allUp = words.filter((w) => w.length >= 2 && w === w.toLocaleUpperCase('vi') && w !== w.toLocaleLowerCase('vi')).length * 2 > words.length
  return t
    .replace(/[\p{L}\p{M}]+/gu, (w) => {
      const up = w.toLocaleUpperCase('vi')
      if (up === 'CTY') return 'Công Ty'
      const low = w.toLocaleLowerCase('vi')
      if (!allUp && (w === up ? /^[A-Z]{2,4}$/.test(w) : w !== low && w[0] === up[0] && w !== up[0] + low.slice(1))) return w
      if (UP_WORDS.has(up) || (w.length >= 2 && noVowel(w))) return up
      return low[0].toLocaleUpperCase('vi') + low.slice(1)
    })
}

/** Tên cũ của displayCompanyName (thẻ bản đồ, trang nhà thầu đang dùng). */
export const nameCase = displayCompanyName

/** Đường dẫn ảnh hồ sơ; ảnh admin đã xoay thêm r=góc để không lấy lại bản cũ trong bộ nhớ đệm. q: 'masked=1', 'original=1'. */
export function photoPath(p, q = '') {
  const qs = [q, p.rotate ? `r=${p.rotate}` : ''].filter(Boolean).join('&')
  return `/photos/${p.id}${qs ? '?' + qs : ''}`
}

/** Loại chụp hiệu lực của hồ sơ (như House.EffScope máy chủ): admin chọn, không thì Messenger = ngoài, không thì AI gợi ý. */
export const effScope = (h) => h?.scope || (!h?.scope_ai && h?.source === 'inbox' ? 'ngoai' : h?.scope_ai || '')
