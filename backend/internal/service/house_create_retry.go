package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// createRetryTTL: app gửi lại lô tạo hồ sơ (cùng request_id) trong chừng này thì trả hồ sơ đã tạo.
const createRetryTTL = 30 * time.Minute

// createSaveTime: thời gian tối đa lưu 1 lô tạo hồ sơ (app ngắt kết nối thì máy chủ vẫn lưu tiếp cho xong).
const createSaveTime = 8 * time.Minute

// createRetries: hồ sơ theo request_id app gửi kèm POST /houses. App hết giờ chờ / rớt mạng rồi gửi lại đúng lô đó
// (cùng request_id): lượt đầu còn đang lưu thì chờ nó xong, đã xong thì trả hồ sơ đã tạo, thay vì tạo hồ sơ thứ 2 và
// báo "ảnh đã nộp". Chỉ khớp theo request_id của cùng CTV (không theo ảnh), nhớ trong RAM: máy chủ khởi động lại thì
// quên (như trước).
type createRetries struct {
	mu   sync.Mutex
	byID map[string]createdHouse
	busy map[string]chan struct{} // lượt tạo đang chạy, đóng khi xong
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

// claim: houseID > 0: hồ sơ đã tạo cho request_id này. Không thì người gọi là lượt tạo, xong PHẢI gọi finish (mã hồ sơ,
// 0 nếu không tạo được). Lượt khác cùng request_id đang chạy: chờ (tới khi ctx huỷ).
func (c *createRetries) claim(ctx context.Context, userID int64, requestID string, now func() time.Time) (houseID int64, finish func(int64), err error) {
	key := createKey(userID, requestID)
	if key == "" {
		return 0, func(int64) {}, nil
	}
	for {
		c.mu.Lock()
		if running := c.busy[key]; running != nil {
			c.mu.Unlock()
			select {
			case <-running:
				continue
			case <-ctx.Done():
				return 0, nil, ctx.Err()
			}
		}
		if hid := c.find(key, now()); hid > 0 {
			c.mu.Unlock()
			return hid, nil, nil
		}
		if c.busy == nil {
			c.busy = map[string]chan struct{}{}
		}
		done := make(chan struct{})
		c.busy[key] = done
		c.mu.Unlock()
		return 0, func(hid int64) {
			if hid > 0 {
				c.put(userID, requestID, hid, now())
			}
			c.mu.Lock()
			delete(c.busy, key)
			c.mu.Unlock()
			close(done)
		}, nil
	}
}

func (c *createRetries) find(key string, now time.Time) int64 {
	h, ok := c.byID[key]
	if !ok || now.Sub(h.at) > createRetryTTL {
		return 0
	}
	return h.houseID
}

// get: hồ sơ đã tạo cho request_id này trong createRetryTTL (0: chưa có).
func (c *createRetries) get(userID int64, requestID string, now time.Time) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.find(createKey(userID, requestID), now)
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

// forget: hồ sơ của request_id này không còn, cho tạo lại.
func (c *createRetries) forget(userID int64, requestID string, houseID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if key := createKey(userID, requestID); c.byID[key].houseID == houseID {
		delete(c.byID, key)
	}
}
