-- Rà lỗi 14/12/2026. Idempotent.
-- 1. Khoá gộp nhà thầu: SĐT ghi "+84901..." / "84901..." là cùng nhà thầu với "0901...". Index theo đúng biểu thức
--    saleContractorKey (internal/repository/sale_repository.go); index 036 để lại cho bản cũ khi phải quay lại.
CREATE INDEX IF NOT EXISTS idx_houses_contractor_key0 ON houses (
    (COALESCE(NULLIF(regexp_replace(regexp_replace(contractor_phone, '\D', '', 'g'), '^84(\d{9,10})$', '0\1'), ''), 'ten:' || lower(btrim(contractor_name))))
);

-- 2. Khoản thưởng / trừ của phiếu chi đã huỷ: huỷ phiếu thì adjustments.batch_id về NULL (chờ trả lại, có thể bị xoá),
--    bản chụp này để phiếu đã huỷ vẫn liệt kê đủ khoản, cộng khớp tổng (như batch_houses với hồ sơ).
CREATE TABLE IF NOT EXISTS batch_adjustments (
    batch_id      BIGINT      NOT NULL REFERENCES batches (id) ON DELETE CASCADE,
    adjustment_id BIGINT      NOT NULL, -- không khoá ngoài: khoản có thể bị xoá sau khi huỷ phiếu
    ctv_id        BIGINT      NOT NULL,
    amount        BIGINT      NOT NULL,
    note          TEXT        NOT NULL DEFAULT '',
    created_by    BIGINT,
    created_at    TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (batch_id, adjustment_id)
);
