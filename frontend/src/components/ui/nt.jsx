// Mảnh giao diện dùng chung cho web quản lý Nghiệm thu.
import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { Link } from 'react-router-dom'
import { getBlob } from '@/api/axiosClient'
import houseApi from '@/api/houseApi'
import { clearToast, currentToast, subscribeToast, toast } from '@/services/toast'
import { saveBlob } from '@/utils/download'
import { daysAgo, effScope, gmapUrl, hsId, photoPath, vnDate } from '@/utils/format'
import { boxOf, Z0, ZOOM_MAX, zoomAt } from '@/utils/zoom'
import useCfg from '@/hooks/useCfg'
import useAuth from '@/hooks/useAuth'
import Loader from './Loader'
import Button from './Button'
import Icon from './Icon'
import ZoomStage from './ZoomStage'
import PriceButton from './PriceButton'
import { isLoose } from '@/utils/loose'
import { houseTags } from '@/utils/warn'

export function Toasts() {
  const msgs = useSyncExternalStore(subscribeToast, currentToast)
  if (!msgs.length) return null
  return (
    <div className="toast" role="alert" onClick={clearToast}>
      {msgs.map((m, i) => (
        <p key={i}>{m}</p>
      ))}
    </div>
  )
}

/** Trang chưa tải xong / lỗi. */
export function PageState({ err, retry }) {
  return (
    <div className="page-state">
      {err ? (
        <>
          <p className="muted">{err}</p>
          {retry && (
            <Button variant="secondary" onClick={retry}>
              Thử lại
            </Button>
          )}
        </>
      ) : (
        <Loader size="lg" text="Đang tải…" />
      )}
    </div>
  )
}

/** Tải lại / đổi bộ lọc bị lỗi khi đang có dữ liệu cũ (usePage giữ dữ liệu cũ): báo ngay trên bảng, kèm nút thử lại. */
export function LoadErr({ err, busy, retry }) {
  if (!err || busy) return null
  return (
    <p className="text-warn row-wrap" role="alert">
      <Icon name="alert" size={14} /> Không tải được, thử lại. Đang hiện dữ liệu cũ ({err}).
      {retry && (
        <Button variant="secondary" onClick={retry}>
          Thử lại
        </Button>
      )}
    </p>
  )
}

export function PageHead({ title, sub, children }) {
  return (
    <div className="page-head">
      <div>
        <h1>{title}</h1>
        {sub && <p className="muted">{sub}</p>}
      </div>
      {children && <div className="page-actions">{children}</div>}
    </div>
  )
}

/** hint: định nghĩa chỉ số, hiện khi rê chuột / chạm vào ô (dấu "?" cạnh tên) */
export function Kpi({ label, value, sub, tone, hint, to, children }) {
  const Box = to ? Link : 'div' // to: bấm ô sang bảng tương ứng
  return (
    <Box {...(to ? { to } : null)} className={`kpi ${tone ? `kpi-${tone}` : ''}`} title={hint || undefined}>
      <span className="kpi-label">
        {label}
        {hint && (
          <span className="kpi-hint" aria-label={hint} tabIndex={0}>
            ?
          </span>
        )}
      </span>
      <strong className="mono">{value}</strong>
      {children}
      {sub && <small className="muted">{sub}</small>}
    </Box>
  )
}

/** Nhãn trạng thái hồ sơ (nhãn nội bộ, cùng tông màu với app). */
export function StatusBadge({ status }) {
  const cfg = useCfg()
  const st = cfg?.statuses?.[status]
  const label = st?.label || status
  const tone = st?.tone || 'draft'
  return (
    <span className={`badge tone-${tone}`}>
      <i className="dot" />
      {label}
    </span>
  )
}

export function Pill({ tone = 'draft', children }) {
  return <span className={`badge tone-${tone}`}>{children}</span>
}

/** Nhãn nhà thầu (slide 29/12/2026): Đã thẩm định khi có ít nhất 1 công trình đã được thẩm định viên chấm. */
export const APPRAISED = 'Đã thẩm định'
export function AppraisedBadge({ status }) {
  if (status !== APPRAISED) return <span className="badge tone-draft">Chưa thẩm định</span>
  return (
    <span className="badge nt-appraised">
      <span className="nt-appraised-ic">
        <Icon name="check" size={11} />
      </span>
      {APPRAISED}
    </span>
  )
}

