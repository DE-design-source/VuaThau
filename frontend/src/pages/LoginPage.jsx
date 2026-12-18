import { useEffect, useState } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router-dom'
import useAuth from '@/hooks/useAuth'
import { Button, Icon, Input } from '@/components/ui'
import { Mark } from '@/components/layout/Header'
import { STAFF_HOME } from '@/redux/slices/authSlice'
import authApi from '@/api/authApi'
import configApi from '@/api/configApi'
import { toast } from '@/services/toast'

// Đăng nhập (góp ý 24/11/2026): chọn vai trò trước.
//   Cộng tác viên / Nhà thầu: nhập SĐT -> kiểm tra trên máy chủ (đúng vai trò, đã có tài khoản) -> mở app web /app/
//     đăng nhập sẵn (link /app/?as=..., SĐT qua sessionStorage). CTV chưa có tài khoản đăng ký trong app; nhà thầu chưa có thì
//     mở form Đăng ký nhà thầu.
//   Quản lý (admin, kế toán, sale, người kiểm duyệt): tên đăng nhập + mật khẩu.
//   Thẩm định (16/12/2026): thẩm định viên là CTV được admin bật quyền thẩm định; nhập SĐT, vào web quản lý (giao diện
//     kiểu admin: Công trình, Bản đồ, Cộng tác viên, Nhà thầu). Chụp ảnh / thẩm định tại công trình vẫn dùng app.
const ROLES = [
  { key: 'ctv', title: 'Cộng tác viên', icon: 'pin' },
  { key: 'nhathau', title: 'Nhà thầu', icon: 'houses' },
  { key: 'staff', title: 'Quản lý', icon: 'staff' },
  { key: 'thamdinh', title: 'Thẩm định', icon: 'check' },
]

/** Trang đang mở lúc bị chuyển sang đăng nhập, kèm cả bộ lọc (?status=...&page=...). */
const backUrl = (from) => (from?.pathname ? from.pathname + (from.search || '') + (from.hash || '') : '')
const onlyDigits = (s) => s.replace(/\D/g, '')

