// Chi trả CTV (/accounting), slide Mai 19/12/2026: tab "Chờ trả" (đủ điều kiện, tách riêng CTV thiếu tài khoản nhận) và
// tab "Chưa đủ ĐK" (?tab=chua-du). Tab "Đã trả · phiếu chi" là /batches. Xuất file chuyển khoản, xác nhận đã trả hàng loạt.
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useCfg from '@/hooks/useCfg'
import useAuth from '@/hooks/useAuth'
import accountingApi from '@/api/accountingApi'
import ctvApi from '@/api/ctvApi'
import { toast } from '@/services/toast'
import { BankTags, Button, Empty, Kpi, PageHead, PageState, PayTabs, Pill, ProofForm, TestToggle } from '@/components/ui'
import { bankParts, daysAgo, money, today, vnDate } from '@/utils/format'
import { saveBlob } from '@/utils/download'
import { withReceipt } from '@/utils/proof'

const SORTS = [
  ['cho', 'Chờ lâu nhất', (a, b) => String(a.wait_since || '9').localeCompare(String(b.wait_since || '9'))],
  ['tien', 'Số tiền', (a, b) => b.total - a.total],
  ['hs', 'Số hồ sơ', (a, b) => b.house_count - a.house_count],
]
const noBank = (r) => !String(r.bank || '').trim()
const sumOf = (rows) => rows.reduce((s, r) => s + r.total, 0)

