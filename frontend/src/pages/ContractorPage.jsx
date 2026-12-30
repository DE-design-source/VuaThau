// Chi tiết 1 nhà thầu (/contractors/:key, góp ý 23/11/2026, theo thiết kế "Chi tiết nhà thầu"):
//   đầu trang: logo chữ tắt, tên, nhãn Đã thẩm định, liên hệ; số công trình / đang thi công / hoàn thành;
//   hồ sơ năng lực (vai trò, kinh nghiệm, quy mô, giá trị, khu vực, lĩnh vực) từ form đăng ký;
//   danh sách dự án CTV đã chụp: tab Tất cả / Đang thi công / Hoàn thành, lọc theo bước thi công.
// 30/12/2026: có tài khoản app thì thêm trạng thái hoạt động, dòng thông tin tài khoản, dự án nhà thầu tự đăng
// (chung lưới, bấm thẻ lọc nhật ký theo dự án đó) và mục Nhật ký.
import { useEffect, useRef, useState } from 'react'
import useAuth from '@/hooks/useAuth'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import contractorApi from '@/api/contractorApi'
import { ActivityBadge, APPRAISED, AppraisedBadge, BackLink, Icon, PageState } from '@/components/ui'
import SiteCard from '@/components/explore/SiteCard'
import ContractorMerge from '@/components/explore/ContractorMerge'
import ContractorLogs from '@/components/explore/ContractorLogs'
import { cardProps } from '@/utils/siteTip'
import { displayCompanyName, gmapUrl, initials, vnDate, vnTime } from '@/utils/format'

const DONE = 'Bàn giao'
const STEPS = ['Chuẩn bị mặt bằng', 'Ép cọc, đào móng', 'Thi công móng', 'Xây phần thô', 'Xây tường, đổ mái', 'Điện nước âm tường', 'Hoàn thiện', 'Bàn giao']
const done = (p) => (p.stage || '').trim() === DONE
// dự án nhà thầu tự đăng trong app
const appDone = (p) => p.status === 'hoan_thanh'

function Fact({ label, children }) {
  return (
    <div className="nt-fact">
      <small>{label}</small>
      <b>{children || <span className="muted">—</span>}</b>
    </div>
  )
}

