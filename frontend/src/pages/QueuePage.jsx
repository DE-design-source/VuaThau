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
import { hsNumber } from '@/utils/format'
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

/** Số hồ sơ mỗi lần tải (trang đầu + mỗi lần "Xem thêm"). */
const PAGE = 200

export default function QueuePage() {
  const [sp, setSp] = useSearchParams()
  const f = { q: sp.get('q') || '', src: sp.get('src') || '', from: sp.get('from') || '', to: sp.get('to') || '', sort: sp.get('sort') || 'moi' }
  // trang đầu theo thứ tự đang chọn; các trang sau tải thêm bằng "Xem thêm" (máy chủ trả total = tổng số đang chờ)
  const { data: d, err, reload } = usePage(() => adminApi.queue({ limit: PAGE, sort: f.sort }), [f.sort])
  const [act, busy] = useAct(reload)
  const [sel, setSel] = useState(() => new Set())
  const [dr, setDr, dirty] = useDraft({ q: f.q, src: f.src, from: f.from, to: f.to })
  const set = (chg) => {
    const next = { ...f, ...chg }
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
  const rows = useMemo(() => {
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
  const filtered = f.q || f.src || f.from || f.to
  const NO_F = { q: '', src: '', from: '', to: '' }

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
            <Link className="btn btn-secondary" to={`/houses/${rows[0].id}${f.sort === 'cu' ? '?order=asc' : ''}`}>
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
          active={[f.q, f.src, f.from || f.to].filter(Boolean).length}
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

      {all.length ? (
        <div className="card">
          <div className="row-between">
            <label className="check-all">
              <input type="checkbox" checked={allOn} disabled={!pickable.length} onChange={() => setSel(allOn ? new Set() : new Set(pickable.map((r) => r.id)))} /> Chọn tất cả
              {filtered ? ' (đang lọc)' : ''}
            </label>
            {filtered && (
              <span className="muted">
                {rows.length}/{all.length} hồ sơ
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
          <HouseTable rows={rows} selectable selected={sel} onToggle={toggle} />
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
