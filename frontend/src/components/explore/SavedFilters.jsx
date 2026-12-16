// Bộ lọc đã lưu (góp ý slide 79, 12/12/2026): sale khỏi phải chọn lại 3–4 ô mỗi ngày. Chip đầu danh sách: bấm là áp
// dụng ngay; "Lưu bộ lọc" đặt tên (vd "Phần thô HCM 7 ngày", "Khu vực phụ trách: Thủ Đức"); admin lưu được bộ mẫu cho sale.
import { useEffect, useRef, useState } from 'react'
import savedFilterApi from '@/api/savedFilterApi'
import Popover from '@/components/ui/Popover'
import { toast } from '@/services/toast'

const PAGE = 'map'

/** query: chuỗi bộ lọc đang bật (URL, không có ?); onApply(query); canShare: admin; any: đang có bộ lọc */
export default function SavedFilters({ query, onApply, canShare = false, any }) {
  const [rows, setRows] = useState(null)
  const [open, setOpen] = useState(false)
  const btn = useRef(null)
  const load = () =>
    savedFilterApi.list(PAGE).then(
      (r) => setRows(r?.data?.rows || []),
      () => setRows([]), // chưa có API / lỗi mạng: chỉ ẩn phần này
    )
  useEffect(() => {
    load()
  }, [])
  if (rows == null) return null
  const del = async (r) => {
    // hỏi lại trước khi xoá (không hoàn tác được); bộ mẫu dùng chung: nói rõ mọi sale cùng mất
    const ask = r.shared
      ? `Xoá bộ lọc mẫu dùng chung “${r.name}”?\n\nĐây là bộ mẫu cho mọi tài khoản sale: xoá xong tất cả sale đều mất bộ lọc này, không hoàn tác được.`
      : `Xoá bộ lọc “${r.name}”? Không hoàn tác được.`
    if (!window.confirm(ask)) return
    try {
      await savedFilterApi.remove(r.id)
      setRows(rows.filter((x) => x.id !== r.id))
      toast(`Đã xoá bộ lọc “${r.name}”`)
    } catch (e) {
      toast(e.message)
    }
  }
  return (
    <div className="sf">
      {rows.length > 0 && <span className="sf-label">Bộ lọc đã lưu:</span>}
      {rows.map((r) => (
        <span key={r.id} className={`sf-chip ${r.query === query ? 'on' : ''} ${r.shared ? 'shared' : ''}`}>
          <button type="button" onClick={() => onApply(r.query)} title={r.shared ? 'Bộ mẫu admin tạo cho sale' : 'Bộ lọc bạn đã lưu'}>
            {r.shared && <b>Mẫu</b>}
            {r.name}
          </button>
          {(r.mine || (r.shared && canShare)) && (
            <button type="button" className="sf-x" aria-label={`Xoá bộ lọc ${r.name}`} title={r.shared ? 'Xoá bộ mẫu dùng chung (hỏi lại trước khi xoá)' : 'Xoá bộ lọc'} onClick={() => del(r)}>
              ✕
            </button>
          )}
        </span>
      ))}
      <button ref={btn} type="button" className="sf-save" disabled={!any} title={any ? 'Lưu các bộ lọc đang bật để lần sau bấm 1 lần' : 'Chọn bộ lọc trước rồi lưu'} onClick={() => setOpen(true)}>
        + Lưu bộ lọc
      </button>
      {open && (
        <Popover anchor={btn} onClose={() => setOpen(false)} title="Lưu bộ lọc" minWidth={300}>
          <SaveForm
            canShare={canShare}
            onSave={async (name, shared) => {
              try {
                const r = await savedFilterApi.create({ page: PAGE, name, query, shared })
                setOpen(false)
                toast(`Đã lưu bộ lọc “${name}”`)
                if (r?.data?.id) setRows([...rows, { ...r.data, mine: true }])
                else load()
              } catch (e) {
                toast(e.message)
              }
            }}
          />
        </Popover>
      )}
    </div>
  )
}

function SaveForm({ canShare, onSave }) {
  const [name, setName] = useState('')
  const [shared, setShared] = useState(false)
  const [busy, setBusy] = useState(false)
  return (
    <form
      className="sf-form"
      onSubmit={async (e) => {
        e.preventDefault()
        if (!name.trim()) return
        setBusy(true)
        await onSave(name.trim(), shared)
        setBusy(false)
      }}
    >
      <label className="field-label" htmlFor="sf-name">
        Tên bộ lọc
      </label>
      <input id="sf-name" className="input" autoFocus maxLength={60} value={name} onChange={(e) => setName(e.target.value)} placeholder="vd Phần thô HCM 7 ngày" />
      {canShare && (
        <label className="sf-share">
          <input type="checkbox" checked={shared} onChange={(e) => setShared(e.target.checked)} /> Bộ mẫu dùng chung cho sale
        </label>
      )}
      <button type="submit" className="btn btn-primary btn-sm" disabled={busy || !name.trim()}>
        {busy ? 'Đang lưu…' : 'Lưu'}
      </button>
    </form>
  )
}
