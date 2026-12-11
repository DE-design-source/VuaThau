-- Cảnh báo / lý do trùng đã lưu ghi mã hồ sơ kiểu "#977" ("Gần hồ sơ #977", "Trùng công trình hồ sơ #1326"), trong khi
-- web / app hiện mã HS-00977 (audit 12/2026). Máy chủ nay ghi HS-xxxxx; đổi các câu đã lưu cho khớp.
-- Chỉ đổi đúng cụm "hồ sơ #<số>" (không xoá gì); chạy lại không đổi thêm (sau lần đầu không còn "hồ sơ #<số>").
DO $$
DECLARE
    w int;
BEGIN
    FOR w IN 1..5 LOOP
        UPDATE houses SET dup = regexp_replace(dup, 'hồ sơ #([0-9]{' || w || '})(?![0-9])', 'hồ sơ HS-' || repeat('0', 5 - w) || '\1', 'g')
            WHERE dup ~ 'hồ sơ #[0-9]';
        UPDATE houses SET note = regexp_replace(note, 'hồ sơ #([0-9]{' || w || '})(?![0-9])', 'hồ sơ HS-' || repeat('0', 5 - w) || '\1', 'g')
            WHERE note ~ 'hồ sơ #[0-9]';
    END LOOP;
    -- mã từ 6 số: không cần thêm số 0
    UPDATE houses SET dup = regexp_replace(dup, 'hồ sơ #([0-9]{6,})', 'hồ sơ HS-\1', 'g') WHERE dup ~ 'hồ sơ #[0-9]';
    UPDATE houses SET note = regexp_replace(note, 'hồ sơ #([0-9]{6,})', 'hồ sơ HS-\1', 'g') WHERE note ~ 'hồ sơ #[0-9]';
END $$;
