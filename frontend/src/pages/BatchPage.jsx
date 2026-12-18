// 1 phiếu chi (/batches/:id): số tiền, tài khoản nhận, mã giao dịch, biên lai, hồ sơ + thưởng/trừ, lịch sử.
// Kế toán: sửa mã giao dịch, tải ảnh biên lai (CTV thấy trên app), huỷ phiếu ghi nhầm.
import { useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useAuth from '@/hooks/useAuth'
import accountingApi from '@/api/accountingApi'
import { AuthImage, Button, HouseTable, PageHead, PageState, Pill } from '@/components/ui'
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
  const [ref, setRef] = useState(b.ref || '')
  const [why, setWhy] = useState('')
  const pick = useRef(null) // ô chọn ảnh ẩn: không hiện nút mặc định của trình duyệt (Choose File)

  return (
    <section className="stack">
      <PageHead title={`Phiếu chi #${b.id}`} sub={vnTime(b.created_at)}>
        {b.status === 'huy' ? <Pill tone="bad">Đã huỷ</Pill> : <Pill tone="done">Đã thanh toán</Pill>}
      </PageHead>

      <div className="grid-2">
        <div className="card stack">
          <dl className="facts">
            <dt>Số tiền</dt>
            <dd>
              <strong className="big">{money(d.total)}</strong>
            </dd>
            <dt>Cộng tác viên</dt>
            <dd>
              {b.ctv_id ? <Link to={`/ctvs/${b.ctv_id}`}>{b.ctv_name}</Link> : b.ctv_name}
              {b.ctv_phone ? ` · ${b.ctv_phone}` : ''}
            </dd>
            <dt title="Tài khoản của CTV lúc lập phiếu (CTV đổi ngân hàng sau đó không làm đổi phiếu này)">Tài khoản nhận</dt>
            <dd>{b.ctv_bank || '—'}</dd>
            <dt>Mã giao dịch</dt>
            <dd>{b.ref || <span className="muted">Không ghi</span>}</dd>
            <dt>Người lập</dt>
            <dd>{b.by_name || '—'}</dd>
          </dl>
          {kt && (
            <form
              className="row-wrap"
              onSubmit={(e) => {
                e.preventDefault()
                act('ref', () => accountingApi.updateRef(id, ref))
              }}
            >
              <input className="input grow" value={ref} onChange={(e) => setRef(e.target.value)} placeholder="Mã giao dịch" />
              <Button type="submit" variant="secondary" loading={busy === 'ref'}>
                Sửa mã
              </Button>
            </form>
          )}
        </div>

        <div className="card stack">
          <h2>Ảnh biên lai</h2>
          {b.has_receipt ? (
            <AuthImage
              key={b.receipt_version}
              path={`/batches/${b.id}/receipt?v=${encodeURIComponent(b.receipt_version || '')}`}
              alt="Biên lai chuyển khoản"
              className="receipt"
            />
          ) : (
            <p className="muted">Chưa có ảnh biên lai.</p>
          )}
          {kt && (
            <div className="row-wrap">
              <input
                ref={pick}
                type="file"
                accept="image/*"
                hidden
                onChange={(e) => {
                  const file = e.target.files?.[0]
                  e.target.value = ''
                  if (file) act('up', () => accountingApi.uploadReceipt(id, file))
                }}
              />
              <Button variant="secondary" loading={busy === 'up'} onClick={() => pick.current?.click()}>
                {b.has_receipt ? 'Thay ảnh biên lai' : 'Tải ảnh biên lai'}
              </Button>
            </div>
          )}
        </div>
      </div>

      {d.adjustments?.length > 0 && (
        <div className="card stack">
          <h2>Thưởng / trừ</h2>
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

      <div className="card stack">
        <h2>
          Hồ sơ ({d.rows?.length || 0}) {b.status === 'huy' && <Pill tone="bad">Đã huỷ</Pill>}
        </h2>
        {b.status === 'huy' && (
          <p className="muted">Phiếu đã huỷ: các hồ sơ dưới đây từng nằm trong phiếu, đã được gỡ ra và về lại Chờ thanh toán (trạng thái hiện tại ở cột Trạng thái).</p>
        )}
        <HouseTable rows={d.rows || []} showCtv={false} />
      </div>

      {d.logs?.length > 0 && (
        <div className="card stack">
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

      {kt && (
        <form
          className="card stack danger-zone"
          onSubmit={(e) => {
            e.preventDefault()
            if (window.confirm(`Huỷ phiếu chi #${b.id}? Hồ sơ về lại Chờ thanh toán.`)) act('cancel', () => accountingApi.cancel(id, why))
          }}
        >
          <h2>Huỷ phiếu chi ghi nhầm</h2>
          <p className="muted">Hồ sơ về lại Chờ thanh toán, thưởng/trừ về chưa trả. Phiếu vẫn được giữ để đối soát.</p>
          <input className="input" placeholder="Lý do huỷ" value={why} onChange={(e) => setWhy(e.target.value)} />
          <Button type="submit" variant="secondary" className="btn-danger" disabled={!why.trim()} loading={busy === 'cancel'}>
            Huỷ phiếu chi
          </Button>
        </form>
      )}
    </section>
  )
}