export default function AccountingPage() {
  const [sp] = useSearchParams()
  const test = sp.get('test') === '1'
  const waitTab = sp.get('tab') === 'chua-du'
  const { data: d, err, reload } = usePage(() => accountingApi.overview(test), [test])
  const paid = usePage(() => accountingApi.batchSummary({ test }), [test])
  const [act, busy] = useAct(reload)
  const cfg = useCfg()
  const { role } = useAuth()
  // tải file chuyển khoản (Excel / CSV): chỉ kế toán (máy chủ chặn người kiểm duyệt)
  const canExport = role === 'ketoan'
  const [sel, setSel] = useState(() => new Set())
  const [sort, setSort] = useState('cho')
  const [confirming, setConfirming] = useState(false)
  if (!d) return <PageState err={err} retry={reload} />
  const min = cfg?.pay_min ?? 5
  const by = SORTS.find(([k]) => k === sort)[2]
  const ready = d.ready || []
  const waiting = [...(d.waiting || [])].sort(by)
  const payable = ready.filter((r) => !noBank(r)).sort(by)
  const lack = ready.filter(noBank).sort(by)
  const picked = payable.filter((r) => sel.has(r.ctv_id))
  const sum = sumOf(picked)
  const setPicked = (s) => {
    setSel(s)
    if (!s.size) setConfirming(false)
  }
  const toggle = (id) => {
    const n = new Set(sel)
    if (n.has(id)) n.delete(id)
    else n.add(id)
    setPicked(n)
  }
  const all = payable.length > 0 && picked.length === payable.length
  const file = (format) =>
    accountingApi
      .exportFile({ format, ids: picked.map((r) => r.ctv_id) })
      .then((b) => saveBlob(b, format === 'xlsx' ? `chuyen-khoan-${today()}.xlsx` : `can-thanh-toan-${today()}.csv`))
      .catch((e) => toast(e.message))
  const remind = (r) => act(`remind${r.ctv_id}`, () => ctvApi.remindBank(r.ctv_id))

  const payMany = async ({ ref, file: img }) => {
    // gửi kèm đúng tổng tiền đang thấy: dữ liệu vừa đổi thì máy chủ từ chối (409), tránh trả nhầm
    const items = picked.map((r) => ({ ctv_id: r.ctv_id, total: r.total }))
    const j = await act('many', async () => {
      const res = await accountingApi.payMany({ ref, items })
      return withReceipt(res, res.data.paid || [], img)
    }, { go: '/batches' })
    if (j) setPicked(new Set())
  }
  const sorter = (
    <div className="chips">
      <span className="muted sort-label">Sắp xếp:</span>
      {SORTS.map(([k, label]) => (
        <button key={k} type="button" className={`chip ${sort === k ? 'chip-on' : ''}`} onClick={() => setSort(k)}>
          {label}
        </button>
      ))}
    </div>
  )

  return (
    <section className="stack">
      <PageHead title="Chi trả CTV">
        <TestToggle />
      </PageHead>
      <div className="kpis">
        <Kpi
          label="Chờ thanh toán"
          value={money(d.owed?.amount)}
          sub={`${d.owed?.houses ?? 0} hồ sơ · ${d.owed?.ctvs ?? 0} CTV`}
          hint="Mọi hồ sơ đã duyệt chưa trả của CTV còn tài khoản, đã cộng thưởng/trừ. Cùng số với trang Công trình."
        />
        <Kpi label="Đủ điều kiện" value={money(d.total)} sub={`${ready.length} CTV`} tone="ok" hint={`Đủ ${min} hồ sơ đã duyệt và tổng tiền lớn hơn 0đ.`} />
        <Kpi
          label="Chưa đủ điều kiện"
          value={money((d.owed?.amount || 0) - (d.total || 0))}
          sub={`${waiting.length} CTV · bấm để xem`}
          tone="wait"
          to={`/accounting?tab=chua-du${test ? '&test=1' : ''}`}
          hint="Chưa đủ số hồ sơ, hoặc tổng tiền (sau thưởng/trừ) chưa lớn hơn 0đ."
        />
      </div>

      <PayTabs on={waitTab ? 'chua' : 'cho'} counts={{ cho: ready.length, chua: waiting.length, da: paid.data?.paid }} />

      {waitTab ? (
        <div className="card stack">
          {waiting.length ? (
            <>
              {sorter}
              <p className="muted">Cần trả sớm: bấm Trả ngoại lệ và ghi lý do.</p>
              <Table rows={waiting} min={min} waiting remind={remind} busy={busy} />
            </>
          ) : (
            <Empty title="Không có CTV nào chưa đủ điều kiện" />
          )}
        </div>
      ) : (
        <>
          <div className="card stack">
            {ready.length > 0 && (
              <div className="row-between">
                {sorter}
                {canExport && (
                  <div className="row-wrap">
                    <Button variant="secondary" onClick={() => file('xlsx')} disabled={!payable.length}>
                      Tải Excel chuyển khoản{picked.length ? ` (${picked.length})` : ''}
                    </Button>
                    <Button variant="ghost" onClick={() => file('csv')} disabled={!payable.length}>
                      CSV
                    </Button>
                  </div>
                )}
              </div>
            )}
            {payable.length ? (
              <Table rows={payable} selectable sel={sel} toggle={toggle} all={all} setAll={() => setPicked(all ? new Set() : new Set(payable.map((r) => r.ctv_id)))} />
            ) : (
              <Empty title="Chưa có CTV nào đủ điều kiện" text={lack.length ? undefined : 'Khi admin duyệt đủ hồ sơ cho 1 CTV, người đó sẽ hiện ở đây.'} />
            )}
          </div>

          {lack.length > 0 && (
            <div className="card stack">
              <div className="lack-head">
                <h2>⚠ Thiếu tài khoản nhận</h2>
                <Pill tone="wait">
                  {lack.length} CTV · {money(sumOf(lack))}
                </Pill>
              </div>
              <Table rows={lack} lack remind={remind} busy={busy} />
            </div>
          )}

          {picked.length > 0 && (
            <div className="pay-stick">
              {confirming && (
                <ProofForm
                  title={`Xác nhận đã chuyển khoản · ${picked.length === 1 ? picked[0].name : `${picked.length} CTV`} · ${money(sum)}`}
                  busy={busy === 'many'}
                  onSubmit={payMany}
                />
              )}
              <div className="pay-stick-row">
                <strong>
                  Đã chọn {picked.length} CTV · {money(sum)}
                </strong>
                <button type="button" className="link-btn" onClick={() => setPicked(new Set())}>
                  Bỏ chọn
                </button>
                {!confirming && <Button onClick={() => setConfirming(true)}>Xác nhận đã chuyển khoản</Button>}
              </div>
            </div>
          )}
        </>
      )}
    </section>
  )
}

