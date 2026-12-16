// Bộ lọc tab Công trình của trang Bản đồ (góp ý slide 78–97, 12/12/2026):
//   - mọi bộ lọc nằm trên URL (gửi link được, Lùi / F5 giữ nguyên), slide 78;
//   - ô nào cũng chọn được nhiều giá trị, slide 80; số đếm tính theo các bộ lọc KHÁC đang bật, slide 81;
//   - giai đoạn theo trình tự thi công, slide 82; tỉnh nhiều công trình trước, ẩn tỉnh 0, slide 83;
//   - nhà thầu trùng (cùng SĐT, tên viết khác) gộp 1 dòng, slide 90.
import { daysAgo, displayCompanyName, distM, hsId, isStale } from '@/utils/format'
import { fold } from '@/utils/mapLayers'

/** Giai đoạn thi công theo thứ tự (model.Stages ở backend) */
export const STAGE_ORDER = ['Chuẩn bị mặt bằng', 'Ép cọc, đào móng', 'Thi công móng', 'Xây phần thô', 'Xây tường, đổ mái', 'Điện nước âm tường', 'Hoàn thiện', 'Bàn giao']
/** Chọn nhanh "Giai đoạn đầu (móng + phần thô)": sale tới sớm hơn đối thủ */
export const EARLY_STAGES = STAGE_ORDER.slice(0, 4)
const stageIdx = (s) => {
  const i = STAGE_ORDER.indexOf((s || '').trim())
  return i < 0 ? STAGE_ORDER.length : i
}

/** Loại công trình (houses.kind) */
export const KINDS = [
  { value: 'nha_pho', label: 'Nhà phố' },
  { value: 'biet_thu', label: 'Biệt thự' },
  { value: 'nha_xuong', label: 'Nhà xưởng, kho' },
  { value: 'can_ho', label: 'Căn hộ dịch vụ, chung cư mini' },
  { value: 'toa_nha', label: 'Văn phòng, toà nhà' },
  { value: 'khac', label: 'Khác' },
]
export const KIND_LABEL = Object.fromEntries(KINDS.map((k) => [k.value, k.label]))

/** Số tầng: 1..5, 6+ */
export const floorKey = (p) => (p.floors > 0 ? (p.floors >= 6 ? '6+' : String(p.floors)) : '')
export const FLOOR_KEYS = ['1', '2', '3', '4', '5', '6+']

/** Quy mô ước tính từ số tầng + loại công trình */
export const SCALES = [
  { value: 'nho', label: 'Nhỏ (1–2 tầng)' },
  { value: 'vua', label: 'Vừa (3–4 tầng, biệt thự)' },
  { value: 'lon', label: 'Lớn (từ 5 tầng, toà nhà, xưởng)' },
]
export function scaleOf(p) {
  if (p.floors >= 5 || p.kind === 'toa_nha' || p.kind === 'nha_xuong') return 'lon'
  if (p.floors >= 3 || p.kind === 'biet_thu') return 'vua'
  if (p.floors > 0) return 'nho'
  return ''
}

export const AGES = [
  { value: '1d', label: 'Hôm nay, hôm qua' },
  { value: '7d', label: '7 ngày qua' },
  { value: '30d', label: '30 ngày qua' },
  { value: 'old', label: 'Quá 30 ngày' },
  { value: 'custom', label: 'Chọn khoảng ngày…' },
]
export const RADII = [1000, 3000, 5000, 10000]

/** Sắp xếp. sale: true = ẩn với tài khoản Sale (slide 87) */
export const SORTS = [
  { value: '', label: 'Mới chụp nhất' },
  { value: 'found', label: 'Mới phát hiện' },
  { value: 'near', label: 'Gần nhất' },
  { value: 'stage', label: 'Giai đoạn sớm nhất' },
  { value: 'old', label: 'Lâu chưa chụp nhất' },
  { value: 'nt', label: 'Nhà thầu nhiều công trình nhất' },
  { value: 'ctv', label: 'CTV nhiều công trình nhất', noSale: true },
]

/** Nguồn: công trình CTV chụp, Dezon; ghim cộng tác viên, khách hàng (thay bảng Lớp bản đồ, slide 96) */
export const SOURCES = [
  { value: 'ctv', label: 'Công trình CTV chụp' },
  { value: 'dz', label: 'Công trình Dezon' },
  { value: 'nguoi', label: 'Ghim cộng tác viên' },
  { value: 'kh', label: 'Ghim khách hàng' },
]
export const DEFAULT_SRC = ['ctv', 'dz']

