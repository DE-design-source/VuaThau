package tests

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"vuathau/backend/internal/integration/ai"
	"vuathau/backend/internal/model"
	"vuathau/backend/internal/service"
)

type fakeChat struct {
	mu     sync.Mutex
	system []string
}

func (f *fakeChat) Chat(_ context.Context, system string, turns []ai.ChatTurn) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.system = append(f.system, system)
	return fmt.Sprintf("Trợ lý trả lời lượt %d", len(turns)), nil
}

type pushLog struct {
	mu    sync.Mutex
	kinds []string
	title []string
}

func (p *pushLog) Notify(_ context.Context, token, kind, title, text string) error {
	if token == "" || title == "" || text == "" {
		return fmt.Errorf("thiếu nội dung")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.kinds, p.title = append(p.kinds, kind), append(p.title, title)
	return nil
}

func withChat(c ai.Chatter) envOption { return func(s *envSettings) { s.chat = c } }

func supView(t *testing.T, e *testEnv, tok string, id int64) service.SupportThreadView {
	t.Helper()
	r := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/support/threads/%d", id), tok, nil)
	expectStatus(t, r, http.StatusOK)
	var v service.SupportThreadView
	decodeData(t, r, &v)
	return v
}

func supList(t *testing.T, e *testEnv, tok string) []model.SupportThread {
	t.Helper()
	r := e.do(t, http.MethodGet, "/api/v1/support/threads", tok, nil)
	expectStatus(t, r, http.StatusOK)
	var l []model.SupportThread
	decodeData(t, r, &l)
	return l
}

// 25/12/2026: chủ đề tiền kế toán trả lời, còn lại admin, admin thấy hết; AI trả lời trước tới khi nhân viên vào chat.
func TestSupportChatRouting(t *testing.T) {
	t.Parallel()
	chat, push := &fakeChat{}, &pushLog{}
	e := newTestEnv(t, withChat(chat), withNotifier(push))
	e.sup.SetClock(func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, service.VN) }) // thứ năm, trong giờ
	ctv, other := e.register(t, "CTV hỏi"), e.register(t, "CTV khác")
	admin, kt := e.staff(t, model.RoleAdmin), e.staff(t, model.RoleKetoan)
	house := e.newHouse(t, ctv, 5, 25120, 10.25)
	if _, err := e.db.Exec(context.Background(), `INSERT INTO app_installs (install_id, user_id, push_token) VALUES ('sup-1', $1, 'tok')`,
		ctv.User.ID); err != nil {
		t.Fatal(err)
	}

	// chủ đề sai vai trò, hồ sơ người khác: chặn
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/support/threads", ctv.AccessToken,
		map[string]any{"topic": model.TopicLogo, "text": "hỏi"}), http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/support/threads", other.AccessToken,
		map[string]any{"topic": model.TopicHouse, "house_id": house, "text": "hỏi"}), http.StatusNotFound)

	r := e.do(t, http.MethodPost, "/api/v1/support/threads", ctv.AccessToken, map[string]any{"topic": model.TopicMoney, "text": "Tháng 12 chưa nhận tiền"})
	expectStatus(t, r, http.StatusCreated)
	var money service.SupportThreadView
	decodeData(t, r, &money)
	r = e.do(t, http.MethodPost, "/api/v1/support/threads", ctv.AccessToken,
		map[string]any{"topic": model.TopicHouse, "house_id": house, "text": "Hồ sơ của tôi sao chưa duyệt vậy?"})
	expectStatus(t, r, http.StatusCreated)
	var hs service.SupportThreadView
	decodeData(t, r, &hs)
	if hs.Thread.House == nil || hs.Thread.House.Code != fmt.Sprintf("HS-%05d", house) || !hs.Hours.OpenNow {
		t.Fatalf("thẻ hồ sơ / giờ làm việc: %+v", hs)
	}
	e.sup.Wait()

	// AI đã trả lời, dữ liệu gửi AI có hồ sơ của đúng CTV
	v := supView(t, e, ctv.AccessToken, hs.Thread.ID)
	if n := len(v.Messages); n != 2 || v.Messages[1].Sender != model.SenderAI {
		t.Fatalf("AI chưa trả lời: %+v", v.Messages)
	}
	if !strings.Contains(strings.Join(chat.system, "\n"), fmt.Sprintf("HS-%05d", house)) {
		t.Fatal("AI không có hồ sơ của người hỏi")
	}

	// kế toán chỉ thấy chủ đề tiền; admin thấy cả hai; CTV khác không thấy
	if l := supList(t, e, kt.AccessToken); len(l) != 1 || l[0].ID != money.Thread.ID || l[0].Unread != 1 {
		t.Fatalf("kế toán: %+v", l)
	}
	if l := supList(t, e, admin.AccessToken); len(l) != 2 {
		t.Fatalf("admin: %+v", l)
	}
	expectStatus(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/support/threads/%d", hs.Thread.ID), kt.AccessToken, nil), http.StatusNotFound)
	expectStatus(t, e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/support/threads/%d", money.Thread.ID), other.AccessToken, nil), http.StatusNotFound)
	if l := supList(t, e, other.AccessToken); len(l) != 0 {
		t.Fatalf("CTV khác thấy câu hỏi: %+v", l)
	}

	// kế toán trả lời kèm ảnh: báo lên máy, chấm đỏ; AI thôi trả lời
	path := fmt.Sprintf("/api/v1/support/threads/%d/messages", money.Thread.ID)
	r = e.upload(t, path, kt.AccessToken, "photo", [][]byte{photo(t, 2512)}, map[string]string{"text": "Chị đã chuyển sáng nay."})
	expectStatus(t, r, http.StatusCreated)
	var sent model.SupportMessage
	decodeData(t, r, &sent)
	if len(push.kinds) != 1 || push.kinds[0] != fmt.Sprintf("support:%d", money.Thread.ID) || push.title[0] != "Kế toán đã trả lời" {
		t.Fatalf("thông báo: %+v %+v", push.kinds, push.title)
	}
	r = e.do(t, http.MethodGet, "/api/v1/support/unread", ctv.AccessToken, nil)
	var un service.SupportUnread
	decodeData(t, r, &un)
	if un.Count != 1 || un.Latest == nil || un.Latest.ID != money.Thread.ID {
		t.Fatalf("chưa đọc: %+v", un)
	}
	expectStatus(t, e.getRaw(t, fmt.Sprintf("/api/v1/support/messages/%d/photo", sent.ID), ctv.AccessToken), http.StatusOK)
	expectStatus(t, e.getRaw(t, fmt.Sprintf("/api/v1/support/messages/%d/photo", sent.ID), other.AccessToken), http.StatusNotFound)
	before := len(chat.system)
	expectStatus(t, e.do(t, http.MethodPost, path, ctv.AccessToken, map[string]any{"text": "Thấy rồi, cảm ơn chị."}), http.StatusCreated)
	e.sup.Wait()
	if len(chat.system) != before {
		t.Fatal("nhân viên đã vào chat mà AI vẫn trả lời")
	}

	// đóng, đánh giá, mở lại
	base := fmt.Sprintf("/api/v1/support/threads/%d", money.Thread.ID)
	expectStatus(t, e.do(t, http.MethodPost, base+"/close", ctv.AccessToken, nil), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodPost, base+"/close", kt.AccessToken, nil), http.StatusOK)
	expectStatus(t, e.do(t, http.MethodPost, base+"/rate", ctv.AccessToken, map[string]any{"rating": 4}), http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodPost, base+"/rate", ctv.AccessToken, map[string]any{"rating": 3, "note": "Nhanh"}), http.StatusOK)
	if v := supView(t, e, admin.AccessToken, money.Thread.ID); v.Thread.Status != model.SupportClosed || v.Thread.Rating == nil || *v.Thread.Rating != 3 {
		t.Fatalf("đánh giá: %+v", v.Thread)
	}
	expectStatus(t, e.do(t, http.MethodPost, base+"/reopen", ctv.AccessToken, nil), http.StatusOK)
	if v := supView(t, e, ctv.AccessToken, money.Thread.ID); v.Thread.Status != model.SupportOpen || v.Thread.Rating != nil {
		t.Fatalf("mở lại: %+v", v.Thread)
	}
}

