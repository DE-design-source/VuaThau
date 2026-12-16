// Danh sách cộng tác viên (/ctvs): tìm theo tên, SĐT, email, ghi chú; lọc theo khu vực, chức năng, tài khoản ngân hàng, ngày đăng ký.
// Cột: SĐT (CTV Messenger chưa có SĐT: "Chưa có SĐT" + thẻ Messenger), khu vực (admin chọn / sửa nhanh tại bảng, không thì
// tỉnh chụp nhiều nhất, không thì đoán theo địa chỉ), chức năng, số tài khoản (chỉ 4 số cuối), số hồ sơ, tiền, ghi chú.
// Admin, người kiểm duyệt: tạo tài khoản CTV (đăng nhập app bằng SĐT + mật khẩu admin đặt).
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useDraft from '@/hooks/useDraft'
import useAct from '@/hooks/useAct'
import useAuth from '@/hooks/useAuth'
import useCfg from '@/hooks/useCfg'
import ctvApi from '@/api/ctvApi'
import { toast } from '@/services/toast'
import { Button, DateRange, Empty, Filters, Icon, PageHead, PageState, Pager, Pill, Select } from '@/components/ui'
import { bankParts, money, vnDate } from '@/utils/format'

const APP_URL = 'https://map.vuathau.com.vn/tai-app'
const EMPTY = { name: '', phone: '', password: '', bank_name: '', bank_no: '', bank_owner: '' }

// Mật khẩu 6 số, dễ đọc qua điện thoại / Zalo
function randomPin() {
  const a = new Uint32Array(1)
  crypto.getRandomValues(a)
  return String(a[0] % 1000000).padStart(6, '0')
}

function AddCtv({ reload, onClose }) {
  const [act, busy] = useAct(reload)
  const cfg = useCfg()
  const [f, setF] = useState(() => ({ ...EMPTY, password: randomPin() }))
  const [done, setDone] = useState(null) // { id, name, phone, password }
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value })
  const phoneOk = /^(0|\+84)\d{9,10}$/.test(f.phone.replace(/[\s.-]/g, ''))

  if (done) {
    const text = `Tài khoản app Vua Thầu Map của ${done.name}:\n- Tải app (Android): ${APP_URL}\n- Đăng nhập: SĐT ${done.phone}\n- Mật khẩu: ${done.password}\nĐăng nhập xong vào Tài khoản để thêm / kiểm tra tài khoản ngân hàng nhận tiền.`
    return (
      <div className="card stack">
        <h2>Đã tạo tài khoản CTV {done.name}</h2>
        <p className="muted">Gửi nội dung dưới cho CTV qua Zalo / tin nhắn:</p>
        <textarea className="input mono" rows={5} readOnly value={text} onFocus={(e) => e.target.select()} />
        <div className="row-wrap">
          <Button
            onClick={() =>
              (navigator.clipboard?.writeText(text) ?? Promise.reject()).then(
                () => toast('Đã chép nội dung, dán vào Zalo / tin nhắn để gửi CTV.'),
                () => toast('Trình duyệt không cho chép. Bấm vào khung chữ rồi nhấn Ctrl + C.'),
              )
            }
          >
            <Icon name="check" size={16} /> Chép nội dung
          </Button>
          <Link className="btn btn-secondary" to={`/ctvs/${done.id}`}>
            Mở trang CTV
          </Link>
          <Button
            variant="ghost"
            onClick={() => {
              setDone(null)
              setF({ ...EMPTY, password: randomPin() })
            }}
          >
            Tạo thêm CTV khác
          </Button>
          <Button variant="ghost" onClick={onClose}>
            Đóng
          </Button>
        </div>
      </div>
    )
  }

  return (
    <form
      className="card stack"
      onSubmit={(e) => {
        e.preventDefault()
        act('add', () => ctvApi.add(f)).then(
          (j) => j?.user && setDone({ id: j.user.id, name: j.user.name, phone: j.user.username, password: f.password }),
        )
      }}
    >
      <div className="row-between">
        <h2>Tạo tài khoản CTV</h2>
        <Button variant="ghost" type="button" onClick={onClose} aria-label="Đóng">
          <Icon name="x" />
        </Button>
      </div>
      <p className="muted">CTV đăng nhập app bằng số điện thoại và mật khẩu này. Ngân hàng có thể để trống, CTV tự thêm trong app.</p>
      <div className="grid-2 tight">
        <label className="field">
          <span>Họ tên</span>
          <input className="input" value={f.name} onChange={set('name')} autoComplete="off" />
        </label>
        <label className="field">
          <span>Số điện thoại (dùng để đăng nhập)</span>
          <input className="input" inputMode="tel" value={f.phone} onChange={set('phone')} autoComplete="off" />
          {f.phone && !phoneOk && <small className="text-bad">SĐT 10-11 số, bắt đầu bằng 0 hoặc +84</small>}
        </label>
        <label className="field">
          <span>Mật khẩu (từ 6 ký tự)</span>
          <span className="row-wrap">
            <input className="input mono" value={f.password} onChange={set('password')} autoComplete="new-password" />
            <Button variant="ghost" type="button" onClick={() => setF({ ...f, password: randomPin() })}>
              Tạo mật khẩu khác
            </Button>
          </span>
        </label>
      </div>
      <details>
        <summary className="muted">Tài khoản ngân hàng nhận tiền (không bắt buộc)</summary>
        <div className="grid-2 tight" style={{ marginTop: 12 }}>
          <label className="field">
            <span>Ngân hàng</span>
            <Select
              ariaLabel="Ngân hàng"
              value={f.bank_name}
              onChange={(v) => setF({ ...f, bank_name: v })}
              options={[{ value: '', label: 'Chưa chọn' }, ...(cfg?.banks || []).map((b) => ({ value: b, label: b }))]}
            />
          </label>
          <label className="field">
            <span>Số tài khoản</span>
            <input className="input" inputMode="numeric" value={f.bank_no} onChange={set('bank_no')} />
          </label>
          <label className="field">
            <span>Chủ tài khoản</span>
            <input className="input" value={f.bank_owner} onChange={set('bank_owner')} />
          </label>
        </div>
      </details>
      <Button type="submit" loading={busy === 'add'} disabled={!f.name.trim() || !phoneOk || f.password.length < 6}>
        Tạo tài khoản
      </Button>
    </form>
  )
}

