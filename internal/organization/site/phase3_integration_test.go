package site_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"hosim-go/internal/accounting/account"
	"hosim-go/internal/accounting/fiscalperiod"
	"hosim-go/internal/accounting/journal"
	"hosim-go/internal/audit"
	"hosim-go/internal/catalog/item"
	"hosim-go/internal/database"
	"hosim-go/internal/finance/treasury"
	treasuryadapter "hosim-go/internal/finance/treasury/adapter"
	treasurypersistence "hosim-go/internal/finance/treasury/persistence"
	"hosim-go/internal/inventory"
	invadapter "hosim-go/internal/inventory/adapter"
	"hosim-go/internal/organization/department"
	"hosim-go/internal/organization/site"
	"hosim-go/internal/organization/storage"
	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/invoice"
	"hosim-go/internal/procurement/purchaseorder"
	"hosim-go/internal/procurement/receipt"
	procreport "hosim-go/internal/procurement/report"
	"hosim-go/internal/procurement/requisition"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/enums"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type phase3Fixture struct {
	tx      *gorm.DB
	baseCtx context.Context
	rs01    *site.SiteResponse
	rs02    *site.SiteResponse
	ctxRS01 context.Context
	ctxRS02 context.Context

	deptRS01ID, deptRS02ID   string
	gudangRS01ID, depoRS01ID string
	gudangRS02ID, depoRS02ID string
	itemRS01ID, itemRS02ID   string
	unitRS01ID, unitRS02ID   string
	supRS01ID, supRS02ID     string
	txManager                database.TransactionManager
	invRepo                  inventory.Repository
	invSvc                   inventory.Service
	prSvc                    requisition.Service
	poSvc                    purchaseorder.Service
	recSvc                   receipt.Service
	invBillSvc               invoice.Service
	invBillRepo              invoice.Repository
	procReportRepo           procreport.Repository
	treasuryRepo             *treasurypersistence.Repository
	treasuryNum              *treasurypersistence.NumberGenerator
	createPayUC              *treasury.CreateAPPaymentDraft
	submitPayUC              *treasury.SubmitAPPayment
	approvePayUC             *treasury.ApproveAPPayment
	postPayUC                *treasury.PostAPPayment
	jrnRepo                  journal.Repository
}

