// Nhà thầu (/contractors, góp ý 23/11/2026, theo thiết kế "Danh sách nhà thầu"): 2 nguồn gộp theo SĐT
//   - đăng ký qua form Lark "Form Đăng ký nhà thầu - Vua Thầu" (tự đồng bộ 15 phút / lần; nút Thêm nhà thầu mở form);
//   - trích từ ảnh CTV chụp công trình (tên, SĐT trên bảng hiệu).
// Bộ lọc công trình (góp ý 16/12/2026): có công trình CTV chụp, giai đoạn, loại công trình (theo các công trình của nhà thầu).
// Slide 1 deck Mai (16/12/2026): Sắp xếp theo (mặc định nhiều công trình nhất) + bấm tiêu đề cột để xếp; lọc Số công trình;
// 30/12/2026: gộp tài khoản app nhà thầu (Nguồn App khi có tài khoản), cột Hoạt động (lần mở app / ghi nhật ký gần nhất).
// cột Nguồn (Form / Ảnh CTV / App) tách khỏi Trạng thái (Đã / Chưa thẩm định: có công trình đã được thẩm định, slide 29/12/2026); máy chủ tự gộp tên biển hiệu trùng tên đăng ký.
import { useMemo } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useDraft from '@/hooks/useDraft'
import useAct from '@/hooks/useAct'
import useAuth from '@/hooks/useAuth'
import contractorApi from '@/api/contractorApi'
import { ActivityBadge, APPRAISED, AppraisedBadge, Button, Filters, PageHead, PageState, Select } from '@/components/ui'
import NtTabs from '@/components/ui/NtTabs'
import { facet } from '@/utils/mapLayers'
import { KINDS, stageSort } from '@/utils/mapFilter'
import { realStage } from '@/utils/siteTip'
import { displayCompanyName, initials, vnDate } from '@/utils/format'

const fold = (s) =>
  (s || '')
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .replace(/đ/g, 'd')
    .replace(/Đ/g, 'd')
    .toLowerCase()

// name: '' = đã điền Tên công ty / Cá nhân (mặc định, góp ý #63), 'none' = chỉ dòng chưa có tên (chỉ có SĐT), 'all' = tất cả
const NO_F = { name: '', rating: '', role: '', area: '', exp: '', value: '', status: '', src: '', has: '', stage: '', kind: '' }
// Số công trình CTV chụp: '1' = từ 1 trở lên ..., '0' = chưa có. Link cũ ?has=yes / no vẫn đúng.
const HAS_OPTS = [
  { value: '', label: 'Tất cả' },
  ...[1, 2, 3, 5].map((n) => ({ value: String(n), label: `≥ ${n} công trình` })),
  { value: '0', label: 'Chưa có công trình' },
]
const hasMin = (v) => (v === 'yes' ? 1 : v === 'no' ? 0 : Number(v) || 0)
const VERIFIED = APPRAISED
const STATUS_OPTS = [{ value: '', label: 'Tất cả' }, ...[VERIFIED, 'Chưa thẩm định'].map((v) => ({ value: v, label: v }))]
// Nguồn: đăng ký form Lark / trích từ ảnh CTV / tự đăng ký hoặc có tài khoản trong app (1 nhà thầu có thể nhiều nguồn)
const sourcesOf = (r) => [r.registered && !r.from_app && 'Form', r.photo && 'Ảnh CTV', (r.from_app || r.account) && 'App'].filter(Boolean)
const SRC_OPTS = [{ value: '', label: 'Tất cả' }, ...['Form', 'Ảnh CTV', 'App'].map((v) => ({ value: v, label: v }))]
const time = (s) => Date.parse(s) || 0
// số công trình: CTV chụp + dự án nhà thầu tự đăng trong app (như trang chi tiết)
const nProj = (r) => r.total + (r.account?.projects || 0)
// Sắp xếp: số lớn / mới trước; tên A-Z. dir=asc đảo chiều.
const SORTS = [
  { value: 'total', label: 'Nhiều công trình nhất', get: nProj },
  { value: 'updated', label: 'Mới cập nhật', get: (r) => time(r.updated) },
  { value: 'rating', label: 'Độ phối hợp', get: (r) => r.rating || 0 },
  { value: 'joined', label: 'Mới tham gia', get: (r) => time(r.joined) },
  { value: 'name', label: 'Tên A-Z', get: (r) => displayCompanyName(r.name) },
]
const sortRows = (rows, by, asc) => {
  const s = SORTS.find((x) => x.value === by) || SORTS[0]
  const up = s.value === 'name' ? !asc : asc
  return [...rows].sort((a, b) => {
    const x = s.get(a)
    const y = s.get(b)
    const c = typeof x === 'string' ? y.localeCompare(x, 'vi') : y - x
    return up ? -c : c
  })
}

