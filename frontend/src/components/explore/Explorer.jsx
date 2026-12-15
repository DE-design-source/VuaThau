// Khung trang Bản đồ kiểu Airbnb (admin + sale):
//   trên: thanh tìm dạng viên thuốc (Địa chỉ | các ô lọc | nút tìm tròn) + nút Bộ lọc;
//   trái: "N công trình" + lưới thẻ ảnh (3 cột trên màn rộng); phải: bản đồ bo góc đứng yên khi cuộn, nhãn mã hồ sơ.
import { useEffect, useMemo, useRef, useState } from 'react'
import SiteMap from './SiteMap'
import SiteCard from './SiteCard'
import { useNavigate } from 'react-router-dom'
import useFullscreen from '@/hooks/useFullscreen'
import useKeep from '@/hooks/useKeep'
import { Icon, Select } from '@/components/ui'
import { ctvTip, cusTip, dezonCard } from '@/utils/siteTip'
import { distM, distText, hsId, isStale as stale } from '@/utils/format'
import { CtvList, CustomerList, FilterBar, LayerLegend, LayerPanel, PinMark, Pill } from './layers'
import { NO_CUS_FILTER, NO_P_FILTER, NO_V_FILTER, P_AGES, P_SORTS, V_SORTS, ctvKey, ctvProvinces, cusMatch, ctvVisible, facet, fold, ntName, pMatch, sortCtvs, sortCustomers, sortProjects, useLayers, vMatch } from '@/utils/mapLayers'

