package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hosim-go/internal/accounting/account"
	"hosim-go/internal/accounting/fiscalperiod"
	"hosim-go/internal/accounting/journal"
	"hosim-go/internal/accounting/ledger"
	"hosim-go/internal/accounting/report"
	"hosim-go/internal/audit"
	"hosim-go/internal/auth"
	"hosim-go/internal/catalog/item"
	"hosim-go/internal/config"
	"hosim-go/internal/database"
	"hosim-go/internal/finance/customer"
	"hosim-go/internal/finance/priceplan"
	"hosim-go/internal/finance/priceschema"
	"hosim-go/internal/finance/tariffclass"
	"hosim-go/internal/finance/tariffcomponent"
	"hosim-go/internal/finance/treasury"
	treasuryadapter "hosim-go/internal/finance/treasury/adapter"
	treasurypersistence "hosim-go/internal/finance/treasury/persistence"
	treasuryhttp "hosim-go/internal/finance/treasury/transport/http"
	"hosim-go/internal/inventory"
	inventoryadapter "hosim-go/internal/inventory/adapter"
	"hosim-go/internal/middleware"
	"hosim-go/internal/organization/department"
	"hosim-go/internal/organization/referal"
	"hosim-go/internal/organization/room"
	"hosim-go/internal/organization/serviceunit"
	"hosim-go/internal/organization/site"
	"hosim-go/internal/organization/storage"
	"hosim-go/internal/patient"
	"hosim-go/internal/practitioner"
	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/invoice"
	"hosim-go/internal/procurement/purchaseorder"
	"hosim-go/internal/procurement/receipt"
	procreport "hosim-go/internal/procurement/report"
	"hosim-go/internal/procurement/requisition"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/internal/sitecontext"
	"hosim-go/migrations"
	"hosim-go/pkg/response"
	"hosim-go/web"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/pressly/goose/v3"
	"gorm.io/gorm"
)

