// Thưởng (+) / trừ (-) tiền cho CTV, cộng vào lần thanh toán tới. Dùng ở trang CTV và trang Thanh toán.
// editable: thêm / xoá khoản (admin, người kiểm duyệt; phân quyền v0.5). Kế toán chỉ xem.
import { useState } from 'react'
import ctvApi from '@/api/ctvApi'
import { Button, Select } from '@/components/ui'
import { hsId, money, vnDate } from '@/utils/format'
import { houseOptions } from '@/utils/houseOptions'
import '@/components/ui/chiTra.css'

/** "20000" -> "20.000 đ" khi gõ; xoá lùi vào chữ đ thì bỏ 1 chữ số. */
const dots = (s, prev) => {
  let n = s.replace(/\D/g, '').replace(/^0+/, '').slice(0, 9)
  if (prev.endsWith(' đ') && s === prev.slice(0, -1)) n = n.slice(0, -1)
  return n ? `${Number(n).toLocaleString('vi-VN')} đ` : ''
}

export default function AdjustBox({ ctvId, adjs, act, busy, houses = [], house, editable = true }) {
  const [plus, setPlus] = useState(true)
  const [hid, setHid] = useState(house ? String(house) : '')
  const [amount, setAmount] = useState('')
  const [reason, setReason] = useState('')
  const signed = (Number(amount.replace(/\D/g, '')) || 0) * (plus ? 1 : -1)
  return (
    <div className="card stack" id="thuong-tru">
      <h2>Khoản cộng / khấu trừ</h2>
      {adjs.length ? (
        <ul className="list">
          {adjs.map((a) => (
            <li key={a.id} className="row-between">
              <span>
                <strong className={a.amount > 0 ? 'text-ok' : 'text-bad'}>
                  {a.amount > 0 ? '+' : ''}
                  {money(a.amount)}
                </strong>{' '}
                {a.house_id ? `${hsId(a.house_id)}: ` : ''}
                {a.note}
                <small className="muted d-block">
                  {vnDate(a.created_at)}
                  {a.by_name ? ` · ${a.by_name}` : ''}
                  {a.batch_id ? ` · đã trả ở phiếu chi #${a.batch_id}` : ' · chờ trả'}
                </small>
              </span>
              {editable && !a.batch_id && (
                <Button
                  variant="ghost"
                  loading={busy === `del${a.id}`}
                  onClick={() => window.confirm('Xoá khoản này?') && act(`del${a.id}`, () => ctvApi.deleteAdjustment(a.id))}
                >
                  Xoá
                </Button>
              )}
            </li>
          ))}
        </ul>
      ) : (
        <p className="muted">Chưa có khoản nào.</p>
      )}
      {editable && (
        <form
          className="stack tight"
          onSubmit={(e) => {
            e.preventDefault()
            act('adj', () => ctvApi.addAdjustment(ctvId, { amount: signed, reason: reason.trim(), house_id: Number(hid) || 0 })).then((j) => {
              if (j) {
                setAmount('')
                setReason('')
                setHid('')
              }
            })
          }}
        >
          <div className="sign-seg">
            <button type="button" className={plus ? 'on plus' : ''} aria-pressed={plus} onClick={() => setPlus(true)}>
              + Khoản cộng
            </button>
            <button type="button" className={plus ? '' : 'on minus'} aria-pressed={!plus} onClick={() => setPlus(false)}>
              − Khấu trừ
            </button>
          </div>
          <label className="field">
            <span>Số tiền</span>
            <input className="input" inputMode="numeric" value={amount} onChange={(e) => setAmount(dots(e.target.value, amount))} />
          </label>
          <div className="field">
            <span>Hồ sơ liên quan (tuỳ chọn)</span>
            <Select ariaLabel="Hồ sơ liên quan" value={hid} onChange={setHid} options={houseOptions(houses)} />
          </div>
          <label className="field">
            <span>Lý do (bắt buộc)</span>
            <input className="input" value={reason} onChange={(e) => setReason(e.target.value)} />
          </label>
          {signed !== 0 && (
            <p className={plus ? 'text-ok' : 'text-bad'}>
              Sẽ {plus ? 'cộng +' : 'trừ −'}
              {money(Math.abs(signed))} vào lần chi tới
            </p>
          )}
          <div>
            <Button type="submit" disabled={!signed || !reason.trim()} loading={busy === 'adj'}>
              Lưu
            </Button>
          </div>
        </form>
      )}
    </div>
  )
}
