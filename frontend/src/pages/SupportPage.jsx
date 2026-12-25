// Hỗ trợ (/ho-tro, /ho-tro/:id; admin + kế toán): câu hỏi CTV, nhà thầu gửi trong app, nhân viên trả lời ngay trên web.
// Kế toán thấy chủ đề tiền, admin thấy hết (máy chủ lọc). Không có websocket: chat đang mở tải lại mỗi 5 giây, danh sách 30 giây.
import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import supportApi from '@/api/supportApi'
import useAct from '@/hooks/useAct'
import useCfg from '@/hooks/useCfg'
import { refreshSupportUnread } from '@/hooks/useSupportUnread'
import { toast } from '@/services/toast'
import { AuthImage, BackLink, Button, Empty, Icon, PageHead, PageState, Pill } from '@/components/ui'
import { daysAgo, vnParts, vnTime } from '@/utils/format'
import './support.css'

const TOPIC = {
  tien: 'Tiền, chuyển khoản',
  ho_so: 'Một hồ sơ',
  cach_dung: 'Cách dùng app',
  loi_app: 'App bị lỗi',
  xac_minh: 'Xác minh tài khoản',
  logo: 'Logo trên ảnh',
  kham_pha: 'Khám phá',
  cong_trinh: 'Công trình Vua Thầu ghi nhận',
  bao_cao: 'Báo cáo cho khách',
}
const topicLabel = (t) => (t.topic === 'khac' ? (t.user_role === 'nhathau' ? 'Câu hỏi khác' : 'Chuyện khác') : TOPIC[t.topic] || t.topic)
const RATING = { 1: 'Chưa', 2: 'Tạm được', 3: 'Rất tốt' }
const RATING_TONE = { 1: 'bad', 2: 'wait', 3: 'ok' }
const SHOWS = [
  ['open', 'Đang mở'],
  ['closed', 'Đã xong'],
  ['', 'Tất cả'],
]
const LIST_EVERY = 30_000
const CHAT_EVERY = 5_000

/** Giờ ngắn: hôm nay "14:05", ngày khác "14:05 24/12". */
function shortTime(s) {
  const p = vnParts(s)
  if (!p) return ''
  const hm = p.h ? `${p.h}:${p.mi}` : ''
  return daysAgo(s) === 0 ? hm : `${hm} ${p.d}/${p.mo}`.trim()
}

/** Tải rồi tải lại đều đặn (tab đang ẩn thì bỏ lượt). Lỗi lúc tải lại không báo, giữ dữ liệu cũ.
 *  fresh: dữ liệu đang có ứng với deps hiện tại (đổi câu hỏi thì không hiện tin của câu cũ). */
function usePoll(fetcher, deps, every) {
  const key = JSON.stringify(deps)
  const [st, setSt] = useState({ key: null, data: null, errKey: null, err: '' })
  const [n, setN] = useState(0)
  const run = useEffectEvent(() => fetcher())
  useEffect(() => {
    let dead = false
    let seq = 0
    let shown = 0
    const load = () => {
      const my = ++seq
      run().then(
        (r) => {
          // lượt cũ về sau lượt mới (mạng chậm): bỏ, không đè dữ liệu mới
          if (dead || my < shown) return
          shown = my
          setSt({ key, data: r?.data ?? null, errKey: null, err: '' })
        },
        (e) => !dead && setSt((s) => ({ ...s, errKey: key, err: e.message })),
      )
    }
    load()
    const t = setInterval(() => !document.hidden && load(), every)
    return () => {
      dead = true
      clearInterval(t)
    }
  }, [key, n, every])
  const fresh = st.key === key
  // lỗi chỉ báo khi chưa có dữ liệu của deps hiện tại (lần tải lại hỏng: giữ dữ liệu đang hiện)
  return { data: st.data, fresh, err: !fresh && st.errKey === key ? st.err : '', reload: () => setN((k) => k + 1) }
}

