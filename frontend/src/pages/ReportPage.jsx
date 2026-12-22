// Báo cáo (/reports): tiền đã chi theo ngày / tuần / tháng, theo CTV, luồng hồ sơ, CTV mới; xuất Excel chi tiết.
// Khoảng chưa chi khoản nào: 2 bảng chuyển sang số hồ sơ gửi / duyệt / trả lại / từ chối (flow_periods, flow_per_ctv).
// Bộ lọc trên URL (?from=&to=&group=day|week|month), trùng tham số của GET /reports.
import { Link, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import reportApi from '@/api/reportApi'
import { toast } from '@/services/toast'
import { BarChart, Button, DateRange, Empty, Kpi, PageHead, PageState, PieChart, TestToggle } from '@/components/ui'
import { money } from '@/utils/format'
import { saveBlob } from '@/utils/download'

// [khoá, nhãn ô số, tông, giải thích khi rê chuột, tên cột ngắn]
const FLOW = [
  [
    'submitted',
    'CTV gửi duyệt',
    'wait',
    'Số hồ sơ CTV gửi trong khoảng này: bấm Gửi duyệt trên app hoặc gửi qua Messenger (fanpage). Mỗi hồ sơ tính 1 lần, kể cả gửi lại sau khi sửa.',
    'Gửi',
  ],
  [
    'approved',
    'Admin duyệt',
    'ok',
    'Số hồ sơ admin duyệt trong khoảng này, tính theo ngày duyệt. Gồm cả hồ sơ CTV gửi từ trước khoảng này, nên có thể lớn hơn số CTV gửi duyệt.',
    'Duyệt',
  ],
  ['returned', 'Trả lại', 'warn', 'Số hồ sơ admin trả lại cho CTV sửa trong khoảng này, tính theo ngày trả lại.', 'Trả lại'],
  [
    'rejected',
    'Từ chối',
    'bad',
    'Số hồ sơ bị từ chối trong khoảng này, tính theo ngày từ chối: admin từ chối và hệ thống tự từ chối vì trùng công trình (cả hồ sơ gửi từ trước khoảng này). Hồ sơ từ chối không được trả tiền.',
    'Từ chối',
  ],
]

const MAX_FLOW_CTV = 30

/** Bảng số hồ sơ theo luồng duyệt (dùng khi khoảng này chưa chi khoản nào). */
function FlowTable({ head, rows, cell }) {
  return (
    <div className="table-wrap">
      <table className="table">
        <thead>
          <tr>
            <th>{head}</th>
            {FLOW.map(([k, , , hint, short]) => (
              <th key={k} className="num" title={hint}>
                {short}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.key ?? r.ctv_id ?? r.name}>
              <td>{cell(r)}</td>
              {FLOW.map(([k]) => (
                <td key={k} className="num">
                  {r[k] || 0}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

const GROUP = { day: 'Ngày', week: 'Tuần', month: 'Tháng' }

const dm = (t) => `${String(t.getUTCDate()).padStart(2, '0')}/${String(t.getUTCMonth() + 1).padStart(2, '0')}`

/** Nhãn nhóm thời gian từ khoá của API: "2026-12-11" → "11/12/2026", "2026-W50" → "Tuần 50 (07/12 – 13/12/2026)", "2026-12" → "Tháng 12/2026". */
function periodLabel(key = '') {
  let m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(key)
  if (m) return `${m[3]}/${m[2]}/${m[1]}`
  m = /^(\d{4})-W(\d{2})$/.exec(key)
  if (m) {
    const jan4 = new Date(Date.UTC(+m[1], 0, 4))
    const mon = new Date(jan4.getTime() - (((jan4.getUTCDay() + 6) % 7) - (+m[2] - 1) * 7) * 864e5)
    const sun = new Date(mon.getTime() + 6 * 864e5)
    return `Tuần ${+m[2]} (${dm(mon)} – ${dm(sun)}/${sun.getUTCFullYear()})`
  }
  m = /^(\d{4})-(\d{2})$/.exec(key)
  if (m) return `Tháng ${m[2]}/${m[1]}`
  return key
}

const TONE_COLOR = { wait: 'var(--tone-wait)', ok: 'var(--tone-ok)', warn: 'var(--tone-warn)', bad: 'var(--tone-bad)' }
const MAX_FILL_DAYS = 92
const TOP_CTV = 10

/** Nhãn ngắn trên trục biểu đồ: "2026-12-11" → "11/12", "2026-W50" → "Tuần 50", "2026-12" → "12/2026". */
function shortLabel(key = '') {
  let m = /^\d{4}-(\d{2})-(\d{2})$/.exec(key)
  if (m) return `${m[2]}/${m[1]}`
  m = /^\d{4}-W(\d{2})$/.exec(key)
  if (m) return `Tuần ${+m[1]}`
  m = /^(\d{4})-(\d{2})$/.exec(key)
  if (m) return `${m[2]}/${m[1]}`
  return key
}

/** Các mốc trên trục: theo ngày thì đủ mọi ngày from..to (ngày không có số = 0), còn lại là các khoá có số liệu; cũ trước. */
function axisKeys(group, from, to, keys) {
  const all = [...new Set(keys)].sort()
  if (group !== 'day' || !/^\d{4}-\d{2}-\d{2}$/.test(from) || !/^\d{4}-\d{2}-\d{2}$/.test(to)) return all
  const a = Date.parse(`${from}T00:00:00Z`)
  const b = Date.parse(`${to}T00:00:00Z`)
  if (!(b >= a) || (b - a) / 864e5 > MAX_FILL_DAYS) return all
  const out = []
  for (let t = a; t <= b; t += 864e5) out.push(new Date(t).toISOString().slice(0, 10))
  return out
}

/** Biểu đồ từ chính số liệu trang: tiền / hồ sơ theo kỳ, top CTV, tỷ lệ luồng duyệt. */
function ReportCharts({ d, group, groupWord }) {
  const periods = d.periods || []
  const flowPeriods = d.flow_periods || []
  const keys = axisKeys(group, d.from, d.to, [...periods, ...flowPeriods].map((p) => p.key))
  const byKey = (rows) => Object.fromEntries(rows.map((r) => [r.key, r]))
  const pk = byKey(periods)
  const fk = byKey(flowPeriods)
  const labels = keys.map(shortLabel)
  const tips = keys.map(periodLabel)
  const flowSum = FLOW.reduce((a, [k]) => a + (d.flow?.[k] || 0), 0)

  const paidCTVs = (d.per_ctv || []).slice(0, TOP_CTV)
  const flowCTVs = paidCTVs.length ? [] : (d.flow_per_ctv || []).slice(0, TOP_CTV)
  const topRows = paidCTVs.length ? paidCTVs : flowCTVs
  const ctvName = (c) => c.name || 'Không rõ CTV'

  const cards = []
  if (periods.length)
    cards.push(
      <div key="money" className="card stack">
        <h2>Tiền đã thanh toán theo {groupWord}</h2>
        <BarChart
          label={`Tiền đã thanh toán theo ${groupWord}`}
          labels={labels}
          tips={tips}
          format={money}
          series={[{ name: 'Đã thanh toán', color: 'var(--tone-done)', values: keys.map((k) => pk[k]?.total || 0) }]}
        />
      </div>,
    )
  if (flowPeriods.length)
    cards.push(
      <div key="flow" className="card stack">
        <h2>Hồ sơ theo {groupWord}</h2>
        <BarChart
          label={`Hồ sơ theo ${groupWord}`}
          labels={labels}
          tips={tips}
          integer
          series={FLOW.map(([k, , tone, , short]) => ({ name: short, color: TONE_COLOR[tone], values: keys.map((x) => fk[x]?.[k] || 0) }))}
        />
      </div>,
    )
  if (topRows.length)
    cards.push(
      <div key="ctv" className="card stack">
        <h2>Top CTV</h2>
        {paidCTVs.length ? (
          <BarChart
            horizontal
            label="Top CTV"
            labels={paidCTVs.map(ctvName)}
            format={money}
            series={[{ name: 'Đã thanh toán', color: 'var(--tone-done)', values: paidCTVs.map((c) => c.total || 0) }]}
          />
        ) : (
          <BarChart
            horizontal
            label="Top CTV"
            labels={flowCTVs.map(ctvName)}
            series={FLOW.slice(0, 2).map(([k, , tone, , short]) => ({ name: short, color: TONE_COLOR[tone], values: flowCTVs.map((c) => c[k] || 0) }))}
          />
        )}
      </div>,
    )
  if (flowSum)
    cards.push(
      <div key="pie" className="card stack">
        <h2>Luồng duyệt hồ sơ</h2>
        <PieChart label="Luồng duyệt hồ sơ" data={FLOW.map(([k, label, tone]) => ({ label, value: d.flow?.[k] || 0, color: TONE_COLOR[tone] }))} />
      </div>,
    )
  return cards.length ? <div className="grid-2">{cards}</div> : null
}

export default function ReportPage() {
  const [sp, setSp] = useSearchParams()
  const cur = { from: sp.get('from') || '', to: sp.get('to') || '', group: sp.get('group') || '', test: sp.get('test') || '' }
  const { data: d, err, busy, reload } = usePage(() => reportApi.get(cur), [cur.from, cur.to, cur.group, cur.test])
  if (!d) return <PageState err={err} retry={reload} />
  const group = d.group || cur.group || 'day'
  const groupWord = (GROUP[group] || 'ngày').toLowerCase()
  const flowPeriods = d.flow_periods || []
  const flowCTVs = d.flow_per_ctv || []
  const ctvCell = (c) => (
    <>
      {c.ctv_id ? <Link to={`/ctvs/${c.ctv_id}`}>{c.name}</Link> : c.name || 'Không rõ CTV'}
      {/* SĐT thật (máy chủ gửi phone); dòng chưa có phone: không hiện mã đăng nhập "mess_..." của CTV Messenger */}
      <small className="muted d-block">{c.phone ?? (c.username?.startsWith('mess_') ? '' : c.username)}</small>
    </>
  )
  const go = (chg) => {
    const next = { from: cur.from || d.from || '', to: cur.to || d.to || '', group: cur.group || group, test: cur.test, ...chg }
    setSp(Object.fromEntries(Object.entries(next).filter(([, v]) => v)))
  }
  const excel = () =>
    reportApi
      .exportFile({ from: d.from, to: d.to, test: cur.test })
      .then((b) => saveBlob(b, `bao-cao-chi-${d.from}-den-${d.to}.xlsx`))
      .catch((e) => toast(e.message))

  return (
    <section className="stack">
      <PageHead title="Báo cáo" sub="Tiền đã thanh toán cho cộng tác viên và luồng duyệt hồ sơ.">
        <Button variant="secondary" onClick={excel}>
          Tải Excel chi tiết
        </Button>
      </PageHead>

      <div className="card filters">
        <DateRange label="Thời gian" className="rp-date" from={cur.from || d.from || ''} to={cur.to || d.to || ''} onChange={go} clearable={false} />
        <div className="chips">
          {Object.entries(GROUP).map(([k, label]) => (
            <button key={k} type="button" className={`chip ${group === k ? 'chip-on' : ''}`} onClick={() => go({ group: k })}>
              Theo {label.toLowerCase()}
            </button>
          ))}
        </div>
        <TestToggle />
        {busy && <span className="muted">Đang tải…</span>}
      </div>

      <div className="kpis kpis-4">
        <Kpi label="Đã thanh toán" value={money(d.total)} tone="done" hint="Tổng tiền các phiếu chi đã thanh toán, tạo trong khoảng này." />
        <Kpi label="Số lần chi" value={d.batches ?? 0} hint="Số phiếu chi đã thanh toán trong khoảng này." />
        <Kpi label="Hồ sơ đã thanh toán" value={d.houses ?? 0} hint="Số hồ sơ nằm trong các phiếu chi đã thanh toán trong khoảng này." />
        <Kpi label="CTV mới đăng ký" value={d.new_ctvs ?? 0} hint="Số tài khoản cộng tác viên tạo trong khoảng này." />
        {FLOW.map(([k, label, tone, hint]) => (
          <Kpi key={k} label={label} value={d.flow?.[k] || 0} tone={tone} sub="hồ sơ" hint={hint} />
        ))}
      </div>
      <p className="muted">
        Số hồ sơ gửi / duyệt / trả lại / từ chối tính theo ngày thao tác, không theo ngày CTV gửi: hồ sơ gửi trước khoảng này mà
        duyệt trong khoảng này vẫn được đếm ở ô Admin duyệt. Hồ sơ gửi qua Messenger tính vào ô CTV gửi duyệt, hồ sơ hệ thống tự từ chối
        vì trùng tính vào ô Từ chối.
      </p>

      <ReportCharts d={d} group={group} groupWord={groupWord} />

      <div className="grid-2">
        <div className="card stack">
          <h2>Theo {groupWord}</h2>
          {d.periods?.length ? (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>{GROUP[group] || 'Ngày'}</th>
                    <th className="num">Lần chi</th>
                    <th className="num">CTV</th>
                    <th className="num">Hồ sơ</th>
                    <th className="num">Tiền</th>
                  </tr>
                </thead>
                <tbody>
                  {d.periods.map((p) => (
                    <tr key={p.key}>
                      <td>{periodLabel(p.key)}</td>
                      <td className="num">{p.batches}</td>
                      <td className="num">{p.ctvs}</td>
                      <td className="num">{p.houses}</td>
                      <td className="num">{money(p.total)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : flowPeriods.length ? (
            <>
              <p className="muted">Chưa chi khoản nào trong khoảng này. Số hồ sơ theo {groupWord}:</p>
              <FlowTable head={GROUP[group] || 'Ngày'} rows={flowPeriods} cell={(p) => periodLabel(p.key)} />
            </>
          ) : (
            <Empty title="Chưa chi khoản nào, chưa có hồ sơ gửi hay duyệt trong khoảng này" />
          )}
        </div>
        <div className="card stack">
          <h2>Theo cộng tác viên</h2>
          {d.per_ctv?.length ? (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>CTV</th>
                    <th className="num">Lần</th>
                    <th className="num">Hồ sơ</th>
                    <th className="num">Tiền</th>
                  </tr>
                </thead>
                <tbody>
                  {d.per_ctv.map((c) => (
                    <tr key={c.ctv_id ?? c.name}>
                      <td>{ctvCell(c)}</td>
                      <td className="num">{c.batches}</td>
                      <td className="num">{c.houses}</td>
                      <td className="num">{money(c.total)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : flowCTVs.length ? (
            <>
              <p className="muted">Chưa chi khoản nào trong khoảng này. Số hồ sơ của từng CTV:</p>
              <FlowTable head="CTV" rows={flowCTVs.slice(0, MAX_FLOW_CTV)} cell={ctvCell} />
              {flowCTVs.length > MAX_FLOW_CTV && (
                <small className="muted">Hiện {MAX_FLOW_CTV} CTV nhiều hồ sơ nhất, còn {flowCTVs.length - MAX_FLOW_CTV} CTV khác.</small>
              )}
            </>
          ) : (
            <Empty title="Không có dữ liệu" />
          )}
        </div>
      </div>
    </section>
  )
}
