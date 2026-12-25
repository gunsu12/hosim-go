package site_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"hosim-go/internal/accounting/account"
	"hosim-go/internal/accounting/fiscalperiod"
	"hosim-go/internal/accounting/journal"
	"hosim-go/internal/accounting/ledger"
	"hosim-go/internal/accounting/report"
	"hosim-go/internal/audit"
	"hosim-go/internal/catalog/item"
	"hosim-go/internal/database"
	"hosim-go/internal/finance/priceplan"
	"hosim-go/internal/finance/priceschema"
	"hosim-go/internal/finance/tariffclass"
	"hosim-go/internal/finance/tariffcomponent"
	"hosim-go/internal/organization/site"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

func TestPhase2_MultiSiteAccountingCatalogAndCloneSetup(t *testing.T) {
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

	// 1. Siapkan 3 site: RS01 (default), RS02 (clone target), RS03 (empty target untuk uji rollback missing COA)
	rs01, err := siteSvc.GetDefaultSite(baseCtx)
	if err != nil {
		t.Fatalf("default site RS01 not found: %v", err)
	}
	rs02, err := siteSvc.CreateSite(baseCtx, site.CreateSiteRequest{
		Code:          "RS02",
		Name:          "RSIA Cabang Fase 2",
		SiteType:      site.SiteTypeRSIA,
		HospitalClass: site.HospitalClassC,
	}, "admin")
	if err != nil {
		t.Fatalf("failed to create RS02: %v", err)
	}
	rs03, err := siteSvc.CreateSite(baseCtx, site.CreateSiteRequest{
		Code:          "RS03",
		Name:          "Klinik Kosong Fase 2",
		SiteType:      site.SiteTypeKlinik,
		HospitalClass: site.HospitalClassD,
	}, "admin")
	if err != nil {
		t.Fatalf("failed to create RS03: %v", err)
	}

	ctxRS01 := sitecontext.WithScope(baseCtx, sitecontext.Scope{SiteID: rs01.ID, SiteCode: rs01.Code})
	ctxRS02 := sitecontext.WithScope(baseCtx, sitecontext.Scope{SiteID: rs02.ID, SiteCode: rs02.Code})

	// 2. Pastikan RS01 memiliki COA, item category, product line, item (+ medication & units), dan tariff component
	if err := account.SeedChartOfAccountsForSite(tx, rs01.ID); err != nil {
		t.Fatalf("seed COA RS01 failed: %v", err)
	}
	if err := item.SeedItemCategoriesForSite(tx, rs01.ID); err != nil {
		t.Fatalf("seed item categories RS01 failed: %v", err)
	}
	if err := item.SeedItemProductLinesForSite(tx, rs01.ID); err != nil {
		t.Fatalf("seed item product lines RS01 failed: %v", err)
	}

	itemRepo := item.NewRepository(tx)
	catRS01, err := itemRepo.FindCategoryByCode(ctxRS01, "CAT-MED-GENERIK")
	if err != nil {
		t.Fatalf("find category RS01 failed: %v", err)
	}
	plRS01, err := itemRepo.FindProductLineByCode(ctxRS01, "PL-OBAT-FARMASI")
	if err != nil {
		t.Fatalf("find product line RS01 failed: %v", err)
	}

	testItemCode := "TST-MED-" + uuid.NewV7().String()[:8]
	testItemID := uuid.NewV7().String()
	now := time.Now().UTC()
	if err := itemRepo.CreateItem(ctxRS01, &item.Item{
		ID:            testItemID,
		Code:          testItemCode,
		Name:          "Obat Uji Multi-Site",
		ItemType:      enums.ItemTypeMedication,
		CategoryID:    catRS01.ID,
		ProductLineID: &plRS01.ID,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedBy:     "test",
		UpdatedBy:     "test",
	}); err != nil {
		t.Fatalf("create test item RS01 failed: %v", err)
	}
	if err := itemRepo.CreateMedication(ctxRS01, &item.ItemMedication{
		ItemID:         testItemID,
		MedicationType: enums.MedicationTypeBebas,
		CreatedAt:      now,
		UpdatedAt:      now,
		CreatedBy:      "test",
		UpdatedBy:      "test",
	}); err != nil {
		t.Fatalf("create test medication RS01 failed: %v", err)
	}
	if err := itemRepo.CreateUnit(ctxRS01, &item.ItemUnit{
		ID:               uuid.NewV7().String(),
		ItemID:           testItemID,
		UnitName:         "Tablet",
		ConversionFactor: 1,
		IsBaseUnit:       true,
		IsDispenseUnit:   true,
		CreatedAt:        now,
		UpdatedAt:        now,
		CreatedBy:        "test",
		UpdatedBy:        "test",
	}); err != nil {
		t.Fatalf("create test item unit RS01 failed: %v", err)
	}

	tcRepo := tariffcomponent.NewRepository(tx)
	defaultCOA := "4101"
	tcCode := "TC-TST-" + uuid.NewV7().String()[:6]
	if _, err := tcRepo.Create(ctxRS01, &tariffcomponent.TariffComponent{
		ID:                uuid.NewV7().String(),
		Code:              tcCode,
		Name:              "Komponen Tarif Uji",
		IsHospitalRevenue: true,
		ComponentType:     "RS",
		DefaultCOACode:    &defaultCOA,
		IsActive:          true,
		CreatedBy:         "test",
		UpdatedBy:         "test",
	}); err != nil {
		t.Fatalf("create tariff component RS01 failed: %v", err)
	}

	// 3. Buat jurnal POSTED di RS01 (periode 2025-01 agar tidak bentrok tanggal) & tutup periode 2025-01 di RS01
	accRepo := account.NewRepository(tx)
	fpRepo := fiscalperiod.NewRepository(tx)
	jrnRepo := journal.NewRepository(tx)

	fyYear := 2025
	var fy1 *fiscalperiod.FiscalYear
	var periods1 []*fiscalperiod.FiscalPeriod
	fy1, err = fpRepo.FindYearByYear(ctxRS01, fyYear)
	if errors.Is(err, fiscalperiod.ErrYearNotFound) {
		var genErr error
		fy1, periods1, genErr = fiscalperiod.GenerateFiscalYearWithPeriods(fyYear, nil, "test")
		if genErr != nil {
			t.Fatalf("generate FY RS01 failed: %v", genErr)
		}
		if err := fpRepo.CreateFiscalYearWithPeriods(ctxRS01, fy1, periods1); err != nil {
			t.Fatalf("create FY RS01 failed: %v", err)
		}
	} else if err != nil {
		t.Fatalf("find FY RS01 failed: %v", err)
	}
	janRS01, err := fpRepo.FindPeriodByKey(ctxRS01, "2025-01")
	if err != nil {
		t.Fatalf("find 2025-01 RS01 failed: %v", err)
	}

	cashRS01, err := accRepo.FindByCode(ctxRS01, "1111")
	if err != nil {
		t.Fatalf("find cash 1111 RS01 failed: %v", err)
	}
	revRS01, err := accRepo.FindByCode(ctxRS01, "4101")
	if err != nil {
		t.Fatalf("find rev 4101 RS01 failed: %v", err)
	}

	entryNumRS01, err := jrnRepo.GenerateNextEntryNumber(ctxRS01, journal.JournalTypeGeneral, "2025-01")
	if err != nil {
		t.Fatalf("generate entry number RS01 failed: %v", err)
	}
	expectedPrefix := "/" + rs01.Code + "/202501/"
	if !strings.Contains(entryNumRS01, expectedPrefix) {
		t.Fatalf("expected entry number containing %s, got %s", expectedPrefix, entryNumRS01)
	}

	jrnID1 := uuid.NewV7().String()
	actor := "test"
	jrn1 := &journal.JournalEntry{
		ID:             jrnID1,
		EntryNumber:    entryNumRS01,
		EntryDate:      time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC),
		FiscalPeriodID: janRS01.ID,
		FiscalPeriod:   "2025-01",
		EntryType:      journal.JournalTypeGeneral,
		Status:         journal.JournalStatusPosted,
		Description:    "Saldo awal uji RS01",
		TotalDebit:     decimal.NewFromInt(100000),
		TotalCredit:    decimal.NewFromInt(100000),
		PostedAt:       &now,
		PostedBy:       &actor,
		CreatedAt:      now,
		UpdatedAt:      now,
		CreatedBy:      actor,
		UpdatedBy:      actor,
		Lines: []*journal.JournalEntryLine{
			{
				ID:             uuid.NewV7().String(),
				JournalEntryID: jrnID1,
				LineNumber:     1,
				AccountID:      cashRS01.ID,
				AccountCode:    cashRS01.Code,
				AccountName:    cashRS01.Name,
				EntryPosition:  journal.EntryPositionDebit,
				Amount:         decimal.NewFromInt(100000),
				CreatedAt:      now,
			},
			{
				ID:             uuid.NewV7().String(),
				JournalEntryID: jrnID1,
				LineNumber:     2,
				AccountID:      revRS01.ID,
				AccountCode:    revRS01.Code,
				AccountName:    revRS01.Name,
				EntryPosition:  journal.EntryPositionCredit,
				Amount:         decimal.NewFromInt(100000),
				CreatedAt:      now,
			},
		},
	}
	if err := jrnRepo.CreatePostedEntry(ctxRS01, jrn1); err != nil {
		t.Fatalf("create posted journal RS01 failed: %v", err)
	}

	// Tutup periode 2025-01 di RS01
	if err := janRS01.Close(actor, nil); err != nil {
		t.Fatalf("close jan RS01 entity failed: %v", err)
	}
	if err := fpRepo.UpdatePeriod(ctxRS01, janRS01); err != nil {
		t.Fatalf("update period jan RS01 failed: %v", err)
	}

	// 4. Uji CloneSetup gagal & rollback atomik pada RS03 (tanpa COA)
	if _, err := siteSvc.CloneSiteSetup(baseCtx, rs03.ID, site.CloneSetupRequest{
		SourceSiteID:        rs01.ID,
		CloneCOA:            false,
		CloneItemCategories: true,
	}, "admin"); !errors.Is(err, site.ErrCloneMissingTargetCOA) {
		t.Fatalf("expected ErrCloneMissingTargetCOA for RS03 without COA, got %v", err)
	}
	var catCountRS03 int64
	if err := tx.Table("item_categories").Where("site_id = ?", rs03.ID).Count(&catCountRS03).Error; err != nil {
		t.Fatalf("count item_categories RS03 failed: %v", err)
	}
	if catCountRS03 != 0 {
		t.Fatalf("expected 0 categories in RS03 after rollback, got %d", catCountRS03)
	}

	// 5. Jalankan CloneSetup penuh RS01 -> RS02
	cloneRes, err := siteSvc.CloneSiteSetup(baseCtx, rs02.ID, site.CloneSetupRequest{
		SourceSiteID:          rs01.ID,
		CloneCOA:              true,
		CloneItemCategories:   true,
		CloneProductLines:     true,
		CloneItems:            true,
		CloneTariffComponents: true,
	}, "admin")
	if err != nil {
		t.Fatalf("CloneSiteSetup RS01 -> RS02 failed: %v", err)
	}
	if cloneRes.COA.Copied == 0 || cloneRes.ItemCategories.Copied == 0 || cloneRes.ProductLines.Copied == 0 || cloneRes.Items.Copied == 0 || cloneRes.TariffComponents.Copied == 0 {
		t.Fatalf("expected all entities copied > 0, got %+v", cloneRes)
	}

	// 5a. Verifikasi parent_id COA, category_id/product_line_id item, dan sub-tabel sudah di-remap ke RS02
	cashRS02, err := accRepo.FindByCode(ctxRS02, "1111")
	if err != nil {
		t.Fatalf("find cash 1111 RS02 failed: %v", err)
	}
	if cashRS02.ID == cashRS01.ID || cashRS02.SiteID != rs02.ID {
		t.Fatalf("expected distinct cash account in RS02, got RS01=%s RS02=%s site=%s", cashRS01.ID, cashRS02.ID, cashRS02.SiteID)
	}
	if cashRS02.ParentID != nil && cashRS01.ParentID != nil && *cashRS02.ParentID == *cashRS01.ParentID {
		t.Fatalf("expected remapped ParentID in RS02 COA, still pointing to RS01 parent")
	}

	clonedItem, err := itemRepo.FindItemByCode(ctxRS02, testItemCode)
	if err != nil {
		t.Fatalf("find cloned item in RS02 failed: %v", err)
	}
	if clonedItem.ID == testItemID || clonedItem.CategoryID == catRS01.ID || (clonedItem.ProductLineID != nil && *clonedItem.ProductLineID == plRS01.ID) {
		t.Fatalf("expected remapped IDs for cloned item in RS02, got %+v", clonedItem)
	}
	if _, err := itemRepo.FindMedicationByItemID(ctxRS02, clonedItem.ID); err != nil {
		t.Fatalf("expected cloned medication subtype in RS02: %v", err)
	}
	unitsRS02, err := itemRepo.FindUnitsByItemID(ctxRS02, clonedItem.ID)
	if err != nil || len(unitsRS02) != 1 {
		t.Fatalf("expected 1 cloned unit in RS02, got %d (err=%v)", len(unitsRS02), err)
	}

	// 5b. Verifikasi TIDAK ada jurnal / saldo yang tersalin ke RS02
	var jrnCountRS02 int64
	if err := tx.Table("journal_entries").Where("site_id = ?", rs02.ID).Count(&jrnCountRS02).Error; err != nil {
		t.Fatalf("count journal_entries RS02 failed: %v", err)
	}
	if jrnCountRS02 != 0 {
		t.Fatalf("expected 0 journal_entries in RS02 after clone, got %d", jrnCountRS02)
	}

	ledgerRepo := ledger.NewRepository(tx)
	reportRepo := report.NewRepository(tx)
	deb, cred, err := ledgerRepo.GetOpeningBalance(ctxRS02, cashRS02.ID, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), nil)
	if err != nil || !deb.IsZero() || !cred.IsZero() {
		t.Fatalf("expected zero balance in RS02 ledger, got deb=%s cred=%s err=%v", deb, cred, err)
	}
	balRowsRS02, err := reportRepo.GetAccountBalancesByTypes(ctxRS02, []string{string(enums.AccountTypeAsset)}, nil, nil, nil)
	if err != nil || len(balRowsRS02) != 0 {
		t.Fatalf("expected no RS01 asset balances leaked in RS02 report, got %d rows (err=%v)", len(balRowsRS02), err)
	}

	// 5c. Verifikasi idempotensi clone kedua (0 copied, >0 skipped)
	cloneRes2, err := siteSvc.CloneSiteSetup(baseCtx, rs02.ID, site.CloneSetupRequest{
		SourceSiteID:          rs01.ID,
		CloneCOA:              true,
		CloneItemCategories:   true,
		CloneProductLines:     true,
		CloneItems:            true,
		CloneTariffComponents: true,
	}, "admin")
	if err != nil {
		t.Fatalf("second CloneSiteSetup failed: %v", err)
	}
	if cloneRes2.COA.Copied != 0 || cloneRes2.COA.Skipped == 0 || cloneRes2.Items.Copied != 0 || cloneRes2.Items.Skipped == 0 {
		t.Fatalf("expected idempotent skip on second clone, got %+v", cloneRes2)
	}

	// 5d. Verifikasi audit log SITE_SETUP_CLONED
	var auditCount int64
	if err := tx.Table("audit_logs").
		Where("site_id = ? AND action = 'SITE_SETUP_CLONED' AND resource_id = ?", rs02.ID, rs02.ID).
		Count(&auditCount).Error; err != nil {
		t.Fatalf("count audit SITE_SETUP_CLONED failed: %v", err)
	}
	if auditCount != 2 {
		t.Fatalf("expected 2 SITE_SETUP_CLONED audit logs for RS02, got %d", auditCount)
	}

	// 6. Periode 2025-01 di RS01 sudah CLOSED, tetapi RS02 dapat membuka FY 2025 & memposting jurnal di 2025-01 dengan nomor independen
	fy2, periods2, err := fiscalperiod.GenerateFiscalYearWithPeriods(fyYear, nil, "test")
	if err != nil {
		t.Fatalf("generate FY RS02 failed: %v", err)
	}
	if err := fpRepo.CreateFiscalYearWithPeriods(ctxRS02, fy2, periods2); err != nil {
		t.Fatalf("create FY RS02 failed: %v", err)
	}
	janRS02, err := fpRepo.FindPeriodByKey(ctxRS02, "2025-01")
	if err != nil {
		t.Fatalf("find 2025-01 RS02 failed: %v", err)
	}
	entryNumRS02, err := jrnRepo.GenerateNextEntryNumber(ctxRS02, journal.JournalTypeGeneral, "2025-01")
	if err != nil {
		t.Fatalf("generate entry number RS02 failed: %v", err)
	}
	if entryNumRS02 != "JV/RS02/202501/00001" {
		t.Fatalf("expected JV/RS02/202501/00001, got %s", entryNumRS02)
	}
	revRS02, err := accRepo.FindByCode(ctxRS02, "4101")
	if err != nil {
		t.Fatalf("find rev 4101 RS02 failed: %v", err)
	}
	jrnID2 := uuid.NewV7().String()
	jrn2 := &journal.JournalEntry{
		ID:             jrnID2,
		EntryNumber:    entryNumRS02,
		EntryDate:      time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC),
		FiscalPeriodID: janRS02.ID,
		FiscalPeriod:   "2025-01",
		EntryType:      journal.JournalTypeGeneral,
		Status:         journal.JournalStatusPosted,
		Description:    "Transaksi independen RS02 saat RS01 sudah closed",
		TotalDebit:     decimal.NewFromInt(50000),
		TotalCredit:    decimal.NewFromInt(50000),
		PostedAt:       &now,
		PostedBy:       &actor,
		CreatedAt:      now,
		UpdatedAt:      now,
		CreatedBy:      actor,
		UpdatedBy:      actor,
		Lines: []*journal.JournalEntryLine{
			{
				ID:             uuid.NewV7().String(),
				JournalEntryID: jrnID2,
				LineNumber:     1,
				AccountID:      cashRS02.ID,
				AccountCode:    cashRS02.Code,
				AccountName:    cashRS02.Name,
				EntryPosition:  journal.EntryPositionDebit,
				Amount:         decimal.NewFromInt(50000),
				CreatedAt:      now,
			},
			{
				ID:             uuid.NewV7().String(),
				JournalEntryID: jrnID2,
				LineNumber:     2,
				AccountID:      revRS02.ID,
				AccountCode:    revRS02.Code,
				AccountName:    revRS02.Name,
				EntryPosition:  journal.EntryPositionCredit,
				Amount:         decimal.NewFromInt(50000),
				CreatedAt:      now,
			},
		},
	}
	if err := jrnRepo.CreatePostedEntry(ctxRS02, jrn2); err != nil {
		t.Fatalf("expected RS02 to post in its own open 2025-01 even when RS01 is closed: %v", err)
	}

	// 7. Uji penolakan lintas-site (item, COA, tariff class, price plan, price schema, supplier)
	if _, err := accRepo.FindByID(ctxRS02, cashRS01.ID); err == nil {
		t.Fatalf("expected RS02 FindByID(RS01 COA) to fail")
	}
	if _, err := itemRepo.FindItemByID(ctxRS02, testItemID); !errors.Is(err, item.ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound on cross-site item lookup, got %v", err)
	}

	tclassRepo := tariffclass.NewRepository(tx)
	tclass1, err := tclassRepo.Create(ctxRS01, &tariffclass.TariffClass{
		ID:        uuid.NewV7().String(),
		Code:      "CLS-TST-" + uuid.NewV7().String()[:6],
		Name:      "Kelas Uji",
		IsActive:  true,
		CreatedBy: "test",
		UpdatedBy: "test",
	})
	if err != nil {
		t.Fatalf("create tariff class RS01 failed: %v", err)
	}
	if _, err := tclassRepo.FindByID(ctxRS02, tclass1.ID); err == nil {
		t.Fatalf("expected RS02 FindByID(RS01 tariff class) to fail")
	}

	ppRepo := priceplan.NewRepository(tx)
	pp1 := &priceplan.TariffPricePlan{
		ID:            uuid.NewV7().String(),
		Code:          "PP-TST-" + uuid.NewV7().String()[:6],
		Name:          "Buku Tarif Uji",
		EffectiveFrom: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		Status:        priceplan.PricePlanStatusDraft,
		CreatedBy:     "test",
		UpdatedBy:     "test",
	}
	if err := ppRepo.CreatePlan(ctxRS01, pp1); err != nil {
		t.Fatalf("create price plan RS01 failed: %v", err)
	}
	if _, err := ppRepo.FindPlanByID(ctxRS02, pp1.ID); err == nil {
		t.Fatalf("expected RS02 FindPlanByID(RS01 price plan) to fail")
	}

	psRepo := priceschema.NewRepository(tx)
	ps1 := &priceschema.PriceSchema{
		ID:        uuid.NewV7().String(),
		Code:      "PS-TST-" + uuid.NewV7().String()[:6],
		Name:      "Skema Uji",
		IsActive:  true,
		CreatedBy: "test",
		UpdatedBy: "test",
	}
	if err := psRepo.CreateSchema(ctxRS01, ps1); err != nil {
		t.Fatalf("create price schema RS01 failed: %v", err)
	}
	if _, err := psRepo.FindSchemaByID(ctxRS02, ps1.ID); !errors.Is(err, priceschema.ErrSchemaNotFound) {
		t.Fatalf("expected ErrSchemaNotFound on cross-site price schema lookup, got %v", err)
	}

	supRepo := supplier.NewRepository(tx)
	sup1 := &supplier.Supplier{
		ID:              uuid.NewV7().String(),
		Code:            "SUP-TST-" + uuid.NewV7().String()[:6],
		Name:            "PBF Uji RS01",
		SupplierType:    supplier.SupplierTypeUmum,
		PaymentTermDays: 30,
		PayableCOACode:  "2110",
		IsActive:        true,
		CreatedAt:       now,
		UpdatedAt:       now,
		CreatedBy:       "test",
		UpdatedBy:       "test",
	}
	if err := supRepo.Create(ctxRS01, sup1); err != nil {
		t.Fatalf("create supplier RS01 failed: %v", err)
	}
	if _, err := supRepo.FindByID(ctxRS02, sup1.ID); !errors.Is(err, supplier.ErrSupplierNotFound) {
		t.Fatalf("expected ErrSupplierNotFound on cross-site supplier lookup, got %v", err)
	}
}
