// Gộp nhà thầu (slide 1 deck Mai, 16/12/2026): 1 nhà thầu bị tách 2 dòng (tên trên biển hiệu CTV chụp khác SĐT đăng ký
// form, vd "HẢI MỘC" từ ảnh CTV và "Hải Mộc" đăng ký). Máy chủ tự khớp tên trùng đúng 1 nhà thầu đăng ký; còn lại
// admin / người kiểm duyệt gộp tay ở đây, và tách ra nếu gộp nhầm.
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import contractorApi from '@/api/contractorApi'
import { Button, Input } from '@/components/ui'
import { fold } from '@/utils/mapLayers'
import { displayCompanyName } from '@/utils/format'

const BY = { ten: 'tự khớp theo tên', tay: 'đã gộp tay' }

export default function ContractorMerge({ d, canEdit, reload }) {
  const nav = useNavigate()
  const [open, setOpen] = useState(false)
  const [q, setQ] = useState(displayCompanyName(d.name) || '')
  const [all, setAll] = useState(null)
  const [busy, setBusy] = useState('')
  const [note, setNote] = useState('')
  const merged = d.merged || []

  const run = async (k, fn) => {
    setBusy(k)
    setNote('')
    try {
      const r = await fn()
      setNote(r?.data?.message || 'Đã lưu.')
      return true
    } catch (e) {
      setNote(e.message)
      return false
    } finally {
      setBusy('')
    }
  }

  const openPanel = async () => {
    setOpen(!open)
    if (all) return
    try {
      const r = await contractorApi.list()
      setAll(r?.data?.rows || [])
    } catch (e) {
      setNote(e.message)
    }
  }

  const fq = fold(q.trim())
  const digits = q.replace(/\D/g, '')
  const hits = (all || [])
    .filter((r) => r.key !== d.key)
    .filter((r) => !fq || fold(r.name).includes(fq) || (digits.length >= 4 && (r.phone || '').replace(/\D/g, '').includes(digits)))
    .slice(0, 8)
  const label = (r) => displayCompanyName(r.name) || r.phone || 'Chưa rõ tên'

  if (!merged.length && (d.registered || !canEdit)) return null
  return (
    <div className="nt-merge">
      {merged.length > 0 && (
        <>
          <small className="muted">Gộp từ ảnh CTV chụp (tên / SĐT trên biển hiệu khác đăng ký)</small>
          <div className="nt-merge-list">
            {merged.map((m) => (
              <div key={m.key} className="nt-merge-item">
                <span>
                  <b>{displayCompanyName(m.name) || m.phone}</b>
                  {m.phone && m.name ? <span className="muted"> · {m.phone}</span> : null}
                  <span className="muted">
                    {' '}
                    · {m.total} công trình · {BY[m.by] || m.by}
                  </span>
                </span>
                {canEdit && (
                  <Button
                    variant="ghost"
                   
                    loading={busy === m.key}
                    onClick={async () => {
                      if (!window.confirm(`Tách "${displayCompanyName(m.name) || m.phone}" ra thành nhà thầu riêng?`)) return
                      if (await run(m.key, () => contractorApi.unmerge(d.key, m.key))) reload()
                    }}
                  >
                    Tách ra
                  </Button>
                )}
              </div>
            ))}
          </div>
        </>
      )}
      {!d.registered && canEdit && (
        <>
          <div>
            <Button variant="secondary" onClick={openPanel}>
              Gộp nhà thầu
            </Button>
          </div>
          {open && (
            <>
              <Input
                label="Gộp nhà thầu này vào (tìm tên hoặc SĐT)"
                value={q}
                onChange={(e) => setQ(e.target.value)}
                placeholder="Tên công ty, SĐT"
              />
              {!all ? (
                <p className="muted">Đang tải danh sách…</p>
              ) : hits.length ? (
                <div className="nt-merge-list">
                  {hits.map((r) => (
                    <div key={r.key} className="nt-merge-item">
                      <span>
                        <b>{label(r)}</b>
                        <span className="muted">
                          {' '}
                          · {r.phone || '—'} · {r.total} công trình · {r.status}
                        </span>
                      </span>
                      <Button
                       
                        loading={busy === r.key}
                        onClick={async () => {
                          if (!window.confirm(`Gộp "${label(d)}" vào "${label(r)}"? Công trình CTV chụp sẽ tính cho "${label(r)}".`)) return
                          if (await run(r.key, () => contractorApi.merge(d.key, r.key))) nav(`/contractors/${encodeURIComponent(r.key)}`)
                        }}
                      >
                        Gộp vào đây
                      </Button>
                    </div>
                  ))}
                </div>
              ) : (
                <p className="muted">Không thấy nhà thầu nào khớp.</p>
              )}
            </>
          )}
        </>
      )}
      {note && <p className="muted">{note}</p>}
    </div>
  )
}