/** Số ngày chờ kể từ hồ sơ duyệt sớm nhất chưa trả: quá 7 ngày đỏ, 3 tới 7 ngày vàng. */
function Wait({ since }) {
  const n = daysAgo(since)
  if (n == null) return '—'
  return <Pill tone={n > 7 ? 'bad' : n >= 3 ? 'wait' : 'draft'}>{Math.max(0, n)} ngày</Pill>
}

function Table({ rows, selectable, sel, toggle, all, setAll, waiting, min, lack, remind, busy }) {
  return (
    <div className="table-wrap">
      <table className="table">
        <thead>
          <tr>
            {selectable && (
              <th>
                <input type="checkbox" checked={all} onChange={setAll} aria-label="Chọn tất cả" />
              </th>
            )}
            <th>CTV</th>
            <th>Tài khoản nhận</th>
            <th>Chờ từ</th>
            <th className="num">Hồ sơ</th>
            <th className="num">Số tiền</th>
            <th aria-label="Thao tác" />
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            const b = bankParts(r.bank)
            return (
              <tr key={r.ctv_id}>
                {selectable && (
                  <td>
                    <input type="checkbox" checked={sel.has(r.ctv_id)} onChange={() => toggle(r.ctv_id)} aria-label={`Chọn ${r.name}`} />
                  </td>
                )}
                <td>
                  <Link to={`/payouts/${r.ctv_id}`}>
                    <strong className="ctv-name">{r.name}</strong>
                  </Link>{' '}
                  {r.complaints > 0 && (
                    <Link to={`/ctvs/${r.ctv_id}`}>
                      <Pill tone="wait">{r.complaints} thắc mắc</Pill>
                    </Link>
                  )}{' '}
                  {r.is_test && <Pill>Tài khoản thử</Pill>}
                  <small className="muted d-block">{r.phone || 'Chưa có SĐT'}</small>
                </td>
                <td>
                  {noBank(r) ? (
                    <Pill tone="bad">Chưa có STK</Pill>
                  ) : (
                    <>
                      {b.owner ? `${b.name} · ${b.no} · ${b.owner}` : r.bank}
                      <BankTags bank={r.bank} names={[r.name, r.messenger_name]} />
                    </>
                  )}
                </td>
                <td>
                  <Wait since={r.wait_since} />
                </td>
                <td className="num">{r.house_count}</td>
                <td className="num">
                  <strong>{money(r.total)}</strong>
                  {waiting && (
                    <small className="text-warn d-block">
                      {r.house_count < min ? `còn thiếu ${min - r.house_count} hồ sơ` : 'tổng tiền chưa lớn hơn 0đ'}
                    </small>
                  )}
                </td>
                <td className="num">
                  {(lack || waiting) && noBank(r) ? (
                    <>
                      <Button variant="secondary" loading={busy === `remind${r.ctv_id}`} onClick={() => remind(r)}>
                        Nhắc bổ sung STK
                      </Button>
                      {r.bank_reminded_at && <small className="muted d-block">Đã nhắc {vnDate(r.bank_reminded_at)}</small>}
                    </>
                  ) : (
                    <Link className="btn btn-secondary" to={`/payouts/${r.ctv_id}`}>
                      {!waiting ? 'Chi trả' : r.total > 0 ? 'Trả ngoại lệ' : 'Xem'}
                    </Link>
                  )}
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