export default function SupportPage() {
  const { id } = useParams()
  const tid = Number(id) || null
  const [show, setShow] = useState('open')
  const [q, setQ] = useState('')
  const [query, setQuery] = useState('')
  useEffect(() => {
    const t = setTimeout(() => setQuery(q.trim()), 350)
    return () => clearTimeout(t)
  }, [q])
  const list = usePoll(() => supportApi.threads({ status: show, q: query }), [show, query], LIST_EVERY)

  return (
    <section className="stack">
      <PageHead title="Hỗ trợ" />
      <div className={`sp ${tid ? 'sp-has-chat' : ''}`}>
        <div className="card sp-list">
          <div className="sp-list-head">
            <div className="chips">
              {SHOWS.map(([k, label]) => (
                <button key={k || 'all'} type="button" className={`chip ${show === k ? 'chip-on' : ''}`} onClick={() => setShow(k)}>
                  {label}
                </button>
              ))}
            </div>
            <input className="input" type="search" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Tìm câu hỏi" aria-label="Tìm câu hỏi" />
          </div>
          <ThreadList list={list} tid={tid} />
        </div>
        <div className="card sp-chat">
          {tid ? <Chat key={tid} id={tid} onChange={list.reload} /> : <Empty title="Chọn câu hỏi" />}
        </div>
      </div>
    </section>
  )
}

function ThreadList({ list, tid }) {
  const { data, err, reload } = list
  if (!data || err) return <PageState err={err} retry={reload} />
  if (!data.length) return <Empty title="Chưa có câu hỏi" />
  return (
    <div className="sp-rows">
      {data.map((t) => {
        // câu đang mở: máy chủ vừa đánh dấu đã đọc, danh sách chưa tải lại
        const unread = t.id === tid ? 0 : t.unread
        return (
          <Link key={t.id} to={`/ho-tro/${t.id}`} className={`sp-row ${t.id === tid ? 'on' : ''} ${unread ? 'unread' : ''}`}>
            <span className="sp-row-top">
              <b className="sp-ellipsis">{t.user_name}</b>
              {t.user_role === 'nhathau' && <Pill tone="done">Nhà thầu</Pill>}
              <span className="spacer" />
              <small className="muted nowrap" title={vnTime(t.last_at)}>
                {shortTime(t.last_at)}
              </small>
            </span>
            <span className="sp-row-meta muted">
              {topicLabel(t)}
              {t.house?.code ? ` · ${t.house.code}` : ''}
            </span>
            {t.title && <span className="sp-row-title sp-ellipsis">{t.title}</span>}
            <span className="sp-row-last">
              {/* câu hỏi chưa có tin nào khác: tin cuối chính là tiêu đề, không lặp lại */}
              <span className="muted sp-ellipsis">{t.last_text !== t.title ? t.last_text : ''}</span>
              {unread > 0 && <em className="side-count">{unread}</em>}
              {t.status === 'closed' ? <Pill tone="ok">Đã xong</Pill> : <Pill tone="wait">Đang mở</Pill>}
            </span>
          </Link>
        )
      })}
    </div>
  )
}

/** 1 câu hỏi: đầu chat, tin nhắn, ô soạn tin. onChange: tải lại danh sách (vừa gửi, vừa đóng). */
function Chat({ id, onChange }) {
  const last = useRef(0) // tin mới nhất đã thấy: có tin mới thì đếm lại số chưa xem trên menu
  const { data, fresh, err, reload } = usePoll(
    () =>
      supportApi.thread(id).then((r) => {
        const m = r?.data?.messages
        const top = m?.length ? m[m.length - 1].id : 0
        if (top !== last.current) {
          last.current = top
          refreshSupportUnread()
        }
        return r
      }),
    [id],
    CHAT_EVERY,
  )
  const [act, busy] = useAct(() => (reload(), onChange()))
  const cfg = useCfg()
  if (!fresh || !data) return <PageState err={err} retry={reload} />
  const { thread: t, messages = [] } = data
  const h = t.house
  return (
    <div className="sp-chat-in">
      <div className="sp-chat-head">
        <BackLink to="/ho-tro" className="sp-back btn btn-ghost">
          <Icon name="left" size={16} /> Danh sách
        </BackLink>
        <div className="sp-who">
          <div className="row-wrap">
            <b>{t.user_name}</b>
            {t.user_role === 'nhathau' && <Pill tone="done">Nhà thầu</Pill>}
            {t.user_phone && <span className="muted mono">{t.user_phone}</span>}
            <span className="muted">{topicLabel(t)}</span>
          </div>
          {h && (
            <Link to={`/houses/${h.id}`} className="sp-house">
              <b>{h.code}</b> · {cfg?.statuses?.[h.status]?.label || h.status}
              {h.address ? ` · ${h.address}` : ''} · {h.photos} ảnh
            </Link>
          )}
          {t.rating && (
            <div className="row-wrap">
              <Pill tone={RATING_TONE[t.rating]}>Đánh giá: {RATING[t.rating]}</Pill>
              {t.rating_note && <span className="muted">{t.rating_note}</span>}
            </div>
          )}
        </div>
        {t.status === 'open' ? (
          <Button variant="secondary" loading={busy === 'close'} onClick={() => act('close', () => supportApi.close(id))}>
            <Icon name="check" size={16} /> Đã giải quyết xong
          </Button>
        ) : (
          <Pill tone="ok">Đã xong</Pill>
        )}
      </div>
      <Messages ms={messages} />
      <Composer id={id} onSent={() => (reload(), onChange())} />
    </div>
  )
}

