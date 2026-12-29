// Quyền & trạng thái của CTV (slide Mai 19/12/2026 mục 7, 15), tách khỏi thẻ Tài khoản nhận tiền.
import { useState } from 'react'
import ctvApi from '@/api/ctvApi'
import userApi from '@/api/userApi'
import { Button, Pill } from '@/components/ui'
import { money } from '@/utils/format'
import '@/components/ui/chiTra.css'

export default function RightsBox({ ctv, test, waiting, act, busy }) {
  const [locking, setLocking] = useState(false)
  const [reason, setReason] = useState('')
  const locked = !!ctv.locked
  return (
    <div className="card stack">
      <h2>Quyền &amp; trạng thái</h2>
      <div className="rights">
        <div>
          <span>Quyền thẩm định</span>
          <Pill tone={ctv.appraiser ? 'ok' : 'draft'}>{ctv.appraiser ? 'Bật' : 'Tắt'}</Pill>
          <Button
            variant="secondary"
            loading={busy === 'appraiser'}
            onClick={() =>
              window.confirm(
                ctv.appraiser ? `Tắt quyền thẩm định của ${ctv.name}?` : `Bật quyền thẩm định cho ${ctv.name}? App của CTV này có thêm mục Thẩm định để chấm sao công trình.`,
              ) && act('appraiser', () => userApi.appraiser(ctv.id, !ctv.appraiser))
            }
          >
            {ctv.appraiser ? 'Tắt' : 'Bật'}
          </Button>
        </div>
        {ctv.appraiser && (
          <div>
            <span>Vào ô nào cũng là thẩm định viên</span>
            <Pill tone={ctv.appraise_always ? 'ok' : 'draft'}>{ctv.appraise_always ? 'Bật' : 'Tắt'}</Pill>
            <Button
              variant="secondary"
              loading={busy === 'always'}
              onClick={() => act('always', () => userApi.appraiseAlways(ctv.id, !ctv.appraise_always))}
            >
              {ctv.appraise_always ? 'Tắt' : 'Bật'}
            </Button>
          </div>
        )}
        <div>
          <span>Tài khoản thử</span>
          <Pill tone={test ? 'wait' : 'draft'}>{test ? 'Bật' : 'Tắt'}</Pill>
          <Button variant="secondary" loading={busy === 'test'} onClick={() => act('test', () => ctvApi.setTest(ctv.id, !test))}>
            {test ? 'Tắt' : 'Bật'}
          </Button>
        </div>
        <div>
          <span>Trạng thái</span>
          {locked ? <Pill tone="bad">Đã khoá</Pill> : test ? <Pill tone="wait">Tài khoản thử</Pill> : <Pill tone="ok">Đang hoạt động</Pill>}
          {locked ? (
            <Button variant="secondary" loading={busy === 'lock'} onClick={() => window.confirm(`Mở khoá ${ctv.name}?`) && act('lock', () => userApi.lock(ctv.id, false))}>
              Mở khoá
            </Button>
          ) : (
            <Button variant="secondary" className="btn-danger" aria-expanded={locking} onClick={() => setLocking(!locking)}>
              Khoá...
            </Button>
          )}
        </div>
      </div>
      {locking && !locked && (
        <form
          className="lock-box stack tight"
          onSubmit={(e) => {
            e.preventDefault()
            act('lock', () => userApi.lock(ctv.id, true, reason.trim())).then((j) => j && setLocking(false))
          }}
        >
          <strong>Khoá tài khoản {ctv.name}?</strong>
          <span>CTV không đăng nhập app được, hồ sơ đang chờ ({money(waiting)}) vẫn giữ. Nhập lý do:</span>
          <input className="input" value={reason} maxLength={300} onChange={(e) => setReason(e.target.value)} aria-label="Lý do khoá" />
          <div className="row-wrap">
            <Button type="submit" variant="secondary" className="btn-danger" disabled={!reason.trim()} loading={busy === 'lock'}>
              Khoá
            </Button>
            <Button type="button" variant="ghost" onClick={() => (setReason(''), setLocking(false))}>
              Huỷ
            </Button>
          </div>
        </form>
      )}
    </div>
  )
}
