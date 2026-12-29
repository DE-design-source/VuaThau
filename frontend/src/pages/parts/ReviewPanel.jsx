// Cột phải trang hồ sơ theo thiết kế "Bản duyệt hồ sơ" (Claude Design 26/12/2026):
//   thẻ duyệt dính khi cuộn: mã + ảnh đạt + giai đoạn + Hồ sơ kế tiếp; loại chụp (2 thẻ chọn); tiền hồ sơ (Sửa tại chỗ) + chủ tài khoản;
//   khung cảnh báo (nghi trùng, thiếu STK, thắc mắc tiền); nút Duyệt hồ sơ · tiền; 5 tab: Thông tin CTV | So sánh | Trả lại sửa | Tách hồ sơ | Từ chối.
//   Đã xử lý: dòng báo + Hoàn tác, thẻ CTV bên dưới. Lịch sử chỉnh sửa ở chân thẻ.
// Góp ý trên thiết kế (Mai, 28/12/2026): so sánh hiện ảnh cả 2 công trình + link hồ sơ trùng + mô tả AI; lý do trả lại / từ chối
// thêm, sửa, xoá ngay tại đây (lưu vào cấu hình chung); bỏ video.
import { useState } from 'react'
import { Link } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import { reloadCfg } from '@/hooks/useCfg'
import houseApi from '@/api/houseApi'
import ctvApi from '@/api/ctvApi'
import configApi from '@/api/configApi'
import { AuthImage, Lightbox, StatusBadge, hsId, photoPath } from '@/components/ui'
import { AI_LABEL, REASONS, bankParts, effScope, money, parseMoney, vnDate, vnTime } from '@/utils/format'
import { dupTag } from '@/utils/warn'
import { isLoose, looseText } from '@/utils/loose'
import { toast } from '@/services/toast'

const SCOPES = [
  ['ngoai', 'Chỉ chụp ngoài'],
  ['trong_ngoai', 'Chụp trong + ngoài'],
]

// Hồ sơ kế tiếp sau khi duyệt / trả lại / từ chối (máy chủ chỉ tính queue_next cho hồ sơ còn chờ duyệt)
const nextAfter = new Map()

const queueTo = (nid, order, fromQueue) => {
  const q = [fromQueue && 'tu=hang-cho', order === 'asc' && 'order=asc'].filter(Boolean).join('&')
  return `/houses/${nid}${q ? `?${q}` : ''}`
}

const norm = (s) => String(s || '').toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/[^a-z0-9]/g, '')
const dayDiff = (a, b) => Math.round(Math.abs(new Date(a) - new Date(b)) / 864e5)
const upFirst = (s) => s.charAt(0).toUpperCase() + s.slice(1)

/** Cảnh báo trùng của hồ sơ: { tag, hs (số), dist (m), khac (AI so ảnh thấy khác), lock (trùng chắc: so sánh trước khi duyệt) } */
function dupInfo(h) {
  if (!h.dup || isLoose(h) || (h.status === 'tu_choi' && h.dup === h.note)) return null
  const tag = dupTag(h.dup)
  const m = /HS-(\d+)/.exec(h.dup)
  if (!tag || !m) return null
  const dist = /cách khoảng (\d+)m/.exec(h.dup)
  return { tag, hs: Number(m[1]), dist: dist ? Number(dist[1]) : null, khac: /khác công trình/.test(tag.text), lock: tag.tone === 'bad' }
}