func setupPhase3Fixture(t *testing.T) *phase3Fixture {
	t.Helper()
	tx := setupPGTestTx(t)
	baseCtx := database.ContextWithTx(context.Background(), tx)
	txManager := database.NewTransactionManager(tx)
	auditWriter := audit.NewWriter(tx)

	siteRepo := site.NewRepository(tx)
	siteSvc := site.NewService(
		siteRepo,
		site.WithTransactionManager(txManager),
		site.WithAuditWriter(auditWriter),
		site.WithProvisioner(&testSiteProvisioner{db: tx}),
		site.WithSetupCloner(site.NewGormSetupCloner(tx)),
	)

	rs01, err := siteSvc.GetDefaultSite(baseCtx)
	if err != nil {
		t.Fatalf("get default site RS01: %v", err)
	}
	rs02, err := siteSvc.CreateSite(baseCtx, site.CreateSiteRequest{
		Code:          "RS02",
		Name:          "RSIA Cabang Fase 3",
		SiteType:      site.SiteTypeRSIA,
		HospitalClass: site.HospitalClassC,
	}, "admin")
	if err != nil {
		t.Fatalf("create RS02: %v", err)
	}

	ctxRS01 := sitecontext.WithScope(baseCtx, sitecontext.Scope{SiteID: rs01.ID, SiteCode: rs01.Code})
	ctxRS02 := sitecontext.WithScope(baseCtx, sitecontext.Scope{SiteID: rs02.ID, SiteCode: rs02.Code})

	// Seed COA, kategori, product line pada RS01 lalu clone ke RS02
	if err := account.SeedChartOfAccountsForSite(tx, rs01.ID); err != nil {
		t.Fatalf("seed COA RS01: %v", err)
	}
	if err := item.SeedItemCategoriesForSite(tx, rs01.ID); err != nil {
		t.Fatalf("seed item categories RS01: %v", err)
	}
	if err := item.SeedItemProductLinesForSite(tx, rs01.ID); err != nil {
		t.Fatalf("seed product lines RS01: %v", err)
	}
	if _, err := siteSvc.CloneSiteSetup(baseCtx, rs02.ID, site.CloneSetupRequest{
		SourceSiteID:        rs01.ID,
		CloneCOA:            true,
		CloneItemCategories: true,
		CloneProductLines:   true,
	}, "admin"); err != nil {
		t.Fatalf("clone setup RS01 -> RS02: %v", err)
	}

	// Pastikan periode fiskal tahun berjalan (UTC) terbuka di RS01 dan RS02
	fpRepo := fiscalperiod.NewRepository(tx)
	nowUTC := time.Now().UTC()
	for _, sctx := range []context.Context{ctxRS01, ctxRS02} {
		if _, err := fpRepo.FindYearByYear(sctx, nowUTC.Year()); errors.Is(err, fiscalperiod.ErrYearNotFound) {
			fy, periods, genErr := fiscalperiod.GenerateFiscalYearWithPeriods(nowUTC.Year(), nil, "test")
			if genErr != nil {
				t.Fatalf("generate FY: %v", genErr)
			}
			if err := fpRepo.CreateFiscalYearWithPeriods(sctx, fy, periods); err != nil {
				t.Fatalf("create FY: %v", err)
			}
		} else if err != nil {
			t.Fatalf("find FY: %v", err)
		}
	}

	// Helper membuat departemen, 2 storage, item, unit, dan supplier per site
	deptRepo := department.NewRepository(tx)
	stRepo := storage.NewRepository(tx)
	itemRepo := item.NewRepository(tx)
	supRepo := supplier.NewRepository(tx)

	seedOrgAndCatalog := func(sctx context.Context, tag string) (deptID, gudangID, depoID, itemID, unitID, supID string) {
		now := time.Now().UTC()
		d := &department.Departement{
			ID:              uuid.NewV7().String(),
			Code:            "DEP-" + tag + "-" + uuid.NewV7().String()[:4],
			Name:            "Farmasi " + tag,
			DepartementType: enums.DepartementTypeOther,
			IsActive:        true,
			CreatedAt:       now,
			UpdatedAt:       now,
			CreatedBy:       "test",
			UpdatedBy:       "test",
		}
		if _, err := deptRepo.Create(sctx, d); err != nil {
			t.Fatalf("create dept %s: %v", tag, err)
		}
		deptID = d.ID

		g := &storage.Storage{
			ID:            uuid.NewV7().String(),
			DepartementID: &deptID,
			Name:          "Gudang Utama " + tag,
			Type:          enums.StorageTypeCentral,
			CreatedAt:     now,
			UpdatedAt:     now,
			CreatedBy:     "test",
			UpdatedBy:     "test",
		}
		if err := stRepo.Create(sctx, g); err != nil {
			t.Fatalf("create gudang %s: %v", tag, err)
		}
		gudangID = g.ID

		dp := &storage.Storage{
			ID:            uuid.NewV7().String(),
			DepartementID: &deptID,
			Name:          "Depo Rawat Jalan " + tag,
			Type:          enums.StorageTypeDepo,
			CreatedAt:     now,
			UpdatedAt:     now,
			CreatedBy:     "test",
			UpdatedBy:     "test",
		}
		if err := stRepo.Create(sctx, dp); err != nil {
			t.Fatalf("create depo %s: %v", tag, err)
		}
		depoID = dp.ID

		cat, err := itemRepo.FindCategoryByCode(sctx, "CAT-MED-GENERIK")
		if err != nil {
			t.Fatalf("find cat %s: %v", tag, err)
		}
		pl, err := itemRepo.FindProductLineByCode(sctx, "PL-OBAT-FARMASI")
		if err != nil {
			t.Fatalf("find pl %s: %v", tag, err)
		}

		it := &item.Item{
			ID:            uuid.NewV7().String(),
			Code:          "OBT-" + tag + "-" + uuid.NewV7().String()[:4],
			Name:          "Paracetamol 500mg " + tag,
			ItemType:      enums.ItemTypeMedication,
			CategoryID:    cat.ID,
			ProductLineID: &pl.ID,
			IsActive:      true,
			CreatedAt:     now,
			UpdatedAt:     now,
			CreatedBy:     "test",
			UpdatedBy:     "test",
		}
		if err := itemRepo.CreateItem(sctx, it); err != nil {
			t.Fatalf("create item %s: %v", tag, err)
		}
		if err := itemRepo.CreateMedication(sctx, &item.ItemMedication{
			ItemID:         it.ID,
			MedicationType: enums.MedicationTypeBebas,
			CreatedAt:      now,
			UpdatedAt:      now,
			CreatedBy:      "test",
			UpdatedBy:      "test",
		}); err != nil {
			t.Fatalf("create medication %s: %v", tag, err)
		}
		u := &item.ItemUnit{
			ID:               uuid.NewV7().String(),
			ItemID:           it.ID,
			UnitName:         "Tablet",
			ConversionFactor: 1,
			IsBaseUnit:       true,
			IsPurchaseUnit:   true,
			IsDispenseUnit:   true,
			CreatedAt:        now,
			UpdatedAt:        now,
			CreatedBy:        "test",
			UpdatedBy:        "test",
		}
		if err := itemRepo.CreateUnit(sctx, u); err != nil {
			t.Fatalf("create unit %s: %v", tag, err)
		}
		itemID = it.ID
		unitID = u.ID

		sup := &supplier.Supplier{
			ID:              uuid.NewV7().String(),
			Code:            "PBF-SHARED-" + uuid.NewV7().String()[:4],
			Name:            "PBF Bersama " + tag,
			SupplierType:    supplier.SupplierTypePBFFarmasi,
			PaymentTermDays: 30,
			PayableCOACode:  "2110",
			IsActive:        true,
			CreatedAt:       now,
			UpdatedAt:       now,
			CreatedBy:       "test",
			UpdatedBy:       "test",
		}
		if err := supRepo.Create(sctx, sup); err != nil {
			t.Fatalf("create supplier %s: %v", tag, err)
		}
		supID = sup.ID
		return
	}

	d1, g1, dp1, i1, u1, s1 := seedOrgAndCatalog(ctxRS01, "RS01")
	d2, g2, dp2, i2, u2, s2 := seedOrgAndCatalog(ctxRS02, "RS02")

	// Wiring services sesuai composition root
	accRepo := account.NewRepository(tx)
	accSvc := account.NewService(accRepo)
	fpSvc := fiscalperiod.NewService(fpRepo, fiscalperiod.WithTransactionManager(txManager), fiscalperiod.WithAuditWriter(auditWriter))
	jrnRepo := journal.NewRepository(tx)
	jrnSvc := journal.NewService(
		jrnRepo,
		journal.NewAccountServiceAdapter(accSvc),
		fpSvc,
		journal.WithTransactionManager(txManager),
		journal.WithAuditWriter(auditWriter),
	)

	itemGetUC := item.NewGetItemUseCase(itemRepo)
	plSvc := item.NewProductLineService(itemRepo)
	deptSvc := department.NewService(deptRepo)
	poRepo := purchaseorder.NewRepository(tx)
	supSvc := supplier.NewService(supRepo, procurement.NewAccountVerifierAdapter(accSvc), supplier.WithActivePOChecker(poRepo))

	invRepo := inventory.NewRepository(tx)
	invStorageAdapter := invadapter.NewStorageGormAdapter(tx)
	invSvc := inventory.NewService(invRepo,
		inventory.WithTransactionManager(txManager),
		inventory.WithAuditWriter(auditWriter),
		inventory.WithCatalogReader(invadapter.NewCatalogAdapter(itemGetUC, plSvc)),
		inventory.WithStorageChecker(invStorageAdapter),
		inventory.WithAccountVerifier(invadapter.NewAccountVerifierAdapter(accSvc)),
		inventory.WithAccountingJournalPort(invadapter.NewAccountingJournalAdapter(jrnSvc)),
		inventory.WithMakerChecker(false),
	)

	procInvAdapter := procurement.NewInventoryAdapter(invSvc, invSvc)
	procCatAdapter := procurement.NewCatalogItemAdapter(itemGetUC, plSvc)
	procStAdapter := procurement.NewStorageGormAdapter(tx)
	procDeptAdapter := procurement.NewDepartmentAdapter(deptSvc)
	procAccAdapter := procurement.NewAccountVerifierAdapter(accSvc)
	procJrnAdapter := procurement.NewAccountingJournalAdapter(jrnSvc)

	prRepo := requisition.NewRepository(tx)
	prSvc := requisition.NewService(prRepo, procCatAdapter, procStAdapter, procDeptAdapter, procInvAdapter,
		requisition.WithTransactionManager(txManager),
		requisition.WithAuditWriter(auditWriter),
		requisition.WithMakerChecker(false),
	)

	poSvc := purchaseorder.NewService(poRepo, supSvc, prSvc, procCatAdapter, procStAdapter,
		purchaseorder.WithTransactionManager(txManager),
		purchaseorder.WithAuditWriter(auditWriter),
		purchaseorder.WithMakerChecker(false),
	)

	recRepo := receipt.NewRepository(tx)
	recSvc := receipt.NewService(recRepo, poSvc, supSvc, procCatAdapter, procStAdapter, procInvAdapter, procJrnAdapter, procAccAdapter,
		receipt.WithTransactionManager(txManager),
		receipt.WithAuditWriter(auditWriter),
	)

	invBillRepo := invoice.NewRepository(tx)
	invBillSvc := invoice.NewService(invBillRepo, supSvc, recSvc, procCatAdapter, procJrnAdapter, procAccAdapter,
		invoice.WithTransactionManager(txManager),
		invoice.WithAuditWriter(auditWriter),
	)

	treasuryRepo := treasurypersistence.NewRepository(tx)
	treasuryNum := treasurypersistence.NewNumberGenerator(tx)
	tSupAd := treasuryadapter.NewSupplierAdapter(supSvc)
	tPayAd := treasuryadapter.NewPayableInvoiceAdapter(invBillSvc)
	tSetAd := treasuryadapter.NewPayableSettlementAdapter(invBillSvc)
	tAccAd := treasuryadapter.NewAccountVerifierAdapter(accSvc)
	tJrnAd := treasuryadapter.NewAccountingJournalAdapter(jrnSvc)
	tAudAd := treasuryadapter.NewAuditWriterAdapter(auditWriter)

	createPayUC := treasury.NewCreateAPPaymentDraft(txManager, treasuryRepo, treasuryRepo, treasuryNum, tSupAd, tPayAd, tAccAd, tAudAd)
	submitPayUC := treasury.NewSubmitAPPayment(txManager, treasuryRepo, treasuryRepo, tPayAd, tAccAd, tAudAd)
	approvePayUC := treasury.NewApproveAPPayment(txManager, treasuryRepo, treasuryRepo, tPayAd, tAudAd, treasury.WithMakerChecker(false))
	postPayUC := treasury.NewPostAPPayment(txManager, treasuryRepo, tSetAd, tAccAd, tJrnAd, tAudAd)

	return &phase3Fixture{
		tx:             tx,
		baseCtx:        baseCtx,
		rs01:           rs01,
		rs02:           rs02,
		ctxRS01:        ctxRS01,
		ctxRS02:        ctxRS02,
		deptRS01ID:     d1,
		deptRS02ID:     d2,
		gudangRS01ID:   g1,
		depoRS01ID:     dp1,
		gudangRS02ID:   g2,
		depoRS02ID:     dp2,
		itemRS01ID:     i1,
		itemRS02ID:     i2,
		unitRS01ID:     u1,
		unitRS02ID:     u2,
		supRS01ID:      s1,
		supRS02ID:      s2,
		txManager:      txManager,
		invRepo:        invRepo,
		invSvc:         invSvc,
		prSvc:          prSvc,
		poSvc:          poSvc,
		recSvc:         recSvc,
		invBillSvc:     invBillSvc,
		invBillRepo:    invBillRepo,
		procReportRepo: procreport.NewRepository(tx),
		treasuryRepo:   treasuryRepo,
		treasuryNum:    treasuryNum,
		createPayUC:    createPayUC,
		submitPayUC:    submitPayUC,
		approvePayUC:   approvePayUC,
		postPayUC:      postPayUC,
		jrnRepo:        jrnRepo,
	}
}