function SortTh({ k, by, asc, onSort, className, children }) {
  const on = by === k
  const up = asc !== (k === 'name') // tên mặc định A-Z, số mặc định lớn trước
  return (
    <th className={className} aria-sort={on ? (up ? 'ascending' : 'descending') : undefined}>
      <button type="button" className={`nt-sort ${on ? 'on' : ''}`} onClick={() => onSort(k)} title="Bấm để sắp xếp">
        {children}
        <span aria-hidden="true">{on ? (up ? '▲' : '▼') : '↕'}</span>
      </button>
    </th>
  )
}
const KIND_OPTS = [{ value: '', label: 'Tất cả' }, ...KINDS]
const stagesOf = (r) => (r.stages || []).map(realStage).filter(Boolean)
// Độ phối hợp: cột "Độ nhiệt tình" (1..4 sao) trên form đăng ký nhà thầu; máy chủ đã xếp 4 sao lên trước
const RATING_OPTS = [
  { value: '', label: 'Tất cả' },
  ...[4, 3, 2, 1].map((n) => ({ value: String(n), label: `${'★'.repeat(n)} ${n} sao` })),
  { value: '0', label: 'Chưa đánh giá' },
]
const Stars = ({ n }) =>
  n > 0 ? (
    <span className="nt-stars" title={`${n} / 4 sao`}>
      {'★'.repeat(n)}
      <i>{'★'.repeat(4 - n)}</i>
    </span>
  ) : (
    <span className="muted">—</span>
  )
const PAGE = 50

/** Tên tháng tham gia: 03/2025 */
const month = (s) => vnDate(s).slice(3)