const BANK_OPTS = [
  { value: '', label: 'Tất cả' },
  { value: 'co', label: 'Đã có' },
  { value: 'chua', label: 'Chưa có' },
]
const PHONE_RE = /^\+?\d[\d\s.]{7,}$/

/** Che số tài khoản, chỉ để 4 số cuối: "••••9152" (góp ý #62; máy chủ đã che, che thêm phòng dữ liệu cũ). */
const maskNo = (s = '') =>
  String(s).replace(/\d[\d\s.-]{3,}\d/g, (m) => {
    const d = m.replace(/\D/g, '')
    return d.length < 5 ? m : `••••${d.slice(-4)}`
  })

/** SĐT gọi được; CTV Messenger chưa có SĐT (đăng nhập "mess_..."): "Chưa có SĐT" + thẻ Messenger, không hiện mã mess_ (góp ý #60). */
function PhoneCell({ r }) {
  const login = String(r.username || '')
  const phone = r.phone ?? (PHONE_RE.test(login) ? login : '')
  const mess = r.messenger || login.startsWith('mess_')
  const tel = String(phone).replace(/[^\d+]/g, '')
  if (phone) {
    return (
      <>
        {tel ? <a href={`tel:${tel}`}>{phone}</a> : phone}
        {mess && !PHONE_RE.test(login) && <small className="muted d-block">SĐT bên Messenger</small>}
      </>
    )
  }
  return (
    <>
      <span className="muted">Chưa có SĐT</span>
      {mess && (
        <Link className="d-block" to={`/ctvs/${r.id}`} title="CTV liên hệ qua Messenger. Mở trang CTV để xem thông tin Messenger và nhập SĐT.">
          <Pill tone="wait">Messenger</Pill>
        </Link>
      )}
    </>
  )
}

const VI = new Intl.Collator('vi')
const REGION_HINT = { cong_trinh: 'Tự tính: tỉnh CTV chụp nhiều công trình nhất', dia_chi: 'Tự tính: đoán theo địa chỉ', admin: 'Admin chọn' }
const REGION_SUB = { cong_trinh: 'tự tính', dia_chi: 'theo địa chỉ' }

/** Khu vực: admin chọn, không thì tỉnh chụp nhiều nhất, không thì đoán theo địa chỉ (góp ý #61). Admin sửa nhanh tại bảng. */
function RegionCell({ r, provName, provOpts, admin, act, busy }) {
  const src = r.region_src || (r.region ? (r.region_auto ? 'cong_trinh' : 'admin') : '')
  const name = provName[r.region] || r.region
  if (!admin) {
    return r.region ? (
      <span title={REGION_HINT[src]}>
        {name}
        {REGION_SUB[src] && <small className="muted d-block">{REGION_SUB[src]}</small>}
      </span>
    ) : (
      <span className="muted">—</span>
    )
  }
  // nguồn (tự tính / theo địa chỉ) ghi 1 lần trong ô chọn, không lặp thêm dòng nhỏ bên dưới (audit 12/2026)
  const auto = src === 'admin' ? 'Tự tính' : r.region ? `${name} (${REGION_SUB[src] || 'tự tính'})` : 'Chưa rõ'
  return (
    <span title={REGION_HINT[src]}>
      <Select
        variant="cell"
        ariaLabel={`Khu vực của ${r.name}`}
        value={src === 'admin' ? r.region : ''}
        options={[{ value: '', label: auto }, ...provOpts]}
        disabled={busy === `reg${r.id}`}
        onChange={(v) => v !== (src === 'admin' ? r.region : '') && act(`reg${r.id}`, () => ctvApi.setRegion(r.id, v))}
      />
    </span>
  )
}