func TestPhase3_Independent4CharNumbering(t *testing.T) {
	f := setupPhase3Fixture(t)
	now := time.Now().UTC()
	ym := now.Format("200601")
	pKey := now.Format("2006-01")

	invChecks := []string{"OPN", "TRF", "DRQ", "DST"}
	for _, prefix := range invChecks {
		n1, err := inventory.NextDocumentNumber(f.ctxRS01, f.tx, prefix, now)
		if err != nil {
			t.Fatalf("inv numbering RS01 %s: %v", prefix, err)
		}
		n2, err := inventory.NextDocumentNumber(f.ctxRS02, f.tx, prefix, now)
		if err != nil {
			t.Fatalf("inv numbering RS02 %s: %v", prefix, err)
		}
		if !strings.HasPrefix(n1, prefix+"/"+f.rs01.Code+"/"+ym+"/") {
			t.Fatalf("unexpected RS01 %s number: %s", prefix, n1)
		}
		wantRS02 := prefix + "/" + f.rs02.Code + "/" + ym + "/00001"
		if n2 != wantRS02 {
			t.Fatalf("expected RS02 %s number %s, got %s", prefix, wantRS02, n2)
		}
	}

	procChecks := []string{"PR", "PO", "GRN", "RET", "RRF", "PINV"}
	for _, prefix := range procChecks {
		n1, err := procurement.NextDocumentNumber(f.ctxRS01, f.tx, prefix, now)
		if err != nil {
			t.Fatalf("proc numbering RS01 %s: %v", prefix, err)
		}
		n2, err := procurement.NextDocumentNumber(f.ctxRS02, f.tx, prefix, now)
		if err != nil {
			t.Fatalf("proc numbering RS02 %s: %v", prefix, err)
		}
		if !strings.HasPrefix(n1, prefix+"/"+f.rs01.Code+"/"+ym+"/") {
			t.Fatalf("unexpected RS01 %s number: %s", prefix, n1)
		}
		wantRS02 := prefix + "/" + f.rs02.Code + "/" + ym + "/00001"
		if n2 != wantRS02 {
			t.Fatalf("expected RS02 %s number %s, got %s", prefix, wantRS02, n2)
		}
	}

	pv1, err := f.treasuryNum.NextPaymentNumber(f.ctxRS01, now)
	if err != nil {
		t.Fatalf("treasury numbering RS01: %v", err)
	}
	pv2, err := f.treasuryNum.NextPaymentNumber(f.ctxRS02, now)
	if err != nil {
		t.Fatalf("treasury numbering RS02: %v", err)
	}
	if !strings.HasPrefix(pv1, "PV/"+f.rs01.Code+"/"+ym+"/") {
		t.Fatalf("unexpected RS01 PV number: %s", pv1)
	}
	if want := "PV/" + f.rs02.Code + "/" + ym + "/00001"; pv2 != want {
		t.Fatalf("expected RS02 PV number %s, got %s", want, pv2)
	}

	// Uji fallback lookup site_code saat context hanya membawa SiteID
	ctxOnlyID := sitecontext.WithScope(f.baseCtx, sitecontext.Scope{SiteID: f.rs02.ID})
	jrn2, err := f.jrnRepo.GenerateNextEntryNumber(ctxOnlyID, journal.JournalTypeGeneral, pKey)
	if err != nil {
		t.Fatalf("journal numbering fallback RS02: %v", err)
	}
	if want := "JV/" + f.rs02.Code + "/" + ym + "/00001"; jrn2 != want {
		t.Fatalf("expected fallback JV number %s, got %s", want, jrn2)
	}
}