// ---- trạng thái <-> URL ----
const LISTS = { prov: 'tinh', ward: 'phuong', stage: 'gd', kind: 'loai', floors: 'tang', scale: 'quymo', nt: 'nt', ctv: 'ctvs', status: 'tt', src: 'nguon' }
const ONES = { q: 'q', shot: 'chup', age: 'ngay', from: 'tu', to: 'den', sort: 'sx', ver: 'xm' }
/** Các khoá URL Explorer dùng (trang dùng thêm khoá riêng như ctv, contractor: không đụng tới) */
export const URL_KEYS = [...Object.values(LISTS), ...Object.values(ONES), 'bk', 'gan', 'gann', 'khung', 'tab', 'province']

export const EMPTY = { q: '', prov: [], ward: [], stage: [], kind: [], floors: [], scale: [], nt: [], ctv: [], status: [], src: DEFAULT_SRC, shot: '', age: '', from: '', to: '', sort: '', ver: '', r: 0, near: null, bb: null }

const num = (s) => (s === '' || s == null || Number.isNaN(+s) ? null : +s)

/**
 * Đọc bộ lọc từ URL. verDefault: tài khoản Sale mặc định chỉ hiện công trình đã xác minh (slide 89).
 * ctvNames: { mã CTV: tên } khi điểm trên bản đồ không có mã CTV (sale): bộ lọc mẫu của admin lưu mã CTV thì đổi sang
 * khoá theo tên để vẫn lọc được (slide 41).
 */
export function readFilter(sp, { verDefault = '', ctvNames = null } = {}) {
  const f = { ...EMPTY }
  for (const [k, u] of Object.entries(LISTS)) {
    const v = sp.get(u)
    if (v != null) f[k] = v === '' ? [] : v.split(',')
  }
  if (ctvNames && f.ctv.length) f.ctv = [...new Set(f.ctv.map((v) => (ctvNames[v] ? ctvNameKey(ctvNames[v]) : v)))]
  // link cũ ?province=VN79 (trước khi lọc nhiều tỉnh)
  if (!sp.get('tinh') && sp.get('province')) f.prov = [sp.get('province')]
  for (const [k, u] of Object.entries(ONES)) f[k] = sp.get(u) ?? ''
  if (sp.get('xm') == null) f.ver = verDefault
  else if (f.ver === 'all') f.ver = ''
  if ((f.from || f.to) && !f.age) f.age = 'custom' // link cũ ?from=&to= (Lọc theo lịch sử)
  f.r = num(sp.get('bk')) || 0
  const g = (sp.get('gan') || '').split(',').map(num)
  if (g.length === 2 && g[0] != null && g[1] != null) f.near = { lat: g[0], lng: g[1], name: sp.get('gann') || 'Vị trí đã chọn', radius: f.r || 1000 }
  const b = (sp.get('khung') || '').split(',').map(num)
  if (b.length === 4 && b.every((x) => x != null)) f.bb = { s: b[0], w: b[1], n: b[2], e: b[3] }
  return f
}

/** Ghi bộ lọc vào URL (giữ khoá riêng của trang). Trả URLSearchParams mới. */
export function writeFilter(sp, f, { verDefault = '', tab = '' } = {}) {
  const out = new URLSearchParams(sp)
  for (const k of URL_KEYS) out.delete(k)
  // link cũ của trang quản lý: khoảng ngày nay là ô Ngày chụp
  out.delete('from')
  out.delete('to')
  out.delete('status')
  for (const [k, u] of Object.entries(LISTS)) {
    const v = f[k] || []
    if (k === 'src') {
      if (v.join(',') !== DEFAULT_SRC.join(',')) out.set(u, v.join(','))
    } else if (v.length) out.set(u, v.join(','))
  }
  for (const [k, u] of Object.entries(ONES)) {
    if (k === 'ver') continue
    if (k === 'from' || k === 'to') {
      if (f.age === 'custom' && f[k]) out.set(u, f[k])
      continue
    }
    if (f[k]) out.set(u, f[k])
  }
  if (f.ver !== verDefault) out.set('xm', f.ver || 'all')
  if (f.near) {
    out.set('gan', `${f.near.lat.toFixed(6)},${f.near.lng.toFixed(6)}`)
    out.set('gann', f.near.name || '')
  }
  if (f.r) out.set('bk', String(f.r))
  if (f.bb) out.set('khung', [f.bb.s, f.bb.w, f.bb.n, f.bb.e].map((x) => x.toFixed(5)).join(','))
  if (tab && tab !== 'projects') out.set('tab', tab)
  return out
}

