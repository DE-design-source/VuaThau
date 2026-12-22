// Thắc mắc tiền của CTV (slide Mai 19/12/2026 mục 4): nhân viên ghi tay theo tin Messenger, xử lý xong thì bấm Đã xử lý.
import { useState } from 'react'
import { Link } from 'react-router-dom'
import ctvApi from '@/api/ctvApi'
import { Button, Pill, Select } from '@/components/ui'
import { hsId, vnParts } from '@/utils/format'
import { houseOptions } from '@/utils/houseOptions'
import '@/components/ui/chiTra.css'

const dm = (s) => {
  const p = vnParts(s)
  return p ? `${p.d}/${p.mo}` : ''
}

export default function ComplaintBox({ ctvId, rows, houses, act, busy, onAdjust }) {
  const open = rows.filter((c) => !c.resolved_at)
  const [adding, setAdding] = useState(false)
  const [house, setHouse] = useState('')
  const [note, setNote] = useState('')
  const add = (e) => {
    e.preventDefault()
    act('complaint', () => ctvApi.addComplaint(ctvId, { house_id: Number(house) || 0, note: note.trim() })).then((j) => {
      if (!j) return
      setAdding(false)
      setHouse('')
      setNote('')
    })
  }
  return (
    <div className="card stack">
      <div className="row-between">
        <h2>CTV đang thắc mắc tiền</h2>
        {!adding && (
          <Button variant="secondary" onClick={() => setAdding(true)}>
            Thêm thắc mắc
          </Button>
        )}
      </div>
      {!open.length && !adding && <p className="muted">Không có thắc mắc nào.</p>}
      {open.map((c) => (
        <div key={c.id} className="claim stack tight">
          <div className="row-wrap">
            <Pill tone="wait">Chưa xử lý</Pill>
            <small className="muted">từ Messenger · {dm(c.created_at)}</small>
          </div>
          <span>
            {c.house_id ? `${hsId(c.house_id)}: ` : ''}
            {c.note}
          </span>
          <div className="row-wrap">
            {c.house_id && (
              <Link className="btn btn-secondary" to={`/houses/${c.house_id}`}>
                Mở {hsId(c.house_id)}
              </Link>
            )}
            {onAdjust && (
              <Button variant="secondary" onClick={() => onAdjust(c.house_id)}>
                Thêm khoản cộng / khấu trừ
              </Button>
            )}
            <Button variant="secondary" loading={busy === `claim${c.id}`} onClick={() => act(`claim${c.id}`, () => ctvApi.resolveComplaint(c.id))}>
              Đã xử lý
            </Button>
          </div>
        </div>
      ))}
      {adding && (
        <form className="stack tight" onSubmit={add}>
          <div className="field">
            <span>Hồ sơ liên quan (tuỳ chọn)</span>
            <Select ariaLabel="Hồ sơ liên quan" value={house} onChange={setHouse} options={houseOptions(houses)} />
          </div>
          <label className="field">
            <span>Nội dung thắc mắc</span>
            <input className="input" value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
          </label>
          <div className="row-wrap">
            <Button type="submit" disabled={!note.trim()} loading={busy === 'complaint'}>
              Lưu
            </Button>
            <Button type="button" variant="ghost" onClick={() => setAdding(false)}>
              Huỷ
            </Button>
          </div>
        </form>
      )}
    </div>
  )
}
