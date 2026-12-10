-- Trang chủ / công trình của nhà thầu (GET /nt/home, /nt/sites) lọc hồ sơ CTV theo "khoá nhà thầu" (SĐT chỉ chữ số,
-- không có SĐT thì "ten:" + tên) — mỗi SĐT (chính + phụ, 2 dạng 0.../84...) 1 lượt truy vấn. Trước đây mỗi lượt quét
-- cả bảng houses (10/12/2026). Index theo đúng biểu thức saleContractorKey (internal/repository/sale_repository.go):
-- đổi biểu thức ở đó thì đổi cả ở đây.
CREATE INDEX IF NOT EXISTS idx_houses_contractor_key ON houses (
    (COALESCE(NULLIF(regexp_replace(contractor_phone, '\D', '', 'g'), ''), 'ten:' || lower(btrim(contractor_name))))
);