func main() {
	// 1. Inisialisasi Konfigurasi
	cfg := config.LoadConfig()

	// Peringatan keamanan jika berjalan di production dengan default secret
	if cfg.IsProduction() && cfg.JWTSecret == "hosim-secret-key-change-this-in-production-12345678" {
		log.Println("[WARN] PERINGATAN KEAMANAN: Aplikasi berjalan pada mode production tetapi JWT_SECRET masih menggunakan nilai default!")
	}

	// 2. Set mode Gin (Release untuk production, Debug untuk development)
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	// 3. Inisialisasi Koneksi Database
	db, err := database.NewDatabase(cfg)
	if err != nil {
		log.Fatalf("[FATAL] Inisialisasi database gagal: %v\n", err)
	}

	// Opsional: Jalankan migrasi skema database jika AUTO_MIGRATE=true diset di environment
	if os.Getenv("AUTO_MIGRATE") == "true" {
		if sqlDB, err := db.DB(); err == nil {
			goose.SetBaseFS(migrations.FS)
			_ = goose.SetDialect("postgres")
			if err := goose.Up(sqlDB, "."); err != nil {
				log.Printf("[WARN] Auto-migrate via Goose gagal: %v\n", err)
			} else {
				log.Println("[DATABASE] Skema database berhasil dimigrasi via Goose.")
			}
		}
	}

	// Infrastruktur Transaksi, Audit Trail, & Zona Waktu Bisnis
	txManager := database.NewTransactionManager(db)
	auditWriter := audit.NewWriter(db)
	bizLoc := config.BusinessLocation(cfg.AppTimezone)

	// Master Site / Rumah Sakit (Multi-Site) & SiteContext Middleware
	siteRepo := site.NewRepository(db)
	baseSiteResolver := &siteContextResolverAdapter{db: db, siteRepo: siteRepo}
	cachedSiteResolver := middleware.NewCachedSiteContextResolver(baseSiteResolver, 30*time.Second)
	siteMiddleware := middleware.SiteContextMiddleware(cachedSiteResolver)
	siteService := site.NewService(
		siteRepo,
		site.WithTransactionManager(txManager),
		site.WithAuditWriter(auditWriter),
		site.WithProvisioner(&siteProvisionerAdapter{db: db}),
		site.WithDependencyChecker(&siteDependencyCheckerAdapter{db: db}),
		site.WithTransactionChecker(&siteTransactionCheckerAdapter{db: db}),
		site.WithCacheInvalidator(cachedSiteResolver),
		site.WithSetupCloner(site.NewGormSetupCloner(db)),
	)
	siteHandler := site.NewHandler(siteService)

	// Master Tenaga Medis (Practitioner)
	practitionerRepo := practitioner.NewRepository(db)
	practitionerService := practitioner.NewService(practitionerRepo, practitioner.WithAuditWriter(auditWriter))
	practitionerHandler := practitioner.NewHandler(practitionerService)

	// Modul Autentikasi
	authRepo := auth.NewRepository(db)
	authService := auth.NewServiceWithOptions(
		authRepo,
		cfg,
		practitionerService,
		auth.WithTransactionManager(txManager),
		auth.WithAuditWriter(auditWriter),
		auth.WithSiteReader(&authSiteReaderAdapter{siteRepo: siteRepo}),
		auth.WithCacheInvalidator(cachedSiteResolver),
	)
	authHandler := auth.NewHandler(authService, cfg.JWTSecret, siteMiddleware)

	// Master Departemen
	departmentRepo := department.NewRepository(db)
	departmentService := department.NewService(departmentRepo, department.WithAuditWriter(auditWriter))
	departmentHandler := department.NewHandler(departmentService)

	// Master Debitur / Customer
	customerRepo := customer.NewRepository(db)
	customerService := customer.NewService(customerRepo, customer.WithAuditWriter(auditWriter))
	customerHandler := customer.NewHandler(customerService)

	// Master Rujukan / Referal
	referalRepo := referal.NewRepository(db)
	referalService := referal.NewService(referalRepo, referal.WithAuditWriter(auditWriter))
	referalHandler := referal.NewHandler(referalService)

	// Master Unit Layanan / Service Unit
	serviceUnitRepo := serviceunit.NewRepository(db)
	serviceUnitService := serviceunit.NewService(serviceUnitRepo, serviceunit.WithAuditWriter(auditWriter))
	serviceUnitHandler := serviceunit.NewHandler(serviceUnitService)

	// Master Ruangan / Room
	roomRepo := room.NewRepository(db)
	roomService := room.NewService(roomRepo, room.WithAuditWriter(auditWriter))
	roomHandler := room.NewHandler(roomService)

	// Master Kelas Tarif / Tariff Class
	tariffClassRepo := tariffclass.NewRepository(db)
	tariffClassService := tariffclass.NewService(tariffClassRepo)
	tariffClassHandler := tariffclass.NewHandler(tariffClassService)

	// Master Komponen Tarif / Tariff Component
	tariffComponentRepo := tariffcomponent.NewRepository(db)
	tariffComponentService := tariffcomponent.NewService(tariffComponentRepo)
	tariffComponentHandler := tariffcomponent.NewHandler(tariffComponentService)

	// Master Buku Tarif & Lookup Engine (Price Plan & Pricing Engine)
	pricePlanRepo := priceplan.NewRepository(db)
	createPricePlanUC := priceplan.NewCreatePricePlanUseCase(pricePlanRepo)
	updatePricePlanUC := priceplan.NewUpdatePricePlanUseCase(pricePlanRepo)
	clonePricePlanUC := priceplan.NewClonePricePlanUseCase(pricePlanRepo)
	submitPricePlanUC := priceplan.NewSubmitPricePlanUseCase(pricePlanRepo)
	approvePricePlanUC := priceplan.NewApprovePricePlanUseCase(pricePlanRepo)
	activatePricePlanUC := priceplan.NewActivatePricePlanUseCase(pricePlanRepo)
	archivePricePlanUC := priceplan.NewArchivePricePlanUseCase(pricePlanRepo)
	getPricePlanUC := priceplan.NewGetPricePlanUseCase(pricePlanRepo)
	manageItemsUC := priceplan.NewManageItemsUseCase(pricePlanRepo)
	lookupTariffUC := priceplan.NewLookupTariffUseCase(pricePlanRepo)
	pricePlanHandler := priceplan.NewHandler(
		createPricePlanUC,
		updatePricePlanUC,
		clonePricePlanUC,
		submitPricePlanUC,
		approvePricePlanUC,
		activatePricePlanUC,
		archivePricePlanUC,
		getPricePlanUC,
		manageItemsUC,
		lookupTariffUC,
	)

	// Master Pasien
	patientRepo := patient.NewRepository(db)
	patientService := patient.NewService(
		patientRepo,
		patient.WithTransactionManager(txManager),
		patient.WithAuditWriter(auditWriter),
	)
	patientHandler := patient.NewHandler(patientService)

	// Master Katalog Item (Obat, BMHP, Aset, Tarif)
	itemRepo := item.NewRepository(db)
	createMedicationUC := item.NewCreateMedicationUseCase(itemRepo)
	createGeneralUC := item.NewCreateGeneralUseCase(itemRepo)
	createAssetUC := item.NewCreateAssetUseCase(itemRepo)
	createTariffUC := item.NewCreateTariffUseCase(itemRepo)
	updateItemUC := item.NewUpdateItemUseCase(itemRepo)
	manageUnitUC := item.NewManageUnitUseCase(itemRepo)
	getItemUC := item.NewGetItemUseCase(itemRepo)
	itemHandler := item.NewHandler(createMedicationUC, createGeneralUC, createAssetUC, createTariffUC, updateItemUC, manageUnitUC, getItemUC)

	// Master Kategori Item
	itemCategoryService := item.NewCategoryService(itemRepo)
	itemCategoryHandler := item.NewCategoryHandler(itemCategoryService)

	// Master Gudang & Depo (Storage)
	storageRepo := storage.NewRepository(db)
	storageService := storage.NewService(
		storageRepo,
		storage.WithTransactionManager(txManager),
		storage.WithAuditWriter(auditWriter),
		storage.WithStockDependencyChecker(&storageStockCheckerAdapter{db: db}),
	)
	storageHandler := storage.NewHandlerWithService(storageService)

	// Bagan Akun (Chart of Accounts)
	accountRepo := account.NewRepository(db)
	accountService := account.NewService(
		accountRepo,
		account.WithTransactionManager(txManager),
		account.WithAuditWriter(auditWriter),
	)
	accountHandler := account.NewHandler(accountService)

	// Master Lini Produk Item (memvalidasi kode COA terhadap Bagan Akun aktif & postable)
	itemProductLineService := item.NewProductLineService(
		itemRepo,
		item.WithCOAValidator(&productLineCOAValidatorAdapter{svc: accountService}),
	)
	itemProductLineHandler := item.NewProductLineHandler(itemProductLineService)

	// Jurnal Repository & Adapter Penutupan Periode / Akhir Tahun
	accountVerifier := journal.NewAccountServiceAdapter(accountService)
	journalRepo := journal.NewRepository(db)
	periodClosingGuard := journal.NewPeriodClosingGuardAdapter(db)
	yearClosingAdapter := journal.NewYearClosingAdapter(db, accountRepo, journalRepo, auditWriter)

	// Kalender Akuntansi & Periode Fiskal (Fiscal Period)
	fiscalPeriodRepo := fiscalperiod.NewRepository(db)
	fiscalPeriodService := fiscalperiod.NewService(
		fiscalPeriodRepo,
		fiscalperiod.WithTransactionManager(txManager),
		fiscalperiod.WithAuditWriter(auditWriter),
		fiscalperiod.WithClosingGuard(periodClosingGuard),
		fiscalperiod.WithYearClosingExecutor(yearClosingAdapter),
		fiscalperiod.WithLocation(bizLoc),
	)
	fiscalPeriodHandler := fiscalperiod.NewHandler(fiscalPeriodService)

	// Jurnal Transaksi & Buku Besar (Journal Entries)
	journalService := journal.NewService(
		journalRepo,
		accountVerifier,
		fiscalPeriodService,
		journal.WithTransactionManager(txManager),
		journal.WithAuditWriter(auditWriter),
		journal.WithMakerChecker(cfg.AccountingEnforceMakerChecker),
		journal.WithLocation(bizLoc),
	)
	journalHandler := journal.NewHandler(journalService)

	// Buku Besar & Neraca Saldo (General Ledger & Trial Balance)
	ledgerRepo := ledger.NewRepository(db)
	ledgerService := ledger.NewService(ledgerRepo)
	ledgerHandler := ledger.NewHandler(ledgerService)

	// Laporan Keuangan (Financial Reporting Engine)
	reportRepo := report.NewRepository(db)
	reportService := report.NewService(reportRepo)
	reportHandler := report.NewHandler(reportService)

	// Skema Harga & Aturan Penyesuaian Tarif (Price Schema & Rules)
	deptAdapter := priceschema.NewDepartmentServiceAdapter(departmentService)
	unitAdapter := priceschema.NewServiceUnitServiceAdapter(serviceUnitService)
	itemAdapter := priceschema.NewItemUseCaseAdapter(getItemUC)
	pricePlanAdapter := priceschema.NewPricePlanLookupAdapter(lookupTariffUC)
	planReaderAdapter := priceschema.NewPricePlanReaderAdapter(getPricePlanUC)

	priceSchemaRepo := priceschema.NewRepository(db)
	ruleMatcher := priceschema.NewRuleMatcher(priceSchemaRepo, unitAdapter)

	createPriceSchemaUC := priceschema.NewCreatePriceSchemaUseCase(priceSchemaRepo, txManager, auditWriter, deptAdapter, unitAdapter, itemAdapter, planReaderAdapter)
	updatePriceSchemaUC := priceschema.NewUpdatePriceSchemaUseCase(priceSchemaRepo, txManager, auditWriter, planReaderAdapter)
	deactivatePriceSchemaUC := priceschema.NewDeactivatePriceSchemaUseCase(priceSchemaRepo, txManager, auditWriter)
	getPriceSchemaUC := priceschema.NewGetPriceSchemaUseCase(priceSchemaRepo)
	listPriceSchemasUC := priceschema.NewListPriceSchemasUseCase(priceSchemaRepo)
	upsertPriceSchemaRuleUC := priceschema.NewUpsertPriceSchemaRuleUseCase(priceSchemaRepo, txManager, auditWriter, deptAdapter, unitAdapter, itemAdapter)
	deletePriceSchemaRuleUC := priceschema.NewDeletePriceSchemaRuleUseCase(priceSchemaRepo, txManager, auditWriter)
	listPriceSchemaRulesUC := priceschema.NewListPriceSchemaRulesUseCase(priceSchemaRepo)
	simulateTariffUC := priceschema.NewSimulateTariffUseCase(priceSchemaRepo, pricePlanAdapter, ruleMatcher)

	priceSchemaHandler := priceschema.NewHandler(
		createPriceSchemaUC,
		updatePriceSchemaUC,
		deactivatePriceSchemaUC,
		getPriceSchemaUC,
		listPriceSchemasUC,
		upsertPriceSchemaRuleUC,
		deletePriceSchemaRuleUC,
		listPriceSchemaRulesUC,
		simulateTariffUC,
	)

	// Logistik & Kartu Stok (Inventory)
	inventoryRepo := inventory.NewRepository(db)
	invCatalogAdapter := inventoryadapter.NewCatalogAdapter(getItemUC, itemProductLineService)
	invStorageAdapter := inventoryadapter.NewStorageGormAdapter(db)
	invAccountVerifier := inventoryadapter.NewAccountVerifierAdapter(accountService)
	invJournalAdapter := inventoryadapter.NewAccountingJournalAdapter(journalService)
	inventoryService := inventory.NewService(
		inventoryRepo,
		inventory.WithTransactionManager(txManager),
		inventory.WithAuditWriter(auditWriter),
		inventory.WithCatalogReader(invCatalogAdapter),
		inventory.WithStorageChecker(invStorageAdapter),
		inventory.WithAccountVerifier(invAccountVerifier),
		inventory.WithAccountingJournalPort(invJournalAdapter),
		inventory.WithMakerChecker(cfg.AccountingEnforceMakerChecker),
	)
	inventoryHandler := inventory.NewHandler(inventoryService)

	// Pengadaan Rumah Sakit (Procurement: Supplier, PR, PO, GRN & Return, Invoice)
	procInventoryAdapter := procurement.NewInventoryAdapter(inventoryService, inventoryService)
	procCatalogAdapter := procurement.NewCatalogItemAdapter(getItemUC, itemProductLineService)
	procStorageAdapter := procurement.NewStorageGormAdapter(db)
	procDepartmentAdapter := procurement.NewDepartmentAdapter(departmentService)
	procAccountVerifier := procurement.NewAccountVerifierAdapter(accountService)
	procJournalAdapter := procurement.NewAccountingJournalAdapter(journalService)

	poRepo := purchaseorder.NewRepository(db)

	supplierRepo := supplier.NewRepository(db)
	supplierService := supplier.NewService(
		supplierRepo,
		procAccountVerifier,
		supplier.WithTransactionManager(txManager),
		supplier.WithAuditWriter(auditWriter),
		supplier.WithActivePOChecker(poRepo),
		supplier.WithCatalogReader(procCatalogAdapter),
	)
	supplierHandler := supplier.NewHandler(supplierService)

	requisitionRepo := requisition.NewRepository(db)
	requisitionService := requisition.NewService(
		requisitionRepo,
		procCatalogAdapter,
		procStorageAdapter,
		procDepartmentAdapter,
		procInventoryAdapter,
		requisition.WithTransactionManager(txManager),
		requisition.WithAuditWriter(auditWriter),
		requisition.WithMakerChecker(cfg.AccountingEnforceMakerChecker),
		requisition.WithOpenOrderQtyReader(poRepo),
		requisition.WithSupplierPriceReader(supplierService),
	)
	requisitionHandler := requisition.NewHandler(requisitionService)

	poService := purchaseorder.NewService(
		poRepo,
		supplierService,
		requisitionService,
		procCatalogAdapter,
		procStorageAdapter,
		purchaseorder.WithTransactionManager(txManager),
		purchaseorder.WithAuditWriter(auditWriter),
		purchaseorder.WithMakerChecker(cfg.AccountingEnforceMakerChecker),
		purchaseorder.WithSupplierPriceReader(supplierService),
	)
	poHandler := purchaseorder.NewHandler(poService)

	receiptRepo := receipt.NewRepository(db)
	receiptService := receipt.NewService(
		receiptRepo,
		poService,
		supplierService,
		procCatalogAdapter,
		procStorageAdapter,
		procInventoryAdapter,
		procJournalAdapter,
		procAccountVerifier,
		receipt.WithTransactionManager(txManager),
		receipt.WithAuditWriter(auditWriter),
	)
	receiptHandler := receipt.NewHandler(receiptService)

	invoiceRepo := invoice.NewRepository(db)
	invoiceService := invoice.NewService(
		invoiceRepo,
		supplierService,
		receiptService,
		procCatalogAdapter,
		procJournalAdapter,
		procAccountVerifier,
		invoice.WithTransactionManager(txManager),
		invoice.WithAuditWriter(auditWriter),
	)
	invoiceHandler := invoice.NewHandler(invoiceService)

	procReportRepo := procreport.NewRepository(db)
	procReportService := procreport.NewService(procReportRepo)
	procReportHandler := procreport.NewHandler(procReportService)

	// Keuangan & Treasury (AP Payment & Supplier Disbursement)
	treasuryRepo := treasurypersistence.NewRepository(db)
	treasuryNumbering := treasurypersistence.NewNumberGenerator(db)
	treasurySupplierAdapter := treasuryadapter.NewSupplierAdapter(supplierService)
	treasuryPayableReader := treasuryadapter.NewPayableInvoiceAdapter(invoiceService)
	treasurySettlementPort := treasuryadapter.NewPayableSettlementAdapter(invoiceService)
	treasuryAccountVerifier := treasuryadapter.NewAccountVerifierAdapter(accountService)
	treasuryJournalAdapter := treasuryadapter.NewAccountingJournalAdapter(journalService)
	treasuryAuditAdapter := treasuryadapter.NewAuditWriterAdapter(auditWriter)

	treasuryOpts := []treasury.Option{
		treasury.WithLocation(bizLoc),
		treasury.WithMakerChecker(cfg.AccountingEnforceMakerChecker),
	}

	createAPPaymentUC := treasury.NewCreateAPPaymentDraft(txManager, treasuryRepo, treasuryRepo, treasuryNumbering, treasurySupplierAdapter, treasuryPayableReader, treasuryAccountVerifier, treasuryAuditAdapter, treasuryOpts...)
	updateAPPaymentUC := treasury.NewUpdateAPPaymentDraft(txManager, treasuryRepo, treasuryRepo, treasurySupplierAdapter, treasuryPayableReader, treasuryAccountVerifier, treasuryAuditAdapter, treasuryOpts...)
	submitAPPaymentUC := treasury.NewSubmitAPPayment(txManager, treasuryRepo, treasuryRepo, treasuryPayableReader, treasuryAccountVerifier, treasuryAuditAdapter, treasuryOpts...)
	approveAPPaymentUC := treasury.NewApproveAPPayment(txManager, treasuryRepo, treasuryRepo, treasuryPayableReader, treasuryAuditAdapter, treasuryOpts...)
	rejectAPPaymentUC := treasury.NewRejectAPPayment(txManager, treasuryRepo, treasuryAuditAdapter, treasuryOpts...)
	returnAPPaymentUC := treasury.NewReturnAPPaymentForRevision(txManager, treasuryRepo, treasuryAuditAdapter, treasuryOpts...)
	cancelAPPaymentUC := treasury.NewCancelAPPayment(txManager, treasuryRepo, treasuryAuditAdapter, treasuryOpts...)
	postAPPaymentUC := treasury.NewPostAPPayment(txManager, treasuryRepo, treasurySettlementPort, treasuryAccountVerifier, treasuryJournalAdapter, treasuryAuditAdapter, treasuryOpts...)
	voidAPPaymentUC := treasury.NewVoidAPPayment(txManager, treasuryRepo, treasurySettlementPort, treasuryJournalAdapter, treasuryAuditAdapter, treasuryOpts...)
	treasuryQuerySvc := treasury.NewQueryService(treasuryRepo, treasuryRepo, treasurySupplierAdapter, treasuryPayableReader, treasuryAccountVerifier, treasuryOpts...)

	treasuryHandler := treasuryhttp.NewHandler(
		createAPPaymentUC,
		updateAPPaymentUC,
		submitAPPaymentUC,
		approveAPPaymentUC,
		rejectAPPaymentUC,
		returnAPPaymentUC,
		cancelAPPaymentUC,
		postAPPaymentUC,
		voidAPPaymentUC,
		treasuryQuerySvc,
	)

	// 5. Inisialisasi Router Gin
	r := gin.New()
	r.Use(gin.Logger())
	r.Use(gin.Recovery())

	// Middleware CORS sederhana agar frontend (Svelte) dapat mengakses API
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, X-Site-ID, X-Correlation-ID")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	})

	// 6. Endpoint Health Check
	healthHandler := func(c *gin.Context) {
		sqlDB, err := db.DB()
		dbStatus := "connected"
		if err != nil || sqlDB.Ping() != nil {
			dbStatus = "disconnected"
		}

		response.Success(c, http.StatusOK, "HOSIM-GO Backend API is running", gin.H{
			"app_name":  cfg.AppName,
			"env":       cfg.AppEnv,
			"database":  dbStatus,
			"driver":    cfg.DBDriver,
			"timestamp": time.Now().Format(time.RFC3339),
		})
	}

	r.GET("/health", healthHandler)

	v1 := r.Group("/api/v1")
	v1.Use(func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
		}
		c.Next()
	})
	{
		v1.GET("/health", healthHandler)

		// Daftarkan route Autentikasi (/api/v1/auth/*)
		authHandler.RegisterRoutes(v1)

		// Rute Master Data Terproteksi (Memerlukan JWT Access Token & SiteContext)
		protected := v1.Group("")
		protected.Use(middleware.AuthMiddleware(cfg.JWTSecret), siteMiddleware)
		{
			siteHandler.RegisterRoutes(protected)
			protected.POST("/users/:id/transfer-site", middleware.RequireRole("ADMIN"), authHandler.TransferUserSite)
			departmentHandler.RegisterRoutes(protected)
			customerHandler.RegisterRoutes(protected)
			referalHandler.RegisterRoutes(protected)
			serviceUnitHandler.RegisterRoutes(protected)
			storageHandler.RegisterRoutes(protected)
			roomHandler.RegisterRoutes(protected)
			tariffClassHandler.RegisterRoutes(protected)
			tariffComponentHandler.RegisterRoutes(protected)
			pricePlanHandler.RegisterRoutes(protected)
			patientHandler.RegisterRoutes(protected)
			practitionerHandler.RegisterRoutes(protected)
			itemHandler.RegisterRoutes(protected)
			itemCategoryHandler.RegisterRoutes(protected)
			itemProductLineHandler.RegisterRoutes(protected)
			accountHandler.RegisterRoutes(protected)
			fiscalPeriodHandler.RegisterRoutes(protected)
			journalHandler.RegisterRoutes(protected)
			ledgerHandler.RegisterRoutes(protected)
			reportHandler.RegisterRoutes(protected)
			priceSchemaHandler.RegisterRoutes(protected)
			inventoryHandler.RegisterRoutes(protected)
			supplierHandler.RegisterRoutes(protected)
			requisitionHandler.RegisterRoutes(protected)
			poHandler.RegisterRoutes(protected)
			receiptHandler.RegisterRoutes(protected)
			invoiceHandler.RegisterRoutes(protected)
			procReportHandler.RegisterRoutes(protected)
			treasuryHandler.RegisterRoutes(protected)
		}
	}

	// 7. Sajikan Frontend Svelte (Single Binary Embedded SPA)
	webDist := web.Dist()
	fileServer := http.FileServer(http.FS(webDist))

	// Baca index.html sekali saat startup untuk fallback SPA (menghindari redirect loop 301 dari http.FileServer)
	indexHTML, err := fs.ReadFile(webDist, "index.html")
	if err != nil {
		log.Printf("[WARN] Frontend build (index.html) tidak ditemukan: %v\n", err)
	}

	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path

		// Jika request diawali /api/, kembalikan 404 JSON standar API
		if strings.HasPrefix(path, "/api/") {
			response.Error(c, http.StatusNotFound, "Endpoint API tidak ditemukan", nil)
			return
		}

		// Periksa apakah file statis yang diminta ada di webDist (misal: /assets/*, /favicon.svg)
		filePath := strings.TrimPrefix(path, "/")
		if filePath != "" {
			if f, err := webDist.Open(filePath); err == nil {
				_ = f.Close()
				fileServer.ServeHTTP(c.Writer, c.Request)
				return
			}
		}

		// Fallback ke index.html untuk Single Page Application (SPA)
		if len(indexHTML) > 0 {
			c.Data(http.StatusOK, "text/html; charset=utf-8", indexHTML)
		} else {
			response.Error(c, http.StatusNotFound, "Halaman tidak ditemukan", nil)
		}
	})

	// 8. Jalankan Server dengan Graceful Shutdown
	srv := &http.Server{
		Addr:         ":" + cfg.AppPort,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	// Jalankan server di background goroutine
	go func() {
		log.Printf("[SERVER] %s berjalan di port http://localhost:%s\n", cfg.AppName, cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[FATAL] Server error: %v\n", err)
		}
	}()

	// 8. Menunggu Sinyal Shutdown (SIGINT atau SIGTERM)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("[SHUTDOWN] Mematikan server secara graceful...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("[FATAL] Server forced to shutdown: %v\n", err)
	}

	// Tutup koneksi database
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.Close()
		log.Println("[DATABASE] Koneksi database ditutup.")
	}

	log.Println("[SHUTDOWN] Server HOSIM-GO berhenti dengan aman.")
}

