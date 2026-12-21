import { hsId, money } from './format'

/** Lựa chọn cho ô "Hồ sơ liên quan (tuỳ chọn)": thắc mắc tiền, thưởng / trừ. */
export const houseOptions = (houses) => [
  { value: '', label: 'Không chọn' },
  ...houses.map((h) => ({ value: String(h.id), label: `${hsId(h.id)} · ${money(h.amount)}${h.address ? ` · ${h.address}` : ''}` })),
]
