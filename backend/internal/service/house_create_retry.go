package service

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// createRetryTTL: app gửi lại lô tạo hồ sơ (cùng request_id) trong chừng này thì trả hồ sơ đã tạo.
const createRetryTTL = 30 * time.Minute

// createRetries: hồ sơ vừa tạo theo request_id app gửi kèm POST /houses. App hết giờ chờ trong khi máy chủ đã tạo
// xong hồ sơ thì bấm gửi lại đúng lô đó (cùng request_id): trả hồ sơ đã tạo thay vì báo "ảnh đã nộp" và để CTV kẹt.
// Chỉ khớp theo request_id của cùng CTV (không theo ảnh), nhớ trong RAM: máy chủ khởi động lại thì quên (như trước).
type createRetries struct {
	mu   sync.Mutex
	byID map[string]createdHouse
}

type createdHouse struct {
	houseID int64
	at      time.Time
}

func createKey(userID int64, requestID string) string {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" || len(requestID) > 64 {
		return ""
	}
	return fmt.Sprintf("%d:%s", userID, requestID)
}

// get: hồ sơ đã tạo cho request_id này trong createRetryTTL (0: chưa có).
func (c *createRetries) get(userID int64, requestID string, now time.Time) int64 {
	key := createKey(userID, requestID)
	if key == "" {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	h, ok := c.byID[key]
	if !ok || now.Sub(h.at) > createRetryTTL {
		return 0
	}
	return h.houseID
}

func (c *createRetries) put(userID int64, requestID string, houseID int64, now time.Time) {
	key := createKey(userID, requestID)
	if key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byID == nil {
		c.byID = map[string]createdHouse{}
	}
	for k, h := range c.byID { // dọn mục quá hạn
		if now.Sub(h.at) > createRetryTTL {
			delete(c.byID, k)
		}
	}
	c.byID[key] = createdHouse{houseID: houseID, at: now}
}
