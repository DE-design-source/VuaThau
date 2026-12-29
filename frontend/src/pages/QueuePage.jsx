// Admin: hồ sơ chờ duyệt (/queue) theo thiết kế "Hàng chờ" (Claude Design 26/12/2026).
//   Đầu trang: tiêu đề + số hồ sơ cần duyệt / chờ trên 7 ngày, nút Duyệt lần lượt. Hàng lọc: ô tìm + Sắp xếp, Khu vực, CTV,
//   Nguồn hồ sơ, Loại chụp, Ngày tạo (đổi là lọc ngay). Khung danh sách: tab Cần duyệt / Chờ phân loại, Từng hồ sơ / Gom theo CTV,
//   bật tắt ảnh; chip lọc nhanh có số đếm; bảng (3 ảnh, địa chỉ, nhà thầu, mã, CTV, ảnh đạt, cần xem lại, đã chờ, tiền, Mở duyệt / Từ chối).
//   Chọn nhiều chỉ hồ sơ không cảnh báo; thanh nổi đáy: Đã chọn N hồ sơ + Duyệt; duyệt xong có Hoàn tác.
// Góp ý 28/12/2026: chip "Dưới 4 hình", nút Từ chối ở từng dòng (mở hồ sơ ở tab Từ chối, vẫn phải chọn lý do).
// Bộ lọc nằm trên URL. Tải từng trang PAGE hồ sơ, cuộn tới cuối bảng tự tải tiếp.
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import adminApi from '@/api/adminApi'
import houseApi from '@/api/houseApi'
import { toast } from '@/services/toast'
import { daysAgo, effScope, hsNumber, money } from '@/utils/format'
import { isLoose } from '@/utils/loose'
import { houseTags } from '@/utils/warn'
import { AuthImage, PageState, Select, hsId } from '@/components/ui'
import './queue.css'

const vnDay = (s) => (s ? new Date(s).toLocaleDateString('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' }) : '')
const norm = (s) =>
  (s || '')
    .toLowerCase()
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/đ/g, 'd')

const noBank = (r) => !r.ctv_bank && r.source !== 'inbox'
const waitDays = (r) => daysAgo(r.submitted_at || r.created_at) ?? 0
/** Các mục cần xem lại của 1 hồ sơ (cảnh báo trùng / AI, chưa có tiền, thiếu STK). */
const needs = (r) => [...houseTags(r).map((t) => t.text), !r.amount && 'Chưa có tiền', noBank(r) && 'Thiếu STK'].filter(Boolean)
const hasWarn = (r) => needs(r).length > 0

const TABS = [
  ['', 'Cần duyệt', (r) => !isLoose(r)],
  ['phan-loai', 'Chờ phân loại (Messenger)', isLoose],
]

// Chip lọc nhanh (thiết kế) + "Dưới 4 hình" (góp ý 28/12/2026)
const CHIPS = [
  ['', 'Tất cả', () => true],
  ['sach', 'Không cảnh báo', (r) => !hasWarn(r)],
  ['canh-bao', 'Có cảnh báo AI', (r) => houseTags(r).length > 0],
  ['trung', 'Nghi trùng', (r) => !!r.dup && !isLoose(r)],
  ['stk', 'Thiếu STK', noBank],
  ['tien', 'Chưa có tiền', (r) => !r.amount],
  ['7-ngay', 'Chờ trên 7 ngày', (r) => waitDays(r) > 7],
  ['duoi-4', 'Dưới 4 hình', (r) => (r.photos_total ?? 0) < 4],
]

const DAYS = { 'hom-nay': 0, '7': 7, '30': 30 }
const PICS_KEY = 'queue-pics'
const PAGE = 200

