// Admin: hồ sơ chờ duyệt (/queue). Duyệt nhiều một lúc; trả lại / từ chối làm trong từng hồ sơ vì cần lý do.
// Lọc (tìm mã / địa chỉ / nhà thầu / CTV, nguồn App / Messenger, ngày tạo từ - đến) và sắp xếp theo ngày tạo
// (mặc định mới nhất trước). Bộ lọc nằm trên URL: ?q=&src=&from=&to=&sort=cu
// Tải từng trang PAGE hồ sơ (máy chủ sắp theo ngày tạo, trả total): đầu trang hiện đúng tổng số, cuối bảng có "Xem thêm".
import { useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useDraft from '@/hooks/useDraft'
import useAct from '@/hooks/useAct'
import adminApi from '@/api/adminApi'
import { toast } from '@/services/toast'
import { daysAgo, effScope, hsNumber } from '@/utils/format'
import { isLoose } from '@/utils/loose'
import { Button, DateRange, Empty, Filters, HouseTable, PageHead, PageState, Select, hsId } from '@/components/ui'

/** Ngày (giờ Việt Nam) dạng YYYY-MM-DD, để so với ô chọn ngày. */
const vnDay = (s) => (s ? new Date(s).toLocaleDateString('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' }) : '')
const norm = (s) =>
  (s || '')
    .toLowerCase()
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/đ/g, 'd')

/** Hồ sơ có cảnh báo trùng / AI (không kể nhãn Chờ phân loại). */
const hasWarn = (r) => (!!r.dup && !isLoose(r)) || Object.keys(r.ai_diff || {}).length > 0
const noBank = (r) => !r.ctv_bank && r.source !== 'inbox'

// Tab hàng chờ (slide 24): đếm trên các hồ sơ đã tải
const TABS = [
  ['', 'Cần duyệt', (r) => !isLoose(r)],
  ['phan-loai', 'Chờ phân loại (Messenger)', isLoose],
  ['canh-bao', 'Có cảnh báo AI', (r) => !isLoose(r) && hasWarn(r)],
]

// Chip lọc nhanh (slide 25)
const QUICK = [
  ['sach', 'Không cảnh báo (duyệt nhanh)', (r) => !hasWarn(r)],
  ['canh-bao', 'Có cảnh báo AI', hasWarn],
  ['trung', 'Nghi trùng', (r) => !!r.dup && !isLoose(r)],
  ['stk', 'Thiếu STK', noBank],
  ['7-ngay', 'Chờ > 7 ngày', (r) => (daysAgo(r.submitted_at || r.created_at) ?? 0) > 7],
]
const QUICK_ICON = { 'canh-bao': '⚠ ', trung: '⛔ ' }

/** Chế độ hiện danh sách (slide 26): gọn (ảnh nhỏ) / có ảnh (dải 3 ảnh); nhớ trên máy admin. */
const VIEW_KEY = 'queue-view'

/** Số hồ sơ mỗi lần tải (trang đầu + mỗi lần "Xem thêm"). */
const PAGE = 200