type productLineCOAValidatorAdapter struct {
	svc account.Service
}

func (a *productLineCOAValidatorAdapter) ValidatePostableCOA(ctx context.Context, code string) error {
	acc, err := a.svc.GetByCode(ctx, code)
	if err != nil {
		if errors.Is(err, account.ErrAccountNotFound) {
			return errors.New("akun COA tidak ditemukan")
		}
		return err
	}
	if !acc.IsActive {
		return errors.New("akun COA berstatus non-aktif")
	}
	if !acc.IsPostable {
		return errors.New("akun COA merupakan akun header (tidak postable)")
	}
	return nil
}

type storageStockCheckerAdapter struct {
	db *gorm.DB
}

func (a *storageStockCheckerAdapter) HasActiveStockBalance(ctx context.Context, storageID string) (bool, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return false, err
	}
	var count int64
	err = database.DBFromContextOr(ctx, a.db).
		Table("stock_balances").
		Where("site_id = ? AND storage_id = ? AND (quantity > 0 OR reserved_quantity > 0)", siteID, storageID).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (a *storageStockCheckerAdapter) HasActiveDistribution(ctx context.Context, storageID string) (bool, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return false, err
	}
	db := database.DBFromContextOr(ctx, a.db)

	var reqCount int64
	if err := db.Table("distribution_requests").
		Where("site_id = ? AND (from_storage_id = ? OR to_storage_id = ?) AND status IN ('OPEN', 'PROPOSED', 'PROCESSED') AND deleted_at IS NULL", siteID, storageID, storageID).
		Count(&reqCount).Error; err != nil {
		return false, err
	}
	if reqCount > 0 {
		return true, nil
	}

	var distCount int64
	if err := db.Table("stock_distributions").
		Where("site_id = ? AND (from_storage_id = ? OR to_storage_id = ? OR virtual_storage_id = ?) AND status IN ('OPEN', 'APPROVED', 'DELIVERED') AND deleted_at IS NULL", siteID, storageID, storageID, storageID).
		Count(&distCount).Error; err != nil {
		return false, err
	}
	return distCount > 0, nil
}

