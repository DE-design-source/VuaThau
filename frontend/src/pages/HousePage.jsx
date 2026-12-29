// 1 hồ sơ (/houses/:id) cho admin, người kiểm duyệt, kế toán, thẩm định viên, theo thiết kế "Bản duyệt hồ sơ" (Claude Design 26/12/2026):
//   trái: nhãn nghi trùng, địa chỉ, nhà thầu · SĐT · ngày cập nhật; lưới ảnh 4 cột; nhật ký công trình 8 bước; thông tin công trình (sửa được);
//         thẩm định, phiếu đã chấm.
//   phải (parts/ReviewPanel): thẻ duyệt dính khi cuộn: loại chụp, tiền, cảnh báo, Duyệt hồ sơ, tab CTV / So sánh / Trả lại / Tách / Từ chối.
// Kế toán: máy chủ bỏ tên / SĐT nhà thầu, AI đọc khác, lỗi ảnh (ô trống hiện "—").
import { useEffect, useRef, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useCfg from '@/hooks/useCfg'
import useAuth from '@/hooks/useAuth'
import houseApi from '@/api/houseApi'
import { AuthImage, Button, Icon, Lightbox, PageState, PhotoGrid, Pill, Select, hsId, photoPath } from '@/components/ui'
import AppraisalBox from './parts/AppraisalBox'
import AppraisalsView from './parts/AppraisalsView'
import ReviewPanel from './parts/ReviewPanel'
import './house.css'
import { isMasked, privacyOn } from '@/utils/privacy'
import { copyGmap, gmapUrl, vnDate, vnTime } from '@/utils/format'
import { KINDS, KIND_LABEL } from '@/utils/mapFilter'
import { isLoose, looseText } from '@/utils/loose'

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
  // ?tab=tu_choi: bấm Từ chối ở hàng chờ (góp ý 28/12/2026) mở thẳng tab Từ chối
  const startTab = sp.get('tab') === 'tu_choi' ? 'no' : ''
  return <House key={`${id}-${d.house.status}`} id={id} d={d} reload={reload} order={order} fromQueue={fromQueue} startTab={startTab} />
}

