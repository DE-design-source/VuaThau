// Đối chiếu Messenger (/doi-chieu-messenger, admin + kế toán): tin nhắn có thể báo đã trả tiền CTV, gom theo CTV.
// CHỈ ĐỌC: không đổi trạng thái hồ sơ, không lập phiếu chi. Tải CSV để kế toán đánh dấu rồi gửi lại.
import { useRef, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import usePage from '@/hooks/usePage'
import useAuth from '@/hooks/useAuth'
import useDraft from '@/hooks/useDraft'
import accountingApi from '@/api/accountingApi'
import { AuthImage, Button, DateRange, Empty, Filters, PageHead, PageState, Pill, Select } from '@/components/ui'
import { fold } from '@/utils/mapLayers'
import { money, today, vnTime } from '@/utils/format'
import { saveBlob } from '@/utils/download'
import { privacyOn } from '@/utils/privacy'

const LEVEL = { chac: ['Có vẻ đã trả', 'ok'], co_the: ['Có nhắc tới', 'wait'], anh: ['Ảnh nhân viên gửi', 'done'], chua: ['Hứa / hỏi / chưa', 'draft'] }
const MIN = [
  { value: '', label: 'Mọi tin' },
  { value: 'chac', label: 'Có vẻ đã trả' },
  { value: 'anh', label: 'Ảnh nhân viên gửi' },
  { value: 'co_the', label: 'Có nhắc tới' },
  { value: 'chua', label: 'Hứa / hỏi / chưa' },
]
const WHO = [
  { value: '', label: 'Mọi liên hệ' },
  { value: 'ctv', label: 'CTV có tài khoản' },
  { value: 'khac', label: 'Chưa có tài khoản CTV' },
]
const PAGE = 20

/** Ô CSV: bọc nháy; chặn công thức Excel (tin nhắn là chữ người ngoài gõ). */
const cell = (v) => {
  const s = String(v ?? '')
  return `"${(/^[=+\-@\t\r]/.test(s) ? `'${s}` : s).replace(/"/g, '""')}"`
}

export default function MessengerPaidPage() {
  // nội dung chat có tên, SĐT, tài khoản nằm lẫn trong chữ, không che từng chỗ được: đang ẩn thông tin thì ẩn cả trang
  if (privacyOn())
    return (
      <section className="stack">
        <PageHead title="Đối chiếu Messenger" />
        <div className="card">
          <Empty title="Đang bật Ẩn thông tin CTV, nhà thầu" text="Trang này có nội dung tin nhắn nên được ẩn. Tắt nút gạt ở thanh trên để xem." />
        </div>
      </section>
    )
  return <MessengerPaid />
}

function MessengerPaid() {
  const [sp, setSp] = useSearchParams()
  // Tải CSV: admin, kế toán (người kiểm duyệt chỉ xem)
  const { role } = useAuth()
  const canCsv = role === 'admin' || role === 'ketoan'
  const cur = { q: sp.get('q') || '', level: sp.get('level') || '', from: sp.get('from') || '', who: sp.get('who') || '' }
  // Tải lại bằng nút: đọc lại từ UniInbox; mở trang / đổi bộ lọc: dùng tin máy chủ vừa đọc (vài phút) cho nhanh
  const fresh = useRef(false)
  const { data: d, err, busy, reload } = usePage(() => {
    const f = fresh.current
    fresh.current = false
    return accountingApi.messenger(cur.from || undefined, f)
  }, [cur.from])
  const [dr, setDr, dirty] = useDraft(cur)
  const [n, setN] = useState(PAGE)
  const refresh = () => {
    fresh.current = true
    reload()
  }
  if (!d) return <PageState err={err} retry={refresh} />

  const k = fold(cur.q.trim())
  const rows = (d.rows || [])
    .filter((r) => !cur.who || (cur.who === 'ctv' ? r.ctv_id : !r.ctv_id))
    .map((r) => ({ ...r, messages: r.messages.filter((m) => !cur.level || m.level === cur.level) }))
    .filter(
      (r) =>
        r.messages.length &&
        (!k || fold([r.name, r.messenger_name, r.phone, r.notes, ...(r.tags || []), ...r.messages.map((m) => m.text)].join(' ')).includes(k)),
    )
  const ctvRows = rows.filter((r) => r.ctv_id).length
  const go = (v) => {
    setN(PAGE)
    setSp(Object.fromEntries(Object.entries(v).filter(([, x]) => x)))
  }
  const csv = () => {
    const head = ['CTV', 'Tên Messenger', 'SĐT', 'Mã CTV', 'Hồ sơ chờ thanh toán', 'Hệ thống còn nợ', 'Thời gian tin', 'Người gửi', 'Đoán', 'Số tiền trong tin', 'Nội dung', 'Ảnh', 'Kế toán xác nhận (đã trả / không)', 'Số tiền đã trả', 'Ngày trả', 'Mã hồ sơ']
    const lines = rows.flatMap((r) =>
      r.messages.map((m) =>
        [r.name, r.messenger_name || '', r.phone, r.ctv_id || '', r.approved, r.owed, vnTime(m.at), m.agent ? 'Nhân viên' : 'CTV', LEVEL[m.level]?.[0], m.amounts.join('; '), m.text, m.images.length || '', '', '', '', ''].map(cell).join(','),
      ),
    )
    saveBlob(new Blob(['﻿' + [head.map(cell).join(','), ...lines].join('\r\n')], { type: 'text/csv;charset=utf-8' }), `doi-chieu-messenger-${today()}.csv`)
  }

  return (
    <section className="stack">
      <PageHead
        title="Đối chiếu Messenger"
        sub={`${rows.length} liên hệ Messenger có tin về trả tiền (${ctvRows} CTV có tài khoản, ${rows.length - ctvRows} chưa có), từ ${d.from.split('-').reverse().join('/')}`}
      >
        {canCsv && (
          <Button variant="secondary" onClick={csv} disabled={!rows.length}>
            Tải CSV để xác nhận
          </Button>
        )}
      </PageHead>
      <div className="note tone-wait">
        Trang này chỉ đọc tin nhắn, <b>không đổi trạng thái hồ sơ và không lập phiếu chi</b>. Nhãn bên cạnh tin là máy đoán theo chữ: hãy đọc nội dung và đối chiếu sao kê trước khi ghi đã
        trả.
      </div>
      {d.truncated && <div className="note tone-bad">Có quá nhiều tin: chỉ đọc được 5.000 tin đầu. Chọn mốc Từ ngày gần hơn để xem tiếp.</div>}
      <Filters
        q={dr.q}
        onQ={(q) => setDr({ q })}
        placeholder="Tìm tên, SĐT CTV, nội dung tin, nhãn, ghi chú"
        onSubmit={() => (dirty ? go({ ...dr, q: dr.q.trim() }) : refresh())}
        dirty={dirty}
        busy={busy}
        active={[cur.q, cur.level, cur.from, cur.who].filter(Boolean).length}
        onClear={() => {
          setDr({ q: '', level: '', from: '', who: '' })
          setSp({})
        }}
      >
        <Select label="Loại tin" value={dr.level} options={MIN} onChange={(level) => setDr({ level })} />
        <Select label="Người nhắn" value={dr.who} options={WHO} onChange={(who) => setDr({ who })} />
        <DateRange label="Từ ngày" all="90 ngày qua" single from={dr.from} onChange={({ from }) => setDr({ from })} />
      </Filters>
      {rows.slice(0, n).map((r, i) => (
        <div key={`${r.ctv_id}-${r.phone}-${i}`} className="card stack mp-card">
          <div className="row-between">
            <div>
              <strong className="ctv-name">{r.ctv_id ? <Link to={`/ctvs/${r.ctv_id}`}>{r.name || 'Chưa rõ tên'}</Link> : r.name || 'Chưa rõ tên'}</strong>
              <small className="muted d-block">
                {r.messenger_name && <>Messenger: {r.messenger_name} · </>}
                {r.phone || 'chưa có SĐT'}
                {!r.ctv_id && ' · chưa có tài khoản CTV trên hệ thống'}
              </small>
            </div>
            <div className="row-wrap">
              {r.sure > 0 && <Pill tone="ok">{r.sure} tin có vẻ đã trả</Pill>}
              <Pill tone="wait">Chờ duyệt {r.waiting}</Pill>
              <Pill tone="ok">
                Chờ thanh toán {r.approved} · {money(r.owed)}
              </Pill>
              <Pill tone="done">Đã thanh toán {r.paid}</Pill>
            </div>
          </div>
          {(r.tags?.length > 0 || r.notes) && (
            <p className="muted">
              {r.tags?.length > 0 && <>Nhãn: {r.tags.join(', ')}. </>}
              {r.notes && <>Ghi chú: {r.notes}</>}
            </p>
          )}
          <ul className="mp-list">
            {r.messages.slice(0, 30).map((m) => (
              <li key={m.id}>
                <div className="mp-head">
                  <Pill tone={LEVEL[m.level]?.[1]}>{LEVEL[m.level]?.[0] || m.level}</Pill>
                  <small className="muted">
                    {vnTime(m.at)} · {m.agent ? 'Nhân viên' : 'CTV'} gửi
                  </small>
                  {m.amounts.map((a) => (
                    <b key={a}>{a}</b>
                  ))}
                </div>
                {m.text && <p>{m.text}</p>}
                {m.images.length > 0 && (
                  <div className="mp-imgs">
                    {m.images.slice(0, 4).map((key) => (
                      <AuthImage key={key} path={`/accounting/messenger/image?key=${encodeURIComponent(key)}`} alt="Ảnh nhân viên gửi" />
                    ))}
                  </div>
                )}
              </li>
            ))}
          </ul>
          {r.messages.length > 30 && <small className="muted">Còn {r.messages.length - 30} tin, xem đủ trong file CSV.</small>}
        </div>
      ))}
      {!rows.length && (
        <div className="card">
          <Empty title="Không có tin nào về trả tiền" text="Thử chọn mốc Từ ngày xa hơn." />
        </div>
      )}
      {rows.length > n && (
        <div className="ex-more">
          <Button variant="secondary" onClick={() => setN(n + PAGE)}>
            Xem thêm {Math.min(PAGE, rows.length - n)} liên hệ
          </Button>
        </div>
      )}
    </section>
  )
}
