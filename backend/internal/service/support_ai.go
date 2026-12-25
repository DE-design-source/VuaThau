package service

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"vuathau/backend/internal/integration/ai"
	"vuathau/backend/internal/model"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// offHoursGap: ngoài giờ chỉ nhắc 1 lần trong khoảng này (không nhắc lại sau mỗi tin).
const offHoursGap = 6 * time.Hour

// afterUser: sau tin của người hỏi: ngoài giờ thì báo giờ làm việc (luồng 6); nhân viên chưa vào chat thì AI trả lời trước.
func (s *SupportService) afterUser(ctx context.Context, id int64) {
	msgs, err := s.repo.Messages(ctx, id)
	if err != nil {
		log.Printf("chat hỗ trợ: đọc câu hỏi %d: %v", id, err)
		return
	}
	staffJoined := false
	for _, m := range msgs {
		if m.Sender == model.SenderStaff {
			staffJoined = true
		}
	}
	if h, err := s.repo.Hours(ctx); err == nil {
		if v := hoursView(h, s.now()); !v.OpenNow && !recentSystem(msgs) {
			text := "Ngoài giờ, trả lời từ " + v.NextOpen + ". Nhân viên làm việc " + v.Text +
				". Bạn cứ nhắn, đến giờ làm việc có người trả lời và app sẽ báo."
			if _, err := s.repo.Add(ctx, id, model.SenderSystem, nil, text, ""); err != nil {
				log.Printf("chat hỗ trợ: báo ngoài giờ câu hỏi %d: %v", id, err)
			}
		}
	}
	if staffJoined || s.ai == nil {
		return
	}
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		s.aiReply(context.WithoutCancel(ctx), id)
	}()
}

// recentSystem: đã báo ngoài giờ gần tin mới nhất (giờ của CSDL, cùng đồng hồ với tin).
func recentSystem(msgs []model.SupportMessage) bool {
	if len(msgs) == 0 {
		return false
	}
	last := msgs[len(msgs)-1].CreatedAt
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Sender == model.SenderSystem && last.Sub(msgs[i].CreatedAt) < offHoursGap {
			return true
		}
	}
	return false
}

func (s *SupportService) aiReply(ctx context.Context, id int64) {
	t, err := s.repo.Thread(ctx, id, false)
	if err != nil {
		log.Printf("chat hỗ trợ AI: câu hỏi %d: %v", id, err)
		return
	}
	msgs, err := s.repo.Messages(ctx, id)
	if err != nil {
		log.Printf("chat hỗ trợ AI: tin câu hỏi %d: %v", id, err)
		return
	}
	turns := make([]ai.ChatTurn, 0, len(msgs))
	for _, m := range msgs {
		switch m.Sender {
		case model.SenderStaff:
			return // nhân viên đã vào chat trong lúc chờ: AI thôi trả lời
		case model.SenderUser:
			text := m.Body
			if m.Photo {
				text = strings.TrimSpace(text + " [kèm 1 ảnh]")
			}
			turns = append(turns, ai.ChatTurn{Role: "user", Text: text})
		case model.SenderAI:
			turns = append(turns, ai.ChatTurn{Role: "model", Text: m.Body})
		}
	}
	answer, err := s.ai.Chat(ctx, s.aiContext(ctx, t), turns)
	if err != nil || strings.TrimSpace(answer) == "" {
		log.Printf("chat hỗ trợ AI: câu hỏi %d: %v", id, err)
		return
	}
	if last, err := s.repo.Messages(ctx, id); err == nil {
		for _, m := range last {
			if m.Sender == model.SenderStaff {
				return
			}
		}
	}
	if _, err := s.repo.Add(ctx, id, model.SenderAI, nil, answer, ""); err != nil {
		log.Printf("chat hỗ trợ AI: lưu trả lời câu hỏi %d: %v", id, err)
	}
}

var supportTopicVN = map[string]string{
	model.TopicMoney: "tiền, chuyển khoản", model.TopicHouse: "một hồ sơ", model.TopicHowTo: "cách dùng app",
	model.TopicAppError: "app bị lỗi", model.TopicOther: "chuyện khác", model.TopicVerify: "xác minh tài khoản",
	model.TopicLogo: "logo trên ảnh", model.TopicExplore: "Khám phá", model.TopicSite: "công trình Vua Thầu ghi nhận",
	model.TopicReport: "báo cáo cho khách",
}

