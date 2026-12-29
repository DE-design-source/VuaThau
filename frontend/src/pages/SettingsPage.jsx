// Cấu hình (/settings, admin + người kiểm duyệt): quy tắc duyệt ảnh cho AI, giá hồ sơ, số ảnh tối thiểu, số hồ sơ để được thanh toán.
// Lưu xong app CTV đọc giá mới qua GET /config ở lần mở tới.
// Bố cục 29/12/2026: cột trái danh sách mục (dính khi cuộn), bên phải chỉ mục đang chọn (?muc=); mục Menu bật / tắt Xem quy hoạch.
import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import useCfg, { reloadCfg } from '@/hooks/useCfg'
import configApi from '@/api/configApi'
import mapApi from '@/api/mapApi'
import AiOptionsForm from '@/pages/parts/AiOptionsForm'
import supportApi from '@/api/supportApi'
import useAuth from '@/hooks/useAuth'
import { Button, PageHead, PageState, Pill } from '@/components/ui'
import { parseMoney, vnTime } from '@/utils/format'
import './settings.css'

/** Giờ nhân viên trả lời chat hỗ trợ trong app (chỉ admin). days: bit 0 = CN ... bit 6 = T7. */
const DAYS = [
  [1, 'T2'],
  [2, 'T3'],
  [3, 'T4'],
  [4, 'T5'],
  [5, 'T6'],
  [6, 'T7'],
  [0, 'CN'],
]
const hhmm = (m) => `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`
const toMin = (s) => {
  const m = /^(\d{1,2}):(\d{2})$/.exec(String(s).trim())
  return m ? Number(m[1]) * 60 + Number(m[2]) : NaN
}
function SupportHoursBox() {
  const { role } = useAuth()
  const { data: d, reload } = usePage(() => (role === 'admin' ? supportApi.hours() : Promise.resolve(null)), [role])
  if (role !== 'admin' || !d) return null
  return <SupportHoursForm key={JSON.stringify(d)} vals={d} reload={reload} />
}
function SupportHoursForm({ vals, reload }) {
  const [act, busy] = useAct(reload)
  const [f, setF] = useState(() => ({ open: hhmm(vals.open_min), close: hhmm(vals.close_min), days: vals.days }))
  const body = { open_min: toMin(f.open), close_min: toMin(f.close), days: f.days }
  const same = body.open_min === vals.open_min && body.close_min === vals.close_min && body.days === vals.days
  const bad = Number.isNaN(body.open_min) || Number.isNaN(body.close_min) || !body.days
  return (
    <form
      className="card stack"
      onSubmit={(e) => {
        e.preventDefault()
        act('hours', () => supportApi.saveHours(body))
      }}
    >
      <h2>Giờ hỗ trợ</h2>
      <div className="row-wrap">
        <label className="field">
          <span>Giờ bắt đầu</span>
          <input className="input" type="time" step={60} value={f.open} onChange={(e) => setF({ ...f, open: e.target.value })} />
        </label>
        <label className="field">
          <span>Giờ kết thúc</span>
          <input className="input" type="time" step={60} value={f.close} onChange={(e) => setF({ ...f, close: e.target.value })} />
        </label>
      </div>
      <div className="field">
        <span>Ngày làm việc</span>
        <div className="row-wrap">
          {DAYS.map(([bit, label]) => (
            <label key={bit} className="inline">
              <input type="checkbox" checked={Boolean(f.days & (1 << bit))} onChange={() => setF({ ...f, days: f.days ^ (1 << bit) })} /> {label}
            </label>
          ))}
        </div>
      </div>
      <Button type="submit" loading={busy === 'hours'} disabled={same || bad}>
        Lưu giờ hỗ trợ
      </Button>
    </form>
  )
}

