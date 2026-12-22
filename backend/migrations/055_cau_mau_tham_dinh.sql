-- Câu mẫu cho ghi chú thẩm định (slide 31, 22/12/2026): bấm câu mẫu để thêm vào ghi chú; admin sửa ở Cấu hình.
-- kind: 'tot' (điểm tốt) | 'luu_y' (cần lưu ý). Idempotent: câu mẫu ban đầu chỉ thêm lúc tạo bảng, chạy lại không ghi đè
-- danh sách admin đã sửa (kể cả khi admin xoá hết).
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = current_schema() AND tablename = 'appraisal_tips') THEN
        CREATE TABLE appraisal_tips (
            kind TEXT NOT NULL CHECK (kind IN ('tot', 'luu_y')),
            text TEXT NOT NULL,
            pos  INT  NOT NULL DEFAULT 0
        );
        INSERT INTO appraisal_tips (kind, text, pos) VALUES
            ('tot', 'Công trường gọn gàng', 0),
            ('tot', 'Bao che đầy đủ', 1),
            ('tot', 'Biển báo rõ thông tin', 2),
            ('luu_y', 'Thiếu lưới che', 0),
            ('luu_y', 'Vật tư để lấn đường', 1),
            ('luu_y', 'Không thấy đồ bảo hộ', 2);
    END IF;
END $$;
