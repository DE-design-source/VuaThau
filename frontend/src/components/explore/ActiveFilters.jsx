// Hàng "Đang lọc" (góp ý slide 95, 12/12/2026): mỗi điều kiện 1 chip có ✕ bỏ riêng, cuối hàng nút "Xoá tất cả" rõ ràng
// (trước đây nút "Bỏ lọc ×" nhỏ, nằm lệch phải khó thấy). chips: [{ key, text, onRemove }]
export default function ActiveFilters({ chips, onClear, action }) {
  if (!chips.length) return null
  return (
    <div className="af" aria-label="Bộ lọc đang bật">
      <span className="af-label">Đang lọc:</span>
      {chips.map((c) => (
        <span key={c.key} className="af-chip" title={c.text}>
          <span>{c.text}</span>
          <button type="button" onClick={c.onRemove} aria-label={`Bỏ lọc ${c.text}`}>
            ✕
          </button>
        </span>
      ))}
      <button type="button" className="af-clear" onClick={onClear}>
        Xoá tất cả
      </button>
      {action}
    </div>
  )
}
