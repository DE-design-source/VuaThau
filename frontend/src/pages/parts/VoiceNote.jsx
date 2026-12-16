// Ghi chú thẩm định đọc bằng giọng (góp ý 16/12/2026): bấm Ghi âm, nói, bấm Dừng; máy chủ gửi AI chép lời, hiện chữ để
// xem / sửa, bấm OK mới điền vào ô ghi chú (Huỷ: bỏ). Không lưu đoạn ghi âm.
import { useEffect, useRef, useState } from 'react'
import houseApi from '@/api/houseApi'
import { Button, Icon } from '@/components/ui'

const MAX_SEC = 300 // tự dừng sau 5 phút
const TYPES = ['audio/webm;codecs=opus', 'audio/ogg;codecs=opus', 'audio/mp4', 'audio/webm']

const pickType = () => (window.MediaRecorder?.isTypeSupported ? TYPES.find((t) => window.MediaRecorder.isTypeSupported(t)) : undefined)
const clock = (s) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`

export default function VoiceNote({ onOk }) {
  // idle | rec | work | review
  const [step, setStep] = useState('idle')
  const [sec, setSec] = useState(0)
  const [text, setText] = useState('')
  const [err, setErr] = useState('')
  const rec = useRef(null)
  const alive = useRef(true)

  // rời trang khi đang ghi: tắt micro
  useEffect(() => {
    alive.current = true
    return () => {
      alive.current = false
      const r = rec.current
      if (r && r.state !== 'inactive') r.stop()
      r?.stream.getTracks().forEach((t) => t.stop())
    }
  }, [])

  useEffect(() => {
    if (step !== 'rec') return undefined
    const t = setInterval(() => setSec((s) => s + 1), 1000)
    return () => clearInterval(t)
  }, [step])

  useEffect(() => {
    if (step === 'rec' && sec >= MAX_SEC) rec.current?.stop()
  }, [step, sec])

  const send = async (blob) => {
    setStep('work')
    try {
      const res = await houseApi.transcribe(blob)
      if (!alive.current) return
      setText(res?.data?.text || '')
      setStep('review')
    } catch (e) {
      if (!alive.current) return
      setErr(e.message)
      setStep('idle')
    }
  }

  const start = async () => {
    setErr('')
    if (!navigator.mediaDevices?.getUserMedia || !window.MediaRecorder) {
      setErr('Trình duyệt này không ghi âm được.')
      return
    }
    let stream
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true })
    } catch {
      setErr('Chưa được dùng micro. Cho phép micro trên trình duyệt rồi thử lại.')
      return
    }
    const type = pickType()
    const r = new MediaRecorder(stream, { ...(type ? { mimeType: type } : {}), audioBitsPerSecond: 32000 })
    const chunks = []
    r.ondataavailable = (e) => e.data.size && chunks.push(e.data)
    r.onstop = () => {
      stream.getTracks().forEach((t) => t.stop())
      if (!alive.current) return
      const blob = new Blob(chunks, { type: (r.mimeType || type || 'audio/webm').split(';')[0] })
      if (blob.size) send(blob)
      else setStep('idle')
    }
    rec.current = r
    setSec(0)
    r.start(1000)
    setStep('rec')
  }

  if (step === 'rec')
    return (
      <div className="vn vn-rec" role="status">
        <i aria-hidden="true" />
        <span className="mono">{clock(sec)}</span>
        <Button variant="secondary" className="vn-btn" onClick={() => rec.current?.stop()}>
          Dừng
        </Button>
      </div>
    )
  if (step === 'work')
    return (
      <div className="vn" role="status">
        <Button variant="secondary" className="vn-btn" loading disabled>
          AI đang chép lời…
        </Button>
      </div>
    )
  if (step === 'review')
    return (
      <div className="vn-review">
        {text ? (
          <textarea aria-label="Chữ AI chép từ ghi âm" rows={3} maxLength={2000} value={text} onChange={(e) => setText(e.target.value)} />
        ) : (
          <p className="muted">Không nghe thấy lời nói.</p>
        )}
        <div className="vn-acts">
          <Button variant="secondary" className="vn-btn" onClick={() => setStep('idle')}>
            Huỷ
          </Button>
          {text.trim() && (
            <Button
              className="vn-btn"
              onClick={() => {
                onOk(text.trim())
                setStep('idle')
              }}
            >
              OK
            </Button>
          )}
        </div>
      </div>
    )
  return (
    <div className="vn">
      <Button variant="secondary" className="vn-btn" onClick={start}>
        <Icon name="mic" size={15} /> Ghi âm
      </Button>
      {err && <small className="text-warn">{err}</small>}
    </div>
  )
}
