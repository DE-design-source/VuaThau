// Thanh toán 1 CTV (/payouts/:ctvId): mọi hồ sơ đã duyệt + thưởng/trừ chưa trả, nội dung chuyển khoản, xác nhận đã trả.
// CTV chưa đủ số hồ sơ tối thiểu: trả ngoại lệ, bắt buộc ghi lý do (lưu vào lịch sử phiếu chi).
// CTV chỉ còn thưởng/trừ chưa trả (đã được trả hết hồ sơ) vẫn trả được: phiếu chỉ gồm thưởng/trừ.
// Trả lẻ (19/12/2026): bỏ tick hồ sơ chưa muốn trả (vd hồ sơ tháng trước); tổng tiền, nội dung chuyển khoản tính theo hồ sơ
// đang tick, hồ sơ bỏ tick vẫn chờ thanh toán. Dưới số hồ sơ tối thiểu vẫn là trả ngoại lệ.
import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useCfg from '@/hooks/useCfg'
import useAuth from '@/hooks/useAuth'
import accountingApi from '@/api/accountingApi'
import { BankTags, Button, HouseTable, PageHead, PageState, ProofDrop } from '@/components/ui'
import { copyText, money } from '@/utils/format'
import { vietQrUrl } from '@/utils/bank'
import { withReceipt } from '@/utils/proof'
import AdjustBox from './parts/AdjustBox'

export default function PayPage() {
  const { ctvId: id } = useParams()
  const { data: d, err, reload } = usePage(() => accountingApi.payout(id), [id])
  const [act, busy] = useAct(reload)
  const cfg = useCfg(true)
  const { role } = useAuth()
  const [ref, setRef] = useState('')
  const [img, setImg] = useState(null) // ảnh UNC
  const [reason, setReason] = useState('')
  const [skip, setSkip] = useState(() => new Set()) // hồ sơ bỏ tick (mặc định tick hết)
  if (!d) return <PageState err={err} retry={reload} />
  const { user: ctv, bank = {}, rows = [], adjustments: adjs = [] } = d
  const min = cfg?.pay_min ?? 5
  const picked = rows.filter((r) => !skip.has(r.id))
  const partial = picked.length < rows.length
  // tổng = tiền hồ sơ đang tick + thưởng/trừ (d.total của máy chủ gồm mọi hồ sơ)
  const total = d.total - rows.reduce((t, r) => t + (skip.has(r.id) ? r.amount || 0 : 0), 0)
  const memo = d.memo // nội dung chuyển khoản: máy chủ đặt, cùng câu với file Excel (chốt 22/12/2026)
  // chưa có tài khoản trong hệ thống: không có mã QR nhưng vẫn ghi đã trả được (22/12/2026: kế toán có STK ở danh sách riêng)
  const hasBank = !!String(ctv.bank || bank.no || '').trim()
  const qr = hasBank ? vietQrUrl(ctv.bank, total, memo) : ''
  const selected = new Set(picked.map((r) => r.id))
  const toggle = (hid) => setSkip((s) => { const n = new Set(s); if (n.has(hid)) n.delete(hid); else n.add(hid); return n })
  const payable = (picked.length > 0 || adjs.length > 0) && total > 0
  const early = picked.length < min // chưa đủ hồ sơ: trả ngoại lệ
  const copy = (t) => copyText(t, `Đã chép: ${t}`)

  const pay = () => {
    if (!window.confirm(`Xác nhận đã thanh toán ${money(total)} cho ${ctv.name}?${early ? `\nThanh toán ngoại lệ: ${picked.length}/${min} hồ sơ.` : ''}`)) return
    // gửi kèm đúng danh sách + tổng tiền đang thấy (số vừa chuyển khoản): máy chủ từ chối nếu dữ liệu vừa đổi, tránh ghi phiếu lệch
    act('pay', async () => {
      const res = await accountingApi.pay(id, { house_ids: picked.map((r) => r.id), pick: true, adjustment_ids: adjs.map((a) => a.id), total, ref, exception: early, reason: reason.trim() })
      return withReceipt(res, [res.data.batch_id], img)
    }, {
      go: (data) => (data.batch_id ? `/batches/${data.batch_id}` : '/accounting'),
      fresh: true,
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
            <dd>
              {bank.owner || ctv.bank || <span className="text-bad">CTV chưa nhập tài khoản</span>}
              <BankTags bank={ctv.bank} names={[ctv.name, d.messenger_name]} />
            </dd>
            <dt>Số tiền</dt>
            <dd>
              <strong className="big">{money(total)}</strong>{' '}
              <button type="button" className="link-button" onClick={() => copy(total)}>
                Chép
              </button>
            </dd>
            <dt>Nội dung</dt>
            <dd>
              {memo}{' '}
              <button type="button" className="link-button" onClick={() => copy(memo)}>
                Chép
              </button>
            </dd>
          </dl>
          {qr && total > 0 && (
            <div className="qr">
              <img src={qr} alt="Mã VietQR" />
              <div className="stack tight">
                <strong>
                  {ctv.name} · {money(total)}
                </strong>
                <div>
                  <Button variant="secondary" onClick={() => copy(bank.no)}>
                    Sao chép STK
                  </Button>
                </div>
                <span>Mã VietQR có sẵn:</span>
                <ul>
                  <li>Ngân hàng + STK</li>
                  <li>Số tiền {money(total)}</li>
                  <li>Nội dung &quot;{memo}&quot;</li>
                </ul>
                <small className="muted">Quét bằng app ngân hàng là xong</small>
              </div>
            </div>
          )}
          <label className="field">
            <span>Mã giao dịch ngân hàng</span>
            <input className="input" value={ref} onChange={(e) => setRef(e.target.value)} />
          </label>
          <ProofDrop file={img} onFile={setImg} />
          {payable && early && (
            <>
              <p className="text-warn">
                {partial ? `Lần này thanh toán ${picked.length}/${min} hồ sơ.` : `CTV mới có ${rows.length}/${min} hồ sơ đã duyệt.`} Vẫn thanh toán ngoại lệ được. Lý do (nếu có) lưu vào lịch sử phiếu chi.
              </p>
              <input
                className="input"
                placeholder="Lý do thanh toán ngoại lệ (không bắt buộc)"
                aria-label="Lý do thanh toán ngoại lệ"
                maxLength={300}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </>
          )}
          <Button onClick={pay} disabled={!payable} loading={busy === 'pay'}>
            Xác nhận đã thanh toán {money(total)}
            {payable && early ? ' (thanh toán ngoại lệ)' : ''}
          </Button>
          {!payable && <p className="muted">Chưa thanh toán được: cần có hồ sơ hoặc khoản cộng / khấu trừ chờ thanh toán và tổng tiền lớn hơn 0đ.</p>}
        </div>
        {/* thêm / xoá thưởng, trừ: người kiểm duyệt (kế toán chỉ xem, phân quyền v0.5) */}
        <AdjustBox ctvId={ctv.id} adjs={adjs} act={act} busy={busy} houses={rows} editable={role === 'admin' || role === 'kiemduyet'} />
      </div>

      <div className="card stack">
        <h2>Hồ sơ thanh toán lần này</h2>
        <HouseTable rows={rows} showCtv={false} selectable selected={selected} onToggle={toggle} />
      </div>
    </section>
  )
}