type siteContextResolverAdapter struct {
	db       *gorm.DB
	siteRepo site.Repository
}

func (a *siteContextResolverAdapter) GetUserSiteState(ctx context.Context, userID string) (*middleware.UserSiteState, error) {
	var row struct {
		ID           string  `gorm:"column:id"`
		SiteID       *string `gorm:"column:site_id"`
		ScopeVersion int     `gorm:"column:scope_version"`
		IsActive     bool    `gorm:"column:is_active"`
	}
	if err := database.DBFromContextOr(ctx, a.db).
		Table("users").
		Select("id, site_id, scope_version, is_active").
		Where("id = ? AND deleted_at IS NULL", userID).
		First(&row).Error; err != nil {
		return nil, err
	}
	sv := row.ScopeVersion
	if sv <= 0 {
		sv = 1
	}
	return &middleware.UserSiteState{
		UserID:       row.ID,
		SiteID:       row.SiteID,
		ScopeVersion: sv,
		IsActive:     row.IsActive,
	}, nil
}

func (a *siteContextResolverAdapter) GetSiteByID(ctx context.Context, siteID string) (*middleware.SiteInfo, error) {
	s, err := a.siteRepo.FindByID(ctx, siteID)
	if err != nil {
		return nil, err
	}
	return &middleware.SiteInfo{
		ID:       s.ID,
		Code:     s.Code,
		Name:     s.Name,
		IsActive: s.IsActive,
	}, nil
}

