// Nhật ký thao tác (/nhat-ky, chỉ admin; phân quyền v0.5): ai đã làm gì trong 1 ngày (duyệt, sửa giá, lập phiếu chi...).
// Lọc theo nhân viên (cả thẩm định viên) và ngày (mặc định hôm nay giờ VN). Máy chủ trả tối đa 500 dòng, mới nhất trước.
// Slide (Mai) "nhật ký thao tác tường minh hơn: user đang làm gì, thời gian nào": khối tóm tắt từng người (số thao tác,
// giờ đầu - giờ cuối, các việc đã làm), lọc theo thao tác, thao tác tô màu theo loại, vai trò dưới tên người làm.
import { Link } from 'react-router-dom'
import { useKeptState } from '@/hooks/useKeep'
import usePage from '@/hooks/usePage'
import adminApi from '@/api/adminApi'
import { Empty, LoadErr, PageHead, PageState, Select } from '@/components/ui'
import { ROLE_LABEL, hsId, today, vnParts } from '@/utils/format'
import './activity.css'

const MAX_ROWS = 500

/** Giờ:phút theo giờ Việt Nam. */
const hhmm = (s) => {
  const p = vnParts(s)
  return p?.h ? `${p.h}:${p.mi}` : ''
}

/** Màu thao tác: duyệt xanh, từ chối đỏ, trả lại cam, tiền xanh đậm, còn lại xám. */
const actTone = (a = '') => {
  const s = a.toLowerCase()
  if (s.includes('hoàn tác')) return 'draft'
  if (s.includes('từ chối') || s.includes('xoá') || s.includes('xóa') || s.includes('huỷ') || s.includes('hủy') || s.includes('khoá')) return 'bad'
  if (s.includes('trả lại')) return 'wait'
  if (s.includes('phiếu') || s.includes('thanh toán') || s.includes('chuyển khoản') || s.includes('giá') || s.includes('thưởng') || s.includes('trừ')) return 'done'
  if (s.includes('duyệt') || s.includes('thẩm định')) return 'ok'
  return 'draft'
}

const initials = (n = '') =>
  n
    .trim()
    .split(/\s+/)
    .slice(-2)
    .map((w) => w[0] || '')
    .join('')
    .toUpperCase() || '?'

/** Tóm tắt theo người: số thao tác, giờ đầu / cuối (rows mới nhất trước), đếm từng loại thao tác. */
function byPerson(rows) {
  const m = new Map()
  for (const r of rows) {
    const k = `${r.user_name}|${r.user_role || ''}`
    let p = m.get(k)
    if (!p) {
      p = { id: k, name: r.user_name || '—', role: r.user_role, total: 0, first: r.at, last: r.at, acts: new Map() }
      m.set(k, p)
    }
    p.total++
    p.first = r.at // rows mới nhất trước: dòng sau cùng là sớm nhất
    const a = r.action || '—'
    p.acts.set(a, (p.acts.get(a) || 0) + 1)
  }
  return [...m.values()].sort((a, b) => b.total - a.total)
}

