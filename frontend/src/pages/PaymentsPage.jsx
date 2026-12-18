// Phiếu chi đã lập (/batches): mỗi lần trả cho 1 CTV, kể cả phiếu đã huỷ.
// Phiếu chi do admin, kế toán, người kiểm duyệt lập ở trang Thanh toán (/accounting, /payouts/:ctvId); trang này chỉ đường sang đó
// và báo số hồ sơ / tiền đang chờ thanh toán (owed). Chưa có phiếu nào: hiện luôn các CTV đủ điều kiện trả ngay (slide Mai mục 65).
import { Link, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useDraft from '@/hooks/useDraft'
import useAuth from '@/hooks/useAuth'
import accountingApi from '@/api/accountingApi'
import { BarChart, DateRange, Empty, Filters, Kpi, LoadErr, PageHead, PageState, Pill, Select } from '@/components/ui'
import { money, vnTime } from '@/utils/format'
import { fold } from '@/utils/mapLayers'

const STATUS = [
  { value: '', label: 'Tất cả' },
  { value: 'da_chi', label: 'Đã chi' },
  { value: 'huy', label: 'Đã huỷ' },
]
const vnDay = (s) => new Date(s).toLocaleDateString('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' })

/** Đủ các tháng từ tháng đầu tới tháng cuối có số liệu ("2026-10", "2026-11", ...), tháng không chi = 0. */
function monthKeys(rows) {
  const keys = rows.map((m) => m.key).sort()
  if (!keys.length) return []
  const [y0, m0] = keys[0].split('-').map(Number)
  const [y1, m1] = keys[keys.length - 1].split('-').map(Number)
  const out = []
  for (let y = y0, m = m0; y < y1 || (y === y1 && m <= m1); m === 12 ? ((m = 1), y++) : m++) out.push(`${y}-${String(m).padStart(2, '0')}`)
  return out
}

/** Tổng quan đầu trang: số liệu GET /batches/summary theo khoảng ngày đang lọc (không theo ô tìm / trạng thái). */
function Overview({ s, err, retry }) {
  if (!s) return err ? <PageState err={err} retry={retry} /> : null
  const keys = monthKeys(s.months || [])
  const byKey = Object.fromEntries((s.months || []).map((m) => [m.key, m]))
  return (
    <>
      <div className="kpis kpis-4">
        <Kpi label="Đã chi" value={money(s.paid_total)} tone="done" sub={`${s.paid || 0} phiếu`} />
        <Kpi label="CTV đã nhận" value={s.ctvs || 0} />
        <Kpi label="Hồ sơ đã trả" value={s.houses || 0} />
        <Kpi label="Đã huỷ" value={money(s.canceled_total)} tone="bad" sub={`${s.canceled || 0} phiếu`} />
      </div>
      {keys.length > 0 && (
        <div className="card stack">
          <h2>Theo tháng</h2>
          <BarChart
            label="Theo tháng"
            labels={keys.map((k) => `${k.slice(5)}/${k.slice(0, 4)}`)}
            tips={keys.map((k) => `Tháng ${k.slice(5)}/${k.slice(0, 4)}`)}
            format={money}
            height={180}
            series={[
              { name: 'Đã chi', color: 'var(--tone-done)', values: keys.map((k) => byKey[k]?.total || 0) },
            ]}
          />
        </div>
      )}
    </>
  )
}

