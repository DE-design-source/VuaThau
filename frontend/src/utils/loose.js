// Hồ sơ Messenger "Chờ phân loại": chưa duyệt, chưa trả được tới khi admin điền địa chỉ và nhà thầu (slide Mai 19/12/2026 mục 3).
const LABEL = 'Chờ phân loại' // như model.LooseLabel của máy chủ

export const isLoose = (h) => String(h?.dup || '').startsWith(LABEL)

/** "Chưa phân loại: thiếu địa chỉ, nhà thầu" + cảnh báo trùng công trình đi kèm (nếu có) */
export function looseText(h) {
  const miss = [!h.address && 'địa chỉ', !h.contractor_name && 'nhà thầu'].filter(Boolean)
  const i = h.dup.indexOf('. ')
  return `Chưa phân loại${miss.length ? `: thiếu ${miss.join(', ')}` : ''}${i > 0 ? `. ${h.dup.slice(i + 2)}` : ''}`
}