/** Hồ sơ CTV gửi qua fanpage Messenger (dezon-inbox): tự lấy mỗi 5 phút, admin bấm lấy ngay. */
function InboxBox() {
  const { data: s, reload } = usePage(() => mapApi.inbox())
  const [act, busy] = useAct(reload)
  if (!s) return null
  return (
    <div className="card stack">
      <div className="row-between">
        <h2>Hồ sơ từ Messenger</h2>
        {s.enabled ? <Pill tone="ok">Đang tự lấy</Pill> : <Pill>Chưa kết nối</Pill>}
      </div>
      {s.enabled ? (
        <>
          <p className="muted">
            CTV gửi ảnh công trình cho fanpage, chatbot ghi nhận, hệ thống tự lấy về thành hồ sơ chờ duyệt (mỗi 5 phút). Người gửi chưa có
            tài khoản thì được tạo CTV mới; công trình đã có người chụp trong hạn thì tự từ chối.
          </p>
          <p>
            Đã lấy <strong>{s.total}</strong> hồ sơ.{' '}
            {s.at && (
              <span className="muted">
                Lần gần nhất {vnTime(s.at)}: {s.added} hồ sơ mới{s.rejected ? `, ${s.rejected} trùng công trình` : ''}.
              </span>
            )}
          </p>
          {s.error && <div className="note tone-bad">Lỗi lần gần nhất: {s.error}</div>}
          <Button loading={busy === 'sync' || s.running} onClick={() => act('sync', () => mapApi.syncInbox())}>
            Lấy hồ sơ mới ngay
          </Button>
        </>
      ) : (
        <p className="muted">Máy chủ chưa cấu hình kết nối dezon-inbox (INBOX_DATABASE_URL).</p>
      )}
    </div>
  )
}

const SECTIONS = [
  ['tien', 'Tiền và hồ sơ'],
  ['anh', 'Thứ tự ảnh'],
  ['ai', 'AI duyệt ảnh'],
  ['messenger', 'Messenger'],
  ['ctv', 'Chức năng CTV'],
  ['tham-dinh', 'Câu mẫu thẩm định'],
  ['ho-tro', 'Giờ hỗ trợ', 'admin'],
  ['menu', 'Menu'],
]

export default function SettingsPage() {
  const { data: d, err, reload } = usePage(() => configApi.getSettings())
  const { role } = useAuth()
  const [sp, setSp] = useSearchParams()
  if (!d) return <PageState err={err} retry={reload} />
  const list = SECTIONS.filter(([, , only]) => !only || only === role)
  const cur = list.some(([k]) => k === sp.get('muc')) ? sp.get('muc') : 'tien'
  return (
    <section className="stack">
      <PageHead title="Cấu hình" />
      <div className="st">
        <nav className="st-nav" aria-label="Mục cấu hình">
          {list.map(([k, label]) => (
            <button key={k} type="button" className={cur === k ? 'on' : ''} aria-current={cur === k ? 'page' : undefined} onClick={() => setSp(k === 'tien' ? {} : { muc: k }, { replace: true })}>
              {label}
            </button>
          ))}
        </nav>
        <div className="st-main">
          {cur === 'tien' && <Form key={JSON.stringify(d)} vals={d} reload={reload} />}
          {cur === 'anh' && <PhotoOrderBox />}
          {cur === 'ai' && <AiRulesBox />}
          {cur === 'messenger' && <InboxBox />}
          {cur === 'ctv' && <KindsBox />}
          {cur === 'tham-dinh' && <TipsBox />}
          {cur === 'ho-tro' && <SupportHoursBox />}
          {cur === 'menu' && <MenuBox />}
        </div>
      </div>
    </section>
  )
}