// Ngoài giờ (chủ nhật): báo giờ làm việc 1 lần, không nhắc lại mỗi tin; admin đổi giờ ở Cấu hình.
func TestSupportChatOffHours(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	e.sup.SetClock(func() time.Time { return time.Date(2026, 12, 27, 20, 0, 0, 0, service.VN) }) // chủ nhật
	ctv, admin, kt := e.register(t, "CTV ngoài giờ"), e.staff(t, model.RoleAdmin), e.staff(t, model.RoleKetoan)
	nt := e.staff(t, model.RoleNhaThau)
	r := e.do(t, http.MethodPost, "/api/v1/support/threads", ctv.AccessToken, map[string]any{"topic": model.TopicAppError,
		"text": "Sao app không mở được máy ảnh?"})
	expectStatus(t, r, http.StatusCreated)
	var v service.SupportThreadView
	decodeData(t, r, &v)
	if v.Hours.OpenNow || v.Hours.NextOpen != "8:00 sáng mai" || v.Hours.Text != "8:00 - 17:30, thứ hai - thứ bảy" {
		t.Fatalf("giờ làm việc: %+v", v.Hours)
	}
	expectStatus(t, e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/support/threads/%d/messages", v.Thread.ID), ctv.AccessToken,
		map[string]any{"text": "Còn ai không?"}), http.StatusCreated)
	v = supView(t, e, ctv.AccessToken, v.Thread.ID)
	sys := 0
	for _, m := range v.Messages {
		if m.Sender == model.SenderSystem {
			sys++
		}
	}
	if sys != 1 || len(v.Messages) != 3 {
		t.Fatalf("báo ngoài giờ: %+v", v.Messages)
	}

	// nhà thầu hỏi chủ đề của nhà thầu, không chọn được chủ đề CTV "Một hồ sơ"
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/support/threads", nt.AccessToken, map[string]any{"topic": model.TopicHouse,
		"text": "hỏi"}), http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodPost, "/api/v1/support/threads", nt.AccessToken, map[string]any{"topic": model.TopicVerify,
		"text": "Bao giờ xác minh xong?"}), http.StatusCreated)

	hours := map[string]int{"open_min": 7 * 60, "close_min": 21 * 60, "days": 127}
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/settings/support-hours", kt.AccessToken, hours), http.StatusForbidden)
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/settings/support-hours", admin.AccessToken,
		map[string]int{"open_min": 600, "close_min": 500, "days": 2}), http.StatusBadRequest)
	expectStatus(t, e.do(t, http.MethodPut, "/api/v1/settings/support-hours", admin.AccessToken, hours), http.StatusOK)
	r = e.do(t, http.MethodGet, "/api/v1/support/hours", ctv.AccessToken, nil)
	var h service.SupportHoursView
	decodeData(t, r, &h)
	if !h.OpenNow || h.Text != "7:00 - 21:00, mọi ngày" {
		t.Fatalf("giờ đã lưu: %+v", h)
	}
}
