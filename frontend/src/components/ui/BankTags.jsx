// Nhãn cạnh tài khoản nhận tiền (slide Mai 19/12/2026 mục 10, 11): đủ 3 ô chưa, tên chủ tài khoản có khớp tên CTV không. Chỉ cảnh báo.
import { bankParts } from '@/utils/format'
import { bankState, ownerMatches } from '@/utils/bank'
import { Pill } from './nt'
import './chiTra.css'

export default function BankTags({ bank, names }) {
  const st = bankState(bank)
  if (!st) return null
  const { owner } = bankParts(bank)
  return (
    <>
      {' '}
      <span className="bank-tags">
        <Pill tone={st === 'ok' ? 'ok' : 'wait'}>{st === 'ok' ? 'Hợp lệ' : 'Cần kiểm tra'}</Pill>
        {owner && (ownerMatches(owner, ...names) ? <Pill tone="ok">Khớp</Pill> : <Pill tone="wait">Khác tên CTV</Pill>)}
      </span>
    </>
  )
}