func (a *siteContextResolverAdapter) GetDefaultSite(ctx context.Context) (*middleware.SiteInfo, error) {
	s, err := a.siteRepo.FindDefault(ctx)
	if err != nil {
		return nil, err
	}
	return &middleware.SiteInfo{
		ID:       s.ID,
		Code:     s.Code,
		Name:     s.Name,
		IsActive: s.IsActive,
	}, nil
}

type authSiteReaderAdapter struct {
	siteRepo site.Repository
}

func (a *authSiteReaderAdapter) GetSiteBasicByID(ctx context.Context, id string) (*auth.SiteBasic, error) {
	s, err := a.siteRepo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &auth.SiteBasic{ID: s.ID, Code: s.Code, Name: s.Name, IsActive: s.IsActive}, nil
}

func (a *authSiteReaderAdapter) GetDefaultSiteBasic(ctx context.Context) (*auth.SiteBasic, error) {
	s, err := a.siteRepo.FindDefault(ctx)
	if err != nil {
		return nil, err
	}
	return &auth.SiteBasic{ID: s.ID, Code: s.Code, Name: s.Name, IsActive: s.IsActive}, nil
}

func (a *authSiteReaderAdapter) ListSiteBasicsByIDs(ctx context.Context, ids []string) (map[string]auth.SiteBasic, error) {
	rows, err := a.siteRepo.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]auth.SiteBasic, len(rows))
	for _, s := range rows {
		out[s.ID] = auth.SiteBasic{ID: s.ID, Code: s.Code, Name: s.Name, IsActive: s.IsActive}
	}
	return out, nil
}