// ---- nhà thầu: gộp cùng SĐT / tên viết khác (slide 90) ----
// bỏ các chữ chung của tên công ty để so "lõi" tên: "CÔNG TY TNHH ĐẦU TƯ XÂY DỰNG ĐÔNG HƯNG" ~ "Đông Hưng"
const NOISE =
  /\b(cong ty|cty|ct|tnhh|co phan|cp|mtv|mot thanh vien|tm|dv|thuong mai|dich vu|dau tu|xay dung|xd|thiet ke|tk|kien truc|noi that|trang tri|tu van|phat trien|san xuat|ky thuat|cong nghe|tong hop|group|tap doan|company|co ltd|co\.,? ?ltd|ltd|jsc|construction|design|nha thau|doi|to doi|va|&)\b/g
export const ntCore = (s) =>
  fold(s)
    .replace(/[^a-z0-9& ]/g, ' ')
    .replace(NOISE, ' ')
    .replace(/\s+/g, ' ')
    .trim()

const phoneOfKey = (k) => (/^0\d{8,10}$/.test(k || '') ? k : '')

/**
 * Nhóm nhà thầu: mỗi công trình -> khoá nhóm. Khoá máy chủ (contractor_key) đã gộp theo SĐT; nhóm chỉ có tên mà
 * lõi tên trùng 1 nhóm có SĐT thì gộp vào nhóm đó. Trả { keyOf(it), info: Map(khoá -> { label, phone, n }) }.
 */
export function ntGroups(items) {
  const raw = (it) => (it.d ? (it.p.contractor ? 'ten:' + fold(it.p.contractor).trim() : '') : it.p.contractor_key || (it.p.contractor ? 'ten:' + fold(it.p.contractor).trim() : ''))
  const byCore = new Map() // lõi tên -> khoá có SĐT
  const names = new Map() // khoá -> Map(tên -> số lần)
  for (const it of items) {
    const k = raw(it)
    if (!k) continue
    const nm = (it.p.contractor || '').replace(/\s+/g, ' ').trim()
    const m = names.get(k) || new Map()
    if (nm) m.set(nm, (m.get(nm) || 0) + 1)
    names.set(k, m)
    const core = ntCore(nm)
    if (phoneOfKey(k) && core.length >= 3 && !byCore.has(core)) byCore.set(core, k)
  }
  const alias = new Map()
  for (const [k, m] of names) {
    if (phoneOfKey(k)) continue
    const core = ntCore([...m.keys()][0] || '')
    if (byCore.has(core)) alias.set(k, byCore.get(core))
  }
  const keyOf = (it) => {
    const k = raw(it)
    return alias.get(k) || k
  }
  const info = new Map()
  for (const it of items) {
    const k = keyOf(it)
    if (!k) continue
    const r = info.get(k) || { n: 0, names: new Map(), phone: phoneOfKey(k) }
    r.n++
    const nm = (it.p.contractor || '').replace(/\s+/g, ' ').trim()
    if (nm) r.names.set(nm, (r.names.get(nm) || 0) + 1)
    info.set(k, r)
  }
  for (const r of info.values()) {
    // tên hay gặp nhất, ưu tiên tên dài (đủ chữ "Công ty ...") khi bằng nhau
    const best = [...r.names].sort((a, b) => b[1] - a[1] || b[0].length - a[0].length)[0]?.[0] || ''
    // cùng 1 hàm hiển thị tên công ty với thẻ bản đồ, trang nhà thầu, trang sale (slide 59)
    r.label = displayCompanyName(best) || 'Chưa rõ tên'
  }
  return { keyOf, info }
}

// ---- lọc ----
/**
 * Khoá CTV của 1 công trình cho ô lọc CTV: mã CTV (bản đồ quản lý); bản đồ sale không có mã CTV (máy chủ không gửi),
 * chỉ có tên: khoá "ten:<tên>" (slide 41). Nhãn hiện ra luôn là tên, không hiện khoá.
 */
