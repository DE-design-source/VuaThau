// Thẻ công trình (thiết kế 19/11): ảnh 4:3 bo góc (ảnh nhỏ 480px ~20KB, chỉ tải khi cuộn tới), nhãn giai đoạn nổi góc trái,
// nút ghim góc phải (bay tới trên bản đồ); bên dưới: số nhà + đường, khu vực, nhà thầu; dòng cuối: CTV và ngày chụp.
import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { getBlob } from '@/api/axiosClient'
import { displayCompanyName } from '@/utils/format'

// Ảnh đã tải (id ảnh -> URL blob), dùng lại khi lọc / cuộn lại. Tải lỗi (mạng chập chờn): bỏ khỏi bộ nhớ, lần sau tải lại
const cache = new Map()

// path: ảnh khác ảnh hồ sơ CTV (ảnh nhật ký nhà thầu /nt/photos/<id>, bản nhỏ size=small)
function CardImage({ id: pid, path }) {
  const id = path || pid
  const box = useRef(null)
  const [src, setSrc] = useState(() => (id && cache.get(id)?.url) || null)
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    if (!id || src || failed) return
    const node = box.current
    let dead = false
    const load = () => {
      if (!cache.has(id)) {
        const entry = { url: null }
        entry.p = getBlob(path || `/photos/${id}`, { size: path ? 'small' : 'thumb' }).then(
          (b) => (entry.url = URL.createObjectURL(b)),
          () => {
            if (cache.get(id) === entry) cache.delete(id)
            return null
          },
        )
        cache.set(id, entry)
      }
      cache.get(id).p.then((u) => {
        if (dead) return
        if (u) setSrc(u)
        else setFailed(true)
      })
    }
    const io = new IntersectionObserver(
      (es) => {
        if (es.some((e) => e.isIntersecting)) {
          io.disconnect()
          load()
        }
      },
      { rootMargin: '300px' },
    )
    io.observe(node)
    return () => {
      dead = true
      io.disconnect()
    }
  }, [id, path, src, failed])
  const again = (e) => {
    e.preventDefault() // nằm trong link của thẻ: không mở trang chi tiết
    e.stopPropagation()
    setFailed(false)
  }
  return (
    <div ref={box} className="ex-img">
      {src ? (
        <img src={src} alt="" />
      ) : (
        <div className="ex-img-ph">
          {!id ? (
            'Chưa có ảnh'
          ) : failed ? (
            <span>
              Chưa tải được ảnh.{' '}
              <span role="button" tabIndex={0} className="linklike" onClick={again} onKeyDown={(e) => (e.key === 'Enter' || e.key === ' ') && again(e)}>
                Thử lại
              </span>
            </span>
          ) : (
            ''
          )}
        </div>
      )}
    </div>
  )
}

/**
 * p: công trình; to: link trang chi tiết; tag: nhãn trên ảnh (giai đoạn); street / area: địa chỉ tách 2 dòng;
 * contractor; ctv: tên CTV; date: ngày chụp lần cuối; stale: quá hạn cần cập nhật; dist: khoảng cách (lọc quanh vị trí).
 * on: đang rê chuột (từ bản đồ); onHover(id|null); onLocate(): bay tới trên bản đồ (không có: ẩn nút ghim).
 * Khác: xem SiteCard bên dưới (id, img, href, dz, source cho thẻ Dezon).
 */

// Link trong app (to) hoặc ra trang ngoài (href, mở tab mới: công trình Dezon)
function Go({ to, href, className, label, children }) {
  return href ? (
    <a href={href} target="_blank" rel="noreferrer" className={className} aria-label={label}>
      {children}
    </a>
  ) : (
    <Link to={to} className={className} aria-label={label}>
      {children}
    </Link>
  )
}

/** id: khoá thẻ (trùng khoá ghim trên bản đồ); img: ảnh công khai (Dezon) thay cho ảnh hồ sơ cần đăng nhập; dz: thẻ Dezon. */
export default function SiteCard({ p, id = p.id, to, href, img, imgPath, dz, tag, ago, street, area, contractor, line, ctv, source, date, stale, dist, captures, on, onHover, onLocate }) {
  const ini = (ctv || '').trim().split(/\s+/).pop()?.[0]?.toUpperCase()
  return (
    <article className={`ex-card ${on ? 'on' : ''}`} onMouseEnter={() => onHover?.(id)} onMouseLeave={() => onHover?.(null)}>
      <div className="ex-media">
        <Go to={to} href={href} label={street}>
          {img ? (
            <div className="ex-img">
              <img src={img} alt="" loading="lazy" referrerPolicy="no-referrer" onError={(e) => (e.currentTarget.style.visibility = 'hidden')} />
            </div>
          ) : (
            <CardImage id={p.cover_id} path={imgPath} />
          )}
        </Go>
        {/* góp ý 23/11/2026: nhãn thời gian (Hôm nay, Hôm qua...) góc trên trái, giai đoạn góc dưới trái */}
        {ago && <span className="ex-ago">{ago}</span>}
        {/* hồ sơ chưa duyệt nhưng đã lên bản đồ: gắn nhãn để phân biệt (góp ý 01/12/2026) */}
        {p?.status === 'cho_duyet' && <span className="ex-wait">Chờ duyệt</span>}
        {tag && <span className={`ex-badge ex-stage ${dz ? 'dz' : ''}`}>{tag}</span>}
        {/* góp ý #56: các lần chụp cùng 1 công trình gộp thành 1 thẻ */}
        {captures > 1 && (
          <span className="ex-count" title={`${captures} hồ sơ chụp cùng công trình này, thẻ mở lần chụp gần nhất`}>
            {captures} lần chụp
          </span>
        )}
        {onLocate && (
          <button type="button" className="ex-gmap" onClick={onLocate} title="Xem trên bản đồ" aria-label="Xem trên bản đồ">
            <svg viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
              <path d="M8 1a5 5 0 0 0-5 5c0 3.6 5 9 5 9s5-5.4 5-9a5 5 0 0 0-5-5zm0 7a2 2 0 1 1 0-4 2 2 0 0 1 0 4z" fill="currentColor" />
            </svg>
          </button>
        )}
      </div>
      <Go to={to} href={href} className="ex-info">
        <div className="ex-title">{street}</div>
        {(area || dist) && (
          <div className="ex-line">
            {area}
            {dist && <b className="ex-dist"> · cách {dist}</b>}
          </div>
        )}
        {contractor && <div className="ex-line ex-ct">{displayCompanyName(contractor)}</div>}
        {/* line: dòng chữ giữ nguyên (không viết hoa kiểu tên công ty) */}
        {line && <div className="ex-line ex-ct">{line}</div>}
      </Go>
      <div className="ex-foot">
        {source ? (
          <span className="ex-ctv">{source}</span>
        ) : ctv ? (
          <span className="ex-ctv">
            <i>{ini || '?'}</i>
            <span>
              CTV <b>{ctv}</b>
            </span>
          </span>
        ) : (
          <span />
        )}
        {date && (
          <span className={stale ? 'ex-stale' : ''} title={stale ? 'Quá hạn, cần chụp cập nhật' : 'Chụp lần cuối'}>
            {date}
          </span>
        )}
      </div>
    </article>
  )
}