export default function ActivityPage() {
  const [who, setWho] = useKeptState('who', '')
  const [day, setDay] = useKeptState('day', today())
  const [act, setAct] = useKeptState('act', '')
  // Nhân viên (admin, kế toán, sale, người kiểm duyệt) + thẩm định viên
  const { data: staff } = usePage(() =>
    Promise.all([adminApi.staff(''), adminApi.staff('thamdinh')]).then(([a, b]) => {
      const seen = new Set()
      const rows = [...(a?.data?.rows || []), ...(b?.data?.rows || [])].filter((u) => !seen.has(u.id) && seen.add(u.id))
      return { data: rows }
    }),
  )
  const { data: d, err, busy, reload } = usePage(() => adminApi.activity({ user: who, day }), [who, day])

  // thẩm định viên là tài khoản CTV được bật quyền: nhật ký nhân viên chỉ có CTV khi là thẩm định viên
  const roleName = (role) => ROLE_LABEL[role === 'ctv' ? 'thamdinh' : role] || ''
  const people = [
    { value: '', label: 'Tất cả nhân viên' },
    ...(staff || []).map((u) => ({ value: String(u.id), label: `${u.name} · ${ROLE_LABEL[u.role] || u.role}` })),
  ]
  const all = d?.rows || []
  const acts = [...new Set(all.map((r) => r.action).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'vi'))
  const actOpts = [{ value: '', label: 'Tất cả' }, ...acts.map((a) => ({ value: a, label: a }))]
  const cur = acts.includes(act) ? act : '' // ngày mới không có thao tác đang chọn: coi như Tất cả (không kẹt bộ lọc)
  const rows = cur ? all.filter((r) => r.action === cur) : all
  const sum = byPerson(rows)
  // bấm thẻ 1 người: lọc theo người đó (tìm mã nhân viên theo tên + vai trò)
  const staffId = (p) => String((staff || []).find((u) => u.name === p.name && (u.role === p.role || (p.role === 'ctv' && u.appraiser)))?.id || '')

  return (
    <section className="stack">
      <PageHead title="Nhật ký thao tác" sub="Thao tác của nhân viên trong ngày: duyệt, trả lại, sửa giá, lập phiếu chi... Mới nhất ở trên." />
      <div className="card act-flt">
        <Select label="Nhân viên" value={who} options={people} onChange={setWho} />
        <Select label="Thao tác" value={cur} options={actOpts} onChange={setAct} />
        <label className="field">
          <span>Ngày</span>
          <input className="input" type="date" value={day} max={today()} onChange={(e) => setDay(e.target.value || today())} />
        </label>
      </div>
      {!d ? (
        <PageState err={err} retry={reload} />
      ) : (
        <>
          <LoadErr err={err} busy={busy} retry={reload} />
          {sum.length > 0 && (
            <div className="act-people">
              {sum.map((p) => (
                <button
                  type="button"
                  key={p.id}
                  className={`card act-person ${staffId(p) && who === staffId(p) ? 'on' : ''}`}
                  onClick={() => setWho(who && who === staffId(p) ? '' : staffId(p))}
                  aria-pressed={Boolean(staffId(p)) && who === staffId(p)}
                >
                  <span className="act-av">{initials(p.name)}</span>
                  <span className="act-who">
                    <strong>{p.name}</strong>
                    <small className="muted">{roleName(p.role)}</small>
                  </span>
                  <span className="act-num">
                    <b>{p.total}</b>
                    <small className="muted">
                      {hhmm(p.first)}
                      {p.first !== p.last ? ` – ${hhmm(p.last)}` : ''}
                    </small>
                  </span>
                  <span className="act-tags">
                    {[...p.acts.entries()]
                      .sort((a, b) => b[1] - a[1])
                      .map(([a, n]) => (
                        <span key={a} className={`badge tone-${actTone(a)}`}>
                          {a} · {n}
                        </span>
                      ))}
                  </span>
                </button>
              ))}
            </div>
          )}
          <div className="card">
            {all.length >= MAX_ROWS && <p className="muted">Đang hiện {MAX_ROWS} thao tác mới nhất trong ngày. Chọn 1 nhân viên để xem đủ.</p>}
            {!rows.length ? (
              <Empty title="Chưa có thao tác nào" text="Ngày này chưa ai thao tác. Chọn ngày hoặc nhân viên khác." />
            ) : (
              <div className="table-wrap">
                <table className="table act-table">
                  <thead>
                    <tr>
                      <th>Giờ</th>
                      <th>Người làm</th>
                      <th>Thao tác</th>
                      <th>Liên quan</th>
                      <th>Ghi chú</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((r) => (
                      <tr key={r.id}>
                        <td className="nowrap act-time">{hhmm(r.at) || '—'}</td>
                        <td className="nowrap">
                          <strong>{r.user_name || '—'}</strong>
                          {roleName(r.user_role) && <small className="muted act-role">{roleName(r.user_role)}</small>}
                        </td>
                        <td className="nowrap">
                          <span className={`badge tone-${actTone(r.action)}`}>{r.action || '—'}</span>
                        </td>
                        <td className="nowrap">
                          {r.house_id ? <Link to={`/houses/${r.house_id}`}>{hsId(r.house_id)}</Link> : null}
                          {r.house_id && r.batch_id ? ' · ' : null}
                          {r.batch_id ? <Link to={`/batches/${r.batch_id}`}>Phiếu chi #{r.batch_id}</Link> : null}
                          {!r.house_id && !r.batch_id && <span className="muted">—</span>}
                        </td>
                        <td style={{ whiteSpace: 'pre-wrap' }}>{r.note || <span className="muted">—</span>}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </>
      )}
    </section>
  )
}
