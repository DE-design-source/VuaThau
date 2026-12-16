// Thẻ hiện khi rê chuột vào 1 công trình trên bản đồ: hình đại diện (ảnh lần chụp gần nhất) + thông tin chính.
// Ảnh cần đăng nhập nên thẻ chỉ có chỗ trống <img data-cover>, SiteMap tải ảnh (kèm token) khi thẻ mở.
import { getBlob } from '@/api/axiosClient'
import { agoLabel, esc, gmapUrl, hsId, isStale, nameCase, vnDate } from '@/utils/format'

/** Tách địa chỉ thành 2 dòng thẻ: [số nhà, đường…] và [phường/xã, tỉnh]. prov: tên tỉnh khi địa chỉ quá ngắn. */
export function splitAddr(addr, prov = '') {
  const parts = (addr || '').split(',').map((x) => x.trim()).filter(Boolean)
  if (!parts.length) return ['(chưa có địa chỉ)', prov]
  if (parts.length === 1) return [parts[0], prov]
  const n = parts.length >= 3 ? 2 : 1
  return [parts.slice(0, -n).join(', '), parts.slice(-n).join(', ')]
}

// Giai đoạn không rõ / chung chung: không hiện nhãn giai đoạn
const NO_STAGE = new Set(['cong trinh', 'khac', 'khong ro', 'chua ro', 'chua xac dinh', 'chua ro giai doan', 'khong xac dinh'])

/** Giai đoạn thi công thật của công trình ('' khi trống hoặc chung chung như "Công trình", "Khác"). */
export function realStage(stage) {
  const s = (stage || '').trim()
  const k = s.normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/đ/gi, 'd').toLowerCase().replace(/[^a-z0-9 ]+/g, ' ').replace(/\s+/g, ' ').trim()
  return !k || NO_STAGE.has(k) ? '' : s
}

/** Props SiteCard của 1 công trình. o: { to, prov, staleDays, fresh (Set id mới) } */
export function cardProps(p, { to, prov = '', staleDays = 30, fresh } = {}) {
  const [street, area] = splitAddr(p.address, prov)
  return {
    to,
    // nhãn giai đoạn chỉ khi là giai đoạn thật (góp ý #56: "Công trình" không phải giai đoạn)
    tag: [fresh?.has(p.id) && 'Mới', realStage(p.stage)].filter(Boolean).join(' · '),
    captures: p.captures || 1, // bản đồ admin gộp các lần chụp cùng công trình thành 1 thẻ
    street,
    area,
    contractor: p.contractor,
    ctv: p.ctv_name,
    date: vnDate(p.last_at || p.at),
    ago: agoLabel(p.last_at || p.at),
    stale: isStale(p.last_at || p.at, staleDays),
  }
}

/** p: điểm trên bản đồ; o: { staleDays, prov (tên tỉnh), status (nhãn trạng thái, chỉ admin), ctvLink, ntLink (tên CTV / nhà thầu bấm mở trang chi tiết: admin, kế toán) } */
export function siteTip(p, { staleDays = 30, prov = '', status = '', ctvLink = false, ntLink = false } = {}) {
  const last = p.last_at || p.at
  const stale = isStale(last, staleDays)
  const row = (label, v) => (v ? `<div class="site-tip-row"><span>${label}</span>${esc(v)}</div>` : '')
  return (
    `<div class="site-tip">` +
    (p.cover_url
      ? `<div class="site-tip-img"><img src="${esc(p.cover_url)}" alt="" onerror="this.parentNode.remove()"></div>`
      : p.cover_id
        ? `<div class="site-tip-img"><img data-cover="${p.cover_id}" alt=""></div>`
        : '') +
    `<div class="site-tip-body">` +
    `<div class="site-tip-top"><span class="mono">${hsId(p.id)}</span>${p.vip ? ' <span class="vip-tag">VIP</span>' : ''}` +
    `${status ? (p.status === 'cho_duyet' ? ` <span class="wait-tag">${esc(status)}</span>` : ` · ${esc(status)}`) : ''}</div>` +
    `<b class="site-tip-addr">${esc(p.address || '(chưa có địa chỉ)')}</b>` +
    row('Tỉnh', prov) +
    // nút thay cho link: khoá nhà thầu là SĐT / tên, không để lộ ở thanh trạng thái khi đang ẩn thông tin.
    // data-new: mở trang nhà thầu ở tab mới, bản đồ đang xem giữ nguyên (góp ý 01/12/2026)
    (ntLink && p.contractor_key
      ? `<div class="site-tip-row"><span>Nhà thầu</span><button type="button" class="site-tip-ctv" title="Xem chi tiết nhà thầu (mở tab mới)" data-new="1" data-to="/contractors/${esc(encodeURIComponent(p.contractor_key))}">${esc(nameCase(p.contractor) || 'Xem chi tiết')}</button></div>`
      : row('Nhà thầu', nameCase(p.contractor))) +
    row('Giai đoạn', realStage(p.stage)) +
    (p.captures > 1 ? row('Lần chụp', `${p.captures} lần (gộp 1 công trình)`) : '') +
    (p.approx ? '<div class="site-tip-approx">Vị trí gần đúng, tra từ địa chỉ</div>' : '') +
    (ctvLink && p.ctv_id && p.ctv_name
      ? `<div class="site-tip-row"><span>CTV</span><a class="site-tip-ctv" href="/ctvs/${p.ctv_id}" data-to="/ctvs/${p.ctv_id}">${esc(p.ctv_name)}</a></div>`
      : row('CTV', p.ctv_name)) +
    `<div class="site-tip-when ${stale ? 'stale' : ''}">${stale ? '<b>Cần cập nhật công trình</b> · ' : ''}chụp lần cuối ${esc(vnDate(last))}</div>` +
    `</div></div>`
  )
}