/** CTV đủ điều kiện trả ngay (GET /accounting), mỗi dòng mở trang lập phiếu cho CTV đó. */
function ReadyList() {
  const { data: a, err, busy, reload } = usePage(() => accountingApi.overview())
  if (!a) return <LoadErr err={err} busy={busy} retry={reload} />
  const ready = a.ready || []
  if (!ready.length) return null
  const SHOW = 10
  return (
    <div className="stack">
      <h2>
        Đủ điều kiện trả ngay: {ready.length} CTV · {money(a.total)}
      </h2>
      <div className="table-wrap">
        <table className="table">
          <thead>
            <tr>
              <th>CTV</th>
              <th className="num">Số tiền</th>
            </tr>
          </thead>
          <tbody>
            {ready.slice(0, SHOW).map((r) => (
              <tr key={r.ctv_id}>
                <td>
                  <Link to={`/payouts/${r.ctv_id}`}>
                    <strong className="ctv-name">{r.name}</strong>
                  </Link>
                  <small className="muted d-block">
                    {r.house_count} hồ sơ · {r.phone || 'Chưa có SĐT'}
                  </small>
                </td>
                <td className="num">
                  <strong className="d-block">{money(r.total)}</strong>
                  <Link className="btn btn-secondary" style={{ marginTop: 6 }} to={`/payouts/${r.ctv_id}`}>
                    Lập phiếu
                  </Link>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {ready.length > SHOW && <Link to="/accounting">Xem đủ {ready.length} CTV ở trang Thanh toán</Link>}
    </div>
  )
}

export default function PaymentsPage() {
  const { data: d, err, reload } = usePage(() => accountingApi.batches())
  const { role } = useAuth()
  // lọc trong số phiếu máy chủ gửi về (tối đa d.limit phiếu gần nhất), bộ lọc nằm trên URL
  const [sp, setSp] = useSearchParams()
  const cur = { q: sp.get('q') || '', status: sp.get('status') || '', from: sp.get('from') || '', to: sp.get('to') || '' }
  const [dr, setDr, dirty] = useDraft(cur)
  const sum = usePage(() => accountingApi.batchSummary(cur), [cur.from, cur.to])
  if (!d) return <PageState err={err} retry={reload} />
  const rows = d.rows || []
  const k = fold(cur.q.trim())
  const shown = rows.filter((b) => {
    const day = vnDay(b.created_at)
    return (
      (!cur.status || (b.status === 'huy' ? 'huy' : 'da_chi') === cur.status) &&
      (!cur.from || day >= cur.from) &&
      (!cur.to || day <= cur.to) &&
      (!k || fold([`#${b.id}`, b.ctv_name, b.ref].join(' ')).includes(k))
    )
  })
  const active = [cur.q, cur.status, cur.from || cur.to].filter(Boolean).length
  const owed = d.owed || {}
  const canPay = ['admin', 'ketoan', 'kiemduyet'].includes(role) // máy chủ: admin, kế toán, người kiểm duyệt lập phiếu chi
  const waitingLink = '/houses?status=da_duyet'
  const owedText = owed.houses
    ? `Chờ thanh toán ${money(owed.amount)}: ${owed.houses} hồ sơ đã duyệt của ${owed.ctvs} CTV, đã cộng thưởng/trừ. Đủ điều kiện trả ngay: ${owed.ready_ctvs || 0} CTV, ${money(owed.ready_amount)}.`
    : ''

  return (
    <section className="stack">
      <PageHead title="Phiếu chi">
        <Link className="btn btn-secondary" to={waitingLink}>
          Hồ sơ chờ thanh toán{owed.houses ? ` (${owed.houses})` : ''}
        </Link>
        {canPay && (
          <Link className="btn btn-primary" to="/accounting">
            Tạo phiếu chi
          </Link>
        )}
      </PageHead>
      {rows.length > 0 && <Overview s={sum.data} err={sum.err} retry={sum.reload} />}
      {owedText && rows.length > 0 && (
        <div className="card">
          <p>
            {owedText}{' '}
            {canPay ? <Link to="/accounting">Lập phiếu chi</Link> : <span className="muted">Kế toán lập phiếu chi ở trang Thanh toán.</span>}
          </p>
        </div>
      )}
      {rows.length > 0 && (
        <Filters
          q={dr.q}
          onQ={(q) => setDr({ q })}
          placeholder="Tìm tên CTV, mã phiếu, mã giao dịch"
          onSubmit={() => (dirty ? setSp(Object.fromEntries(Object.entries({ ...dr, q: dr.q.trim() }).filter(([, v]) => v))) : reload())}
          dirty={dirty}
          active={active}
          onClear={() => {
            setDr({ q: '', status: '', from: '', to: '' })
            setSp({})
          }}
        >
          <Select label="Trạng thái" value={dr.status} options={STATUS} onChange={(status) => setDr({ status })} />
          <DateRange label="Ngày chi" from={dr.from} to={dr.to} onChange={setDr} />
        </Filters>
      )}
      {d.truncated && (
        <div className="note tone-wait">
          Trang này chỉ có {d.limit || rows.length} phiếu gần nhất, tìm và lọc cũng trong số đó. Phiếu cũ hơn: mở trang của CTV ở mục{' '}
          <Link to="/ctvs">Cộng tác viên</Link>, phần Các lần nhận tiền.
        </div>
      )}
      <div className="card">
        {rows.length > 0 && !shown.length ? (
          <Empty title="Không có phiếu chi nào khớp bộ lọc" text={d.truncated ? 'Phiếu cũ hơn không nằm trong danh sách này.' : 'Thử bỏ bớt bộ lọc.'} />
        ) : rows.length ? (
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Phiếu</th>
                  <th>CTV</th>
                  <th className="num">Hồ sơ</th>
                  <th className="num">Số tiền</th>
                  <th>Mã giao dịch</th>
                  <th>Ngày chi</th>
                </tr>
              </thead>
              <tbody>
                {shown.map((b) => (
                  <tr key={b.id} className={b.status === 'huy' ? 'row-off' : ''}>
                    <td>
                      <Link to={`/batches/${b.id}`}>#{b.id}</Link> {b.status === 'huy' && <Pill tone="bad">Đã huỷ</Pill>}
                      {b.has_receipt ? <small className="muted d-block">có biên lai</small> : null}
                    </td>
                    <td>{b.ctv_id ? <Link to={`/ctvs/${b.ctv_id}`}>{b.ctv_name}</Link> : b.ctv_name || '—'}</td>
                    <td className="num">{b.house_count}</td>
                    <td className="num">
                      <strong>{money(b.total)}</strong>
                    </td>
                    <td>{b.ref || <span className="muted">—</span>}</td>
                    <td className="muted">{vnTime(b.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="stack">
            <Empty
              title="Chưa có phiếu chi nào"
              text={
                (owedText || 'Chưa có hồ sơ nào chờ thanh toán.') +
                (canPay
                  ? ' Chuyển khoản cho CTV rồi bấm Lập phiếu (hoặc Tạo phiếu chi để trả nhiều CTV một lần): mỗi CTV có 1 phiếu chi.'
                  : ' Phiếu chi do kế toán lập ở trang Thanh toán sau khi chuyển khoản cho CTV.')
              }
            />
            {owed.houses > 0 && (
              <div className="row-wrap">
                {canPay && (
                  <Link className="btn btn-primary" to="/accounting">
                    Tạo phiếu chi
                  </Link>
                )}
                <Link className="btn btn-secondary" to={waitingLink}>
                  Xem {owed.houses} hồ sơ chờ thanh toán
                </Link>
              </div>
            )}
            {canPay && owed.ready_ctvs > 0 && <ReadyList />}
          </div>
        )}
      </div>
    </section>
  )
}
