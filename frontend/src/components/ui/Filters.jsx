// Thanh lọc dùng chung của các trang danh sách. Hàng trên: ô tìm + Xoá lọc + nút Tìm kiếm; hàng dưới: các dropdown (children).
// Chọn xong bấm Tìm kiếm (hoặc Enter) mới lọc; dirty: có lựa chọn chưa áp dụng (nút Tìm kiếm có chấm vàng).
import Icon from './Icon'
import Button from './Button'
import './filters.css'

export default function Filters({ q, onQ, placeholder, onSubmit, dirty = false, busy = false, active = 0, onClear, children, className = '' }) {
  return (
    <form
      className={`card flt ${className}`.trim()}
      role="search"
      onSubmit={(e) => {
        e.preventDefault()
        onSubmit()
      }}
    >
      {onQ && (
        <div className="flt-q">
          <Icon name="search" size={18} />
          <input value={q} onChange={(e) => onQ(e.target.value)} placeholder={placeholder} aria-label={placeholder} enterKeyHint="search" />
          {q && (
            <button type="button" className="flt-x" aria-label="Xoá chữ đang tìm" onClick={() => onQ('')}>
              <Icon name="x" size={14} />
            </button>
          )}
        </div>
      )}
      <div className="flt-act">
        {/* Xoá lọc đứng TRƯỚC Tìm kiếm: hiện ra thì không đẩy nút Tìm kiếm đi chỗ khác (góp ý 03/12/2026: bấm nhầm Xoá lọc) */}
        {(active > 0 || dirty) && (
          <Button variant="ghost" className="flt-clear" onClick={onClear}>
            Xoá lọc{active > 0 && <b>{active}</b>}
          </Button>
        )}
        <Button type="submit" loading={busy} className={`flt-go ${dirty ? 'dirty' : ''}`.trim()}>
          {!busy && <Icon name="search" size={16} />}
          Tìm kiếm
        </Button>
      </div>
      {children && <div className="flt-sel">{children}</div>}
    </form>
  )
}