export const CTV_NAME = 'ten:'
// dấu phẩy là dấu tách danh sách trên URL: không được nằm trong khoá
const ctvNameKey = (s) => {
  const t = String(s || '').replace(/[\s,]+/g, ' ').trim()
  return t ? CTV_NAME + t : ''
}
export const ctvKey = (p) => (p.ctv_id ? String(p.ctv_id) : ctvNameKey(p.ctv_name))
const vnDay = (d) => new Date(d).toLocaleDateString('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' })
const lastOf = (p) => p.last_at || p.at || p.posted_at

/** Giá trị của 1 công trình theo từng ô lọc (null: không có ô này, vd công trình Dezon không có giai đoạn) */
export function facetValue(it, k, ctx) {
  const p = it.p
  switch (k) {
    case 'prov':
      return p.province || ''
    case 'ward':
      return it.d ? null : p.ward || ''
    case 'stage':
      return it.d ? null : (p.stage || '').trim()
    case 'kind':
      return it.d ? null : p.kind || ''
    case 'floors':
      return it.d ? null : floorKey(p)
    case 'scale':
      return it.d ? null : scaleOf(p)
    case 'nt':
      return ctx.nt.keyOf(it)
    case 'ctv':
      return it.d ? null : ctvKey(p)
    case 'status':
      return it.d ? null : p.status || ''
    case 'src':
      return it.d ? 'dz' : 'ctv'
    default:
      return null
  }
}
const MULTI = ['prov', 'ward', 'stage', 'kind', 'floors', 'scale', 'nt', 'ctv', 'status', 'src']

function ageOk(it, f) {
  if (!f.age) return true
  const at = lastOf(it.p)
  if (f.age === 'custom') {
    if (!at) return false
    const d = vnDay(at)
    return (!f.from || d >= f.from) && (!f.to || d <= f.to)
  }
  return ageMatch(at, f.age)
}

/**
 * Mốc nhanh của ô Ngày chụp, tính theo NGÀY LỊCH giờ Việt Nam (slide 42), khớp nhãn "Hôm qua", "N ngày trước" của thẻ
 * và mốc "7 ngày qua", "30 ngày qua" của ô chọn khoảng ngày (hôm nay + 6 / 29 ngày trước):
 *   1d: hôm nay, hôm qua · 7d: 0..6 ngày trước · 30d: 0..29 ngày trước · old: từ 30 ngày trước (hoặc chưa rõ ngày).
 */
export function ageMatch(at, age) {
  const n = at ? daysAgo(at) : null
  if (age === 'old') return n == null || n >= 30
  if (n == null) return false
  if (age === '1d') return n <= 1
  if (age === '7d') return n <= 6
  if (age === '30d') return n <= 29
  return true
}

/** Chữ để lọc theo ô tìm (đã bỏ dấu) */
export const textOf = (it) => fold([it.p.address, it.p.contractor, it.p.ctv_name, it.p.stage, it.p.ward, it.p.title, it.d ? '' : hsId(it.p.id)].join(' '))

export const inBox = (b, lat, lng) => lat >= b.s && lat <= b.n && lng >= b.w && lng <= b.e

/**
 * Công trình có khớp bộ lọc không. skip: bỏ qua 1 ô (đếm số cho chính ô đó, slide 81).
 * ctx: { nt, staleDays, q (đã bỏ dấu), text: Map key -> chữ, noBox: bỏ lọc khung bản đồ (ghim trên bản đồ) }
 */