export default function QueuePage() {
  const [sp, setSp] = useSearchParams()
  const f = { q: sp.get('q') || '', src: sp.get('src') || '', from: sp.get('from') || '', to: sp.get('to') || '', sort: sp.get('sort') || 'moi' }
  // tab, chip lọc nhanh, khu vực, CTV, loại chụp, tiền: đổi là lọc ngay (cũng nằm trên URL)
  const g = { tab: sp.get('tab') || '', nhanh: sp.get('nhanh') || '', kv: sp.get('kv') || '', ctv: sp.get('ctv') || '', chup: sp.get('chup') || '', tien: sp.get('tien') || '' }
  const [view, setViewState] = useState(() => localStorage.getItem(VIEW_KEY) || 'gon')
  const setView = (v) => {
    localStorage.setItem(VIEW_KEY, v)
    setViewState(v)
  }
  const [allKv, setAllKv] = useState(false)
  // trang đầu theo thứ tự đang chọn; các trang sau tải thêm bằng "Xem thêm" (máy chủ trả total = tổng số đang chờ)
  const { data: d, err, reload } = usePage(() => adminApi.queue({ limit: PAGE, sort: f.sort }), [f.sort])
  const [act, busy] = useAct(reload)
  const [sel, setSel] = useState(() => new Set())
  const [dr, setDr, dirty] = useDraft({ q: f.q, src: f.src, from: f.from, to: f.to })
  const set = (chg) => {
    const next = { ...f, ...g, ...chg }
    if (next.sort === 'moi') delete next.sort
    setSp(Object.fromEntries(Object.entries(next).filter(([, v]) => v)))
    setSel(new Set())
  }

  // trang tải thêm gắn với lần tải trang đầu (d): tải lại / đổi sắp xếp là bỏ
  const [ext, setExt] = useState({ base: null, rows: [], got: 0, more: false, total: 0 })
  const [moreBusy, setMoreBusy] = useState(false)
  const extra = ext.base === d ? ext : { base: d, rows: [], got: d?.rows?.length || 0, more: !!d?.more, total: d?.total ?? 0 }
  const all = useMemo(() => {
    const seen = new Set()
    return [...(d?.rows || []), ...extra.rows].filter((r) => !seen.has(r.id) && seen.add(r.id))
  }, [d, extra.rows])
  const total = Math.max(extra.total, all.length)
  /** Tải trang kế tiếp; everything: tải đến hết (để lọc trên toàn bộ hồ sơ). */
  const loadMore = async (everything = false) => {
    setMoreBusy(true)
    let cur = extra
    try {
      do {
        // tải tiếp sau hồ sơ cuối đã có (con trỏ created_at + id), không theo offset: hồ sơ trang trước được người khác
        // duyệt giữa hai lần tải làm offset lệch, bỏ sót hồ sơ
        const last = cur.rows.at(-1) || d.rows?.at(-1)
        const at = last ? { after_at: last.created_at, after_id: last.id } : { offset: cur.got }
        const { data } = await adminApi.queue({ limit: PAGE, sort: f.sort, ...at })
        const got = data?.rows || []
        cur = { ...cur, rows: [...cur.rows, ...got], got: cur.got + got.length, more: !!data?.more && got.length > 0, total: data?.total ?? cur.total }
        setExt(cur)
      } while (everything && cur.more)
    } catch (e) {
      toast(e.message)
    } finally {
      setMoreBusy(false)
    }
  }
  const base = useMemo(() => {
    // mã hồ sơ ở mọi dạng ("02229", "HS02229", "HS 2229", "hs-2229"); SĐT so theo chữ số (gõ "0901 234 567" vẫn ra)
    const k = norm(f.q.trim())
    const id = hsNumber(f.q)
    const digits = f.q.replace(/\D/g, '')
    const out = all.filter((r) => {
      if (f.src === 'app' && r.source === 'inbox') return false
      if (f.src === 'inbox' && r.source !== 'inbox') return false
      const day = vnDay(r.created_at)
      if (f.from && day < f.from) return false
      if (f.to && day > f.to) return false
      if (!k) return true
      if (id && String(r.id) === id) return true
      if ([r.address, r.ctv_name, r.contractor_name, r.contractor_phone].some((x) => norm(x).includes(k))) return true
      return digits.length >= 4 && [r.contractor_phone, r.ctv_phone].some((x) => String(x || '').replace(/\D/g, '').includes(digits))
    })
    const t = (r) => new Date(r.created_at).getTime() || 0
    return out.sort((a, b) => (f.sort === 'cu' ? t(a) - t(b) || a.id - b.id : t(b) - t(a) || b.id - a.id))
  }, [all, f.q, f.src, f.from, f.to, f.sort])
  const tabOf = TABS.find(([k]) => k === g.tab) || TABS[0]
  const inTab = useMemo(() => base.filter(tabOf[2]), [base, tabOf])
  // khu vực: tỉnh nhiều hồ sơ nhất trước; "+ khác" mở hết
  const kvs = useMemo(() => {
    const n = {}
    for (const r of inTab) if (r.province_name) n[r.province_name] = (n[r.province_name] || 0) + 1
    return Object.keys(n).sort((a, b) => n[b] - n[a] || a.localeCompare(b, 'vi'))
  }, [inTab])
  const ctvs = useMemo(() => {
    const m = new Map()
    for (const r of inTab) if (r.ctv_id) m.set(String(r.ctv_id), r.ctv_name)
    return [...m].sort((a, b) => a[1].localeCompare(b[1], 'vi'))
  }, [inTab])
  const amounts = useMemo(() => [...new Set(inTab.map((r) => r.amount || 0))].sort((a, b) => a - b), [inTab])
  const rows = useMemo(() => {
    const q = QUICK.find(([k]) => k === g.nhanh)
    return inTab.filter(
      (r) =>
        (!q || q[2](r)) &&
        (!g.kv || r.province_name === g.kv) &&
        (!g.ctv || String(r.ctv_id) === g.ctv) &&
        (!g.chup || effScope(r) === g.chup) &&
        (!g.tien || String(r.amount || 0) === g.tien),
    )
  }, [inTab, g.nhanh, g.kv, g.ctv, g.chup, g.tien])
  const pick = (k, v) => set({ ...dr, q: dr.q.trim(), [k]: g[k] === v ? '' : v })

  if (!d) return <PageState err={err} retry={reload} />
  const toggle = (id) =>
    setSel((s) => {
      const n = new Set(s)
      if (n.has(id)) n.delete(id)
      else n.add(id)
      return n
    })
  const pickable = rows.filter((r) => !isLoose(r)) // hồ sơ Chờ phân loại: chưa duyệt được
  const allOn = pickable.length > 0 && pickable.every((r) => sel.has(r.id))
  const filtered = f.q || f.src || f.from || f.to || g.nhanh || g.kv || g.ctv || g.chup || g.tien
  const NO_F = { q: '', src: '', from: '', to: '', nhanh: '', kv: '', ctv: '', chup: '', tien: '' }
  const shownKv = allKv || kvs.length <= 5 ? kvs : kvs.slice(0, 5)

  const approve = async () => {
    if (!window.confirm(`Duyệt ${sel.size} hồ sơ đã chọn?`)) return
    const j = await act('many', () => adminApi.approve([...sel]))
    if (j) setSel(new Set())
  }

  return (
    <section className="stack">
      <PageHead
        title="Duyệt công trình"
        sub={`${total} hồ sơ đang chờ${all.length < total ? ` (đang hiện ${all.length})` : ''}. Mở từng hồ sơ để xem ảnh, trả lại hoặc từ chối kèm lý do.`}
      >
        {rows.length > 0 && (
          <>
            {/* trang hồ sơ đi tiếp theo đúng thứ tự đang xem (mặc định mới nhất trước; ?order=asc: cũ nhất trước) */}
            <Link className="btn btn-secondary" to={`/houses/${rows[0].id}?tu=hang-cho${f.sort === 'cu' ? '&order=asc' : ''}`}>
              Duyệt lần lượt từ {hsId(rows[0].id)}
            </Link>
            <Button onClick={approve} disabled={!sel.size} loading={busy === 'many'}>
              Duyệt {sel.size || ''} hồ sơ đã chọn
            </Button>
          </>
        )}
      </PageHead>

      {all.length > 0 && (
        <Filters
          q={dr.q}
          onQ={(q) => setDr({ q })}
          placeholder="Tìm mã hồ sơ, địa chỉ, nhà thầu, tên CTV"
          onSubmit={() => (dirty ? set({ ...dr, q: dr.q.trim() }) : reload())}
          dirty={dirty}
          active={[f.q, f.src, f.from || f.to, g.nhanh, g.kv, g.ctv, g.chup, g.tien].filter(Boolean).length}
          onClear={() => {
            setDr(NO_F)
            set(NO_F)
          }}
        >
          <Select
            label="Nguồn hồ sơ"
            value={dr.src}
            onChange={(src) => setDr({ src })}
            options={[
              { value: '', label: 'Mọi nguồn' },
              { value: 'app', label: 'App CTV' },
              { value: 'inbox', label: 'Messenger' },
            ]}
          />
          <DateRange label="Ngày tạo" from={dr.from} to={dr.to} onChange={setDr} />
          {/* sắp xếp: đổi là xếp lại ngay, không cần bấm Tìm kiếm */}
          <Select
            label="Sắp xếp"
            className="sel-sort"
            value={f.sort}
            onChange={(sort) => set({ ...dr, q: dr.q.trim(), sort })}
            options={[
              { value: 'moi', label: 'Mới nhất trước' },
              { value: 'cu', label: 'Cũ nhất trước' },
            ]}
          />
        </Filters>
      )}

      {all.length > 0 && (
        <div className="card q-quick">
          <div className="q-row">
            <span className="q-lbl">Lọc nhanh</span>
            <div className="chips">
              {QUICK.map(([k, label]) => (
                <button key={k} type="button" className={`chip ${g.nhanh === k ? 'chip-on' : ''}`} onClick={() => pick('nhanh', k)}>
                  {g.nhanh === k ? '✓ ' : QUICK_ICON[k] || ''}
                  {label}
                </button>
              ))}
            </div>
          </div>
          {kvs.length > 0 && (
            <div className="q-row">
              <span className="q-lbl">Khu vực</span>
              <div className="chips">
                {shownKv.map((k) => (
                  <button key={k} type="button" className={`chip ${g.kv === k ? 'chip-on' : ''}`} onClick={() => pick('kv', k)}>
                    {k}
                  </button>
                ))}
                {!allKv && kvs.length > 5 && (
                  <button type="button" className="chip" onClick={() => setAllKv(true)}>
                    + khác
                  </button>
                )}
              </div>
            </div>
          )}
          <div className="q-row">
            <span className="q-lbl">CTV · Loại chụp · Số tiền</span>
            <div className="q-sels">
              <Select
                label="CTV"
                value={g.ctv}
                onChange={(ctv) => set({ ...dr, q: dr.q.trim(), ctv })}
                options={[{ value: '', label: 'Tất cả' }, ...ctvs.map(([value, label]) => ({ value, label }))]}
              />
              <Select
                label="Loại chụp"
                value={g.chup}
                onChange={(chup) => set({ ...dr, q: dr.q.trim(), chup })}
                options={[
                  { value: '', label: 'Tất cả' },
                  { value: 'ngoai', label: 'Chỉ chụp ngoài' },
                  { value: 'trong_ngoai', label: 'Chụp trong + ngoài' },
                ]}
              />
              <Select
                label="Tiền"
                value={g.tien}
                onChange={(tien) => set({ ...dr, q: dr.q.trim(), tien })}
                options={[{ value: '', label: 'Tất cả' }, ...amounts.map((a) => ({ value: String(a), label: `${a.toLocaleString('vi-VN')}đ` }))]}
              />
            </div>
          </div>
        </div>
      )}

      {all.length ? (
        <div className="card">
          <div className="row-between q-head">
            <div className="q-tabs" role="tablist">
              {TABS.map(([k, label, fn]) => (
                <button key={k} type="button" role="tab" aria-selected={tabOf[0] === k} className={tabOf[0] === k ? 'on' : ''} onClick={() => set({ ...dr, q: dr.q.trim(), tab: k })}>
                  {label} <b>{base.filter(fn).length}</b>
                </button>
              ))}
            </div>
            <div className="q-view" role="group" aria-label="Hiển thị">
              <button type="button" className={view === 'gon' ? 'on' : ''} onClick={() => setView('gon')}>
                Gọn
              </button>
              <button type="button" className={view === 'anh' ? 'on' : ''} onClick={() => setView('anh')}>
                Có ảnh
              </button>
            </div>
          </div>
          <div className="row-between">
            <label className="check-all">
              <input type="checkbox" checked={allOn} disabled={!pickable.length} onChange={() => setSel(allOn ? new Set() : new Set(pickable.map((r) => r.id)))} /> Chọn tất cả
              {filtered ? ' (đang lọc)' : ''}
            </label>
            {filtered && (
              <span className="muted">
                {rows.length}/{inTab.length} hồ sơ
              </span>
            )}
          </div>
          {filtered && extra.more && (
            <div className="pager">
              <span className="muted">
                Bộ lọc mới áp dụng cho {all.length}/{total} hồ sơ đã tải.
              </span>
              <Button variant="secondary" onClick={() => loadMore(true)} loading={moreBusy}>
                Tải hết {total} hồ sơ để lọc
              </Button>
            </div>
          )}
          <HouseTable rows={rows} selectable selected={sel} onToggle={toggle} queue thumbs={view === 'anh'} />
          {extra.more && (
            <div className="pager">
              <span className="muted">
                Đang hiện {all.length}/{total} hồ sơ
              </span>
              <Button variant="secondary" onClick={() => loadMore()} loading={moreBusy}>
                Xem thêm {Math.min(PAGE, total - all.length)} hồ sơ
              </Button>
            </div>
          )}
        </div>
      ) : (
        <div className="card">
          <Empty title="Đã xử lý hết hồ sơ chờ duyệt" text="Hồ sơ mới CTV gửi từ app sẽ hiện ở đây." />
        </div>
      )}
    </section>
  )
}
