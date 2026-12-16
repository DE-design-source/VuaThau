-- Mốc "lần CTV gửi duyệt gần nhất" (rà lỗi 15/12/2026, slide 44). Idempotent.
--
-- Lúc gửi, tiền hồ sơ tính tuổi ảnh tới đúng lúc gửi đó; trang chi tiết / đổi loại chụp trước đây lại tính tới lần gửi
-- ĐẦU (submitted_at), nên hồ sơ bị trả lại rồi gửi lại có ảnh "quá 30 ngày" lúc gửi lại vẫn hiện đạt và tiền nhảy.
-- sent_at (046) không dùng được vì admin xử lý là trigger xoá. Cột này giữ nguyên khi admin duyệt / trả lại / hoàn tác.
ALTER TABLE houses ADD COLUMN IF NOT EXISTS last_sent_at TIMESTAMPTZ;

-- Hồ sơ cũ: lần "Gửi duyệt" cuối trong lịch sử, không có thì lúc gửi còn lưu (sent_at), cuối cùng là lần gửi đầu.
-- Chỉ điền dòng còn trống: chạy lại không đổi giá trị đã có.
UPDATE houses h SET last_sent_at = COALESCE(
        (SELECT MAX(l.at) FROM house_logs l WHERE l.house_id = h.id AND l.action = 'Gửi duyệt'),
        h.sent_at, h.submitted_at)
    WHERE h.last_sent_at IS NULL AND h.submitted_at IS NOT NULL;
