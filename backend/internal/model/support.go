package model

import "time"

// Chat hỗ trợ trong app (thiết kế "Chat hỗ trợ CTV", Kiểu 1, 25/12/2026).

// Chủ đề câu hỏi. TopicMoney: kế toán trả lời; còn lại admin.
const (
	TopicMoney     = "tien"
	TopicHouse     = "ho_so"
	TopicHowTo     = "cach_dung"
	TopicAppError  = "loi_app"
	TopicOther     = "khac"
	TopicVerify    = "xac_minh"
	TopicLogo      = "logo"
	TopicExplore   = "kham_pha"
	TopicSite      = "cong_trinh"
	TopicReport    = "bao_cao"
	SupportOpen    = "open"
	SupportClosed  = "closed"
	SenderUser     = "user"
	SenderStaff    = "staff"
	SenderAI       = "ai"
	SenderSystem   = "system"
	SupportRateMax = 3
)

// SupportTopics: chủ đề được hỏi theo vai trò người hỏi.
var SupportTopics = map[string][]string{
	RoleCTV:     {TopicMoney, TopicHouse, TopicHowTo, TopicAppError, TopicOther},
	RoleNhaThau: {TopicVerify, TopicLogo, TopicExplore, TopicSite, TopicReport, TopicOther},
}

// SupportHouse: hồ sơ gắn với câu hỏi (thẻ hồ sơ trong chat).
type SupportHouse struct {
	ID      int64  `json:"id"`
	Code    string `json:"code"`
	Status  string `json:"status"`
	Address string `json:"address"`
	Photos  int    `json:"photos"`
}

// SupportThread: 1 câu hỏi.
type SupportThread struct {
	ID         int64         `json:"id"`
	UserID     int64         `json:"user_id"`
	UserName   string        `json:"user_name"`
	UserPhone  string        `json:"user_phone"`
	UserRole   string        `json:"user_role"`
	Topic      string        `json:"topic"`
	Title      string        `json:"title"`
	House      *SupportHouse `json:"house"`
	Status     string        `json:"status"`
	Rating     *int          `json:"rating"`
	RatingNote string        `json:"rating_note"`
	StaffName  string        `json:"staff_name"`
	LastText   string        `json:"last_text"`
	LastSender string        `json:"last_sender"`
	LastAt     time.Time     `json:"last_at"`
	ClosedAt   *time.Time    `json:"closed_at"`
	CreatedAt  time.Time     `json:"created_at"`
	// Unread: số tin chưa đọc của người đang xem (người hỏi: tin của nhân viên / AI; nhân viên: tin của người hỏi).
	Unread int `json:"unread"`
}

// SupportMessage: 1 tin trong câu hỏi. Photo: có ảnh (tải ở /support/messages/{id}/photo).
type SupportMessage struct {
	ID         int64     `json:"id"`
	ThreadID   int64     `json:"thread_id"`
	Sender     string    `json:"sender"`
	SenderName string    `json:"sender_name"`
	Body       string    `json:"body"`
	Photo      bool      `json:"photo"`
	PhotoSHA   string    `json:"-"`
	CreatedAt  time.Time `json:"created_at"`
}

// SupportHours: giờ nhân viên trả lời. Phút trong ngày (giờ Việt Nam); Days: bit 0 = Chủ nhật ... bit 6 = Thứ bảy.
type SupportHours struct {
	OpenMin  int `json:"open_min"`
	CloseMin int `json:"close_min"`
	Days     int `json:"days"`
}

// DefaultSupportHours: 8:00 - 17:30, thứ hai - thứ bảy (chốt 25/12/2026).
var DefaultSupportHours = SupportHours{OpenMin: 8 * 60, CloseMin: 17*60 + 30, Days: 0b1111110}