export default function ReviewPanel({ id, h, d, act, busy, role, order, fromQueue, cfg, unsaved, startTab, logs }) {
  const admin = role === 'admin' || role === 'kiemduyet'
  const td = role === 'thamdinh'
  const canMoney = ['admin', 'ketoan', 'kiemduyet'].includes(role)
  const pending = h.status === 'cho_duyet'
  const reviewing = admin && pending
  const ps = d.photos || []
  const loose = isLoose(h)
  const dup = dupInfo(h)
  // kết luận so sánh đã lưu (máy chủ bỏ cảnh báo trùng, giữ cảnh báo cũ trong lịch sử để So sánh lại)
  const said = d.dup_said
  const saidHs = said && /HS-(\d+)/.exec(said.dup)?.[1]
  const dupOpen = !!dup && pending
  const [tab, setTab] = useState(startTab || (dupOpen ? 'dup' : 'ctv'))
  const [showLogs, setShowLogs] = useState(false)
  const [made, setMade] = useState(null) // { id, n } hồ sơ vừa tách
  const [prefill, setPrefill] = useState('') // Trùng, từ chối ở tab So sánh: mã hồ sơ trùng điền sẵn ở tab Từ chối
  const ctv = usePage(() => (canMoney && h.ctv_id ? ctvApi.get(h.ctv_id) : Promise.resolve({ data: null })), [h.ctv_id, canMoney, h.status])
  const claims = usePage(() => (canMoney ? ctvApi.houseComplaints(id) : Promise.resolve({ data: null })), [id, canMoney])
  const claimRows = claims.data?.rows || []

  const amount = h.status === 'nhap' || h.status === 'tra_lai' ? d.pay : h.amount
  const rejected = h.status === 'tu_choi'
  const bank = bankParts(h.ctv_bank)
  const noStk = !h.ctv_bank && h.source !== 'inbox'
  const next = pending ? d.queue_next : nextAfter.get(String(id))
  const to = (nid) => queueTo(nid, order, fromQueue)
  const diffKeys = Object.keys(h.ai_diff || {})
  const warn = diffKeys.length ? `${upFirst(diffKeys.map((k) => AI_LABEL[k] || k).join(' và '))} chưa khớp biển báo` : ''
  const lock = !!dup && dup.lock && pending
  const decide = (v) => act('dupsaid', () => houseApi.dupSaid(id, v))

  const review = (action, reason = '') =>
    act(action, async () => {
      const r = await houseApi.review(id, { action, reason, order, media_sig: d.media_sig })
      if (r?.data) nextAfter.set(String(id), r.data.next_id || null)
      return r
    })

  const tabs = reviewing
    ? [
        ['ctv', 'Thông tin CTV'],
        dupOpen && ['dup', dup.khac ? 'So sánh' : 'So sánh trùng'],
        ['back', 'Trả lại sửa'],
        ps.length > 1 && ['split', 'Tách hồ sơ'],
        ['no', 'Từ chối'],
      ].filter(Boolean)
    : []
  const cur = tabs.some(([k]) => k === tab) ? tab : 'ctv'

  return (
    <div className="hd-aside-in">
      <div className={`hd-card ${reviewing ? "hd-review" : ""}`}>
        <div className="hd-top">
          <div className="hd-top-meta">
            <b>{hsId(h.id)}</b>
            <span>
              Ảnh đạt {d.valid}/{ps.length}
            </span>
            {h.stage && <span>{h.stage}</span>}
            {!admin && <StatusBadge status={h.status} />}
          </div>
          {admin && (pending || next !== undefined) && (
            <Link
              className="hd-next"
              to={next ? to(next) : '/queue'}
              aria-disabled={unsaved || undefined}
              tabIndex={unsaved ? -1 : undefined}
              style={unsaved ? { opacity: 0.4, pointerEvents: 'none' } : undefined}
            >
              {next ? 'Hồ sơ kế tiếp' : 'Về hàng chờ'}
              <svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
                <path d="M4 12h16M13 5l7 7-7 7" />
              </svg>
            </Link>
          )}
        </div>

        {!td && <Scope id={id} h={h} payScope={d.pay_scope} editable={admin && ['cho_duyet', 'da_duyet'].includes(h.status)} act={act} busy={busy} />}

        {!td && (
          <Money
            key={h.amount}
            id={id}
            h={h}
            amount={amount}
            rejected={rejected}
            bank={bank}
            noStk={noStk}
            editable={admin && ['cho_duyet', 'da_duyet'].includes(h.status)}
            canPrice={canMoney}
            act={act}
            busy={busy}
          />
        )}

        {reviewing && (
          <div className="hd-flow">
            {made && (
              <div role="status" className="hd-said ok">
                <span>Đã tách {made.n} ảnh thành hồ sơ mới</span>
                <Link to={`/houses/${made.id}`}>Mở {hsId(made.id)}</Link>
              </div>
            )}
            {((dupOpen && !dup.lock) || noStk || claimRows.length > 0 || loose) && (
              <div role="alert" className="hd-warn">
                {dupOpen && !dup.lock && (
                  <WarnRow
                    title={dup.khac ? `Nghi khác công trình, gần ${hsId(dup.hs)}` : `Gần ${hsId(dup.hs)}${dup.dist != null ? `, cách khoảng ${dup.dist}m` : ''}`}
                    sub={dup.khac ? 'Vị trí gần nhau nhưng ảnh không giống' : 'Có thể trùng công trình'}
                    btn="Xem so sánh"
                    onClick={() => setTab('dup')}
                  />
                )}
                {noStk && (
                  <WarnRow
                    title="CTV chưa có tài khoản ngân hàng"
                    sub={h.ctv_bank_reminded_at ? `Đã nhắc trên app lúc ${vnTime(h.ctv_bank_reminded_at)}` : 'Chưa nhắc lần nào. Vẫn duyệt được, tiền chờ đến khi có STK'}
                    btn={h.ctv_bank_reminded_at ? 'Nhắc lại' : 'Nhắc bổ sung STK'}
                    busy={busy === 'remind'}
                    onClick={() => act('remind', () => ctvApi.remindBank(h.ctv_id))}
                  />
                )}
                {claimRows.map((c) => (
                  <WarnRow key={c.id} title="CTV đang thắc mắc tiền" sub={c.note} btn="Xem trang CTV" to={`/ctvs/${h.ctv_id}`} />
                ))}
                {loose && <WarnRow title="Chờ phân loại" sub={looseText(h)} />}
              </div>
            )}
            {lock && (
              <div role="alert" className="hd-lock">
                AI nghi trùng {hsId(dup.hs)}
                {dup.dist != null ? `, cách ${dup.dist}m` : ''}
              </div>
            )}
            {said && saidHs && (
              <div role="status" className="hd-said ok">
                <span>{said.said === 'khac' ? `Đã xác nhận khác công trình ${hsId(saidHs)}` : `Cùng nhà, đợt mới của ${hsId(saidHs)}`}</span>
                <button type="button" disabled={busy === 'dupsaid'} onClick={() => (setTab('dup'), decide(''))}>
                  So sánh lại
                </button>
              </div>
            )}
            {warn && <span className="hd-warn-text">{warn}</span>}
            {unsaved && <span className="hd-warn-text">Lưu hoặc huỷ thông tin vừa sửa trước khi duyệt</span>}
            <button
              type="button"
              className="hd-approve"
              onClick={() => review('duyet')}
              disabled={!!busy || unsaved || loose || lock}
              aria-busy={busy === 'duyet' || undefined}
            >
              {lock ? 'So sánh trùng trước khi duyệt' : busy === 'duyet' ? 'Đang duyệt…' : `Duyệt hồ sơ · ${money(amount)}`}
            </button>

            <div className="hd-tabs">
              <div className="hd-tabbar" role="tablist">
                {tabs.map(([k, t]) => (
                  <button
                    key={k}
                    type="button"
                    role="tab"
                    aria-selected={cur === k}
                    className={`${cur === k ? 'on' : ''} ${k === 'no' ? 'danger' : ''}`}
                    onClick={() => setTab(k)}
                  >
                    {t}
                  </button>
                ))}
              </div>
              {cur === 'ctv' && <CtvInfo h={h} ctv={ctv.data} claims={claimRows.length} />}
              {cur === 'dup' && dupOpen && (
                <Compare
                  h={h}
                  ps={ps}
                  dup={dup}
                  busy={busy === 'dupsaid'}
                  onKhac={() => (setTab('ctv'), decide('khac'))}
                  onDot={() => (setTab('ctv'), decide('dot'))}
                  onTrung={() => (setPrefill(hsId(dup.hs)), setTab('no'))}
                />
              )}
              {(cur === 'back' || cur === 'no') && (
                <Reasons
                  key={cur + (cur === 'no' ? prefill : '')}
                  mode={cur === 'back' ? 'tra_lai' : 'tu_choi'}
                  dupId={cur === 'no' ? prefill : ''}
                  h={h}
                  ps={ps}
                  cfg={cfg}
                  admin={admin}
                  busy={busy}
                  onSend={review}
                />
              )}
              {cur === 'split' && <SplitTab id={id} h={h} ps={ps} cfg={cfg} act={act} busy={busy} onMade={setMade} />}
            </div>
          </div>
        )}

        {admin && ['da_duyet', 'tra_lai', 'tu_choi'].includes(h.status) && (
          <div role="status" className={`hd-done ${h.status === 'da_duyet' ? 'ok' : 'wait'}`}>
            <span>
              {
                {
                  da_duyet: loose ? 'Đã duyệt hồ sơ' : `Đã duyệt, chuyển ${money(h.amount)} sang thanh toán`,
                  tra_lai: 'Đã trả lại CTV sửa',
                  tu_choi: 'Đã từ chối hồ sơ',
                }[h.status]
              }
            </span>
            <button
              type="button"
              disabled={busy === 'undo'}
              onClick={() => window.confirm(`Đưa hồ sơ ${hsId(h.id)} về Chờ duyệt?`) && act('undo', () => houseApi.undo(id))}
            >
              Hoàn tác
            </button>
          </div>
        )}

        {canMoney && h.status === 'da_duyet' && !loose && (
          <Link className="hd-btn hd-btn-primary" to={`/payouts/${h.ctv_id}`}>
            Thanh toán cho CTV này
          </Link>
        )}

        {logs.length > 0 && (
          <div className="hd-logs">
            <a href="#lich-su" onClick={(e) => (e.preventDefault(), setShowLogs(!showLogs))}>
              Lịch sử chỉnh sửa ({logs.length})
            </a>
            {showLogs && (
              <ul className="log">
                {[...logs].reverse().map((l) => (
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

      {!reviewing && canMoney && h.ctv_id && (
        <section className="hd-card hd-ctv-card" aria-label="Cộng tác viên">
          <CtvInfo h={h} ctv={ctv.data} claims={claimRows.length} />
        </section>
      )}
    </div>
  )
}

function WarnRow({ title, sub, btn, onClick, to, busy }) {
  return (
    <div className="hd-warn-row">
      <svg aria-hidden="true" width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="#a85b00" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round">
        <path d="M12 4 2.8 19.5h18.4z" />
        <path d="M12 10v4.5M12 17.2h.01" />
      </svg>
      <div>
        <b>{title}</b>
        {sub && <span>{sub}</span>}
      </div>
      {btn &&
        (to ? (
          <Link className="hd-warn-btn" to={to}>
            {btn}
          </Link>
        ) : (
          <button type="button" className="hd-warn-btn" onClick={onClick} disabled={busy}>
            {btn}
          </button>
        ))}
    </div>
  )
}

/** Loại chụp: 2 thẻ chọn kèm tiền, thẻ AI gợi ý có nhãn. */
function Scope({ id, h, payScope = {}, editable, act, busy }) {
  const cur = effScope(h)
  if (!cur && !editable) return null
  return (
    <div role="radiogroup" aria-label="Loại chụp" className="hd-scope">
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
          <i aria-hidden="true" />
          <span>
            <b>
              {label}
              {h.scope_ai === k && <em>AI gợi ý</em>}
            </b>
            {payScope[k] != null && <small>{money(payScope[k])}</small>}
          </span>
        </button>
      ))}
    </div>
  )
}

/** Tiền hồ sơ + Sửa tại chỗ (bắt buộc lý do), bên phải: chủ tài khoản nhận tiền. */
function Money({ id, h, amount, rejected, bank, noStk, editable, act, busy }) {
  const [edit, setEdit] = useState(false)
  const [v, setV] = useState(String(h.amount ?? ''))
  const [why, setWhy] = useState('')
  const num = parseMoney(v)
  const ok = !Number.isNaN(num) && num > 0 && num !== h.amount && why.trim()
  return (
    <div className="hd-money">
      <div className="hd-money-row">
        <div>
          <div className="hd-money-num">
            <strong>{money(rejected ? 0 : amount)}</strong>
            {editable && (
              <button type="button" aria-expanded={edit} onClick={() => (setEdit(!edit), setV(String(h.amount ?? '')), setWhy(''))}>
                {edit ? 'Huỷ' : 'Sửa'}
              </button>
            )}
          </div>
          <span className="hd-money-note">
            {rejected ? (
              <>
                {amount > 0 && <s>{money(amount)}</s>} Hồ sơ từ chối không được tính tiền
              </>
            ) : (
              'Tiền hồ sơ, trả cho CTV'
            )}
          </span>
        </div>
        <div className="hd-payee">
          <b>{(bank.owner || h.ctv_name || '').toUpperCase()}</b>
          {bank.name && (
            <span>
              {bank.name}
              {bank.no ? ` · ${bank.no}` : ''}
            </span>
          )}
          {noStk && <span>Chưa có tài khoản ngân hàng</span>}
          {h.ctv_phone && <span>SĐT {h.ctv_phone}</span>}
        </div>
      </div>
      {edit && (
        <form
          className="hd-money-edit"
          onSubmit={(e) => {
            e.preventDefault()
            if (ok) act('amount', () => houseApi.setAmount(id, { amount: num, reason: why.trim() }))
          }}
        >
          <input aria-label="Số tiền mới" inputMode="numeric" value={v} onChange={(e) => setV(e.target.value)} />
          <input aria-label="Lý do sửa tiền" placeholder="Lý do sửa (bắt buộc)" value={why} onChange={(e) => setWhy(e.target.value)} maxLength={300} />
          <button type="submit" disabled={!ok || busy === 'amount'}>
            Lưu
          </button>
        </form>
      )}
    </div>
  )
}

/** Tab Thông tin CTV: tên, khu vực, ngày tham gia; tỉ lệ nhận; tiền đã nhận / chờ thanh toán / đang chờ duyệt; hồ sơ khác đang chờ. */
function CtvInfo({ h, ctv, claims }) {
  const u = ctv?.user
  const c = ctv?.counts || {}
  const m = ctv?.money || {}
  const ok = (c.da_duyet || 0) + (c.da_chi || 0)
  const no = c.tu_choi || 0
  const wait = c.cho_duyet || 0
  const draft = (c.nhap || 0) + (c.tra_lai || 0)
  const total = ctv?.found ?? ok + no + wait + draft
  const others = (ctv?.rows || []).filter((r) => r.status === 'cho_duyet' && r.id !== h.id)
  const otherN = Math.max(0, wait - (h.status === 'cho_duyet' ? 1 : 0))
  const name = h.ctv_name || u?.name || '?'
  const seg = [
    [ok, '#0b3d91', 'đã duyệt'],
    [no, '#b42a0e', 'từ chối'],
    [wait, '#a3c0ec', 'chờ duyệt'],
    [draft, '#e1e5ec', 'đang soạn'],
  ]
  return (
    <section aria-label="Thông tin CTV" className="hd-ctv">
      <div className="hd-ctv-head">
        <span aria-hidden="true" className="hd-ava">
          {name.trim().split(/\s+/).pop()?.[0]?.toUpperCase() || '?'}
        </span>
        <div>
          <h2>{name}</h2>
          <span>
            {['CTV' + (h.province_name ? ` ${h.province_name}` : ''), u?.created_at && `tham gia ${vnDate(u.created_at)}`].filter(Boolean).join(' · ')}
          </span>
        </div>
        <Link to={`/ctvs/${h.ctv_id}`}>Xem trang CTV</Link>
      </div>
      {ctv && (
        <>
          <div className="hd-ctv-rate">
            <div>
              <b>
                Nhận {ok} trên {ok + no} hồ sơ đã xét
              </b>
              <span>Tổng {total} hồ sơ</span>
            </div>
            <div role="img" aria-label={`${total} hồ sơ: ${seg.map(([n, , t]) => `${n} ${t}`).join(', ')}`} className="hd-bar">
              {seg.map(([n, col, t]) => n > 0 && <span key={t} style={{ flex: `${n} 1 0`, background: col }} />)}
            </div>
            <div className="hd-legend">
              {seg.map(([n, col, t]) => (
                <span key={t}>
                  <i style={{ background: col }} />
                  {n} {t}
                </span>
              ))}
            </div>
          </div>
          <div className="hd-ctv-stats">
            <div>
              <span>Đã nhận</span>
              <strong>{money(m.paid || 0)}</strong>
              <span>
                {c.da_chi || 0} hồ sơ, {(ctv.pays || []).length} lần trả
              </span>
            </div>
            <div>
              <span>Chờ thanh toán</span>
              <strong>{money(m.owed || 0)}</strong>
              <span>{m.approved ? `${m.approved} hồ sơ đã duyệt` : 'Chưa có hồ sơ'}</span>
            </div>
            <div>
              <span>Đang chờ duyệt</span>
              <strong>{money(m.reviewing || 0)}</strong>
              <span>
                {wait} hồ sơ{h.status === 'cho_duyet' ? ', gồm hồ sơ này' : ''}
              </span>
            </div>
          </div>
          {otherN > 0 && (
            <div className="hd-ctv-more">
              <span>Hồ sơ khác đang chờ duyệt</span>
              <div>
                {others.slice(0, 4).map((r) => (
                  <Link key={r.id} to={`/houses/${r.id}?tu=hang-cho`}>
                    {r.cover_id ? <AuthImage path={photoPath({ id: r.cover_id })} alt={`Ảnh ${hsId(r.id)}`} /> : <i />}
                    <span>{hsId(r.id)}</span>
                  </Link>
                ))}
                <Link className="hd-ctv-all" to={`/queue?ctv=${h.ctv_id}`}>
                  Xem cả {otherN}
                </Link>
              </div>
            </div>
          )}
          <div className="hd-ctv-foot">
            {h.ctv_bank ? 'Đã có tài khoản nhận tiền' : 'Chưa có tài khoản nhận tiền'} · {claims ? `${claims} thắc mắc chưa xử lý` : 'Không có thắc mắc'}
          </div>
        </>
      )}
    </section>
  )
}

/** Tab So sánh: ảnh 2 hồ sơ cạnh nhau (chọn ảnh), mô tả AI, bảng nhà thầu / địa chỉ / ngày chụp, 3 nút kết luận. */
function Compare({ h, ps, dup, busy, onKhac, onDot, onTrung }) {
  const o = usePage(() => houseApi.get(dup.hs), [dup.hs])
  const oh = o.data?.house
  const ops = o.data?.photos || []
  const [i, setI] = useState(0)
  const [more, setMore] = useState(false)
  const [box, setBox] = useState(null) // { ps, at } xem lớn
  const n = Math.min(6, Math.max(ps.length, ops.length))
  const pa = ps[Math.min(i, ps.length - 1)]
  const pb = ops[Math.min(i, ops.length - 1)]
  const same = (a, b) => (a && b ? (norm(a) === norm(b) ? 'Giống' : 'Khác') : '')
  const da = h.submitted_at || h.created_at
  const db = oh && (oh.submitted_at || oh.created_at)
  const rows = oh
    ? [
        ['Nhà thầu', h.contractor_name || '—', oh.contractor_name || '—', same(h.contractor_name, oh.contractor_name)],
        ['Địa chỉ', h.address || '—', oh.address || '—', dup.dist != null ? (dup.dist <= 30 ? 'Sát nhau' : `Cách ${dup.dist}m`) : same(h.address, oh.address)],
        ['Ngày chụp', vnDate(da), vnDate(db), da && db ? `${dayDiff(da, db)} ngày` : ''],
      ]
    : []
  const tone = (r) => (r === 'Khác' ? '#0a6b2a' : r === 'Sát nhau' || r === 'Giống' ? '#8a4b00' : '#595959')
  return (
    <section aria-label="So sánh hồ sơ nghi trùng" className="hd-pane">
      <div className="hd-pane-head">
        <span>{dup.khac ? 'Hai hồ sơ này có cùng một công trình không?' : 'Hai hồ sơ này có trùng không?'}</span>
        <Link to={`/houses/${dup.hs}`} target="_blank" rel="noreferrer">
          Mở {hsId(dup.hs)}
        </Link>
      </div>
      <div className="hd-ai">
        <p className={more ? '' : 'clamp-2'}>
          <b>AI nhận xét:</b> {dup.tag.summary}
        </p>
        {String(dup.tag.summary || '').length > 120 && (
          <button type="button" aria-expanded={more} onClick={() => setMore(!more)}>
            {more ? 'Thu gọn' : 'Xem thêm'}
          </button>
        )}
      </div>
      {o.err && !o.data && <p className="muted">Không mở được {hsId(dup.hs)}: {o.err}</p>}
      {n > 1 && (
        <div role="group" aria-label="Ảnh so sánh" className="hd-chips">
          {Array.from({ length: n }, (_, k) => (
            <button key={k} type="button" aria-pressed={i === k} className={i === k ? 'on' : ''} onClick={() => setI(k)}>
              Ảnh {k + 1}
            </button>
          ))}
        </div>
      )}
      <div className="hd-pair">
        <figure>
          {pa && (
            <button type="button" onClick={() => setBox({ ps, at: Math.min(i, ps.length - 1) })} aria-label="Xem lớn">
              <AuthImage path={photoPath(pa)} alt={`${hsId(h.id)}, đang duyệt`} />
            </button>
          )}
          <figcaption>{hsId(h.id)}, đang duyệt</figcaption>
        </figure>
        <figure>
          {pb && (
            <button type="button" onClick={() => setBox({ ps: ops, at: Math.min(i, ops.length - 1) })} aria-label="Xem lớn">
              <AuthImage path={photoPath(pb)} alt={`${hsId(dup.hs)}, đã có`} />
            </button>
          )}
          <figcaption>{hsId(dup.hs)}, đã có</figcaption>
        </figure>
      </div>
      {rows.length > 0 && (
        <div className="hd-cmp">
          {rows.map(([k, a, b, r]) => (
            <div key={k}>
              <span>{k}</span>
              <span>{a}</span>
              <span>{b}</span>
              <b style={{ color: tone(r) }}>{r}</b>
            </div>
          ))}
        </div>
      )}
      <div className="hd-cmp-act">
        <button type="button" className="primary" onClick={onKhac} disabled={busy}>
          Khác công trình
        </button>
        <button type="button" onClick={onDot} disabled={busy}>
          Cùng nhà, đợt mới
        </button>
        <button type="button" className="danger" onClick={onTrung}>
          Trùng, từ chối
        </button>
      </div>
      <Lightbox ps={box?.ps || []} at={box ? box.at : null} setAt={(at) => setBox(at === null ? null : { ...box, at })} />
    </section>
  )
}

/** Tab Trả lại sửa / Từ chối: lý do (bấm chọn; thêm, sửa, xoá lưu vào cấu hình), ảnh cần chụp lại, tin nhắn tự soạn. */
function Reasons({ mode, h, ps, cfg, admin, busy, onSend, dupId: dupInit = '' }) {
  const back = mode === 'tra_lai'
  const base = cfg?.reasons?.[mode] || REASONS[mode] || []
  const [list, setList] = useState(base)
  const [rs, setRs] = useState(dupInit ? ['Trùng nhà đã nộp'] : [])
  const [pk, setPk] = useState([])
  const [msg, setMsg] = useState(null)
  const [dupId, setDupId] = useState(dupInit)
  const [tag, setTag] = useState(null) // ô thêm lý do
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState([])
  const [saving, setSaving] = useState(false)

  const save = async (next) => {
    setSaving(true)
    try {
      const other = mode === 'tra_lai' ? 'tu_choi' : 'tra_lai'
      const r = await configApi.saveReasons({ [mode]: next, [other]: cfg?.reasons?.[other] || REASONS[other] })
      const saved = r?.data?.reasons?.[mode] || next
      setList(saved)
      toast(r?.data?.message)
      reloadCfg()
      return saved
    } catch (e) {
      toast(e.message)
      return null
    } finally {
      setSaving(false)
    }
  }
  const addTag = async () => {
    const t = (tag || '').trim()
    if (!t) return setTag(null)
    const has = list.find((w) => w.toLowerCase() === t.toLowerCase())
    const k = has || t
    if (!has && !(await save([...list, t]))) return
    setTag(null)
    setMsg(null)
    setRs((x) => (back ? [...x.filter((y) => y !== k), k] : [k]))
  }

  const parts = rs.map((r) => `- ${r === 'Trùng nhà đã nộp' && dupId.trim() ? `${r} ở ${dupId.trim()}` : r}`)
  const two = (a) => [...a].sort((x, y) => x - y).join(', ')
  const auto =
    !rs.length && !(back && pk.length)
      ? ''
      : back
        ? `Hồ sơ ${hsId(h.id)} cần anh sửa giúp em:\n${[...parts, ...(pk.length ? [`- Chụp lại ảnh ${two(pk)}`] : [])].join('\n')}`
        : `Hồ sơ ${hsId(h.id)} chưa được nhận vì:\n${parts.join('\n')}`
  const text = msg === null ? auto : msg
  const bad = !text.trim()

  return (
    <section aria-label={back ? 'Trả lại sửa' : 'Từ chối hồ sơ'} className="hd-pane">
      <div className="hd-pane-head">
        <span>{back ? 'Cần sửa gì? Chọn được nhiều mục' : 'Lý do'}</span>
        {admin && !editing && (
          <button type="button" onClick={() => (setDraft(list), setEditing(true), setTag(null))}>
            Sửa danh sách
          </button>
        )}
      </div>
      {editing ? (
        <div className="hd-edit">
          {draft.map((w, k) => (
            <span key={k} className="hd-edit-row">
              <input
                value={w}
                maxLength={60}
                aria-label={`Lý do ${k + 1}`}
                onChange={(e) => setDraft(draft.map((x, j) => (j === k ? e.target.value : x)))}
              />
              <button type="button" aria-label={`Xoá lý do ${w}`} onClick={() => setDraft(draft.filter((_, j) => j !== k))}>
                ×
              </button>
            </span>
          ))}
          <div className="hd-edit-act">
            <button type="button" onClick={() => setDraft([...draft, ''])}>
              + Thêm
            </button>
            <span className="spacer" />
            <button type="button" onClick={() => setEditing(false)}>
              Hủy
            </button>
            <button
              type="button"
              className="primary"
              disabled={saving}
              onClick={async () => {
                const saved = await save(draft.map((x) => x.trim()).filter(Boolean))
                if (saved) {
                  setEditing(false)
                  setRs((x) => x.filter((y) => saved.includes(y)))
                  setMsg(null)
                }
              }}
            >
              Lưu
            </button>
          </div>
        </div>
      ) : (
        <div className="hd-chips">
          {list.map((t) => {
            const on = rs.includes(t)
            return (
              <button
                key={t}
                type="button"
                aria-pressed={on}
                className={on ? (back ? 'on' : 'on bad') : ''}
                onClick={() => (setMsg(null), setRs((x) => (on ? x.filter((y) => y !== t) : back ? [...x, t] : [t])))}
              >
                {t}
              </button>
            )
          })}
          {admin &&
            (tag === null ? (
              <button type="button" className="hd-add" aria-label="Thêm tag lý do" onClick={() => setTag('')}>
                + Thêm
              </button>
            ) : (
              <span className="hd-tag-in">
                <input
                  value={tag}
                  autoFocus
                  maxLength={60}
                  aria-label="Tên tag mới"
                  placeholder="Nhập lý do, Enter để thêm"
                  onChange={(e) => setTag(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') (e.preventDefault(), addTag())
                    if (e.key === 'Escape') setTag(null)
                  }}
                />
                <button type="button" onClick={addTag} disabled={saving}>
                  Thêm
                </button>
                <button type="button" className="muted" onClick={() => setTag(null)}>
                  Hủy
                </button>
              </span>
            ))}
        </div>
      )}
      {back && ps.length > 0 && (
        <>
          <span className="hd-label">Ảnh cần chụp lại (nếu có)</span>
          <div className="hd-pics sq">
            {ps.map((p, k) => {
              const n = k + 1
              const on = pk.includes(n)
              return (
                <button
                  key={p.id}
                  type="button"
                  aria-pressed={on}
                  aria-label={`Ảnh ${n}`}
                  className={on ? 'on redo' : ''}
                  onClick={() => (setMsg(null), setPk((x) => (on ? x.filter((y) => y !== n) : [...x, n])))}
                >
                  <AuthImage path={photoPath(p)} alt="" />
                  <span>{on ? 'Chụp lại' : `Ảnh ${n}`}</span>
                </button>
              )
            })}
          </div>
        </>
      )}
      {!back && rs.includes('Trùng nhà đã nộp') && (
        <label className="hd-inline-field">
          Trùng với hồ sơ
          <input value={dupId} onChange={(e) => (setDupId(e.target.value), setMsg(null))} placeholder="HS-00000" />
        </label>
      )}
      <label className="hd-msg">
        <span>Gửi tin nhắn</span>
        <textarea value={text} onChange={(e) => setMsg(e.target.value)} placeholder="Chọn lý do ở trên, tin nhắn tự soạn" />
      </label>
      {!back && <p className="hd-pane-note">Hồ sơ bị từ chối không chuyển sang Thanh toán CTV. Nếu chỉ cần chụp lại, hãy dùng Trả lại sửa.</p>}
      <button
        type="button"
        className={`hd-go ${bad ? '' : back ? 'blue' : 'red'}`}
        disabled={bad || !!busy}
        onClick={() => onSend(mode, text.trim())}
      >
        {bad ? 'Chọn lý do' : back ? 'Gửi trả lại CTV' : 'Xác nhận từ chối'}
      </button>
    </section>
  )
}

/** Tab Tách hồ sơ: bấm ảnh của công trình khác, nhập địa chỉ, tách thành hồ sơ mới cùng CTV. */
function SplitTab({ id, h, ps, cfg, act, busy, onMade }) {
  const [mv, setMv] = useState([])
  const [addr, setAddr] = useState('')
  const min = cfg?.min_photos || 5
  const keep = ps.length - mv.length
  const all = mv.length === ps.length
  const few = mv.length > 0 && !all && (keep < min || mv.length < min)
  const fewT = [keep < min ? hsId(h.id) : '', mv.length < min ? 'hồ sơ mới' : ''].filter(Boolean).join(' và ')
  const off = !mv.length || all || !addr.trim() || busy === 'split'
  return (
    <section aria-label="Tách hồ sơ" className="hd-pane">
      <div className="hd-pane-head">
        <span>Bấm vào ảnh của công trình khác để chuyển sang hồ sơ mới</span>
      </div>
      <div className="hd-pics">
        {ps.map((p, k) => {
          const on = mv.includes(p.id)
          return (
            <button key={p.id} type="button" aria-pressed={on} aria-label={`Ảnh ${k + 1}`} className={on ? 'on move' : ''} onClick={() => setMv((x) => (on ? x.filter((y) => y !== p.id) : [...x, p.id]))}>
              <AuthImage path={photoPath(p)} alt="" />
              <span>{on ? 'Chuyển đi' : `Ảnh ${k + 1}`}</span>
            </button>
          )
        })}
      </div>
      <div className="hd-split-n">
        <div>
          <strong>{keep} ảnh</strong>Ở lại {hsId(h.id)}
        </div>
        <div className={mv.length ? 'on' : ''}>
          <strong>{mv.length} ảnh</strong>Hồ sơ mới, cùng CTV
        </div>
      </div>
      <label className="hd-msg">
        <span>Địa chỉ công trình tách ra</span>
        <input value={addr} onChange={(e) => setAddr(e.target.value)} maxLength={500} placeholder="VD: 6 Sơn Thủy 3, P. Ngũ Hành Sơn, Đà Nẵng" />
      </label>
      {few && <p className="hd-warn-text">{upFirst(fewT)} sẽ có dưới {min} ảnh, cần CTV chụp bổ sung.</p>}
      <button
        type="button"
        className={`hd-go ${off ? '' : 'blue'}`}
        disabled={off}
        onClick={() =>
          act('split', () => houseApi.split(id, { photos: mv, videos: [], address: addr.trim() })).then((j) => j?.new_id && onMade({ id: j.new_id, n: mv.length }))
        }
      >
        {all ? 'Phải giữ lại ít nhất 1 ảnh' : !mv.length ? 'Chọn ảnh cần tách' : !addr.trim() ? 'Nhập địa chỉ công trình tách ra' : `Tách ${mv.length} ảnh thành hồ sơ mới`}
      </button>
    </section>
  )
}
