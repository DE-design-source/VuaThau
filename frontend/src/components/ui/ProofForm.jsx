// Mã giao dịch + ảnh UNC (slide Mai 19/12/2026 mục 9): kéo thả hoặc bấm chọn ảnh. Cả 2 ô đều không bắt buộc.
import { useEffect, useMemo, useRef, useState } from 'react'
import Button from './Button'
import './chiTra.css'

/** Ô kéo thả ảnh chụp màn hình chuyển khoản. */
export function ProofDrop({ file, onFile }) {
  const pick = useRef(null)
  const [over, setOver] = useState(false)
  const src = useMemo(() => (file ? URL.createObjectURL(file) : ''), [file])
  useEffect(() => () => src && URL.revokeObjectURL(src), [src])
  const take = (f) => f?.type.startsWith('image/') && onFile(f)
  return (
    <div className="field">
      <span>Ảnh uỷ nhiệm chi / biên lai (khuyến nghị)</span>
      <input ref={pick} type="file" accept="image/*" hidden onChange={(e) => { take(e.target.files?.[0]); e.target.value = '' }} />
      <button
        type="button"
        className={`proof-drop ${over ? 'over' : ''}`}
        onClick={() => pick.current?.click()}
        onDragOver={(e) => { e.preventDefault(); setOver(true) }}
        onDragLeave={() => setOver(false)}
        onDrop={(e) => { e.preventDefault(); setOver(false); take(e.dataTransfer.files?.[0]) }}
      >
        {src ? <img src={src} alt={file?.name || ''} className="proof-img" /> : 'Kéo thả ảnh chụp màn hình chuyển khoản'}
      </button>
    </div>
  )
}

export default function ProofForm({ title, initialRef = '', busy, onSubmit, needOne }) {
  const [ref, setRef] = useState(initialRef)
  const [file, setFile] = useState(null)
  return (
    <form className="proof" onSubmit={(e) => { e.preventDefault(); onSubmit({ ref: ref.trim(), file }) }}>
      {title && <strong>{title}</strong>}
      <label className="field">
        <span>Mã giao dịch ngân hàng</span>
        <input className="input" value={ref} onChange={(e) => setRef(e.target.value)} />
      </label>
      <ProofDrop file={file} onFile={setFile} />
      <div>
        <Button type="submit" loading={busy} disabled={needOne && ref.trim() === initialRef && !file}>
          Xác nhận
        </Button>
      </div>
    </form>
  )
}
