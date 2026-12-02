// Cuộn chuột phóng to/thu nhỏ đúng 1 mức mỗi lần (góp ý 27/11/2026: "mỗi lần cuộn chuột là nó zoom tới 5 lần").
// Bộ cuộn mặc định của Leaflet cộng dồn deltaY: chuột Windows/chuột cuộn nhanh/touchpad (cuộn quán tính) bắn nhiều
// sự kiện liên tiếp nên nhảy 3–5 mức. Ở đây: mỗi "cú cuộn" chỉ 1 mức; cú cuộn kết thúc khi ngừng sự kiện wheel
// GAP ms, hoặc cuộn liên tục thì cứ STEP ms mới cho thêm 1 mức (vẫn cuộn xa được, chỉ không vọt).
//
// gesture (góp ý 01/12/2026, bản đồ nằm cạnh danh sách): rê chuột qua bản đồ rồi cuộn thì TRANG cuộn, không bị bản đồ "bắt".
// Phóng bằng con lăn khi giữ Ctrl / ⌘ (chụm 2 ngón trên touchpad cũng là Ctrl + cuộn), hoặc sau khi bấm vào bản đồ
// (tới lúc chuột rời bản đồ), hoặc khi bản đồ đang toàn màn hình (active() trả true). Cuộn thường thì hiện gợi ý.
const GAP = 180
const STEP = 350
const MIN_DELTA = 4 // touchpad rung nhẹ thì bỏ qua
const HINT_MS = 1400

const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent)

/** Gắn vào map Leaflet (gọi ngay sau L.map). o: { gesture, active() }. Trả về hàm gỡ. */
export function stepWheelZoom(m, { gesture = false, active } = {}) {
  m.scrollWheelZoom.disable()
  const box = m.getContainer()
  let last = 0 // lần cuối nhận sự kiện wheel
  let fired = 0 // lần cuối đã đổi mức
  let armed = false // đã bấm vào bản đồ: con lăn phóng to cho tới khi chuột rời bản đồ
  let hint = null
  let hintT = null
  const showHint = () => {
    if (!hint) {
      hint = document.createElement('div')
      hint.className = 'wheel-hint'
      hint.textContent = `Giữ ${isMac ? '⌘' : 'Ctrl'} + cuộn chuột để phóng to, thu nhỏ bản đồ (hoặc bấm vào bản đồ trước)`
      box.appendChild(hint)
    }
    hint.classList.add('on')
    clearTimeout(hintT)
    hintT = setTimeout(() => hint?.classList.remove('on'), HINT_MS)
  }
  const arm = () => {
    armed = true
    hint?.classList.remove('on')
  }
  const disarm = () => (armed = false)
  const onWheel = (e) => {
    // bảng "Lớp bản đồ", nút +/-: để chúng tự cuộn danh sách
    if (e.target.closest?.('.lp, .leaflet-control, .map-float')) return
    if (gesture && !armed && !e.ctrlKey && !e.metaKey && !active?.()) {
      showHint() // không preventDefault: trang cuộn tiếp như thường
      return
    }
    e.preventDefault()
    const now = Date.now()
    const fresh = now - last > GAP
    last = now
    const dy = e.deltaMode ? e.deltaY * 40 : e.deltaY
    if (Math.abs(dy) < MIN_DELTA) return
    if (!fresh && now - fired < STEP) return
    fired = now
    const z = m.getZoom() + (dy < 0 ? 1 : -1)
    const to = Math.max(m.getMinZoom(), Math.min(m.getMaxZoom(), z)) // mức thu nhỏ hết cỡ có thể lẻ (vừa khít Việt Nam)
    if (to !== m.getZoom()) m.setZoomAround(m.mouseEventToContainerPoint(e), to)
  }
  box.addEventListener('wheel', onWheel, { passive: false })
  if (gesture) {
    box.addEventListener('mousedown', arm)
    box.addEventListener('mouseleave', disarm)
  }
  return () => {
    clearTimeout(hintT)
    box.removeEventListener('wheel', onWheel)
    box.removeEventListener('mousedown', arm)
    box.removeEventListener('mouseleave', disarm)
    hint?.remove()
  }
}