/** Trạng thái hoạt động của nhà thầu dùng app (30/12/2026): theo lần mở app hoặc ghi nhật ký gần nhất (máy chủ tính). */
const ACTIVITY_TONE = { 'Đang hoạt động': 'ok', 'Ít hoạt động': 'wait', 'Ngừng hoạt động': 'bad', 'Chưa dùng app': 'draft' }
export function ActivityBadge({ activity }) {
  if (!activity) return null
  return <span className={`badge tone-${ACTIVITY_TONE[activity] || 'draft'}`}>{activity}</span>
}

export function Empty({ title, text }) {
  return (
    <div className="empty">
      <strong>{title}</strong>
      {text && <p className="muted">{text}</p>}
    </div>
  )
}

export function Pager({ page, pages, onGo }) {
  // Trang trên URL vượt số trang (danh sách vừa bớt, link cũ): bảng trống, phải có nút quay về trang còn hồ sơ.
  if (page > pages && page > 1) {
    const last = Math.max(1, pages || 1)
    return (
      <nav className="pager" aria-label="Phân trang">
        <span className="muted">Trang {page} không còn hồ sơ.</span>
        <Button variant="secondary" onClick={() => onGo(last)}>
          <Icon name="left" size={16} /> Về trang {last}
        </Button>
      </nav>
    )
  }
  if (pages <= 1) return null
  return (
    <nav className="pager" aria-label="Phân trang">
      <Button variant="secondary" disabled={page <= 1} onClick={() => onGo(page - 1)}>
        <Icon name="left" size={16} /> Trước
      </Button>
      <span className="muted mono">
        {page} / {pages}
      </span>
      <Button variant="secondary" disabled={page >= pages} onClick={() => onGo(page + 1)}>
        Sau <Icon name="right" size={16} />
      </Button>
    </nav>
  )
}

