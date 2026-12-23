// 1 hồ sơ (/houses/:id) cho admin, người kiểm duyệt, kế toán, thẩm định viên, theo thiết kế 18/11/2026 (kiểu trang chi tiết Airbnb):
//   trái: mã + trạng thái + ảnh đạt (AI đã kiểm tra: chỉ hồ sơ AI đã đọc), địa chỉ, giai đoạn; ảnh khảm (1 lớn + 4 nhỏ, xem tất cả); nhật ký công trình 8 bước;
//         tiền hồ sơ, chuyển khoản cho CTV, tiến trình duyệt; lịch sử.
//   phải: nút Trả lại / Từ chối / Duyệt hồ sơ (+ hồ sơ kế tiếp) hoặc Hoàn tác; thông tin công trình (sửa được); bản đồ.
// Admin + người kiểm duyệt: duyệt / trả lại / từ chối, hoàn tác, sửa thông tin, tách ảnh công trình khác (chatbot gộp nhầm)
// ra hồ sơ mới, sửa tiền hồ sơ đã duyệt. Kế toán + người kiểm duyệt: sang trang thanh toán CTV. Admin: xem kết quả thẩm định.
// Kế toán: máy chủ bỏ tên / SĐT nhà thầu, AI đọc khác, lỗi ảnh (ô trống hiện "—").
import { useEffect, useRef, useState } from 'react'
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useCfg from '@/hooks/useCfg'
import useAuth from '@/hooks/useAuth'
import houseApi from '@/api/houseApi'
import { AuthImage, Button, Icon, Lightbox, PageState, PhotoGrid, Pill, PriceButton, Select, StatusBadge, hsId, photoPath } from '@/components/ui'
import AppraisalBox from './parts/AppraisalBox'
import AppraisalsView from './parts/AppraisalsView'
import { isMasked, privacyOn } from '@/utils/privacy'
import { REASONS, aiDiffText, bankParts, copyGmap, effScope, gmapUrl, money, parseMoney, vnDate, vnTime } from '@/utils/format'
import { KINDS, KIND_LABEL } from '@/utils/mapFilter'
import { isLoose, looseText } from '@/utils/loose'
import { dupTag, houseTags } from '@/utils/warn'
import ctvApi from '@/api/ctvApi'

// Mô tả 8 giai đoạn (hiện khi rê chuột ở nhật ký công trình)
const STAGE_DESC = {
  'Chuẩn bị mặt bằng': 'Giấy phép, dọn dẹp, định vị tim mốc',
  'Ép cọc, đào móng': 'Ép cọc bê tông, đào hố móng',
  'Thi công móng': 'Móng, đà kiềng, hầm phân',
  'Xây phần thô': 'Cột, dầm, sàn từng tầng',
  'Xây tường, đổ mái': 'Tường bao, cầu thang, mái',
  'Điện nước âm tường': 'Đi ống, dây, chống thấm',
  'Hoàn thiện': 'Trát, ốp lát, sơn bả, cửa',
  'Bàn giao': 'Nghiệm thu, vệ sinh, bàn giao',
}

/** Cảnh báo trùng / AI ở trang hồ sơ (slide 30): tiêu đề ngắn + tóm tắt 2 dòng, "Xem thêm" mở toàn văn. */
function DupNote({ dup }) {
  const [open, setOpen] = useState(false)
  const t = dupTag(dup)
  const long = dup.length > 160
  return (
    <div className={`note dup-note tone-${t.tone === 'bad' ? 'bad' : 'warn'}`}>
      <b className="inline">
        <Icon name={t.tone === 'bad' ? 'xCircle' : 'alert'} size={15} /> {t.head || t.text}
      </b>
      <p className={open || !long ? '' : 'clamp-2'}>{open ? dup : t.summary}</p>
      {long && (
        <button type="button" className="link-button" onClick={() => setOpen(!open)}>
          {open ? 'Thu gọn ▴' : 'Xem thêm ▾'}
        </button>
      )}
    </div>
  )
}

// Gộp lỗi từng ảnh theo loại lỗi: "Không thấy công trình đang xây: ảnh 3, 5"
function groupIssues(issues) {
  const m = new Map()
  for (const it of issues) for (const p of it.problems || []) m.set(p, [...(m.get(p) || []), it.index])
  return [...m]
}

export default function HousePage() {
  const { id } = useParams()
  const [sp] = useSearchParams()
  // Thứ tự duyệt lần lượt theo hàng chờ: ?order=asc (cũ nhất trước), mặc định như hàng chờ (mới nhất trước)
  const order = sp.get('order') === 'asc' ? 'asc' : 'desc'
  const { data: d, err, reload } = usePage(() => houseApi.get(id, { order }), [id, order])
  if (!d) return <PageState err={err} retry={reload} />
  // Vừa sang hồ sơ khác (duyệt lần lượt): chờ dữ liệu hồ sơ mới
  if (String(d.house?.id) !== String(id)) return <PageState err={err} retry={reload} />
  // mở từ hàng chờ (slide 28): menu, breadcrumb, nút quay lại giữ ngữ cảnh Duyệt công trình
  const fromQueue = sp.get('tu') === 'hang-cho'
  return <House key={`${id}-${d.house.status}`} id={id} d={d} reload={reload} order={order} fromQueue={fromQueue} />
}

/** Đường dẫn hồ sơ khi duyệt lần lượt: giữ thứ tự và ngữ cảnh hàng chờ. */
const queueTo = (nid, order, fromQueue) => {
  const q = [fromQueue && 'tu=hang-cho', order === 'asc' && 'order=asc'].filter(Boolean).join('&')
  return `/houses/${nid}${q ? `?${q}` : ''}`
}

