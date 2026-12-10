// Quy tắc mật khẩu nhân viên web (admin, kế toán, sale): khớp service.MinStaffPassword bên máy chủ.
// Chỉ áp khi đặt / đổi mật khẩu; tài khoản cũ mật khẩu ngắn hơn vẫn đăng nhập được.
export const MIN_STAFF_PASSWORD = 8
export const STAFF_PASSWORD_HINT = `từ ${MIN_STAFF_PASSWORD} ký tự`

/** Đủ độ dài tối thiểu (đếm theo ký tự, như máy chủ). */
export const staffPasswordOk = (pw) => [...(pw || '')].length >= MIN_STAFF_PASSWORD