// Tải ảnh cần đăng nhập: tối đa IMG_SLOTS ảnh cùng lúc. Máy chủ giới hạn mỗi tài khoản ~10 yêu cầu/giây (dồn được 40):
// trang 200 hồ sơ bắn 200 ảnh một lúc thì phần lớn bị 429 và hiện "ảnh hỏng" hàng loạt. Bị 429 thì chờ rồi thử lại.
const IMG_SLOTS = 6
let imgBusy = 0
const imgWait = []
function imgSlot(run) {
  return new Promise((resolve, reject) => {
    const start = () => {
      imgBusy++
      run()
        .then(resolve, reject)
        .finally(() => {
          imgBusy--
          imgWait.shift()?.()
        })
    }
    if (imgBusy < IMG_SLOTS) start()
    else imgWait.push(start)
  })
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
async function loadImage(path, alive) {
  for (let i = 0; ; i++) {
    try {
      // ảnh đã rời trang trong lúc xếp hàng: bỏ, nhường chỗ ảnh khác
      return await imgSlot(() => (alive() ? getBlob(path) : Promise.reject(new Error('bỏ'))))
    } catch (e) {
      if (e.status !== 429 || i >= 4 || !alive()) throw e
      await sleep(1000 * (i + 1) + Math.random() * 500)
    }
  }
}
const canObserve = typeof IntersectionObserver !== 'undefined'

/**
 * Ảnh cần đăng nhập (ảnh hồ sơ, biên lai): tải qua axiosClient (Bearer) dạng Blob rồi hiện. path: đường dẫn API, vd /photos/101.
 * Chỉ tải khi ảnh sắp cuộn tới; tải hỏng thì hiện biểu tượng ảnh hỏng gọn trong khung (ô nhỏ không tràn chữ).
 */
export function AuthImage({ path, alt = '', className = '', onClick, onLoad }) {
  const [st, setSt] = useState({ path: null, src: null, failed: false })
  const [el, setEl] = useState(null)
  const [seen, setSeen] = useState(!canObserve)
  useEffect(() => {
    if (seen || !el) return
    const io = new IntersectionObserver((es) => es.some((x) => x.isIntersecting) && setSeen(true), { rootMargin: '400px' })
    io.observe(el)
    return () => io.disconnect()
  }, [el, seen])
  useEffect(() => {
    if (!seen) return
    let url = null
    let dead = false
    loadImage(path, () => !dead).then(
      (b) => {
        url = URL.createObjectURL(b)
        if (dead) URL.revokeObjectURL(url)
        else setSt({ path, src: url, failed: false })
      },
      () => !dead && setSt({ path, src: null, failed: true }),
    )
    return () => {
      dead = true
      if (url) URL.revokeObjectURL(url)
    }
  }, [path, seen])
  const cur = st.path === path ? st : { src: null, failed: false }
  if (cur.failed)
    return (
      <div className={`img-ph img-bad ${className}`} role="img" aria-label="Không tải được ảnh" title="Không tải được ảnh">
        <Icon name="imageOff" size={20} />
        <span className="img-bad-text">Không tải được ảnh</span>
      </div>
    )
  if (!cur.src) return <div ref={setEl} className={`img-ph ${className}`} />
  return <img src={cur.src} alt={alt} className={className} onClick={onClick} onLoad={onLoad} loading="lazy" />
}

/** Ảnh bìa nhỏ của hồ sơ trong danh sách (bản cỡ thẻ: nhẹ hơn ảnh thu nhỏ 1568px). */
export function Cover({ id }) {
  return id ? <AuthImage path={`/photos/${id}?size=card`} className="thumb" /> : <div className="thumb img-ph" />
}

/** Tải ảnh gốc về máy. */
function downloadOriginal(id) {
  houseApi.photo(id, { original: true }).then((b) => saveBlob(b, `anh-${id}.jpg`), (e) => toast(e.message))
}

/** Lưới ảnh hồ sơ + xem lớn (vuốt bằng phím ← →). */
export function PhotoGrid({ ps, checks = true, info = true }) {
  const [at, setAt] = useState(null)
  return (
    <>
      <div className="photo-grid">
        {ps.map((x, k) => (
          <button key={x.id} type="button" className={`photo ${x.problems?.length ? 'photo-bad' : ''}`} onClick={() => setAt(k)}>
            <AuthImage path={photoPath(x)} alt={`Ảnh ${k + 1}`} />
            {checks && <span className={`photo-mark ${x.problems?.length ? 'bad' : 'ok'}`}><Icon name={x.problems?.length ? 'x' : 'check'} size={13} /></span>}
            <span className="photo-n">{k + 1}</span>
          </button>
        ))}
      </div>
      <Lightbox ps={ps} at={at} setAt={setAt} checks={checks} info={info} />
    </>
  )
}

/** Xem ảnh lớn: at = vị trí ảnh đang xem (null: đóng), phím ← → Esc.
 *  info: false: chỉ biết id ảnh, không hiện dòng giờ chụp / vị trí. masked: bản đã che SĐT (như sale, CTV thấy).
 *  pathOf(p): đường dẫn ảnh khác ảnh hồ sơ CTV (ảnh nhật ký nhà thầu: /nt/photos), không có bản gốc để phóng nét. */
export function Lightbox({ ps, at, setAt, checks = true, info = true, masked = false, pathOf = null }) {
  const p = at !== null ? ps[at] : null
  // độ phóng gắn với ảnh đang xem: sang ảnh khác là về cỡ vừa khung. hd: đã phóng từ 150%: tải thêm ảnh gốc cho nét
  // (khung xem dùng ảnh thu nhỏ cạnh dài 1568px). Chỉ admin, người kiểm duyệt: vai trò khác máy chủ trả bản đã che SĐT.
  const { role } = useAuth()
  const [zs, setZs] = useState({ id: null, z: Z0, hd: false })
  const own = zs.id === p?.id
  const z = own ? zs.z : Z0
  const hd = own && zs.hd && !masked && !pathOf && (role === 'admin' || role === 'kiemduyet')
  const pid = p?.id
  const setZ = useCallback((f) => setZs((cur) => {
    const base = cur.id === pid ? cur : { z: Z0, hd: false }
    const next = typeof f === 'function' ? f(base.z) : f
    return { id: pid, z: next, hd: base.hd || next.s >= 1.5 }
  }), [pid])
  const stage = useRef(null)
  const step = useCallback((k) => setZ((cur) => zoomAt(cur, cur.s * k, { x: 0, y: 0 }, boxOf(stage.current))), [setZ])
  useEffect(() => {
    if (at === null) return
    const key = (e) => {
      if (e.key === 'Escape') setAt(null)
      if (e.key === 'ArrowRight') setAt((k) => Math.min(ps.length - 1, k + 1))
      if (e.key === 'ArrowLeft') setAt((k) => Math.max(0, k - 1))
      if (e.key === '+' || e.key === '=') step(1.5)
      if (e.key === '-') step(1 / 1.5)
      if (e.key === '0') setZ(Z0)
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [at, ps.length, setAt, step, setZ])
  const lat = p?.lat
  return (
    <>
      {p && (
        <div className="lightbox" role="dialog" aria-modal="true" onClick={() => setAt(null)}>
          <div className="lightbox-bar" onClick={(e) => e.stopPropagation()}>
            <strong>
              Ảnh {at + 1} / {ps.length}
            </strong>
            <span className="spacer" />
            <Button variant="ghost" className="zoom-btn" disabled={z.s <= 1} onClick={() => step(1 / 1.5)} aria-label="Thu nhỏ ảnh" title="Thu nhỏ (phím -)">
              <Icon name="minus" />
            </Button>
            <button type="button" className="btn btn-ghost zoom-btn zoom-pct" onClick={() => setZ(Z0)} title="Về vừa khung (phím 0)">
              {Math.round(z.s * 100)}%
            </button>
            <Button variant="ghost" className="zoom-btn" disabled={z.s >= ZOOM_MAX} onClick={() => step(1.5)} aria-label="Phóng to ảnh" title="Phóng to (phím +, lăn chuột, nhấp đúp vào ảnh)">
              <Icon name="plus" />
            </Button>
            <Button variant="ghost" disabled={at === 0} onClick={() => setAt(at - 1)}>
              <Icon name="left" />
            </Button>
            <Button variant="ghost" disabled={at === ps.length - 1} onClick={() => setAt(at + 1)}>
              <Icon name="right" />
            </Button>
            <a className="btn btn-ghost" href="#goc" onClick={(e) => { e.preventDefault(); downloadOriginal(p.id) }}>
              <Icon name="download" size={16} /> Ảnh gốc
            </a>
            <Button variant="ghost" onClick={() => setAt(null)} aria-label="Đóng">
              <Icon name="x" />
            </Button>
          </div>
          <ZoomStage z={z} setZ={setZ} stageRef={stage} className="lightbox-img" onClick={(e) => e.stopPropagation()}>
            <AuthImage key={p.id} path={pathOf ? pathOf(p) : photoPath(p, masked ? 'masked=1' : '')} alt={`Ảnh ${at + 1}`} />
            {hd && <AuthImage key={`hd-${p.id}`} path={photoPath(p, 'original=1')} alt={`Ảnh ${at + 1}, ảnh gốc`} className="zoom-hd" />}
          </ZoomStage>
          {info && (
          <div className="lightbox-info" onClick={(e) => e.stopPropagation()}>
            <span className="inline"><Icon name="clock" size={15} /> <span className="mono">{p.exif_time || p.ai_time || 'Không đọc được giờ chụp'}</span>
              {p.exif_time && p.ai_time && p.ai_time !== p.exif_time && <span className="muted"> · giờ in trên ảnh (AI đọc): <span className="mono">{p.ai_time}</span></span>}
            </span>
            {p.is_site && (
              <span className="inline muted">
                <Icon name="check" size={14} /> AI thấy công trình đang xây
              </span>
            )}
            <span className="inline">
              <Icon name="pin" size={15} /> {p.address || (lat != null ? `${lat.toFixed(5)}, ${p.lng.toFixed(5)}` : 'Không có vị trí')}
              {lat != null && (
                <>
                  {' '}
                  <a href={gmapUrl(lat, p.lng)} target="_blank" rel="noreferrer">
                    Google Maps
                  </a>
                </>
              )}
            </span>
            {p.problems?.length ? (
              p.problems.map((x) => (
                <span key={x} className="text-bad">
                  <Icon name="x" size={14} /> {x}
                </span>
              ))
            ) : (
              checks && <span className="text-ok inline"><Icon name="check" size={14} /> Ảnh đạt</span>
            )}
          </div>
          )}
        </div>
      )}
    </>
  )
}

/** Trạng thái đã gửi duyệt (tiền đã tính lúc gửi): tiền 0 hiện "0đ"; nháp / trả lại chưa tính tiền thì "—". */
const PRICED = new Set(['cho_duyet', 'da_duyet', 'da_chi'])

/** Bảng hồ sơ dùng ở nhiều trang. */
/** pay: hiện link Chi trả ở hồ sơ chờ thanh toán (kế toán). */
// noMoney: bỏ cột Tiền (thẩm định viên).
/** Tag cảnh báo ngắn 1 dòng (slide 20): rê chuột xem toàn văn. */
export function WarnTags({ h }) {
  const tags = houseTags(h)
  if (!tags.length) return null
  return (
    <span className="warn-tags">
      {tags.map((t, i) => (
        <span key={i} className={`warn-tag tone-${t.tone}`} title={t.title}>
          {t.tone !== 'ai' && <Icon name={t.tone === 'bad' ? 'xCircle' : 'alert'} size={12} />}
          {t.text}
        </span>
      ))}
    </span>
  )
}

/** Số ngày hồ sơ đã chờ duyệt (slide 24): quá 14 ngày tô đỏ. */
function WaitTag({ at }) {
  const n = daysAgo(at)
  if (n == null) return null
  return <span className={`warn-tag tone-${n > 14 ? 'bad' : 'ok'}`}>Chờ {n} ngày</span>
}

const SCOPE_SHORT = { ngoai: 'Ngoài', trong_ngoai: 'Trong + ngoài' }

/** Bảng hồ sơ. queue: hàng chờ duyệt (slide 22, 24, 27): cột Giai đoạn, Loại chụp, tag Chờ N ngày, Thiếu STK, không có
 *  cột Trạng thái, Ngày tạo. thumbs: "Có ảnh" (slide 26): dải 3 ảnh lớn, CTV · ảnh đạt · tiền ghi dưới địa chỉ. */
export function HouseTable({ rows, showCtv = true, selectable, selected, onToggle, pay, noMoney, queue, thumbs }) {
  const { role } = useAuth()
  if (!rows.length) return <Empty title="Không có hồ sơ nào" />
  // bấm số tiền xem cách tính (slide Mai 19/12/2026 mục 5): vai trò được xem tiền hồ sơ
  const detail = ['admin', 'ketoan', 'kiemduyet'].includes(role)
  return (
    <div className="table-wrap">
      <table className="table">
        <thead>
          <tr>
            {selectable && <th />}
            <th>Hồ sơ</th>
            {!thumbs && showCtv && <th>CTV</th>}
            {!thumbs && <th>Ảnh đạt</th>}
            {!thumbs && queue && <th>Giai đoạn</th>}
            {!thumbs && queue && <th>Loại chụp</th>}
            {!queue && <th>Trạng thái</th>}
            {!thumbs && !noMoney && <th className="num">Tiền</th>}
            {!queue && <th>Ngày tạo</th>}
            {queue && <th />}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            return (
              <tr key={r.id}>
                {selectable && (
                  <td>
                    <input type="checkbox" checked={selected.has(r.id)} disabled={isLoose(r) && r.status === 'cho_duyet'} onChange={() => onToggle(r.id)} aria-label={`Chọn hồ sơ #${r.id}`} />
                  </td>
                )}
                <td>
                  <Link to={`/houses/${r.id}${queue ? '?tu=hang-cho' : ''}`} className={`row-link${thumbs ? ' with-strip' : ''}`}>
                    {thumbs ? <Strip r={r} /> : <Cover id={r.cover_id} />}
                    <span>
                      <span className="id">{hsId(r.id)}</span>
                      {r.vip && <span className="vip-tag" title="CTV chụp công trình này đầu tiên">VIP</span>}
                      {r.source === 'inbox' && <span className="src">Messenger</span>}
                      <span className="d-block row-title">{r.address || <span className="muted">(chưa có địa chỉ)</span>}</span>
                      {thumbs && (
                        <span className="d-block strip-meta">
                          {r.ctv_name} · {r.photos_valid ?? 0}/{r.photos_total ?? 0} ảnh đạt · <b>{`${(r.amount || 0).toLocaleString('vi-VN')}đ`}</b>
                        </span>
                      )}
                      <WarnTags h={r} />
                      {queue && (
                        <span className="warn-tags">
                          <WaitTag at={r.submitted_at || r.created_at} />
                          {!r.ctv_bank && r.source !== 'inbox' && <span className="warn-tag tone-bad">Thiếu STK</span>}
                        </span>
                      )}
                    </span>
                  </Link>
                </td>
                {!thumbs && showCtv && (
                  <td>
                    <Link to={`/ctvs/${r.ctv_id}`} className="ctv-name">
                      {r.ctv_name}
                    </Link>
                  </td>
                )}
                {!thumbs && <td className="mono">{r.photos_total != null ? `${r.photos_valid ?? 0}/${r.photos_total}` : '—'}</td>}
                {!thumbs && queue && <td>{r.stage ? <span className="badge tone-done">{r.stage}</span> : <span className="muted">—</span>}</td>}
                {!thumbs && queue && (
                  <td>{SCOPE_SHORT[effScope(r)] ? <span className="badge tone-draft">{SCOPE_SHORT[effScope(r)]}</span> : <span className="muted">—</span>}</td>
                )}
                {!queue && (
                <td>
                  {isLoose(r) && r.status === 'da_chi' ? <Pill tone="bad">Đã thanh toán, chưa xác minh</Pill> : isLoose(r) && r.status !== 'tu_choi' ? <Pill tone="wait">Chờ phân loại</Pill> : <StatusBadge status={r.status} />}
                  {pay && r.status === 'da_duyet' && !isLoose(r) && (
                    <Link to={`/payouts/${r.ctv_id}`} className="btn btn-secondary" style={{ marginTop: 6, width: 'fit-content' }}>
                      Thanh toán
                    </Link>
                  )}
                </td>
                )}
                {!thumbs && !noMoney && <MoneyCell r={r} detail={detail} />}
                {!queue && <td className="muted mono">{vnDate(r.created_at)}</td>}
                {/* góp ý 28/12/2026: từ chối thẳng từ hàng chờ, mở hồ sơ ở tab Từ chối (vẫn cần chọn lý do) */}
                {queue && (
                  <td className="num">
                    <Link to={`/houses/${r.id}?tu=hang-cho&tab=tu_choi`} className="btn btn-secondary btn-danger btn-sm">
                      Từ chối
                    </Link>
                  </td>
                )}
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}

/** Dải 3 ảnh lớn của hàng chờ (slide 26), ảnh biển báo đứng đầu. */
function Strip({ r }) {
  const ids = r.thumbs?.length ? r.thumbs : r.cover_id ? [r.cover_id] : []
  return (
    <span className="thumb-strip">
      {[0, 1, 2].map((i) => (
        <span key={i} className="strip-cell">
          {ids[i] ? <AuthImage path={`/photos/${ids[i]}?size=card`} className="thumb" /> : <span className="thumb img-ph" />}
          {i === 0 && ids[0] && r.thumb_sign && <span className="strip-sign">Biển báo</span>}
        </span>
      ))}
    </span>
  )
}

// Tiền 1 hồ sơ trong bảng hồ sơ
function MoneyCell({ r, detail }) {
  return (
    <td className="num mono">
      {r.status === 'tu_choi' ? (
        // Từ chối: không trả tiền. Giữ số gốc gạch ngang để tra cứu, tiền thực trả 0đ.
        <span title="Hồ sơ bị từ chối: không trả tiền cho CTV">
          0đ
          {r.amount ? (
            <s className="muted d-block">
              <small>{`${r.amount.toLocaleString('vi-VN')}đ`}</small>
            </s>
          ) : null}
        </span>
      ) : r.amount && detail ? (
        <PriceButton id={r.id}>{`${r.amount.toLocaleString('vi-VN')}đ`}</PriceButton>
      ) : r.amount ? (
        `${r.amount.toLocaleString('vi-VN')}đ`
      ) : PRICED.has(r.status) ? (
        // đã gửi duyệt: tiền đã tính, 0 là thật sự 0đ (không phải chưa biết)
        '0đ'
      ) : (
        // nháp / bị trả lại: chưa gửi duyệt, chưa tính tiền
        '—'
      )}
    </td>
  )
}