function House({ id, d, reload, order, fromQueue, startTab }) {
  const { role } = useAuth()
  const cfg = useCfg()
  const [act, busy] = useAct(reload)
  const [asMasked, setAsMasked] = useState(false) // xem ảnh như sale / CTV thấy (SĐT đã che)
  const [del, setDel] = useState(null) // id ảnh admin đang chọn xoá
  const [sheets, setSheets] = useState(0) // admin vừa lưu phiếu: tải lại khung Phiếu đã chấm
  const [infoDirty, setInfoDirty] = useState(false) // thông tin công trình sửa chưa lưu: khoá Duyệt, Hồ sơ kế tiếp
  const h = d.house
  const ps = d.photos || []
  // thẩm định viên: máy chủ không gửi tiền, tài khoản, SĐT CTV (appraiser_view.go); chấm phiếu thẩm định
  const td = role === 'thamdinh'
  // duyệt, sửa hồ sơ, sửa giá: admin + người kiểm duyệt (phân quyền v0.5)
  const admin = role === 'admin' || role === 'kiemduyet'
  const issues = d.issues || []
  const fieldsTodo = (d.checklist || []).filter((c) => !c.ok && c.key !== 'anh')
  const stages = cfg?.stages || []
  const dupHs = h.status === 'cho_duyet' && h.dup && !isLoose(h) ? /HS-\d+/.exec(h.dup)?.[0] : null

  return (
    <section className="hd">
      <div className="hd-left">
        <div className="hd-head">
          {dupHs && <span className="hd-dup">Nghi trùng {dupHs}</span>}
          <h1>{h.address || 'Chưa có địa chỉ'}</h1>
          <div className="hd-sub">
            {[h.contractor_name, h.contractor_phone, `Cập nhật ${vnDate(h.submitted_at || h.created_at)}`].filter(Boolean).map((t, i) => (
              <span key={i}>
                {i > 0 && <i>·</i>}
                {t}
              </span>
            ))}
          </div>
        </div>

        {h.dup && !(h.status === 'tu_choi' && h.dup === h.note) && isLoose(h) && (
          <div className="note tone-warn inline">
            <Icon name="alert" size={16} /> {looseText(h)} {h.status === 'da_chi' && <Pill tone="bad">Đã thanh toán, chưa xác minh</Pill>}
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

        {/* ảnh: lưới 4 cột tỉ lệ 3:4 (thiết kế 26/12/2026), không hiện video (góp ý 28/12/2026) */}
        {ps.length === 0 ? (
          <p className="muted">Chưa có ảnh.</p>
        ) : (
          <Photos ps={ps} masked={asMasked} onRemove={admin && ps.length > 1 ? setDel : null} onRotate={admin ? (pid) => act('rot', () => houseApi.rotatePhoto(id, pid, 90)) : null} />
        )}
        {admin && del && ps.some((p) => p.id === del) && (
          <RemovePhoto key={del} id={id} pid={del} n={ps.findIndex((p) => p.id === del) + 1} total={ps.length} status={h.status} act={act} busy={busy} onClose={() => setDel(null)} />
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
        {ps.some((p) => p.masked > 0) && (
          <p className="hp-masked muted">
            Đã tự che SĐT trên {ps.filter((p) => p.masked > 0).length} ảnh khi sale, CTV, Google Drive xem (bạn đang xem {asMasked ? 'bản đã che' : 'ảnh gốc'}).{' '}
            <button type="button" className="link-btn" onClick={() => setAsMasked(!asMasked)}>
              {asMasked ? 'Xem ảnh gốc' : 'Xem bản đã che'}
            </button>
          </p>
        )}
        {admin && <AddPhotos id={id} n={ps.length} status={h.status} act={act} busy={busy} />}

        {/* nhật ký công trình: 8 giai đoạn */}
        {stages.length > 0 && <Milestones stages={stages} current={stages.indexOf(h.stage)} journal={d.journal || []} />}

        <InfoForm id={id} h={h} act={act} busy={busy} stages={stages} aiTag={d.ai_fields || []} editable={admin && h.status !== 'da_chi'} onDirty={setInfoDirty} />
        {/* góp ý 17/12/2026: admin và thẩm định viên chấm phiếu ngay ở trang công trình; admin xem thêm phiếu của mọi người */}
        {(td || role === 'admin') && <AppraisalBox id={id} onSaved={() => setSheets((n) => n + 1)} />}
        {role === 'admin' && <AppraisalsView key={sheets} id={id} title="Phiếu đã chấm" />}
      </div>

      <aside className="hd-aside">
        <ReviewPanel id={id} h={h} d={d} act={act} busy={busy} role={role} order={order} fromQueue={fromQueue} cfg={cfg} unsaved={infoDirty} startTab={startTab} logs={d.logs || []} />
      </aside>
    </section>
  )
}

/** Ảnh hồ sơ (thiết kế 26/12/2026): lưới 4 cột, ô 3:4 bo 10.8px; ảnh 1 có nhãn "Ảnh 1 · Đạt", ảnh khác dấu ✓ / ✕; nút … xoay, xoá. */
function Photos({ ps, masked, onRemove, onRotate }) {
  const [at, setAt] = useState(null)
  return (
    <div className="hd-photos">
      {ps.map((p, k) => {
        const bad = p.problems?.length > 0
        return (
          <div key={p.id} className="hd-tile">
            <button type="button" onClick={() => setAt(k)} aria-label={`Xem ảnh ${k + 1}`}>
              <AuthImage path={photoPath(p, masked ? 'masked=1' : '')} alt={`Ảnh ${k + 1}`} />
            </button>
            {k === 0 ? (
              <span className={`hd-first ${bad ? 'bad' : ''}`}>
                <i aria-hidden="true">{bad ? '✕' : '✓'}</i>Ảnh 1 · {bad ? 'Lỗi' : 'Đạt'}
              </span>
            ) : (
              <span aria-hidden="true" className={`hd-mark ${bad ? 'bad' : ''}`}>
                {bad ? '✕' : '✓'}
              </span>
            )}
            {(onRotate || onRemove) && <PhotoMenu n={k + 1} onRotate={onRotate && (() => onRotate(p.id))} onRemove={onRemove && (() => onRemove(p.id))} />}
          </div>
        )
      })}
      <Lightbox ps={ps} at={at} setAt={setAt} masked={masked} />
    </div>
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
        accept="image/*"
        multiple
        hidden
        onChange={(e) => {
          send([...e.target.files])
          e.target.value = ''
        }}
      />
      <Button variant="ghost" loading={busy === 'add'} onClick={() => input.current?.click()}>
        <Icon name="plus" size={15} /> Thêm ảnh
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
            <button type="button" className="hp-copy" title="Chép toạ độ" onClick={() => copyGmap(h.lat, h.lng)}>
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
      {/* bản đồ: thiết kế 26/12/2026 không có, mở trong Xem chi tiết */}
      {more && h.lat != null && (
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

