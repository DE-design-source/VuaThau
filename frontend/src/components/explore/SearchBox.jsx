// Ô tìm trang Bản đồ (góp ý slide 97, 12/12/2026): trước đây ô làm 2 việc mà không báo (gõ là lọc theo chữ,
// phải Enter mới hiện gợi ý, chọn "Địa điểm" lại đổi sang lọc bán kính), gợi ý đè lên bản đồ và lặp mục.
// Giờ: gõ tới đâu gợi ý hiện ngay dưới ô, ghi rõ từng cách lọc:
//   "Lọc theo chữ" (đếm số công trình khớp) · "Lọc quanh địa điểm" (bán kính) · tìm gần đây; gộp mục trùng.
import { useEffect, useRef, useState } from 'react'
import mapApi from '@/api/mapApi'
import { Icon } from '@/components/ui'
import { fold } from '@/utils/mapLayers'
import { distText } from '@/utils/format'
import { noteSearch, recentSearches } from '@/utils/mapFilter'

const POINT_Q = /goo\.gl|google\.[a-z.]+\/maps|^\s*\(?-?\d{1,2}\.\d+\s*[,;\s]\s*-?\d{1,3}\.\d+/i // toạ độ / link Google Maps
const WAIT_MS = 350

/** Bỏ gợi ý trùng: cùng tên (không dấu) hoặc cùng chỗ (~20 m) */
function dedupe(xs) {
  const out = []
  for (const x of xs) {
    const n = fold(x.name)
    if (out.some((y) => fold(y.name) === n || (Math.abs(y.lat - x.lat) < 2e-4 && Math.abs(y.lng - x.lng) < 2e-4 && fold(y.sub || '') === fold(x.sub || '')))) continue
    out.push(x)
  }
  return out
}

/**
 * text: chữ trong ô; onText(chữ): gõ (lọc theo chữ ngay); count(chữ): số công trình khớp chữ;
 * place: địa điểm đang lọc quanh ({ name, lat, lng }) | null; radius (m); onPlace(p | null); hint: chữ gợi ý.
 */
export default function SearchBox({ text, onText, count, place, radius, onPlace, hint }) {
  const [open, setOpen] = useState(false)
  const [hits, setHits] = useState(null) // { q, sites, places } | null
  const [busy, setBusy] = useState(false)
  const [at, setAt] = useState(-1)
  const [retry, setRetry] = useState(0) // tăng khi người dùng muốn tra lại sau lần lỗi mạng
  const wrap = useRef(null)
  const seq = useRef(0)
  const s = text.trim()

  // tra địa điểm khi ngừng gõ (từ 3 ký tự). Lần trước lỗi mạng: không nhớ lỗi, mở lại ô / Enter / bấm Thử lại là tra lại
  useEffect(() => {
    if (!open || s.length < 3 || (hits?.q === s && !(hits.err && hits.at !== retry))) return
    const n = ++seq.current
    const t = setTimeout(async () => {
      setBusy(true)
      try {
        const d = (await mapApi.searchPlace(s))?.data || {}
        if (n !== seq.current) return
        const sites = (d.sites || []).map((x) => ({ name: x.contractor || x.address || `Công trình #${x.id}`, sub: x.contractor ? x.address : '', lat: x.lat, lng: x.lng, site: true }))
        setHits({ q: s, sites: dedupe(sites), places: dedupe((d.places || []).map((p) => ({ name: p.name, lat: p.lat, lng: p.lng }))) })
      } catch {
        if (n === seq.current) setHits({ q: s, sites: [], places: [], err: true, at: retry })
      } finally {
        if (n === seq.current) setBusy(false)
      }
    }, WAIT_MS)
    return () => clearTimeout(t)
  }, [s, open, hits?.q, retry]) // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!open) return
    const down = (e) => !wrap.current?.contains(e.target) && setOpen(false)
    document.addEventListener('mousedown', down)
    return () => document.removeEventListener('mousedown', down)
  }, [open])

  const cur = hits?.q === s ? hits : null
  const again = () => cur?.err && setRetry((n) => n + 1)
  const recent = !s ? recentSearches() : []
  const items = []
  if (s && !POINT_Q.test(s)) items.push({ kind: 'text', text: s })
  for (const x of cur?.sites || []) items.push({ kind: 'place', ...x })
  for (const x of cur?.places || []) items.push({ kind: 'place', ...x })
  for (const r of recent) items.push({ ...r, recent: true })

  const pickText = (t) => {
    onPlace(null)
    onText(t)
    noteSearch({ kind: 'text', text: t })
    setOpen(false)
  }
  const pickPlace = (p) => {
    onText('')
    onPlace({ name: p.name, lat: p.lat, lng: p.lng })
    noteSearch({ kind: 'place', text: p.name, lat: p.lat, lng: p.lng })
    setOpen(false)
  }
  const pick = (it) => (it.kind === 'text' ? pickText(it.text) : it.lat != null ? pickPlace({ name: it.text || it.name, lat: it.lat, lng: it.lng }) : pickText(it.text))

  const submit = () => {
    if (at >= 0 && items[at]) return pick(items[at])
    if (POINT_Q.test(s)) {
      // toạ độ / link Google Maps: lấy luôn kết quả đầu; lần trước lỗi mạng thì tra lại
      const first = cur?.sites[0] || cur?.places[0]
      if (first) pickPlace(first)
      else {
        again()
        setOpen(true)
      }
      return
    }
    if (s) pickText(s)
    else setOpen(false)
  }

  let n = -1
  const opt = (it, body) => {
    n++
    const i = n
    return (
      <li key={`${it.kind}${i}`} role="option" aria-selected={i === at} className={`sb-opt ${i === at ? 'at' : ''}`} onMouseDown={(e) => e.preventDefault()} onMouseMove={() => i !== at && setAt(i)} onClick={() => pick(it)}>
        {body}
      </li>
    )
  }
  const textItem = items.find((x) => x.kind === 'text')
  const placeItems = items.filter((x) => x.kind === 'place' && !x.recent)
  const recentItems = items.filter((x) => x.recent)

  return (
    <div className="sb" ref={wrap}>
      <label className="ex-seg ex-seg-addr">
        <span>Tìm kiếm</span>
        <input
          value={place && !text ? place.name : text}
          onChange={(e) => {
            if (place) onPlace(null) // gõ chữ mới: bỏ lọc quanh địa điểm, về lọc theo chữ
            onText(e.target.value)
            setOpen(true)
            setAt(-1)
          }}
          onFocus={() => {
            again()
            setOpen(true)
          }}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
              e.preventDefault()
              setOpen(true)
              const k = items.length
              // -1: chưa chọn dòng nào (Enter = lọc theo chữ đang gõ)
              if (k) setAt(e.key === 'ArrowDown' ? (at + 1 >= k ? -1 : at + 1) : at - 1 < -1 ? k - 1 : at - 1)
            } else if (e.key === 'Enter') {
              e.preventDefault()
              submit()
            } else if (e.key === 'Escape') setOpen(false)
          }}
          placeholder={hint || 'Địa chỉ, công ty, nhà thầu, CTV, SĐT, phường, toạ độ / link Google Maps…'}
          aria-label="Tìm công trình hoặc địa điểm"
          role="combobox"
          aria-expanded={open}
          aria-autocomplete="list"
        />
      </label>
      {(text || place) && (
        <button type="button" className="sb-x" aria-label="Xoá ô tìm" onClick={() => (onPlace(null), onText(''))}>
          ✕
        </button>
      )}
      {open && (items.length > 0 || busy || (s.length >= 3 && cur)) && (
        <ul className="sb-pop" role="listbox">
          {textItem && (
            <>
              <li className="sb-group">Lọc theo chữ</li>
              {opt(
                textItem,
                <>
                  <Icon name="search" size={16} />
                  <span className="sb-main">
                    Công trình có chữ “<b>{textItem.text}</b>”
                    <small>địa chỉ, nhà thầu, CTV, mã hồ sơ, phường</small>
                  </span>
                  <span className="sb-n">{count(textItem.text)}</span>
                </>,
              )}
            </>
          )}
          {(placeItems.length > 0 || busy || (cur && s.length >= 3)) && <li className="sb-group">Lọc quanh địa điểm · trong {distText(radius || 1000)}</li>}
          {busy && !placeItems.length && <li className="sb-note">Đang tìm địa điểm…</li>}
          {cur && !busy && !placeItems.length && <li className="sb-note">{cur.err ? (
                <>
                  Chưa tra được địa điểm (lỗi mạng).{' '}
                  <button type="button" className="linklike" onMouseDown={(e) => e.preventDefault()} onClick={again}>
                    Thử lại
                  </button>
                </>
              ) : 'Không thấy địa điểm. Ghi rõ số nhà, đường, phường; hoặc dán toạ độ / link Google Maps.'}</li>}
          {placeItems.map((p) =>
            opt(
              p,
              <>
                <svg className="sb-ico" viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">
                  <path d="M12 2a7 7 0 0 0-7 7c0 5 7 13 7 13s7-8 7-13a7 7 0 0 0-7-7zm0 9.5A2.5 2.5 0 1 1 12 6.5a2.5 2.5 0 0 1 0 5z" fill="currentColor" />
                </svg>
                <span className="sb-main">
                  {p.name}
                  {(p.sub || p.site) && <small>{p.site ? `Công trình trong hệ thống${p.sub ? ' · ' + p.sub : ''}` : p.sub}</small>}
                </span>
              </>,
            ),
          )}
          {recentItems.length > 0 && <li className="sb-group">Tìm gần đây</li>}
          {recentItems.map((r) =>
            opt(
              r,
              <>
                <svg className="sb-ico" viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">
                  <path d="M12 4a8 8 0 1 0 8 8h-2a6 6 0 1 1-1.8-4.3L14 10h6V4l-2.4 2.4A8 8 0 0 0 12 4zm-1 4v5l4 2.4.8-1.3-3.3-2V8z" fill="currentColor" />
                </svg>
                <span className="sb-main">
                  {r.text}
                  <small>{r.kind === 'place' ? 'Lọc quanh địa điểm' : 'Lọc theo chữ'}</small>
                </span>
              </>,
            ),
          )}
        </ul>
      )}
    </div>
  )
}
