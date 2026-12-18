-- Tài khoản đã tự xoá (users.locked = 2) trước 18/12/2026: Anonymize chưa xoá hết thông tin cá nhân.
-- Xoá thêm: thông tin Messenger, ghi chú, khu vực của tài khoản; tên công ty, nhãn in ảnh của nhà thầu; dòng tự đăng ký
-- trong app (contractors "app-<SĐT>") của SĐT đã xoá mà không còn tài khoản nào dùng. Chạy lại không đổi gì thêm.
UPDATE users SET inbox_info = NULL, inbox_at = NULL, note = '', region = ''
WHERE locked = 2 AND (inbox_info IS NOT NULL OR inbox_at IS NOT NULL OR note <> '' OR region <> '');

UPDATE nt_profiles pf SET company = '', brand = '', logo_sha = '', updated_at = NOW()
FROM users u
WHERE u.id = pf.user_id AND u.locked = 2 AND (pf.company <> '' OR pf.brand <> '' OR pf.logo_sha <> '');

UPDATE contractors c SET name = 'Nhà thầu đã xoá', contact = '', phone = '', email = '', note = '', verified = false,
    lark_record = 'xoa-c' || c.id, updated_at = NOW()
WHERE c.lark_record LIKE 'app-%'
  AND EXISTS (SELECT 1 FROM deleted_phones d
      WHERE d.phone_hash = encode(sha256(convert_to(substr(c.lark_record, 5), 'UTF8')), 'hex'))
  AND NOT EXISTS (SELECT 1 FROM users u WHERE u.username = substr(c.lark_record, 5) AND u.locked <> 2);
