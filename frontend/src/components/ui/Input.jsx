import { useId, useState } from 'react'
import Icon from './Icon'

/** Ô mật khẩu có nút xem / ẩn (slide 16/12/2026). */
export function PasswordBox({ className = 'input', ...props }) {
  const [show, setShow] = useState(false)
  return (
    <span className="input-pw">
      <input className={className} {...props} type={show ? 'text' : 'password'} />
      <button
        type="button"
        className="input-pw-btn"
        aria-label={show ? 'Ẩn mật khẩu' : 'Xem mật khẩu'}
        aria-pressed={show}
        onClick={() => setShow((v) => !v)}
      >
        <Icon name={show ? 'eyeOff' : 'eye'} />
      </button>
    </span>
  )
}

export default function Input({ label, error, id, className = '', type, ...props }) {
  const generatedId = useId()
  const inputId = id || generatedId
  const errorId = `${inputId}-error`
  const common = {
    id: inputId,
    className: `input ${error ? 'input-error' : ''}`.trim(),
    'aria-invalid': Boolean(error),
    'aria-describedby': error ? errorId : undefined,
    ...props,
  }

  return (
    <div className={`field ${className}`.trim()}>
      {label && <label htmlFor={inputId}>{label}</label>}
      {type === 'password' ? <PasswordBox {...common} /> : <input type={type} {...common} />}
      {error && (
        <small id={errorId} className="field-error">
          {error}
        </small>
      )}
    </div>
  )
}
