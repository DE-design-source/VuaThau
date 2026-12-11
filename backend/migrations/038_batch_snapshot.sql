-- Phiếu chi giữ lại số liệu lúc lập (audit 14a, 14b):
--  * batches.ctv_bank: tài khoản nhận lúc lập phiếu (CTV đổi ngân hàng sau đó không làm sai phiếu cũ).
--    NULL = phiếu lập trước migration này: hiện tài khoản hiện tại của CTV.
--  * batch_houses: hồ sơ đã nằm trong phiếu. Huỷ phiếu chỉ gỡ houses.batch_id (hồ sơ về chờ thanh toán),
--    dòng ở đây giữ lại để trang phiếu chi vẫn thấy số hồ sơ và danh sách (đánh dấu đã huỷ).
ALTER TABLE batches ADD COLUMN IF NOT EXISTS ctv_bank TEXT;

CREATE TABLE IF NOT EXISTS batch_houses (
    batch_id BIGINT NOT NULL REFERENCES batches (id) ON DELETE CASCADE,
    house_id BIGINT NOT NULL REFERENCES houses (id) ON DELETE CASCADE,
    amount   BIGINT NOT NULL DEFAULT 0, -- tiền hồ sơ lúc lập phiếu
    PRIMARY KEY (batch_id, house_id)
);
CREATE INDEX IF NOT EXISTS idx_batch_houses_house ON batch_houses (house_id);

-- Phiếu đang hiệu lực: lấy từ houses.batch_id.
INSERT INTO batch_houses (batch_id, house_id, amount)
SELECT batch_id, id, amount FROM houses WHERE batch_id IS NOT NULL
ON CONFLICT DO NOTHING;

-- Phiếu đã huỷ trước migration: dựng lại từ lịch sử hồ sơ ("Huỷ thanh toán", ghi chú "phiếu chi #<id>: <lý do>").
INSERT INTO batch_houses (batch_id, house_id, amount)
SELECT b.id, h.id, h.amount
FROM house_logs l
JOIN houses h ON h.id = l.house_id
JOIN batches b ON b.id = substring(l.note FROM '^phiếu chi #([0-9]+):')::BIGINT
WHERE l.action = 'Huỷ thanh toán' AND l.note ~ '^phiếu chi #[0-9]+:'
ON CONFLICT DO NOTHING;
