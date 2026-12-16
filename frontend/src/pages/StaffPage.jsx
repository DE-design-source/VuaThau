// Nhân viên (/staff, chỉ admin): danh sách admin, kế toán, sale, người kiểm duyệt; thêm người, khoá, đặt lại mật khẩu.
// Thẩm định viên (16/12/2026): tài khoản CTV có quyền thẩm định, thêm ở đây bằng SĐT, không mật khẩu; đăng nhập app
// bằng SĐT (ô Thẩm định viên). SĐT đã là CTV thì máy chủ bật quyền cho CTV đó.
import { useState } from 'react'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useAuth from '@/hooks/useAuth'
import adminApi from '@/api/adminApi'
import userApi from '@/api/userApi'
import { Button, PageHead, PageState, Pill, Select } from '@/components/ui'
import { ROLE_LABEL } from '@/utils/format'
import { STAFF_PASSWORD_HINT, staffPasswordOk } from '@/utils/password'

const EMPTY = { login: '', name: '', role: 'ketoan', password: '' }

/** Ô mật khẩu mới: che ký tự, nút Hiện / Ẩn; autocomplete new-password (trình duyệt không tự điền mật khẩu đã lưu). */
function PasswordField({ value, onChange, placeholder, ariaLabel }) {
  const [show, setShow] = useState(false)
  return (
    <span className="pw-field">
      <input
        className="input"
        type={show ? 'text' : 'password'}
        autoComplete="new-password"
        placeholder={placeholder}
        aria-label={ariaLabel}
        value={value}
        onChange={onChange}
      />
      <button type="button" className="link-button" onClick={() => setShow(!show)} aria-pressed={show} aria-label={show ? 'Ẩn mật khẩu' : 'Hiện mật khẩu'}>
        {show ? 'Ẩn' : 'Hiện'}
      </button>
    </span>
  )
}

export default function StaffPage() {
  const { data: d, err, reload } = usePage(() => adminApi.staff(''))
  const [act, busy] = useAct(reload)
  const { user } = useAuth()
  const [f, setF] = useState(EMPTY)
  const td = f.role === 'thamdinh'
  const [pwFor, setPwFor] = useState({})
  if (!d) return <PageState err={err} retry={reload} />
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value })

  return (
    <section className="stack">
      <PageHead
        title="Nhân viên"
        sub="Tài khoản admin, kế toán, người kiểm duyệt và sale đăng nhập web này. Người kiểm duyệt duyệt hồ sơ, sửa giá, lập phiếu chi, quản lý CTV. Sale xem bản đồ, dự án, nhà thầu, liên hệ CTV (không thấy tiền). Thẩm định viên đăng nhập app bằng SĐT, chấm điểm thẩm định công trình."
      />
      <div className="card">
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Họ tên</th>
                <th>Đăng nhập</th>
                <th>Vai trò</th>
                <th>Trạng thái</th>
                <th>Mật khẩu mới</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {!d.rows?.length && (
                <tr>
                  <td colSpan={6} className="muted">
                    Chưa có nhân viên nào.
                  </td>
                </tr>
              )}
              {(d.rows || []).map((r) => (
                <tr key={r.id}>
                  <td>
                    <strong>{r.name}</strong>
                  </td>
                  <td>{r.username}</td>
                  <td>{r.appraiser ? 'Thẩm định viên (CTV)' : ROLE_LABEL[r.role] || r.role}</td>
                  <td className="nowrap">{r.locked ? <Pill tone="bad">Đã khoá</Pill> : <Pill tone="ok">Đang hoạt động</Pill>}</td>
                  <td>
                    {r.appraiser ? (
                      <span className="muted">Đăng nhập app bằng SĐT</span>
                    ) : (
                      <div className="row-wrap">
                        <PasswordField
                          placeholder={STAFF_PASSWORD_HINT}
                          ariaLabel={`Mật khẩu mới cho ${r.name}`}
                          value={pwFor[r.id] || ''}
                          onChange={(e) => setPwFor({ ...pwFor, [r.id]: e.target.value })}
                        />
                        <Button
                          variant="secondary"
                          disabled={!staffPasswordOk(pwFor[r.id])}
                          loading={busy === `pw${r.id}`}
                          onClick={() => act(`pw${r.id}`, () => userApi.setPassword(r.id, pwFor[r.id])).then((j) => j && setPwFor({ ...pwFor, [r.id]: '' }))}
                        >
                          Đặt
                        </Button>
                      </div>
                    )}
                  </td>
                  <td>
                    {r.id !== user?.id && (
                      <Button
                        variant="ghost"
                        loading={busy === `lock${r.id}`}
                        onClick={() =>
                          window.confirm(`${r.locked ? 'Mở khoá' : 'Khoá'} ${r.name}?`) &&
                          act(`lock${r.id}`, () => userApi.lock(r.id, !r.locked))
                        }
                      >
                        {r.locked ? 'Mở khoá' : 'Khoá'}
                      </Button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      <form
        className="card stack"
        onSubmit={(e) => {
          e.preventDefault()
          act('add', () => adminApi.addStaff(f)).then((j) => j && setF(EMPTY))
        }}
      >
        <h2>Thêm nhân viên</h2>
        <div className="grid-2 tight">
          <label className="field">
            <span>{td ? 'Số điện thoại (đăng nhập app)' : 'Tên đăng nhập (a-z, 0-9, _) hoặc SĐT'}</span>
            <input className="input" value={f.login} onChange={set('login')} autoComplete="off" />
          </label>
          <label className="field">
            <span>Họ tên</span>
            <input className="input" value={f.name} onChange={set('name')} />
          </label>
          <label className="field">
            <span>Vai trò</span>
            <Select
              ariaLabel="Vai trò"
              value={f.role}
              onChange={(v) => setF({ ...f, role: v })}
              options={[
                { value: 'ketoan', label: 'Kế toán' },
                { value: 'admin', label: 'Admin' },
                { value: 'kiemduyet', label: 'Người kiểm duyệt: duyệt hồ sơ, sửa giá, lập phiếu chi, quản lý CTV' },
                { value: 'sale', label: 'Sale: bản đồ, dự án, nhà thầu, liên hệ CTV (không thấy tiền)' },
                { value: 'thamdinh', label: 'Thẩm định viên: đăng nhập app bằng SĐT, chấm điểm công trình (không mật khẩu)' },
              ]}
            />
          </label>
          {!td && (
            <label className="field">
              <span>Mật khẩu ({STAFF_PASSWORD_HINT})</span>
              <PasswordField value={f.password} onChange={set('password')} />
            </label>
          )}
        </div>
        <Button type="submit" loading={busy === 'add'} disabled={!f.login || !f.name || (!td && !staffPasswordOk(f.password))}>
          {td ? 'Thêm thẩm định viên' : 'Thêm nhân viên'}
        </Button>
      </form>
    </section>
  )
}
