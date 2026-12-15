import { toast } from '@/services/toast'

/** Lưu Blob về máy với tên file cho trước (báo đã tải). */
export function saveBlob(blob, filename) {
  const url = URL.createObjectURL(blob)
  const a = Object.assign(document.createElement('a'), { href: url, download: filename })
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
  toast(`Đã tải về: ${filename}`)
}
