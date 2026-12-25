package site_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/auth"
	"hosim-go/internal/config"
	"hosim-go/internal/database"
	"hosim-go/internal/finance/customer"
	"hosim-go/internal/organization/site"
	"hosim-go/internal/organization/storage"
	"hosim-go/internal/patient"
	"hosim-go/internal/practitioner"
	"hosim-go/internal/sitecontext"
	"hosim-go/migrations"
	"hosim-go/pkg/enums"

	"github.com/pressly/goose/v3"
	"gorm.io/gorm"
)

func setupPGTestTx(t *testing.T) *gorm.DB {
	t.Helper()
	cfg := config.LoadConfig()
	db, err := database.NewDatabase(cfg)
	if err != nil {
		t.Fatalf("failed to connect to postgres: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("failed to get sql.DB: %v", err)
	}
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("failed to set goose dialect: %v", err)
	}
	if err := goose.Up(sqlDB, "."); err != nil {
		t.Fatalf("failed to run goose migrations: %v", err)
	}
	tx := db.Begin()
	t.Cleanup(func() {
		tx.Rollback()
	})
	return tx
}

type testSiteProvisioner struct{ db *gorm.DB }

func (p *testSiteProvisioner) ProvisionNewSite(ctx context.Context, siteID string, operator string) error {
	tx := database.DBFromContextOr(ctx, p.db)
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

func TestPhase1_MultiSiteIsolationAndAutoProvisioning(t *testing.T) {
	tx := setupPGTestTx(t)
	ctx := database.ContextWithTx(context.Background(), tx)
	txManager := database.NewTransactionManager(tx)
	auditWriter := audit.NewWriter(tx)

	siteRepo := site.NewRepository(tx)
	siteSvc := site.NewService(
		siteRepo,
		site.WithTransactionManager(txManager),
		site.WithAuditWriter(auditWriter),
		site.WithProvisioner(&testSiteProvisioner{db: tx}),
	)

	// 1. Default site must exist from migration 00030 with valid 4-char code
	rs01, err := siteSvc.GetDefaultSite(ctx)
	if err != nil {
		t.Fatalf("default site not found: %v", err)
	}
	if !rs01.IsDefault {
		t.Fatalf("expected default site to have IsDefault=true")
	}
	if _, err := site.ValidateSiteCode(rs01.Code); err != nil {
		t.Fatalf("expected valid 4-char default site code, got %q: %v", rs01.Code, err)
	}

	// 2. Create new site RS02 and verify atomic auto-provisioning
	rs02, err := siteSvc.CreateSite(ctx, site.CreateSiteRequest{
		Code:          "RS02",
		Name:          "RSIA Cabang Test",
		SiteType:      site.SiteTypeRSIA,
		HospitalClass: site.HospitalClassC,
	}, "admin")
	if err != nil {
		t.Fatalf("failed to create RS02: %v", err)
	}

	var virtCount int64
	if err := tx.Table("storages").
		Where("site_id = ? AND is_virtual_storage = TRUE AND deleted_at IS NULL", rs02.ID).
		Count(&virtCount).Error; err != nil {
		t.Fatalf("failed counting virtual storages: %v", err)
	}
	if virtCount != 1 {
		t.Fatalf("expected 1 virtual transit storage for RS02, got %d", virtCount)
	}

	var immCustCount int64
	if err := tx.Table("customers").
		Where("site_id = ? AND is_immutable = TRUE AND deleted_at IS NULL", rs02.ID).
		Count(&immCustCount).Error; err != nil {
		t.Fatalf("failed counting immutable customers: %v", err)
	}
	if immCustCount != 3 {
		t.Fatalf("expected 3 immutable customers for RS02, got %d", immCustCount)
	}

	var mrnSeq int64
	if err := tx.Table("patient_mrn_sequences").
		Select("last_seq").
		Where("site_id = ?", rs02.ID).
		Scan(&mrnSeq).Error; err != nil {
		t.Fatalf("failed checking patient_mrn_sequences: %v", err)
	}
	if mrnSeq != 0 {
		t.Fatalf("expected initial MRN sequence 0 for RS02, got %d", mrnSeq)
	}

	// 3. Independent MRN sequence, same NIK allowed across sites, UU PDP isolation
	ctxRS01 := sitecontext.WithScope(ctx, sitecontext.Scope{SiteID: rs01.ID, SiteCode: rs01.Code})
	ctxRS02 := sitecontext.WithScope(ctx, sitecontext.Scope{SiteID: rs02.ID, SiteCode: rs02.Code})

	patRepo := patient.NewRepository(tx)
	patSvc := patient.NewService(patRepo, patient.WithTransactionManager(txManager), patient.WithAuditWriter(auditWriter))

	pReq := patient.CreatePatientRequest{
		NIK:        "3201999999990001",
		ShortName:  "Budi",
		FullName:   "Budi Santoso",
		Gender:     "L",
		BirthPlace: "Jakarta",
		BirthDate:  "1990-05-10",
		Phone:      "081234567890",
	}

	p1, err := patSvc.RegisterPatient(ctxRS01, pReq, "staff1")
	if err != nil {
		t.Fatalf("register patient RS01 failed: %v", err)
	}
	p2, err := patSvc.RegisterPatient(ctxRS02, pReq, "staff2")
	if err != nil {
		t.Fatalf("register patient with same NIK in RS02 should succeed, got: %v", err)
	}
	if p2.MedicalRecordNo != "00000001" {
		t.Fatalf("expected RS02 first patient MRN 00000001, got %q", p2.MedicalRecordNo)
	}

	// Duplicate NIK within same site RS02 must fail
	if _, err := patSvc.RegisterPatient(ctxRS02, pReq, "staff2"); !errors.Is(err, patient.ErrNIKAlreadyExists) {
		t.Fatalf("expected ErrNIKAlreadyExists in same site RS02, got %v", err)
	}

	// RS01 must NOT read RS02 patient by ID
	if _, err := patSvc.GetPatientByID(ctxRS01, p2.ID); !errors.Is(err, patient.ErrPatientNotFound) {
		t.Fatalf("UU PDP violation: RS01 read RS02 patient, err=%v", err)
	}

	// Verify audit_logs.site_id populated correctly
	var rs02AuditCount int64
	if err := tx.Table("audit_logs").
		Where("site_id = ? AND resource_type = 'PATIENT' AND resource_id = ? AND action = 'PATIENT_CREATED'", rs02.ID, p2.ID).
		Count(&rs02AuditCount).Error; err != nil {
		t.Fatalf("failed checking audit_logs: %v", err)
	}
	if rs02AuditCount != 1 {
		t.Fatalf("expected 1 PATIENT_CREATED audit log for RS02, got %d", rs02AuditCount)
	}

	// 4. Composite FK enforcement: patient in RS02 referencing customer in RS01 MUST fail at PG level
	var rs01Customer customer.Customer
	if err := tx.Where("site_id = ? AND code = 'PERSONAL'", rs01.ID).First(&rs01Customer).Error; err == nil {
		badPatient := &patient.Patient{
			SiteID:          rs02.ID,
			MedicalRecordNo: "00000099",
			ShortName:       "Cross",
			FullName:        "Cross Site FK",
			Gender:          enums.GenderMale,
			BirthDate:       time.Date(1995, 1, 1, 0, 0, 0, 0, time.UTC),
			Phone:           "0811111111",
			CustomerID:      &rs01Customer.ID,
		}
		if err := tx.SavePoint("sp_fk").Error; err == nil {
			fkErr := tx.Create(badPatient).Error
			_ = tx.RollbackTo("sp_fk").Error
			if fkErr == nil {
				t.Fatal("composite FK fk_patients_site_customer should have rejected cross-site customer_id")
			}
		}
	}

	// 5. Practitioner isolation per site
	pracRepo := practitioner.NewRepository(tx)
	prac1 := &practitioner.Practitioner{
		NIK: "3171999999990001", Name: "dr. Satu", Gender: enums.GenderMale, IsActive: true, CreatedBy: "test", UpdatedBy: "test",
	}
	prac2 := &practitioner.Practitioner{
		NIK: "3171999999990001", Name: "dr. Dua", Gender: enums.GenderFemale, IsActive: true, CreatedBy: "test", UpdatedBy: "test",
	}
	if _, err := pracRepo.Create(ctxRS01, prac1); err != nil {
		t.Fatalf("create practitioner RS01 failed: %v", err)
	}
	if _, err := pracRepo.Create(ctxRS02, prac2); err != nil {
		t.Fatalf("create practitioner with same NIK in RS02 failed: %v", err)
	}
	if _, err := pracRepo.FindByID(ctxRS01, prac2.ID); err == nil {
		t.Fatal("RS01 should not be able to read RS02 practitioner")
	}

	// 6. TransferUserSite atomically revokes tokens, unlinks practitioner, updates site_id, increments scope_version
	var staffRole auth.Role
	if err := tx.Where("code = 'STAFF'").First(&staffRole).Error; err != nil {
		role := auth.Role{Code: "STAFF", Name: "Staff"}
		if err := tx.Create(&role).Error; err != nil {
			t.Fatalf("failed ensuring STAFF role: %v", err)
		}
		staffRole = role
	}

	cfg := config.LoadConfig()
	authRepo := auth.NewRepository(tx)
	authSvc := auth.NewServiceWithOptions(
		authRepo,
		cfg,
		practitioner.NewService(pracRepo),
		auth.WithTransactionManager(txManager),
		auth.WithAuditWriter(auditWriter),
	)

	user := &auth.User{
		Username:       "transfer_test_user",
		Email:          "transfer_test_user@hosim.local",
		Password:       "hashed-password-placeholder",
		Name:           "Transfer Test User",
		RoleID:         &staffRole.ID,
		SiteID:         &rs01.ID,
		ScopeVersion:   1,
		PractitionerID: &prac1.ID,
		IsActive:       true,
		CreatedBy:      "test",
		UpdatedBy:      "test",
	}
	if err := tx.Create(user).Error; err != nil {
		t.Fatalf("failed creating test user: %v", err)
	}
	rt := &auth.RefreshToken{
		UserID:    user.ID,
		Token:     "refresh-token-transfer-test-xyz",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := tx.Create(rt).Error; err != nil {
		t.Fatalf("failed creating test refresh token: %v", err)
	}

	transferred, err := authSvc.TransferUserSite(ctx, user.ID, auth.TransferUserSiteRequest{
		TargetSiteID: rs02.ID,
		Reason:       "Mutasi unit kerja ke RSIA",
	}, "admin")
	if err != nil {
		t.Fatalf("TransferUserSite failed: %v", err)
	}
	if transferred.SiteID == nil || *transferred.SiteID != rs02.ID {
		t.Fatalf("expected user site_id %s, got %v", rs02.ID, transferred.SiteID)
	}
	if transferred.PractitionerID != nil {
		t.Fatalf("expected practitioner_id unlinked, got %v", *transferred.PractitionerID)
	}
	if transferred.ScopeVersion != 2 {
		t.Fatalf("expected scope_version 2, got %d", transferred.ScopeVersion)
	}

	var refreshedRT auth.RefreshToken
	if err := tx.First(&refreshedRT, "id = ?", rt.ID).Error; err != nil {
		t.Fatalf("failed reloading refresh token: %v", err)
	}
	if refreshedRT.RevokedAt == nil {
		t.Fatal("expected refresh token revoked after TransferUserSite")
	}

	var transferAuditCount int64
	if err := tx.Table("audit_logs").
		Where("resource_type = 'USER' AND resource_id = ? AND action = 'USER_SITE_TRANSFERRED' AND site_id = ?", user.ID, rs02.ID).
		Count(&transferAuditCount).Error; err != nil {
		t.Fatalf("failed checking USER_SITE_TRANSFERRED audit log: %v", err)
	}
	if transferAuditCount != 1 {
		t.Fatalf("expected 1 USER_SITE_TRANSFERRED audit log, got %d", transferAuditCount)
	}

	_ = p1
}
