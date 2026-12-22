// 1 cộng tác viên (/ctvs/:id): tiền, hồ sơ, các lần nhận tiền, thưởng/trừ; admin / người kiểm duyệt khoá, sửa;
// khu vực, chức năng, ghi chú (admin / người kiểm duyệt sửa, kế toán chỉ xem);
// sale: chỉ xem liên hệ (tên, SĐT, tài khoản, khu vực), máy chủ không gửi tiền, hồ sơ, phiếu chi, Messenger; SĐT đăng nhập (admin nhập khi CTV Messenger chưa có SĐT);
// toàn bộ thông tin CTV bên Messenger (đồng bộ mỗi lượt đọc Messenger).
import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useAuth from '@/hooks/useAuth'
import useCfg from '@/hooks/useCfg'
import ctvApi from '@/api/ctvApi'
import accountingApi from '@/api/accountingApi'
import { ownerMatches } from '@/utils/bank'
import { BankTags, Button, HouseTable, Kpi, LoadErr, PageHead, PageState, Pager, Pill, Select } from '@/components/ui'
import { money, vnDate, vnTime } from '@/utils/format'
import { isMasked } from '@/utils/privacy'
import AdjustBox from './parts/AdjustBox'
import ComplaintBox from './parts/ComplaintBox'
import RightsBox from './parts/RightsBox'

