// Phiếu chi đã lập (/batches): mỗi lần trả cho 1 CTV, kể cả phiếu đã huỷ.
// Phiếu chi do kế toán lập ở trang Thanh toán (/accounting, /payouts/:ctvId); trang này chỉ đường sang đó
// và báo số hồ sơ / tiền đang chờ thanh toán (owed) để không chỉ thấy "chưa có phiếu".
import { Link } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAuth from '@/hooks/useAuth'
import accountingApi from '@/api/accountingApi'
import { Empty, PageHead, PageState, Pill } from '@/components/ui'
import { money, vnTime } from '@/utils/format'

export default function PaymentsPage() {
  const { data: d, err, reload } = usePage(() => accountingApi.batches())
  const { role } = useAuth()
  if (!d) return <PageState err={err} retry={reload} />
  const rows = d.rows || []
  const owed = d.owed || {}
  const canPay = role === 'ketoan' // máy chủ chỉ cho kế toán lập phiếu chi
  const waitingLink = '/houses?status=da_duyet'
  const sub = `Tổng đã chi: ${money(d.total_paid)}` + (d.truncated ? ` · hiện ${d.limit || rows.length} phiếu gần nhất` : '')
  const owedText = owed.houses
    ? `Chờ thanh toán ${money(owed.amount)}: ${owed.houses} hồ sơ đã duyệt của ${owed.ctvs} CTV, đã cộng thưởng/trừ. Đủ điều kiện trả ngay: ${owed.ready_ctvs || 0} CTV, ${money(owed.ready_amount)}.`
    : ''

  return (
    <section className="stack">
      <PageHead title="Phiếu chi" sub={sub}>
        <Link className="btn btn-secondary" to={waitingLink}>
          Hồ sơ chờ thanh toán{owed.houses ? ` (${owed.houses})` : ''}
        </Link>
        {canPay && (
          <Link className="btn btn-primary" to="/accounting">
            Tạo phiếu chi
          </Link>
        )}
      </PageHead>
      {owedText && rows.length > 0 && (
        <div className="card">
          <p>
            {owedText}{' '}
            {canPay ? <Link to="/accounting">Lập phiếu chi</Link> : <span className="muted">Kế toán lập phiếu chi ở trang Thanh toán.</span>}
          </p>
        </div>
      )}
      <div className="card">
        {rows.length ? (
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
                {rows.map((b) => (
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
                  ? ' Bấm Tạo phiếu chi để chọn CTV đủ điều kiện, chuyển khoản rồi xác nhận: mỗi CTV có 1 phiếu chi.'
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
          </div>
        )}
      </div>
    </section>
  )
}