/** Mục trên menu nhân viên: bật / tắt Xem quy hoạch (lưu ngay khi gạt). */
function MenuBox() {
  const cfg = useCfg()
  const [act, busy] = useAct(reloadCfg)
  if (!cfg) return null
  const on = cfg.plan_menu !== false
  return (
    <div className="card stack">
      <h2>Menu</h2>
      <div className="st-row">
        <span>
          <b>Xem quy hoạch</b>
          <small className="muted d-block">Hiện mục Xem quy hoạch trên menu của admin, người kiểm duyệt, sale.</small>
        </span>
        <button
          type="button"
          role="switch"
          aria-checked={on}
          aria-label="Hiện mục Xem quy hoạch"
          className={`lp-switch ${on ? 'on' : ''}`}
          disabled={busy === 'plan'}
          onClick={() => act('plan', () => configApi.savePlanMenu(!on))}
        >
          <i />
        </button>
      </div>
    </div>
  )
}

function Form({ vals, reload }) {
  const [act, busy] = useAct(reload)
  const [f, setF] = useState(() => Object.fromEntries(Object.entries(vals).map(([k, v]) => [k, String(v ?? '')])))
  const [bad, setBad] = useState({}) // ô sai -> câu báo
  const n = Number(f.min_photos) || vals.min_photos
  // [khoá, nhãn, ghi chú, nhỏ nhất, lớn nhất]: khớp giới hạn máy chủ kiểm
  const fields = [
    ['min_photos', 'Số ảnh đạt tối thiểu của 1 hồ sơ', '1 đến 20', 1, 20],
    ['price_min', `Tiền 1 hồ sơ đủ ${n} ảnh đạt`, 'đồng', 0, 10_000_000],
    ['price_more', `Tiền 1 hồ sơ từ ${n + 1} ảnh đạt`, 'đồng', 0, 10_000_000],
    ['price_out', 'Tiền tối đa hồ sơ chỉ chụp bên ngoài', 'đồng. Admin chọn "Chỉ chụp ngoài" / "Trong + ngoài" khi duyệt; hồ sơ Messenger mặc định chỉ ngoài', 1, 10_000_000],
    ['pay_min', 'Số hồ sơ đã duyệt để được thanh toán', '1 đến 100', 1, 100],
    ['dup_days', 'Chặn chụp trùng: số ngày 1 công trình chỉ nhận 1 hồ sơ', '1 đến 365 ngày', 1, 365],
    ['dup_radius_m', 'Chặn chụp trùng: bán kính coi là cùng công trình', '10 đến 1000 mét. Trong bán kính này AI so ảnh để xác nhận', 10, 1000],
  ]
  const num = (v) => v.toLocaleString('vi-VN')
  return (
      <form
        className="card stack"
        onSubmit={(e) => {
          e.preventDefault()
          const body = Object.fromEntries(fields.map(([k]) => [k, parseMoney(f[k])]))
          const errs = {}
          for (const [k, , , lo, hi] of fields) {
            if (!String(f[k] ?? '').trim()) errs[k] = 'Chưa nhập số.'
            else if (Number.isNaN(body[k])) errs[k] = 'Chỉ nhập chữ số, ví dụ 20000 hoặc 20.000.'
            else if (body[k] < lo || body[k] > hi) errs[k] = `Phải từ ${num(lo)} đến ${num(hi)}.`
          }
          if (!errs.price_out && !errs.price_more && body.price_out > body.price_more)
            errs.price_out = `Không được cao hơn tiền hồ sơ từ ${n + 1} ảnh đạt (${num(body.price_more)}).`
          setBad(errs)
          const first = fields.find(([k]) => errs[k])
          if (first) {
            e.currentTarget.elements[first[0]]?.focus()
            return
          }
          act('save', () => configApi.saveSettings(body)).then((j) => j && reloadCfg())
        }}
      >
        <h2>Tiền và hồ sơ</h2>
        <p className="muted">Giá mới áp dụng cho hồ sơ gửi duyệt từ lúc lưu; hồ sơ đã gửi giữ giá cũ. App CTV tự cập nhật.</p>
        {fields.map(([k, label, hint]) => (
          <label key={k} className="field">
            <span>{label}</span>
            <input className="input" inputMode="numeric" name={k} aria-invalid={bad[k] ? true : undefined} value={f[k] ?? ''} onChange={(e) => (setF({ ...f, [k]: e.target.value }), setBad({ ...bad, [k]: '' }))} />
            {bad[k] && <small className="text-bad">{bad[k]}</small>}
            <small className="muted">{hint}</small>
          </label>
        ))}
        <Button type="submit" loading={busy === 'save'}>
          Lưu cấu hình
        </Button>
      </form>
  )
}