export default function CtvPage() {
  const { id } = useParams()
  const [sp, setSp] = useSearchParams()
  const page = Math.max(1, Number(sp.get('page')) || 1)
  const { data: d, err, busy: loading, reload } = usePage(() => ctvApi.get(id, page), [id, page])
  const { role } = useAuth()
  const money3 = ['admin', 'ketoan', 'kiemduyet'].includes(role) // vai trò làm việc với tiền CTV
  // cờ tài khoản thử, thắc mắc tiền; mọi hồ sơ chờ thanh toán (để chọn hồ sơ liên quan, bảng Hồ sơ bên dưới chia trang)
  const pay = usePage(() => (money3 ? ctvApi.payState(id) : Promise.resolve({ data: null })), [id, money3])
  const owed = usePage(() => (money3 ? accountingApi.payout(id) : Promise.resolve({ data: null })), [id, money3])
  const [act, busy] = useAct(() => (reload(), pay.reload(), owed.reload()))
  const [adjHouse, setAdjHouse] = useState(null) // hồ sơ của thắc mắc vừa bấm "Thêm thưởng/trừ"
  if (!d) return <PageState err={err} retry={reload} />
  const { user: ctv, money: m = {}, bank = {} } = d
  // sửa thông tin, khoá, thưởng / trừ: admin + người kiểm duyệt (phân quyền v0.5)
  const admin = role === 'admin' || role === 'kiemduyet'
  const sale = role === 'sale' || role === 'thamdinh' // thẩm định viên xem như sale (slide 16/12/2026)
  const deleted = ctv.locked === 2
  const houses = [...new Map([...(owed.data?.rows || []), ...(d.rows || [])].map((h) => [h.id, h])).values()].sort((a, b) => b.id - a.id)

  return (
    <section className="stack">
      <PageHead title={ctv.name} sub={`${d.phone || 'Chưa có SĐT'}${ctv.email ? ` · Google: ${ctv.email}` : ''} · tham gia ${vnDate(ctv.created_at)}`}>
        {ctv.locked === 1 ? <Pill tone="bad">Đã khoá</Pill> : pay.data?.is_test && <Pill>Tài khoản thử</Pill>}
        {ctv.appraiser && <Pill tone="ok">Thẩm định viên</Pill>}
        {deleted && <Pill>CTV đã tự xoá tài khoản</Pill>}
        {!sale && (
          <Link className="btn btn-secondary" to={`/houses?ctv=${ctv.id}`}>
            Lọc hồ sơ của CTV này
          </Link>
        )}
        {['admin', 'ketoan', 'kiemduyet'].includes(role) && (
          <Link className="btn btn-primary" to={`/payouts/${ctv.id}`}>
            Thanh toán
          </Link>
        )}
      </PageHead>

      {!sale && (
        <div className="kpis">
          <Kpi label="Đã nhận" value={money(m.paid)} tone="done" />
          <Kpi label="Chờ thanh toán" value={money(m.owed)} sub={`${m.approved ?? 0} hồ sơ đã duyệt`} tone="ok" />
          <Kpi label="Đang chờ duyệt" value={money(m.reviewing)} tone="wait" />
        </div>
      )}

      {pay.data && !deleted && (
        <ComplaintBox
          ctvId={ctv.id}
          rows={pay.data.complaints || []}
          houses={houses}
          act={act}
          busy={busy}
          onAdjust={
            admin
              ? (hid) => {
                  setAdjHouse({ id: hid, n: (adjHouse?.n || 0) + 1 })
                  document.getElementById('thuong-tru')?.scrollIntoView({ behavior: 'smooth', block: 'center' })
                }
              : null
          }
        />
      )}

      <Profile key={JSON.stringify(d.profile)} id={ctv.id} p={d.profile || {}} editable={admin && !deleted} act={act} busy={busy} />

      {!sale && d.inbox && <InboxInfo info={d.inbox} at={d.inbox_at} />}

      <div className="grid-2">
        <div className="card stack">
          <h2>Tài khoản nhận tiền</h2>
          <p>
            {bank.owner ? `${bank.name} · ${bank.no} · ${bank.owner}` : ctv.bank || <span className="muted">Chưa có</span>}
            <BankTags bank={ctv.bank} names={[ctv.name, d.inbox?.name]} />
          </p>
          {admin && !deleted && (
            <BankEdit key={ctv.bank} id={ctv.id} bank={bank} names={[ctv.name, d.inbox?.name]} act={act} busy={busy} />
          )}
        </div>
        {admin && !deleted && <LoginBox key={ctv.username} ctv={ctv} loginPhone={d.login_phone} inboxPhone={d.inbox?.phone} act={act} busy={busy} />}
        {admin && !deleted && <RightsBox ctv={ctv} test={!!pay.data?.is_test} waiting={(m.owed || 0) + (m.reviewing || 0)} act={act} busy={busy} />}
        {!sale && <AdjustBox key={`adj${adjHouse?.n || 0}`} house={adjHouse?.id} houses={houses} ctvId={ctv.id} adjs={d.adjustments || []} act={act} busy={busy} editable={admin} />}
      </div>

      {!sale && (
        <>
          <div className="card stack">
            <h2>Các lần nhận tiền</h2>
            {d.pays?.length ? (
              <ul className="list">
                {d.pays.map((p) => (
                  <li key={p.id} className="row-between">
                    <Link to={`/batches/${p.id}`}>
                      Phiếu chi #{p.id} · {vnDate(p.created_at)} · {p.house_count} hồ sơ{p.ref ? ` · ${p.ref}` : ''}
                    </Link>
                    <strong>{money(p.total)}</strong>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="muted">Chưa nhận lần nào.</p>
            )}
          </div>

          <div className="card stack">
            <h2>Hồ sơ ({d.found ?? d.rows?.length ?? 0})</h2>
            <LoadErr err={err} busy={loading} retry={reload} />
            <HouseTable rows={d.rows || []} showCtv={false} pay={['admin', 'ketoan', 'kiemduyet'].includes(role)} />
            <Pager
              page={d.page || page}
              pages={d.pages || 1}
              onGo={(p) => {
                const next = new URLSearchParams(sp)
                if (p > 1) next.set('page', String(p))
                else next.delete('page')
                setSp(next)
              }}
            />
          </div>
        </>
      )}
    </section>
  )
}

/** SĐT = tên đăng nhập app (CTV mở app nhập SĐT là vào, không mật khẩu). Chưa có SĐT: lấy SĐT bên Messenger (nếu có),
 *  không có thì ô để trống, tô vàng để admin nhập. */
function LoginBox({ ctv, loginPhone, inboxPhone, act, busy }) {
  const init = loginPhone ? ctv.username : phoneOf(inboxPhone)
  const [phone, setPhone] = useState(init)
  const need = !loginPhone
  const digits = phone.replace(/\D/g, '')
  return (
    <div className="card stack">
      <h2>Đăng nhập app</h2>
      <form
        className="stack tight"
        onSubmit={(e) => {
          e.preventDefault()
          act('login', () => ctvApi.setLogin(ctv.id, phone))
        }}
      >
        <label className="field">
          <span>Tài khoản (SĐT)</span>
          <div className="row-wrap">
            <input
              className={`input grow${need && !digits ? ' input-need' : ''}`}
              inputMode="tel"
              placeholder="Nhập SĐT của CTV"
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
            />
            <Button type="submit" variant="secondary" disabled={digits.length < 10 || (loginPhone && phone === ctv.username)} loading={busy === 'login'}>
              Lưu SĐT
            </Button>
          </div>
          {need && (
            <small className={digits ? 'muted' : 'warn-text'}>
              {digits ? (phone === init && inboxPhone ? 'SĐT lấy từ Messenger, bấm Lưu SĐT để dùng làm tài khoản.' : 'Bấm Lưu SĐT để dùng làm tài khoản.') : `Chưa có SĐT (đang là ${ctv.username}), Messenger cũng chưa có: nhập SĐT để CTV đăng nhập app.`}
            </small>
          )}
        </label>
      </form>
      <p className="muted">CTV mở app, nhập SĐT này là vào, không cần mật khẩu.</p>
    </div>
  )
}

/** Admin đổi tài khoản nhận tiền giúp CTV (app chỉ cho CTV tự nhập lần đầu). */
function BankEdit({ id, bank, names, act, busy }) {
  const cfg = useCfg()
  const init = { bank_name: bank.name || '', bank_no: bank.no || '', bank_owner: bank.owner || '' }
  const [open, setOpen] = useState(false)
  const [f, setF] = useState(init)
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value })
  const banks = cfg?.banks || []
  const no = f.bank_no.replace(/\s/g, '')
  const noErr = !no ? '' : /\D/.test(no) ? 'chỉ nhập số' : no.length < 6 ? 'quá ngắn' : no.length > 20 ? 'quá dài' : ''
  if (!open) {
    return (
      <div className="row-wrap">
        <Button variant="secondary" onClick={() => setOpen(true)}>
          {bank.owner ? 'Đổi tài khoản nhận tiền' : 'Nhập tài khoản nhận tiền'}
        </Button>
      </div>
    )
  }
  return (
    <form
      className="stack tight"
      onSubmit={(e) => {
        e.preventDefault()
        if (!window.confirm(`Đổi tài khoản nhận tiền thành ${f.bank_name} · ${f.bank_no} · ${f.bank_owner}?`)) return
        act('bank', () => ctvApi.setBank(id, f)).then((j) => j && setOpen(false))
      }}
    >
      <label className="field">
        <span>Ngân hàng</span>
        <Select
          ariaLabel="Ngân hàng"
          value={f.bank_name}
          onChange={(v) => setF({ ...f, bank_name: v })}
          options={[{ value: '', label: 'Chưa chọn' }, ...[...new Set([f.bank_name, ...banks])].filter(Boolean).map((b) => ({ value: b, label: b }))]}
        />
      </label>
      <label className="field">
        <span>Số tài khoản (chỉ số)</span>
        <input className="input" inputMode="numeric" value={f.bank_no} onChange={set('bank_no')} aria-invalid={!!noErr} />
        {noErr && <small className="text-bad">{noErr}</small>}
      </label>
      <label className="field">
        <span>Tên chủ tài khoản</span>
        <input className="input" value={f.bank_owner} onChange={set('bank_owner')} />
        {f.bank_owner.trim() && (
          <span>{ownerMatches(f.bank_owner, ...names) ? <Pill tone="ok">✓ khớp tên CTV</Pill> : <Pill tone="wait">Khác tên CTV</Pill>}</span>
        )}
      </label>
      <div className="row-wrap">
        <Button type="submit" loading={busy === 'bank'} disabled={!f.bank_name || !no || !!noErr || !f.bank_owner.trim()}>
          Lưu tài khoản
        </Button>
        <Button variant="ghost" type="button" onClick={() => (setF(init), setOpen(false))}>
          Huỷ
        </Button>
      </div>
    </form>
  )
}

/** "+84 707 ..." -> "0707..." */
function phoneOf(s) {
  const d = (s || '').replace(/\D/g, '')
  return d.startsWith('84') && d.length >= 11 ? `0${d.slice(2)}` : d
}

const INBOX_LABELS = { need: 'Nhu cầu', khu_vuc: 'Khu vực', loai_hinh_doi_tac: 'Loại hình đối tác', thoi_diem_thi_cong: 'Thời điểm thi công', so_tai_khoan: 'Số tài khoản' }

/** Toàn bộ thông tin CTV bên Messenger (khung "Thông tin khách" của dezon-inbox), chỉ xem. */
function InboxInfo({ info, at }) {
  const rows = [
    ['Tên Messenger', info.name],
    ['SĐT', info.phone],
    ['Email', info.email],
    ...Object.entries(info.fields || {}).map(([k, v]) => [info.labels?.[k] || INBOX_LABELS[k] || k, v]),
    ['Nhãn', (info.tags || []).join(', ')],
    ['Ghi chú', info.notes],
  ]
  return (
    <div className="card stack">
      <div className="row-between">
        <h2>Thông tin trên Messenger</h2>
        {at && <small className="muted">Đồng bộ {vnTime(at)}</small>}
      </div>
      <dl className="ctv-inbox">
        {rows.map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd className={v ? '' : 'muted'}>{v || 'Chưa có'}</dd>
          </div>
        ))}
      </dl>
      <small className="muted">Ô Khu vực, Ghi chú, Tài khoản nhận tiền của web còn trống thì tự điền từ đây; ô đã nhập không bị ghi đè.</small>
    </div>
  )
}