function Messages({ ms }) {
  const box = useRef(null)
  const [full, setFull] = useState(null) // id tin có ảnh đang xem lớn
  const top = ms.length ? ms[ms.length - 1].id : 0
  // có tin mới: cuộn xuống cuối
  useEffect(() => {
    const el = box.current
    if (el) el.scrollTop = el.scrollHeight
  }, [top])
  return (
    <div className="sp-msgs" ref={box}>
      {ms.map((m) =>
        m.sender === 'system' ? (
          <p key={m.id} className="sp-sys muted">
            {m.body}
          </p>
        ) : (
          <div key={m.id} className={`sp-msg sp-${m.sender}`}>
            <small className="muted">
              {m.sender === 'ai' ? 'Trợ lý Vua Thầu' : m.sender_name}
              {' · '}
              <span title={vnTime(m.created_at)}>{shortTime(m.created_at)}</span>
            </small>
            <div className="sp-bubble">
              {m.photo && (
                <button type="button" className="sp-photo" onClick={() => setFull(m.id)} aria-label="Xem ảnh lớn">
                  <AuthImage path={`/support/messages/${m.id}/photo?small=1`} alt="" />
                </button>
              )}
              {m.body && <span className="sp-text">{m.body}</span>}
            </div>
          </div>
        ),
      )}
      {full && <PhotoView id={full} onClose={() => setFull(null)} />}
    </div>
  )
}

/** Ảnh trong tin nhắn, cỡ đầy đủ (khung xem ảnh chung của web). Esc để đóng. */
function PhotoView({ id, onClose }) {
  useEffect(() => {
    const key = (e) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [onClose])
  return (
    <div className="lightbox" role="dialog" aria-modal="true" onClick={onClose}>
      <div className="lightbox-bar" onClick={(e) => e.stopPropagation()}>
        <span className="spacer" />
        <Button variant="ghost" onClick={onClose} aria-label="Đóng">
          <Icon name="x" />
        </Button>
      </div>
      <div className="lightbox-img">
        <AuthImage path={`/support/messages/${id}/photo`} alt="" />
      </div>
    </div>
  )
}

function Composer({ id, onSent }) {
  const [text, setText] = useState('')
  const [photo, setPhoto] = useState(null)
  const [busy, setBusy] = useState(false)
  const file = useRef(null)
  const can = !busy && (text.trim() || photo)
  const send = async () => {
    if (!can) return
    setBusy(true)
    try {
      await supportApi.send(id, text.trim(), photo)
      setText('')
      setPhoto(null)
      onSent()
    } catch (e) {
      toast(e.message)
    } finally {
      setBusy(false)
    }
  }
  return (
    <form
      className="sp-compose"
      onSubmit={(e) => {
        e.preventDefault()
        send()
      }}
    >
      {photo && (
        <span className="sp-file">
          <Icon name="image" size={16} />
          <span className="sp-ellipsis">{photo.name}</span>
          <button type="button" className="sp-x" onClick={() => setPhoto(null)} aria-label="Bỏ ảnh" title="Bỏ ảnh">
            <Icon name="x" size={14} />
          </button>
        </span>
      )}
      <div className="sp-compose-row">
        <input
          ref={file}
          type="file"
          accept="image/jpeg,image/png"
          hidden
          onChange={(e) => {
            const f = e.target.files?.[0]
            e.target.value = ''
            if (!f) return
            if (f.size > 8 << 20) toast('Ảnh quá lớn, tối đa 8MB.')
            else setPhoto(f)
          }}
        />
        <Button variant="ghost" onClick={() => file.current?.click()} aria-label="Đính kèm ảnh" title="Đính kèm ảnh">
          <Icon name="image" />
        </Button>
        <textarea
          className="input"
          rows={2}
          value={text}
          placeholder="Tin nhắn"
          aria-label="Tin nhắn"
          maxLength={4000}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            // Enter gửi, Shift+Enter xuống dòng; đang gõ dấu (bộ gõ tiếng Việt) thì không gửi
            if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault()
              send()
            }
          }}
        />
        <Button type="submit" loading={busy} disabled={!can}>
          Gửi
        </Button>
      </div>
    </form>
  )
}