export default function ContractorPage() {
  const { key } = useParams()
  const { data: d, err, reload } = usePage(() => contractorApi.get(key), [key])
  const [tab, setTab] = useState('all')
  const [step, setStep] = useState('')
  const { user } = useAuth()
  const [verifying, setVerifying] = useState(false)
  const [verifyMsg, setVerifyMsg] = useState('')
  // ?du-an=<id>: bấm thẻ dự án tự đăng -> nhật ký chỉ của dự án đó, cuộn tới mục Nhật ký
  const [sp, setSp] = useSearchParams()
  const pick = Number(sp.get('du-an')) || 0
  const logBox = useRef(null)
  useEffect(() => {
    if (pick && d) logBox.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }, [pick, d])
  if (!d) return <PageState err={err} retry={reload} />
  const pf = d.profile || {}
  const acc = d.account
  const ps = d.projects || []
  const aps = d.app_projects || []
  const nDone = ps.filter(done).length + aps.filter(appDone).length
  const nAll = ps.length + aps.length
  const inTab = ps.filter((p) => (tab === 'all' ? true : tab === 'done' ? done(p) : !done(p)))
  const rows = step ? inTab.filter((p) => (p.stage || '').trim() === step) : inTab
  // dự án tự đăng không có bước thi công: lọc theo bước thì ẩn
  const appRows = step ? [] : aps.filter((p) => (tab === 'all' ? true : tab === 'done' ? appDone(p) : !appDone(p)))
  const picked = aps.find((p) => p.id === pick)
  const tel = (d.phone || '').replace(/[^\d+]/g, '')
  const tabs = [
    ['all', 'Tất cả', nAll],
    ['run', 'Đang thi công', nAll - nDone],
    ['done', 'Hoàn thành', nDone],
  ]

  return (
    <section className="stack">
      <BackLink className="nt-back" to="/contractors">
        ‹ Danh sách nhà thầu
      </BackLink>
      <div className="card nt-hero">
        <div className="nt-band" />
        <div className="nt-hero-main">
          <span className={`nt-logo ${d.status === APPRAISED ? 'on' : ''}`}>{initials(displayCompanyName(d.name))}</span>
          <div className="nt-hero-info">
            <h1>{displayCompanyName(d.name) || d.phone || 'Nhà thầu'}</h1>
            <p className="nt-meta">
              <AppraisedBadge status={d.status} />
              <ActivityBadge activity={d.activity} />
              <span className="muted">Nguồn: {[d.registered && !d.from_app && 'Form', d.photo && 'Ảnh CTV', (d.from_app || acc) && 'App'].filter(Boolean).join(', ')}</span>
              {d.kind && <span>{d.kind}</span>}
              {/* chỉ có tài khoản app (thêm tay): tháng tạo tài khoản */}
              <span className="muted">{d.registered || !d.photo ? `Tham gia ${vnDate(d.joined).slice(3)}` : `CTV chụp từ ${vnDate(d.joined)}`}</span>
            </p>
            {/* nhà thầu tự đăng ký trong app: admin / người kiểm duyệt xác minh ở đây (đăng ký qua form Lark thì tích trên Lark);
                thẩm định viên chỉ xem */}
            {d.from_app && !pf.verified && ['admin', 'kiemduyet'].includes(user?.role) && (
              <p className="nt-verify">
                <span className="muted">Tự đăng ký trong app, chờ xác minh.</span>
                <button
                  type="button"
                  className="btn btn-primary"
                  disabled={verifying}
                  onClick={async () => {
                    setVerifying(true)
                    try {
                      const r = await contractorApi.verify(d.key)
                      setVerifyMsg(r?.data?.message || 'Đã xác minh.')
                      reload()
                    } catch (e) {
                      setVerifyMsg(e.message)
                    } finally {
                      setVerifying(false)
                    }
                  }}
                >
                  {verifying ? 'Đang xác minh…' : 'Xác minh & cấp tài khoản'}
                </button>
              </p>
            )}
            {verifyMsg && <p className="muted">{verifyMsg}</p>}
            <p className="nt-contact">
              {pf.contact && (
                <span>
                  <Icon name="users" size={14} /> Đại diện: <b>{pf.contact}</b>
                </span>
              )}
              {d.phone && (
                <span>
                  📞 <a href={`tel:${tel}`}>{d.phone}</a> <em className="nt-zalo">Zalo</em>
                </span>
              )}
              {pf.email && <span>✉ {pf.email}</span>}
            </p>
          </div>
          <div className="nt-hero-side">
            <div className="nt-actions">
              {/* bản đồ Vua Thầu, lọc sẵn mọi công trình của nhà thầu này (góp ý 01/12/2026); /map chỉ admin, người kiểm duyệt */}
              {ps.length > 0 && ['admin', 'kiemduyet'].includes(user?.role) && (
                <Link className="btn btn-secondary" to={`/map?contractor=${encodeURIComponent(d.key)}`}>
                  <Icon name="map" size={16} /> Xem bản đồ
                </Link>
              )}
              {tel && (
                <a className="btn nt-add" href={`tel:${tel}`}>
                  Gọi nhà thầu
                </a>
              )}
            </div>
            <div className="nt-stats">
              <div>
                <b>{nAll}</b>
                <small>Công trình</small>
              </div>
              <div>
                <b>{nAll - nDone}</b>
                <small>Đang thi công</small>
              </div>
              <div>
                <b>{nDone}</b>
                <small>Hoàn thành</small>
              </div>
            </div>
          </div>
        </div>
        <div className="nt-facts">
          <Fact label="Vai trò">{d.role}</Fact>
          <Fact label="Kinh nghiệm">{d.exp}</Fact>
          <Fact label="Quy mô nhân sự">{pf.staff}</Fact>
          <Fact label="Giá trị công trình">{d.value_range}</Fact>
          <Fact label="Khu vực thi công">{d.areas}</Fact>
        </div>
        {acc && (
          <div className="nt-facts">
            <Fact label="Tài khoản app">{acc.locked ? 'Đã khoá' : 'Đang mở'}</Fact>
            <Fact label="Mở app gần nhất">{acc.last_seen && `${vnTime(acc.last_seen)}${acc.app_version ? ` · bản ${acc.app_version}` : ''}`}</Fact>
            <Fact label="Nhật ký gần nhất">{acc.last_log && vnTime(acc.last_log)}</Fact>
            <Fact label="Dự án tự đăng">{String(acc.projects)}</Fact>
            <Fact label="Nhật ký">{String(acc.logs)}</Fact>
          </div>
        )}
        {(pf.fields || []).length > 0 && (
          <div className="nt-fields">
            <small>Lĩnh vực thi công</small>
            {pf.fields.map((x) => (
              <span key={x} className="nt-chip">
                {x}
              </span>
            ))}
          </div>
        )}
        {pf.note && <p className="muted nt-note">Ghi chú: {pf.note}</p>}
        <ContractorMerge key={d.key} d={d} canEdit={['admin', 'kiemduyet'].includes(user?.role)} reload={reload} />
      </div>

      <div className="nt-proj-head">
        <h2>Danh sách dự án</h2>
        <div className="nt-tabs">
          {tabs.map(([k, label, n]) => (
            <button type="button" key={k} className={tab === k ? 'on' : ''} onClick={() => setTab(k)}>
              {label} · {n}
            </button>
          ))}
        </div>
      </div>
      {ps.length > 0 && (
        <div className="nt-steps">
          <span className="muted">Lọc theo bước thi công</span>
          {STEPS.map((s) => {
            const n = inTab.filter((p) => (p.stage || '').trim() === s).length
            return n ? (
              <button type="button" key={s} className={`chip ${step === s ? 'chip-on' : ''}`} onClick={() => setStep(step === s ? '' : s)}>
                {s} <b>{n}</b>
              </button>
            ) : null
          })}
          {step && (
            <button type="button" className="cus-clear" onClick={() => setStep('')}>
              Bỏ lọc bước
            </button>
          )}
        </div>
      )}
      {rows.length + appRows.length ? (
        <div className="ex-grid">
          {appRows.map((p) => (
            <SiteCard
              key={`app-${p.id}`}
              p={{ id: `app-${p.id}` }}
              to={`?du-an=${p.id}`}
              img={p.cover ? undefined : p.cover_url}
              imgPath={p.cover ? `/nt/photos/${p.cover}` : undefined}
              tag={appDone(p) ? 'Hoàn thành' : 'Đang thi công'}
              street={p.name}
              area={p.address}
              line={`${p.logs} nhật ký · ${p.photos} ảnh`}
              source="Nhà thầu tự đăng"
              date={vnDate(p.last_log || p.created_at)}
              onLocate={p.lat != null ? () => window.open(gmapUrl(p.lat, p.lng), '_blank', 'noopener') : undefined}
            />
          ))}
          {rows.map((p) => (
            <SiteCard
              key={p.id}
              p={p}
              {...cardProps({ ...p, last_at: p.at }, { to: `/houses/${p.id}`, prov: p.province_name })}
              line={`Mã HS-${String(p.id).padStart(5, '0')} · ${p.photos} ảnh`}
              onLocate={() => p.lat != null && window.open(gmapUrl(p.lat, p.lng), '_blank', 'noopener')}
            />
          ))}
        </div>
      ) : (
        <p className="muted">{nAll ? 'Không có dự án theo bộ lọc.' : 'Chưa có công trình nào CTV chụp của nhà thầu này.'}</p>
      )}
      {acc && <ContractorLogs ref={logBox} logs={d.logs || []} project={picked} onClear={() => setSp({}, { replace: true })} />}
    </section>
  )
}
