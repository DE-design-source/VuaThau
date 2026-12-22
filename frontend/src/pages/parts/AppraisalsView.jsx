// Kết quả thẩm định công trình, chỉ xem (admin trên trang hồ sơ, sale trên trang dự án; phân quyền v0.5):
// điểm trung bình các phiếu của thẩm định viên, sao trung bình từng tiêu chí, ghi chú kèm tên người chấm.
import usePage from '@/hooks/usePage'
import houseApi from '@/api/houseApi'
import { vnDate } from '@/utils/format'

const STAR = 'M12 2.8l2.8 5.9 6.4.8-4.7 4.4 1.2 6.4L12 17.2l-5.7 3.1 1.2-6.4-4.7-4.4 6.4-.8z'
const num = (n) => (Math.round(n * 10) / 10).toString().replace('.', ',')

/** hideEmpty: chưa có phiếu nào thì không hiện gì (mặc định hiện "Chưa có thẩm định"). title: tên khung (trang công trình
 *  của admin đã có khung chấm "Thẩm định công trình" ngay trên). */
export default function AppraisalsView({ id, hideEmpty = false, title = 'Thẩm định công trình' }) {
  const { data: d, err } = usePage(() => houseApi.appraisals(id), [id])
  // lỗi tải (vd máy chủ cũ chưa có API): không làm hỏng trang, chỉ ẩn khối
  if (!d || err) return null
  const rows = d.rows || []
  if (!rows.length && hideEmpty) return null
  const na = d.na || [] // slide 23: tiêu chí không áp dụng theo loại chụp, không tính vào điểm
  const criteria = (d.criteria || []).filter((c) => !na.includes(c.key))
  const max = d.max_stars || 4
  // sao trung bình từng tiêu chí (chỉ tính phiếu đã chấm tiêu chí đó)
  const avg = (k) => {
    const v = rows.map((r) => r.scores?.[k] || 0).filter((x) => x > 0)
    return v.length ? v.reduce((s, x) => s + x, 0) / v.length : 0
  }
  // slide (Mai) 18/12: điểm theo thang trung bình 4 (vd 3,2/4) = trung bình sao các tiêu chí đã chấm
  const avgs = criteria.map((c) => avg(c.key)).filter((x) => x > 0)
  const mean = avgs.length ? avgs.reduce((s, x) => s + x, 0) / avgs.length : 0
  const notes = rows.filter((r) => (r.note || '').trim())

  return (
    <section className="td" aria-labelledby={`tdv-${id}`}>
      <div className="td-head">
        <div>
          <h2 id={`tdv-${id}`}>{title}</h2>
          <span>{rows.length ? `${rows.length} phiếu của thẩm định viên, chỉ xem` : 'Chưa có thẩm định'}</span>
        </div>
        {rows.length > 0 && (
          <span className="td-count">
            {num(mean)}/{max}
          </span>
        )}
      </div>
      {rows.length > 0 && (
        <>
          <ul className="td-list">
            {(d.criteria || []).map((c) => {
              if (na.includes(c.key))
                return (
                  <li key={c.key} className="td-na">
                    <span>{c.label}</span>
                    <span className="td-na-tag">Không áp dụng</span>
                  </li>
                )
              const a = avg(c.key)
              return (
                <li key={c.key}>
                  <span>{c.label}</span>
                  <span className="td-stars td-ro" role="img" aria-label={`${c.label}: ${a ? `${num(a)} sao` : 'chưa chấm'}`}>
                    {Array.from({ length: max }, (_, i) => i + 1).map((n) => (
                      <span key={n} className={n <= Math.round(a) ? 'on' : ''}>
                        <svg aria-hidden="true" width="19" height="19" viewBox="0 0 24 24">
                          <path d={STAR} />
                        </svg>
                      </span>
                    ))}
                    <small className="muted">{a ? num(a) : '—'}</small>
                  </span>
                </li>
              )
            })}
          </ul>
          {notes.length > 0 && (
            <div className="td-foot">
              <span className="cap">Ghi chú thẩm định</span>
              {notes.map((r, i) => (
                <p key={`${r.by}-${i}`} style={{ margin: 0, whiteSpace: 'pre-wrap' }}>
                  {r.note}
                  <br />
                  <small className="muted">
                    {r.by || 'Thẩm định viên'}
                    {r.updated_at ? ` · ${vnDate(r.updated_at)}` : ''}
                  </small>
                </p>
              ))}
            </div>
          )}
        </>
      )}
    </section>
  )
}