/** Quy tắc xếp thứ tự ảnh trong ảnh công trình (góp ý 23/11/2026). Ảnh đầu tiên là ảnh đại diện trên bản đồ / thẻ. */
const PHOTO_ORDERS = [
  ['cover_first', 'Ảnh đẹp nhất làm ảnh đại diện (AI chọn)', 'AI chấm từng ảnh: thấy tổng thể công trình, rõ nét lên đầu; tránh biển báo, ảnh lem nhem, ảnh màn hình; còn lại ảnh bảng hiệu trước rồi theo giờ chụp.'],
  ['sign_first', 'Ảnh bảng hiệu nhà thầu lên đầu', 'Ảnh có SĐT nhà thầu (bảng hiệu, bạt che) xếp đầu, còn lại theo giờ chụp.'],
  ['time', 'Theo giờ chụp', 'Ảnh chụp trước xếp trước.'],
  ['sent', 'Theo thứ tự CTV gửi', 'Giữ đúng thứ tự CTV chụp / gửi lên.'],
]
function PhotoOrderBox() {
  const { data: d, reload } = usePage(() => configApi.getAiRules())
  const [act, busy] = useAct(reload)
  if (!d) return null
  const cur = d.photo_order || 'cover_first'
  return (
    <div className="card stack">
      <h2>Quy tắc sắp xếp thứ tự ảnh công trình</h2>
      <p className="muted">Áp dụng khi xem hồ sơ, duyệt công trình, dự án của sale và bản đồ công khai. Ảnh đầu tiên là ảnh đại diện của công trình.</p>
      <div className="stack-sm">
        {PHOTO_ORDERS.map(([k, label, hint]) => (
          <label key={k} className="radio-row">
            <input type="radio" name="photo-order" checked={cur === k} disabled={busy === 'order'} onChange={() => act('order', () => configApi.savePhotoOrder(k))} />
            <span>
              <b>{label}</b>
              <small className="muted d-block">{hint}</small>
            </span>
          </label>
        ))}
      </div>
    </div>
  )
}

/** Danh sách chức năng CTV (cột Chức năng, ô lọc ở trang Cộng tác viên): mỗi dòng 1 chức năng. */
/** Quy tắc duyệt ảnh cho AI (góp ý 21/11/2026): admin viết thêm, AI nhận kèm lời dặn mặc định từ lượt đọc ảnh tiếp theo.
 *  Lời dặn mặc định (khung kết quả, cách đọc giờ / địa chỉ) giữ nguyên, chỉ xem để tham khảo. */
