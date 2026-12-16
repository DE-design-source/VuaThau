// Cấu hình AI (góp ý slide 16/12/2026: tuỳ chọn mô hình, giới hạn thời gian trả lời; áp dụng cả app Android, iOS, web app):
// nằm trong khối "Quy tắc duyệt ảnh cho AI" của trang Cấu hình. Giới hạn lấy theo máy chủ (GET /settings/ai-options).
import { useState } from 'react'
import usePage from '@/hooks/usePage'
import useAct from '@/hooks/useAct'
import configApi from '@/api/configApi'
import { Button, Select } from '@/components/ui'

export default function AiOptionsForm() {
  const { data: d, reload } = usePage(() => configApi.getAiOptions())
  if (!d) return null
  return <Form key={JSON.stringify(d)} d={d} reload={reload} />
}

function Form({ d, reload }) {
  const [act, busy] = useAct(reload)
  const [f, setF] = useState({ model: d.model || d.default_model || '', timeout: String(d.timeout), retries: String(d.retries), check: d.check, check_wait: String(d.check_wait) })
  const [bad, setBad] = useState({})
  // [khoá, nhãn, nhỏ nhất, lớn nhất]: khớp giới hạn máy chủ kiểm
  const nums = [
    ['timeout', 'Thời gian chờ tối đa (giây)', d.min_timeout, d.max_timeout],
    ['retries', 'Số lần thử lại', 0, d.max_retries],
    ['check_wait', 'Thời gian chờ AI kiểm ảnh (giây)', 1, d.max_check_wait],
  ]
  const models = (d.models || []).map((m) => ({ value: m, label: m === d.default_model ? `${m} (mặc định)` : m }))
  const set = (k, v) => (setF({ ...f, [k]: v }), setBad({ ...bad, [k]: '' }))
  return (
    <form
      className="stack"
      onSubmit={(e) => {
        e.preventDefault()
        const body = { model: f.model, check: f.check }
        const errs = {}
        for (const [k, , lo, hi] of nums) {
          const s = String(f[k]).trim()
          body[k] = Number(s)
          if (!/^\d+$/.test(s) || body[k] < lo || body[k] > hi) errs[k] = `Phải từ ${lo} đến ${hi}.`
        }
        setBad(errs)
        if (Object.keys(errs).length) return
        act('ai-options', () => configApi.saveAiOptions(body))
      }}
    >
      <div className="grid-2">
        {models.length > 0 && (
          <div className="field">
            <span>Mô hình</span>
            <Select ariaLabel="Mô hình" value={f.model} options={models} onChange={(v) => set('model', v)} />
          </div>
        )}
        {nums.map(([k, label]) => (
          <label key={k} className="field">
            <span>{label}</span>
            <input className="input" inputMode="numeric" name={k} aria-invalid={bad[k] ? true : undefined} value={f[k]} onChange={(e) => set(k, e.target.value)} />
            {bad[k] && <small className="text-bad">{bad[k]}</small>}
          </label>
        ))}
      </div>
      <label className="radio-row">
        <input type="checkbox" checked={f.check} onChange={(e) => set('check', e.target.checked)} />
        <span>AI kiểm từng ảnh khi chụp trên app</span>
      </label>
      <div>
        <Button type="submit" loading={busy === 'ai-options'}>
          Lưu cấu hình AI
        </Button>
      </div>
    </form>
  )
}
