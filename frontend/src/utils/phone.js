// Góp ý 05/12/2026: khách mở web trên điện thoại vào thẳng app (/app/, giao diện CTV: chụp xong mới bắt đăng nhập).
// ?web=1 giữ bản web trong phiên này (nhân viên muốn xem bản đồ web trên điện thoại).
const KEEP = 'vt_keep_web'

export function keepWeb() {
  try {
    if (new URLSearchParams(window.location.search).get('web') === '1') sessionStorage.setItem(KEEP, '1')
    return sessionStorage.getItem(KEEP) === '1'
  } catch {
    return false
  }
}

export function isPhone() {
  const ua = navigator.userAgent || ''
  return /iPhone|iPod|Android.+Mobile|Windows Phone/i.test(ua)
}

export const phoneGoesToApp = () => isPhone() && !keepWeb()
