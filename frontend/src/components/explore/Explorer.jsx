// Khung trang Bản đồ kiểu Airbnb (admin + sale + khách):
//   trên: ô tìm có gợi ý (lọc theo chữ / quanh địa điểm), bộ lọc đã lưu;
//   trái: tab Công trình | Cộng tác viên | Khách hàng, hàng ô lọc + hàng "Đang lọc", lưới thẻ ảnh; phải: bản đồ gom cụm ghim.
// Góp ý slide 78–97 (12/12/2026): bộ lọc nằm trên URL (Lùi / F5 / gửi link giữ nguyên), chọn nhiều giá trị, số đếm theo
// các bộ lọc khác, bảng Lớp bản đồ gộp vào ô Nguồn (số trên tab, ô lọc và danh sách luôn khớp nhau), lọc theo khung bản đồ.
import { useDeferredValue, useEffect, useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import SiteMap from './SiteMap'
import SiteCard from './SiteCard'
import FilterPill from './FilterPill'
import SearchBox from './SearchBox'
import ActiveFilters from './ActiveFilters'
import { SaveButton, SavedList } from './SavedFilters'
import { useSavedFilters } from './useSavedFilters'
import useFullscreen from '@/hooks/useFullscreen'
import useKeep from '@/hooks/useKeep'
import { DateRange } from '@/components/ui'
import { toast } from '@/services/toast'
import { ctvTip, cusTip, dezonCard } from '@/utils/siteTip'
import { distM, distText } from '@/utils/format'
import { CtvList, CustomerList, FilterBar, PinMark, Pill } from './layers'
import { NO_CUS_FILTER, NO_V_FILTER, V_SORTS, ctvProvinces, cusMatch, fold, sortCtvs, sortCustomers, vMatch } from '@/utils/mapLayers'
import {
  AGES,
  CTV_NAME,
  DEFAULT_SRC,
  EARLY_STAGES,
  EMPTY,
  FLOOR_KEYS,
  KINDS,
  RADII,
  SCALES,
  SORTS,
  SOURCES,
  facetCounts,
  matches,
  noteProvinces,
  ntGroups,
  readFilter,
  sortItems,
  stageSort,
  textOf,
  usedProvinces,
  writeFilter,
} from '@/utils/mapFilter'

const PAGE = 24
const NONE = []
// sale (phân quyền v0.5): thẻ CTV mở công trình của CTV trên bản đồ sale (không vào được /map)
const saleCtvTip = (c) => ctvTip(c, '/sale/map')
const SAME_SITE_M = 60 // công trình Dezon cách hồ sơ CTV dưới chừng này: coi là đã có CTV chụp, không hiện riêng
const AUTO_BOX = 'vuathau.autoBox'

/** Ô tìm nhanh (q đã bỏ dấu): khớp chữ trong xs, hoặc từ 4 số trở lên khớp SĐT */
function qHit(q, xs, phone) {
  if (!q || fold(xs.join(' ')).includes(q)) return true
  const digits = q.replace(/\D/g, '')
  return digits.length >= 4 && (phone || '').replace(/\D/g, '').includes(digits)
}
const km = (m) => (m >= 1000 ? `${m / 1000} km` : `${m} m`)

/**
 * points, noPos (chưa có vị trí), provinces, staleDays; dezon: công trình nhà thầu đăng dezon.vn (thẻ + ghim xanh dương,
 *   trừ công trình đã có CTV chụp); ctvPins, customers: có thì thêm tab Cộng tác viên, Khách hàng (trang quản lý).
 * role: 'admin' | 'kiemduyet' | 'ketoan' | 'sale' | '' (khách); statuses: { mã: { label } } (ô Trạng thái, admin / người kiểm duyệt / kế toán);
 * fitKey: đổi khi đổi dữ liệu của máy chủ (bản đồ canh lại); pop(p): HTML thẻ khi bấm ghim; card(p): props SiteCard;
 * fresh: Set id mới (thời gian thực); head: phần cạnh tab (nút thời gian thực); footer({ sites, dezon, total }): cuối danh sách;
 * top({ sites, dezon, total }): đầu cột, trên tab (ô số liệu tổng quan, góp ý 16/12/2026);
 * busy: đang tải; scopes: [{ key, id, label, name, onClear }] đang xem riêng 1 nhà thầu / 1 CTV; ageColors, hint: trang khách.
 * ctvNames: { mã CTV: tên } khi điểm không có mã CTV (bản đồ sale): ô CTV lọc theo tên, bộ mẫu có mã CTV vẫn dùng được.
 */
export default function Explorer({ points: allPoints, noPos = NONE, scopes = NONE, provinces = NONE, staleDays = 30, fitKey, pop, card, fresh, head, footer, busy, dezon = NONE, ctvPins, customers, ageColors = false, hint, role = '', statuses, ctvNames = null, top }) {
  const [sp, setSp] = useSearchParams()
  const sale = role === 'sale'
  const staff = role === 'admin' || role === 'kiemduyet' || role === 'ketoan'
  const saved = useSavedFilters(!!role)
  const layered = Array.isArray(ctvPins) // trang quản lý: có CTV, khách hàng
  const verDefault = sale ? 'yes' : '' // sale mặc định chỉ thấy công trình đã xác minh (slide 89)
  const read = (x) => readFilter(x, { verDefault, ctvNames })
  const f = useMemo(() => readFilter(sp, { verDefault, ctvNames }), [sp, verDefault, ctvNames])
  // React Router đưa vào hàm cập nhật URL của lần vẽ cũ (không phải URL mới nhất): đọc thẳng location để các lần ghi
  // liền nhau (vd chọn địa điểm rồi ô tìm ghi chữ sau 250 ms) không đè mất nhau
  const live = () => new URLSearchParams(window.location.search)
  const setF = (patch) =>
    setSp(() => writeFilter(live(), { ...read(live()), ...(typeof patch === 'function' ? patch(read(live())) : patch) }, { verDefault, tab: live().get('tab') || '' }), { replace: true })
  const tab = layered ? sp.get('tab') || 'projects' : 'projects'
  const setTab = (t) =>
    setSp(
      () => {
        const n = live()
        if (t === 'projects') n.delete('tab')
        else n.set('tab', t)
        return n
      },
      { replace: true },
    )
  // tab CTV, Khách hàng, số thẻ đang xem: nhớ theo lịch sử (Lùi / F5)
  const [kept, keep] = useKeep()
  const [vf, setVf] = useState(kept?.vf ?? NO_V_FILTER)
  const [cf, setCf] = useState(kept?.cf ?? NO_CUS_FILTER)
  const [more, setMore] = useState(kept?.more ?? { key: '', n: PAGE })
  const [extra, setExtra] = useState(kept?.extra ?? false) // hàng "Bộ lọc khác" đang mở
  const navigate = useNavigate()
  const [active, setActive] = useState(null)
  const [focus, setFocus] = useState(null)
  const [full, setFull] = useFullscreen()
  const [view, setView] = useState(null) // khung bản đồ đang xem
  const [moved, setMoved] = useState(false) // người dùng đã tự kéo / phóng bản đồ (mới hiện nút Tìm trong khu vực này)
  const [autoBox, setAutoBox] = useState(() => localStorage.getItem(AUTO_BOX) === '1')
  // chữ trong ô tìm: giữ ở đây cho gõ mượt (URL ghi sau khi ngừng gõ, không mất chữ khi gõ nhanh)
  const [typed, setTyped] = useState(f.q)
  const [seenQ, setSeenQ] = useState(f.q)
  if (f.q !== seenQ) {
    // URL đổi từ chỗ khác (Xoá tất cả, bộ lọc đã lưu, Lùi): ô tìm theo URL
    setSeenQ(f.q)
    if (f.q !== typed.trim() && f.q !== typed) setTyped(f.q)
  }
  useEffect(() => {
    if (typed === f.q) return
    const t = setTimeout(() => setF({ q: typed }), 250)
    return () => clearTimeout(t)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [typed])
  const q = useDeferredValue(f.near ? '' : fold(typed.trim())) // gõ không giật: lọc theo chữ chạy sau khung hình
  const scopeKey = scopes.map((s) => `${s.key}=${s.id}`).join('&')

  // Dezon chưa có CTV chụp (không trùng chỗ hồ sơ nào)
  const dzAll = useMemo(() => (dezon || NONE).filter((d) => d.lat != null && !allPoints.some((p) => distM(d.lat, d.lng, p.lat, p.lng) < SAME_SITE_M)), [dezon, allPoints])
  // mọi công trình (hồ sơ CTV, chưa có vị trí, Dezon) thành 1 danh sách chung, khoá trùng khoá ghim
  const items = useMemo(
    () => [
      ...allPoints.map((p) => ({ key: p.id, p })),
      ...noPos.map((p) => ({ key: p.id, p, loose: true })),
      ...(scopeKey ? NONE : dzAll.map((d) => ({ key: `dz${d.id}`, d, p: d }))), // đang xem riêng CTV / nhà thầu: không có Dezon
    ],
    [allPoints, noPos, dzAll, scopeKey],
  )
  const nt = useMemo(() => ntGroups(items), [items])
  const text = useMemo(() => new Map(items.map((it) => [it.key, textOf(it)])), [items])
  const ctx = useMemo(() => ({ nt, staleDays, q, text }), [nt, staleDays, q, text])
  const center = f.near || (view ? { lat: (view.s + view.n) / 2, lng: (view.w + view.e) / 2 } : null)
  const rows = useMemo(() => sortItems(items.filter((it) => matches(it, f, ctx)), f.sort, { nt, center }), [items, f, ctx, nt, center?.lat, center?.lng]) // eslint-disable-line react-hooks/exhaustive-deps
  // ghim trên bản đồ: như danh sách nhưng không cắt theo khung bản đồ (kéo bản đồ vẫn thấy công trình xung quanh)
  const onMap = useMemo(() => (f.bb ? items.filter((it) => !it.loose && matches(it, f, { ...ctx, noBox: true })) : rows.filter((it) => !it.loose)), [items, f, ctx, rows])
  const mapPoints = useMemo(() => onMap.filter((it) => !it.d).map((it) => it.p), [onMap])
  const mapDz = useMemo(() => onMap.filter((it) => it.d).map((it) => it.d), [onMap])
  const textCount = (s) => {
    const k = fold(s.trim())
    return items.filter((it) => matches(it, { ...f, near: null }, { ...ctx, q: k })).length
  }

  // ---- lựa chọn của các ô, đếm theo các bộ lọc khác (slide 81) ----
  // Giá trị đang chọn luôn có trong danh sách (đếm 0 nếu các bộ lọc khác loại hết) để còn thấy và bỏ chọn, nhãn là tên
  // thật, không hiện khoá nội bộ (ten:..., VN01, mã CTV), slide 40. Chọn đúng chỗ đếm: map giá trị -> số.
  const cnt = (k) => {
    const c = facetCounts(items, f, ctx, k)
    for (const v of f[k] || []) if (!c.has(v)) c.set(v, 0)
    return c
  }
  const provName = useMemo(() => Object.fromEntries(provinces.map((p) => [p.code, p.name])), [provinces])
  const provOpts = (() => {
    const c = cnt('prov')
    return [...c.entries()]
      .filter(([v]) => v !== '-')
      .map(([v, n]) => ({ value: v, label: provName[v] || 'Tỉnh không còn trong danh sách', count: n }))
      .sort((a, b) => b.count - a.count || a.label.localeCompare(b.label, 'vi'))
  })()
  const wardOpts = (() => {
    const c = cnt('ward')
    return [...c.entries()]
      .map(([v, n]) => ({ value: v, label: v === '-' ? 'Chưa rõ phường / xã' : v, count: n }))
      .sort((a, b) => (a.value === '-') - (b.value === '-') || b.count - a.count || a.label.localeCompare(b.label, 'vi'))
  })()
  const stageOpts = (() => {
    const c = cnt('stage')
    return [...c.entries()]
      .map(([v, n]) => ({ value: v, label: v === '-' ? 'Chưa rõ giai đoạn' : v, count: n }))
      .sort((a, b) => stageSort(a.value === '-' ? '' : a.value, b.value === '-' ? '' : b.value))
  })()
  const opts = (k, list, empty) => {
    const c = cnt(k)
    return [...list.map((o) => ({ ...o, count: c.get(o.value) || 0 })), ...(c.has('-') ? [{ value: '-', label: empty, count: c.get('-') }] : [])]
  }
  const kindOpts = opts('kind', KINDS, 'Chưa rõ loại')
  const floorOpts = opts('floors', FLOOR_KEYS.map((v) => ({ value: v, label: v === '6+' ? 'Từ 6 tầng' : `${v} tầng` })), 'Chưa rõ số tầng')
  const scaleOpts = opts('scale', SCALES, 'Chưa rõ quy mô')
  const ntOpts = (() => {
    const c = cnt('nt')
    return [...c.entries()]
      .map(([v, n]) => {
        const g = nt.info.get(v)
        const phone = g?.phone || (/^0\d{8,10}$/.test(v) ? v : '')
        return { value: v, label: v === '-' ? 'Chưa rõ nhà thầu' : g?.label || 'Nhà thầu không còn trong danh sách', sub: phone, count: n }
      })
      .sort((a, b) => (a.value === '-') - (b.value === '-') || b.count - a.count || a.label.localeCompare(b.label, 'vi'))
  })()
  const ctvOpts = (() => {
    const c = cnt('ctv')
    const nm = new Map(allPoints.filter((p) => p.ctv_id && p.ctv_name).map((p) => [String(p.ctv_id), p.ctv_name]))
    const label = (v) => (v.startsWith(CTV_NAME) ? v.slice(CTV_NAME.length) : nm.get(v) || ctvNames?.[v] || 'CTV không còn trong danh sách')
    return [...c.entries()]
      .filter(([v]) => v !== '-')
      .map(([v, n]) => ({ value: v, label: label(v), count: n }))
      .sort((a, b) => b.count - a.count || a.label.localeCompare(b.label, 'vi'))
  })()
  // sale: điểm không có mã CTV, lọc theo tên CTV; không có tên CTV nào (và chưa chọn) thì ẩn ô CTV (slide 41)
  const showCtvFilter = !!role && (!sale || ctvOpts.length > 0)
  const statusOpts = staff
    ? (() => {
        const c = cnt('status')
        return Object.entries(statuses || {})
          .filter(([k]) => k !== 'nhap' && k !== 'tu_choi') // hồ sơ bị từ chối không lên bản đồ (góp ý #77)
          .map(([k, st]) => ({ value: k, label: st.label, count: c.get(k) || 0 }))
          .concat(f.status.filter((v) => (!statuses?.[v] || v === 'nhap') && v !== 'tu_choi').map((v) => ({ value: v, label: statuses?.[v]?.label || 'Trạng thái khác', count: c.get(v) || 0 })))
      })()
    : NONE
  const shotOpts = (() => {
    const base = items.filter((it) => matches(it, f, ctx, 'shot') && !it.d)
    const n = base.filter((it) => matches(it, { ...f, shot: 'shoot' }, ctx)).length
    return [
      { value: 'pending', label: 'Chưa tới lúc chụp', count: base.length - n },
      { value: 'shoot', label: 'Cần chụp', count: n },
    ]
  })()
  const ageOpts = AGES.map((a) => (a.value === 'custom' ? a : { ...a, count: items.filter((it) => matches(it, { ...f, age: a.value }, ctx)).length }))
  const verOpts = (() => {
    const base = items.filter((it) => !it.d && matches(it, f, ctx, 'ver'))
    const ok = base.filter((it) => matches(it, { ...f, ver: 'yes' }, ctx)).length
    return [
      { value: 'yes', label: 'Đã xác minh', count: ok },
      { value: 'no', label: 'Chưa xác minh', count: base.length - ok },
    ]
  })()

  // ---- cộng tác viên, khách hàng (cùng ô tìm) ----
  const ctvProv = useMemo(() => (layered ? ctvProvinces(ctvPins, provinces, allPoints) : new Map()), [layered, ctvPins, provinces, allPoints])
  const ctvs = useMemo(() => (layered ? sortCtvs(ctvPins.filter((c) => vMatch(c, vf, ctvProv.get(c.id)) && qHit(q, [c.name, c.address, c.kind], c.phone)), vf.sort) : NONE), [layered, ctvPins, vf, q, ctvProv])
  const allCus = layered ? customers || NONE : NONE
  const cus = useMemo(() => (layered ? sortCustomers(allCus.filter((k) => cusMatch(k, cf) && qHit(q, [k.name, k.address, k.area, k.owner, k.kind], k.phone)), cf.sort) : NONE), [layered, allCus, cf, q])
  // ghim CTV / khách hàng: theo ô Nguồn ở tab Công trình, luôn hiện ở tab của chính nó
  const showCtv = layered && (tab === 'ctv' || f.src.includes('nguoi'))
  const showCus = layered && (tab === 'cus' || f.src.includes('kh'))
  const srcOpts = (() => {
    const c = cnt('src')
    return SOURCES.filter((s) => layered || s.value === 'ctv' || s.value === 'dz').map((s) => ({
      ...s,
      count: s.value === 'nguoi' ? ctvs.length : s.value === 'kh' ? cus.length : c.get(s.value) || 0,
    }))
  })()

  // ---- lưu lại ----
  const pageKey = `${fitKey}|${sp.toString()}`
  const shown = more.key === pageKey ? more.n : PAGE
  useEffect(() => {
    keep({ vf, cf, more, extra })
  })

  const pickCus = (k) => {
    if (k.lat == null) {
      window.open(`https://dezon.tech/kinh-doanh?lead=${encodeURIComponent(k.ext_id)}`, '_blank', 'noopener') // chưa có vị trí: mở bên Dezon Pro
      return
    }
    setFocus({ id: `kh${k.id}`, n: (focus?.n || 0) + 1 })
  }
  const pickCtv = (c) => {
    if (c.lat == null) {
      navigate(`/ctvs/${c.id}`) // chưa rõ vị trí: mở hồ sơ CTV
      return
    }
    setFocus({ id: `ctv${c.id}`, n: (focus?.n || 0) + 1 })
  }

  // Bán kính / Gần tôi (slide 86)
  const nearMe = (r) => {
    if (!navigator.geolocation) return toast('Trình duyệt không lấy được vị trí. Chọn địa điểm ở ô tìm.')
    navigator.geolocation.getCurrentPosition(
      (pos) => setF({ near: { name: 'Vị trí của tôi', lat: pos.coords.latitude, lng: pos.coords.longitude }, r: r || f.r || 1000, q: '' }),
      () => toast('Chưa lấy được vị trí (chưa cho phép định vị?). Chọn địa điểm ở ô tìm, hoặc chuột phải lên bản đồ để chấm.'),
      { enableHighAccuracy: true, timeout: 10000, maximumAge: 60000 },
    )
  }
  const setRadius = (v) => {
    const r = +v || 0
    if (!r) return setF({ r: 0, near: null })
    if (f.near) return setF({ r })
    nearMe(r) // chưa có điểm giữa: lấy vị trí hiện tại
  }

  // khung bản đồ (slide 85)
  const onView = (b, byUser) => {
    setView(b)
    if (byUser) setMoved(true)
    if (byUser && autoBox) setF({ bb: b })
  }
  const boxDiff = view && moved && (!f.bb || Math.abs(view.s - f.bb.s) + Math.abs(view.n - f.bb.n) + Math.abs(view.w - f.bb.w) + Math.abs(view.e - f.bb.e) > 1e-4)

  // ---- hàng "Đang lọc" (slide 95) ----
  // nhãn của giá trị đang chọn: các danh sách trên đã giữ sẵn giá trị đang chọn nên luôn có tên thật
  const lbl = (list, v) => list.find((o) => o.value === v)?.label || 'không còn trong danh sách'
  const chips = []
  const listChip = (k, name, list) => {
    for (const v of f[k]) chips.push({ key: `${k}:${v}`, text: `${name}: ${lbl(list, v)}`, onRemove: () => setF((o) => ({ [k]: o[k].filter((x) => x !== v) })) })
  }
  if (typed.trim() && !f.near) chips.push({ key: 'q', text: `Có chữ “${typed.trim()}”`, onRemove: () => (setTyped(''), setF({ q: '' })) })
  if (f.near) chips.push({ key: 'near', text: `Trong ${km(f.r || 1000)} quanh ${f.near.name.split(',')[0]}`, onRemove: () => setF({ near: null, r: 0 }) })
  if (f.bb) chips.push({ key: 'bb', text: 'Trong khung bản đồ đang xem', onRemove: () => setF({ bb: null }) })
  listChip('prov', 'Tỉnh', provOpts)
  listChip('ward', 'Phường', wardOpts)
  listChip('stage', 'Giai đoạn', stageOpts)
  listChip('kind', 'Loại', [...KINDS, { value: '-', label: 'Chưa rõ loại' }])
  listChip('floors', 'Số tầng', floorOpts)
  listChip('scale', 'Quy mô', scaleOpts)
  listChip('nt', 'Nhà thầu', ntOpts)
  listChip('ctv', 'CTV', ctvOpts)
  listChip('status', 'Trạng thái', statusOpts)
  if (f.src.join() !== DEFAULT_SRC.join()) chips.push({ key: 'src', text: `Nguồn: ${f.src.map((v) => lbl(SOURCES, v)).join(', ') || 'không có'}`, onRemove: () => setF({ src: DEFAULT_SRC }) })
  if (f.shot) chips.push({ key: 'shot', text: lbl(shotOpts, f.shot), onRemove: () => setF({ shot: '' }) })
  if (f.age) chips.push({ key: 'age', text: f.age === 'custom' ? `Ngày chụp ${f.from || '…'} → ${f.to || '…'}` : `Ngày chụp: ${lbl(AGES, f.age)}`, onRemove: () => setF({ age: '', from: '', to: '' }) })
  if (f.ver) chips.push({ key: 'ver', text: lbl(verOpts, f.ver), onRemove: () => setF({ ver: '' }) })
  if (f.sort) chips.push({ key: 'sort', text: `Xếp: ${lbl(SORTS, f.sort)}`, onRemove: () => setF({ sort: '' }) })
  const clearAll = () => {
    setTyped('')
    setF({ ...EMPTY, ver: '' })
  }
  const extraOn = ['kind', 'floors', 'scale', 'ctv', 'status', 'ward'].filter((k) => f[k].length).length + (f.shot ? 1 : 0) + (f.near ? 1 : 0) + (f.sort ? 1 : 0) + (f.src.join() !== DEFAULT_SRC.join() ? 1 : 0) + (f.ver && !sale ? 1 : 0)

  // query đang lọc (Lưu bộ lọc): chỉ khoá bộ lọc, không có tab / khoá riêng của trang
  const filterQuery = (() => {
    const all = writeFilter(new URLSearchParams(), f, { verDefault })
    all.delete('khung')
    return all.toString()
  })()
  const applySaved = (qs) =>
    setSp(
      () => {
        const fresh = new URLSearchParams(qs)
        return writeFilter(live(), read(fresh), { verDefault, tab: live().get('tab') || '' })
      },
      { replace: false },
    )

  // canh lại bản đồ khi đổi bộ lọc (không tính ô tìm chữ, sắp xếp, khung bản đồ; đang lọc theo khung: giữ nguyên chỗ xem)
  const mapFit = f.bb ? `bb|${fitKey}` : `${fitKey}|${[f.q, f.prov, f.ward, f.stage, f.kind, f.floors, f.scale, f.nt, f.ctv, f.status, f.src, f.shot, f.age, f.from, f.to, f.ver].join('|')}`
  const selectedProv = f.prov.length === 1 ? f.prov[0] : ''
  // số liệu (top, footer) nhận đúng danh sách tab Công trình đang hiện: cùng 1 nguồn với tab
  const listArgs = { sites: rows.filter((it) => !it.d).map((it) => it.p), dezon: rows.filter((it) => it.d).length, total: rows.length }

  return (
    <div className="ex">
      <div className="ex-bar">
        <form className="ex-search" onSubmit={(e) => e.preventDefault()}>
          <SearchBox
            text={typed}
            onText={setTyped}
            count={textCount}
            place={f.near}
            radius={f.r || 1000}
            onPlace={(p) => setF(p ? { near: p, r: f.r || 1000, sort: f.sort || 'near' } : { near: null, r: 0, sort: f.sort === 'near' ? '' : f.sort })}
            hint={hint}
          />
        </form>
        {/* ô số liệu (trang /map) nằm cạnh ô tìm (góp ý 18/12/2026): danh sách công trình lên cao hơn */}
        {top && <div className="ex-bar-kpis">{typeof top === 'function' ? top(listArgs) : top}</div>}
      </div>

      <div className="ex-body">
        <section className="ex-list">
          {(layered || head) && (
            <div className="ex-tabs-row">
              {layered && (
                <div className="ex-tabs" role="tablist">
                  <button type="button" role="tab" aria-selected={tab === 'projects'} className={tab === 'projects' ? 'on' : ''} onClick={() => setTab('projects')}>
                    Công trình <span>{rows.length}</span>
                  </button>
                  <button type="button" role="tab" aria-selected={tab === 'ctv'} className={tab === 'ctv' ? 'on' : ''} onClick={() => setTab('ctv')}>
                    Cộng tác viên <span>{ctvs.length}</span>
                  </button>
                  <button type="button" role="tab" aria-selected={tab === 'cus'} className={tab === 'cus' ? 'on' : ''} onClick={() => setTab('cus')}>
                    Khách hàng <span>{cus.length}</span>
                  </button>
                </div>
              )}
              {head}
            </div>
          )}
          {tab === 'cus' && layered ? (
            <CustomerList rows={cus} all={allCus} filter={cf} setFilter={setCf} onPick={pickCus} active={active} onHover={setActive} />
          ) : tab === 'ctv' && layered ? (
            <>
              <FilterBar any={Object.entries(vf).some(([k, v]) => v !== NO_V_FILTER[k])} onClear={() => setVf(NO_V_FILTER)}>
                <Pill label="Loại" value={vf.type} options={[{ value: 'update', label: 'CTV cập nhật' }, { value: 'sales', label: 'CTV kinh doanh' }]} onChange={(v) => setVf({ ...vf, type: v })} />
                <Pill label="Trạng thái" value={vf.status} options={[{ value: 'active', label: 'Tích cực' }, { value: 'registered', label: 'Đã đăng ký' }]} onChange={(v) => setVf({ ...vf, status: v })} />
                <Pill label="Công trình" value={vf.has} options={[{ value: 'yes', label: 'Đã có' }, { value: 'no', label: 'Chưa có' }]} onChange={(v) => setVf({ ...vf, has: v })} />
                <Pill label="Gửi gần nhất" value={vf.last} options={[{ value: '7d', label: '7 ngày qua' }, { value: '30d', label: '30 ngày qua' }, { value: 'none', label: 'Chưa gửi' }]} onChange={(v) => setVf({ ...vf, last: v })} />
                <Pill label="Sắp xếp" value={vf.sort} options={V_SORTS} onChange={(v) => setVf({ ...vf, sort: v })} all="Mặc định" />
              </FilterBar>
              <p className="muted ex-sum">
                {ctvs.filter((c) => c.type !== 'sales').length} CTV cập nhật · {ctvs.filter((c) => c.type === 'sales').length} CTV kinh doanh · {ctvs.filter((c) => c.status === 'active').length} tích cực
              </p>
              <CtvList ctvs={ctvs} onPick={pickCtv} active={active} onHover={setActive} />
            </>
          ) : (
            <>
              {/* khung bộ lọc: ô lọc, Bộ lọc khác, Đang lọc chung 1 khung (góp ý 16/12/2026) */}
              <div className="ex-fbox">
                <div className="ex-filters">
                  <FilterPill
                    label="Tỉnh thành"
                    values={f.prov}
                    options={provOpts}
                    pinned={usedProvinces()}
                    onChange={(v) => {
                      noteProvinces(v)
                      setF({ prov: v, ward: [] })
                    }}
                  />
                  <FilterPill label="Phường, xã" values={f.ward} options={wardOpts} onChange={(v) => setF({ ward: v })} title={f.prov.length ? undefined : 'Chọn tỉnh trước để danh sách phường gọn hơn'} />
                  <FilterPill label="Giai đoạn" values={f.stage} options={stageOpts} quick={[{ label: 'Giai đoạn đầu (móng + phần thô)', values: EARLY_STAGES }]} onChange={(v) => setF({ stage: v })} />
                  <FilterPill label="Nhà thầu" values={f.nt} options={ntOpts} onChange={(v) => setF({ nt: v })} />
                  <FilterPill
                    label="Ngày chụp"
                    single
                    value={f.age}
                    options={ageOpts}
                    hideZero={false}
                    keepOpen={(v) => v === 'custom'}
                    onChange={(v) => setF({ age: v, ...(v === 'custom' ? {} : { from: '', to: '' }) })}
                    footer={
                      f.age === 'custom' ? (
                        <div className="fp-dates">
                          <DateRange label="Khoảng ngày chụp" from={f.from} to={f.to} onChange={(v) => setF({ from: v.from ?? f.from, to: v.to ?? f.to })} />
                        </div>
                      ) : null
                    }
                  />
                  <button type="button" className={`ex-filter-btn ${extraOn ? 'on' : ''}`} aria-expanded={extra || extraOn > 0} onClick={() => setExtra(!extra)}>
                    <svg viewBox="0 0 24 24" width="14" height="14" aria-hidden="true">
                      <path d="M3 6h18v2H3zm4 5h10v2H7zm3 5h4v2h-4z" fill="currentColor" />
                    </svg>
                    Bộ lọc khác{extraOn ? <b>{extraOn}</b> : null}
                  </button>
                </div>
                {(extra || extraOn > 0) && (
                  <div className="ex-filters ex-filters-more">
                    {/* góp ý 18/12/2026: khung lọc còn 2 hàng; Loại công trình, Bán kính, Sắp xếp vào Bộ lọc khác */}
                    <FilterPill label="Loại công trình" width={170} values={f.kind} options={kindOpts} onChange={(v) => setF({ kind: v })} />
                    <FilterPill
                      label="Bán kính"
                      single
                      value={f.near ? String(f.r || 1000) : ''}
                      text={f.near ? km(f.r || 1000) : ''}
                      options={RADII.map((r) => ({ value: String(r), label: km(r) }))}
                      hideZero={false}
                      onChange={setRadius}
                      footer={
                        <div className="fp-near">
                          <button type="button" className="btn btn-secondary btn-sm" onClick={() => nearMe()}>
                            ⌖ Gần tôi (GPS)
                          </button>
                          <small className="muted">{f.near ? `Quanh: ${f.near.name}` : 'Chọn địa điểm ở ô tìm, chuột phải lên bản đồ, hoặc bấm Gần tôi.'}</small>
                        </div>
                      }
                    />
                    <FilterPill label="Sắp xếp" single width={170} value={f.sort} text={f.sort ? lbl(SORTS, f.sort) : ''} options={SORTS.filter((s) => s.value && !(sale && s.noSale))} hideZero={false} onChange={(v) => setF({ sort: v })} />
                    <FilterPill label="Nguồn" values={f.src} options={srcOpts} hideZero={false} onChange={(v) => setF({ src: v })} />
                    <FilterPill label="Số tầng" values={f.floors} options={floorOpts} onChange={(v) => setF({ floors: v })} />
                    <FilterPill label="Quy mô" values={f.scale} options={scaleOpts} onChange={(v) => setF({ scale: v })} />
                    <FilterPill label="Lần chụp" single value={f.shot} options={shotOpts} hideZero={false} onChange={(v) => setF({ shot: v })} />
                    {showCtvFilter && <FilterPill label="CTV" values={f.ctv} options={ctvOpts} onChange={(v) => setF({ ctv: v })} />}
                    {staff && <FilterPill label="Trạng thái" values={f.status} options={statusOpts} onChange={(v) => setF({ status: v })} />}
                    {(sale || staff) && <FilterPill label="Xác minh" single value={f.ver} options={verOpts} hideZero={false} onChange={(v) => setF({ ver: v })} />}
                  </div>
                )}
                {/* góp ý 18/12/2026: không để hàng trống. Bộ lọc đã lưu chỉ hiện khi có; nút Lưu bộ lọc nằm trong hàng Đang lọc */}
                {role && <SavedList sf={saved} query={filterQuery} canShare={role === 'admin'} onApply={applySaved} />}
                <ActiveFilters chips={chips} onClear={clearAll} action={role && chips.some((c) => c.key !== 'bb') ? <SaveButton sf={saved} query={filterQuery} canShare={role === 'admin'} /> : null} />
              </div>
              {scopes.length > 0 && (
                <div className="ex-scopes">
                  {scopes.map((s) => (
                    <span key={s.key} className="ex-scope">
                      {s.label}: <b>{s.name}</b> · {items.length} công trình
                      <button type="button" onClick={s.onClear} aria-label={`Bỏ lọc ${s.label}`} title="Bỏ lọc">
                        ✕
                      </button>
                    </span>
                  ))}
                  {!busy && noPos.length > 0 && <small className="muted">{noPos.length} công trình chưa có vị trí nên không có ghim trên bản đồ.</small>}
                </div>
              )}
              <div className={`ex-head ${layered ? 'ex-head-tight' : ''}`}>
                <h2 className="ex-head-sub">
                  {!layered && `${rows.length} công trình `}
                  {rows.some((it) => it.d) && (
                    <span className="muted ex-busy">
                      {rows.filter((it) => !it.d).length} công trình CTV chụp + {rows.filter((it) => it.d).length} Dezon{' '}
                    </span>
                  )}
                  {busy && <span className="muted ex-busy">đang tải…</span>}
                </h2>
                <Legend ageColors={ageColors} staleDays={staleDays} wait={mapPoints.some((p) => p.status === 'cho_duyet')} dz={mapDz.length} ctv={showCtv} cus={showCus} />
              </div>
              {busy && !rows.length ? (
                <div className="ex-grid" aria-hidden="true">
                  {Array.from({ length: 6 }, (_, i) => (
                    <div key={i} className="ex-card ex-skel">
                      <div className="ex-img" />
                      <i />
                      <i />
                    </div>
                  ))}
                </div>
              ) : rows.length ? (
                <div className={`ex-grid ${busy ? 'ex-dim' : ''}`}>
                  {rows.slice(0, shown).map((it) => (
                    <SiteCard
                      key={it.key}
                      p={it.p}
                      {...(it.d ? dezonCard(it.d, { prov: provName[it.d.province] }) : card(it.p))}
                      {...(it.loose ? { area: 'Chưa có vị trí trên bản đồ' } : null)}
                      on={active === it.key}
                      onHover={setActive}
                      onLocate={it.loose ? undefined : () => setFocus({ id: it.key, n: (focus?.n || 0) + 1 })}
                      dist={f.near && !it.loose ? distText(distM(f.near.lat, f.near.lng, it.p.lat, it.p.lng)) : null}
                    />
                  ))}
                </div>
              ) : (
                <p className="muted ex-empty">
                  {f.near ? 'Chưa có công trình nào quanh vị trí này. Thử tăng bán kính.' : f.bb ? 'Không có công trình nào trong khung bản đồ đang xem. Kéo / thu nhỏ bản đồ rồi bấm "Tìm trong khu vực này".' : 'Không có công trình nào theo bộ lọc.'}{' '}
                  {chips.length > 0 && (
                    <button type="button" className="linklike" onClick={clearAll}>
                      Xoá tất cả bộ lọc
                    </button>
                  )}
                </p>
              )}
              {rows.length > shown && (
                <div className="ex-more">
                  <button type="button" className="btn btn-secondary" onClick={() => setMore({ key: pageKey, n: shown + PAGE })}>
                    Xem thêm {Math.min(PAGE, rows.length - shown)} công trình
                  </button>
                </div>
              )}
              {typeof footer === 'function' ? footer(listArgs) : footer}
            </>
          )}
        </section>
        <aside className={`ex-map ${full ? 'full' : ''}`}>
          <SiteMap
            points={mapPoints}
            provinces={provinces}
            selected={selectedProv}
            onProvince={(code) => {
              const on = f.prov.includes(code)
              if (!on) noteProvinces([code])
              setF({ prov: on ? f.prov.filter((x) => x !== code) : [...f.prov, code], ward: [] })
            }}
            fitKey={mapFit}
            busy={busy}
            full={full}
            onFull={setFull}
            near={f.near ? { ...f.near, radius: f.r || 1000 } : null}
            onPlace={(p) => setF(p ? { near: { name: p.name, lat: p.lat, lng: p.lng }, r: f.r || 1000, q: '' } : { near: null, r: 0 })}
            pop={pop}
            staleDays={staleDays}
            active={active}
            onHover={setActive}
            focus={focus}
            fresh={fresh}
            dezon={mapDz}
            ageColors={ageColors}
            ctvPins={showCtv ? ctvs : undefined}
            ctvPop={sale ? saleCtvTip : ctvTip}
            customers={showCus ? cus : undefined}
            cusPop={cusTip}
            onView={onView}
            overlay={
              <div className="box-search">
                {boxDiff && (
                  <button type="button" className="btn btn-primary btn-sm box-go" onClick={() => setF({ bb: view })}>
                    Tìm trong khu vực này
                  </button>
                )}
                <label className="box-auto">
                  <input
                    type="checkbox"
                    checked={autoBox}
                    onChange={(e) => {
                      setAutoBox(e.target.checked)
                      localStorage.setItem(AUTO_BOX, e.target.checked ? '1' : '0')
                      if (e.target.checked && view) setF({ bb: view })
                      if (!e.target.checked) setF({ bb: null })
                      toast(e.target.checked ? 'Đã bật lọc theo khung: kéo bản đồ là danh sách theo vùng đang xem.' : 'Đã tắt lọc theo khung.')
                    }}
                  />{' '}
                  Lọc theo khung khi kéo bản đồ
                </label>
              </div>
            }
          />
        </aside>
      </div>
    </div>
  )
}

/** Chú thích ghim đang có trên bản đồ (thay bảng Lớp bản đồ) */
function Legend({ ageColors, staleDays, wait, dz, ctv, cus }) {
  if (ageColors)
    return (
      <span className="ex-legend">
        <span className="ex-key">
          <PinMark /> Trong vòng {staleDays} ngày
        </span>
        <span className="ex-key">
          <PinMark kind="stale" /> Quá {staleDays} ngày
        </span>
        <span className="ex-key">
          <PinMark kind="dz" /> Từ 2 tháng trước
        </span>
      </span>
    )
  return (
    <span className="ex-legend">
      <span className="ex-key" title={`CTV đã chụp trong ${staleDays} ngày`}>
        <PinMark /> Chưa tới lúc chụp
      </span>
      <span className="ex-key" title={`CTV chụp đã quá ${staleDays} ngày`}>
        <PinMark kind="stale" /> Cần chụp
      </span>
      {wait && (
        <span className="ex-key" title="Hồ sơ CTV gửi, admin chưa duyệt: ghim viền nét đứt">
          <PinMark kind="wait" /> Chờ duyệt
        </span>
      )}
      {dz > 0 && (
        <span className="ex-key" title="Công trình nhà thầu đăng trên dezon.vn, chưa CTV nào chụp">
          <PinMark kind="dz" /> Dezon
        </span>
      )}
      {ctv && <span className="ex-key">● Cộng tác viên</span>}
      {cus && <span className="ex-key">● Khách hàng</span>}
      <span className="ex-key muted" title="Số trên vòng tròn: số công trình gom lại ở chỗ đó, bấm để phóng tới">
        <span className="cl-mini">5</span> Cụm công trình
      </span>
    </span>
  )
}
