// Phiếu chi đã lập (/batches): mỗi lần trả cho 1 CTV, kể cả phiếu đã huỷ.
// Phiếu chi do admin, kế toán, người kiểm duyệt lập ở tab Chờ thanh toán (/accounting, /payouts/:ctvId); trang này chỉ đường sang đó
// và báo số hồ sơ / tiền đang chờ thanh toán (owed). Chưa có phiếu nào: hiện luôn các CTV đủ điều kiện trả ngay (slide Mai mục 65).
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useDraft from '@/hooks/useDraft'
import useAuth from '@/hooks/useAuth'
import accountingApi from '@/api/accountingApi'
import { DateRange, Empty, Filters, Kpi, LoadErr, PageHead, PageState, PayTabs, Pill, Select, TestToggle } from '@/components/ui'
import { money, today, vnDate, vnTime } from '@/utils/format'
import { fold } from '@/utils/mapLayers'

const STATUS = [
  { value: '', label: 'Tất cả' },
  { value: 'da_chi', label: 'Đã thanh toán' },
  { value: 'huy', label: 'Đã huỷ' },
]
const vnDay = (s) => new Date(s).toLocaleDateString('en-CA', { timeZone: 'Asia/Ho_Chi_Minh' })

/** Tổng quan đầu trang: số liệu GET /batches/summary theo khoảng ngày đang lọc (không theo ô tìm / trạng thái).
 *  Đường nhỏ ở ô Đã chi: 7 ngày gần nhất, không theo bộ lọc. */
function Overview({ s, err, retry }) {
  if (!s) return err ? <PageState err={err} retry={retry} /> : null
  return (
    <div className="kpis kpis-top">
      <Kpi label="Đã thanh toán" value={money(s.paid_total)} tone="done" sub="7 ngày gần nhất">
        <Spark days={s.days || []} />
      </Kpi>
      <Kpi label="CTV đã nhận" value={s.ctvs || 0} />
      <Kpi label="Hồ sơ đã trả" value={s.houses || 0} />
    </div>
  )
}

function Spark({ days }) {
  const by = Object.fromEntries(days.map((x) => [x.key, x.total]))
  const end = Date.parse(`${today()}T00:00:00Z`)
  const keys = Array.from({ length: 7 }, (_, i) => new Date(end - (6 - i) * 864e5).toISOString().slice(0, 10))
  const v = keys.map((x) => by[x] || 0)
  const max = Math.max(...v, 1)
  return (
    <svg className="spark" viewBox="0 0 160 28" preserveAspectRatio="none" role="img" aria-label="Đã thanh toán 7 ngày gần nhất">
      <title>{keys.map((x, i) => `${vnDate(x)}: ${money(v[i])}`).join('\n')}</title>
      <polyline points={v.map((n, i) => `${2 + i * 26},${26 - (n / max) * 24}`).join(' ')} fill="none" stroke="var(--tone-done)" strokeWidth="2" strokeLinejoin="round" vectorEffect="non-scaling-stroke" />
    </svg>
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
      {ready.length > SHOW && <Link to="/accounting">Xem đủ {ready.length} CTV ở tab Chờ thanh toán</Link>}
    </div>
  )
}

/** Phiếu đã chi chưa có mã giao dịch lẫn ảnh UNC (mục 9). */
const noProof = (b) => b.status !== 'huy' && !b.ref && !b.has_receipt

export default function PaymentsPage() {
  const go = useNavigate()
  const { role } = useAuth()
  // lọc trong số phiếu máy chủ gửi về (tối đa d.limit phiếu gần nhất), bộ lọc nằm trên URL
  const [sp, setSp] = useSearchParams()
  const cur = { q: sp.get('q') || '', status: sp.get('status') || '', from: sp.get('from') || '', to: sp.get('to') || '' }
  const [dr, setDr, dirty] = useDraft(cur)
  const test = sp.get('test') === '1'
  const keep = test ? { test: '1' } : {}
  const { data: d, err, reload } = usePage(() => accountingApi.batches(test), [test])
  const sum = usePage(() => accountingApi.batchSummary({ ...cur, test }), [cur.from, cur.to, test])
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
    ? `Chờ thanh toán ${money(owed.amount)}: ${owed.houses} hồ sơ đã duyệt của ${owed.ctvs} CTV, đã tính khoản cộng / khấu trừ. Đủ điều kiện trả ngay: ${owed.ready_ctvs || 0} CTV, ${money(owed.ready_amount)}.`
    : ''

  return (
    <section className="stack">
      <PageHead title="Thanh toán CTV">
        <TestToggle />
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
      <PayTabs
        on="da"
        counts={{
          cho: owed.ready_ctvs,
          chua: owed.ctvs == null ? undefined : owed.ctvs - (owed.ready_ctvs || 0),
          da: d.truncated ? undefined : rows.filter((b) => b.status !== 'huy').length,
        }}
      />
      {rows.length > 0 && (
        <Filters
          q={dr.q}
          onQ={(q) => setDr({ q })}
          placeholder="Tìm tên CTV, mã phiếu, mã giao dịch"
          onSubmit={() => (dirty ? setSp(Object.fromEntries(Object.entries({ ...dr, q: dr.q.trim(), ...keep }).filter(([, v]) => v))) : reload())}
          dirty={dirty}
          active={active}
          onClear={() => {
            setDr({ q: '', status: '', from: '', to: '' })
            setSp(keep)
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
                  <tr key={b.id} className={`row-go ${b.status === 'huy' ? 'row-off' : ''}`} onClick={(e) => !e.target.closest('a') && go(`/batches/${b.id}`)}>
                    <td>
                      <Link to={`/batches/${b.id}`}>#{b.id}</Link> {b.status === 'huy' && <Pill tone="bad">Đã huỷ</Pill>}
                      {noProof(b) && <Pill tone="bad">Thiếu chứng từ</Pill>}
                      {b.has_receipt ? <small className="muted d-block">có biên lai</small> : null}
                    </td>
                    <td>
                      {b.ctv_name || '—'} {b.ctv_test && <Pill>Tài khoản thử</Pill>}
                    </td>
                    <td className="num">{b.house_count}</td>
                    <td className="num">
                      <strong>{money(b.total)}</strong>
                    </td>
                    <td>
                      {noProof(b) && canPay ? (
                        <Link className="btn btn-secondary" to={`/batches/${b.id}`}>
                          Bổ sung
                        </Link>
                      ) : (
                        b.ref || <span className="muted">—</span>
                      )}
                    </td>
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
                  : ' Phiếu chi do kế toán lập ở tab Chờ thanh toán sau khi chuyển khoản cho CTV.')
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