export default function QueuePage() {
  const [sp, setSp] = useSearchParams()
  const get = (k) => sp.get(k) || ''
  const f = { q: get('q'), sort: get('sort') || 'cu', kv: get('kv'), ctv: get('ctv'), src: get('src'), chup: get('chup'), ngay: get('ngay'), tab: get('tab'), nhanh: get('nhanh'), gom: get('gom') }
  const [q, setQ] = useState(f.q)
  const [pics, setPicsState] = useState(() => localStorage.getItem(PICS_KEY) !== '0')
  const setPics = (v) => (localStorage.setItem(PICS_KEY, v ? '1' : '0'), setPicsState(v))
  const serverSort = f.sort === 'moi' ? 'moi' : 'cu'
  const { data: d, err, reload } = usePage(() => adminApi.queue({ limit: PAGE, sort: serverSort }), [serverSort])
  const [act, busy] = useAct(reload)
  const [sel, setSel] = useState(() => new Set())
  const [last, setLast] = useState(null) // { ids, sum } vừa duyệt nhiều: Hoàn tác
  const set = (chg) => {
    const next = { ...f, q, ...chg }
    if (next.sort === 'cu') delete next.sort
    setSp(Object.fromEntries(Object.entries(next).filter(([, v]) => v)), { replace: true })
    setSel(new Set())
  }
  // ô tìm: lọc ngay khi gõ (lọc trên máy), ghi lên URL sau 300ms
  useEffect(() => {
    if (q === f.q) return undefined
    const t = setTimeout(() => set({ q }), 300)
    return () => clearTimeout(t)
  })

  // trang tải thêm gắn với lần tải trang đầu (d)
  const [ext, setExt] = useState({ base: null, rows: [], more: false, total: 0 })
  const [moreBusy, setMoreBusy] = useState(false)
  const extra = ext.base === d ? ext : { base: d, rows: [], more: !!d?.more, total: d?.total ?? 0 }
  const all = useMemo(() => {
    const seen = new Set()
    return [...(d?.rows || []), ...extra.rows].filter((r) => !seen.has(r.id) && seen.add(r.id))
  }, [d, extra.rows])
  const total = Math.max(extra.total, all.length)
  const loadMore = async () => {
    if (moreBusy || !extra.more) return
    setMoreBusy(true)
    try {
      // tải tiếp sau hồ sơ cuối đã có (con trỏ created_at + id), không theo offset
      const lastRow = extra.rows.at(-1) || d.rows?.at(-1)
      const { data } = await adminApi.queue({ limit: PAGE, sort: serverSort, after_at: lastRow?.created_at, after_id: lastRow?.id })
      const got = data?.rows || []
      setExt({ ...extra, base: d, rows: [...extra.rows, ...got], more: !!data?.more && got.length > 0, total: data?.total ?? extra.total })
    } catch (e) {
      toast(e.message)
    } finally {
      setMoreBusy(false)
    }
  }
  const tail = useRef(null)
  useEffect(() => {
    const el = tail.current
    if (!el || !extra.more) return undefined
    const io = new IntersectionObserver((es) => es.some((x) => x.isIntersecting) && loadMore(), { rootMargin: '600px' })
    io.observe(el)
    return () => io.disconnect()
  })

  const base = useMemo(() => {
    const k = norm(q.trim())
    const id = hsNumber(q)
    const digits = q.replace(/\D/g, '')
    const since = f.ngay in DAYS ? vnDay(new Date(Date.now() - DAYS[f.ngay] * 864e5)) : ''
    const out = all.filter((r) => {
      if (f.src === 'app' && r.source === 'inbox') return false
      if (f.src === 'inbox' && r.source !== 'inbox') return false
      if (f.kv && r.province_name !== f.kv) return false
      if (f.ctv && String(r.ctv_id) !== f.ctv) return false
      if (f.chup && effScope(r) !== f.chup) return false
      if (since && vnDay(r.created_at) < since) return false
      if (!k) return true
      if (id && String(r.id) === id) return true
      if ([r.address, r.ctv_name, r.contractor_name, r.contractor_phone].some((x) => norm(x).includes(k))) return true
      return digits.length >= 4 && [r.contractor_phone, r.ctv_phone].some((x) => String(x || '').replace(/\D/g, '').includes(digits))
    })
    const t = (r) => new Date(r.created_at).getTime() || 0
    return out.sort((a, b) => (f.sort === 'tien' ? (b.amount || 0) - (a.amount || 0) : f.sort === 'moi' ? t(b) - t(a) || b.id - a.id : t(a) - t(b) || a.id - b.id))
  }, [all, q, f.src, f.kv, f.ctv, f.chup, f.ngay, f.sort])
  const tabOf = TABS.find(([k]) => k === f.tab) || TABS[0]
  const inTab = useMemo(() => base.filter(tabOf[2]), [base, tabOf])
  const chip = CHIPS.find(([k]) => k === f.nhanh) || CHIPS[0]
  const rows = useMemo(() => inTab.filter(chip[2]), [inTab, chip])
  const kvs = useMemo(() => [...new Set(all.map((r) => r.province_name).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'vi')), [all])
  const ctvs = useMemo(() => {
    const m = new Map()
    for (const r of all) if (r.ctv_id) m.set(String(r.ctv_id), r.ctv_name)
    return [...m].sort((a, b) => a[1].localeCompare(b[1], 'vi'))
  }, [all])
  const groups = useMemo(() => {
    const m = new Map()
    for (const r of inTab) {
      const g = m.get(r.ctv_id) || { id: r.ctv_id, name: r.ctv_name, rows: [] }
      g.rows.push(r)
      m.set(r.ctv_id, g)
    }
    return [...m.values()].sort((a, b) => b.rows.length - a.rows.length)
  }, [inTab])

  if (!d) return <PageState err={err} retry={reload} />
  const byId = new Map(all.map((r) => [r.id, r]))
  const free = rows.filter((r) => !hasWarn(r) && !isLoose(r)).map((r) => r.id)
  const allOn = free.length > 0 && free.every((i) => sel.has(i))
  const sum = [...sel].reduce((t, i) => t + (byId.get(i)?.amount || 0), 0)
  const old7 = all.filter((r) => !isLoose(r) && waitDays(r) > 7).length
  const first = rows[0]
  const order = f.sort === 'moi' ? '' : '&order=asc'
  const filtered = q || f.kv || f.ctv || f.src || f.chup || f.ngay || f.nhanh
  const toggle = (id) => setSel((s) => (s.has(id) ? new Set([...s].filter((x) => x !== id)) : new Set([...s, id])))

  const approve = async () => {
    const ids = [...sel]
    const j = await act('many', () => adminApi.approve(ids))
    if (j) {
      setLast({ ids, sum })
      setSel(new Set())
    }
  }
  const undo = () =>
    act('undo', async () => {
      for (const id of last.ids) await houseApi.undo(id)
      setLast(null)
      return { data: { message: `Đã đưa ${last.ids.length} hồ sơ về chờ duyệt.` } }
    })

  return (
    <section className="qp">
      <div className="qp-head">
        <div>
          <h1>Duyệt công trình</h1>
          <p>
            {all.filter((r) => !isLoose(r)).length < total ? `${total} hồ sơ đang chờ` : `${inTab.length} hồ sơ cần duyệt`}, {old7} hồ sơ đã chờ trên 7 ngày
          </p>
        </div>
        {first && (
          <Link className="qp-primary" to={`/houses/${first.id}?tu=hang-cho${order}`}>
            Duyệt lần lượt từ {hsId(first.id)}
          </Link>
        )}
      </div>

      <div role="search" className="qp-filters">
        <label className="qp-search">
          <svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
            <circle cx="11" cy="11" r="6.5" />
            <path d="m16 16 4.5 4.5" />
          </svg>
          <input type="search" aria-label="Tìm hồ sơ" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Tìm mã hồ sơ, địa chỉ, nhà thầu, tên CTV" />
        </label>
        <Select
          label="Sắp xếp"
          value={f.sort}
          onChange={(sort) => set({ sort })}
          options={[
            { value: 'cu', label: 'Chờ lâu nhất trước' },
            { value: 'moi', label: 'Mới nhất trước' },
            { value: 'tien', label: 'Tiền cao nhất trước' },
          ]}
        />
        <Select label="Khu vực" value={f.kv} onChange={(kv) => set({ kv })} options={[{ value: '', label: 'Tất cả' }, ...kvs.map((k) => ({ value: k, label: k }))]} />
        <Select label="CTV" value={f.ctv} onChange={(ctv) => set({ ctv })} options={[{ value: '', label: 'Tất cả' }, ...ctvs.map(([value, label]) => ({ value, label }))]} />
        <Select
          label="Nguồn hồ sơ"
          value={f.src}
          onChange={(src) => set({ src })}
          options={[
            { value: '', label: 'Mọi nguồn' },
            { value: 'app', label: 'App' },
            { value: 'inbox', label: 'Messenger' },
          ]}
        />
        <Select
          label="Loại chụp"
          value={f.chup}
          onChange={(chup) => set({ chup })}
          options={[
            { value: '', label: 'Tất cả' },
            { value: 'ngoai', label: 'Chỉ chụp ngoài' },
            { value: 'trong_ngoai', label: 'Chụp trong + ngoài' },
          ]}
        />
        <Select
          label="Ngày tạo"
          value={f.ngay}
          onChange={(ngay) => set({ ngay })}
          options={[
            { value: '', label: 'Mọi ngày' },
            { value: 'hom-nay', label: 'Hôm nay' },
            { value: '7', label: '7 ngày qua' },
            { value: '30', label: '30 ngày qua' },
          ]}
        />
      </div>

      <section aria-label="Danh sách hồ sơ" className="qp-list">
        <div className="qp-bar">
          <div role="tablist" className="qp-tabs">
            {TABS.map(([k, t, fn]) => (
              <button key={k} type="button" role="tab" aria-selected={tabOf[0] === k} className={tabOf[0] === k ? 'on' : ''} onClick={() => set({ tab: k, nhanh: '' })}>
                {t}
                <span>{base.filter(fn).length}</span>
              </button>
            ))}
          </div>
          <div className="qp-views">
            <div role="group" aria-label="Cách xem" className="qp-seg">
              <button type="button" aria-pressed={!f.gom} className={!f.gom ? 'on' : ''} onClick={() => set({ gom: '' })}>
                Từng hồ sơ
              </button>
              <button type="button" aria-pressed={!!f.gom} className={f.gom ? 'on' : ''} onClick={() => set({ gom: '1', nhanh: '' })}>
                Gom theo CTV
              </button>
            </div>
            {!f.gom && (
              <div role="group" aria-label="Ảnh" className="qp-seg">
                <button type="button" aria-pressed={pics} aria-label="Hiện ảnh" className={pics ? 'on' : ''} onClick={() => setPics(true)}>
                  <svg aria-hidden="true" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8">
                    <rect x="3.5" y="5" width="17" height="14" rx="2" />
                    <path d="m3.5 16 5-5 4 4 3-3 5 5" />
                  </svg>
                </button>
                <button type="button" aria-pressed={!pics} aria-label="Ẩn ảnh" className={!pics ? 'on' : ''} onClick={() => setPics(false)}>
                  <svg aria-hidden="true" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
                    <path d="M4 7h16M4 12h16M4 17h16" />
                  </svg>
                </button>
              </div>
            )}
          </div>
        </div>

        {!f.gom && (
          <div role="group" aria-label="Lọc nhanh" className="qp-chips">
            {CHIPS.map(([k, t, fn]) => (
              <button key={k} type="button" aria-pressed={chip[0] === k} className={chip[0] === k ? 'on' : ''} onClick={() => set({ nhanh: k })}>
                {t} <span>{inTab.filter(fn).length}</span>
              </button>
            ))}
          </div>
        )}

        {!f.gom ? (
          <>
            <div className="qp-scroll">
              <table className="qp-table qp-rows">
                <colgroup>
                  <col style={{ width: 44 }} />
                  <col style={{ width: '41%' }} />
                  <col style={{ width: '11%' }} />
                  <col style={{ width: '7%' }} />
                  <col style={{ width: '17%' }} />
                  <col style={{ width: '8%' }} />
                  <col style={{ width: '8%' }} />
                  <col style={{ width: 196 }} />
                </colgroup>
                <thead>
                  <tr>
                    <th>
                      <input
                        type="checkbox"
                        aria-label="Chọn mọi hồ sơ không cảnh báo"
                        checked={allOn}
                        disabled={!free.length}
                        onChange={() => (setLast(null), setSel(allOn ? new Set() : new Set(free)))}
                      />
                    </th>
                    <th>Hồ sơ</th>
                    <th>CTV</th>
                    <th>Ảnh đạt</th>
                    <th>Cần xem lại</th>
                    <th>Đã chờ</th>
                    <th className="r">Tiền</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {rows.map((r) => {
                    const w = needs(r)
                    const lock = w.length > 0 || isLoose(r)
                    const to = `/houses/${r.id}?tu=hang-cho${order}`
                    const full = (r.photos_valid ?? 0) === (r.photos_total ?? 0)
                    const thumbs = r.thumbs?.length ? r.thumbs : r.cover_id ? [r.cover_id] : []
                    return (
                      <tr key={r.id}>
                        <td>
                          <input
                            type="checkbox"
                            aria-label={`Chọn ${hsId(r.id)}`}
                            title={lock ? 'Mở hồ sơ xem trước khi duyệt' : ''}
                            checked={sel.has(r.id)}
                            disabled={lock}
                            onChange={() => (setLast(null), toggle(r.id))}
                          />
                        </td>
                        <td>
                          <div className="qp-house">
                            {pics && (
                              <Link to={to} aria-label={`Xem ảnh ${hsId(r.id)}`} className="qp-thumbs">
                                {thumbs.slice(0, 3).map((id) => (
                                  <AuthImage key={id} path={`/photos/${id}?size=card`} alt="" />
                                ))}
                              </Link>
                            )}
                            <div>
                              <Link to={to} className="qp-addr">
                                {r.address || 'Chưa có địa chỉ'}
                              </Link>
                              {r.contractor_name && <span className="qp-co">{r.contractor_name}</span>}
                              <span className="qp-meta">
                                {hsId(r.id)}
                                {r.source === 'inbox' ? ' · Messenger' : ''}
                              </span>
                            </div>
                          </div>
                        </td>
                        <td data-l="CTV">{r.ctv_name}</td>
                        <td data-l="Ảnh đạt" className={full ? 'num' : 'num warn'}>
                          {r.photos_valid ?? 0}/{r.photos_total ?? 0}
                        </td>
                        <td data-l="Cần xem lại" className={w.length ? 'warn b' : 'muted'}>{w.length ? w.join(', ') : 'Không có'}</td>
                        <td data-l="Đã chờ" className="num">{waitDays(r)} ngày</td>
                        <td data-l="Tiền" className="r num b">{money(r.amount || 0)}</td>
                        <td className="r">
                          <span className="qp-acts">
                            <Link to={to} className="qp-open">
                              Mở duyệt
                            </Link>
                            <Link to={`/houses/${r.id}?tu=hang-cho&tab=tu_choi`} className="qp-no">
                              Từ chối
                            </Link>
                          </span>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
            {!rows.length && (
              <div className="qp-empty">
                {filtered ? 'Không có hồ sơ nào khớp bộ lọc.' : 'Đã xử lý hết hồ sơ chờ duyệt.'}
                {filtered && (
                  <>
                    <br />
                    <button type="button" onClick={() => (setQ(''), set({ q: '', kv: '', ctv: '', src: '', chup: '', ngay: '', nhanh: '' }))}>
                      Bỏ mọi bộ lọc
                    </button>
                  </>
                )}
              </div>
            )}
          </>
        ) : (
          <div className="qp-scroll">
            <table className="qp-table">
              <colgroup>
                <col style={{ width: '26%' }} />
                <col />
                <col />
                <col />
                <col />
                <col />
                <col style={{ width: 250 }} />
              </colgroup>
              <thead>
                <tr>
                  <th>CTV</th>
                  <th className="r">Đang chờ</th>
                  <th className="r">Không cảnh báo</th>
                  <th className="r">Cần xem lại</th>
                  <th className="r">Chờ lâu nhất</th>
                  <th className="r">Tổng tiền</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {groups.map((g) => {
                  const warn = g.rows.filter(hasWarn).length
                  return (
                    <tr key={g.id}>
                      <td>
                        <b className="qp-gname">{g.name}</b>
                      </td>
                      <td className="r b">{g.rows.length}</td>
                      <td className="r">{g.rows.length - warn}</td>
                      <td className="r warn b">{warn || ''}</td>
                      <td className="r">{Math.max(...g.rows.map(waitDays))} ngày</td>
                      <td className="r b">{money(g.rows.reduce((t, r) => t + (r.amount || 0), 0))}</td>
                      <td className="r">
                        <Link to={`/queue?ctv=${g.id}`} className="qp-open" onClick={() => setQ('')}>
                          Duyệt lần lượt {g.rows.length} hồ sơ
                        </Link>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
        <div ref={tail} className="qp-foot">
          {f.gom
            ? `${groups.length} CTV có hồ sơ đang chờ`
            : `Đang hiện ${rows.length} hồ sơ${all.length < total ? `, đã tải ${all.length}/${total}` : ''}${moreBusy ? ', đang tải thêm…' : ''}`}
        </div>
      </section>

      {(sel.size > 0 || last) && (
        <div role="status" className="qp-float">
          <b>{sel.size ? `Đã chọn ${sel.size} hồ sơ, ${money(sum)}` : `Đã duyệt ${last.ids.length} hồ sơ, chuyển ${money(last.sum)} sang thanh toán`}</b>
          <button type="button" className="qp-link" disabled={busy === 'undo'} onClick={() => (sel.size ? setSel(new Set()) : undo())}>
            {sel.size ? 'Bỏ chọn' : 'Hoàn tác'}
          </button>
          {sel.size > 0 && (
            <button type="button" className="qp-primary" disabled={busy === 'many'} onClick={approve}>
              Duyệt {sel.size} hồ sơ
            </button>
          )}
        </div>
      )}
    </section>
  )
}