type siteProvisionerAdapter struct {
	db *gorm.DB
}

func (a *siteProvisionerAdapter) ProvisionNewSite(ctx context.Context, siteID string, operator string) error {
	tx := database.DBFromContextOr(ctx, a.db)
	if _, _, err := storage.SeedVirtualTransitStorageForSite(tx, siteID, operator); err != nil {
		return err
	}
	if err := customer.SeedDefaultImmutableCustomersForSite(tx, siteID, operator); err != nil {
		return err
	}
	return tx.Exec(`
		INSERT INTO patient_mrn_sequences (site_id, last_seq, updated_at)
		VALUES (?, 0, CURRENT_TIMESTAMP)
		ON CONFLICT (site_id) DO NOTHING
	`, siteID).Error
}

type siteDependencyCheckerAdapter struct {
	db *gorm.DB
}

func (a *siteDependencyCheckerAdapter) FindActiveDependency(ctx context.Context, siteID string) (string, error) {
	db := database.DBFromContextOr(ctx, a.db)
	checks := []struct {
		table string
		query string
		label string
	}{
		{"departements", "site_id = ? AND deleted_at IS NULL", "departemen aktif"},
		{"service_units", "site_id = ? AND deleted_at IS NULL", "unit layanan aktif"},
		{"storages", "site_id = ? AND is_virtual_storage = FALSE AND deleted_at IS NULL", "gudang/depo non-virtual aktif"},
		{"patients", "site_id = ? AND deleted_at IS NULL", "data pasien aktif"},
		{"practitioners", "site_id = ? AND deleted_at IS NULL", "data tenaga medis aktif"},
		{"users", "site_id = ? AND deleted_at IS NULL", "akun pengguna aktif"},
		{"chart_of_accounts", "site_id = ? AND deleted_at IS NULL", "bagan akun (COA) aktif"},
		{"items", "site_id = ? AND deleted_at IS NULL", "katalog item aktif"},
		{"suppliers", "site_id = ? AND deleted_at IS NULL", "data supplier aktif"},
		{"journal_entries", "site_id = ? AND deleted_at IS NULL", "entri jurnal akuntansi"},
		{"stock_balances", "site_id = ?", "saldo stok gudang/depo"},
		{"stock_opnames", "site_id = ? AND deleted_at IS NULL", "dokumen stock opname aktif"},
		{"stock_transfer_requests", "site_id = ? AND deleted_at IS NULL", "permintaan mutasi stok aktif"},
		{"distribution_requests", "site_id = ? AND deleted_at IS NULL", "permintaan distribusi aktif"},
		{"stock_distributions", "site_id = ? AND deleted_at IS NULL", "dokumen distribusi stok aktif"},
		{"purchase_requisitions", "site_id = ? AND deleted_at IS NULL", "permintaan pembelian (PR) aktif"},
		{"purchase_orders", "site_id = ? AND deleted_at IS NULL", "pesanan pembelian (PO) aktif"},
		{"goods_receipts", "site_id = ? AND deleted_at IS NULL", "penerimaan barang (GRN) aktif"},
		{"purchase_returns", "site_id = ? AND deleted_at IS NULL", "retur pembelian aktif"},
		{"purchase_invoices", "site_id = ? AND deleted_at IS NULL", "faktur pembelian aktif"},
		{"ap_payments", "site_id = ? AND deleted_at IS NULL", "pembayaran hutang (AP) aktif"},
	}
	for _, chk := range checks {
		var count int64
		if err := db.Table(chk.table).Where(chk.query, siteID).Count(&count).Error; err != nil {
			return "", err
		}
		if count > 0 {
			return chk.label, nil
		}
	}
	return "", nil
}

type siteTransactionCheckerAdapter struct {
	db *gorm.DB
}

func (a *siteTransactionCheckerAdapter) HasTransactions(ctx context.Context, siteID string) (bool, error) {
	db := database.DBFromContextOr(ctx, a.db)
	tables := []string{
		"patients",
		"journal_entries",
		"inventory_sequences",
		"procurement_sequences",
		"treasury_sequences",
		"stock_balances",
		"purchase_requisitions",
		"purchase_orders",
		"goods_receipts",
		"purchase_invoices",
		"ap_payments",
	}
	for _, tbl := range tables {
		var cnt int64
		if err := db.Table(tbl).Where("site_id = ?", siteID).Count(&cnt).Error; err != nil {
			return false, err
		}
		if cnt > 0 {
			return true, nil
		}
	}
	var auditCount int64
	if err := db.Table("audit_logs").Where("site_id = ? AND resource_type <> 'SITE'", siteID).Count(&auditCount).Error; err != nil {
		return false, err
	}
	return auditCount > 0, nil
}
