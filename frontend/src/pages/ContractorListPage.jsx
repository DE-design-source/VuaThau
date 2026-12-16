// Nhà thầu (/contractors, góp ý 23/11/2026, theo thiết kế "Danh sách nhà thầu"): 2 nguồn gộp theo SĐT
//   - đăng ký qua form Lark "Form Đăng ký nhà thầu - Vua Thầu" (tự đồng bộ 15 phút / lần; nút Thêm nhà thầu mở form);
//   - trích từ ảnh CTV chụp công trình (tên, SĐT trên bảng hiệu).
// Bộ lọc công trình (góp ý 16/12/2026): có công trình CTV chụp, giai đoạn, loại công trình (theo các công trình của nhà thầu).
import { useMemo } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useDraft from '@/hooks/useDraft'
import useAct from '@/hooks/useAct'
import useAuth from '@/hooks/useAuth'
import contractorApi from '@/api/contractorApi'
import { Button, Filters, PageHead, PageState, Select } from '@/components/ui'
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
const NO_F = { name: '', rating: '', role: '', area: '', exp: '', value: '', status: '', has: '', stage: '', kind: '' }
const HAS_OPTS = [
  { value: '', label: 'Tất cả' },
  { value: 'yes', label: 'Có công trình CTV chụp' },
  { value: 'no', label: 'Chưa có công trình' },
]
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
const TONE = { 'Đã xác minh': 'ok', 'Chưa xác minh': 'draft', 'Từ ảnh CTV': 'wait' }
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
      status: facet(all, (r) => r.status, ''),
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
      eq(r.status, f.status) &&
      (!f.area || areaOf(r).includes(f.area)) &&
      (!f.has || (f.has === 'yes') === r.total > 0) &&
      (!f.stage || stagesOf(r).includes(f.stage)) &&
      (!f.kind || (r.kinds || []).includes(f.kind)) &&
      // ô tìm: tên công ty, người đại diện (contact), khu vực, vai trò; từ 4 số: SĐT
      (!fq || fold(`${r.name} ${r.contact || ''} ${r.areas} ${r.role}`).includes(fq) || (digits.length >= 4 && (r.phone || '').replace(/\D/g, '').includes(digits))),
  )
  const any = [q, ...Object.values(f)].filter(Boolean).length
  const reg = all.filter((r) => r.registered).length

  return (
    <section className="stack">
      <PageHead
        title="Nhà thầu"
        sub={`${all.length} nhà thầu · ${reg} đăng ký qua form Vua Thầu, ${all.length - reg} trích từ ảnh CTV chụp công trình.${noName ? ` Ẩn ${noName} dòng chưa có tên công ty / cá nhân (lọc Tên nhà thầu để xem).` : ''}`}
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
        onSubmit={() => dirty && go({ ...dr, q: dr.q.trim() })}
        dirty={dirty}
        active={any}
        onClear={() => {
          setDr({ q: '', ...NO_F })
          go({})
        }}
      >
        <Select label="Tên nhà thầu" value={dr.name} options={NAME_OPTS} onChange={(v) => setDr({ name: v })} />
        <Select label="Độ phối hợp" value={dr.rating} options={RATING_OPTS} onChange={(v) => setDr({ rating: v })} />
        <Select label="Vai trò" value={dr.role} options={[{ value: '', label: 'Tất cả' }, ...opts.role]} onChange={(v) => setDr({ role: v })} />
        <Select label="Khu vực" value={dr.area} options={[{ value: '', label: 'Tất cả' }, ...opts.area]} onChange={(v) => setDr({ area: v })} />
        <Select label="Kinh nghiệm" value={dr.exp} options={[{ value: '', label: 'Tất cả' }, ...opts.exp]} onChange={(v) => setDr({ exp: v })} />
        <Select label="Giá trị CT" value={dr.value} options={[{ value: '', label: 'Tất cả' }, ...opts.value]} onChange={(v) => setDr({ value: v })} />
        <Select label="Trạng thái" value={dr.status} options={[{ value: '', label: 'Tất cả' }, ...opts.status]} onChange={(v) => setDr({ status: v })} />
        <Select label="Công trình" value={dr.has} options={HAS_OPTS} onChange={(v) => setDr({ has: v })} />
        <Select label="Giai đoạn CT" value={dr.stage} options={[{ value: '', label: 'Tất cả' }, ...opts.stage]} onChange={(v) => setDr({ stage: v })} />
        <Select label="Loại CT" value={dr.kind} options={KIND_OPTS} onChange={(v) => setDr({ kind: v })} />
      </Filters>
      <div className="card nt-box">
        {/* số sau dấu / là tổng khớp bộ lọc đang áp dụng; đổi ô lọc mà chưa bấm Tìm thì báo (số chưa đổi theo) */}
        <p className="muted nt-count">
          Hiển thị <b>{Math.min(n, rows.length)}</b> / {rows.length} nhà thầu{any ? ' khớp bộ lọc' : ''}
          {dirty && <span className="warn-text"> · bộ lọc mới chưa áp dụng, bấm Tìm</span>}
        </p>
        <div className="table-wrap">
          <table className="table nt-table">
            <thead>
              <tr>
                <th>Nhà thầu</th>
                <th>Độ phối hợp</th>
                <th>Vai trò</th>
                <th>Khu vực thi công</th>
                <th>Kinh nghiệm</th>
                <th>Giá trị CT</th>
                <th className="num">Công trình</th>
                <th>Trạng thái</th>
                <th>Cập nhật</th>
              </tr>
            </thead>
            <tbody>
              {rows.slice(0, n).map((r) => (
                <tr key={r.key} className="nt-row" onClick={() => nav(`/contractors/${encodeURIComponent(r.key)}`)}>
                  <td>
                    <span className="nt-who">
                      <span className={`nt-av ${r.status === 'Đã xác minh' ? 'on' : ''}`}>{r.no_name ? '?' : initials(displayCompanyName(r.name))}</span>
                      <span>
                        <b className="nt-name" title={r.name || undefined}>
                          {(r.no_name ? '' : displayCompanyName(r.name)) || r.phone || 'Chưa rõ tên'}
                        </b>
                        <small className="muted">
                          {r.kind || (r.registered ? 'Đăng ký' : 'Từ ảnh CTV')} · {r.registered ? `Tham gia ${month(r.joined)}` : `Chụp từ ${vnDate(r.joined)}`}
                        </small>
                      </span>
                    </span>
                  </td>
                  <td className="nowrap">
                    <Stars n={r.rating} />
                  </td>
                  <td>{r.role || <span className="muted">—</span>}</td>
                  <td className="nt-areas">{r.areas || <span className="muted">—</span>}</td>
                  <td>{r.exp || <span className="muted">—</span>}</td>
                  <td>{r.value_range || <span className="muted">—</span>}</td>
                  <td className="num">
                    <b>{r.total}</b>
                  </td>
                  <td>
                    <span className={`badge tone-${TONE[r.status] || 'draft'}`}>{r.status}</span>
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
            <button type="button" className="btn btn-secondary" onClick={() => go({ q, ...f, n: String(n + PAGE) }, { replace: true })}>
              Xem thêm {Math.min(PAGE, rows.length - n)} nhà thầu
            </button>
          </div>
        )}
      </div>
    </section>
  )
}
