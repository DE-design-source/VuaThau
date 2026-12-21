// Tài khoản nhận tiền của CTV: đúng 3 ô chưa, tên chủ tài khoản có khớp tên CTV không, mã VietQR.
import { bankParts } from './format'
import { fold } from './mapLayers'
import { qrImage, vietQrText } from './vietqr'

// Mã BIN theo danh sách ngân hàng của VietQR (api.vietqr.io/v2/banks, 21/12/2026); khoá: tên bỏ dấu, bỏ khoảng trắng.
const BIN = {
  vietcombank: '970436', vietinbank: '970415', bidv: '970418', agribank: '970405', techcombank: '970407', mbbank: '970422',
  acb: '970416', vpbank: '970432', sacombank: '970403', tpbank: '970423', vib: '970441', hdbank: '970437', shb: '970443',
  ocb: '970448', msb: '970426', seabank: '970440', eximbank: '970431', lpbank: '970449', namabank: '970428', cake: '546034',
  timo: '963388', momo: '971025', zalopay: '971101',
}
const key = (s) => fold(s).replace(/[^a-z0-9]/g, '')
const words = (s) => fold(s).replace(/[^a-z0-9]+/g, ' ').trim().split(' ').filter(Boolean)

/** '' chưa có tài khoản | 'ok' đủ ngân hàng, số (6-20 chữ số), chủ tài khoản | 'check' cần kiểm tra */
export function bankState(s) {
  if (!String(s || '').trim()) return ''
  const b = bankParts(s)
  return BIN[key(b.name)] && /^\d{6,20}$/.test(b.no) && b.owner ? 'ok' : 'check'
}

/** Tên chủ tài khoản khớp tên CTV hoặc tên Messenger: bỏ dấu, không phân biệt hoa thường, đủ mọi chữ của tên. */
export function ownerMatches(owner, ...names) {
  const o = new Set(words(owner))
  return names.some((n) => {
    const w = words(n)
    return w.length > 0 && w.every((x) => o.has(x))
  })
}

/** Ảnh mã VietQR (tạo trong web) có sẵn ngân hàng, số tài khoản, số tiền, nội dung. '' nếu tài khoản chưa đúng 3 ô. */
export function vietQrUrl(bank, amount, memo) {
  const b = bankParts(bank)
  if (bankState(bank) !== 'ok' || !(amount > 0)) return ''
  return qrImage(vietQrText({ bin: BIN[key(b.name)], no: b.no, amount, memo }))
}

/** Tên viết liền không dấu cho nội dung chuyển khoản: "Hùng Hữu" -> "HungHuu"; cả nội dung tối đa 40 ký tự */
export const memoName = (s) =>
  words(s)
    .map((w) => w[0].toUpperCase() + w.slice(1))
    .join('')
    .slice(0, 29)
