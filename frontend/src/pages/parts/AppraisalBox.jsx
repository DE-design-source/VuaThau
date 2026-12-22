// Thẩm định công trình (thẩm định viên, admin ở tab Thẩm định): chấm 1-4 sao từng tiêu chí + ghi chú (gõ hoặc đọc bằng
// giọng, VoiceNote), lưu phiếu của riêng mình.
import { useState } from 'react'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useCfg from '@/hooks/useCfg'
import houseApi from '@/api/houseApi'
import { Button, Icon, PageState } from '@/components/ui'
import VoiceNote from './VoiceNote'

const STAR = 'M12 2.8l2.8 5.9 6.4.8-4.7 4.4 1.2 6.4L12 17.2l-5.7 3.1 1.2-6.4-4.7-4.4 6.4-.8z'

// onSaved: báo trang công trình tải lại khung "Phiếu đã chấm" của admin
export default function AppraisalBox({ id, onSaved }) {
  const { data: d, err, reload } = usePage(() => houseApi.appraisal(id), [id])
  if (!d) return <PageState err={err} retry={reload} />
  // lưu xong tải lại: dựng lại form theo phiếu máy chủ trả về
  const saved = () => {
    reload()
    onSaved?.()
  }
  return <Form key={d.updated_at || 'new'} id={id} d={d} reload={saved} />
}

function Form({ id, d, reload }) {
  const [act, busy] = useAct(reload)
  const tips = useCfg()?.appraisal_tips
  const na = d.na || [] // slide 23: tiêu chí không áp dụng theo loại chụp (chỉ chụp ngoài: bê tông, MEP, sàn, trần)
  const [scores, setScores] = useState(() => Object.fromEntries(Object.entries(d.scores || {}).filter(([k]) => !na.includes(k))))
  const [note, setNote] = useState(d.note || '')
  const max = d.max_stars || 4
  const criteria = (d.criteria || []).filter((c) => !na.includes(c.key))
  const done = criteria.filter((c) => scores[c.key] > 0).length
  // slide 31: bấm câu mẫu thêm vào cuối ghi chú, nối bằng " · "
  const addTip = (t) => setNote((n) => (n.trim() ? `${n.trimEnd()} · ${t}` : t).slice(0, 2000))
  // slide (Mai) 18/12: điểm theo thang trung bình 4 (vd 3,2/4) = trung bình sao các tiêu chí đã chấm
  const mean = done ? criteria.reduce((s, c) => s + (scores[c.key] || 0), 0) / done : 0
  // bấm lại đúng số sao đang chọn: bỏ chấm tiêu chí đó
  const rate = (k, n) => setScores({ ...scores, [k]: scores[k] === n ? 0 : n })
  // góp ý 18/12/2026: phiếu đã lưu, chưa sửa gì thêm thì nút đổi màu xanh lá "Đã lưu"; sửa sao / ghi chú thì về nút Lưu
  const same = (a, b) => criteria.every((c) => (a[c.key] || 0) === (b[c.key] || 0))
  const isSaved = !!d.updated_at && same(scores, d.scores || {}) && note.trim() === (d.note || '').trim()

  return (
    <section className="td" aria-labelledby="td-title">
      <div className="td-head">
        <div>
          <h2 id="td-title">Thẩm định công trình</h2>
          <span>Chấm từ 1 đến {max} sao cho từng tiêu chí</span>
        </div>
        <span className="td-count">
          Đã chấm {done}/{criteria.length}
        </span>
      </div>
      <ul className="td-list">
        {(d.criteria || []).map((c) =>
          na.includes(c.key) ? (
            <li key={c.key} className="td-na">
              <span>{c.label}</span>
              <span className="td-na-tag">Không áp dụng</span>
            </li>
          ) : (
          <li key={c.key}>
            <span>{c.label}</span>
            <span className="td-stars" role="group" aria-label={c.label}>
              {Array.from({ length: max }, (_, i) => i + 1).map((n) => (
                <button key={n} type="button" aria-label={`${c.label}: ${n} sao`} aria-pressed={n <= (scores[c.key] || 0)} onClick={() => rate(c.key, n)}>
                  <svg aria-hidden="true" width="19" height="19" viewBox="0 0 24 24">
                    <path d={STAR} />
                  </svg>
                </button>
              ))}
            </span>
          </li>
          ),
        )}
      </ul>
      <div className="td-foot">
        <div className="td-note-head">
          <label htmlFor="td-note">Ghi chú thẩm định</label>
          {/* chữ chép từ ghi âm nối vào cuối ghi chú đang có */}
          <VoiceNote onOk={(t) => setNote((n) => (n.trim() ? `${n.trimEnd()}\n${t}` : t).slice(0, 2000))} />
        </div>
        {[
          ['tot', 'Điểm tốt', tips?.good],
          ['luu-y', 'Cần lưu ý', tips?.care],
        ].map(
          ([k, label, list]) =>
            list?.length > 0 && (
              <div key={k} className={`td-tips td-tips-${k}`}>
                <span>{label}</span>
                <div className="chips">
                  {list.map((t) => (
                    <button key={t} type="button" className="chip" onClick={() => addTip(t)}>
                      {t}
                    </button>
                  ))}
                </div>
              </div>
            ),
        )}
        <textarea
          id="td-note"
          rows={4}
          maxLength={2000}
          placeholder="Nhận xét thêm về công trình: điểm tốt, lỗi cần lưu ý, đề xuất cho nhà thầu…"
          value={note}
          onChange={(e) => setNote(e.target.value)}
        />
        <div className="td-total">
          <span>
            Điểm trung bình:{' '}
            <strong>
              {(Math.round(mean * 10) / 10).toString().replace('.', ',')}/{max}
            </strong>
            {na.length > 0 && <small className="muted"> ({criteria.length} tiêu chí áp dụng)</small>}
          </span>
          <Button
            variant={isSaved ? 'secondary' : 'primary'}
            className={`td-save${isSaved ? ' is-saved' : ''}`}
            loading={busy === 'save'}
            disabled={!done && !note.trim()}
            onClick={() => act('save', () => houseApi.saveAppraisal(id, { scores, note }))}
          >
            {isSaved ? (
              <>
                <Icon name="check" size={15} /> Đã lưu thẩm định
              </>
            ) : (
              'Lưu thẩm định'
            )}
          </Button>
        </div>
      </div>
    </section>
  )
}