function House({ id, d, reload, order, fromQueue }) {
  const { role } = useAuth()
  const cfg = useCfg()
  const [act, busy] = useAct(reload)
  const [showLogs, setShowLogs] = useState(false)
  const [asMasked, setAsMasked] = useState(false) // xem ảnh như sale / CTV thấy (SĐT đã che)
  const [del, setDel] = useState(null) // id ảnh admin đang chọn xoá
  const [sheets, setSheets] = useState(0) // admin vừa lưu phiếu: tải lại khung Phiếu đã chấm
  const [made, setMade] = useState(null) // mã hồ sơ vừa tách (giữ ở đây: khối Tách hồ sơ dựng lại khi số ảnh đổi)
  const [infoDirty, setInfoDirty] = useState(false) // thông tin công trình sửa chưa lưu: khoá Duyệt, Hồ sơ kế tiếp
  const h = d.house
  const ps = d.photos || []
  // thẩm định viên: máy chủ không gửi tiền, tài khoản, SĐT CTV (appraiser_view.go), không hiện các ô này; chấm phiếu thẩm định
  const td = role === 'thamdinh'
  // duyệt, sửa hồ sơ, sửa giá: admin + người kiểm duyệt (phân quyền v0.5)
  const admin = role === 'admin' || role === 'kiemduyet'
  const canMoney = ['admin', 'ketoan', 'kiemduyet'].includes(role)
  // thắc mắc tiền chưa xử lý (slide Mai 19/12/2026 mục 4)
  const claims = usePage(() => (canMoney ? ctvApi.houseComplaints(id) : Promise.resolve({ data: null })), [id, canMoney])
  const issues = d.issues || []
  const fieldsTodo = (d.checklist || []).filter((c) => !c.ok && c.key !== 'anh')
  const bank = bankParts(h.ctv_bank)
  const stages = cfg?.stages || []
  const amount = h.status === 'nhap' || h.status === 'tra_lai' ? d.pay : h.amount
  const rejected = h.status === 'tu_choi' // từ chối: không trả tiền, như danh sách hồ sơ (0đ, số gốc gạch ngang)
  // AI chỉ đọc ảnh hồ sơ nộp qua app (Messenger: không qua AI)
  const aiChecked = h.ai_state === 'xong'
  const allValid = d.valid === ps.length && ps.length > 0

  return (
    <section className="hp">
      <div className="hp-cols">
        {/* ---------------- cột trái ---------------- */}
        <div className="hp-left">
          <HouseBack admin={admin} fromQueue={fromQueue} />
          {fromQueue && admin && h.status === 'cho_duyet' && d.queue_pos > 0 && (
            <small className="hp-pos muted">
              Hồ sơ {d.queue_pos}/{d.queue_left + 1} trong hàng chờ
              {d.queue_next && !infoDirty && (
                <>
                  {' '}
                  · <Link to={queueTo(d.queue_next, order, fromQueue)}>Hồ sơ kế tiếp ›</Link>
                </>
              )}
            </small>
          )}
          <div className="hp-head">
            <div className="hp-head-main">
              <div className="hp-meta">
                <span>
                  Mã số <b>{hsId(h.id)}</b>
                </span>
                {isLoose(h) && ['cho_duyet', 'da_duyet'].includes(h.status) ? <Pill tone="wait">Chờ phân loại</Pill> : <StatusBadge status={h.status} />}
                <span className={`hp-ai ${allValid ? '' : 'warn'}`}>
                  <i>{allValid ? '✓' : '!'}</i>
                  {aiChecked && (
                    <>
                      <span>AI đã kiểm tra</span>
                      <em />
                    </>
                  )}
                  <span>
                    <b>
                      {d.valid}/{ps.length}
                    </b>{' '}
                    ảnh đạt
                  </span>
                </span>
                {h.source === 'inbox' && <span className="hp-src">Messenger</span>}
                {h.ai_state === 'dang_doc' && <span className="muted">AI đang đọc ảnh…</span>}
              </div>
              <h1>{h.address || 'Chưa có địa chỉ'}</h1>
              <div className="hp-stage-line">
                <span>Đang thi công tới bước</span>
                <span className="hp-stage">
                  <i />
                  {h.stage || 'Chưa rõ'}
                </span>
                <span className="hp-dot">·</span>
                <span>Cập nhật {vnDate(h.submitted_at || h.created_at)}</span>
              </div>
            </div>
            <Link to={`/ctvs/${h.ctv_id}`} className="hp-ctv">
              <span className="hp-avatar">
                {(h.ctv_name || '?').trim().split(/\s+/).pop()?.[0]?.toUpperCase() || '?'}
                {h.vip && <em title="CTV chụp công trình này đầu tiên">VIP</em>}
              </span>
              <span>
                <small>CTV</small>
                <b>{h.ctv_name}</b>
              </span>
            </Link>
          </div>

          {claims.data?.rows?.map((c) => (
            <div key={c.id} className="note tone-wait inline">
              <Icon name="alert" size={16} /> <Link to={`/ctvs/${h.ctv_id}`}>CTV đang thắc mắc tiền</Link>: {c.note}
            </div>
          ))}
          {h.dup && !(h.status === 'tu_choi' && h.dup === h.note) && !isLoose(h) && <DupNote dup={h.dup} />}
          {h.dup && !(h.status === 'tu_choi' && h.dup === h.note) && isLoose(h) && (
            <div className="note tone-warn inline">
              <Icon name="alert" size={16} /> {looseText(h)} {h.status === 'da_chi' && <Pill tone="bad">Đã thanh toán, chưa xác minh</Pill>}
            </div>
          )}
          {h.ai_diff && (
            <div className="note tone-warn inline">
              <Icon name="alert" size={16} /> AI đọc trên ảnh khác {aiDiffText(h.ai_diff)} đang lưu. Xem giá trị AI đọc ở phần Thông tin công trình.
            </div>
          )}
          {h.status === 'tra_lai' && h.note && <div className="note tone-warn">Đã trả lại cho CTV: {h.note}</div>}
          {h.status === 'tu_choi' && (
            <div className="note tone-bad">
              {h.dup_of ? 'Tự từ chối vì chụp trùng' : 'Đã từ chối'}: {h.note || 'không ghi lý do'}
              {h.dup_of && (
                <>
                  {' '}
                  <Link to={`/houses/${h.dup_of}`}>Xem hồ sơ {hsId(h.dup_of)} đã chụp trước</Link>
                  {admin && '. AI nhầm thì bấm Hoàn tác để đưa về chờ duyệt.'}
                </>
              )}
            </div>
          )}

          {/* ảnh + video: khảm theo hàng 3 ô (ô rộng theo tỉ lệ ảnh), 2 hàng đầu; bấm nút xem tất cả */}
          {ps.length + (d.videos || []).length === 0 ? <p className="muted">Chưa có ảnh.</p> : <Mosaic ps={ps} videos={d.videos || []} masked={asMasked} onRemove={admin && ps.length > 1 ? setDel : null} onRotate={admin ? (pid) => act('rot', () => houseApi.rotatePhoto(id, pid, 90)) : null} />}
          {admin && <AddPhotos id={id} n={ps.length} status={h.status} act={act} busy={busy} />}
          {admin && del && ps.some((p) => p.id === del) && (
            <RemovePhoto key={del} id={id} pid={del} n={ps.findIndex((p) => p.id === del) + 1} total={ps.length} status={h.status} act={act} busy={busy} onClose={() => setDel(null)} />
          )}
          {ps.some((p) => p.masked > 0) && (
            <p className="hp-masked muted">
              Đã tự che SĐT trên {ps.filter((p) => p.masked > 0).length} ảnh khi sale, CTV, Google Drive xem (bạn đang xem {asMasked ? 'bản đã che' : 'ảnh gốc'}).{' '}
              <button type="button" className="link-btn" onClick={() => setAsMasked(!asMasked)}>
                {asMasked ? 'Xem ảnh gốc' : 'Xem bản đã che'}
              </button>
            </p>
          )}
          {admin && h.status === 'cho_duyet' && ps.length > 1 && <Split key={ps.length} id={id} ps={ps} videos={d.videos || []} act={act} busy={busy} onMade={setMade} />}
          {made && (
            <div className="note tone-ok">
              Đã tách ra hồ sơ mới. <Link to={`/houses/${made}`}>Mở hồ sơ vừa tách {hsId(made)}</Link>
            </div>
          )}
          {(issues.length > 0 || fieldsTodo.length > 0) && (
            <ul className="issues">
              {groupIssues(issues).map(([problem, idx]) => (
                <li key={problem}>
                  {problem}: ảnh {idx.join(', ')}
                </li>
              ))}
              {fieldsTodo.map((c) => (
                <li key={c.key}>{c.message || c.label}</li>
              ))}
            </ul>
          )}

          {/* nhật ký công trình: 8 giai đoạn */}
          {stages.length > 0 && <Milestones stages={stages} current={stages.indexOf(h.stage)} journal={d.journal || []} />}

          {/* tiền + chuyển khoản + tiến trình */}
          <div className="hp-card">
            <div className="hp-money">
              {!td && (
                <div className="hp-price">
                  <b>{!rejected && amount > 0 && canMoney ? <PriceButton id={h.id}>{money(amount)}</PriceButton> : money(rejected ? 0 : amount)}</b>
                  <span>tiền hồ sơ</span>
                  {rejected ? (
                    <small className="muted">
                      {amount > 0 && <s>{money(amount)}</s>} Hồ sơ từ chối không được tính tiền
                    </small>
                  ) : (
                    (d.videos || []).length > 0 && d.video_bonus > 0 && amount > 0 && <small className="muted">gồm thưởng video {money(d.video_bonus)}</small>
                  )}
                </div>
              )}
              <div className="hp-box hp-box-2">
                <div>
                  <span className="cap">Ảnh đạt</span>
                  <div>
                    {d.valid}/{ps.length}
                  </div>
                </div>
                <div>
                  <span className="cap">Giai đoạn</span>
                  <div>{h.stage || '—'}</div>
                </div>
              </div>
            </div>
            {!td && <Scope h={h} payScope={d.pay_scope} editable={admin && ['cho_duyet', 'da_duyet'].includes(h.status)} act={act} busy={busy} id={id} />}
            {!td && (
              <>
                <hr />
                <div className="stack-sm">
                  <span className="cap">Chuyển khoản cho cộng tác viên</span>
                  <div className="hp-box hp-box-4">
                    <div>
                      <span className="cap">Ngân hàng</span>
                      <div>{bank.name || '—'}</div>
                    </div>
                    <div>
                      <span className="cap">Chủ tài khoản</span>
                      <div>{bank.owner || (h.ctv_bank ? '—' : <span className="muted">Chưa có tài khoản</span>)}</div>
                    </div>
                    {/* góp ý 23/12/2026: số tài khoản thành cột riêng, luôn hiện (kể cả trùng số điện thoại) */}
                    <div>
                      <span className="cap">Số tài khoản</span>
                      <div>{bank.no || '—'}</div>
                    </div>
                    <div>
                      <span className="cap">Số điện thoại</span>
                      <div>{h.ctv_phone || '—'}</div>
                    </div>
                  </div>
                  {!h.ctv_bank && h.source !== 'inbox' && h.status !== 'da_chi' && !rejected && (
                    <NoBank h={h} act={act} busy={busy} />
                  )}
                </div>
              </>
            )}
            <hr />
            <div className="stack-sm">
              <span className="cap">Tiến trình duyệt</span>
              <div className="hp-steps">
                {(d.steps || []).map((s, k) => (
                  <div key={k} className={`hp-step ${s.state}`} title={s.hint || ''}>
                    <i />
                    <b>{s.title}</b>
                    <small>
                      {s.who}
                      {s.at ? ` · ${vnTime(s.at)}` : ''}
                    </small>
                  </div>
                ))}
              </div>
            </div>
          </div>

          {admin && ['cho_duyet', 'da_duyet'].includes(h.status) && <AmountForm key={h.amount} id={id} act={act} busy={busy} amount={h.amount} />}

          {d.logs?.length > 0 && (
            <div className="hp-logs">
              <a href="#lich-su" className="hp-link muted" onClick={(e) => (e.preventDefault(), setShowLogs(!showLogs))}>
                {showLogs ? 'Ẩn lịch sử chỉnh sửa' : `Xem lịch sử chỉnh sửa (${d.logs.length})`}
              </a>
              {showLogs && (
                <ul className="log">
                  {[...d.logs].reverse().map((l) => (
                    <li key={l.id}>
                      <small className="muted">{vnTime(l.at)}</small>
                      <span>
                        <strong>{l.action}</strong> · {l.user_name}
                      </span>
                      {l.note && <small className="muted">{l.note}</small>}
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}
        </div>

        {/* ---------------- cột phải ---------------- */}
        <div className="hp-right">
          <div className="hp-actions">
            {/* thanh duyệt kèm tóm tắt ở đầu cột phải (góp ý 22/12/2026: đưa lên trên lại, thay slide 21 dính đáy) */}
            {admin && h.status === 'cho_duyet' && (
              <Review
                id={id}
                h={h}
                d={d}
                act={act}
                busy={busy}
                left={d.queue_left}
                next={d.queue_next}
                order={order}
                fromQueue={fromQueue}
                reasons={cfg?.reasons || REASONS}
                mediaSig={d.media_sig}
                unsaved={infoDirty}
                loose={isLoose(h)}
              />
            )}
            {admin && ['da_duyet', 'tra_lai', 'tu_choi'].includes(h.status) && (
              <div className="hp-done">
                <div>
                  <b>{{ da_duyet: 'Đã duyệt hồ sơ', tra_lai: 'Đã trả lại cho CTV', tu_choi: 'Đã từ chối hồ sơ' }[h.status]}</b>
                  <small>
                    {{
                      da_duyet: isLoose(h) ? '' : `Chuyển kế toán thanh toán ${money(h.amount)} cho ${h.ctv_name}.`,
                      tra_lai: `${h.ctv_name} sẽ thấy lý do trên app.`,
                      tu_choi: 'Hồ sơ không được tính tiền.',
                    }[h.status]}
                  </small>
                </div>
                <a
                  href="#hoan-tac"
                  onClick={(e) => {
                    e.preventDefault()
                    if (window.confirm(`Đưa hồ sơ ${hsId(h.id)} về Chờ duyệt?`)) act('undo', () => houseApi.undo(id))
                  }}
                >
                  Hoàn tác
                </a>
              </div>
            )}
            {!admin && <StatusBadge status={h.status} />}
            {canMoney && h.status === 'da_duyet' && !isLoose(h) && (
              <Link
                className="btn btn-primary"
                to={`/payouts/${h.ctv_id}`}
                title="Sang trang trả tiền: trả gộp mọi hồ sơ chờ thanh toán của CTV này"
              >
                Thanh toán cho CTV này
              </Link>
            )}
          </div>

          <InfoForm id={id} h={h} act={act} busy={busy} stages={stages} aiTag={d.ai_fields || []} editable={admin && h.status !== 'da_chi'} onDirty={setInfoDirty} />
          {/* góp ý 17/12/2026: admin và thẩm định viên chấm phiếu ngay ở trang công trình; admin xem thêm phiếu của mọi người */}
          {(td || role === 'admin') && <AppraisalBox id={id} onSaved={() => setSheets((n) => n + 1)} />}
          {role === 'admin' && <AppraisalsView key={sheets} id={id} title="Phiếu đã chấm" />}
        </div>
      </div>
    </section>
  )
}

const SCOPES = [
  ['ngoai', 'Chỉ chụp ngoài'],
  ['trong_ngoai', 'Chụp trong + ngoài'],
]

/** Loại chụp: chỉ bên ngoài công trình / cả trong lẫn ngoài (tiền khác nhau). AI gợi ý theo ảnh, admin chọn khi duyệt. */
function Scope({ id, h, payScope = {}, editable, act, busy }) {
  // hồ sơ Messenger chưa ai chọn: tính như chỉ chụp ngoài (khớp máy chủ)
  const cur = h.scope || h.scope_ai || (h.source === 'inbox' ? 'ngoai' : '')
  const ai = h.scope_ai && SCOPES.find(([k]) => k === h.scope_ai)?.[1]
  if (!cur && !editable) return null // hồ sơ cũ: tính tiền như trước
  return (
    <div className="hp-scope">
      <span className="cap">Loại chụp</span>
      <div className="hp-seg" role="radiogroup" aria-label="Loại chụp">
        {SCOPES.map(([k, label]) => (
          <button
            key={k}
            type="button"
            role="radio"
            aria-checked={cur === k}
            className={cur === k ? 'on' : ''}
            disabled={!editable || busy === 'scope'}
            onClick={() => cur !== k && act('scope', () => houseApi.setScope(id, k))}
          >
            <b>{label}</b>
            {payScope[k] != null && <small>{money(payScope[k])}</small>}
          </button>
        ))}
      </div>
      <small className="muted">
        {ai ? `AI gợi ý: ${ai}` : h.source === 'inbox' ? 'Hồ sơ Messenger không qua AI, mặc định chỉ chụp ngoài' : 'AI chưa gợi ý'}
        {h.scope && h.scope_ai && h.scope !== h.scope_ai ? ' · admin đã chọn khác' : ''}
      </small>
    </div>
  )
}

const ROW = 3 // ô mỗi hàng
const SHOW_ROWS = 2 // số hàng khi thu gọn

/** Ảnh khảm (thiết kế 19/11): hàng 3 ô cao bằng nhau, ô rộng theo tỉ lệ thật của ảnh / video (đo khi tải xong).
 *  Video đứng sau ảnh 1. Ảnh 1 có nhãn "Ảnh 1 · Đạt", ảnh khác có dấu ✓ / ✕. Bấm ảnh: xem lớn; bấm video: phát. */
/** Tách hồ sơ: chatbot Messenger gắn ảnh nhiều công trình vào 1 hồ sơ. Admin chọn ảnh / video của công trình khác,
 *  nhập địa chỉ -> hồ sơ mới cùng CTV (chờ duyệt), tiền 2 hồ sơ tính lại. */
function Split({ id, ps, videos, act, busy, onMade }) {
  const [open, setOpen] = useState(false)
  const [pick, setPick] = useState({}) // 'p12' | 'v3' -> true
  const [addr, setAddr] = useState('')
  const [at, setAt] = useState(null)
  const [needAddr, setNeedAddr] = useState(false) // bấm Tách mà chưa nhập địa chỉ
  const addrRef = useRef(null)
  const toggle = (k) => setPick((x) => ({ ...x, [k]: !x[k] }))
  const photos = ps.filter((p) => pick[`p${p.id}`]).map((p) => p.id)
  const vids = videos.filter((v) => pick[`v${v.id}`]).map((v) => v.id)
  const all = photos.length === ps.length
  if (!open)
    return (
      <div className="hp-split-open">
        <Button variant="secondary" onClick={() => setOpen(true)}>
          Tách hồ sơ
        </Button>
        <small className="muted">Hồ sơ có ảnh của công trình khác (chatbot gộp nhầm)? Tách ra hồ sơ mới.</small>
      </div>
    )
  return (
    <form
      className="card stack hp-split"
      onSubmit={(e) => {
        e.preventDefault()
        if (!addr.trim()) {
          setNeedAddr(true)
          addrRef.current?.focus()
          return
        }
        if (!window.confirm(`Tách ${photos.length} ảnh${vids.length ? `, ${vids.length} video` : ''} sang hồ sơ mới tại "${addr.trim()}"?`)) return
        act('split', () => houseApi.split(id, { photos, videos: vids, address: addr })).then((j) => j?.new_id && onMade(j.new_id))
      }}
    >
      <div className="row-between">
        <h2>Tách hồ sơ</h2>
        <Button variant="ghost" type="button" onClick={() => setOpen(false)}>
          Đóng
        </Button>
      </div>
      <p className="muted">Bấm chọn các ảnh{videos.length ? ' / video' : ''} của công trình khác. Bấm ⌕ ở góc ảnh để xem lớn.</p>
      <div className="hp-split-grid">
        {ps.map((p, i) => (
          <label key={p.id} className={`hp-split-tile${pick[`p${p.id}`] ? ' on' : ''}`}>
            <input type="checkbox" checked={!!pick[`p${p.id}`]} onChange={() => toggle(`p${p.id}`)} />
            <AuthImage path={photoPath(p)} alt={`Ảnh ${i + 1}`} />
            <span>{i + 1}</span>
            <button type="button" className="hp-split-zoom" aria-label={`Xem lớn ảnh ${i + 1}`} onClick={(e) => (e.preventDefault(), setAt(i))}>
              ⌕
            </button>
          </label>
        ))}
        {videos.map((v, i) => (
          <label key={`v${v.id}`} className={`hp-split-tile${pick[`v${v.id}`] ? ' on' : ''}`}>
            <input type="checkbox" checked={!!pick[`v${v.id}`]} onChange={() => toggle(`v${v.id}`)} />
            <video src={v.src} preload="metadata" muted playsInline />
            <span>Video {i + 1}</span>
          </label>
        ))}
      </div>
      <label className="field">
        <span>Địa chỉ công trình tách ra</span>
        <input
          ref={addrRef}
          className="input"
          value={addr}
          onChange={(e) => (setAddr(e.target.value), e.target.value.trim() && setNeedAddr(false))}
          placeholder="VD: 6 Sơn Thủy 3, P. Ngũ Hành Sơn, Đà Nẵng"
          maxLength={500}
          aria-invalid={needAddr || undefined}
        />
        {needAddr && <small className="warn-text">Nhập địa chỉ công trình tách ra rồi bấm Tách.</small>}
      </label>
      <div className="row-wrap">
        <Button type="submit" loading={busy === 'split'} disabled={!photos.length || all}>
          Tách {photos.length ? `${photos.length} ảnh${vids.length ? `, ${vids.length} video` : ''}` : ''} ra hồ sơ mới
        </Button>
        {all && <small className="warn-text">Không tách hết ảnh: cả hồ sơ là công trình khác thì sửa địa chỉ.</small>}
      </div>
      <Lightbox ps={ps} at={at} setAt={setAt} />
    </form>
  )
}

/** Admin thêm ảnh / video vào hồ sơ (04/12/2026: có xoá thì có thêm; 10/12/2026: thêm cả video), vd CTV gửi bổ sung qua Zalo
 *  hay thêm lại ảnh xoá nhầm. Ảnh admin thêm không bị đánh dấu trùng (23/12/2026), AI đọc ảnh mới; hồ sơ chờ duyệt / đã duyệt tự tính lại tiền
 *  (trừ tiền sửa tay), đã chi giữ nguyên. */
function AddPhotos({ id, n, status, act, busy }) {
  const input = useRef(null)
  const send = (files) => {
    const imgs = files.filter((f) => !f.type.startsWith('video/'))
    const vids = files.filter((f) => f.type.startsWith('video/'))
    if (!files.length) return
    act('add', async () => {
      const says = [] // báo 1 lần: câu chính + lý do từng ảnh / video bị bỏ (gọi toast nhiều lần thì câu sau đè câu trước)
      let sent = 0
      for (const [list, call, what] of [
        [imgs, houseApi.adminAddPhotos, 'Ảnh'],
        [vids, houseApi.adminAddVideos, 'Video'],
      ]) {
        if (!list.length) continue
        try {
          const d = (await call(id, list))?.data ?? {}
          says.push(d.message, ...(d.messages || []))
          sent++
        } catch (e) {
          says.push(`${what} chưa thêm được: ${e.message}`)
        }
      }
      if (!sent) throw new Error(says.join(' '))
      return { data: { message: says } } // có phần đã lên máy chủ: tải lại trang để thấy
    })
  }
  const money = status === 'cho_duyet' || status === 'da_duyet' ? ' Tiền hồ sơ tự tính lại.' : status === 'da_chi' ? ' Hồ sơ đã thanh toán: giữ nguyên tiền.' : ''
  return (
    <div className="hp-add">
      <input
        ref={input}
        type="file"
        accept="image/*,video/*"
        multiple
        hidden
        onChange={(e) => {
          send([...e.target.files])
          e.target.value = ''
        }}
      />
      <Button variant="ghost" loading={busy === 'add'} onClick={() => input.current?.click()}>
        <Icon name="plus" size={15} /> Thêm ảnh / video
      </Button>
      <span className="muted">
        Hồ sơ có {n} ảnh. Ảnh admin thêm không bị kiểm trùng, CTV thấy trong lịch sử.{money}
      </span>
    </div>
  )
}

// Lý do hay gặp khi admin xoá ảnh (bấm để điền, sửa thêm được)
const REMOVE_WHY = ['Ảnh mờ, không rõ', 'Không phải công trình', 'Trùng ảnh khác', 'Chụp sai công trình', 'Lộ thông tin cá nhân']

/** Admin xoá 1 ảnh không đạt tiêu chuẩn (03/12/2026): bắt buộc lý do; hồ sơ chưa chi thì máy chủ tính lại tiền. */
function RemovePhoto({ id, pid, n, total, status, act, busy, onClose }) {
  const [why, setWhy] = useState('')
  const box = useRef(null)
  useEffect(() => box.current?.scrollIntoView({ block: 'nearest', behavior: 'smooth' }), [])
  // slide 29: "Xoá ảnh 2? Hồ sơ còn 5/6 ảnh, tiền hồ sơ có thể thay đổi. CTV sẽ thấy trong lịch sử."
  const money = status === 'da_chi' ? 'hồ sơ đã thanh toán nên giữ nguyên tiền' : 'tiền hồ sơ có thể thay đổi'
  return (
    <form
      ref={box}
      className="card stack hp-del-box"
      onSubmit={(e) => {
        e.preventDefault()
        act('del', () => houseApi.removePhoto(id, pid, why.trim())).then((j) => j && onClose())
      }}
    >
      <div className="hp-del-top">
        <span className="hp-del-img">
          <AuthImage path={`/photos/${pid}`} alt={`Ảnh ${n}`} />
        </span>
        <div>
          <b>Xoá ảnh {n}?</b>
          <p className="muted">
            Hồ sơ còn {total - 1}/{total} ảnh, {money}. CTV sẽ thấy trong lịch sử.
          </p>
        </div>
      </div>
      <div className="hp-del-why">
        {REMOVE_WHY.map((w) => (
          <button key={w} type="button" className={`chip${why === w ? ' chip-on' : ''}`} onClick={() => setWhy(w)}>
            {w}
          </button>
        ))}
      </div>
      <input className="input" value={why} onChange={(e) => setWhy(e.target.value)} placeholder="Lý do xoá (bắt buộc)" maxLength={300} aria-label="Lý do xoá ảnh" />
      <div className="hp-del-act">
        <Button variant="ghost" onClick={onClose}>
          Huỷ
        </Button>
        <Button type="submit" className="hp-del-go" loading={busy === 'del'} disabled={!why.trim()}>
          Xoá ảnh
        </Button>
      </div>
    </form>
  )
}

/** Menu "…" trên ảnh (slide 29): xoay, xoá nằm trong menu, không đứng cạnh dấu tick Đạt. */
function PhotoMenu({ n, onRotate, onRemove }) {
  const [open, setOpen] = useState(false)
  const box = useRef(null)
  useEffect(() => {
    if (!open) return undefined
    const off = (e) => !box.current?.contains(e.target) && setOpen(false)
    const esc = (e) => e.key === 'Escape' && setOpen(false)
    document.addEventListener('pointerdown', off)
    document.addEventListener('keydown', esc)
    return () => {
      document.removeEventListener('pointerdown', off)
      document.removeEventListener('keydown', esc)
    }
  }, [open])
  const pick = (f) => () => {
    setOpen(false)
    f()
  }
  return (
    <div className="hp-more-wrap" ref={box}>
      <button type="button" className="hp-more" aria-label={`Thao tác ảnh ${n}`} aria-expanded={open} onClick={() => setOpen(!open)}>
        <Icon name="more" size={18} className="icon-more" />
      </button>
      {open && (
        <div className="hp-menu" role="menu">
          {onRotate && (
            <button type="button" role="menuitem" onClick={pick(onRotate)}>
              Xoay ảnh
            </button>
          )}
          {onRemove && (
            <button type="button" role="menuitem" className="danger" onClick={pick(onRemove)}>
              Xoá ảnh…
            </button>
          )}
        </div>
      )}
    </div>
  )
}

function Mosaic({ ps, videos, masked, onRemove, onRotate }) {
  const [all, setAll] = useState(false)
  const [at, setAt] = useState(null) // ảnh đang xem lớn
  const [play, setPlay] = useState(null) // id video đang phát
  const items = [
    ...ps.slice(0, 1).map((p) => ({ key: `p${p.id}`, p, k: 0 })),
    ...videos.map((v, i) => ({ key: `v${v.id}`, v, i })),
    ...ps.slice(1).map((p, i) => ({ key: `p${p.id}`, p, k: i + 1 })),
  ]
  const shown = all ? items : items.slice(0, ROW * SHOW_ROWS)
  const rows = []
  for (let i = 0; i < shown.length; i += ROW) rows.push(shown.slice(i, i + ROW))
  const what = videos.length ? `${ps.length} ảnh và video` : `${ps.length} ảnh`
  return (
    <div className="hp-mosaic">
      {rows.map((row, r) => (
        <div key={r} className="hp-mrow">
          {row.map((it) => {
            const rt = 3 / 2 // slide (Mai) 18/12: mọi ảnh, video cùng tỉ lệ 3:2
            const bad = it.p?.problems?.length > 0
            return (
              <div key={it.key} className="hp-tile" style={{ flex: `${rt} 1 0`, aspectRatio: rt }}>
                {it.p ? (
                  <button type="button" onClick={() => setAt(it.k)} aria-label={`Xem ảnh ${it.k + 1}`}>
                    <AuthImage path={photoPath(it.p, masked ? 'masked=1' : '')} alt={`Ảnh ${it.k + 1}`} />
                  </button>
                ) : (
                  <video
                    src={it.v.src}
                    preload="metadata"
                    playsInline
                    controls={play === it.v.id}
                    autoPlay={play === it.v.id}
                    onClick={() => play !== it.v.id && setPlay(it.v.id)}
                  />
                )}
                {it.p && (onRotate || onRemove) && (
                  <PhotoMenu n={it.k + 1} onRotate={onRotate && (() => onRotate(it.p.id))} onRemove={onRemove && (() => onRemove(it.p.id))} />
                )}
                {it.p && it.k === 0 ? (
                  <span className={`hp-first ${bad ? 'bad' : ''}`}>
                    <i>{bad ? '✕' : '✓'}</i>Ảnh 1 · {bad ? 'Lỗi' : 'Đạt'}
                  </span>
                ) : it.p ? (
                  <span className={`hp-mark ${bad ? 'bad' : ''}`}>{bad ? '✕' : '✓'}</span>
                ) : (
                  play !== it.v.id && (
                    <span className="hp-vtag">
                      <svg width="10" height="10" viewBox="0 0 10 10" fill="#fff" aria-hidden="true">
                        <path d="M2 1l7 4-7 4z" />
                      </svg>
                      Video{videos.length > 1 ? ` ${it.i + 1}` : ''}
                    </span>
                  )
                )}
              </div>
            )
          })}
          {/* hàng cuối thiếu ô: chừa chỗ trống để ô không phình to */}
          {row.length < ROW && <div style={{ flex: `${(ROW - row.length) * (4 / 3)} 1 0` }} />}
        </div>
      ))}
      {items.length > ROW * SHOW_ROWS && (
        <button type="button" className="hp-all" onClick={() => setAll(!all)}>
          <svg width="14" height="14" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
            {[2, 8, 14].flatMap((y) => [2, 8, 14].map((x) => <circle key={`${x}${y}`} cx={x} cy={y} r="1.5" />))}
          </svg>
          {all ? 'Thu gọn' : `Hiển thị tất cả ${what}`}
        </button>
      )}
      <Lightbox ps={ps} at={at} setAt={setAt} masked={masked} />
    </div>
  )
}

/** Nhật ký công trình: 8 giai đoạn, đã qua (đặc), đang thi công (viền xanh), chưa tới (xám).
 *  Bước có bộ ảnh đã duyệt (cùng công trình) bấm được: hiện các bộ ảnh của bước đó bên dưới. */
function Milestones({ stages, current, journal }) {
  const [pick, setPick] = useState(null)
  const byStage = (s) => journal.filter((j) => j.stage === s)
  const sets = pick === null ? [] : byStage(stages[pick])
  const other = journal.filter((j) => !stages.includes(j.stage)) // hồ sơ chưa ghi giai đoạn
  return (
    <div className="hp-card">
      <div className="hp-ms-head">
        <h3 className="hp-h3">Xem ảnh nhật ký công trình</h3>
        <small className="muted">{journal.length > 1 ? `${journal.length} bộ ảnh của công trình` : ''}</small>
      </div>
      <div className="hp-ms" style={{ gridTemplateColumns: `repeat(${stages.length}, minmax(0, 1fr))` }}>
        {stages.map((s, i) => {
          const done = i < current
          const cur = i === current
          const n = byStage(s).length
          return (
            <button
              type="button"
              key={s}
              disabled={!n}
              aria-pressed={pick === i}
              onClick={() => setPick(pick === i ? null : i)}
              className={`hp-ms-item ${done ? 'done' : ''} ${cur ? 'cur' : ''} ${i > current ? 'todo' : ''} ${n ? 'has' : ''} ${pick === i ? 'on' : ''}`}
              title={(STAGE_DESC[s] || '') + (n ? ` · bấm xem ${n} bộ ảnh` : '')}
            >
              <div className="hp-ms-track">
                <span className="hp-ms-dot">{done ? '✓' : ''}</span>
                {i < stages.length - 1 && <span className="hp-ms-line" />}
              </div>
              <div className="hp-ms-title">{s}</div>
              {cur && <span className="hp-ms-now">Đang thi công</span>}
              {n > 0 && <span className="hp-ms-n">{n} bộ ảnh</span>}
            </button>
          )
        })}
      </div>
      {pick === null ? (
        <p className="muted hp-ms-hint">
          {journal.some((j) => stages.includes(j.stage)) ? 'Bấm vào 1 bước có ảnh để xem lại bộ ảnh đã duyệt của bước đó.' : 'Công trình chưa có bộ ảnh nào đã duyệt.'}
          {other.length > 0 && ` ${other.length} bộ ảnh chưa ghi giai đoạn.`}
        </p>
      ) : (
        <div className="hp-sets">
          {sets.map((j) => (
            <div key={j.house_id} className="hp-set">
              <div className="hp-set-head">
                <b>{stages[pick]}</b>
                <span className="muted">
                  {vnTime(j.at)}
                  {j.ctv ? ` · ${j.ctv}` : ''}
                </span>
                <span className="spacer" />
                {j.self ? <span className="hp-src">Hồ sơ đang xem</span> : <Link to={`/houses/${j.house_id}`}>{hsId(j.house_id)}</Link>}
              </div>
              {j.photos.length ? <PhotoGrid ps={j.photos.map((id) => ({ id }))} checks={false} info={false} /> : <p className="muted">Chưa có ảnh.</p>}
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

// Giá trị AI đọc trên ảnh khi khác giá trị đang lưu; use: bấm để điền vào ô.
function AIRead({ v, use }) {
  if (v == null || v === '') return null
  return (
    <small className="text-warn inline ai-read">
      <Icon name="alert" size={13} /> AI đọc trên ảnh: <b>{v}</b>
      {use && (
        <button type="button" className="link-btn" onClick={() => use(String(v))}>
          Dùng giá trị này
        </button>
      )}
    </small>
  )
}

/** CTV chưa có tài khoản ngân hàng (slide 22): báo trước khi duyệt, nút nhắc CTV bổ sung STK trong app. */
function NoBank({ h, act, busy }) {
  return (
    <div className="note tone-bad hp-nobank">
      <b className="inline">
        <Icon name="alert" size={15} /> CTV chưa có tài khoản ngân hàng
      </b>
      <span>Gửi nhắc để CTV bổ sung STK trong app.</span>
      <div className="inline">
        <Button className="btn-sm" onClick={() => act('remind', () => ctvApi.remindBank(h.ctv_id))} loading={busy === 'remind'}>
          Nhắc CTV bổ sung STK
        </Button>
        <small className="muted">Đã nhắc: {h.ctv_bank_reminded_at ? vnTime(h.ctv_bank_reminded_at) : 'chưa'}</small>
      </div>
    </div>
  )
}

function Review({ id, h, d, act, busy, left, next, order, fromQueue, reasons, mediaSig, unsaved, loose }) {
  const [mode, setMode] = useState('') // '' | tra_lai | tu_choi
  const [reason, setReason] = useState('')
  // Duyệt xong sang hồ sơ chờ duyệt kế tiếp theo đúng thứ tự đang duyệt ở hàng chờ (next_id), hết thì về hàng chờ
  const to = (nid) => queueTo(nid, order, fromQueue)
  const scope = SCOPES.find(([k]) => k === effScope(h))?.[1]
  const warns = houseTags(h).length
  // media_sig: bộ ảnh / video đang xem; CTV (còn 1 giờ sửa) vừa thêm / xoá ảnh thì máy chủ báo tải lại, không duyệt bộ chưa xem
  const send = (action) =>
    act(action, () => houseApi.review(id, { action, reason: action === 'duyet' ? '' : reason, order, media_sig: mediaSig }), {
      go: (data) => (data.next_id ? to(data.next_id) : '/queue'),
    })
  return (
    <div className="hp-review hp-bar">
      <div className="hp-bar-sum">
        <b>{hsId(h.id)}</b>
        <span>
          Ảnh đạt {d.valid}/{(d.photos || []).length}
        </span>
        <span>{money(h.amount)}</span>
        {scope && <span>{scope}</span>}
        {warns > 0 && (
          <span className="text-wait inline">
            <Icon name="alert" size={13} /> {warns} cảnh báo
          </span>
        )}
        {!h.ctv_bank && h.source !== 'inbox' && <span className="text-bad">Thiếu STK</span>}
        {unsaved && <span className="text-bad">Lưu hoặc huỷ thông tin vừa sửa trước khi duyệt</span>}
      </div>
      <div className="hp-review-row">
        <Button variant="secondary" onClick={() => setMode(mode === 'tra_lai' ? '' : 'tra_lai')}>
          Trả lại CTV sửa
        </Button>
        <Button variant="secondary" className="btn-danger" onClick={() => setMode(mode === 'tu_choi' ? '' : 'tu_choi')}>
          Từ chối
        </Button>
        <span className="spacer" />
        <Link
          className="hp-bar-next"
          to={next ? to(next) : '/queue'}
          title={left > 0 ? `Còn ${left} hồ sơ chờ duyệt khác` : 'Hồ sơ chờ duyệt cuối cùng'}
          aria-disabled={unsaved || undefined}
          tabIndex={unsaved ? -1 : undefined}
          style={unsaved ? { opacity: 0.4, pointerEvents: 'none' } : undefined}
        >
          {next ? 'Hồ sơ kế tiếp →' : 'Về hàng chờ →'}
        </Link>
        <Button onClick={() => send('duyet')} loading={busy === 'duyet'} disabled={!!busy || unsaved || loose}>
          Duyệt hồ sơ
        </Button>
      </div>
      {mode && (
        <div className="hp-reason">
          <div className="chips">
            {(reasons[mode] || REASONS[mode] || []).map((r) => (
              <button key={r} type="button" className="chip" onClick={() => setReason(reason ? `${reason}; ${r}` : r)}>
                {r}
              </button>
            ))}
          </div>
          <textarea className="input" rows={3} placeholder="Lý do (CTV sẽ thấy trên app)" value={reason} onChange={(e) => setReason(e.target.value)} />
          <Button variant={mode === 'tu_choi' ? 'secondary' : 'primary'} className={mode === 'tu_choi' ? 'btn-danger' : ''} onClick={() => send(mode)} loading={busy === mode} disabled={!reason.trim() || !!busy}>
            {mode === 'tra_lai' ? 'Gửi trả lại' : 'Xác nhận từ chối'}
          </Button>
        </div>
      )}
    </div>
  )
}

/** Thông tin công trình: khung ô kiểu Airbnb; admin sửa được (ghi lịch sử), vai trò khác chỉ xem. */
function InfoForm({ id, h, act, busy, stages, aiTag, editable, onDirty }) {
  const init = {
    address: h.address || '',
    floors: h.floors ?? '',
    kind: h.kind || '',
    stage: h.stage || '',
    contractor_name: h.contractor_name || '',
    contractor_phone: h.contractor_phone || '',
  }
  const [f, setF] = useState(init)
  // hồ sơ đổi trên máy chủ (vừa lưu xong, tải lại): form theo giá trị mới
  const sig = JSON.stringify(init)
  const [seen, setSeen] = useState(sig)
  if (seen !== sig) {
    setSeen(sig)
    setF(init)
  }
  // đang Ẩn thông tin: tên, SĐT nhà thầu trên màn hình là chữ đã che, không cho sửa
  const hidden = editable && privacyOn()
  // "Xem chi tiết": số tầng, giai đoạn (mở sẵn khi AI đọc khác giá trị đang lưu ở 2 ô này)
  const [more, setMore] = useState(() => h.ai_diff?.floors != null || h.ai_diff?.stage != null)
  const changed = Object.keys(init).filter((k) => String(f[k]) !== String(init[k]))
  const dirty = changed.length > 0
  useEffect(() => {
    onDirty?.(dirty)
    return () => onDirty?.(false)
  }, [dirty, onDirty])
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value })
  const ai = (k) => aiTag.includes(k) && <em className="hp-aitag">AI đọc</em>
  // AI đọc khác giá trị đang lưu; ẩn khi ô đã được sửa thành đúng giá trị AI
  const diff = (k) => {
    const v = h.ai_diff?.[k]
    if (v == null || String(f[k]) === String(v)) return null
    return <AIRead v={v} use={editable && !(hidden && k.startsWith('contractor')) ? (x) => setF((o) => ({ ...o, [k]: x })) : null} />
  }
  return (
    <form
      className="hp-info"
      onSubmit={(e) => {
        e.preventDefault()
        const fl = String(f.floors).trim()
        const v = { ...f, floors: fl === '' ? null : Number(fl) }
        act('info', () => houseApi.updateInfo(id, Object.fromEntries(changed.map((k) => [k, v[k]]))))
      }}
    >
      <h3 className="hp-h3 hp-h3-lg">Thông tin công trình</h3>
      <div className="hp-fs">
        <label className="hp-cell hp-cell-hero">
          <span className="cap">Tên nhà thầu {ai('contractor_name')}</span>
          <textarea rows={2} value={f.contractor_name} onChange={set('contractor_name')} readOnly={!editable || hidden} placeholder="—" />
          {diff('contractor_name')}
        </label>
        <label className="hp-cell">
          <span className="cap">Địa chỉ công trình {ai('address')}</span>
          <textarea rows={2} value={f.address} onChange={set('address')} readOnly={!editable} placeholder="—" />
        </label>
        <div className="hp-cell-row">
          <label className="hp-cell">
            <span className="cap">SĐT nhà thầu {ai('contractor_phone')}</span>
            {/* thẩm định viên: máy chủ gửi SĐT đã che, không sửa được */}
            <input value={f.contractor_phone} onChange={set('contractor_phone')} readOnly={!editable || hidden || isMasked(init.contractor_phone)} inputMode="tel" placeholder="—" />
            {diff('contractor_phone')}
          </label>
          <button type="button" className="hp-more" aria-expanded={more} onClick={() => setMore(!more)}>
            <span>{more ? 'Thu gọn' : 'Xem chi tiết'}</span>
            <svg width="12" height="12" viewBox="0 0 32 32" fill="none" stroke="currentColor" strokeWidth="4" aria-hidden="true">
              <path d={more ? 'M4 20l12-12 12 12' : 'M12 4l12 12-12 12'} />
            </svg>
          </button>
        </div>
        {more && (
          <div className="hp-cell-row">
            <label className="hp-cell">
              <span className="cap">Số tầng {ai('floors')}</span>
              <input value={f.floors} onChange={set('floors')} readOnly={!editable} inputMode="numeric" placeholder="—" />
              {diff('floors')}
            </label>
            <label className="hp-cell">
              <span className="cap">Giai đoạn thi công {ai('stage')}</span>
              {editable ? (
                <Select
                  variant="cell"
                  ariaLabel="Giai đoạn thi công"
                  value={f.stage || ''}
                  onChange={(v) => setF({ ...f, stage: v })}
                  options={[{ value: '', label: 'Chưa chọn' }, ...[...new Set([...stages, f.stage])].filter(Boolean).map((s) => ({ value: s, label: s }))]}
                />
              ) : (
                <input value={f.stage || '—'} readOnly />
              )}
              {diff('stage')}
            </label>
          </div>
        )}
        {more && (
          <div className="hp-cell-row">
            <label className="hp-cell">
              <span className="cap">Loại công trình</span>
              {editable ? (
                <Select variant="cell" ariaLabel="Loại công trình" value={f.kind} onChange={(v) => setF({ ...f, kind: v })} options={[{ value: '', label: 'Chưa chọn' }, ...KINDS.map((k) => ({ value: k.value, label: k.label }))]} />
              ) : (
                <input value={KIND_LABEL[f.kind] || '—'} readOnly />
              )}
            </label>
          </div>
        )}
      </div>
      {hidden && <p className="muted">Đang bật Ẩn thông tin nên khoá sửa tên, SĐT nhà thầu. Tắt nút gạt ở thanh trên để sửa.</p>}
      <div className="hp-info-foot">
        {h.lat != null && (
          <>
            <a href={gmapUrl(h.lat, h.lng)} target="_blank" rel="noreferrer" className="hp-gmap">
              <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" aria-hidden="true">
                <path d="M8 15s5-4.6 5-8.5A5 5 0 0 0 3 6.5C3 10.4 8 15 8 15z" />
                <circle cx="8" cy="6.5" r="1.8" />
              </svg>
              Xem trên Google Maps
            </a>
            <button type="button" className="hp-copy" title="Chép link Google Maps" onClick={() => copyGmap(h.lat, h.lng)}>
              <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.6" aria-hidden="true">
                <rect x="5" y="5" width="9" height="9" rx="1.5" />
                <path d="M11 2.5H3.5a1 1 0 0 0-1 1V11" />
              </svg>
            </button>
          </>
        )}
        <span className="spacer" />
        {editable && (dirty || busy === 'info') && (
          <>
            <button type="button" className="link-btn" onClick={() => setF(init)}>
              Huỷ
            </button>
            <Button type="submit" variant="secondary" loading={busy === 'info'}>
              Lưu thông tin
            </Button>
          </>
        )}
      </div>
      {h.lat != null && (
        <div className="hp-map">
          <iframe
            title="Bản đồ công trình"
            loading="lazy"
            referrerPolicy="no-referrer-when-downgrade"
            src={`https://maps.google.com/maps?q=${h.lat},${h.lng}&z=16&output=embed`}
          />
        </div>
      )}
    </form>
  )
}

function AmountForm({ id, act, busy, amount }) {
  const [v, setV] = useState(String(amount ?? ''))
  const [reason, setReason] = useState('')
  return (
    <form
      className="hp-card stack"
      onSubmit={(e) => {
        e.preventDefault()
        act('amount', () => houseApi.setAmount(id, { amount: parseMoney(v), reason }))
      }}
    >
      <h3 className="hp-h3">Sửa số tiền hồ sơ</h3>
      <p className="muted">Hồ sơ chờ duyệt hoặc đã duyệt, chưa thanh toán. Bắt buộc ghi lý do.</p>
      <div className="grid-2 tight">
        <input className="input" inputMode="numeric" value={v} onChange={(e) => setV(e.target.value)} aria-label="Số tiền" />
        <input className="input" placeholder="Lý do" value={reason} onChange={(e) => setReason(e.target.value)} />
      </div>
      <Button type="submit" variant="secondary" loading={busy === 'amount'} disabled={!reason.trim() || Number.isNaN(parseMoney(v))}>
        Lưu số tiền
      </Button>
    </form>
  )
}

/** Slide (Mai) "Cần có nút quay lại": về trang vừa mở (giữ bộ lọc, vị trí); mở thẳng bằng link thì về danh sách. */
function HouseBack({ admin, fromQueue }) {
  const list = admin ? '/queue' : '/houses'
  const navigate = useNavigate()
  const { key } = useLocation()
  // mở từ hàng chờ (slide 28): về thẳng hàng chờ, không lùi qua các hồ sơ đã duyệt lần lượt
  if (fromQueue)
    return (
      <button type="button" className="btn btn-secondary hp-back" onClick={() => navigate('/queue')}>
        <Icon name="left" size={16} /> Quay lại hàng chờ
      </button>
    )
  return (
    <button type="button" className="btn btn-secondary hp-back" onClick={() => (key !== 'default' ? navigate(-1) : navigate(list))}>
      <Icon name="left" size={16} /> Quay lại
    </button>
  )
}
