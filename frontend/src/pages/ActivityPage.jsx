// Nhật ký thao tác (/nhat-ky, chỉ admin; phân quyền v0.5): ai đã làm gì trong 1 ngày (duyệt, sửa giá, lập phiếu chi...).
// Lọc theo nhân viên (cả thẩm định viên) và ngày (mặc định hôm nay giờ VN). Máy chủ trả tối đa 500 dòng, mới nhất trước.
import { Link } from 'react-router-dom'
import { useKeptState } from '@/hooks/useKeep'
import usePage from '@/hooks/usePage'
import adminApi from '@/api/adminApi'
import { Empty, LoadErr, PageHead, PageState, Select } from '@/components/ui'
import { ROLE_LABEL, hsId, today, vnParts } from '@/utils/format'

const MAX_ROWS = 500

/** Giờ:phút theo giờ Việt Nam. */
const hhmm = (s) => {
  const p = vnParts(s)
  return p?.h ? `${p.h}:${p.mi}` : ''
}

export default function ActivityPage() {
  const [who, setWho] = useKeptState('who', '')
  const [day, setDay] = useKeptState('day', today())
  // Nhân viên (admin, kế toán, sale, người kiểm duyệt) + thẩm định viên
  const { data: staff } = usePage(() =>
    Promise.all([adminApi.staff(''), adminApi.staff('thamdinh')]).then(([a, b]) => {
      const seen = new Set()
      const rows = [...(a?.data?.rows || []), ...(b?.data?.rows || [])].filter((u) => !seen.has(u.id) && seen.add(u.id))
      return { data: rows }
    }),
  )
  const { data: d, err, busy, reload } = usePage(() => adminApi.activity({ user: who, day }), [who, day])

  const people = [
    { value: '', label: 'Tất cả nhân viên' },
    ...(staff || []).map((u) => ({ value: String(u.id), label: `${u.name} · ${ROLE_LABEL[u.role] || u.role}` })),
  ]
  const rows = d?.rows || []

  return (
    <section className="stack">
      <PageHead title="Nhật ký thao tác" sub="Thao tác của nhân viên trong ngày: duyệt, trả lại, sửa giá, lập phiếu chi... Mới nhất ở trên." />
      <div className="card row-wrap">
        <Select label="Nhân viên" value={who} options={people} onChange={setWho} />
        <label className="field">
          <span>Ngày</span>
          <input className="input" type="date" value={day} max={today()} onChange={(e) => setDay(e.target.value || today())} />
        </label>
      </div>
      {!d ? (
        <PageState err={err} retry={reload} />
      ) : (
        <div className="card">
          <LoadErr err={err} busy={busy} retry={reload} />
          {rows.length >= MAX_ROWS && <p className="muted">Đang hiện {MAX_ROWS} thao tác mới nhất trong ngày. Chọn 1 nhân viên để xem đủ.</p>}
          {!rows.length ? (
            <Empty title="Chưa có thao tác nào" text="Ngày này chưa ai thao tác. Chọn ngày hoặc nhân viên khác." />
          ) : (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Giờ</th>
                    <th>Người làm</th>
                    <th>Thao tác</th>
                    <th>Ghi chú</th>
                    <th>Liên quan</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((r) => (
                    <tr key={r.id}>
                      <td className="nowrap">{hhmm(r.at) || '—'}</td>
                      <td>
                        <strong>{r.user_name || '—'}</strong>
                      </td>
                      <td>{r.action || '—'}</td>
                      <td style={{ whiteSpace: 'pre-wrap' }}>{r.note || <span className="muted">—</span>}</td>
                      <td className="nowrap">
                        {r.house_id ? <Link to={`/houses/${r.house_id}`}>{hsId(r.house_id)}</Link> : null}
                        {r.house_id && r.batch_id ? ' · ' : null}
                        {r.batch_id ? <Link to={`/batches/${r.batch_id}`}>Phiếu chi #{r.batch_id}</Link> : null}
                        {!r.house_id && !r.batch_id && <span className="muted">—</span>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </section>
  )
}
