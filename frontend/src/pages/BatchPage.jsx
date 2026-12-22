// 1 phiếu chi (/batches/:id): số tiền, tài khoản nhận, mã giao dịch, biên lai, hồ sơ + thưởng/trừ, lịch sử.
// Kế toán: sửa mã giao dịch, tải ảnh biên lai (CTV thấy trên app), huỷ phiếu ghi nhầm.
import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useAuth from '@/hooks/useAuth'
import accountingApi from '@/api/accountingApi'
import { AuthImage, Button, PageState, Pill, PriceButton, ProofForm, hsId } from '@/components/ui'
import { money, vnTime } from '@/utils/format'

export default function BatchPage() {
  const { id } = useParams()
  const { data: d, err, reload } = usePage(() => accountingApi.batch(id), [id])
  if (!d) return <PageState err={err} retry={reload} />
  const b = d.batch
  return <Batch key={`${id}-${b.status}-${b.ref}-${b.receipt_version}`} id={id} d={d} reload={reload} />
}

function Batch({ id, d, reload }) {
  const { role } = useAuth()
  const [act, busy] = useAct(reload)
  const b = d.batch
  // sửa mã giao dịch, huỷ phiếu, đính kèm biên lai: kế toán + người kiểm duyệt
  const kt = ['admin', 'ketoan', 'kiemduyet'].includes(role) && b.status === 'da_chi'
  const [why, setWhy] = useState('')
  const [canceling, setCanceling] = useState(false)
  const [more, setMore] = useState(false) // hiện đủ hồ sơ (bản in luôn đủ)
  const rows = d.rows || []
  const SHOW = 10
  const nothing = !b.ref && !b.has_receipt

  const proof = ({ ref, file }) =>
    act('proof', async () => {
      let res
      if (ref !== (b.ref || '')) res = await accountingApi.updateRef(id, ref)
      if (!file) return res
      try {
        return await accountingApi.uploadReceipt(id, file)
      } catch (e) {
        if (!res) throw e
        // mã giao dịch đã lưu, chỉ ảnh lỗi: vẫn tải lại để thấy mã vừa lưu (không thì bấm lại sẽ ghi trùng)
        return { data: { message: [res.data?.message, e.message].filter(Boolean) } }
      }
    })
  // in / lưu PDF: luôn nền sáng
  const print = () => {
    const root = document.documentElement
    const theme = root.dataset.theme
    root.dataset.theme = 'light'
    window.addEventListener('afterprint', () => { if (theme) root.dataset.theme = theme; else delete root.dataset.theme }, { once: true })
    window.print()
  }

  return (
    <section className="stack">
      <div className="page-head">
        <div className="row-wrap">
          <h1>Phiếu chi #{b.id}</h1>
          {b.status === 'huy' ? <Pill tone="bad">Đã huỷ</Pill> : <Pill tone="done">Đã thanh toán</Pill>}
        </div>
        <div className="page-actions no-print">
          <Button variant="secondary" onClick={print}>
            In / Xuất PDF
          </Button>
          {kt && (
            <Button variant="secondary" className="btn-danger" aria-expanded={canceling} onClick={() => setCanceling(!canceling)}>
              Huỷ phiếu chi
            </Button>
          )}
        </div>
      </div>

      {kt && canceling && (
        <form
          className="card stack danger-zone no-print"
          onSubmit={(e) => {
            e.preventDefault()
            if (window.confirm(`Huỷ phiếu chi #${b.id}? Hồ sơ về lại Chờ thanh toán.`)) act('cancel', () => accountingApi.cancel(id, why))
          }}
        >
          <h2>Huỷ phiếu chi ghi nhầm</h2>
          <p className="muted">Hồ sơ về lại Chờ thanh toán, khoản cộng / khấu trừ về chưa thanh toán. Phiếu vẫn được giữ để đối soát.</p>
          <input className="input" placeholder="Lý do huỷ" value={why} onChange={(e) => setWhy(e.target.value)} />
          <Button type="submit" variant="secondary" className="btn-danger" disabled={!why.trim()} loading={busy === 'cancel'}>
            Huỷ phiếu chi
          </Button>
        </form>
      )}

      <div className="card">
        <dl className="facts">
          <dt>CTV</dt>
          <dd>
            {b.ctv_id ? <Link to={`/ctvs/${b.ctv_id}`}>{b.ctv_name}</Link> : b.ctv_name}
            {b.ctv_phone ? ` · ${b.ctv_phone}` : ''}
          </dd>
          <dt>Số tiền</dt>
          <dd>
            <strong className="big">{money(d.total)}</strong>
          </dd>
          <dt title="Tài khoản của CTV lúc lập phiếu (CTV đổi ngân hàng sau đó không làm đổi phiếu này)">Chuyển vào</dt>
          <dd>{b.ctv_bank || '—'}</dd>
          <dt>Ngày chi</dt>
          <dd>{vnTime(b.created_at)}</dd>
          <dt>Người lập</dt>
          <dd>{b.by_name || '—'}</dd>
          <dt>Mã giao dịch / Uỷ nhiệm chi</dt>
          <dd>{nothing ? <Pill tone="bad">Chưa có</Pill> : b.ref || 'Có ảnh biên lai'}</dd>
        </dl>
      </div>

      {(kt || b.has_receipt) && (
        <div className="card stack no-print">
          {b.has_receipt && (
            <AuthImage
              key={b.receipt_version}
              path={`/batches/${b.id}/receipt?v=${encodeURIComponent(b.receipt_version || '')}`}
              alt="Biên lai chuyển khoản"
              className="receipt"
            />
          )}
          {kt && <ProofForm initialRef={b.ref || ''} busy={busy === 'proof'} onSubmit={proof} needOne />}
        </div>
      )}

      <div className="card stack">
        <h2>{rows.length} hồ sơ</h2>
        {b.status === 'huy' && (
          <p className="muted">Phiếu đã huỷ: các hồ sơ dưới đây từng nằm trong phiếu, đã được gỡ ra và về lại Chờ thanh toán.</p>
        )}
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>HS</th>
                <th>Địa chỉ</th>
                <th className="num">Tiền</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r, i) => (
                <tr key={r.id} className={i >= SHOW && !more ? 'print-only' : ''}>
                  <td>
                    <Link to={`/houses/${r.id}`}>{hsId(r.id)}</Link>
                  </td>
                  <td>{r.address || '—'}</td>
                  <td className="num">
                    <PriceButton id={r.id}>{money(r.amount)}</PriceButton>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {rows.length > SHOW && !more && (
          <button type="button" className="link-button no-print" onClick={() => setMore(true)}>
            … {rows.length - SHOW} hồ sơ khác
          </button>
        )}
      </div>

      {d.adjustments?.length > 0 && (
        <div className="card stack">
          <h2>Khoản cộng / khấu trừ</h2>
          <ul className="list">
            {d.adjustments.map((a) => (
              <li key={a.id} className="row-between">
                <span>{a.note}</span>
                <strong className={a.amount > 0 ? 'text-ok' : 'text-bad'}>
                  {a.amount > 0 ? '+' : ''}
                  {money(a.amount)}
                </strong>
              </li>
            ))}
          </ul>
        </div>
      )}

      {d.logs?.length > 0 && (
        <div className="card stack no-print">
          <h2>Lịch sử</h2>
          <ul className="log">
            {d.logs.map((l) => (
              <li key={l.id}>
                <small className="muted">{vnTime(l.at)}</small>
                <span>
                  <strong>{l.action}</strong> · {l.user_name}
                </span>
                {l.note && <small className="muted">{l.note}</small>}
              </li>
            ))}
          </ul>
        </div>
      )}

    </section>
  )
}