func TestPhase3_RejectCrossSiteInventoryOperations(t *testing.T) {
	f := setupPhase3Fixture(t)
	today := time.Now().UTC().Format("2006-01-02")

	// 1. VirtualStorageResolver harus mengembalikan virtual storage berbeda per site
	stAd := invadapter.NewStorageGormAdapter(f.tx)
	v1, err := stAd.GetVirtualTransitStorage(f.ctxRS01)
	if err != nil {
		t.Fatalf("virtual storage RS01: %v", err)
	}
	v2, err := stAd.GetVirtualTransitStorage(f.ctxRS02)
	if err != nil {
		t.Fatalf("virtual storage RS02: %v", err)
	}
	if v1.ID == v2.ID || v1.SiteID != f.rs01.ID || v2.SiteID != f.rs02.ID {
		t.Fatalf("expected distinct virtual transit storages per site: v1=%+v v2=%+v", v1, v2)
	}

	// 2. TransferStock lintas site ditolak dengan ErrCrossSiteOperationNotAllowed
	_, err = f.invSvc.TransferStock(f.ctxRS01, inventory.TransferStockCommand{
		FromStorageID:  f.gudangRS01ID,
		ToStorageID:    f.gudangRS02ID,
		ItemID:         f.itemRS01ID,
		Quantity:       decimal.NewFromInt(5),
		IdempotencyKey: "cross-trf-001",
		Actor:          "tester",
	})
	if !errors.Is(err, inventory.ErrCrossSiteOperationNotAllowed) {
		t.Fatalf("expected ErrCrossSiteOperationNotAllowed on TransferStock, got %v", err)
	}

	// 3. CreateTransferRequest lintas site ditolak
	_, err = f.invSvc.CreateTransferRequest(f.ctxRS01, inventory.CreateTransferRequestPayload{
		FromStorageID: f.gudangRS01ID,
		ToStorageID:   f.gudangRS02ID,
		RequestDate:   today,
		Items: []inventory.TransferRequestItemInput{
			{ItemID: f.itemRS01ID, RequestedQty: decimal.NewFromInt(5)},
		},
	}, "tester")
	if !errors.Is(err, inventory.ErrCrossSiteOperationNotAllowed) {
		t.Fatalf("expected ErrCrossSiteOperationNotAllowed on CreateTransferRequest, got %v", err)
	}

	// 4. CreateDistributionRequest lintas site ditolak
	_, err = f.invSvc.CreateDistributionRequest(f.ctxRS01, inventory.CreateDistributionRequestPayload{
		FromStorageID: f.gudangRS01ID,
		ToStorageID:   f.gudangRS02ID,
		RequestDate:   today,
		Items: []inventory.DistributionRequestItemInput{
			{ItemID: f.itemRS01ID, RequestedQty: decimal.NewFromInt(5)},
		},
	}, "tester")
	if !errors.Is(err, inventory.ErrCrossSiteOperationNotAllowed) {
		t.Fatalf("expected ErrCrossSiteOperationNotAllowed on CreateDistributionRequest, got %v", err)
	}

	// 5. CreateDistribution lintas site ditolak
	_, err = f.invSvc.CreateDistribution(f.ctxRS01, inventory.CreateDistributionPayload{
		FromStorageID:    f.gudangRS01ID,
		ToStorageID:      f.gudangRS02ID,
		DistributionDate: today,
		Items: []inventory.DistributionItemInput{
			{ItemID: f.itemRS01ID, DispatchedQty: decimal.NewFromInt(5)},
		},
	}, "tester")
	if !errors.Is(err, inventory.ErrCrossSiteOperationNotAllowed) {
		t.Fatalf("expected ErrCrossSiteOperationNotAllowed on CreateDistribution, got %v", err)
	}

	// 6. Uji HTTP status 422 pada POST /api/v1/inventory/transfers
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(f.ctxRS01)
		c.Next()
	})
	h := inventory.NewHandler(f.invSvc)
	r.POST("/api/v1/inventory/transfers", h.TransferStock)

	body, _ := json.Marshal(map[string]any{
		"from_storage_id": f.gudangRS01ID,
		"to_storage_id":   f.gudangRS02ID,
		"item_id":         f.itemRS01ID,
		"quantity":        "5",
		"idempotency_key": "http-cross-trf-001",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/inventory/transfers", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected HTTP 422 on cross-site transfer, got %d body=%s", w.Code, w.Body.String())
	}

	// 7. Composite FK PostgreSQL menolak insert langsung stock_balances lintas site
	err = f.tx.Exec(`
		INSERT INTO stock_balances (id, site_id, storage_id, item_id, quantity, reserved_quantity, min_stock, max_stock, created_by, updated_by)
		VALUES (?, ?, ?, ?, 0, 0, 0, 0, 'test', 'test')
	`, uuid.NewV7().String(), f.rs02.ID, f.gudangRS01ID, f.itemRS02ID).Error
	if err == nil {
		t.Fatalf("expected PostgreSQL composite FK error when inserting cross-site stock_balances")
	}
}