export function matches(it, f, ctx, skip = '') {
  for (const k of MULTI) {
    if (k === skip) continue
    const want = f[k]
    if (k === 'src') {
      if (!want.includes(it.d ? 'dz' : 'ctv')) return false
      continue
    }
    if (!want?.length) continue
    const v = facetValue(it, k, ctx)
    if (v == null) return false
    if (!want.includes(v === '' ? '-' : v)) return false
  }
  if (skip !== 'shot' && f.shot) {
    if (it.d) return false
    if ((isStale(lastOf(it.p), ctx.staleDays) ? 'shoot' : 'pending') !== f.shot) return false
  }
  if (skip !== 'age' && !ageOk(it, f)) return false
  if (skip !== 'ver' && f.ver) {
    if (it.d) return false
    const ok = it.p.verified ?? ['da_duyet', 'da_chi'].includes(it.p.status)
    if ((f.ver === 'yes') !== !!ok) return false
  }
  if (ctx.q && !(ctx.text.get(it.key) ?? textOf(it)).includes(ctx.q)) return false
  if (f.near && skip !== 'near') {
    if (it.loose || distM(f.near.lat, f.near.lng, it.p.lat, it.p.lng) > (f.r || f.near.radius || 1000)) return false
  }
  if (f.bb && !ctx.noBox && skip !== 'bb') {
    if (it.loose || !inBox(f.bb, it.p.lat, it.p.lng)) return false
  }
  return true
}

/** Đếm số công trình theo từng giá trị của ô k, theo các bộ lọc khác (slide 81). Trả Map giá trị -> số. */
export function facetCounts(items, f, ctx, k) {
  const m = new Map()
  for (const it of items) {
    if (!matches(it, f, ctx, k)) continue
    const v = facetValue(it, k, ctx)
    if (v == null) continue
    const key = v === '' ? '-' : v
    m.set(key, (m.get(key) || 0) + 1)
  }
  return m
}

/** Sắp xếp danh sách. center: { lat, lng } cho "Gần nhất" */
export function sortItems(rows, sort, { nt, center } = {}) {
  const time = (s) => (s ? new Date(s).getTime() : 0)
  const at = (it) => time(lastOf(it.p))
  const byNew = (a, b) => at(b) - at(a)
  const xs = [...rows]
  if (sort === 'old') return xs.sort((a, b) => at(a) - at(b))
  if (sort === 'found') return xs.sort((a, b) => time(b.p.found_at || b.p.at || b.p.posted_at) - time(a.p.found_at || a.p.at || a.p.posted_at) || byNew(a, b))
  if (sort === 'stage') return xs.sort((a, b) => (a.d ? 99 : stageIdx(a.p.stage)) - (b.d ? 99 : stageIdx(b.p.stage)) || byNew(a, b))
  if (sort === 'near' && center) {
    const d = (it) => (it.loose ? Infinity : distM(center.lat, center.lng, it.p.lat, it.p.lng))
    return xs.sort((a, b) => d(a) - d(b))
  }
  if (sort === 'nt' || sort === 'ctv') {
    const key = (it) => (sort === 'nt' ? nt.keyOf(it) : it.d ? '' : ctvKey(it.p))
    const n = new Map()
    for (const it of xs) n.set(key(it), (n.get(key(it)) || 0) + 1)
    return xs.sort((a, b) => (key(a) === '') - (key(b) === '') || n.get(key(b)) - n.get(key(a)) || key(a).localeCompare(key(b), 'vi') || byNew(a, b))
  }
  return xs.sort(byNew)
}

/** Thứ tự giai đoạn cho ô Giai đoạn: theo trình tự thi công, chưa rõ cuối */
export const stageSort = (a, b) => stageIdx(a) - stageIdx(b)

// ---- tỉnh hay dùng (slide 83) ----
const USED = 'vuathau.usedProv'
export function usedProvinces() {
  try {
    return JSON.parse(localStorage.getItem(USED) || '[]')
  } catch {
    return []
  }
}
export function noteProvinces(codes) {
  if (!codes?.length) return
  try {
    const xs = [...codes, ...usedProvinces().filter((c) => !codes.includes(c))].slice(0, 5)
    localStorage.setItem(USED, JSON.stringify(xs))
  } catch {
    /* không lưu được: chỉ mất ghi nhớ */
  }
}

// ---- tìm gần đây (slide 97) ----
const RECENT = 'vuathau.recentSearch'
export function recentSearches() {
  try {
    return JSON.parse(localStorage.getItem(RECENT) || '[]')
  } catch {
    return []
  }
}
/** s: { kind: 'text' | 'place', text, lat?, lng? } */
export function noteSearch(s) {
  if (!s?.text?.trim()) return
  try {
    const same = (x) => x.kind === s.kind && fold(x.text) === fold(s.text)
    const xs = [s, ...recentSearches().filter((x) => !same(x))].slice(0, 6)
    localStorage.setItem(RECENT, JSON.stringify(xs))
  } catch {
    /* không lưu được */
  }
}