/** Link Google Maps của công trình: theo toạ độ; vị trí gần đúng thì tìm theo chữ địa chỉ. */
export function siteGmap(p) {
  if (p.approx && p.address) return `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(p.address)}`
  return gmapUrl(p.lat, p.lng)
}

/** Link Google Maps của khách (chỉ khách đã có vị trí trên bản đồ): theo toạ độ; khách chỉ có khu vực (ghim ở trung tâm tỉnh)
 *  thì tìm theo chữ khu vực cho đúng hơn. Chưa có vị trí: ''. */
export function cusGmap(k) {
  if (k.lat == null || k.lng == null) return ''
  if (!k.address && k.area) return `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(k.area)}`
  return gmapUrl(k.lat, k.lng)
}

/** Link Google Maps của CTV: theo toạ độ; vị trí gần đúng thì tìm theo chữ địa chỉ. Chưa có vị trí: ''. */
export function ctvGmap(c) {
  if (c.lat == null || c.lng == null) return ''
  if (c.approx && c.address) return `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(c.address)}`
  return gmapUrl(c.lat, c.lng)
}

/** Nút Google Maps trong thẻ bản đồ (cùng kiểu ở thẻ công trình, CTV, khách hàng) */
export const gmapBtn = (href) => (href ? `<a class="gmap-btn" href="${esc(href)}" target="_blank" rel="noreferrer">Google Maps</a>` : '')

/** Thẻ của 1 khách hàng trên bản đồ (lớp Khách hàng: pipeline Kinh doanh Dezon Pro, admin / kế toán). */
export function cusTip(k) {
  const tel = (k.phone || '').replace(/[^\d+]/g, '')
  const addr = [k.address, k.area].filter(Boolean).join(', ')
  const value = k.value_vnd > 0 ? (k.value_vnd >= 1e9 ? `${(k.value_vnd / 1e9).toLocaleString('vi-VN', { maximumFractionDigits: 2 })} tỷ` : `${Math.round(k.value_vnd / 1e6).toLocaleString('vi-VN')} triệu`) : ''
  return (
    `<div class="site-tip"><div class="site-tip-body">` +
    `<div class="site-tip-top"><b class="cus-tip-name">${esc(k.name || 'Khách hàng')}</b>${k.kind ? ` <span class="cus-tag">${esc(k.kind)}</span>` : ''}</div>` +
    (addr ? `<div class="site-tip-row"><span>${k.address ? 'Địa chỉ' : 'Khu vực'}</span>${esc(addr)}${k.address ? '' : ' <i class="muted">(ghim ở trung tâm khu vực)</i>'}</div>` : '') +
    (/^\+?\d{9,12}$/.test(tel) ? `<div class="site-tip-row"><span>SĐT</span><a href="tel:${tel}">${esc(k.phone)}</a></div>` : '') +
    `<div class="site-tip-row"><span>Phụ trách</span><b>${esc(k.owner || '—')}</b></div>` +
    (k.stage ? `<div class="site-tip-row"><span>Giai đoạn</span>${esc(k.stage)}</div>` : '') +
    (k.scale || value ? `<div class="site-tip-row"><span>Quy mô</span>${esc([k.scale, value].filter(Boolean).join(' · '))}</div>` : '') +
    (k.source ? `<div class="site-tip-row"><span>Nguồn</span>${esc(k.source)}</div>` : '') +
    (k.rating > 0 ? `<div class="site-tip-row"><span>Giao tiếp</span><span class="cus-stars">${'★'.repeat(k.rating)}</span></div>` : '') +
    `</div></div>` +
    `<div class="site-pop-actions"><a href="https://dezon.tech/kinh-doanh?lead=${encodeURIComponent(k.ext_id)}" target="_blank" rel="noreferrer">Mở trên Dezon Pro</a>` +
    gmapBtn(cusGmap(k)) +
    `</div>`
  )
}

/** Thẻ của 1 cộng tác viên trên bản đồ (lớp Cộng tác viên: admin, người kiểm duyệt, sale).
 *  mapTo: trang bản đồ để xem công trình của CTV (sale: /sale/map). */
