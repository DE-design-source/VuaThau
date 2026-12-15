// Bản đồ công trình (/map, admin + kế toán), kiểu Airbnb: thanh tìm (ô tìm | Tỉnh thành) + Bộ lọc (CTV, trạng thái, ngày...),
// tab Công trình | Cộng tác viên, bảng Lớp bản đồ (layout 21/11/2026).
// lưới thẻ công trình có ảnh bên trái, bản đồ nhãn mã hồ sơ bên phải. Nút Bộ lọc: cập nhật theo thời gian thực,
// lọc theo lịch sử (từ ngày - đến ngày). Cuối danh sách: số liệu + thống kê theo CTV.
import { useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useCfg from '@/hooks/useCfg'
import mapApi from '@/api/mapApi'
import dezonApi from '@/api/dezonApi'
import Explorer from '@/components/explore/Explorer'
import { cardProps, gmapBtn, siteGmap, siteTip } from '@/utils/siteTip'
import { Button, DateRange, Kpi, PageState, Pill, Select } from '@/components/ui'
import { displayCompanyName, isStale, vnDate } from '@/utils/format'

const LIVE_MS = 15000 // thời gian thực: tự tải lại mỗi 15 giây

export default function MapPage() {
  const [sp, setSp] = useSearchParams()
  const cur = {
    ctv: sp.get('ctv') || '',
    contractor: sp.get('contractor') || '', // khoá nhà thầu (nút "Xem bản đồ" ở trang Nhà thầu)
    status: sp.get('status') || '',
    from: sp.get('from') || '',
    to: sp.get('to') || '',
    province: sp.get('province') || '',
  }
  const curKey = JSON.stringify(cur)
  const { data: d, err, busy, stale: oldData, reload } = usePage(() => mapApi.get(cur), [cur.ctv, cur.contractor, cur.status, cur.from, cur.to, cur.province])
  const dz = usePage(() => dezonApi.projects({ province: cur.province }), [cur.province]) // lỗi: bỏ qua, chỉ thiếu lớp Dezon
  const cfg = useCfg()
  // Cập nhật theo thời gian thực: tự tải lại mỗi LIVE_MS, đánh dấu công trình mới xuất hiện
  const [live, setLive] = useState(false)
  const [liveAt, setLiveAt] = useState(null)
  const [fresh, setFresh] = useState(() => new Set())
  const known = useRef(null) // { key: bộ lọc, ids }: chỉ so với lần tải trước của CÙNG bộ lọc
  useEffect(() => {
    if (!live) return
    const t = setInterval(() => !document.hidden && reload(), LIVE_MS)
    return () => clearInterval(t)
  }, [live, reload])
  useEffect(() => {
    if (!d || oldData) return
    const ids = new Set((d.points || []).map((p) => p.id))
    const old = known.current?.key === curKey ? known.current.ids : null
    if (!old) setFresh((s) => (s.size ? new Set() : s)) // đổi bộ lọc: công trình của bộ lọc mới không phải "mới xuất hiện"
    else if (live) {
      const added = [...ids].filter((id) => !old.has(id))
      if (added.length) setFresh((s) => new Set([...s, ...added]))
    }
    if (live) setLiveAt(new Date())
    known.current = { key: curKey, ids }
  }, [d, live, oldData, curKey])
  const set = (patch) => {
    const next = { ...cur, ...patch }
    setSp(Object.fromEntries(Object.entries(next).filter(([, v]) => v)))
  }
  const toggleLive = () => {
    if (live) {
      setLive(false)
      setFresh(new Set())
      return
    }
    setLive(true)
    setLiveAt(new Date())
    if (cur.to) set({ to: '' }) // xem tới hiện tại
  }
  if (!d) return <PageState err={err} retry={reload} />
  const points = d.points || []
  const noPos = d.no_pos || []
  const ctvs = d.ctvs || []
  const provinces = d.provinces || []
  const statuses = cfg?.statuses || {}
  const name = Object.fromEntries(provinces.map((p) => [p.code, p.name]))
  const days = d.dup_days
  // đang xem riêng 1 CTV / 1 nhà thầu: nhãn có nút bỏ lọc trên danh sách
  const scopes = [
    cur.contractor && { key: 'contractor', id: cur.contractor, label: 'Nhà thầu', name: (!busy && displayCompanyName(d.contractor_name)) || 'đang chọn', onClear: () => set({ contractor: '' }) },
    cur.ctv && {
      key: 'ctv',
      id: cur.ctv,
      label: 'CTV',
      name: (d.ctv_pins || []).find((c) => String(c.id) === cur.ctv)?.name || ctvs.find((c) => String(c.id) === cur.ctv)?.name || 'đang chọn',
      onClear: () => set({ ctv: '' }),
    },
  ].filter(Boolean)

  const sel = (label, value, onChange, options) => (
    <Select label={label} value={value} onChange={onChange} options={options} />
  )
  const filterPanel = (
    <div className="ex-panel">
      <div>
        <b>Lọc công trình</b>
        {sel('Cộng tác viên', cur.ctv, (v) => set({ ctv: v }), [{ value: '', label: 'Tất cả' }, ...ctvs.map((c) => ({ value: String(c.id), label: `${c.name} (${c.on_map})` }))])}
        {sel('Trạng thái hồ sơ', cur.status, (v) => set({ status: v }), [
          { value: '', label: 'Tất cả' },
          ...Object.entries(statuses)
            .filter(([k]) => k !== 'nhap' && k !== 'tu_choi') // hồ sơ bị từ chối không lên bản đồ (góp ý #77)
            .map(([k, st]) => ({ value: k, label: st.label })),
        ])}
      </div>
      <div>
        <b>Cập nhật theo thời gian thực</b>
        <p className="muted">Tự tải lại mỗi {LIVE_MS / 1000} giây; công trình mới có nhãn đỏ.</p>
        <button type="button" className={`btn btn-live ${live ? 'on' : ''}`} onClick={toggleLive} aria-pressed={live}>
          {live ? (
            <span className="live">
              <i /> Đang cập nhật · bấm để tắt
            </span>
          ) : (
            'Bật cập nhật theo thời gian thực'
          )}
        </button>
        {live && (
          <small className="muted d-block">
            {liveAt ? `Lần cuối ${liveAt.toLocaleTimeString('vi-VN')}` : ''}
            {fresh.size > 0 && <b className="text-bad"> · {fresh.size} công trình mới</b>}
          </small>
        )}
      </div>
      <div>
        <b>Lọc theo lịch sử</b>
        <DateRange
          label="Khoảng ngày"
          from={cur.from}
          to={cur.to}
          onChange={(v) => {
            if (v.to) setLive(false) // xem quá khứ: tắt thời gian thực
            set(v)
          }}
        />
      </div>
      {Object.values(cur).some(Boolean) && (
        <Button variant="ghost" type="button" onClick={() => setSp({})}>
          Bỏ mọi bộ lọc
        </Button>
      )}
    </div>
  )

  return (
    <Explorer
      points={points}
      noPos={noPos}
      scopes={scopes}
      provinces={provinces}
      staleDays={days}
      busy={busy}
      fresh={fresh}
      dezon={cur.ctv || cur.contractor || cur.status || cur.from || cur.to ? undefined : dz.data?.rows} // Dezon không thuộc bộ lọc CTV / nhà thầu / trạng thái / ngày
      fitKey={`${cur.ctv}|${cur.contractor}|${cur.status}|${cur.from}|${cur.to}|${cur.province}`}
      selectedProvince={cur.province}
      onProvince={(code) => set({ province: code === cur.province ? '' : code })}
      filterPanel={filterPanel}
      filterCount={[cur.from, cur.to, live, cur.ctv, cur.contractor, cur.status].filter(Boolean).length}
      ctvPins={d.ctv_pins || []}
      customers={d.customers || []}
      selects={[
        {
          key: 'province',
          label: 'Tỉnh thành',
          value: cur.province,
          onChange: (v) => set({ province: v }),
          options: [
            { value: '', label: 'Cả nước' },
            ...[...provinces].sort((a, b) => a.name.localeCompare(b.name, 'vi')).map((p) => ({ value: p.code, label: `${p.name} (${p.total + p.dezon})` })),
          ],
        },
      ]}
      pop={(p) =>
        siteTip(p, { staleDays: days, prov: name[p.province], status: statuses[p.status]?.label, ctvLink: true, ntLink: true }) +
        `<div class="site-pop-actions"><a href="/houses/${p.id}" data-to="/houses/${p.id}">Mở hồ sơ</a>` +
        `${gmapBtn(siteGmap(p))}</div>`
      }
      card={(p) => cardProps(p, { to: `/houses/${p.id}`, prov: name[p.province], staleDays: days, fresh })}
      footer={({ sites, dezon, total }) => {
        // Mọi số dưới đây đếm từ đúng danh sách đang hiện (tab Công trình, sau ô tìm + ô lọc), góp ý 01/12/2026:
        // trước đây ô số liệu lấy số toàn hệ thống / số hồ sơ nên lệch với tab và không đổi khi tìm.
        const stale = sites.filter((p) => isStale(p.last_at || p.at, days)).length
        const byCtv = new Map()
        for (const p of sites) {
          if (!p.ctv_id) continue
          const r = byCtv.get(p.ctv_id) || { id: p.ctv_id, name: p.ctv_name, total: 0, recent: 0 }
          r.total++
          if (!isStale(p.last_at || p.at, days)) r.recent++
          byCtv.set(p.ctv_id, r)
        }
        const info = new Map(ctvs.map((c) => [c.id, c]))
        const rowsCtv = [...byCtv.values()]
          .map((r) => ({ ...info.get(r.id), ...r, name: info.get(r.id)?.name || r.name }))
          .sort((a, b) => b.total - a.total || (a.name || '').localeCompare(b.name || '', 'vi'))
        const dups = rowsCtv.reduce((n, c) => n + (c.dups || 0), 0)
        const provN = new Set(sites.map((p) => p.province).filter(Boolean)).size
        const noPosN = sites.filter((p) => p.lat == null).length
        return (
        <>
          <div className="kpis ex-kpis">
            <Kpi
              label="Công trình"
              value={total}
              sub={[dezon && `${dezon} Dezon`, noPosN && `${noPosN} chưa có vị trí`].filter(Boolean).join(' · ') || 'đang hiện trong danh sách'}
              hint="Số công trình đang hiện ở tab Công trình (theo ô tìm và bộ lọc), gồm cả công trình Dezon chưa CTV nào chụp."
            />
            <Kpi label="Cần cập nhật" value={stale} sub={`quá ${days} ngày`} hint={`Công trình CTV chụp lần cuối đã quá ${days} ngày (ghim xanh lá).`} />
            <Kpi label={`Chụp trong ${days} ngày`} value={sites.length - stale} sub="chưa tới lúc chụp lại" hint={`Công trình có lần chụp gần nhất trong ${days} ngày qua (ghim vàng).`} />
            <Kpi label="Tỉnh, thành có công trình" value={`${provN}/34`} hint="Số tỉnh, thành (34 tỉnh từ 1/7/2025) có ít nhất 1 công trình CTV chụp trong danh sách đang hiện." />
            <Kpi label="CTV đã chụp" value={rowsCtv.length} hint="Số cộng tác viên có công trình trong danh sách đang hiện (bằng số dòng của Thống kê theo cộng tác viên)." />
            <Kpi
              label="Bị chặn vì chụp trùng"
              value={dups}
              tone={dups ? 'bad' : undefined}
              sub="của các CTV trên"
              hint="Tổng hồ sơ bị từ chối vì trùng công trình đã có, của các CTV đang hiện (tính mọi thời gian)."
            />
          </div>
          {rowsCtv.length > 0 && (
            <details className="card ex-stats">
              <summary>Thống kê theo cộng tác viên ({rowsCtv.length})</summary>
              <div className="table-wrap">
                <table className="table">
                  <thead>
                    <tr>
                      <th>CTV</th>
                      <th className="num">Công trình</th>
                      <th className="num">{days} ngày</th>
                      <th className="num">Trùng</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rowsCtv.map((c) => (
                      <tr
                        key={c.id}
                        className={String(c.id) === cur.ctv ? 'row-active' : ''}
                        onClick={() => set({ ctv: String(c.id) === cur.ctv ? '' : String(c.id) })}
                        style={{ cursor: 'pointer' }}
                      >
                        <td>
                          <strong className="ctv-name">{c.name}</strong> {c.inbox > 0 && <Pill tone="wait">Messenger {c.inbox}</Pill>}
                          <small className="muted d-block mono">
                            {c.phone}
                            {c.last ? ` · ${vnDate(c.last)}` : ''}
                          </small>
                        </td>
                        <td className="num">
                          <strong>{c.total}</strong>
                        </td>
                        <td className="num">{c.recent}</td>
                        <td className="num">{c.dups ? <span className="text-bad">{c.dups}</span> : '—'}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </details>
          )}
        </>
        )
      }}
    />
  )
}