export default function LoginPage() {
  const { isAuthenticated, isLoading, error, login, phoneLogin, clearError } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [role, setRole] = useState(() => {
    try {
      return localStorage.getItem('login-role') || ''
    } catch {
      return ''
    }
  })
  const [form, setForm] = useState({ login: '', password: '' })
  const [phone, setPhone] = useState('')
  const [phoneState, setPhoneState] = useState({ busy: false, err: '', switchTo: '', ntNew: false })
  const [ntForm, setNtForm] = useState('')

  useEffect(() => {
    configApi
      .get()
      .then((r) => setNtForm(r?.data?.nt_form || ''))
      .catch(() => {})
  }, [])

  if (isAuthenticated) return <Navigate to={backUrl(location.state?.from) || '/'} replace />

  const pick = (k) => {
    setRole(k)
    setPhoneState({ busy: false, err: '', switchTo: '', ntNew: false })
    if (error) clearError()
    try {
      localStorage.setItem('login-role', k)
    } catch {
      /* trình duyệt chặn lưu: lần sau chọn lại */
    }
  }

  const change = (e) => {
    setForm((f) => ({ ...f, [e.target.name]: e.target.value }))
    if (error) clearError()
  }

  const submit = async (e) => {
    e.preventDefault()
    if (!form.login.trim() || !form.password) return
    try {
      const r = await login({ login: form.login.trim(), password: form.password, as: role })
      navigate(backUrl(location.state?.from) || STAFF_HOME[r.user?.role] || '/', { replace: true })
      toast(`Đăng nhập thành công. Chào ${r.user?.name || r.user?.username || 'bạn'}!`)
    } catch (err) {
      // câu báo nằm trong auth.error (hiện dưới ô), báo thêm 1 dòng nổi
      toast(typeof err === 'string' ? err : err?.message || 'Chưa đăng nhập được, thử lại nhé.')
    }
  }

  // SĐT gửi sang app qua sessionStorage (cùng tab), không đặt trong link: không lộ trên thanh địa chỉ, lịch sử (18/12/2026)
  const goApp = (as, p) => {
    try {
      sessionStorage.setItem('vuathau.appPhone', p)
    } catch {
      /* trình duyệt chặn lưu: app mở trang đăng nhập, nhập lại SĐT */
    }
    window.location.assign(`/app/?as=${as}`)
  }

  const submitPhone = async (e, as = role) => {
    e?.preventDefault()
    const p = phone.trim()
    if (onlyDigits(p).length < 9) return
    setPhoneState({ busy: true, err: '', switchTo: '', ntNew: false })
    try {
      if (as === 'thamdinh') {
        const r = await phoneLogin({ phone: p })
        navigate(backUrl(location.state?.from) || STAFF_HOME.thamdinh, { replace: true })
        toast(`Đăng nhập thành công. Chào ${r.user?.name || r.user?.username || 'bạn'}!`)
        return
      }
      const r = await authApi.phone({ phone: p, as })
      if (r?.data?.registered || as === 'ctv') {
        // đã có tài khoản (hoặc CTV mới: app mở trang Đăng ký, điền sẵn SĐT)
        toast('Đang mở app Vua Thầu Map…')
        goApp(as, r?.data?.phone || p)
        return
      }
      setPhoneState({ busy: false, err: '', switchTo: '', ntNew: true, ntPending: !!r?.data?.nt_pending })
      toast(r?.data?.nt_pending ? 'Hồ sơ nhà thầu của số này đang chờ xác minh.' : 'Số này chưa có tài khoản nhà thầu.')
    } catch (err) {
      const m = (typeof err === 'string' ? err : err?.message) || 'Có lỗi xảy ra.'
      toast(m)
      setPhoneState({ busy: false, err: m, switchTo: m.includes('"Nhà thầu"') ? 'nhathau' : m.includes('"Cộng tác viên"') ? 'ctv' : '', ntNew: false })
    }
  }

  const cur = ROLES.find((r) => r.key === role)

  return (
    <div className="login">
      <aside className="login-art" aria-hidden="true">
        {/* góp ý 16/12/2026: bỏ hết chữ giới thiệu, chỉ để logo giữa khung */}
        <div className="login-brand login-brand-center">
          <Mark height={72} />
        </div>
        <small className="login-foot">App CTV · App nhà thầu · Web quản lý</small>
      </aside>

      <section className="login-form">
        <div className="login-box">
          <div className="login-head">
            <h1>Đăng nhập</h1>
            <p className="muted">Bạn là ai? Chọn 1 ô để tiếp tục.</p>
          </div>

          <div className="role-pick" role="radiogroup" aria-label="Vai trò">
            {ROLES.map((r) => (
              <button
                key={r.key}
                type="button"
                role="radio"
                aria-checked={role === r.key}
                className={`role-card${role === r.key ? ' on' : ''}`}
                onClick={() => pick(r.key)}
              >
                <span className="role-ico" aria-hidden="true">
                  <Icon name={r.icon} size={20} />
                </span>
                <b>{r.title}</b>
              </button>
            ))}
          </div>

          {role === 'staff' && (
            <form className="stack" onSubmit={submit} noValidate>
              <Input label="Tên đăng nhập hoặc số điện thoại" name="login" autoComplete="username" value={form.login} onChange={change} autoFocus />
              <Input label="Mật khẩu" name="password" type="password" autoComplete="current-password" value={form.password} onChange={change} />
              {error && <p className="field-error">{error}</p>}
              <Button type="submit" loading={isLoading} disabled={!form.login.trim() || !form.password}>
                Đăng nhập
              </Button>
            </form>
          )}

          {(role === 'ctv' || role === 'nhathau' || role === 'thamdinh') && (
            <form className="stack" onSubmit={submitPhone} noValidate>
              <Input
                label="Số điện thoại"
                name="phone"
                type="tel"
                inputMode="tel"
                autoComplete="tel"
                placeholder="0901234567"
                value={phone}
                onChange={(e) => {
                  setPhone(e.target.value)
                  setPhoneState({ busy: false, err: '', switchTo: '', ntNew: false })
                }}
                autoFocus
              />
              {/* slide 16/12/2026: ô Thẩm định bỏ dòng giải thích dưới ô SĐT */}
              {role !== 'thamdinh' && (
                <p className="muted small">
                  {role === 'ctv'
                    ? 'Không cần mật khẩu. Chưa có tài khoản thì app chuyển sang đăng ký.'
                    : 'Không cần mật khẩu. Dùng số điện thoại Vua Thầu đã cấp cho công ty bạn.'}
                </p>
              )}
              {phoneState.err && <p className="field-error">{phoneState.err}</p>}
              {phoneState.switchTo && (
                <Button
                  type="button"
                  variant="secondary"
                  onClick={(e) => {
                    pick(phoneState.switchTo)
                    submitPhone(e, phoneState.switchTo)
                  }}
                >
                  Chuyển sang {phoneState.switchTo === 'nhathau' ? 'Nhà thầu' : 'Cộng tác viên'} và đăng nhập
                </Button>
              )}
              {phoneState.ntNew && (
                <div className="role-note">
                  <b>{phoneState.ntPending ? 'Vua Thầu đang xác minh hồ sơ nhà thầu của bạn.' : 'Số này chưa có tài khoản nhà thầu.'}</b>
                  <span>
                    {phoneState.ntPending
                      ? 'Đã nhận đăng ký của số này. Xác minh xong, tài khoản tự có, bạn nhập lại số này để vào.'
                      : 'Đăng ký nhà thầu, Vua Thầu xác minh xong là tài khoản tự có theo số điện thoại này.'}
                  </span>
                  {ntForm && !phoneState.ntPending && (
                    <a className="btn btn-secondary" href={ntForm} target="_blank" rel="noreferrer">
                      Đăng ký nhà thầu
                    </a>
                  )}
                </div>
              )}
              <Button type="submit" loading={phoneState.busy} disabled={onlyDigits(phone).length < 9}>
                Tiếp tục
              </Button>
            </form>
          )}

          {!cur && <p className="muted small">CTV và nhà thầu vào bằng số điện thoại, dùng được trên điện thoại (app Android, iPhone) và trình duyệt.</p>}

          {/* khách (free user): xem Bản đồ công khai, Xem quy hoạch mà không cần tài khoản */}
          <div className="login-guest">
            <span className="muted small">Chưa cần tài khoản?</span>
            <Link className="btn btn-secondary" to="/ban-do">
              <Icon name="map" size={18} /> Xem bản đồ công trình
            </Link>
            <Link className="login-guest-link" to="/quy-hoach">
              Xem quy hoạch
            </Link>
          </div>
        </div>
      </section>
    </div>
  )
}
