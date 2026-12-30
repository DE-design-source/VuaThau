// Nhà thầu dùng app (/nha-thau-app, admin + sale): thêm tài khoản nhà thầu (đăng nhập app bằng SĐT), xem số dự án, nhật ký.
// Nhà thầu tự đăng dự án + chụp nhật ký thi công trên app (đợt 1, 23/11/2026).
import { useState } from 'react'
import { Link } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useAuth from '@/hooks/useAuth'
import ntApi from '@/api/ntApi'
import { Button, PageHead, PageState, Pill } from '@/components/ui'
import { displayCompanyName, vnDate, vnTime } from '@/utils/format'
import NtTabs from '@/components/ui/NtTabs'

const EMPTY = { phone: '', name: '', company: '' }
// SĐT di động như máy chủ nhận (ValidMobile): đúng 10 số, bắt đầu bằng 0; "+84" / "84" đổi về 0
const phoneDigits = (s) => {
  const d = String(s || '').replace(/\D/g, '')
  return d.startsWith('84') && d.length === 11 ? '0' + d.slice(2) : d
}
const MOBILE = /^0\d{9}$/
/** Lỗi từng ô của form Thêm nhà thầu (góp ý #69: nói rõ thiếu gì thay vì khoá nút im lặng). */
const checkNT = (f) => {
  const d = phoneDigits(f.phone)
  return {
    phone: !d ? 'Nhập số điện thoại nhà thầu dùng để đăng nhập app.' : !MOBILE.test(d) ? 'Số điện thoại chưa đúng: cần 10 số, bắt đầu bằng 0.' : '',
    name: f.name.trim() ? '' : 'Nhập tên người liên hệ.',
    company: '',
  }
}

export default function NtPage() {
  const { data: d, err, reload } = usePage(() => ntApi.list())
  const [act, busy] = useAct(reload)
  // sửa SĐT phụ: chỉ admin (sale xem danh sách, thêm nhà thầu)
  const { role } = useAuth()
  const [f, setF] = useState(EMPTY)
  const [seen, setSeen] = useState({}) // ô đã rời (blur) hoặc đã bấm Thêm: mới hiện lỗi
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value })
  const errs = checkNT(f)
  const errOf = (k) => (seen[k] || seen.all ? errs[k] : '')
  const blur = (k) => () => setSeen((x) => ({ ...x, [k]: true }))
  const errProps = (k) => ({ onBlur: blur(k), 'aria-invalid': Boolean(errOf(k)), 'aria-describedby': errOf(k) ? `nt-add-${k}-err` : undefined, className: `input ${errOf(k) ? 'input-error' : ''}`.trim() })
  const errLine = (k) => (errOf(k) ? <small id={`nt-add-${k}-err`} className="field-error">{errOf(k)}</small> : null)
  if (!d) return <PageState err={err} retry={reload} />
  const rows = d.rows || []
  return (
    <section className="stack">
      <NtTabs />
      <PageHead title="Nhà thầu" sub={`${rows.length} nhà thầu · tự đăng dự án và chụp nhật ký thi công trên app Vua Thầu Map`} />
      <form
        className="card stack narrow"
        noValidate
        onSubmit={(e) => {
          e.preventDefault()
          const bad = Object.keys(errs).find((k) => errs[k])
          if (bad) {
            setSeen({ all: true })
            e.currentTarget.elements[bad]?.focus()
            return
          }
          act('add', () => ntApi.add(f)).then((j) => {
            if (!j) return
            setF(EMPTY)
            setSeen({})
          })
        }}
      >
        <h2>Thêm nhà thầu</h2>
        <p className="muted">
          Nhà thầu mở app Vua Thầu Map, nhập số điện thoại này là vào giao diện nhà thầu (không cần mật khẩu). Ô có dấu <b className="req">*</b> là bắt
          buộc.
        </p>
        <div className="grid-2 tight">
          <label className="field">
            <span>
              Số điện thoại <b className="req">*</b>
            </span>
            <input name="phone" inputMode="tel" autoComplete="off" value={f.phone} onChange={set('phone')} placeholder="Nhập SĐT 10 số" {...errProps('phone')} />
            {errLine('phone')}
          </label>
          <label className="field">
            <span>
              Người liên hệ <b className="req">*</b>
            </span>
            <input name="name" autoComplete="off" value={f.name} onChange={set('name')} placeholder="Tên người liên hệ" {...errProps('name')} />
            {errLine('name')}
          </label>
        </div>
        <label className="field">
          <span>
            Tên công ty / cá nhân <small className="muted">(không bắt buộc)</small>
          </span>
          <input name="company" autoComplete="off" value={f.company} onChange={set('company')} placeholder="Tên công ty hoặc cá nhân" {...errProps('company')} />
        </label>
        <Button type="submit" loading={busy === 'add'}>
          Thêm nhà thầu
        </Button>
      </form>
      <div className="card">
        {rows.length ? (
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Nhà thầu</th>
                  <th>Số điện thoại</th>
                  <th>SĐT phụ</th>
                  <th className="num">Dự án</th>
                  <th className="num">Nhật ký</th>
                  <th>Cập nhật gần nhất</th>
                  <th>Tạo lúc</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.id}>
                    <td>
                      {/* trang chi tiết nhà thầu (dự án, nhật ký, hoạt động): chỉ admin vào được, sale chỉ xem tên */}
                      {role === 'admin' ? (
                        <Link to={`/contractors/${encodeURIComponent(r.phone)}`}>
                          <strong>{displayCompanyName(r.company) || r.name}</strong>
                        </Link>
                      ) : (
                        <strong>{displayCompanyName(r.company) || r.name}</strong>
                      )}{' '}
                      {r.locked === 1 && <Pill tone="bad">Đã khoá</Pill>}
                      {r.company && <small className="muted d-block">{r.name}</small>}
                    </td>
                    <td className="nowrap">{r.phone}</td>
                    <td>
                      <AltPhones row={r} act={act} busy={busy} editable={role === 'admin'} />
                    </td>
                    <td className="num">{r.projects}</td>
                    <td className="num">{r.logs}</td>
                    <td className="nowrap">{r.last_log ? vnTime(r.last_log) : <span className="muted">Chưa có</span>}</td>
                    <td className="muted nowrap">{vnDate(r.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <p className="muted">Chưa có nhà thầu nào. Thêm ở trên.</p>
        )}
      </div>
    </section>
  )
}

