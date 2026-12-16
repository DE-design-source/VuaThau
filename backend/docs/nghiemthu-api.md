# API nghiệm thu (`/api/v1`)

Dùng chung cho **app CTV** (Flutter) và **web quản lý** (React, admin + kế toán). Cùng một CSDL nên dữ liệu thông nhau.

Quy ước chung (như [api.md](api.md)):

- Mọi response là envelope `{"success": true, "data": ...}` hoặc `{"success": false, "error": "câu báo tiếng Việt"}`.
- Đăng nhập trả JWT; gửi `Authorization: Bearer <token>`. Đổi mật khẩu, bị khoá: token cũ hết hiệu lực (401).
- Mã lỗi: 400 dữ liệu sai, 401 chưa đăng nhập / hết phiên, 403 không có quyền hoặc tài khoản bị khoá, 404 không thấy, 409 trùng.
- Thời gian (`*_at`) là RFC 3339 giờ Việt Nam, vd `2026-11-13T14:13:05+07:00`. `exif_time`, `ai_time` của ảnh là chuỗi `YYYY-MM-DD HH:MM`.
- Tiền là số nguyên đồng (VND).
- Thao tác ghi trả `data.message` (câu báo để hiện cho người dùng) cùng các trường riêng.
- Vai trò: `ctv` (cộng tác viên), `admin`, `ketoan` (kế toán), `kiemduyet` (người kiểm duyệt, web), `sale`, `thamdinh`
  (thẩm định viên, web), `nhathau`. Cột "Ai" ghi vai trò được gọi. Quyền theo "Phân quyền v0.5" (16/12/2026), xem mục
  [Phân quyền](#phân-quyền-v05).

Trạng thái hồ sơ: `nhap` (đang soạn), `tra_lai` (trả lại, CTV sửa), `cho_duyet`, `tu_choi`, `da_duyet` (chờ thanh toán), `da_chi` (đã thanh toán).

## Đối tượng

```jsonc
// User
{ "id": 7, "username": "0901234567", "name": "Nguyễn Văn A", "role": "ctv", "email": "a@gmail.com",
  "bank": "Vietcombank · 0123456789 · NGUYEN VAN A", "locked": 0, "created_at": "..." }
// locked: 0 bình thường, 1 bị khoá, 2 CTV đã tự xoá tài khoản

// Bank (tách từ User.bank)
{ "name": "Vietcombank", "no": "0123456789", "owner": "NGUYEN VAN A" }

// Money (tiền của 1 CTV, đã cộng thưởng/trừ)
{ "paid": 350000, "owed": 175000, "approved": 5, "reviewing": 35000 }

// HouseRow (dòng trong danh sách)
{ "id": 12, "ctv_id": 7, "ctv_name": "Nguyễn Văn A", "status": "cho_duyet", "address": "...", "amount": 35000,
  "dup": "", "created_at": "...", "cover_id": 101, "photos_total": 6, "photos_valid": 5 }

// House (chi tiết) = HouseRow + các trường dưới
{ "ctv_phone": "0901234567", "ctv_bank": "...", "lat": 10.8, "lng": 106.6, "contractor_name": "...",
  "contractor_phone": "...", "floors": 3, "stage": "Xây phần thô", "note": "lý do trả lại / từ chối",
  "ai_state": "", "batch_id": null }
// ai_state: "" chưa đọc, "dang_doc" AI đang đọc, "xong", "loi"

// Photo
{ "id": 101, "exif_time": "2026-11-13 14:10", "ai_time": "", "lat": 10.8, "lng": 106.6, "address": "...",
  "is_site": true, "dup_of": null, "problems": ["Ảnh chụp quá 30 ngày"] }   // problems rỗng = ảnh đạt

// Log
{ "id": 1, "house_id": 12, "batch_id": null, "user_name": "Admin", "action": "Duyệt", "note": "", "at": "..." }

// Step (tiến trình 4 bước của hồ sơ)
{ "title": "Admin duyệt", "who": "Admin", "state": "done|current|todo|bad", "at": "...|''", "hint": "" }

// Batch (phiếu chi)
{ "id": 3, "status": "da_chi|huy", "total": 210000, "ref": "FT123", "has_receipt": true, "receipt_version": "a1b2",
  "ctv_id": 7, "ctv_name": "...", "ctv_phone": "...", "ctv_bank": "...", "by_name": "Kế toán A",
  "created_at": "...", "house_count": 6 }

// Adjustment (thưởng > 0, trừ < 0)
{ "id": 2, "ctv_id": 7, "amount": -20000, "note": "...", "batch_id": null, "by_name": "...", "created_at": "..." }
```

## Công khai

| Method | Path | Mô tả |
|---|---|---|
| GET | `/config` | Hằng số chung (xem dưới) |
| POST | `/auth/login` | `{login, password}` → `AuthResult` |
| POST | `/auth/register` | CTV đăng ký → `AuthResult` |
| POST | `/auth/google` | `{id_token}` → `AuthResult` hoặc `{registered:false, google:{email,name}}` |

Trang tải app `GET /tai-app` (HTML, ngoài `/api/v1`). Mỗi lần `/tai-app/buildmap.apk` hoặc `/tai-app/vuathau.apk` gửi tới byte cuối của file thì tính 1 lượt tải; tải dở, `HEAD`, hoặc chỉ xin phần cuối dưới 5% file không tính.
Mỗi lượt cộng vào `app_downloads` (theo file APK) và `app_download_days` (theo ngày), rồi báo vào nhóm Lark qua webhook ở biến `LARK_APP_DOWNLOAD_WEBHOOK` (địa chỉ bí mật, chỉ đặt trong `.env`; trống: chỉ đếm). Lời báo gồm giờ tải, phiên bản, số lượt, dung lượng, thiết bị, trình duyệt, thời gian tải (chỉ khi tải liền một mạch); không gồm IP. Trang tự gắn tên máy vào link tải (`?may=&android=`) vì Chrome không gửi sẵn. Tải dồn dập thì báo 5 tin liền rồi 10 giây 1 tin; lượt chưa báo riêng hoặc gửi Lark không được thì tin sau nhắc lại. Bot Lark phải tắt "Signature verification"; bật từ khoá thì dùng chữ "vừa tải app".

`GET /config`:
```jsonc
{ "statuses": { "nhap": {"label": "Đang soạn", "ctv_label": "Chưa gửi", "tone": "draft"}, ... },
  "status_order": ["nhap","tra_lai","cho_duyet","tu_choi","da_duyet","da_chi"],
  "min_photos": 5, "max_photos": 20, "pay_min": 5,
  "pay": [0,0,0,0,0,35000,50000, ...],          // pay[n]: tiền 1 hồ sơ có n ảnh đạt (n = 0..max_photos)
  "stages": ["Đào móng / làm móng", ...], "banks": ["Vietcombank", ...],
  "reasons": {"tra_lai": [...], "tu_choi": [...]},
  "google_client_id": "" }                         // trống: ẩn nút Google
```

`AuthResult`: `{ "user": User, "access_token": "...", "expires_in": 2592000 }`.

`POST /auth/login`: `login` là SĐT (CTV) hoặc tên đăng nhập (nhân viên). Sai 5 lần liền: khoá đăng nhập 5 phút (429).
Tài khoản bị khoá: 403.

`POST /auth/register` (CTV):
`{ "name", "phone", "password", "bank_name", "bank_no", "bank_owner", "id_token"? }`.
Có `id_token` (Google): gắn Google vào tài khoản mới. Nếu SĐT đã có tài khoản CTV chưa gắn Google và đúng mật khẩu:
gắn Google vào tài khoản cũ (không cần ngân hàng). SĐT trùng mà sai mật khẩu: 409.

## Tài khoản (mọi vai trò)

| Method | Path | Mô tả |
|---|---|---|
| GET | `/me` | `{user, bank: Bank, money?: Money, todo: n}` (money chỉ với CTV; todo = số việc chờ của vai trò) |
| PUT | `/me/bank` | CTV: `{bank_name, bank_no, bank_owner}` → `{message, user}` |
| PUT | `/me/password` | `{old, new}` → `{message, access_token, expires_in}` (token mới) |
| DELETE | `/me` | CTV tự xoá tài khoản → `{message}` |

`todo`: CTV = hồ sơ nháp + bị trả lại; admin = hồ sơ chờ duyệt; kế toán = số CTV đủ điều kiện thanh toán.

### `POST /auth/switch-role` (CTV, nhà thầu): chuyển giữa Cộng tác viên và Nhà thầu trên cùng SĐT

Body `{role: "ctv" | "nhathau", company?: "Tên công ty"}` → như đăng nhập: `{user, access_token, expires_in, message}`;
app chuyển sang màn hình của `user.role` mới.

- Mỗi SĐT là 1 tài khoản: API đổi vai trò của chính tài khoản đó. Hồ sơ CTV, phiếu chi, dự án nhà thầu vẫn gắn với
  tài khoản, chuyển lại là thấy.
- Sang nhà thầu lần đầu: tạo hồ sơ công ty (đã xác minh) với `company` (bỏ trống được, sửa sau ở `PUT /nt/profile`).
  Đã có hồ sơ công ty thì giữ nguyên.
- 409 khi: đang là vai trò đó rồi; CTV còn hồ sơ đang soạn (có ảnh), cần sửa, chờ duyệt, chờ thanh toán hoặc
  thưởng / trừ chưa vào phiếu chi (xong hết mới cho sang nhà thầu, để tiền không mất khỏi danh sách CTV của kế toán).
- 400: `role` khác `ctv` / `nhathau`. 403: tài khoản nhân viên.

## CTV

| Method | Path | Mô tả |
|---|---|---|
| GET | `/ctv/home?tab=` | Trang Hồ sơ của tôi |
| GET | `/ctv/income` | Thu nhập |
| GET | `/geocode?lat=&lng=` | `{address}` (lỗi tra cứu: `""`) |
| POST | `/photos/check` | multipart `file`, `meta`? → `{problems: [], ai: bool}` (AI kiểm 1 ảnh trước khi nộp) |
| POST | `/houses` | multipart `files` (nhiều), `meta`? → `{message, messages: [], house_id: 12 \| null}` |
| PUT | `/houses/{id}` | `{address, floors, stage, contractor_name, contractor_phone, submit: bool}` → `{message, submitted}`. Ô không gửi lên thì giữ nguyên, ô gửi rỗng (`""` / `null`) thì xoá |
| POST | `/houses/{id}/photos` | multipart `files`, `meta`? → `{message, messages, added}` |
| DELETE | `/houses/{id}/photos/{pid}` | → `{message}` |
| GET | `/houses/{id}/state` | `{ai_state, status}` (hỏi định kỳ khi AI đang đọc) |

`meta`: JSON mảng (cùng thứ tự `files`) hoặc object (với `/photos/check`) do camera trong app gửi:
`{"t": "YYYY-MM-DD HH:MM", "lat": 10.8, "lng": 106.6, "acc": 8, "addr": "..."}`. Chỉ dùng khi ảnh không có EXIF tương ứng.

`GET /ctv/home?tab=`: tab là `""`, `can_lam`, `dang_duyet`, `da_duyet`, `da_nhan`, `tu_choi`.
```jsonc
{ "rows": [HouseRow], "tabs": [{"key": "", "label": "Tất cả", "count": 9}, ...], "total": 9, "money": Money, "todo": 2 }
```

`GET /ctv/income`: `{ "money": Money, "bank": Bank, "user_bank": "chuỗi gốc", "pays": [Payout], "adjustments": [Adjustment] (chưa trả) }`
với `Payout = {id, created_at, ref, house_count, total}`.

`POST /houses`: ảnh không nhận được (trùng, hỏng, quá 20MB...) liệt kê trong `messages`. Không ảnh nào nhận: `house_id: null`.
`POST /houses` và `POST /houses/{id}/photos` (CTV nộp từ app) không nhận ảnh chụp lại cùng khung hình với ảnh đã có
trong hồ sơ (kể cả ảnh gửi trước trong cùng lượt): băm `sim_hash` bỏ phần chữ app in lên ảnh, khác <= 6/64 bit;
`messages` có dòng `"anh-2.jpg: ảnh gần giống ảnh 01 đã có trong hồ sơ, chụp góc khác"`. Ảnh Messenger không áp dụng.

**Sửa ảnh sau khi gửi** (15/12/2026): bấm Gửi duyệt xong (`PUT /houses/{id}` `submit: true` thành công), CTV chủ hồ sơ còn
1 tiếng (`model.EditAfterSubmit`) để `POST`/`DELETE` `/houses/{id}/photos` và `/houses/{id}/videos` khi hồ sơ vẫn
`cho_duyet`: cùng kiểm tra như lúc soạn (trùng ảnh, chụp lại cùng khung, tối đa ảnh / video), AI đọc ảnh vừa thêm,
tiền tính lại (trừ khi tiền đang sửa tay), lịch sử ghi `"CTV sửa ảnh sau khi gửi"`. Xoá ảnh: phải còn ít nhất 1 ảnh (400).
Thông tin công trình vẫn khoá. Hết 1 tiếng: 403 `"Hồ sơ đã gửi quá 1 tiếng, không sửa ảnh được nữa."`. Admin xử lý
(duyệt, trả lại, từ chối) là hết hạn ngay, hoàn tác về chờ duyệt không mở lại; gửi lại sau khi bị trả lại: hạn mới.
Lúc gửi lưu ở `houses.sent_at` (migration 046; khác `submitted_at` là lần gửi đầu).

## Hồ sơ (CTV chủ hồ sơ, admin, kế toán, thẩm định viên)

| Method | Path | Mô tả |
|---|---|---|
| GET | `/houses/{id}` | Chi tiết |
| GET | `/photos/{pid}` | Ảnh JPEG thu nhỏ 1568px; `?original=1`: ảnh gốc. Cần đăng nhập |
| GET | `/batches/{id}` | Phiếu chi (CTV: chỉ phiếu chưa huỷ của mình, không kèm lịch sử) |
| GET | `/batches/{id}/receipt` | Ảnh biên lai |

`GET /houses/{id}`:
```jsonc
{ "house": House, "photos": [Photo], "logs": [Log], "steps": [Step],
  "checklist": [{"key": "anh|address|contractor_name|contractor_phone|floors|stage", "label": "...", "ok": false, "message": "Thiếu địa chỉ công trình"}],
  "todo": [ "message", ... ],            // điều còn thiếu để gửi duyệt (checklist chưa đạt)
  "bad_fields": ["contractor_phone"],    // ô có giá trị nhưng sai dạng
  "issues": [{"index": 2, "problems": ["..."]}],   // index bắt đầu từ 1
  "ai_fields": ["address", "stage"],     // ô còn giữ nguyên giá trị AI đọc
  "valid": 5, "pay": 35000, "editable": true, "queue_left": 14,
  "edit_until": "2026-12-15T10:30:00+07:00" | null, // hồ sơ đã gửi: CTV còn thêm / xoá ảnh, video tới lúc này; null: không có / hết hạn
  "can_edit_photos": true }             // CTV chủ hồ sơ thêm / xoá ảnh, video được lúc này (soạn, trả lại, hay còn hạn sửa)
```

## Admin

| Method | Path | Mô tả |
|---|---|---|
| GET | `/admin/queue` | `{rows: [HouseRow]}` hồ sơ chờ duyệt |
| POST | `/admin/approve` | `{ids: [..]}` duyệt nhiều → `{message, approved}` |
| POST | `/houses/{id}/review` | `{action: "duyet\|tra_lai\|tu_choi", reason, media_sig?}` → `{message, next_id \| null, left}`. `media_sig`: lấy từ `GET /houses/{id}`; bộ ảnh / video vừa đổi thì 409 "Ảnh của hồ sơ vừa thay đổi..." (không gửi: không so) |
| POST | `/houses/{id}/undo` | Đưa về chờ duyệt → `{message}` |
| PUT | `/houses/{id}/info` | Sửa thông tin công trình (chưa thanh toán) → `{message}`. Chỉ ghi ô có gửi lên |
| GET | `/staff?role=` | `{rows: [User]}` admin, kế toán, sale, người kiểm duyệt; `role=thamdinh`: chỉ thẩm định viên (chỉ admin) |
| POST | `/staff` | `{login, name, role: admin\|ketoan\|sale\|kiemduyet\|thamdinh, password}` → `{message, user}` (chỉ admin) |
| GET | `/admin/activity?user=&day=YYYY-MM-DD` | Nhật ký thao tác nhân viên trong ngày (mặc định hôm nay), mới nhất trước, tối đa 500 dòng: `{rows: [Log], day}` (chỉ admin) |
| POST | `/ctvs` | Tạo tài khoản CTV `{name, phone, password, bank_name?, bank_no?, bank_owner?}` → `{message, user}` (201; SĐT đã có: 409) |
| POST | `/users/{id}/lock` | `{locked: bool}` → `{message}` |
| POST | `/users/{id}/password` | `{password}` → `{message}` |
| GET | `/settings` | `{price_min, price_more, min_photos, pay_min}` |
| PUT | `/settings` | cùng dạng → `{message, settings}` |

## Admin, kế toán, người kiểm duyệt (quyền từng API: mục Phân quyền)

| Method | Path | Mô tả |
|---|---|---|
| PUT | `/houses/{id}/amount` | `{amount, reason}` (hồ sơ đã duyệt) → `{message}` |
| GET | `/houses?status=&q=&ctv=&from=&to=&page=` | Tổng quan |
| GET | `/ctvs?q=&region=&kind=&bank=&status=&from=&to=&page=` | Danh sách CTV, mới đăng ký lên trước. `from`, `to`: ngày đăng ký (YYYY-MM-DD, giờ Việt Nam) |
| GET | `/ctvs/{id}` | 1 CTV (gồm cả người đã chuyển sang nhà thầu nếu còn hồ sơ / thưởng trừ CTV) |
| POST | `/ctvs/{id}/adjustments` | `{amount, reason}` → `{message}` |
| DELETE | `/adjustments/{id}` | Xoá khoản chưa trả → `{message}` |
| GET | `/batches` | `{rows: [Batch], total_paid}` (200 phiếu gần nhất) |
| GET | `/batches/{id}` | `{batch: Batch, rows: [HouseRow], adjustments: [Adjustment], logs: [Log], total}` (kể cả phiếu đã huỷ) |
| GET | `/reports?from=&to=&group=day\|week\|month` | Báo cáo |
| GET | `/reports/export?from=&to=` | File Excel chi tiết |

`GET /houses`: `{ rows, found, page, pages, counts: {status: n}, amounts: {status: tiền}, chips: {status: n theo bộ lọc},
ctv_total, ready_ctvs, ctv_name, filter: {status, q, ctv, from, to} }` (50 dòng/trang).

`GET /ctvs`: `{ rows: [{id, username, name, email, locked, created_at, houses, waiting, approved, paid, owed, last_at, switched}], found, page, pages }`.

`GET /ctvs/{id}`: `{ user: User, bank: Bank, money: Money, rows: [HouseRow], counts: {status: n}, pays: [Payout], adjustments: [Adjustment] }`.

`GET /reports`: `{ from, to, group, periods: [{key, batches, ctvs, houses, total}], per_ctv: [{ctv_id, name, username, batches, houses, total}],
flow: {submitted, approved, returned, rejected}, new_ctvs, total, batches, houses }`.

## Thẩm định viên

Tài khoản web do admin thêm (trang Thẩm định viên). Xem `GET /houses`, `GET /houses/{id}`, `GET /photos/{pid}`;
không duyệt, không sửa hồ sơ. Dữ liệu rút gọn: không có tài khoản ngân hàng, SĐT CTV, tiền (`amount`, `pay`, `pay_scope`,
`amounts`, `owed`), bước Thanh toán, lịch sử phiếu chi; SĐT nhà thầu che. Mỗi thẩm định viên 1 phiếu thẩm định / hồ sơ, chỉ chính người đó xem và sửa.

| Method | Path | Mô tả |
|---|---|---|
| GET | `/houses/{id}/appraisal` | Phiếu của mình (chưa chấm: `scores` rỗng, `updated_at` null) |
| PUT | `/houses/{id}/appraisal` | `{scores: {key: 0..4}, note}` (0: bỏ chấm; cần ít nhất 1 tiêu chí hoặc ghi chú) → `{message, appraisal}` |

```jsonc
{ "criteria": [{"key": "ve_sinh", "label": "Vệ Sinh Công Trình"}, ...],   // 9 tiêu chí, thứ tự hiển thị
  "max_stars": 4, "house_id": 12, "scores": {"ve_sinh": 3, "mep": 4}, "note": "...", "updated_at": "2026-12-15T09:00:00+07:00" }
```

## Kế toán

| Method | Path | Mô tả |
|---|---|---|
| GET | `/accounting` | `{ready: [PayRow], waiting: [PayRow], total}` |
| GET | `/accounting/export?format=xlsx\|csv&ids=1,2` | File chuyển khoản hàng loạt |
| POST | `/accounting/pay` | `{ref, items: [{ctv_id, total}]}` → `{message, paid: [batch_id], skipped}` |
| GET | `/payouts/{ctv_id}` | `{user, bank, rows: [HouseRow], adjustments, total, memo}` |
| POST | `/payouts/{ctv_id}` | `{house_ids, adjustment_ids, total?, ref, exception?, reason?}` → `{message, batch_id}`. Chưa đủ số hồ sơ tối thiểu: gửi `exception: true` + `reason` (bắt buộc, lưu vào lịch sử phiếu chi). `total`: tổng đang thấy, lệch thì 409 "Số liệu vừa đổi...". Phiếu chỉ gồm thưởng/trừ (không còn hồ sơ) cũng lập được |
| PUT | `/batches/{id}` | `{ref}` sửa mã giao dịch → `{message}` |
| POST | `/batches/{id}/cancel` | `{reason}` → `{message}` |
| POST | `/batches/{id}/receipt` | multipart `file` → `{message}` |

`PayRow`: `{ctv_id, name, username, bank, house_count, total}`.

Trả tiền gửi kèm đúng danh sách / tổng tiền kế toán đang thấy: khác dữ liệu hiện tại (vừa có hồ sơ mới duyệt, vừa thêm thưởng)
thì máy chủ từ chối (409) để tránh trả nhầm.

## Hồ sơ Messenger, chặn chụp trùng, bản đồ (bản 2.1)

### Chặn chụp trùng công trình
Mỗi công trình chỉ nhận 1 hồ sơ trong `dup_days` ngày (cấu hình, mặc định 30). Khi CTV bấm Gửi duyệt
(`PUT /houses/{id}` với `submit: true`) và khi lấy hồ sơ từ Messenger, máy chủ tìm hồ sơ đã gửi duyệt trong hạn
(trừ bị từ chối) cách dưới `dup_radius_m` mét (mặc định 50), hoặc cùng SĐT nhà thầu ở gần:
- có ảnh giống hệt ảnh của hồ sơ đó (dHash): trùng;
- AI so ảnh 2 hồ sơ (tối đa 2 hồ sơ gần nhất, 3 ảnh mỗi bên), chắc từ 0.6: trùng;
- AI tắt / lỗi: chỉ trùng khi vừa trong bán kính vừa cùng SĐT nhà thầu; còn lại chỉ ghi cảnh báo `dup`.

Trùng: app nhận `submitted: false` và câu báo "Chưa gửi được: công trình này đã có người chụp ngày …";
hồ sơ Messenger tự chuyển `tu_choi`, `dup_of` = hồ sơ gốc, `note` = lý do (admin Hoàn tác được nếu AI nhầm).
`house` có thêm `source` (`app` | `inbox`), `dup_of`, `submitted_at`.

### `GET /map?ctv=&contractor=&status=&from=&to=&province=` (admin, người kiểm duyệt)
`contractor`: khoá trang Nhà thầu (`key` của `/contractors`). Lọc theo `ctv` / `contractor` thì có thêm `no_pos`: công trình chưa có
toạ độ (như `points`, `lat` / `lng` là null), và `contractor_name`. `points[].contractor_key`: khoá mở `/contractors/{key}`.
`{ points: [{id, lat, lng, status, ctv_id, ctv_name, address, contractor, source, at}], ctvs: [{id, name, phone,
total, recent, dups, inbox, last}], dup_days, filter }`. `total`: công trình đã gửi duyệt (không tính bị từ chối),
`recent`: trong `dup_days` ngày, `dups`: bị tự từ chối vì chụp trùng, `inbox`: gửi qua Messenger.

### Hồ sơ Messenger (dezon-inbox)
Bật khi có `INBOX_DATABASE_URL` (+ `INBOX_S3_ENDPOINT`, `INBOX_S3_BUCKET`, `INBOX_S3_ACCESS_KEY`, `INBOX_S3_SECRET_KEY`,
`INBOX_S3_REGION`; `INBOX_SYNC_EVERY` mặc định 5m). Đọc `project_logs` (chatbot "Cập nhật công trình") ở chế độ chỉ đọc,
ảnh tải từ kho S3; người gửi ghép vào CTV cùng SĐT, chưa có thì tạo CTV (chưa đăng nhập được tới khi admin đặt mật khẩu).
- `GET /admin/inbox` (admin): `{ enabled, running, at, added, rejected, error, total }`
- `POST /admin/inbox/sync` (admin): lấy ngay, trả như trên.

## Phân quyền v0.5

Từ 16/12/2026 (file "Vua Thầu Map – Phân quyền người dùng" v0.5). Ẩn menu trên web luôn đi kèm chặn ở API (403).

| Nhóm API | admin | ketoan | kiemduyet | sale | thamdinh |
|---|---|---|---|---|---|
| Duyệt: `/admin/queue`, `/admin/approve`, `/houses/{id}/review\|undo\|info\|scope\|split`, xoá / thêm ảnh, video, `/admin/inbox` | ✓ | | ✓ | | |
| Sửa giá `PUT /houses/{id}/amount`, thưởng / trừ `/ctvs/{id}/adjustments`, `DELETE /adjustments/{id}` | ✓ | | ✓ | | |
| `GET /houses`, `GET /houses/{id}` | ✓ | ✓ (*) | ✓ | | ✓ (rút gọn) |
| `GET /map` (lớp CTV, khách hàng), `/dezon/projects`, `/customers` | ✓ | | ✓ | `/customers`, `/dezon/projects` | `/dezon/projects` |
| `GET /ctvs`, `GET /ctvs/{id}` | ✓ | ✓ | ✓ | ✓ (**) | |
| Sửa CTV: `POST /ctvs`, `/ctvs/{id}/profile\|login\|bank`, `/ctv-kinds`; khoá `POST /users/{id}/lock` | ✓ | | ✓ (chỉ khoá CTV) | | |
| Nhân viên `/staff`, `/users/{id}/password`, nhật ký `/admin/activity`, đánh giá app | ✓ | | | | |
| Cấu hình `/settings`, `/settings/ai-rules`, `/settings/photo-order` | ✓ | | ✓ | | |
| Lập phiếu chi: `/accounting`, `/accounting/pay`, `/payouts/{ctv_id}`, `/batches/{id}` (sửa, huỷ, biên lai) | | ✓ | ✓ | | |
| `GET /batches`, `GET /batches/{id}` | ✓ | ✓ | ✓ | | |
| Tải Excel: `/accounting/export` (kế toán), `/reports`, `/reports/export` | ✓ (báo cáo) | ✓ | | | |
| Đối chiếu Messenger `/accounting/messenger` | ✓ | ✓ | ✓ | | |
| Nhà thầu `/contractors`, `/contractors/{key}` | ✓ | | ✓ | (`/sale/contractors`) | ✓ |
| Xác minh nhà thầu `POST /contractors/{key}/verify` | ✓ | | ✓ | | |
| Gộp / tách nhà thầu `POST /contractors/{key}/merge`, `/unmerge` | ✓ | | ✓ | | |
| Nhà thầu dùng app `GET/POST /admin/nt` (gán SĐT phụ: chỉ admin) | ✓ | | | ✓ | |
| Bản đồ, dự án sale `/sale/map`, `/sale/projects[/{id}]` | ✓ | | | ✓ | ✓ |
| Điểm thẩm định `GET /houses/{id}/appraisals` | ✓ | | | ✓ | |

(*) Kế toán: hồ sơ không có tên / SĐT nhà thầu, giá trị AI đọc khác (`ai_diff`), `ai_fields`, `issues`, lỗi từng ảnh;
ảnh xem bản đã che SĐT (ảnh gốc: admin, người kiểm duyệt).
(**) Sale: `GET /ctvs` có `paid`, `owed` = 0; `GET /ctvs/{id}` giữ tên, SĐT, ngân hàng (số TK đầy đủ), khu vực; `money` = 0,
`rows`, `pays`, `adjustments` rỗng, `counts` rỗng, `inbox` null.

`GET /sale/map` với sale có thêm `ctv_pins` (như `GET /map`) và `customers`; thẩm định viên, bản đồ công khai không có.

Tài khoản sale chỉ thấy công trình **đã duyệt** (`da_duyet`, `da_chi`): `/sale/map`, `/sale/projects[/{id}]`, `/sale/contractors`,
ảnh `GET /photos/{pid}`, `GET /houses/{id}/appraisals`; hồ sơ chờ duyệt / trả lại trả 404 hoặc không có trong danh sách. Admin, thẩm định viên
và bản đồ công khai giữ như cũ (cả hồ sơ đang chờ duyệt).

`GET /contractors`: mỗi dòng có thêm `stages` (giai đoạn) và `kinds` (mã loại công trình) của các công trình CTV chụp, cho bộ lọc
công trình ở trang Nhà thầu.

Gộp nhà thầu (bảng `contractor_links`, migration 050): nhóm ảnh CTV có tên biển hiệu trùng tên đúng 1 nhà thầu đăng ký (bỏ dấu,
hoa thường, chữ Công ty / TNHH...) mà SĐT không trùng đăng ký nào thì tự gộp vào nhà thầu đó. Dòng có `merged:
[{key, name, phone, total, by}]` (`by`: `ten` tự khớp, `tay` admin gộp). `POST /contractors/{key}/merge {into}`: gộp dòng chỉ
có từ ảnh CTV vào nhà thầu `into` (dòng đã đăng ký form: 400). `POST /contractors/{key}/unmerge {from}`: tách nhóm `from` ra,
không tự khớp nữa. `GET /map` dùng cùng khoá: `points[].contractor_key` và `?contractor=` tính cả nhóm đã gộp.

`GET /houses/{id}/appraisals` (admin, sale; sale chỉ hồ sơ sale xem được):
`{criteria, max_stars, rows: [{house_id, scores, note, updated_at, by}], total, max_total}`. `total`: tổng sao trung bình
các phiếu (làm tròn 0,1), `max_total` = 9 tiêu chí × 4 sao.

`GET /me` `todo` của người kiểm duyệt: số hồ sơ chờ duyệt (như admin).

## Thẩm định viên trên app (16/12/2026)

Thẩm định viên = tài khoản CTV + quyền thẩm định (`users.appraiser`, migration 049; tài khoản vai trò `thamdinh` cũ được chuyển
thành CTV có quyền này, phiếu giữ nguyên). `POST /staff` `{login: SĐT, name, role:"thamdinh"}` (không mật khẩu): tạo CTV có quyền thẩm định,
SĐT đã là CTV thì bật quyền cho CTV đó (SĐT của tài khoản khác: 409). `GET /staff` có thêm các CTV thẩm định (`appraiser: true`).

| API | Ai | Ghi chú |
|---|---|---|
| `PUT /ctvs/{id}/appraiser` `{on}` | admin, người kiểm duyệt | chỉ tài khoản CTV (khác: 400). `user.appraiser`, `/ctvs` `rows[].appraiser` |
| `GET /sale/projects`, `GET /sale/projects/{id}` | + CTV có quyền | CTV không có quyền: 403. SĐT nhà thầu che; `appraised`: mình đã lưu phiếu |
| `GET /photos/{pid}` | + CTV có quyền | ảnh hồ sơ đang hiện trên bản đồ (bản che SĐT) |
| `GET`, `PUT /houses/{id}/appraisal` | CTV có quyền (và `thamdinh` cũ) | CTV không có quyền: 403 |
| `POST /auth/phone` `{phone, as:"thamdinh"}` | ô Thẩm định (app, web) | CTV có quyền: đăng nhập như CTV; CTV chưa bật: 409; số chưa có tài khoản: 404 (không sang đăng ký); nhà thầu: 409 |
