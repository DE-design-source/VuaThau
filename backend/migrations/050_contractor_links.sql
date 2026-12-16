-- Gộp nhà thầu (góp ý slide 1 deck Mai, 16/12/2026): 1 nhà thầu bị tách 2 dòng (đăng ký form và tên trên biển hiệu
-- CTV chụp khác SĐT, vd "Hải Mộc" form = 0 công trình, "HẢI MỘC" từ ảnh CTV = 2).
-- photo_key: khoá nhóm ảnh CTV (SĐT chỉ số / "ten:<tên>"); target_key: dòng trang Nhà thầu nhận nhóm đó.
-- target_key = photo_key: admin tách ra, không tự khớp theo tên nữa.
CREATE TABLE IF NOT EXISTS contractor_links (
    photo_key  TEXT PRIMARY KEY,
    target_key TEXT NOT NULL,
    created_by BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
