package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"vuathau/backend/internal/config"
	"vuathau/backend/internal/database"
	"vuathau/backend/internal/handler"
	"vuathau/backend/internal/integration/ai"
	"vuathau/backend/internal/integration/dezon"
	"vuathau/backend/internal/integration/dezontech"
	"vuathau/backend/internal/integration/fcm"
	"vuathau/backend/internal/integration/gdrive"
	"vuathau/backend/internal/integration/geo"
	"vuathau/backend/internal/integration/google"
	"vuathau/backend/internal/integration/inbox"
	"vuathau/backend/internal/integration/lark"
	"vuathau/backend/internal/integration/ocr"
	"vuathau/backend/internal/integration/vietmap"
	"vuathau/backend/internal/pkg/safe"
	"vuathau/backend/internal/repository"
	"vuathau/backend/internal/router"
	"vuathau/backend/internal/service"
	"vuathau/backend/internal/storage"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// Mọi thời gian trả về theo giờ Việt Nam (RFC 3339 +07:00)
	time.Local = service.VN

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Infrastructure
	db, err := database.NewPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	// Redis chỉ dùng cho /health. REDIS_ADDR=none: không dùng, /health chỉ kiểm Postgres.
	// Có cấu hình mà không kết nối được: vẫn chạy, /health báo redis "down".
	checks := map[string]router.HealthCheck{"postgres": db.Ping}
	if cfg.RedisAddr != "none" {
		if rdb, err := database.NewRedis(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB); err != nil {
			log.Printf("Redis: %v (bỏ qua, API vẫn chạy)", err)
			checks["redis"] = func(context.Context) error { return errors.New("redis not connected") }
		} else {
			defer rdb.Close()
			checks["redis"] = func(ctx context.Context) error { return rdb.Ping(ctx).Err() }
		}
	}

	files, err := storage.New(cfg.DataDir)
	if err != nil {
		return err
	}

	// Repository -> Service -> Handler
	authRepo := repository.NewAuthRepository(db)
	userRepo := repository.NewUserRepository(db)
	houseRepo := repository.NewHouseRepository(db)
	photoRepo := repository.NewPhotoRepository(db)
	logRepo := repository.NewLogRepository(db)
	payRepo := repository.NewPaymentRepository(db)
	settingsRepo := repository.NewSettingsRepository(db)

	gVerifier := google.NewVerifier(cfg.GoogleClientIDs)
	var drive *gdrive.Client
	if cfg.DriveEnabled() {
		drive = gdrive.New(cfg.GDriveClientID, cfg.GDriveClientSecret, cfg.GDriveRefreshToken, cfg.GDriveFolder)
	}

	authSvc := service.NewAuthService(authRepo, gVerifier, cfg.JWTSecret, cfg.JWTExpiry)
	userSvc := service.NewUserService(userRepo, authRepo, houseRepo, photoRepo, payRepo, logRepo, settingsRepo)
	if lc := lark.New(cfg.LarkAPI, cfg.LarkAppID, cfg.LarkAppSecret, cfg.LarkCTVWiki, cfg.LarkCTVBase, cfg.LarkCTVTable); lc != nil {
		userSvc.SetLarkSource(lc)
	}
	// Hồ sơ Messenger từ UniInbox: qua API riêng (INBOX_API_URL), chưa cấu hình thì cách cũ đọc DB + kho ảnh S3
	var inboxSrc inbox.Source
	if cfg.InboxAPIURL != "" {
		if inboxSrc, err = inbox.NewAPI(inbox.APIConfig{BaseURL: cfg.InboxAPIURL, Key: cfg.InboxAPIKey}); err != nil {
			log.Printf("UniInbox API: %v (tắt đồng bộ Messenger)", err)
			inboxSrc = nil
		} else {
			log.Printf("Hồ sơ Messenger: đọc qua API UniInbox %s, nhận báo: %v", cfg.InboxAPIURL, cfg.InboxNotifySecret != "")
		}
	} else if cfg.InboxDatabaseURL != "" {
		if inboxSrc, err = inbox.New(ctx, inbox.Config{DatabaseURL: cfg.InboxDatabaseURL, S3Endpoint: cfg.InboxS3Endpoint,
			S3Bucket: cfg.InboxS3Bucket, S3Access: cfg.InboxS3Access, S3Secret: cfg.InboxS3Secret, S3Region: cfg.InboxS3Region}); err != nil {
			log.Printf("dezon-inbox: %v (tắt đồng bộ Messenger)", err)
			inboxSrc = nil
		} else {
			defer inboxSrc.Close()
		}
	}
	geocoder := geo.New(cfg.GoogleMapsKey)
	// Khách hàng: pipeline Kinh doanh của Dezon Pro (khoá chỉ đọc). Không có khoá: tắt.
	var leads service.LeadSource
	if cfg.DezonDBURL != "" { // CSDL Dezon Pro, tài khoản chỉ đọc
		if d, err := dezontech.NewDB(context.Background(), cfg.DezonDBURL); err != nil {
			log.Printf("khách hàng: không mở được CSDL Dezon Pro: %v", err)
		} else {
			defer d.Close()
			leads = d
		}
	} else if c := dezontech.New(cfg.DezonTechURL, cfg.DezonTechKey); c != nil {
		leads = c
	}
	// Nhà thầu đăng ký qua form Lark + trích từ ảnh CTV (trang Nhà thầu)
	var ntSrc service.LarkCTVSource
	if lc := lark.New(cfg.LarkAPI, cfg.LarkAppID, cfg.LarkAppSecret, "", cfg.LarkNTBase, cfg.LarkNTTable); lc != nil {
		ntSrc = lc
	}
	// tài khoản nhà thầu trên app; nhà thầu đã xác minh trên form Lark tự có tài khoản (mỗi lượt đồng bộ)
	ntApp := service.NewNTService(repository.NewNTRepository(db), authRepo, files, logRepo, cfg.JWTSecret).WithGeo(geocoder)
	ntSvc := service.NewContractorService(repository.NewContractorRepository(db), houseRepo, ntSrc).WithAccounts(ntApp.EnsureFromLark, ntApp.RevokeFromLark).WithUsers(authRepo).WithApps(ntApp.Contractors, ntApp.Account)
	ntApp.WithAppraised(ntSvc.AppraisedKeys) // nhãn Đã thẩm định ở hồ sơ năng lực, báo cáo, Khám phá
	dezonRepo := repository.NewDezonRepository(db)
	// Khoá API hết tiền / hết hạn mức (Gemini, Claude, Vietmap): nhắc nạp tiền vào nhóm Lark báo sự cố máy chủ (19/12/2026)
	keyAlert := (*service.KeyAlert)(nil)
	if wh := lark.NewWebhook(cfg.LarkNetHook); wh != nil {
		keyAlert = service.NewKeyAlert(wh)
		keyAlert.Keep(filepath.Join(cfg.DataDir, "key_alert.json"))
		keyAlert.Backup["Gemini"] = "Claude (" + cfg.AIModel + ")"
	}
	photoAI, photoAIModel := ai.New(cfg.AIEnabled, cfg.AIModel, cfg.AIWorkspace), cfg.AIModel
	var noteAI ai.Transcriber // chép lời ghi chú thẩm định đọc bằng giọng (chỉ Gemini nghe được ghi âm)
	if cfg.GeminiKey != "" {
		noteAI, _ = ai.NewGemini(cfg.GeminiKey, cfg.GeminiModel, "").(ai.Transcriber)
		// so công trình trùng (chặn chụp trùng) vẫn dùng Claude nếu có khoá
		cmp, _ := photoAI.(ai.Comparer)
		// Gemini lỗi (hết tiền, quá tải) thì đọc bằng Claude, hồ sơ không kẹt "AI lỗi" (19/12/2026)
		photoAI, photoAIModel = ai.WithComparer(ai.WithFallback(ai.NewGemini(cfg.GeminiKey, cfg.GeminiModel, ""), photoAI, keyAlert), cmp), cfg.GeminiModel
	}
	houseSvc := service.NewHouseService(service.HouseDeps{
		Houses: houseRepo, Photos: photoRepo, Logs: logRepo, Users: userRepo, Payments: payRepo, Settings: settingsRepo,
		Files: files, AI: photoAI, Geo: geocoder, OCR: ocr.New(),
		Drive: drive, Public: cfg.PublicURL, MediaKey: cfg.JWTSecret,
		Inbox: inboxSrc, Auth: authRepo, Sync: repository.NewSyncRepository(db), Customers: repository.NewCustomerRepository(db), Leads: leads, Dezon: dezonRepo,
		ContractorAliases: ntSvc.Aliases,
	})
	dlSvc := service.NewAppDownloadService(repository.NewAppDownloadRepository(db), lark.NewWebhook(cfg.LarkDownloadHook))
	log.Printf("Báo lượt tải app vào Lark: %v", cfg.LarkDownloadHook != "")
	// Máy cài app có thật sự dùng không: app báo mở / rời app; mỗi ngày ping Firebase, báo cáo vào nhóm Lark
	var pusher service.AppPusher
	var notifier service.Notifier // thông báo app (nhắc CTV bổ sung tài khoản nhận tiền)
	if cfg.FCMCredentials != "" {
		if c, err := fcm.Load(cfg.FCMCredentials); err != nil {
			log.Printf("Firebase: %v (tắt ping máy)", err)
		} else {
			pusher, notifier = c, c
		}
	}
	// Chat hỗ trợ: AI (Gemini) trả lời trước tới khi nhân viên vào chat (25/12/2026)
	var supportAI ai.Chatter
	if cfg.GeminiKey != "" {
		supportAI, _ = ai.NewGemini(cfg.GeminiKey, cfg.GeminiModel, "").(ai.Chatter)
	}
	supportSvc := service.NewSupportService(repository.NewSupportRepository(db), settingsRepo, files, notifier, supportAI)
	chiTraSvc := service.NewChiTraService(repository.NewChiTraRepository(db), userRepo, houseRepo, logRepo, notifier)
	houseSvc.SetBankReminder(chiTraSvc.AutoRemindBank)
	usageSvc := service.NewAppUsageService(repository.NewAppUsageRepository(db), repository.NewSyncRepository(db),
		lark.NewWebhook(cfg.LarkUsageHook), pusher, service.AppUsageOptions{GoneDays: cfg.AppGoneDays, ReportHour: cfg.AppReportHour})
	usageSvc.Start(ctx)
	log.Printf("Báo cáo dùng app: Lark %v, Firebase %v, bỏ app sau %d ngày, gửi lúc %dh", cfg.LarkUsageHook != "", pusher != nil,
		cfg.AppGoneDays, cfg.AppReportHour)
	if cfg.LarkUsageHook != "" && cfg.LarkUsageHook == cfg.LarkDownloadHook {
		log.Printf("Báo cáo dùng app: dùng chung webhook Lark với lượt tải app (bot bật từ khoá thì dùng chữ \"app\")")
	}
	paySvc := service.NewPaymentService(payRepo, houseRepo, photoRepo, userRepo, logRepo, settingsRepo, files)
	ntApp.WithSites(houseSvc) // app nhà thầu thấy công trình CTV đã chụp có SĐT của mình

	log.Printf("AI đọc ảnh: %v (%s) · Google Drive: %v · đăng nhập Google: %v", photoAI.Enabled(), photoAIModel, drive != nil, gVerifier.Enabled())
	log.Printf("Hồ sơ Messenger (dezon-inbox): %v, mỗi %s", inboxSrc != nil, cfg.InboxSyncEvery)
	if err := houseSvc.ResumeAI(context.Background()); err != nil { // hồ sơ AI đang đọc dở lúc máy chủ tắt
		log.Printf("AI đọc tiếp hồ sơ dở: %v", err)
	}
	go houseSvc.RunDriveSync() // đẩy các hồ sơ còn chờ từ lần chạy trước
	maskCtx, stopMask := context.WithCancel(context.Background())
	defer stopMask()
	go houseSvc.RunPhoneMaskScan(maskCtx) // che SĐT trên ảnh (ảnh cũ + ảnh mới)
	if cfg.CoverAI {
		log.Printf("Chấm ảnh đại diện bằng %s", cfg.CoverModel)
		go houseSvc.RunCoverScan(maskCtx, ai.NewCoverRater(cfg.AIEnabled, cfg.CoverModel, cfg.AIWorkspace)) // AI chấm ảnh đại diện (ảnh cũ + ảnh Messenger)
	}
	go houseSvc.RunMapPos(maskCtx) // vị trí bản đồ cho hồ sơ chưa có toạ độ
	// phường / xã mới (ô lọc bản đồ): khớp địa chỉ, không được thì tra toạ độ Vietmap (có khoá)
	var wardGeo service.WardGeo
	if vm := vietmap.New(cfg.VietmapKey); vm != nil {
		wardGeo = vm
	}
	log.Printf("Điền phường / xã: tra toạ độ Vietmap: %v", wardGeo != nil)
	// Không báo Lark khi Vietmap hết hạn mức (người dùng tắt 25/12/2026): tra phường / xã chỉ ghi log.
	go houseSvc.RunWardFill(maskCtx, wardGeo, nil)
	// Danh sách nhà thầu xuống Lark Base mỗi ngày; báo cáo nhà thầu mới vào nhóm Lark thứ 2, thứ 5 (góp ý 16/12/2026)
	if lc := lark.New(cfg.LarkAPI, cfg.LarkAppID, cfg.LarkAppSecret, "", cfg.LarkNTExportBase, cfg.LarkNTExportTable); lc != nil {
		go ntSvc.RunLarkExport(maskCtx, lc)
	}
	// Máy chủ mất mạng ra ngoài quá 5 phút (bản đồ app xám): báo nhóm Lark, có mạng lại báo tiếp (19/12/2026)
	if wh := lark.NewWebhook(cfg.LarkNetHook); wh != nil {
		go service.NewNetWatch(wh).Run(maskCtx)
	}
	log.Printf("Canh mạng ra ngoài, báo Lark: %v", cfg.LarkNetHook != "")
	if wh := lark.NewWebhook(cfg.LarkNTReportHook); wh != nil {
		go ntSvc.RunNTReport(maskCtx, wh, cfg.PublicURL)
	}
	houseSvc.StartInboxSync(cfg.InboxSyncEvery)
	houseSvc.StartCustomerSync(15 * time.Minute)
	userSvc.StartLarkCTVSync(15 * time.Minute)
	ntSvc.StartLarkSync(15 * time.Minute)
	// Công trình nhà thầu mới đăng trên dezon.vn -> lớp ghim Dezon trên bản đồ (tra toạ độ: Google nếu có key)
	log.Printf("Công trình Dezon: tra toạ độ bằng %s, mỗi 6h", map[bool]string{true: "Google", false: "OpenStreetMap"}[geocoder.Google()])
	service.NewDezonSync(dezonRepo, geocoder, dezon.ProjectsURL).Start(6 * time.Hour)
	safe.Go("gán tỉnh", func() { // gán tỉnh mới (34 tỉnh) cho hồ sơ cũ
		if n, err := houseSvc.BackfillProvinces(context.Background()); err != nil {
			log.Printf("gán tỉnh: %v", err)
		} else if n > 0 {
			log.Printf("đã gán tỉnh cho %d hồ sơ", n)
		}
		// chuẩn hoá dữ liệu cũ (audit 12/2026, chạy lại không đổi gì thêm): khu vực CTV về mã tỉnh, địa chỉ lặp tên tỉnh
		if n, err := userSvc.NormalizeRegions(context.Background()); err != nil {
			log.Printf("chuẩn hoá khu vực CTV: %v", err)
		} else if n > 0 {
			log.Printf("đã chuẩn hoá khu vực của %d CTV", n)
		}
		if n, err := houseSvc.NormalizeContractorNames(context.Background()); err != nil {
			log.Printf("chuẩn hoá tên nhà thầu: %v", err)
		} else if n > 0 {
			log.Printf("đã chuẩn hoá cách viết %d tên nhà thầu", n)
		}
		if n, err := houseSvc.FixRepeatedProvince(context.Background()); err != nil {
			log.Printf("dọn địa chỉ lặp tên tỉnh: %v", err)
		} else if n > 0 {
			log.Printf("đã bỏ tên tỉnh lặp trong địa chỉ %d hồ sơ", n)
		}
	})

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: router.New(router.Deps{
			Config:         cfg,
			AuthHandler:    handler.NewAuthHandler(authSvc).WithNTPending(ntSvc.Pending),
			UserHandler:    handler.NewUserHandler(userSvc, authSvc),
			HouseHandler:   handler.NewHouseHandler(houseSvc),
			PaymentHandler: handler.NewPaymentHandler(paySvc, gVerifier.ClientID()).WithNTForm(cfg.LarkNTForm).WithAIWait(houseSvc.AIWait),
			NT:             handler.NewNTHandler(ntApp),
			Feedback:       handler.NewFeedbackHandler(service.NewFeedbackService(repository.NewFeedbackRepository(db))),
			Appraisal:      handler.NewAppraisalHandler(service.NewAppraisalService(repository.NewAppraisalRepository(db)).WithTranscriber(noteAI)),
			SavedFilters:   handler.NewSavedFilterHandler(service.NewSavedFilterService(repository.NewSavedFilterRepository(db))),
			InboxNotify:    handler.NewInboxNotifyHandler(cfg.InboxNotifySecret, houseSvc.NotifyInbox),
			Dezon:          handler.NewDezonHandler(dezon.ListURL, dezonRepo),
			Contractors:    handler.NewContractorHandler(ntSvc, cfg.LarkNTForm).WithLogin(authSvc.PhoneLogin),
			UserLookup:     userRepo.GetByID,
			HealthChecks:   checks,
			AppDownloads:   dlSvc,
			AppUsage:       handler.NewAppUsageHandler(usageSvc, cfg.JWTSecret, userRepo.GetByID),
			ChiTra:         handler.NewChiTraHandler(chiTraSvc, houseSvc),
			Support:        handler.NewSupportHandler(supportSvc),
		}),
		ReadHeaderTimeout: 10 * time.Second,
		// Tải tới 20 ảnh x 20MB qua 4G, và AI kiểm ảnh: cần thời gian dài
		ReadTimeout:  10 * time.Minute,
		WriteTimeout: 10 * time.Minute,
		IdleTimeout:  60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("API listening on :%s (env=%s)", cfg.Port, cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	log.Println("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err = srv.Shutdown(shutdownCtx)
	houseSvc.Wait() // chờ AI / Drive đang chạy dở
	supportSvc.Wait()
	dlSvc.Wait()    // chờ lời báo Lark đang gửi dở
	usageSvc.Wait() // việc báo cáo dùng app dừng theo ctx
	return err
}
