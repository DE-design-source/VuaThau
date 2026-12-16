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

// ntExport: ghi danh sách nhà thầu xuống bảng Lark ngay (như lượt chạy hằng ngày).
func ntExport(ctx context.Context, pool *pgxpool.Pool) {
	to := lark.New(env("LARK_API", "https://open.larksuite.com"), os.Getenv("LARK_APP_ID"), os.Getenv("LARK_APP_SECRET"), "",
		env("LARK_NT_EXPORT_BASE", "RnwEb8JVxa1pbDs8JT0lz8JAgce"), env("LARK_NT_EXPORT_TABLE", "tbl18zGiAqPy0iyg"))
	if to == nil {
		fail(errors.New("chưa có LARK_APP_ID / LARK_APP_SECRET"))
	}
	svc := service.NewContractorService(repository.NewContractorRepository(pool), repository.NewHouseRepository(pool), nil)
	a, u, err := svc.ExportLark(ctx, to)
	if err != nil {
		fail(fmt.Errorf("%w (đã thêm %d, sửa %d)", err, a, u))
	}
	fmt.Printf("đã ghi xuống Lark: thêm %d, sửa %d\n", a, u)
}
