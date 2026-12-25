// Mọi hồ sơ (/houses): số liệu theo trạng thái, tìm theo mã / địa chỉ / nhà thầu / CTV, lọc ngày, phân trang.
// Bộ lọc nằm trên URL (?status=&q=&ctv=&from=&to=&page=), trùng tham số của GET /houses.
// Menu Thẩm định (/tham-dinh, góp ý 17/12/2026): cùng trang, chỉ công trình đã chấm phiếu (appraised=1): thẩm định viên
// thấy công trình mình chấm, admin thấy của mọi thẩm định viên.
import { useEffect } from 'react'
import { useLocation, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useDraft from '@/hooks/useDraft'
import useCfg from '@/hooks/useCfg'
import useAuth from '@/hooks/useAuth'
import houseApi from '@/api/houseApi'
import { cleanParams } from '@/api/axiosClient'
import { DateRange, Filters, HouseTable, Kpi, LoadErr, PageHead, PageState, Pager, Select } from '@/components/ui'
import { money } from '@/utils/format'

const FILTER_KEYS = ['status', 'q', 'ctv', 'province', 'from', 'to', 'page', 'phieu']

export default function OverviewPage() {
  const [sp, setSp] = useSearchParams()
  const params = Object.fromEntries(FILTER_KEYS.map((k) => [k, sp.get(k) || '']))
  const tab = /^\/tham-dinh(\/|$)/.test(useLocation().pathname)
  const { data: d, err, busy, stale, reload } = usePage(() => houseApi.list(tab ? { ...params, appraised: 1 } : params), [sp.toString(), tab])
  // trang Thẩm định tự làm mới mỗi 1 phút khi đang mở (25/12/2026): admin vừa duyệt là thẩm định viên thấy
  useEffect(() => {
    if (!tab) return
    const t = setInterval(() => !document.hidden && reload(), 60_000)
    return () => clearInterval(t)
  }, [tab, reload])
  const cfg = useCfg()
  const { role } = useAuth()
  // thẩm định viên: máy chủ không gửi tiền, không hiện các số tiền
  const td = role === 'thamdinh'
  const [dr, setDr, dirty] = useDraft({ q: params.q, province: params.province, from: params.from, to: params.to })

  if (!d) return <PageState err={err} retry={reload} />
  // URL là nguồn của bộ lọc. Bộ lọc máy chủ trả (đã chuẩn hoá) chỉ dùng khi dữ liệu ứng với URL hiện tại: đang tải /
  // tải lỗi sau khi đổi bộ lọc thì dữ liệu là của bộ lọc cũ, không được đè lên URL (bấm chip lại về bộ lọc cũ).
  const f = stale ? params : { ...params, ...(d.filter || {}) }
  const go = (chg) => {
    const next = cleanParams({ ...f, page: '', ...chg })
    if (Number(next.page) <= 1) delete next.page
    if (!Number(next.ctv)) delete next.ctv // máy chủ có thể trả ctv: 0 khi không lọc
    delete next.appraised // theo đường dẫn (/tham-dinh), không ghi lên URL
    setSp(Object.fromEntries(Object.entries(next).map(([k, v]) => [k, String(v)])))
  }
  const statuses = cfg?.status_order || Object.keys(cfg?.statuses || d.counts || {})
  const label = (s) => cfg?.statuses?.[s]?.label || s

  return (
    <section className="stack">
      <PageHead
        title={tab ? 'Thẩm định' : 'Công trình'}
        sub={
          tab && f.phieu === 'chua'
            ? 'Công trình chưa có phiếu chấm'
            : tab
            ? td
              ? 'Công trình bạn đã chấm điểm'
              : 'Công trình đã có phiếu chấm của thẩm định viên'
            : td
            ? `${d.ctv_total ?? 0} cộng tác viên`
            : `${d.ctv_total ?? 0} cộng tác viên · Chờ thanh toán ${money(d.owed?.amount)} · ${d.owed?.ready_ctvs ?? d.ready_ctvs ?? 0} CTV đủ điều kiện trả ngay`
        }
      />

      <div className="kpis">
        {statuses.map((s) => (
          <Kpi
            key={s}
            label={label(s)}
            value={d.counts?.[s] ?? 0}
            sub={td ? undefined : s === 'tu_choi' ? 'không trả tiền' : money(d.amounts?.[s])}
            tone={cfg?.statuses?.[s]?.tone}
            hint={
              td
                ? undefined
                : s === 'tu_choi'
                ? 'Hồ sơ bị từ chối không được trả tiền cho CTV.'
                : s === 'da_duyet'
                  ? `Tiền các hồ sơ này (theo bộ lọc), chưa tính khoản cộng / khấu trừ. Tổng chờ thanh toán (mọi CTV còn tài khoản, đã tính khoản cộng / khấu trừ, giống trang Thanh toán CTV): ${money(d.owed?.amount)}.`
                  : undefined
            }
          />
        ))}
      </div>

      <Filters
        q={dr.q}
        onQ={(q) => setDr({ q })}
        placeholder="Tìm mã hồ sơ, địa chỉ, nhà thầu, tên / SĐT CTV"
        onSubmit={() => (dirty ? go({ ...dr, q: dr.q.trim(), page: 1 }) : reload())}
        dirty={dirty}
        busy={busy}
        active={[f.q, f.from || f.to, Number(f.ctv), f.status, f.province].filter(Boolean).length}
        onClear={() => {
          setDr({ q: '', province: '', from: '', to: '' })
          setSp({})
        }}
      >
        <Select
          label="Tỉnh, thành"
          value={dr.province}
          onChange={(province) => setDr({ province })}
          options={[
            { value: '', label: 'Cả nước' },
            ...[...(cfg?.provinces || [])].sort((a, b) => a.name.localeCompare(b.name, 'vi')).map((p) => ({ value: p.code, label: p.name })),
          ]}
        />
        <DateRange label="Ngày" from={dr.from} to={dr.to} onChange={setDr} />
      </Filters>

      {tab && (
        <div className="chips">
          <button type="button" className={`chip ${f.phieu !== 'chua' ? 'chip-on' : ''}`} onClick={() => go({ phieu: '', status: '', page: 1 })}>
            Đã chấm
          </button>
          <button type="button" className={`chip ${f.phieu === 'chua' ? 'chip-on' : ''}`} onClick={() => go({ phieu: 'chua', status: '', page: 1 })}>
            Chưa chấm
          </button>
        </div>
      )}
      <div className="chips">
        <button type="button" className={`chip ${!f.status ? 'chip-on' : ''}`} onClick={() => go({ status: '', page: 1 })}>
          Tất cả
        </button>
        {statuses.map((s) => (
          <button key={s} type="button" className={`chip ${f.status === s ? 'chip-on' : ''}`} onClick={() => go({ status: s, page: 1 })}>
            {label(s)} <b>{d.chips?.[s] || 0}</b>
          </button>
        ))}
      </div>

      {d.ctv_name && <p className="muted">Đang xem hồ sơ của CTV: {d.ctv_name}</p>}
      <div className="card">
        <LoadErr err={err} busy={busy} retry={reload} />
        <p className="muted">{d.found} hồ sơ</p>
        <HouseTable rows={d.rows || []} pay={['admin', 'ketoan', 'kiemduyet'].includes(role)} noMoney={td} />
        <Pager page={d.page} pages={d.pages} onGo={(p) => go({ page: p })} />
      </div>
    </section>
  )
}
