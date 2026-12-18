// Thanh toán 1 CTV (/payouts/:ctvId): mọi hồ sơ đã duyệt + thưởng/trừ chưa trả, nội dung chuyển khoản, xác nhận đã trả.
// CTV chưa đủ số hồ sơ tối thiểu: trả ngoại lệ, bắt buộc ghi lý do (lưu vào lịch sử phiếu chi).
// CTV chỉ còn thưởng/trừ chưa trả (đã được trả hết hồ sơ) vẫn trả được: phiếu chỉ gồm thưởng/trừ.
import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useCfg from '@/hooks/useCfg'
import useAuth from '@/hooks/useAuth'
import accountingApi from '@/api/accountingApi'
import { Button, HouseTable, PageHead, PageState } from '@/components/ui'
import { copyText, money } from '@/utils/format'
import AdjustBox from './parts/AdjustBox'

export default function PayPage() {
  const { ctvId: id } = useParams()
  const { data: d, err, reload } = usePage(() => accountingApi.payout(id), [id])
  const [act, busy] = useAct(reload)
  const cfg = useCfg()
  const { role } = useAuth()
  const [ref, setRef] = useState('')
  const [reason, setReason] = useState('')
  if (!d) return <PageState err={err} retry={reload} />
  const { user: ctv, bank = {}, rows = [], adjustments: adjs = [] } = d
  const min = cfg?.pay_min ?? 5
  const payable = (rows.length > 0 || adjs.length > 0) && d.total > 0
  const early = rows.length < min // chưa đủ hồ sơ: trả ngoại lệ
  const copy = (t) => copyText(t, `Đã chép: ${t}`)

  const pay = () => {
    if (!window.confirm(`Xác nhận ĐÃ chuyển ${money(d.total)} cho ${ctv.name}?${early ? `\nTrả ngoại lệ: mới ${rows.length}/${min} hồ sơ.` : ''}`)) return
    // gửi kèm đúng danh sách + tổng tiền đang thấy (số vừa chuyển khoản): máy chủ từ chối nếu dữ liệu vừa đổi, tránh ghi phiếu lệch
    act('pay', () => accountingApi.pay(id, { house_ids: rows.map((r) => r.id), adjustment_ids: adjs.map((a) => a.id), total: d.total, ref, exception: early, reason: reason.trim() }), {
      go: (data) => (data.batch_id ? `/batches/${data.batch_id}` : '/accounting'),
    })
  }

  return (
    <section className="stack">
      <PageHead title={`Thanh toán cho ${ctv.name}`} sub={`${d.phone || 'Chưa có SĐT'} · ${rows.length} hồ sơ đã duyệt`}>
        <Link className="btn btn-secondary" to={`/ctvs/${ctv.id}`}>
          Hồ sơ CTV
        </Link>
      </PageHead>

      <div className="grid-2">
        <div className="card stack">
          <h2>Chuyển khoản</h2>
          <dl className="facts">
            <dt>Ngân hàng</dt>
            <dd>{bank.name || '—'}</dd>
            <dt>Số tài khoản</dt>
            <dd>
              {bank.no || '—'}{' '}
              {bank.no && (
                <button type="button" className="link-button" onClick={() => copy(bank.no)}>
                  Chép
                </button>
              )}
            </dd>
            <dt>Chủ tài khoản</dt>
            <dd>{bank.owner || ctv.bank || <span className="text-bad">CTV chưa nhập tài khoản</span>}</dd>
            <dt>Số tiền</dt>
            <dd>
              <strong className="big">{money(d.total)}</strong>{' '}
              <button type="button" className="link-button" onClick={() => copy(d.total)}>
                Chép
              </button>
            </dd>
            <dt>Nội dung</dt>
            <dd>
              {d.memo}{' '}
              <button type="button" className="link-button" onClick={() => copy(d.memo)}>
                Chép
              </button>
            </dd>
          </dl>
          <input className="input" placeholder="Mã giao dịch ngân hàng (nên ghi để đối soát)" value={ref} onChange={(e) => setRef(e.target.value)} />
          {payable && early && (
            <>
              <p className="text-warn">
                CTV mới có {rows.length}/{min} hồ sơ đã duyệt. Vẫn trả được, nhưng cần ghi lý do (lưu vào lịch sử phiếu chi).
              </p>
              <input
                className="input"
                placeholder="Lý do trả ngoại lệ (bắt buộc)"
                aria-label="Lý do trả ngoại lệ"
                maxLength={300}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </>
          )}
          <Button onClick={pay} disabled={!payable || (early && !reason.trim())} loading={busy === 'pay'}>
            Đã chuyển khoản {money(d.total)}
            {payable && early ? ' (ngoại lệ)' : ''}
          </Button>
          {!payable && <p className="muted">Chưa trả được: cần có hồ sơ hoặc thưởng/trừ chờ thanh toán và tổng tiền lớn hơn 0đ.</p>}
        </div>
        {/* thêm / xoá thưởng, trừ: người kiểm duyệt (kế toán chỉ xem, phân quyền v0.5) */}
        <AdjustBox ctvId={ctv.id} adjs={adjs} act={act} busy={busy} editable={role === 'admin' || role === 'kiemduyet'} />
      </div>

      <div className="card stack">
        <h2>Hồ sơ được trả lần này</h2>
        <HouseTable rows={rows} showCtv={false} />
      </div>
    </section>
  )
}