export function ctvTip(c, mapTo = '/map') {
  const type = c.type === 'sales' ? 'CTV kinh doanh' : 'CTV cập nhật'
  const st = c.status === 'active' ? 'Tích cực' : 'Đã đăng ký'
  const tel = (c.phone || '').replace(/[^\d+]/g, '')
  return (
    `<div class="site-tip ctv-tip"><div class="site-tip-body">` +
    `<div class="site-tip-top"><span class="ctv-tip-type ${c.type === 'sales' ? 'sales' : ''}">${type}</span> · ${st}</div>` +
    `<b class="site-tip-addr">${esc(c.name)}</b>` +
    (c.address ? `<div class="site-tip-row"><span>Địa chỉ</span>${esc(c.address)}${c.approx ? ' <i class="muted">(vị trí gần đúng)</i>' : ''}</div>` : '') +
    (/^\+?\d{9,12}$/.test(tel) ? `<div class="site-tip-row"><span>SĐT</span><a href="tel:${tel}">${esc(c.phone)}</a></div>` : '') +
    `<div class="site-tip-row"><span>Đã gửi</span>${c.count} công trình${c.last ? ` · lần cuối ${esc(vnDate(c.last))}` : ''}</div>` +
    `</div></div>` +
    `<div class="site-pop-actions"><a href="/ctvs/${c.id}" data-to="/ctvs/${c.id}">Hồ sơ CTV</a>` +
    (c.count ? `<a href="${mapTo}?ctv=${c.id}" data-to="${mapTo}?ctv=${c.id}">Công trình của CTV</a>` : '') +
    gmapBtn(ctvGmap(c)) +
    `</div>`
  )
}

/** Thẻ của 1 công trình Dezon (nhà thầu đăng trên dezon.vn). Ảnh là link công khai của dezon.vn. */
export function dezonTip(p, { prov = '' } = {}) {
  const row = (label, v) => (v ? `<div class="site-tip-row"><span>${label}</span>${esc(v)}</div>` : '')
  const link = (href, text) => (href ? `<a href="${esc(href)}" target="_blank" rel="noreferrer">${text}</a>` : '')
  return (
    `<div class="site-tip">` +
    (p.cover ? `<div class="site-tip-img"><img src="${esc(p.cover)}" alt="" referrerpolicy="no-referrer" loading="lazy" onerror="this.parentNode.remove()"></div>` : '') +
    `<div class="site-tip-body">` +
    `<div class="site-tip-top"><span class="dz-tag">Dezon</span>${p.geo_level === 'khu_vuc' ? ' · vị trí gần đúng (theo phường, xã)' : ''}</div>` +
    `<b class="site-tip-addr">${esc(p.title)}</b>` +
    row('Tỉnh', prov) +
    row('Nhà thầu', nameCase(p.contractor)) +
    (p.posted_at ? `<div class="site-tip-when">đăng trên dezon.vn ${esc(vnDate(p.posted_at))}</div>` : '') +
    `</div></div>` +
    `<div class="site-pop-actions">${link(p.url, 'Xem trên Dezon')}${link(p.contractor_url, 'Nhà thầu')}` +
    `${gmapBtn(p.lat != null ? gmapUrl(p.lat, p.lng) : '')}</div>`
  )
}

// Ảnh đại diện đã tải (id ảnh -> URL blob), dùng lại khi rê chuột lần sau
const covers = new Map()

/** Điền ảnh vào thẻ vừa mở (el: phần tử của tooltip). */
export function fillCover(el, id) {
  const img = el?.querySelector(`img[data-cover="${id}"]`)
  if (!img) return
  if (!covers.has(id)) {
    covers.set(id, getBlob(`/photos/${id}`).then((b) => URL.createObjectURL(b), () => null))
  }
  covers.get(id).then((url) => {
    if (url) img.src = url
    else img.closest('.site-tip-img')?.remove()
  })
}

/** Chữ ngắn trên nhãn bản đồ / tiêu đề thẻ: giai đoạn thi công. */
export function stageLabel(stage) {
  const s = (stage || '').trim()
  if (!s) return 'Công trình'
  // 8 giai đoạn (18/11/2026) + tên cũ (hồ sơ trước đó)
  const short = {
    'Chuẩn bị mặt bằng': 'Mặt bằng',
    'Ép cọc, đào móng': 'Ép cọc',
    'Thi công móng': 'Làm móng',
    'Xây phần thô': 'Phần thô',
    'Xây tường, đổ mái': 'Tường, mái',
    'Điện nước âm tường': 'Điện nước',
    'Đào móng / làm móng': 'Làm móng',
    'Đã hoàn công': 'Bàn giao',
  }[s]
  if (short) return short
  return s.length > 16 ? s.slice(0, 15) + '…' : s
}

/** Props SiteCard của 1 công trình Dezon (nhà thầu đăng trên dezon.vn, chưa CTV nào chụp). */
export function dezonCard(p, { prov = '' } = {}) {
  const [street, area] = splitAddr(p.title, prov)
  return {
    id: `dz${p.id}`,
    href: p.url || undefined,
    img: p.cover || undefined,
    dz: true,
    tag: 'Dezon · chưa ai chụp',
    street,
    area,
    contractor: p.contractor,
    source: 'Nhà thầu đăng trên Dezon',
    date: vnDate(p.posted_at),
    ago: agoLabel(p.posted_at),
  }
}
