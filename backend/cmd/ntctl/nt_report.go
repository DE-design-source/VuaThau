package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"vuathau/backend/internal/integration/lark"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/service"
)

// ntReport: gửi thử báo cáo nhà thầu mới (từ lần báo trước tới bây giờ) vào nhóm Lark, thẻ có chữ "Gửi thử".
func ntReport(ctx context.Context, pool *pgxpool.Pool) {
	bot := lark.NewWebhook(os.Getenv("LARK_NT_REPORT_WEBHOOK"))
	if bot == nil {
		fail(errors.New("chưa có LARK_NT_REPORT_WEBHOOK"))
	}
	svc := service.NewContractorService(repository.NewContractorRepository(pool), repository.NewHouseRepository(pool), nil)
	st, err := svc.SendNTReportNow(ctx, bot, env("PUBLIC_URL", "https://map.vuathau.com.vn"))
	if err != nil {
		fail(err)
	}
	fmt.Printf("đã gửi: %d nhà thầu mới / %d (ảnh CTV %d, form %d, app %d)\n", st.Fresh, st.Total, st.Photo, st.Form, st.App)
}