const PAGE = 24
const POINT_Q = /goo\.gl|google\.[a-z.]+\/maps|^\s*\(?-?\d{1,2}\.\d+\s*[,;\s]\s*-?\d{1,3}\.\d+/i // toạ độ / link Google Maps
const NONE = []
const SAME_SITE_M = 60 // công trình Dezon cách hồ sơ CTV dưới chừng này: coi là đã có CTV chụp, không hiện riêng

/** Ô tìm nhanh (q đã bỏ dấu): khớp chữ trong xs, hoặc từ 4 số trở lên khớp SĐT */
function qHit(q, xs, phone) {
  if (!q || fold(xs.join(' ')).includes(q)) return true
  const digits = q.replace(/\D/g, '')
  return digits.length >= 4 && (phone || '').replace(/\D/g, '').includes(digits)
}


/**
 * points; provinces; staleDays
 * selects: [{ key, label, value, options: [{ value, label }], onChange(v) }] ô lọc trong thanh tìm
 * selectedProvince, onProvince(code): bấm tỉnh trên bản đồ; fitKey: đổi khi đổi bộ lọc (bản đồ canh lại)
 * pop(p): HTML thẻ khi bấm nhãn; card(p): props cho SiteCard (xem cardProps trong utils/siteTip)
 * fresh: Set id mới (thời gian thực); filterPanel: nội dung nút Bộ lọc; filterCount: số bộ lọc đang bật
 * footer: phần cuối danh sách (số liệu...); busy: đang tải
 * dezon: công trình nhà thầu đăng trên dezon.vn: dùng chung với hồ sơ CTV (ghim xanh dương + thẻ trong danh sách),
 *   trừ công trình đã có CTV chụp (cách hồ sơ CTV dưới SAME_SITE_M). Truyền [] khi đang lọc theo CTV / trạng thái.
 * ctvPins (admin / kế toán, layout 21/11/2026): có thì thêm tab Công trình | Cộng tác viên, ghim CTV và bảng Lớp bản đồ;
 *   ô tìm lọc ngay danh sách (địa chỉ, công ty, nhà thầu, CTV, SĐT), Enter thì tìm địa điểm trên bản đồ.
 * noPos: công trình chưa có vị trí (không có ghim, chỉ hiện trong danh sách).
 * hint: chữ gợi ý ô tìm (trang khách chỉ tìm được địa điểm, không tìm được công ty / nhà thầu).
 * scopes: [{ key, id, label, name, onClear }] đang xem riêng 1 nhà thầu / 1 CTV: mở tab Công trình, bỏ ô lọc cũ để hiện đủ.
 */
export default function Explorer({ points: allPoints, noPos = NONE, scopes = NONE, provinces, staleDays = 30, selects = [], selectedProvince, onProvince, fitKey, pop, card, fresh, filterPanel, filterCount = 0, footer, busy, dezon = NONE, ctvPins, customers, ageColors = false, hint }) {
  // bấm Lùi / link về bản đồ: mở lại đúng tab, bộ lọc, số thẻ đang xem
  const [kept, keep] = useKeep()
  const [addr, setAddr] = useState(kept?.addr ?? '')
  const layered = Array.isArray(ctvPins)
  const [layers, setLayers] = useLayers(kept?.layers)
  const [tab, setTab] = useState(kept?.tab ?? 'projects')
  const navigate = useNavigate()
  const [near, setNear] = useState(kept?.near ?? null) // { name, lat, lng, radius }: công trình khách / vị trí đã tìm, chỉ công trình quanh đó
  // tìm nhanh trong danh sách (chỉ trang có lớp CTV): bỏ dấu, chữ thường. Đã chọn vị trí (lọc theo bán kính) hoặc ô tìm là
  // toạ độ / link Google Maps thì không lọc theo chữ nữa (chữ địa chỉ không có trong công trình nào -> danh sách trống)
  const q = layered && !near && !POINT_Q.test(addr) ? fold(addr.trim()) : ''
  // bộ lọc tab Công trình (góp ý 23-24/11/2026): tỉnh thành (ô của thanh tìm), giai đoạn, lần chụp, ngày chụp, CTV
  const [pf, setPf] = useState(kept?.pf ?? NO_P_FILTER)
  // Danh sách tính sẵn (useMemo): rê chuột (đổi active) không vẽ lại ghim, thẻ đang mở trên bản đồ không tự tắt (góp ý 23/11/2026)
  const [points, loose] = useMemo(() => {
    const ok = (p) =>
      (!layered || layers[stale(p.last_at || p.at, staleDays) ? 'shoot' : 'pending']) &&
      pMatch(p, pf, staleDays) &&
      (!q || fold([p.address, p.contractor, p.ctv_name, p.stage, hsId(p.id)].join(' ')).includes(q))
    return [allPoints.filter(ok), noPos.filter(ok)]
  }, [allPoints, noPos, layered, layers, staleDays, pf, q])
  const every = useMemo(() => [...allPoints, ...noPos], [allPoints, noPos]) // lựa chọn của các ô lọc
  const search = useRef(null) // MapSearch: search.current.find(chữ)
  const [active, setActive] = useState(null)
  const [focus, setFocus] = useState(null)
  // số thẻ đang hiện, gắn với bộ lọc: đổi bộ lọc thì về trang đầu
  const [more, setMore] = useState(kept?.more ?? { key: fitKey, n: PAGE })
  const shown = more.key === fitKey ? more.n : PAGE
  const [open, setOpen] = useState(false)
  const pop$ = useRef(null)
  const [full, setFull] = useFullscreen() // bản đồ toàn màn hình
  const [fold$, setFold$] = useState(0) // tăng: thu gọn bảng Lớp bản đồ
  // Vừa mở "Công trình của CTV" / bản đồ của 1 nhà thầu: về tab Công trình, bỏ ô tìm + ô lọc cũ, bật lớp công trình
  // (không thì lọc cũ / lớp đang tắt làm danh sách trống, góp ý 01/12/2026)
  const scopeKey = scopes.map((s) => `${s.key}=${s.id}`).join('&')
  const [seenScope, setSeenScope] = useState(kept?.scopeKey ?? '')
  const clearedScope = useRef(kept?.scopeKey ?? '')
  if (scopeKey !== seenScope) {
    setSeenScope(scopeKey)
    if (scopeKey) {
      setTab('projects')
      setAddr('')
      setPf(NO_P_FILTER)
      setLayers({ pending: true, shoot: true }, { save: false })
    }
  }
  useEffect(() => {
    if (scopeKey && scopeKey !== clearedScope.current) search.current?.clear() // bỏ lọc quanh vị trí đã tìm
    clearedScope.current = scopeKey
  }, [scopeKey])

  // Bấm ra ngoài: đóng Bộ lọc
  useEffect(() => {
    if (!open) return
    // dropdown mở từ trong Bộ lọc vẽ ở ngoài khung này: bấm vào nó không tính là bấm ra ngoài
    const close = (e) => !pop$.current?.contains(e.target) && !e.target.closest?.('[data-popover]') && setOpen(false)
    document.addEventListener('mousedown', close)
    return () => document.removeEventListener('mousedown', close)
  }, [open])

  // Dezon chưa có CTV chụp (không trùng chỗ hồ sơ nào)
  const dzAll = useMemo(
    () => (dezon || NONE).filter((d) => d.lat != null && !allPoints.some((p) => distM(d.lat, d.lng, p.lat, p.lng) < SAME_SITE_M)),
    [dezon, allPoints],
  )
  const dz = useMemo(
    () =>
      // lọc theo CTV / giai đoạn / lần chụp thì bỏ công trình Dezon (chưa CTV nào chụp, không có giai đoạn)
      (layered && !layers.dezon) || pf.ctv || pf.stage || pf.shot
        ? NONE
        : dzAll.filter((d) => pMatch({ at: d.posted_at, contractor: d.contractor }, pf) && (!q || fold([d.title, d.contractor, d.address].join(' ')).includes(q))),
    [dzAll, layered, layers, pf, q],
  )
  // cộng tác viên theo lớp đang bật + ô lọc tab CTV + ô tìm
  const [vf, setVf] = useState(kept?.vf ?? NO_V_FILTER)
  const ctvProv = useMemo(() => (layered ? ctvProvinces(ctvPins, provinces, allPoints) : new Map()), [layered, ctvPins, provinces, allPoints])
  const ctvs = useMemo(
    () =>
      layered ? sortCtvs(ctvPins.filter((c) => ctvVisible(c, layers) && vMatch(c, vf, ctvProv.get(c.id)) && qHit(q, [c.name, c.address, c.kind], c.phone)), vf.sort) : NONE,
    [layered, ctvPins, layers, vf, q, ctvProv],
  )
  const counts = layered
    ? {
        pending: allPoints.filter((p) => !stale(p.last_at || p.at, staleDays)).length,
        shoot: allPoints.filter((p) => stale(p.last_at || p.at, staleDays)).length,
        dezon: dzAll.length,
        ctvUpdate: ctvPins.filter((c) => ctvKey(c) === 'ctvUpdate').length,
        ctvSales: ctvPins.filter((c) => ctvKey(c) === 'ctvSales').length,
        ctvActive: ctvPins.filter((c) => c.status === 'active').length,
        ctvReg: ctvPins.filter((c) => c.status !== 'active').length,
      }
    : null
  // khách hàng: lớp Khách hàng + ô Phụ trách + ô tìm
  const [cf, setCf] = useState(kept?.cf ?? NO_CUS_FILTER) // bộ lọc tab Khách hàng
  useEffect(() => {
    keep({ addr, layers, tab, near, pf, more, scopeKey, vf, cf })
  })
  const allCus = layered ? customers || NONE : NONE
  const cus = useMemo(
    () =>
      layered && layers.customer
        ? sortCustomers(allCus.filter((k) => cusMatch(k, cf) && qHit(q, [k.name, k.address, k.area, k.owner, k.kind], k.phone)), cf.sort)
        : NONE,
    [layered, layers, allCus, cf, q],
  )
  if (counts) counts.customer = allCus.length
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
  // 1 danh sách chung: hồ sơ CTV (khoá = id) + Dezon (khoá = "dz" + id), mới nhất trước
  const items = [
    ...points.map((p) => ({ key: p.id, p, at: p.last_at || p.at })),
    ...loose.map((p) => ({ key: p.id, p, at: p.last_at || p.at, loose: true })),
    ...dz.map((d) => ({ key: `dz${d.id}`, d, p: d, at: d.posted_at })),
  ]
  const dist = near ? new Map(items.map((it) => [it.key, it.loose ? Infinity : distM(near.lat, near.lng, it.p.lat, it.p.lng)])) : null
  const rows = near
    ? items.filter((it) => dist.get(it.key) <= near.radius).sort((a, b) => dist.get(a.key) - dist.get(b.key))
    : sortProjects(items, pf.sort)
  const dzRows = rows.filter((it) => it.d).length // số trên tab Công trình gồm cả công trình Dezon: ghi rõ ở tab + dòng chia
  const provName = Object.fromEntries((provinces || []).map((p) => [p.code, p.name]))
  const stageOpts = useMemo(() => facet(every, (p) => (p.stage || '').trim(), 'Chưa rõ giai đoạn'), [every])
  const ctvOpts = useMemo(
    () =>
      [...new Map(every.filter((p) => p.ctv_id).map((p) => [p.ctv_id, p.ctv_name])).entries()]
        .map(([id, name]) => ({ value: String(id), label: `${name || 'CTV ' + id} (${every.filter((p) => p.ctv_id === id).length})` }))
        .sort((a, b) => a.label.localeCompare(b.label, 'vi')),
    [every],
  )
  // ô Nhà thầu (góp ý 25/11/2026): tên nhà thầu trên bảng hiệu CTV chụp + nhà thầu đăng dezon.vn, nhiều công trình trước
  const ntOpts = useMemo(() => facet([...every, ...dzAll], ntName, 'Chưa rõ nhà thầu'), [every, dzAll])
  // ô Tỉnh thành tab Công trình: dùng chung ô của thanh tìm (lọc ở máy chủ), 2 chỗ luôn khớp nhau
  const provSel = selects.find((s) => s.key === 'province')
  // Lần chụp: như chú thích ghim (vàng / xanh lá)
  const shotOpts = useMemo(() => {
    const n = every.filter((p) => stale(p.last_at || p.at, staleDays)).length
    return [
      { value: 'pending', label: `Chưa tới lúc chụp (${every.length - n})` },
      { value: 'shoot', label: `Cần chụp (${n})` },
    ]
  }, [every, staleDays])
  // Tỉnh thành tab CTV: theo địa chỉ CTV / nơi CTV chụp nhiều nhất (ctvProvinces)
  const ctvProvOpts = useMemo(() => {
    const n = new Map()
    for (const c of layered ? ctvPins : NONE) n.set(ctvProv.get(c.id) || '', (n.get(ctvProv.get(c.id) || '') || 0) + 1)
    const nm = Object.fromEntries((provinces || []).map((p) => [p.code, p.name]))
    return [...n.entries()]
      .map(([code, k]) => ({ value: code || '-', label: `${code ? nm[code] || code : 'Chưa rõ tỉnh'} (${k})`, none: !code }))
      .sort((a, b) => a.none - b.none || a.label.localeCompare(b.label, 'vi'))
      .map(({ value, label }) => ({ value, label }))
  }, [layered, ctvPins, ctvProv, provinces])

  return (
    <div className="ex">
      <div className="ex-bar">
        <form
          className="ex-search"
          onSubmit={(e) => {
            e.preventDefault()
            setFold$(fold$ + 1)
            search.current?.find(addr)
          }}
        >
          <label className="ex-seg ex-seg-addr">
            <span>Địa chỉ</span>
            <input
              value={addr}
              onChange={(e) => setAddr(e.target.value)}
              placeholder={hint || (layered ? 'Địa chỉ công trình khách, công ty, nhà thầu, CTV, SĐT, toạ độ / link Google Maps…' : 'Địa chỉ, công ty, nhà thầu, SĐT, toạ độ / link Google Maps…')}
              aria-label={hint || 'Tìm địa chỉ, công ty, nhà thầu'}
            />
          </label>
          {/* ô Tỉnh thành chỉ còn 1 chỗ: hàng lọc dưới (góp ý 01/12/2026: 2 ô tỉnh trùng nhau) */}
          {selects
            .filter((s) => s.key !== 'province')
            .map((s) => (
              <Select key={s.key} variant="seg" className="ex-seg" label={s.label} value={s.value} onChange={s.onChange} options={s.options} />
            ))}
          <button className="ex-go" type="submit">
            <Icon name="search" size={18} /> Tìm kiếm
          </button>
        </form>
      </div>

      <div className="ex-body">
        <section className="ex-list">
          {layered && (
            <div className="ex-tabs" role="tablist">
              <button
                type="button"
                role="tab"
                aria-selected={tab === 'projects'}
                className={tab === 'projects' ? 'on' : ''}
                onClick={() => setTab('projects')}
                title={dzRows ? `${rows.length - dzRows} công trình CTV chụp + ${dzRows} công trình Dezon` : undefined}
              >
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
          {tab === 'cus' && layered ? (
            <CustomerList rows={cus} all={allCus} filter={cf} setFilter={setCf} onPick={pickCus} active={active} onHover={setActive} />
          ) : tab === 'ctv' && layered ? (
            <>
              <FilterBar any={Object.entries(vf).some(([k, v]) => v !== NO_V_FILTER[k])} onClear={() => setVf(NO_V_FILTER)}>
                <Pill label="Tỉnh thành" value={vf.prov} options={ctvProvOpts} onChange={(v) => setVf({ ...vf, prov: v })} />
                <Pill
                  label="Loại"
                  value={vf.type}
                  options={[
                    { value: 'update', label: 'CTV cập nhật' },
                    { value: 'sales', label: 'CTV kinh doanh' },
                  ]}
                  onChange={(v) => setVf({ ...vf, type: v })}
                />
                <Pill
                  label="Trạng thái"
                  value={vf.status}
                  options={[
                    { value: 'active', label: 'Tích cực' },
                    { value: 'registered', label: 'Đã đăng ký' },
                  ]}
                  onChange={(v) => setVf({ ...vf, status: v })}
                />
                <Pill
                  label="Công trình"
                  value={vf.has}
                  options={[
                    { value: 'yes', label: 'Đã có' },
                    { value: 'no', label: 'Chưa có' },
                  ]}
                  onChange={(v) => setVf({ ...vf, has: v })}
                />
                <Pill
                  label="Gửi gần nhất"
                  value={vf.last}
                  options={[
                    { value: '7d', label: '7 ngày qua' },
                    { value: '30d', label: '30 ngày qua' },
                    { value: 'none', label: 'Chưa gửi' },
                  ]}
                  onChange={(v) => setVf({ ...vf, last: v })}
                />
                <Pill label="Sắp xếp" value={vf.sort} options={V_SORTS} onChange={(v) => setVf({ ...vf, sort: v })} all="Mặc định" />
              </FilterBar>
              {/* số CTV đã có trên tab: ở đây chỉ chia theo loại */}
              <p className="muted ex-sum">
                {ctvs.filter((c) => c.type !== 'sales').length} CTV cập nhật · {ctvs.filter((c) => c.type === 'sales').length} CTV kinh doanh ·{' '}
                {ctvs.filter((c) => c.status === 'active').length} tích cực
              </p>
              <CtvList ctvs={ctvs} onPick={pickCtv} active={active} onHover={setActive} />
            </>
          ) : (
            <>
          {/* góp ý 23-24/11/2026: bỏ dòng "N công trình" (đã có số trên tab), thay bằng hàng ô lọc như tab Khách hàng */}
          <FilterBar
            any={!!provSel?.value || Object.entries(pf).some(([k, v]) => v !== NO_P_FILTER[k])}
            onClear={() => {
              setPf(NO_P_FILTER)
              if (provSel?.value) provSel.onChange('')
            }}
          >
            {provSel && <Pill label="Tỉnh thành" value={provSel.value} options={provSel.options.filter((o) => o.value)} onChange={provSel.onChange} all="Cả nước" />}
            <Pill label="Giai đoạn" value={pf.stage} options={stageOpts} onChange={(v) => setPf({ ...pf, stage: v })} />
            <Pill label="Lần chụp" value={pf.shot} options={shotOpts} onChange={(v) => setPf({ ...pf, shot: v })} />
            <Pill label="Ngày chụp" value={pf.age} options={P_AGES} onChange={(v) => setPf({ ...pf, age: v })} />
            {layered && <Pill label="CTV" value={pf.ctv} options={ctvOpts} onChange={(v) => setPf({ ...pf, ctv: v })} />}
            <Pill label="Nhà thầu" value={pf.nt} options={ntOpts} onChange={(v) => setPf({ ...pf, nt: v })} />
            <Pill label="Sắp xếp" value={pf.sort} options={P_SORTS} onChange={(v) => setPf({ ...pf, sort: v })} all="Mới chụp nhất" />
            {/* nút Bộ lọc (CTV, trạng thái, thời gian thực, khoảng ngày) nằm chung hàng lọc */}
            {filterPanel && (
              <div className="ex-filter" ref={pop$}>
                <button type="button" className={`ex-filter-btn ${filterCount ? 'on' : ''}`} onClick={() => setOpen(!open)} aria-expanded={open}>
                  <svg viewBox="0 0 24 24" width="14" height="14" aria-hidden="true">
                    <path d="M3 6h18v2H3zm4 5h10v2H7zm3 5h4v2h-4z" fill="currentColor" />
                  </svg>
                  Bộ lọc khác{filterCount ? <b>{filterCount}</b> : null}
                </button>
                {open && <div className="ex-filter-pop">{filterPanel}</div>}
              </div>
            )}
          </FilterBar>
          {scopes.length > 0 && (
            <div className="ex-scopes">
              {scopes.map((s) => (
                <span key={s.key} className="ex-scope">
                  {s.label}: <b>{s.name}</b> · {every.length} công trình
                  <button type="button" onClick={s.onClear} aria-label={`Bỏ lọc ${s.label}`} title="Bỏ lọc">
                    ✕
                  </button>
                </span>
              ))}
              {!busy && noPos.length > 0 && <small className="muted">{noPos.length} công trình chưa có vị trí nên không có ghim trên bản đồ.</small>}
            </div>
          )}
          <div className={`ex-head ${layered ? 'ex-head-tight' : ''}`}>
            {/* trang có lớp: số đã có trên tab, h2 trống thì bỏ hẳn (không để khoảng trống giữa hàng lọc và chú thích) */}
            {(!layered || busy || near || dzRows > 0) && (
              <h2 className="ex-head-sub">
                {!layered && `${rows.length} công trình `}
                {layered && dzRows > 0 && (
                  <span className="muted ex-busy">
                    {rows.length - dzRows} công trình CTV chụp + {dzRows} Dezon{' '}
                  </span>
                )}
                {busy && <span className="muted ex-busy">đang tải…</span>}
                {near && (
                  <span className="ex-near">
                    trong {distText(near.radius)} quanh <b>{near.name.split(',')[0]}</b>
                    <button type="button" onClick={() => search.current?.clear()}>
                      Bỏ lọc vị trí ✕
                    </button>
                  </span>
                )}
              </h2>
            )}
            {layered ? (
              <LayerLegend layers={layers} wait={points.some((p) => p.status === 'cho_duyet')} />
            ) : ageColors ? (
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
            ) : (
            <span className="ex-legend">
              <span className="ex-key" title={`CTV đã chụp trong ${staleDays} ngày`}>
                <PinMark /> Chưa tới lúc chụp
              </span>
              <span className="ex-key" title={`CTV chụp đã quá ${staleDays} ngày`}>
                <PinMark kind="stale" /> Cần chụp
              </span>
              {points.some((p) => p.status === 'cho_duyet') && (
                <span className="ex-key" title="Hồ sơ CTV gửi, admin chưa duyệt">
                  <PinMark kind="wait" /> Chờ duyệt
                </span>
              )}
              {dz.length > 0 && (
                <span className="ex-key" title="Công trình nhà thầu đăng trên dezon.vn, chưa CTV nào chụp">
                  <PinMark kind="dz" /> Dezon ({dz.length})
                </span>
              )}
            </span>
            )}
          </div>
          {rows.length ? (
            <div className="ex-grid">
              {rows.slice(0, shown).map((it) => (
                <SiteCard
                  key={it.key}
                  p={it.p}
                  {...(it.d ? dezonCard(it.d, { prov: provName[it.d.province] }) : card(it.p))}
                  {...(it.loose ? { area: 'Chưa có vị trí trên bản đồ' } : null)}
                  on={active === it.key}
                  onHover={setActive}
                  onLocate={it.loose ? undefined : () => setFocus({ id: it.key, n: (focus?.n || 0) + 1 })}
                  dist={dist ? distText(dist.get(it.key)) : null}
                />
              ))}
            </div>
          ) : (
            <p className="muted ex-empty">{near ? 'Chưa có công trình nào quanh vị trí này. Thử tăng bán kính trên bản đồ.' : 'Không có công trình nào theo bộ lọc.'}</p>
          )}
          {rows.length > shown && (
            <div className="ex-more">
              <button type="button" className="btn btn-secondary" onClick={() => setMore({ key: fitKey, n: shown + PAGE })}>
                Xem thêm {Math.min(PAGE, rows.length - shown)} công trình
              </button>
            </div>
          )}
          {/* footer(…) nhận đúng danh sách đang hiện (sau ô tìm, ô lọc, lọc vị trí): số liệu cùng 1 nguồn với tab (góp ý 01/12/2026) */}
          {typeof footer === 'function' ? footer({ sites: rows.filter((it) => !it.d).map((it) => it.p), dezon: rows.filter((it) => it.d).length, total: rows.length }) : footer}
            </>
          )}
        </section>
        <aside className={`ex-map ${full ? 'full' : ''}`}>
          <SiteMap
            points={points}
            provinces={provinces}
            selected={selectedProvince}
            onProvince={onProvince}
            fitKey={fitKey}
            busy={busy}
            full={full}
            onFull={setFull}
            onPin={() => setFold$((n) => n + 1)}
            near={near}
            pop={pop}
            staleDays={staleDays}
            active={active}
            onHover={setActive}
            focus={focus}
            fresh={fresh}
            search={search}
            onPlace={setNear}
            onPlaceOff={() => setAddr('')} // chữ địa chỉ còn lại sẽ thành lọc theo chữ, danh sách trống
            dezon={dz}
            ageColors={ageColors}
            ctvPins={layered ? ctvs : undefined}
            ctvPop={ctvTip}
            customers={layered ? cus : undefined}
            cusPop={cusTip}
            overlay={layered ? <LayerPanel layers={layers} set={setLayers} counts={counts} foldKey={fold$} /> : null}
          />
        </aside>
      </div>
    </div>
  )
}
