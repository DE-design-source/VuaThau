// Mã VietQR chuyển khoản tạo ngay trong trình duyệt (chuẩn NAPAS / EMVCo): số tài khoản CTV không gửi ra dịch vụ ngoài.
import qrcode from 'qrcode-generator'

/** 1 trường EMV: mã trường + độ dài 2 chữ số + nội dung. */
const tlv = (id, v) => id + String(v.length).padStart(2, '0') + v

/** CRC-16/CCITT-FALSE, 4 chữ số hex viết hoa. */
function crc16(s) {
  let c = 0xffff
  for (const ch of s) {
    c ^= ch.charCodeAt(0) << 8
    for (let i = 0; i < 8; i++) c = (c & 0x8000 ? (c << 1) ^ 0x1021 : c << 1) & 0xffff
  }
  return c.toString(16).toUpperCase().padStart(4, '0')
}

/** Chuỗi trong mã: chuyển nhanh tới tài khoản, tiền VND, có sẵn số tiền + nội dung. memo: chữ không dấu, tối đa 40 ký tự. */
export function vietQrText({ bin, no, amount, memo }) {
  const to = tlv('00', 'A000000727') + tlv('01', tlv('00', bin) + tlv('01', no)) + tlv('02', 'QRIBFTTA')
  const body =
    tlv('00', '01') + tlv('01', '12') + tlv('38', to) + tlv('53', '704') + tlv('54', String(amount)) + tlv('58', 'VN') + tlv('62', tlv('08', memo)) + '6304'
  return body + crc16(body)
}

/** Ảnh mã QR (SVG dạng data URL), viền trắng 4 ô theo chuẩn. */
export function qrImage(text) {
  const q = qrcode(0, 'M')
  q.addData(text)
  q.make()
  return `data:image/svg+xml,${encodeURIComponent(q.createSvgTag({ cellSize: 4, margin: 16, scalable: true }))}`
}