export default function CtvListPage() {
  const [sp, setSp] = useSearchParams()
  const cur = { q: sp.get('q') || '', region: sp.get('region') || '', kind: sp.get('kind') || '', bank: sp.get('bank') || '', status: sp.get('status') || '', from: sp.get('from') || '', to: sp.get('to') || '', page: sp.get('page') || '' }
  const { data: d, err, busy, reload } = usePage(() => ctvApi.list(cur), [cur.q, cur.region, cur.kind, cur.bank, cur.status, cur.from, cur.to, cur.page])
  const [dr, setDr, dirty] = useDraft({ q: cur.q, region: cur.region, kind: cur.kind, bank: cur.bank, status: cur.status, from: cur.from, to: cur.to })
  const { role } = useAuth()
  // tạo CTV, sửa khu vực: admin + người kiểm duyệt; sale chỉ xem liên hệ, không thấy tiền (phân quyền v0.5)
  const admin = role === 'admin' || role === 'kiemduyet'
  const sale = role === 'sale' || role === 'thamdinh' // thẩm định viên xem như sale (slide 16/12/2026)
  const cfg = useCfg()
  const [adding, setAdding] = useState(false)
  const [act, actBusy] = useAct(reload)
  if (!d) return <PageState err={err} retry={reload} />
  const rows = d.rows || []
  const facets = d.facets || {}
  const provName = Object.fromEntries((cfg?.provinces || []).map((p) => [p.code, p.name]))
  // ô sửa khu vực: chỉ 34 tỉnh chuẩn (theo mã), xếp theo chữ cái tiếng Việt
  const provOpts = (cfg?.provinces || []).map((p) => ({ value: p.code, label: p.name })).sort((a, b) => VI.compare(a.label, b.label))
  // đổi bộ lọc: về trang 1
  const go = (patch) => {
    const next = { ...cur, page: '', ...patch }
    setSp(Object.fromEntries(Object.entries(next).filter(([k, v]) => v && !(k === 'page' && Number(v) <= 1))))
  }
  const opts = (list = [], all = 'Tất cả') => [{ value: '', label: all }, ...list.map((x) => ({ value: x.value, label: `${x.label} (${x.count})` }))]
  const selects = [
    // tỉnh theo chữ cái tiếng Việt (Đ sau D), "Chưa rõ khu vực" (value "-") luôn cuối
    { key: 'region', label: 'Khu vực', options: opts([...(facets.regions || [])].sort((a, b) => (a.value === '-') - (b.value === '-') || VI.compare(a.label, b.label)), 'Mọi khu vực') },
    { key: 'kind', label: 'Chức năng', options: opts(facets.kinds, 'Mọi chức năng') },
    { key: 'bank', label: 'Tài khoản NH', options: BANK_OPTS },
    // Tích cực: từ 10 công trình trong 30 ngày; Đã đăng ký: còn lại (đăng ký qua Messenger / form tuyển, có SĐT)
    {
      key: 'status',
      label: 'Trạng thái',
      options: [
        { value: '', label: 'Tất cả' },
        { value: 'tich_cuc', label: 'Tích cực (từ 10 công trình / 30 ngày)' },
        { value: 'dang_ky', label: 'Đã đăng ký' },
      ],
    },
  ]
  const filtered = Boolean(cur.q || cur.region || cur.kind || cur.bank || cur.status || cur.from || cur.to)

  return (
    <section className="stack">
      {/* tài khoản CTV đã tự xoá vẫn hiện ở đây (còn hồ sơ, tiền) nhưng trang Công trình / Bản đồ không đếm: ghi rõ để 2 số khớp */}
      <PageHead
        title="Cộng tác viên"
        sub={`${d.found} người${filtered ? ' theo bộ lọc' : facets.deleted ? ` (${d.found - facets.deleted} đang dùng + ${facets.deleted} đã xoá tài khoản)` : ''}. CTV tự đăng ký trên app, hoặc admin tạo tài khoản ở đây.`}
      >
        {admin && !adding && (
          <Button onClick={() => setAdding(true)}>
            <Icon name="plus" size={16} /> Tạo tài khoản CTV
          </Button>
        )}
      </PageHead>
      {adding && <AddCtv reload={reload} onClose={() => setAdding(false)} />}
      <Filters
        q={dr.q}
        onQ={(q) => setDr({ q })}
        placeholder="Tìm tên, SĐT, email, ghi chú"
        onSubmit={() => (dirty ? go({ ...dr, q: dr.q.trim() }) : reload())}
        dirty={dirty}
        busy={busy}
        active={[cur.q, cur.region, cur.kind, cur.bank, cur.status, cur.from || cur.to].filter(Boolean).length}
        onClear={() => {
          setDr({ q: '', region: '', kind: '', bank: '', status: '', from: '', to: '' })
          setSp({})
        }}
      >
        {selects.map((x) => (
          <Select key={x.key} label={x.label} value={dr[x.key]} options={x.options} onChange={(v) => setDr({ [x.key]: v })} />
        ))}
        {/* mốc nhanh 7 ngày qua, 30 ngày qua... hoặc tự chọn 2 ngày */}
        <DateRange label="Ngày đăng ký" from={dr.from} to={dr.to} onChange={setDr} />
      </Filters>
      <div className="card">
        {rows.length ? (
          <div className="table-wrap">
            <table className="table ctv-table">
              <thead>
                <tr>
                  <th>CTV</th>
                  <th>Số điện thoại</th>
                  <th>Trạng thái</th>
                  <th>Địa chỉ</th>
                  <th>Ngày đăng ký</th>
                  <th>Khu vực</th>
                  <th>Chức năng</th>
                  <th>Số tài khoản</th>
                  <th className="num">Hồ sơ</th>
                  <th className="num">Chờ duyệt</th>
                  <th className="num">Đã duyệt</th>
                  {!sale && <th className="num">Đã trả</th>}
                  {!sale && <th className="num">Còn nợ</th>}
                  <th>Nộp gần nhất</th>
                  <th>Ghi chú</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => {
                  const b = bankParts(r.bank)
                  return (
                    <tr key={r.id}>
                      <td>
                        <Link to={`/ctvs/${r.id}`}>
                          <strong className="ctv-name">{r.name}</strong>
                          {r.appraiser && <Pill tone="ok">Thẩm định</Pill>}
                        </Link>{' '}
                        {r.locked === 1 && <Pill tone="bad">Đã khoá</Pill>}
                        {r.locked === 2 && <Pill>Đã xoá</Pill>}
                        {r.email && <small className="muted d-block">{r.email}</small>}
                      </td>
                      <td className="nowrap">
                        <PhoneCell r={r} />
                      </td>
                      <td className="nowrap">
                        {r.active ? <Pill tone="ok">Tích cực</Pill> : <Pill>Đã đăng ký</Pill>}
                        <small className="muted d-block">{r.recent} hồ sơ / 30 ngày</small>
                      </td>
                      <td className="ctv-addr-col" title={r.address || ''}>
                        {r.address || <span className="muted">—</span>}
                      </td>
                      <td className="nowrap">{vnDate(r.created_at) || '—'}</td>
                      <td className="nowrap">
                        <RegionCell r={r} provName={provName} provOpts={provOpts} admin={admin} act={act} busy={actBusy} />
                      </td>
                      <td className="nowrap">{r.kind || '—'}</td>
                      <td className="nowrap" title={r.bank ? 'Số tài khoản đầy đủ: mở trang CTV' : undefined}>
                        {b.no ? (
                          <>
                            {maskNo(b.no)} · {b.name}
                          </>
                        ) : r.bank ? (
                          <small>{maskNo(r.bank)}</small>
                        ) : (
                          <span className="muted">Chưa có</span>
                        )}
                      </td>
                      <td className="num">{r.houses}</td>
                      <td className="num">{r.waiting}</td>
                      <td className="num">{r.approved}</td>
                      {!sale && <td className="num">{money(r.paid)}</td>}
                      {!sale && <td className="num">{money(r.owed)}</td>}
                      <td className="muted nowrap">{vnDate(r.last_at) || '—'}</td>
                      <td className="ctv-note" title={r.note || ''}>
                        {r.note || <span className="muted">—</span>}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        ) : (
          <Empty title="Không tìm thấy cộng tác viên" text={filtered ? 'Thử bỏ bớt bộ lọc.' : undefined} />
        )}
        <Pager page={d.page} pages={d.pages} onGo={(p) => go({ page: String(p) })} />
      </div>
    </section>
  )
}
