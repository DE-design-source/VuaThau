// Nhật ký thi công nhà thầu tự ghi trên app (trang chi tiết nhà thầu, 30/12/2026): mới trước; mỗi lần ghi gồm giờ chụp,
// dự án, mô tả, địa chỉ, ảnh (bấm xem lớn), video cũ. project: chỉ hiện nhật ký của 1 dự án (bấm thẻ dự án tự đăng).
import { forwardRef, useState } from 'react'
import { AuthImage, Lightbox } from '@/components/ui'
import { vnTime } from '@/utils/format'

const ntPath = (m) => `/nt/photos/${m.id}`

function LogMedia({ media }) {
  const [at, setAt] = useState(null)
  const photos = media.filter((m) => m.kind === 'photo')
  const videos = media.filter((m) => m.kind === 'video' && m.src)
  if (!media.length) return null
  return (
    <>
      <div className="photo-grid nt-log-media">
        {photos.map((m, k) => (
          <button key={m.id} type="button" className="photo" onClick={() => setAt(k)} aria-label={`Xem ảnh ${k + 1}`}>
            <AuthImage path={`${ntPath(m)}?size=small`} alt={`Ảnh ${k + 1}`} />
          </button>
        ))}
        {videos.map((m) => (
          <video key={m.id} className="nt-log-video" src={m.src} controls preload="none" />
        ))}
      </div>
      <Lightbox ps={photos} at={at} setAt={setAt} checks={false} info={false} pathOf={ntPath} />
    </>
  )
}

const ContractorLogs = forwardRef(function ContractorLogs({ logs, project, onClear }, ref) {
  const rows = project ? logs.filter((l) => l.project_id === project.id) : logs
  return (
    <>
      <div className="nt-proj-head" ref={ref}>
        <h2>Nhật ký · {rows.length}</h2>
        {project && (
          <button type="button" className="chip chip-on" onClick={onClear}>
            {project.name} ✕
          </button>
        )}
      </div>
      {rows.length ? (
        <div className="card nt-logs">
          {rows.map((l) => (
            <article key={l.id} className="nt-log">
              <div className="nt-log-head">
                <b>{vnTime(l.taken_at)}</b>
                {!project && <span className="muted">{l.project_name}</span>}
              </div>
              {l.note && <p className="nt-log-note">{l.note}</p>}
              {l.address && <small className="muted">{l.address}</small>}
              <LogMedia media={l.media || []} />
            </article>
          ))}
        </div>
      ) : (
        <p className="muted">Chưa có nhật ký.</p>
      )}
    </>
  )
})

export default ContractorLogs
