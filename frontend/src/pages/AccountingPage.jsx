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
import { BankTags, Button, Empty, Filters, Kpi, PageHead, PageState, PayTabs, Pill, ProofForm, TestToggle } from '@/components/ui'
import { bankParts, daysAgo, money, today, vnDate } from '@/utils/format'
import { saveBlob } from '@/utils/download'
import { withReceipt } from '@/utils/proof'

const SORTS = [
  ['cho', 'Chờ lâu nhất', (a, b) => String(a.wait_since || '9').localeCompare(String(b.wait_since || '9'))],
  ['tien', 'Số tiền', (a, b) => b.total - a.total],
  ['hs', 'Số hồ sơ', (a, b) => b.house_count - a.house_count],
]
// bỏ dấu để tìm (không import từ utils/mapLayers: kéo chunk bản đồ vào trang chính, React chưa sẵn lúc chạy)
const fold = (s) => (s || '').normalize('NFD').replace(/\p{M}/gu, '').replace(/[đĐ]/g, 'd').toLowerCase()
const noBank = (r) => !String(r.bank || '').trim()
const sumOf = (rows) => rows.reduce((s, r) => s + r.total, 0)

export default function AccountingPage() {
  const [sp] = useSearchParams()
  const test = sp.get('test') === '1'
  const waitTab = sp.get('tab') === 'chua-du'
  const { data: d, err, reload } = usePage(() => accountingApi.overview(test), [test])
  const paid = usePage(() => accountingApi.batchSummary({ test }), [test])
  const [act, busy] = useAct(reload)
  const cfg = useCfg(true)
  const { role } = useAuth()
  // tải file chuyển khoản (Excel / CSV): chỉ kế toán (máy chủ chặn người kiểm duyệt)
  const canExport = role === 'ketoan'
  const [sel, setSel] = useState(() => new Set())
  const [sort, setSort] = useState('cho')
  const [confirming, setConfirming] = useState(false)
  const [q, setQ] = useState('') // tìm CTV: tên, SĐT, tên Messenger, ngân hàng / số tài khoản / chủ tài khoản
  if (!d) return <PageState err={err} retry={reload} />
  const min = cfg?.pay_min ?? 5
  const by = SORTS.find(([k]) => k === sort)[2]
  const k = fold(q.trim())
  const digits = q.replace(/\D/g, '')
  // SĐT, STK: so cả khi gõ có dấu cách / dấu chấm
  const hit = (r) =>
    !k ||
    fold([r.name, r.messenger_name, r.phone, r.username, r.bank].join(' ')).includes(k) ||
    (digits.length >= 3 && [r.phone, r.username, r.bank].some((s) => String(s || '').replace(/\D/g, '').includes(digits)))
  const ready = d.ready || []
  const waiting = (d.waiting || []).filter(hit).sort(by)
  const payable = ready.filter((r) => !noBank(r) && hit(r)).sort(by)
  const lack = ready.filter((r) => noBank(r) && hit(r)).sort(by)
  // CTV chưa có STK trong hệ thống vẫn chọn trả được (22/12/2026: kế toán có STK ở danh sách riêng)
  const picked = [...payable, ...lack].filter((r) => sel.has(r.ctv_id))
  const inFile = picked.filter((r) => !noBank(r)).length // file chuyển khoản chỉ có CTV có STK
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
  const allOf = (rows) => rows.length > 0 && rows.every((r) => sel.has(r.ctv_id))
  const all = allOf(payable)
  const allLack = allOf(lack)
  const flip = (rows, on) => {
    const n = new Set(sel)
    for (const r of rows) {
      if (on) n.delete(r.ctv_id)
      else n.add(r.ctv_id)
    }
    setPicked(n)
  }
  const file = (format) =>
    accountingApi
      .exportFile({ format, ids: picked.map((r) => r.ctv_id) })
      .then((b) => saveBlob(b, format === 'xlsx' ? `chuyen-khoan-${today()}.xlsx` : `can-thanh-toan-${today()}.csv`))
      .catch((e) => toast(e.message))
  // CTV vừa tự bổ sung STK (máy chủ báo 409): tải lại để CTV chuyển sang danh sách trả được
  const remind = (r) => act(`remind${r.ctv_id}`, () => ctvApi.remindBank(r.ctv_id), { fresh: true })

  const payMany = async ({ ref, file: img }) => {
    // gửi kèm đúng tổng tiền đang thấy: dữ liệu vừa đổi thì máy chủ từ chối (409), tránh trả nhầm
    const items = picked.map((r) => ({ ctv_id: r.ctv_id, total: r.total }))
    const j = await act('many', async () => {
      const res = await accountingApi.payMany({ ref, items })
      return withReceipt(res, res.data.paid || [], img)
      // có CTV bị bỏ qua (số liệu vừa đổi, chưa đủ điều kiện): ở lại, tải lại số mới để kiểm rồi xác nhận tiếp; trả hết mới sang Phiếu chi
    }, { go: (data) => (data.paid?.length && !data.skipped ? '/batches' : null) })
    if (j && !j.skipped) setPicked(new Set())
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
      <PageHead title="Thanh toán CTV">
        <TestToggle />
      </PageHead>
      <div className="kpis">
        <Kpi
          label="Chờ thanh toán"
          value={money(d.owed?.amount)}
          sub={`${d.owed?.houses ?? 0} hồ sơ · ${d.owed?.ctvs ?? 0} CTV`}
          hint="Mọi hồ sơ đã duyệt chưa trả của CTV còn tài khoản, đã tính khoản cộng / khấu trừ. Cùng số với trang Công trình."
        />
        <Kpi label="Đủ điều kiện" value={money(d.total)} sub={`${ready.length} CTV`} tone="ok" hint={`Đủ ${min} hồ sơ đã duyệt và tổng tiền lớn hơn 0đ.`} />
        <Kpi
          label="Chưa đủ điều kiện"
          value={money((d.owed?.amount || 0) - (d.total || 0))}
          sub={`${d.waiting?.length || 0} CTV · bấm để xem`}
          tone="wait"
          to={`/accounting?tab=chua-du${test ? '&test=1' : ''}`}
          hint="Chưa đủ số hồ sơ, hoặc tổng tiền (sau khoản cộng / khấu trừ) chưa lớn hơn 0đ."
        />
      </div>

      <PayTabs on={waitTab ? 'chua' : 'cho'} counts={{ cho: ready.length, chua: d.waiting?.length || 0, da: paid.data?.paid }} />

      <Filters q={q} onQ={setQ} placeholder="Tìm tên CTV, SĐT, số tài khoản" onSubmit={() => {}} active={q ? 1 : 0} onClear={() => setQ('')} />

      {waitTab ? (
        <div className="card stack">
          {waiting.length ? (
            <>
              {sorter}
              <p className="muted">Cần thanh toán ngoại lệ: bấm Thanh toán ngoại lệ.</p>
              <Table rows={waiting} min={min} waiting remind={remind} busy={busy} />
            </>
          ) : (
            <Empty title={q ? 'Không có CTV nào khớp' : 'Không có CTV nào chưa đủ điều kiện'} />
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
                      Tải Excel chuyển khoản{inFile ? ` (${inFile})` : ''}
                    </Button>
                    <Button variant="ghost" onClick={() => file('csv')} disabled={!payable.length}>
                      CSV
                    </Button>
                  </div>
                )}
              </div>
            )}
            {payable.length ? (
              <Table rows={payable} selectable sel={sel} toggle={toggle} all={all} setAll={() => flip(payable, all)} />
            ) : (
              <Empty
                title={q ? 'Không có CTV nào khớp' : 'Chưa có CTV nào đủ điều kiện'}
                text={lack.length || q ? undefined : 'Khi admin duyệt đủ hồ sơ cho 1 CTV, người đó sẽ hiện ở đây.'}
              />
            )}
          </div>

          {lack.length > 0 && (
            <div className="card stack">
              <div className="lack-head">
                <h2>⚠ Chưa có số tài khoản</h2>
                <Pill tone="wait">
                  {lack.length} CTV · {money(sumOf(lack))}
                </Pill>
              </div>
              <Table rows={lack} lack remind={remind} busy={busy} selectable sel={sel} toggle={toggle} all={allLack} setAll={() => flip(lack, allLack)} />
            </div>
          )}

          {picked.length > 0 && (
            <div className="pay-stick">
              {confirming && (
                <ProofForm
                  title={`Xác nhận đã thanh toán · ${picked.length === 1 ? picked[0].name : `${picked.length} CTV`} · ${money(sum)}`}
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
                {!confirming && <Button onClick={() => setConfirming(true)}>Xác nhận đã thanh toán</Button>}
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
                  {/* chưa có STK vẫn trả được (22/12/2026: kế toán có STK ở danh sách riêng); nút nhắc nằm dưới */}
                  <Link className="btn btn-secondary" to={`/payouts/${r.ctv_id}`}>
                    {!waiting ? 'Thanh toán' : r.total > 0 ? 'Thanh toán ngoại lệ' : 'Xem'}
                  </Link>
                  {(lack || waiting) && noBank(r) && (
                    <>
                      <Button variant="ghost" className="btn-sm pay-remind" loading={busy === `remind${r.ctv_id}`} onClick={() => remind(r)}>
                        Nhắc bổ sung STK
                      </Button>
                      {r.bank_reminded_at && <small className="muted d-block">Đã nhắc {vnDate(r.bank_reminded_at)}</small>}
                    </>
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