/** Khu vực (để trống = tự tính theo tỉnh CTV chụp nhiều nhất), chức năng, ghi chú nội bộ. */
function Profile({ id, p, editable, act, busy }) {
  const cfg = useCfg()
  const provinces = [...(cfg?.provinces || [])].sort((a, b) => a.name.localeCompare(b.name, 'vi'))
  const name = Object.fromEntries(provinces.map((x) => [x.code, x.name]))
  const kinds = cfg?.ctv_kinds || ['CTV']
  const init = { region: p.region || '', kind: p.kind || 'CTV', note: p.note || '' }
  const [f, setF] = useState(init)
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value })
  const changed = Object.keys(init).filter((k) => f[k] !== init[k])
  const dirty = changed.length > 0
  const noteLocked = isMasked(init.note) // đang Ẩn thông tin, ghi chú có SĐT bị che: sửa là mất số thật
  const auto = p.region_auto ? `Tự tính: ${name[p.region_auto] || p.region_auto}` : 'Tự tính (chưa có công trình)'
  return (
    <form
      className="card stack ctv-profile"
      onSubmit={(e) => {
        e.preventDefault()
        act('profile', () => ctvApi.setProfile(id, Object.fromEntries(changed.map((k) => [k, f[k]]))))
      }}
    >
      <h2>Khu vực, chức năng, ghi chú</h2>
      <div className="grid-2 tight">
        <label className="field">
          <span>Khu vực</span>
          {editable ? (
            <Select
              ariaLabel="Khu vực"
              value={f.region}
              onChange={(v) => setF({ ...f, region: v })}
              options={[{ value: '', label: auto }, ...provinces.map((x) => ({ value: x.code, label: x.name }))]}
            />
          ) : (
            <input className="input" readOnly value={p.region ? name[p.region] || p.region : auto} />
          )}
          <small className="muted">Để "Tự tính" thì lấy tỉnh CTV chụp nhiều công trình nhất.</small>
        </label>
        <label className="field">
          <span>Chức năng</span>
          {editable ? (
            <Select
              ariaLabel="Chức năng"
              value={f.kind}
              onChange={(v) => setF({ ...f, kind: v })}
              options={[...new Set([...kinds, f.kind])].map((k) => ({ value: k, label: k }))}
            />
          ) : (
            <input className="input" readOnly value={p.kind || 'CTV'} />
          )}
          {editable && <small className="muted">Sửa danh sách chức năng ở Cấu hình.</small>}
        </label>
      </div>
      <label className="field">
        <span>Ghi chú khác</span>
        <textarea className="input" rows={3} value={f.note} onChange={set('note')} readOnly={!editable || noteLocked} maxLength={1000} placeholder={editable ? 'Chỉ nhân viên thấy, CTV không thấy' : '—'} />
        {editable && noteLocked && <small className="muted">Đang bật Ẩn thông tin nên khoá sửa ghi chú có SĐT. Tắt nút gạt ở thanh trên để sửa.</small>}
      </label>
      {editable && (
        <div className="row-wrap">
          <Button type="submit" loading={busy === 'profile'} disabled={!dirty}>
            Lưu
          </Button>
          {dirty && (
            <Button variant="ghost" type="button" onClick={() => setF(init)}>
              Huỷ
            </Button>
          )}
        </div>
      )}
    </form>
  )
}