/** SĐT phụ của 1 nhà thầu: bảng hiệu công trình ghi số khác số đăng nhập -> gán để app nhà thầu thấy công trình đó. */
function AltPhones({ row, act, busy, editable }) {
  const [edit, setEdit] = useState(null)
  const [bad, setBad] = useState('')
  const list = row.alt_phones || []
  const key = `alt-${row.id}`
  const close = () => {
    setEdit(null)
    setBad('')
  }
  if (edit === null) {
    return (
      <span className="nt-alt">
        {list.length ? <span className="nt-alt-list">{list.join(', ')}</span> : <span className="muted">Chưa có</span>}
        {editable && (
          <button type="button" className="link-button" onClick={() => setEdit(list.join(', '))}>
            Sửa
          </button>
        )}
      </span>
    )
  }
  return (
    <form
      className="inline"
      onSubmit={(e) => {
        e.preventDefault()
        const phones = edit.split(/[,;\n]+/).map((s) => s.trim()).filter(Boolean)
        const wrong = phones.find((p) => !MOBILE.test(phoneDigits(p)))
        if (wrong) {
          setBad(`SĐT phụ "${wrong}" chưa đúng: cần 10 số, bắt đầu bằng 0.`)
          return
        }
        setBad('')
        act(key, () => ntApi.setAltPhones(row.id, phones)).then((j) => j && close())
      }}
    >
      <input
        className={`input ${bad ? 'input-error' : ''}`.trim()}
        inputMode="tel"
        value={edit}
        onChange={(e) => setEdit(e.target.value)}
        placeholder="0973 234 050, …"
        aria-label={`SĐT phụ của ${row.name}`}
        aria-invalid={Boolean(bad)}
        autoFocus
      />
      <Button type="submit" loading={busy === key}>
        Lưu
      </Button>
      <button type="button" className="link-button" onClick={close}>
        Huỷ
      </button>
      {bad && <small className="field-error d-block">{bad}</small>}
    </form>
  )
}