func TestPhase3_InventoryProcurementTreasurySiteIsolationAndIdempotency(t *testing.T) {
	f := setupPhase3Fixture(t)
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	expDate := now.AddDate(1, 0, 0)
	expStr := expDate.Format("2006-01-02")

	// 1. ReceivePurchase dengan idempotency_key sama di RS01 & RS02 keduanya sukses independen
	sharedInvKey := "idem-receive-shared-001"
	rec1, err := f.invSvc.ReceivePurchase(f.ctxRS01, inventory.ReceivePurchaseCommand{
		StorageID:       f.gudangRS01ID,
		ReferenceID:     uuid.NewV7().String(),
		ReferenceNumber: "GRN-TEST-1",
		IdempotencyKey:  sharedInvKey,
		Actor:           "tester",
		Items: []inventory.ReceivePurchaseItem{{
			ItemID:        f.itemRS01ID,
			BatchNumber:   "B-001",
			ExpiredDate:   expDate,
			Quantity:      decimal.NewFromInt(100),
			HNA:           decimal.NewFromInt(1000),
			PurchasePrice: decimal.NewFromInt(1000),
		}},
	})
	if err != nil {
		t.Fatalf("ReceivePurchase RS01: %v", err)
	}
	rec2, err := f.invSvc.ReceivePurchase(f.ctxRS02, inventory.ReceivePurchaseCommand{
		StorageID:       f.gudangRS02ID,
		ReferenceID:     uuid.NewV7().String(),
		ReferenceNumber: "GRN-TEST-2",
		IdempotencyKey:  sharedInvKey,
		Actor:           "tester",
		Items: []inventory.ReceivePurchaseItem{{
			ItemID:        f.itemRS02ID,
			BatchNumber:   "B-001",
			ExpiredDate:   expDate,
			Quantity:      decimal.NewFromInt(25),
			HNA:           decimal.NewFromInt(1000),
			PurchasePrice: decimal.NewFromInt(1000),
		}},
	})
	if err != nil {
		t.Fatalf("ReceivePurchase RS02 with same idempotency key: %v", err)
	}

	balRS01ID := rec1.Lines[0].StockBalanceID
	balRS02ID := rec2.Lines[0].StockBalanceID
	if balRS01ID == balRS02ID {
		t.Fatalf("expected distinct stock balances per site")
	}

	// Isolasi pembacaan saldo & kartu stok
	if _, err := f.invSvc.GetBalanceByID(f.ctxRS02, balRS01ID); !errors.Is(err, inventory.ErrBalanceNotFound) {
		t.Fatalf("expected ErrBalanceNotFound on cross-site GetBalanceByID, got %v", err)
	}
	if _, _, err := f.invSvc.ListMovements(f.ctxRS02, balRS01ID, inventory.ListMovementParams{Page: 1, Limit: 20}); !errors.Is(err, inventory.ErrBalanceNotFound) {
		t.Fatalf("expected ErrBalanceNotFound on cross-site ListMovements, got %v", err)
	}
	balsRS02, totalRS02, err := f.invSvc.ListBalances(f.ctxRS02, inventory.ListBalanceParams{Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("ListBalances RS02: %v", err)
	}
	if totalRS02 != 1 || balsRS02[0].ID != balRS02ID {
		t.Fatalf("expected only RS02 balance in ListBalances(RS02), got total=%d rows=%+v", totalRS02, balsRS02)
	}

	// 2. End-to-end PR -> PO -> GRN -> Invoice -> AP Payment dengan vendor_invoice_number & idempotency_key sama di RS01 & RS02
	runP2P := func(sctx context.Context, siteCode, deptID, gudangID, itemID, unitID, supID string, qty int64) (prID, poID, grnID, invID, payID string) {
		pr, err := f.prSvc.CreateDraft(sctx, requisition.CreatePRRequest{
			DepartmentID:    deptID,
			TargetStorageID: &gudangID,
			RequestDate:     today,
			Priority:        requisition.PRPriorityNormal,
			Items: []requisition.RequisitionItemRequest{{
				ItemID:             itemID,
				UnitID:             unitID,
				RequestedQty:       decimal.NewFromInt(qty),
				EstimatedUnitPrice: decimal.NewFromInt(1000),
			}},
		}, "maker")
		if err != nil {
			t.Fatalf("%s create PR: %v", siteCode, err)
		}
		if !strings.HasPrefix(pr.PRNumber, "PR/"+siteCode+"/") {
			t.Fatalf("%s unexpected PR number: %s", siteCode, pr.PRNumber)
		}
		if _, err := f.prSvc.Submit(sctx, pr.ID, "maker"); err != nil {
			t.Fatalf("%s submit PR: %v", siteCode, err)
		}
		if _, err := f.prSvc.Approve(sctx, pr.ID, "approver"); err != nil {
			t.Fatalf("%s approve PR: %v", siteCode, err)
		}

		po, err := f.poSvc.CreateDraft(sctx, purchaseorder.CreatePORequest{
			SupplierID:      supID,
			OrderCategory:   procurement.OrderCategoryRegular,
			TargetStorageID: &gudangID,
			OrderDate:       today,
			Items: []purchaseorder.POItemRequest{{
				PRItemID:   &pr.Items[0].ID,
				ItemID:     itemID,
				UnitID:     unitID,
				OrderedQty: decimal.NewFromInt(qty),
				UnitHNA:    decimal.NewFromInt(1000),
				UnitPrice:  decimal.NewFromInt(1000),
			}},
		}, "maker")
		if err != nil {
			t.Fatalf("%s create PO: %v", siteCode, err)
		}
		if !strings.HasPrefix(po.PONumber, "PO/"+siteCode+"/") {
			t.Fatalf("%s unexpected PO number: %s", siteCode, po.PONumber)
		}
		if _, err := f.poSvc.Submit(sctx, po.ID, "maker"); err != nil {
			t.Fatalf("%s submit PO: %v", siteCode, err)
		}
		if _, err := f.poSvc.Approve(sctx, po.ID, "approver"); err != nil {
			t.Fatalf("%s approve PO: %v", siteCode, err)
		}
		if _, err := f.poSvc.Issue(sctx, po.ID, "approver"); err != nil {
			t.Fatalf("%s issue PO: %v", siteCode, err)
		}

		bn := "LOT-P2P-01"
		grn, err := f.recSvc.CreateGRNDraft(sctx, receipt.CreateGRNRequest{
			PurchaseOrderID:    po.ID,
			StorageID:          &gudangID,
			DeliveryNoteNumber: "SJ-SAME-001",
			ReceivedDate:       today,
			Items: []receipt.GRNItemRequest{{
				POItemID:    po.Items[0].ID,
				ReceivedQty: decimal.NewFromInt(qty),
				BatchNumber: &bn,
				ExpiredDate: &expStr,
			}},
		}, "maker")
		if err != nil {
			t.Fatalf("%s create GRN: %v", siteCode, err)
		}
		if !strings.HasPrefix(grn.GRNNumber, "GRN/"+siteCode+"/") {
			t.Fatalf("%s unexpected GRN number: %s", siteCode, grn.GRNNumber)
		}
		grn, err = f.recSvc.PostGRN(sctx, grn.ID, "idem-grn-shared-001", "poster")
		if err != nil {
			t.Fatalf("%s post GRN: %v", siteCode, err)
		}

		inv, err := f.invBillSvc.CreateDraft(sctx, invoice.CreateInvoiceRequest{
			VendorInvoiceNumber: "FKT-VENDOR-SAME-001",
			SupplierID:          supID,
			InvoiceDate:         today,
			Items: []invoice.InvoiceItemRequest{{
				GRNItemID:   grn.Items[0].ID,
				InvoicedQty: decimal.NewFromInt(qty),
				UnitPrice:   decimal.NewFromInt(1000),
			}},
		}, "maker")
		if err != nil {
			t.Fatalf("%s create invoice: %v", siteCode, err)
		}
		if !strings.HasPrefix(inv.InvoiceNumber, "PINV/"+siteCode+"/") {
			t.Fatalf("%s unexpected PINV number: %s", siteCode, inv.InvoiceNumber)
		}
		if _, err := f.invBillSvc.Match3Way(sctx, inv.ID, "maker"); err != nil {
			t.Fatalf("%s match3way invoice: %v", siteCode, err)
		}
		inv, err = f.invBillSvc.PostInvoice(sctx, inv.ID, "idem-inv-shared-001", "poster")
		if err != nil {
			t.Fatalf("%s post invoice: %v", siteCode, err)
		}

		ref := "TRF-BANK-001"
		pay, err := f.createPayUC.Execute(sctx, treasury.CreateAPPaymentDraftCommand{
			SupplierID:      supID,
			PaymentDate:     now,
			PaymentMethod:   treasury.PaymentMethodBankTransfer,
			TreasuryCOACode: "1112",
			ReferenceNumber: &ref,
			Allocations: []treasury.AllocationInput{{
				PurchaseInvoiceID: inv.ID,
				AllocatedAmount:   decimal.NewFromInt(qty * 500), // Bayar 50% agar ada open AP untuk uji Aging/KPI
			}},
			Actor: "maker",
		})
		if err != nil {
			t.Fatalf("%s create AP payment: %v", siteCode, err)
		}
		if !strings.HasPrefix(pay.PaymentNumber, "PV/"+siteCode+"/") {
			t.Fatalf("%s unexpected PV number: %s", siteCode, pay.PaymentNumber)
		}
		if _, err := f.submitPayUC.Execute(sctx, treasury.SubmitAPPaymentCommand{ID: pay.ID, Actor: "maker"}); err != nil {
			t.Fatalf("%s submit AP payment: %v", siteCode, err)
		}
		if _, err := f.approvePayUC.Execute(sctx, treasury.ApproveAPPaymentCommand{ID: pay.ID, Actor: "approver"}); err != nil {
			t.Fatalf("%s approve AP payment: %v", siteCode, err)
		}
		if _, err := f.postPayUC.Execute(sctx, treasury.PostAPPaymentCommand{ID: pay.ID, IdempotencyKey: "idem-pv-shared-001", Actor: "poster"}); err != nil {
			t.Fatalf("%s post AP payment: %v", siteCode, err)
		}

		return pr.ID, po.ID, grn.ID, inv.ID, pay.ID
	}

	pr1, po1, grn1, inv1, pay1 := runP2P(f.ctxRS01, f.rs01.Code, f.deptRS01ID, f.gudangRS01ID, f.itemRS01ID, f.unitRS01ID, f.supRS01ID, 20)
	_, _, _, _, _ = runP2P(f.ctxRS02, f.rs02.Code, f.deptRS02ID, f.gudangRS02ID, f.itemRS02ID, f.unitRS02ID, f.supRS02ID, 10)

	// 3. Verifikasi isolasi lintas site pada seluruh query FindByID / List / Aging / KPI / Report / Treasury
	if _, err := f.prSvc.GetByID(f.ctxRS02, pr1); !errors.Is(err, requisition.ErrPRNotFound) {
		t.Fatalf("expected ErrPRNotFound cross-site, got %v", err)
	}
	if _, err := f.poSvc.GetByID(f.ctxRS02, po1); !errors.Is(err, purchaseorder.ErrPONotFound) {
		t.Fatalf("expected ErrPONotFound cross-site, got %v", err)
	}
	if _, err := f.recSvc.GetGRNByID(f.ctxRS02, grn1); !errors.Is(err, receipt.ErrGRNNotFound) {
		t.Fatalf("expected ErrGRNNotFound cross-site, got %v", err)
	}
	if _, err := f.invBillSvc.GetByID(f.ctxRS02, inv1); !errors.Is(err, invoice.ErrInvoiceNotFound) {
		t.Fatalf("expected ErrInvoiceNotFound cross-site, got %v", err)
	}
	if _, err := f.treasuryRepo.FindByID(f.ctxRS02, pay1); !errors.Is(err, treasury.ErrPaymentNotFound) {
		t.Fatalf("expected ErrPaymentNotFound cross-site, got %v", err)
	}

	agingRS02, err := f.invBillRepo.GetPayableAging(f.ctxRS02, now, nil)
	if err != nil {
		t.Fatalf("GetPayableAging RS02: %v", err)
	}
	if len(agingRS02) != 1 || agingRS02[0].SupplierID != f.supRS02ID || !agingRS02[0].TotalAmount.Equal(decimal.NewFromInt(5000)) {
		t.Fatalf("unexpected RS02 aging (possible leak): %+v", agingRS02)
	}

	kpiRS02, err := f.invBillRepo.GetPayableSummaryKPI(f.ctxRS02, now)
	if err != nil {
		t.Fatalf("GetPayableSummaryKPI RS02: %v", err)
	}
	if kpiRS02.OpenInvoiceCount != 1 || !kpiRS02.TotalOpenPayable.Equal(decimal.NewFromInt(5000)) {
		t.Fatalf("unexpected RS02 payable KPI: %+v", kpiRS02)
	}

	repRS02, err := f.procReportRepo.GetSummary(f.ctxRS02, now.AddDate(0, 0, -1), now.AddDate(0, 0, 1), "")
	if err != nil {
		t.Fatalf("procurement report GetSummary RS02: %v", err)
	}
	if repRS02.KPI.POIssuedCount != 1 || !repRS02.KPI.OpenPayableTotal.Equal(decimal.NewFromInt(5000)) || len(repRS02.BySupplier) != 1 || repRS02.BySupplier[0].SupplierID != f.supRS02ID {
		t.Fatalf("unexpected RS02 procurement report: %+v", repRS02)
	}

	cashRS02, err := f.treasuryRepo.SumPostedNetCashByMonth(f.ctxRS02, now.Year(), now.Month())
	if err != nil {
		t.Fatalf("SumPostedNetCashByMonth RS02: %v", err)
	}
	if !cashRS02.Equal(decimal.NewFromInt(5000)) {
		t.Fatalf("expected RS02 monthly net cash 5000, got %s", cashRS02.String())
	}
}
