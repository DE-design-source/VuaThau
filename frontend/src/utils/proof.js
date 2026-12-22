import accountingApi from '@/api/accountingApi'

/** Lập phiếu chi xong thì gắn ảnh UNC vào từng phiếu. Phiếu đã ghi rồi nên lỗi tải ảnh không làm hỏng thao tác, chỉ báo thêm. */
export async function withReceipt(res, ids, file) {
  if (!file) return res
  const miss = []
  for (const id of ids) {
    try {
      await accountingApi.uploadReceipt(id, file)
    } catch {
      miss.push(`#${id}`)
    }
  }
  if (miss.length) res.data.message = [res.data.message, `Chưa tải được ảnh uỷ nhiệm chi cho phiếu chi ${miss.join(', ')}.`].flat()
  return res
}