export default function ContractorListPage() {
  const { data: d, err, reload } = usePage(() => contractorApi.list({ no_name: 1 }))
  const [act, busy] = useAct(reload)
  const { user } = useAuth()
  // bộ lọc + số dòng đang mở nằm trên URL: mở 1 nhà thầu rồi bấm Lùi thì còn nguyên
  const [sp, setSp] = useSearchParams()
  const q = sp.get('q') || ''
  const f = Object.fromEntries(Object.keys(NO_F).map((k) => [k, sp.get(k) || '']))
  const n = Math.max(PAGE, Number(sp.get('n')) || 0)
  const by = sp.get('sort') || 'total'
  const asc = sp.get('dir') === 'asc'
  const keep = { sort: sp.get('sort') || '', dir: sp.get('dir') || '' }
  const go = (v, opt) => setSp(Object.fromEntries(Object.entries(v).filter(([, x]) => x)), opt)
  const [dr, setDr, dirty] = useDraft({ q, ...f })
  const nav = useNavigate()
  const every = useMemo(() => d?.rows || [], [d])
  // dòng chưa điền Tên công ty / Cá nhân (máy chủ đánh no_name, xếp cuối): ẩn mặc định, lọc "Chưa có tên" mới thấy
  const all = useMemo(() => every.filter((r) => !r.no_name), [every])
  const noName = every.length - all.length
  const NAME_OPTS = [
    { value: '', label: 'Đã có tên' },
    { value: 'none', label: `Chưa có tên (${noName})` },
    { value: 'all', label: 'Tất cả' },
  ]
  // khu vực: tách theo dấu phẩy (form ghi 1 tỉnh, ảnh CTV có thể nhiều tỉnh)
  const areaOf = (r) => (r.areas || '').split(',').map((x) => x.trim()).filter(Boolean)
  const opts = useMemo(
    () => ({
      role: facet(all, (r) => r.role, 'Chưa rõ'),
      exp: facet(all, (r) => r.exp, 'Chưa rõ'),
      value: facet(all, (r) => r.value_range, 'Chưa rõ'),
      stage: [...new Set(all.flatMap(stagesOf))].sort(stageSort).map((v) => ({ value: v, label: v })),
      area: facet(
        all.flatMap((r) => areaOf(r).map((a) => ({ a }))),
        (x) => x.a,
        '',
      ),
    }),
    [all],
  )
  if (!d) return <PageState err={err} retry={reload} />
  const fq = fold(q.trim())
  const digits = q.replace(/\D/g, '')
  const eq = (v, want) => !want || (v || '') === (want === '-' ? '' : want)
  const base = f.name === 'all' ? every : f.name === 'none' ? every.filter((r) => r.no_name) : all
  const rows = base.filter(
    (r) =>
      (!f.rating || String(r.rating || 0) === f.rating) &&
      eq(r.role, f.role) &&
      eq(r.exp, f.exp) &&
      eq(r.value_range, f.value) &&
      (!f.status || (f.status === VERIFIED) === (r.status === VERIFIED)) &&
      (!f.src || sourcesOf(r).includes(f.src)) &&
      (!f.area || areaOf(r).includes(f.area)) &&
      (!f.has || (hasMin(f.has) ? nProj(r) >= hasMin(f.has) : nProj(r) === 0)) &&
      (!f.stage || stagesOf(r).includes(f.stage)) &&
      (!f.kind || (r.kinds || []).includes(f.kind)) &&
      // ô tìm: tên công ty, người đại diện (contact), khu vực, vai trò; từ 4 số: SĐT
      (!fq || fold(`${r.name} ${r.contact || ''} ${r.areas} ${r.role}`).includes(fq) || (digits.length >= 4 && (r.phone || '').replace(/\D/g, '').includes(digits))),
  )
  const shown = sortRows(rows, by, asc)
  // bấm tiêu đề cột: xếp theo cột đó; bấm lần nữa: đảo chiều
  const onSort = (k) => go({ q, ...f, sort: k, dir: k === by && !asc ? 'asc' : '' }, { replace: true })
  const any = [q, ...Object.values(f)].filter(Boolean).length
  const reg = all.filter((r) => r.registered).length

  return (
    <section className="stack">
      <NtTabs />
      <PageHead
        title="Nhà thầu"
        sub={`${all.length} nhà thầu · ${reg} đăng ký qua form Vua Thầu, ${all.filter((r) => !r.registered && r.photo).length} trích từ ảnh CTV chụp công trình.${noName ? ` Ẩn ${noName} dòng chưa có tên công ty / cá nhân (lọc Tên nhà thầu để xem).` : ''}`}
      >
        {/* POST /contractors/sync chỉ admin: người kiểm duyệt / thẩm định viên không thấy nút (trước đây bấm thì báo lỗi quyền) */}
        {user?.role === 'admin' && (
          <Button variant="ghost" loading={busy === 'sync'} onClick={() => act('sync', () => contractorApi.sync())}>
            Đồng bộ form
          </Button>
        )}
        {d.form_url && (
          <a className="btn nt-add" href={d.form_url} target="_blank" rel="noreferrer">
            + Đăng ký nhà thầu
          </a>
        )}
      </PageHead>
      <Filters
        className="nt-flt"
        q={dr.q}
        onQ={(v) => setDr({ q: v })}
        placeholder="Tìm tên công ty, người đại diện, SĐT, khu vực"
        onSubmit={() => dirty && go({ ...dr, q: dr.q.trim(), ...keep })}
        dirty={dirty}
        active={any}
        onClear={() => {
          setDr({ q: '', ...NO_F })
          go(keep)
        }}
      >
        <Select label="Tên nhà thầu" value={dr.name} options={NAME_OPTS} onChange={(v) => setDr({ name: v })} />
        <Select label="Độ phối hợp" value={dr.rating} options={RATING_OPTS} onChange={(v) => setDr({ rating: v })} />
        <Select label="Vai trò" value={dr.role} options={[{ value: '', label: 'Tất cả' }, ...opts.role]} onChange={(v) => setDr({ role: v })} />
        <Select label="Khu vực" value={dr.area} options={[{ value: '', label: 'Tất cả' }, ...opts.area]} onChange={(v) => setDr({ area: v })} />
        <Select label="Kinh nghiệm" value={dr.exp} options={[{ value: '', label: 'Tất cả' }, ...opts.exp]} onChange={(v) => setDr({ exp: v })} />
        <Select label="Giá trị CT" value={dr.value} options={[{ value: '', label: 'Tất cả' }, ...opts.value]} onChange={(v) => setDr({ value: v })} />
        <Select label="Trạng thái" value={dr.status} options={STATUS_OPTS} onChange={(v) => setDr({ status: v })} />
        <Select label="Nguồn" value={dr.src} options={SRC_OPTS} onChange={(v) => setDr({ src: v })} />
        <Select label="Số công trình" value={dr.has === 'yes' ? '1' : dr.has === 'no' ? '0' : dr.has} options={HAS_OPTS} onChange={(v) => setDr({ has: v })} />
        <Select label="Giai đoạn CT" value={dr.stage} options={[{ value: '', label: 'Tất cả' }, ...opts.stage]} onChange={(v) => setDr({ stage: v })} />
        <Select label="Loại CT" value={dr.kind} options={KIND_OPTS} onChange={(v) => setDr({ kind: v })} />
      </Filters>
      <div className="card nt-box">
        {/* số sau dấu / là tổng khớp bộ lọc đang áp dụng; đổi ô lọc mà chưa bấm Tìm thì báo (số chưa đổi theo) */}
        <div className="nt-count-row">
          <Select
            label="Sắp xếp theo"
            size="sm"
            value={by}
            options={SORTS.map(({ value, label }) => ({ value, label }))}
            onChange={(v) => go({ q, ...f, sort: v }, { replace: true })}
          />
          <p className="muted nt-count">
            Hiển thị <b>{Math.min(n, rows.length)}</b> / {rows.length} nhà thầu{any ? ' khớp bộ lọc' : ''}
            {dirty && <span className="warn-text"> · bộ lọc mới chưa áp dụng, bấm Tìm</span>}
          </p>
        </div>
        <div className="table-wrap">
          <table className="table nt-table">
            <thead>
              <tr>
                <SortTh k="name" by={by} asc={asc} onSort={onSort}>
                  Nhà thầu
                </SortTh>
                <th>Số điện thoại</th>
                <SortTh k="rating" by={by} asc={asc} onSort={onSort}>
                  Độ phối hợp
                </SortTh>
                <th>Vai trò</th>
                <th>Khu vực thi công</th>
                <th>Kinh nghiệm</th>
                <th>Giá trị CT</th>
                <SortTh k="total" by={by} asc={asc} onSort={onSort} className="num">
                  Công trình
                </SortTh>
                <th>Nguồn</th>
                <th>Trạng thái</th>
                <SortTh k="updated" by={by} asc={asc} onSort={onSort}>
                  Cập nhật
                </SortTh>
              </tr>
            </thead>
            <tbody>
              {shown.slice(0, n).map((r) => (
                <tr key={r.key} className="nt-row" onClick={() => nav(`/contractors/${encodeURIComponent(r.key)}`)}>
                  <td>
                    <span className="nt-who">
                      <span className={`nt-av ${r.status === VERIFIED ? 'on' : ''}`}>{r.no_name ? '?' : initials(displayCompanyName(r.name))}</span>
                      <span>
                        <b className="nt-name" title={r.name || undefined}>
                          {(r.no_name ? '' : displayCompanyName(r.name)) || r.phone || 'Chưa rõ tên'}
                        </b>
                        <small className="muted">
                          {r.kind || (r.registered ? 'Đăng ký' : r.photo ? 'Từ ảnh CTV' : 'App')} · {r.registered || !r.photo ? `Tham gia ${month(r.joined)}` : `Chụp từ ${vnDate(r.joined)}`}
                        </small>
                      </span>
                    </span>
                  </td>
                  <td className="nowrap">{r.phone || <span className="muted">—</span>}</td>
                  <td className="nowrap">
                    <Stars n={r.rating} />
                  </td>
                  <td>{r.role || <span className="muted">—</span>}</td>
                  <td className="nt-areas">{r.areas || <span className="muted">—</span>}</td>
                  <td>{r.exp || <span className="muted">—</span>}</td>
                  <td>{r.value_range || <span className="muted">—</span>}</td>
                  <td className="num">
                    <b>{nProj(r)}</b>
                  </td>
                  <td className="nt-srcs">
                    {sourcesOf(r).map((s) => (
                      <span key={s} className="nt-src">
                        {s}
                      </span>
                    ))}
                  </td>
                  <td>
                    {/* trạng thái hoạt động trên app (có tài khoản) xếp dưới nhãn thẩm định: bảng không thêm cột */}
                    <span className="nt-status" title={r.last_active ? `Hoạt động gần nhất ${vnDate(r.last_active)}` : undefined}>
                      <AppraisedBadge status={r.status} />
                      <ActivityBadge activity={r.activity} />
                    </span>
                  </td>
                  <td className="nowrap">{vnDate(r.updated)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {!rows.length && <p className="muted">Không có nhà thầu phù hợp bộ lọc.</p>}
        {rows.length > n && (
          <div className="ex-more">
            <button type="button" className="btn btn-secondary" onClick={() => go({ q, ...f, ...keep, n: String(n + PAGE) }, { replace: true })}>
              Xem thêm {Math.min(PAGE, rows.length - n)} nhà thầu
            </button>
          </div>
        )}
      </div>
    </section>
  )
}