const supportAIRules = `Bạn là trợ lý của Vua Thầu Map, trả lời trước trong chat hỗ trợ của app, nhân viên Vua Thầu vào sau.
- Trả lời tiếng Việt có dấu, ngắn gọn (tối đa 4 câu), xưng "mình", gọi người hỏi là "bạn", không dùng markdown.
- Chỉ dựa vào dữ liệu bên dưới. Không bịa ngày chuyển tiền, số tiền, luật duyệt hay chức năng app không có trong dữ liệu.
- Không trả lời được, hoặc người hỏi cần làm thay (sửa tiền, đổi tài khoản, duyệt lại hồ sơ), thì nói đã chuyển câu hỏi cho %s, có trả lời app sẽ báo.
- Không nói về người khác, không hỏi mật khẩu hay mã OTP.`

// aiContext: lời dặn + dữ liệu của người hỏi (hồ sơ, tiền) để AI trả lời đúng người.
func (s *SupportService) aiContext(ctx context.Context, t *model.SupportThread) string {
	who := "admin"
	if t.Topic == model.TopicMoney {
		who = "kế toán"
	}
	var b strings.Builder
	fmt.Fprintf(&b, supportAIRules, who)
	fmt.Fprintf(&b, "\n\nNgười hỏi: %s (%s). Chủ đề: %s.\n", t.UserName, roleVN(t.UserRole), supportTopicVN[t.Topic])
	if t.UserRole == model.RoleNhaThau {
		if company, ok, err := s.repo.Verified(ctx, t.UserID); err == nil {
			state := "đang chờ Vua Thầu xác minh"
			if ok {
				state = "đã xác minh"
			}
			fmt.Fprintf(&b, "Công ty: %s, tài khoản %s.\n", company, state)
		}
		return b.String()
	}
	if st, err := s.settings.Get(ctx); err == nil {
		fmt.Fprintf(&b, "Luật tiền: hồ sơ đủ %d ảnh đạt được %s, từ %d ảnh trở lên %s; có từ %d hồ sơ đã duyệt thì kế toán mới chuyển khoản.\n",
			st.MinPhotos, vnd(st.PriceMin), st.MinPhotos+1, vnd(st.PriceMore), st.PayMin)
	}
	if m, err := s.repo.Money(ctx, t.UserID); err == nil {
		fmt.Fprintf(&b, "Tiền: đã nhận %s; đã duyệt chờ chuyển %s (%d hồ sơ); %d hồ sơ chờ duyệt; %d hồ sơ bị trả lại.",
			vnd(m.PaidAmount), vnd(m.ApprovedAmount), m.Approved, m.Waiting, m.Returned)
		if m.LastPaidAt != nil {
			fmt.Fprintf(&b, " Lần chuyển gần nhất %s.", m.LastPaidAt.In(VN).Format("02/01/2006"))
		}
		if !m.Bank {
			b.WriteString(" Chưa có tài khoản nhận tiền (bổ sung ở mục Tài khoản).")
		}
		b.WriteString("\n")
	}
	if houses, err := s.repo.Houses(ctx, t.UserID, 15); err == nil && len(houses) > 0 {
		b.WriteString("Hồ sơ gần đây:\n")
		for _, h := range houses {
			writeHouse(&b, h, "")
		}
	}
	if t.House != nil {
		if h, _, note, err := s.repo.House(ctx, t.House.ID); err == nil {
			b.WriteString("Câu hỏi về hồ sơ:\n")
			writeHouse(&b, *h, note)
		}
	}
	return b.String()
}

func writeHouse(b *strings.Builder, h model.SupportHouse, note string) {
	fmt.Fprintf(b, "- %s: %s, %d ảnh, %s", h.Code, model.Statuses[h.Status].CTVLabel, h.Photos, h.Address)
	if note != "" {
		fmt.Fprintf(b, ". Phản hồi của admin: %s", note)
	}
	b.WriteString("\n")
}

func roleVN(role string) string {
	if role == model.RoleNhaThau {
		return "nhà thầu"
	}
	return "cộng tác viên"
}

func vnd(n int64) string {
	s := strconv.FormatInt(n, 10)
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, s[i])
	}
	return string(out) + "đ"
}