function AiRulesBox() {
  const { data: d, err, reload } = usePage(() => configApi.getAiRules())
  const [act, busy] = useAct(reload)
  const [v, setV] = useState(null) // null: chưa sửa
  if (!d) return err ? <div className="card narrow text-bad">{err}</div> : null
  const text = v ?? d.rules ?? ''
  const max = d.max || 8000
  return (
    <div className="card stack">
      <h2>Quy tắc duyệt ảnh cho AI</h2>
      <AiOptionsForm />
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          act('ai', () => configApi.saveAiRules(text)).then((j) => j && setV(null))
        }}
      >
        <p className="muted">
          Viết thêm quy tắc để AI đọc và đánh giá ảnh (ảnh có phải công trình không, chụp trong hay ngoài, giai đoạn, nhà thầu...). AI làm theo quy tắc này
          từ lượt đọc ảnh tiếp theo; nếu mâu thuẫn với lời dặn mặc định thì ưu tiên quy tắc ở đây. Để trống: AI dùng lời dặn mặc định.
        </p>
        <textarea
          className="input mono-ish"
          rows={10}
          maxLength={max}
          value={text}
          placeholder={'Ví dụ:\n- Ảnh chụp bảng giấy phép xây dựng cũng tính là ảnh công trình.\n- Ảnh chụp từ trên cao (flycam) vẫn tính là chụp ngoài.'}
          onChange={(e) => setV(e.target.value)}
        />
        <div className="row-between">
          <small className="muted">
            {text.length}/{max} ký tự{d.at ? ` · sửa lần cuối ${vnTime(d.at)}` : ''}
          </small>
          <div className="row-wrap">
            {v !== null && (
              <Button variant="ghost" type="button" onClick={() => setV(null)}>
                Huỷ sửa
              </Button>
            )}
            <Button type="submit" loading={busy === 'ai'} disabled={v === null || v.trim() === (d.rules || '')}>
              Lưu quy tắc
            </Button>
          </div>
        </div>
      </form>
      <details>
        <summary className="muted">Xem lời dặn mặc định AI đang dùng</summary>
        <pre className="ai-prompt">{d.default_prompt}</pre>
      </details>
    </div>
  )
}

/** Câu mẫu ghi chú thẩm định (slide 31): thẩm định viên, admin bấm để thêm vào ghi chú. */
function TipsBox() {
  const cfg = useCfg()
  const [act, busy] = useAct(reloadCfg)
  const [v, setV] = useState(null) // null: chưa sửa, hiện theo cấu hình
  if (!cfg) return null
  const cur = v ?? { good: (cfg.appraisal_tips?.good || []).join('\n'), care: (cfg.appraisal_tips?.care || []).join('\n') }
  const lines = (s) => s.split('\n').map((x) => x.trim()).filter(Boolean)
  return (
    <form
      className="card stack"
      onSubmit={(e) => {
        e.preventDefault()
        act('tips', () => configApi.saveTips({ good: lines(cur.good), care: lines(cur.care) })).then((j) => j && setV(null))
      }}
    >
      <h2>Câu mẫu ghi chú thẩm định</h2>
      <p className="muted">Mỗi dòng 1 câu mẫu.</p>
      <label className="field">
        <span>Điểm tốt</span>
        <textarea className="input" rows={Math.max(3, lines(cur.good).length + 1)} value={cur.good} onChange={(e) => setV({ ...cur, good: e.target.value })} />
      </label>
      <label className="field">
        <span>Cần lưu ý</span>
        <textarea className="input" rows={Math.max(3, lines(cur.care).length + 1)} value={cur.care} onChange={(e) => setV({ ...cur, care: e.target.value })} />
      </label>
      <Button type="submit" loading={busy === 'tips'} disabled={v === null}>
        Lưu câu mẫu
      </Button>
    </form>
  )
}

function KindsBox() {
  const cfg = useCfg()
  const [act, busy] = useAct(reloadCfg)
  const [v, setV] = useState(null) // null: chưa sửa, hiện theo cấu hình
  if (!cfg) return null
  const text = v ?? (cfg.ctv_kinds || ['CTV']).join('\n')
  const list = text.split('\n').map((x) => x.trim()).filter(Boolean)
  return (
    <form
      className="card stack"
      onSubmit={(e) => {
        e.preventDefault()
        act('kinds', () => configApi.saveKinds(list)).then((j) => j && setV(null))
      }}
    >
      <h2>Chức năng cộng tác viên</h2>
      <p className="muted">Mỗi dòng 1 chức năng, dùng cho cột Chức năng và ô lọc ở trang Cộng tác viên. CTV mới mặc định là "CTV", nên giữ dòng này.</p>
      <textarea className="input" rows={Math.max(3, list.length + 1)} value={text} onChange={(e) => setV(e.target.value)} />
      <Button type="submit" loading={busy === 'kinds'} disabled={v === null || !list.length}>
        Lưu danh sách chức năng
      </Button>
    </form>
  )
}
