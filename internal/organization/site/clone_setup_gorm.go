package site

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"uuid"

	"hosim-go/internal/database"

	"gorm.io/gorm"
)

const (
	cloneBatchSize = 200
	cloneChunkSize = 500
)

type gormSetupCloner struct {
	db *gorm.DB
}

// NewGormSetupCloner membuat implementasi SetupCloner berbasis bulk/batched GORM tanpa mengimpor paket modul lain.
func NewGormSetupCloner(db *gorm.DB) SetupCloner {
	return &gormSetupCloner{db: db}
}

type coaCloneRow struct {
	ID                string    `gorm:"column:id;primaryKey"`
	SiteID            string    `gorm:"column:site_id"`
	ParentID          *string   `gorm:"column:parent_id"`
	ParentCode        *string   `gorm:"column:parent_code"`
	Code              string    `gorm:"column:code"`
	Name              string    `gorm:"column:name"`
	Description       *string   `gorm:"column:description"`
	Type              string    `gorm:"column:type"`
	Position          string    `gorm:"column:position"`
	ReportCategory    string    `gorm:"column:report_category"`
	CashFlowActivity  string    `gorm:"column:cash_flow_activity"`
	AccountLevel      int       `gorm:"column:account_level"`
	IsPostable        bool      `gorm:"column:is_postable"`
	IsTreasuryAccount bool      `gorm:"column:is_treasury_account"`
	IsControlAccount  bool      `gorm:"column:is_control_account"`
	BankName          *string   `gorm:"column:bank_name"`
	BankAccountNumber *string   `gorm:"column:bank_account_number"`
	Currency          string    `gorm:"column:currency"`
	IsActive          bool      `gorm:"column:is_active"`
	CreatedAt         time.Time `gorm:"column:created_at"`
	UpdatedAt         time.Time `gorm:"column:updated_at"`
	CreatedBy         string    `gorm:"column:created_by"`
	UpdatedBy         string    `gorm:"column:updated_by"`
}

func (coaCloneRow) TableName() string { return "chart_of_accounts" }

type itemCategoryCloneRow struct {
	ID              string    `gorm:"column:id;primaryKey"`
	SiteID          string    `gorm:"column:site_id"`
	Code            string    `gorm:"column:code"`
	Name            string    `gorm:"column:name"`
	ItemType        string    `gorm:"column:item_type"`
	IncomeCOACode   *string   `gorm:"column:income_coa_code"`
	DiscountCOACode *string   `gorm:"column:discount_coa_code"`
	SalesTaxCOACode *string   `gorm:"column:sales_tax_coa_code"`
	IsActive        bool      `gorm:"column:is_active"`
	CreatedAt       time.Time `gorm:"column:created_at"`
	CreatedBy       string    `gorm:"column:created_by"`
	UpdatedAt       time.Time `gorm:"column:updated_at"`
	UpdatedBy       string    `gorm:"column:updated_by"`
}

func (itemCategoryCloneRow) TableName() string { return "item_categories" }

type itemProductLineCloneRow struct {
	ID                              string    `gorm:"column:id;primaryKey"`
	SiteID                          string    `gorm:"column:site_id"`
	Code                            string    `gorm:"column:code"`
	Name                            string    `gorm:"column:name"`
	InventoryCOACode                *string   `gorm:"column:inventory_coa_code"`
	CogsCOACode                     *string   `gorm:"column:cogs_coa_code"`
	PurchaseDiscountCOACode         *string   `gorm:"column:purchase_discount_coa_code"`
	PurchaseTaxCOACode              *string   `gorm:"column:purchase_tax_coa_code"`
	AssetCOACode                    *string   `gorm:"column:asset_coa_code"`
	AssetAccumulationCOACode        *string   `gorm:"column:asset_accumulation_coa_code"`
	AssetDepreciationExpenseCOACode *string   `gorm:"column:asset_depreciation_expense_coa_code"`
	IsActive                        bool      `gorm:"column:is_active"`
	CreatedAt                       time.Time `gorm:"column:created_at"`
	CreatedBy                       string    `gorm:"column:created_by"`
	UpdatedAt                       time.Time `gorm:"column:updated_at"`
	UpdatedBy                       string    `gorm:"column:updated_by"`
}

func (itemProductLineCloneRow) TableName() string { return "item_product_lines" }

type itemCloneRow struct {
	ID            string    `gorm:"column:id;primaryKey"`
	SiteID        string    `gorm:"column:site_id"`
	Code          string    `gorm:"column:code"`
	Name          string    `gorm:"column:name"`
	GenericName   *string   `gorm:"column:generic_name"`
	ItemType      string    `gorm:"column:item_type"`
	CategoryID    string    `gorm:"column:category_id"`
	ProductLineID *string   `gorm:"column:product_line_id"`
	IsActive      bool      `gorm:"column:is_active"`
	CreatedAt     time.Time `gorm:"column:created_at"`
	CreatedBy     string    `gorm:"column:created_by"`
	UpdatedAt     time.Time `gorm:"column:updated_at"`
	UpdatedBy     string    `gorm:"column:updated_by"`
}

func (itemCloneRow) TableName() string { return "items" }

type itemMedCloneRow struct {
	ItemID             string    `gorm:"column:item_id;primaryKey"`
	KFACode            *string   `gorm:"column:kfa_code"`
	BPOMNIE            *string   `gorm:"column:bpom_nie"`
	DosageForm         *string   `gorm:"column:dosage_form"`
	StrengthAmount     *string   `gorm:"column:strength_amount"`
	StrengthUnit       *string   `gorm:"column:strength_unit"`
	DefaultRoute       *string   `gorm:"column:default_route"`
	MedicationType     string    `gorm:"column:medication_type"`
	IsHighAlert        bool      `gorm:"column:is_high_alert"`
	IsLASA             bool      `gorm:"column:is_lasa"`
	IsFornas           bool      `gorm:"column:is_fornas"`
	IsAntibiotic       bool      `gorm:"column:is_antibiotic"`
	StorageTemperature *string   `gorm:"column:storage_temperature"`
	CreatedAt          time.Time `gorm:"column:created_at"`
	CreatedBy          string    `gorm:"column:created_by"`
	UpdatedAt          time.Time `gorm:"column:updated_at"`
	UpdatedBy          string    `gorm:"column:updated_by"`
}

func (itemMedCloneRow) TableName() string { return "item_medications" }

type itemGenCloneRow struct {
	ItemID              string    `gorm:"column:item_id;primaryKey"`
	GeneralType         string    `gorm:"column:general_type"`
	IsSterile           bool      `gorm:"column:is_sterile"`
	IsDisposable        bool      `gorm:"column:is_disposable"`
	IsCSSDItem          bool      `gorm:"column:is_cssd_item"`
	SterilizationMethod *string   `gorm:"column:sterilization_method"`
	CreatedAt           time.Time `gorm:"column:created_at"`
	CreatedBy           string    `gorm:"column:created_by"`
	UpdatedAt           time.Time `gorm:"column:updated_at"`
	UpdatedBy           string    `gorm:"column:updated_by"`
}

func (itemGenCloneRow) TableName() string { return "item_generals" }

type itemAssetCloneRow struct {
	ItemID                  string    `gorm:"column:item_id;primaryKey"`
	Brand                   *string   `gorm:"column:brand"`
	ModelName               *string   `gorm:"column:model_name"`
	IsMedicalEquipment      bool      `gorm:"column:is_medical_equipment"`
	ExpectedLifeYears       *int      `gorm:"column:expected_life_years"`
	DepreciationMethod      *string   `gorm:"column:depreciation_method"`
	MaintenanceIntervalDays *int      `gorm:"column:maintenance_interval_days"`
	CreatedAt               time.Time `gorm:"column:created_at"`
	CreatedBy               string    `gorm:"column:created_by"`
	UpdatedAt               time.Time `gorm:"column:updated_at"`
	UpdatedBy               string    `gorm:"column:updated_by"`
}

func (itemAssetCloneRow) TableName() string { return "item_assets" }

type itemTariffCloneInsertRow struct {
	ItemID     string    `gorm:"column:item_id;primaryKey"`
	NameAlias  *string   `gorm:"column:name_alias"`
	ChargeType string    `gorm:"column:charge_type"`
	Notes      *string   `gorm:"column:notes"`
	CreatedAt  time.Time `gorm:"column:created_at"`
	CreatedBy  string    `gorm:"column:created_by"`
	UpdatedAt  time.Time `gorm:"column:updated_at"`
	UpdatedBy  string    `gorm:"column:updated_by"`
}

func (itemTariffCloneInsertRow) TableName() string { return "item_tariffs" }

type itemUnitCloneRow struct {
	ID               string    `gorm:"column:id;primaryKey"`
	ItemID           string    `gorm:"column:item_id"`
	UnitName         string    `gorm:"column:unit_name"`
	ConversionFactor float64   `gorm:"column:conversion_factor"`
	IsBaseUnit       bool      `gorm:"column:is_base_unit"`
	IsPurchaseUnit   bool      `gorm:"column:is_purchase_unit"`
	IsDispenseUnit   bool      `gorm:"column:is_dispense_unit"`
	CreatedAt        time.Time `gorm:"column:created_at"`
	CreatedBy        string    `gorm:"column:created_by"`
	UpdatedAt        time.Time `gorm:"column:updated_at"`
	UpdatedBy        string    `gorm:"column:updated_by"`
}

func (itemUnitCloneRow) TableName() string { return "item_units" }

type tariffComponentCloneRow struct {
	ID                 string    `gorm:"column:id;primaryKey"`
	SiteID             string    `gorm:"column:site_id"`
	Code               string    `gorm:"column:code"`
	Name               string    `gorm:"column:name"`
	Description        *string   `gorm:"column:description"`
	IsHospitalRevenue  bool      `gorm:"column:is_hospital_revenue"`
	IsOperatorRevenue  bool      `gorm:"column:is_operator_revenue"`
	IsParamedicRevenue bool      `gorm:"column:is_paramedic_revenue"`
	ComponentType      string    `gorm:"column:component_type"`
	DefaultCOACode     *string   `gorm:"column:default_coa_code"`
	IsActive           bool      `gorm:"column:is_active"`
	CreatedAt          time.Time `gorm:"column:created_at"`
	UpdatedAt          time.Time `gorm:"column:updated_at"`
	CreatedBy          string    `gorm:"column:created_by"`
	UpdatedBy          string    `gorm:"column:updated_by"`
}

func (tariffComponentCloneRow) TableName() string { return "tariff_components" }

type coaMeta struct {
	ID         string
	IsActive   bool
	IsPostable bool
}

func (c *gormSetupCloner) CloneSetup(ctx context.Context, cmd CloneSetupCommand) (CloneSetupResult, error) {
	tx := database.DBFromContextOr(ctx, c.db)
	res := CloneSetupResult{
		SourceSiteID: cmd.SourceSiteID,
		TargetSiteID: cmd.TargetSiteID,
	}

	// 1. Advisory lock per target site agar aman dari klik ganda/konkurensi
	if tx.Dialector != nil && tx.Dialector.Name() == "postgres" {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext('site_clone_setup:' || ?))", cmd.TargetSiteID).Error; err != nil {
			return res, fmt.Errorf("gagal memperoleh advisory lock clone setup: %w", err)
		}
	}

	now := time.Now().UTC()
	op := normalizeOperator(cmd.Operator)

	// 2. Clone Chart of Accounts (level 1 -> daun, remap parent_id, tanpa saldo/jurnal)
	if cmd.CloneCOA {
		count, err := cloneCOA(tx, cmd.SourceSiteID, cmd.TargetSiteID, op, now)
		if err != nil {
			return res, err
		}
		res.COA = count
	}

	// Muat peta COA site tujuan untuk validasi referensi kategori, lini produk, & komponen tarif
	var targetCOAMap map[string]coaMeta
	if cmd.CloneItemCategories || cmd.CloneProductLines || cmd.CloneTariffComponents {
		var err error
		targetCOAMap, err = loadTargetCOAMap(tx, cmd.TargetSiteID)
		if err != nil {
			return res, err
		}
	}

	// 3. Clone Kategori Item
	if cmd.CloneItemCategories {
		count, err := cloneItemCategories(tx, cmd.SourceSiteID, cmd.TargetSiteID, targetCOAMap, op, now)
		if err != nil {
			return res, err
		}
		res.ItemCategories = count
	}

	// 4. Clone Lini Produk Persediaan
	if cmd.CloneProductLines {
		count, err := cloneItemProductLines(tx, cmd.SourceSiteID, cmd.TargetSiteID, targetCOAMap, op, now)
		if err != nil {
			return res, err
		}
		res.ProductLines = count
	}

	// 5. Clone Katalog Item + sub-tabel CTI & UOM (opsional)
	if cmd.CloneItems {
		count, err := cloneItemsWithSubtypes(tx, cmd.SourceSiteID, cmd.TargetSiteID, op, now)
		if err != nil {
			return res, err
		}
		res.Items = count
	}

	// 6. Clone Komponen Tarif
	if cmd.CloneTariffComponents {
		count, err := cloneTariffComponents(tx, cmd.SourceSiteID, cmd.TargetSiteID, targetCOAMap, op, now)
		if err != nil {
			return res, err
		}
		res.TariffComponents = count
	}

	return res, nil
}

func cloneCOA(tx *gorm.DB, sourceSiteID, targetSiteID, op string, now time.Time) (CloneSetupEntityCount, error) {
	var res CloneSetupEntityCount
	var sourceRows []coaCloneRow
	if err := tx.Where("site_id = ? AND deleted_at IS NULL", sourceSiteID).
		Order("account_level ASC, code ASC").
		Find(&sourceRows).Error; err != nil {
		return res, fmt.Errorf("gagal membaca COA site sumber: %w", err)
	}
	if len(sourceRows) == 0 {
		return res, nil
	}

	var existingTarget []struct {
		ID   string `gorm:"column:id"`
		Code string `gorm:"column:code"`
	}
	if err := tx.Table("chart_of_accounts").
		Select("id, code").
		Where("site_id = ? AND deleted_at IS NULL", targetSiteID).
		Scan(&existingTarget).Error; err != nil {
		return res, fmt.Errorf("gagal membaca COA site tujuan: %w", err)
	}
	targetCodeToID := make(map[string]string, len(existingTarget)+len(sourceRows))
	for _, r := range existingTarget {
		targetCodeToID[r.Code] = r.ID
	}

	sourceIDToTargetID := make(map[string]string, len(sourceRows))
	// Pre-populate sourceID -> targetID untuk akun yang sudah ada di target berdasarkan code
	for _, src := range sourceRows {
		if tid, ok := targetCodeToID[src.Code]; ok {
			sourceIDToTargetID[src.ID] = tid
		}
	}

	// Kelompokkan berdasarkan account_level agar parent selalu di-insert sebelum child (composite FK)
	byLevel := make(map[int][]coaCloneRow)
	levels := make([]int, 0)
	for _, src := range sourceRows {
		if _, exists := byLevel[src.AccountLevel]; !exists {
			levels = append(levels, src.AccountLevel)
		}
		byLevel[src.AccountLevel] = append(byLevel[src.AccountLevel], src)
	}
	sort.Ints(levels)

	for _, lvl := range levels {
		batch := make([]coaCloneRow, 0, len(byLevel[lvl]))
		for _, src := range byLevel[lvl] {
			if _, exists := targetCodeToID[src.Code]; exists {
				res.Skipped++
				continue
			}

			var newParentID *string
			if src.ParentID != nil && *src.ParentID != "" {
				if mapped, ok := sourceIDToTargetID[*src.ParentID]; ok {
					m := mapped
					newParentID = &m
				}
			}
			if newParentID == nil && src.ParentCode != nil && *src.ParentCode != "" {
				if mapped, ok := targetCodeToID[*src.ParentCode]; ok {
					m := mapped
					newParentID = &m
				}
			}

			newID := uuid.NewV7().String()
			row := coaCloneRow{
				ID:                newID,
				SiteID:            targetSiteID,
				ParentID:          newParentID,
				ParentCode:        src.ParentCode,
				Code:              src.Code,
				Name:              src.Name,
				Description:       src.Description,
				Type:              src.Type,
				Position:          src.Position,
				ReportCategory:    src.ReportCategory,
				CashFlowActivity:  src.CashFlowActivity,
				AccountLevel:      src.AccountLevel,
				IsPostable:        src.IsPostable,
				IsTreasuryAccount: src.IsTreasuryAccount,
				IsControlAccount:  src.IsControlAccount,
				BankName:          src.BankName,
				BankAccountNumber: src.BankAccountNumber,
				Currency:          src.Currency,
				IsActive:          src.IsActive,
				CreatedAt:         now,
				UpdatedAt:         now,
				CreatedBy:         op,
				UpdatedBy:         op,
			}
			batch = append(batch, row)
			sourceIDToTargetID[src.ID] = newID
			targetCodeToID[src.Code] = newID
		}

		if len(batch) > 0 {
			if err := tx.CreateInBatches(&batch, cloneBatchSize).Error; err != nil {
				return res, fmt.Errorf("gagal menyalin COA level %d: %w", lvl, err)
			}
			res.Copied += len(batch)
		}
	}

	return res, nil
}

func loadTargetCOAMap(tx *gorm.DB, targetSiteID string) (map[string]coaMeta, error) {
	var rows []struct {
		ID         string `gorm:"column:id"`
		Code       string `gorm:"column:code"`
		IsActive   bool   `gorm:"column:is_active"`
		IsPostable bool   `gorm:"column:is_postable"`
	}
	if err := tx.Table("chart_of_accounts").
		Select("id, code, is_active, is_postable").
		Where("site_id = ? AND deleted_at IS NULL", targetSiteID).
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("gagal memuat peta COA site tujuan: %w", err)
	}
	m := make(map[string]coaMeta, len(rows))
	for _, r := range rows {
		m[r.Code] = coaMeta{ID: r.ID, IsActive: r.IsActive, IsPostable: r.IsPostable}
	}
	return m, nil
}

func validateTargetCOACode(coaMap map[string]coaMeta, codePtr *string, requirePostable bool, entityLabel, entityCode string) error {
	if codePtr == nil {
		return nil
	}
	code := strings.TrimSpace(*codePtr)
	if code == "" {
		return nil
	}
	meta, ok := coaMap[code]
	if !ok || !meta.IsActive {
		return fmt.Errorf("%w: %s %s membutuhkan akun COA aktif %s", ErrCloneMissingTargetCOA, entityLabel, entityCode, code)
	}
	if requirePostable && !meta.IsPostable {
		return fmt.Errorf("%w: %s %s membutuhkan akun COA postable %s", ErrCloneMissingTargetCOA, entityLabel, entityCode, code)
	}
	return nil
}

func cloneItemCategories(tx *gorm.DB, sourceSiteID, targetSiteID string, targetCOAMap map[string]coaMeta, op string, now time.Time) (CloneSetupEntityCount, error) {
	var res CloneSetupEntityCount
	var sourceRows []itemCategoryCloneRow
	if err := tx.Where("site_id = ? AND deleted_at IS NULL", sourceSiteID).
		Order("code ASC").
		Find(&sourceRows).Error; err != nil {
		return res, fmt.Errorf("gagal membaca kategori item site sumber: %w", err)
	}
	if len(sourceRows) == 0 {
		return res, nil
	}

	var existingCodes []string
	if err := tx.Table("item_categories").
		Where("site_id = ? AND deleted_at IS NULL", targetSiteID).
		Pluck("code", &existingCodes).Error; err != nil {
		return res, fmt.Errorf("gagal membaca kategori item site tujuan: %w", err)
	}
	exists := toStringSet(existingCodes)

	batch := make([]itemCategoryCloneRow, 0, len(sourceRows))
	for _, src := range sourceRows {
		if exists[src.Code] {
			res.Skipped++
			continue
		}
		if err := validateTargetCOACode(targetCOAMap, src.IncomeCOACode, false, "kategori item", src.Code); err != nil {
			return res, err
		}
		if err := validateTargetCOACode(targetCOAMap, src.DiscountCOACode, false, "kategori item", src.Code); err != nil {
			return res, err
		}
		if err := validateTargetCOACode(targetCOAMap, src.SalesTaxCOACode, false, "kategori item", src.Code); err != nil {
			return res, err
		}
		batch = append(batch, itemCategoryCloneRow{
			ID:              uuid.NewV7().String(),
			SiteID:          targetSiteID,
			Code:            src.Code,
			Name:            src.Name,
			ItemType:        src.ItemType,
			IncomeCOACode:   src.IncomeCOACode,
			DiscountCOACode: src.DiscountCOACode,
			SalesTaxCOACode: src.SalesTaxCOACode,
			IsActive:        src.IsActive,
			CreatedAt:       now,
			CreatedBy:       op,
			UpdatedAt:       now,
			UpdatedBy:       op,
		})
	}

	if len(batch) > 0 {
		if err := tx.CreateInBatches(&batch, cloneBatchSize).Error; err != nil {
			return res, fmt.Errorf("gagal menyalin kategori item: %w", err)
		}
		res.Copied = len(batch)
	}
	return res, nil
}

func cloneItemProductLines(tx *gorm.DB, sourceSiteID, targetSiteID string, targetCOAMap map[string]coaMeta, op string, now time.Time) (CloneSetupEntityCount, error) {
	var res CloneSetupEntityCount
	var sourceRows []itemProductLineCloneRow
	if err := tx.Where("site_id = ? AND deleted_at IS NULL", sourceSiteID).
		Order("code ASC").
		Find(&sourceRows).Error; err != nil {
		return res, fmt.Errorf("gagal membaca lini produk site sumber: %w", err)
	}
	if len(sourceRows) == 0 {
		return res, nil
	}

	var existingCodes []string
	if err := tx.Table("item_product_lines").
		Where("site_id = ? AND deleted_at IS NULL", targetSiteID).
		Pluck("code", &existingCodes).Error; err != nil {
		return res, fmt.Errorf("gagal membaca lini produk site tujuan: %w", err)
	}
	exists := toStringSet(existingCodes)

	batch := make([]itemProductLineCloneRow, 0, len(sourceRows))
	for _, src := range sourceRows {
		if exists[src.Code] {
			res.Skipped++
			continue
		}
		for _, coaPtr := range []*string{
			src.InventoryCOACode,
			src.CogsCOACode,
			src.PurchaseDiscountCOACode,
			src.PurchaseTaxCOACode,
			src.AssetCOACode,
			src.AssetAccumulationCOACode,
			src.AssetDepreciationExpenseCOACode,
		} {
			if err := validateTargetCOACode(targetCOAMap, coaPtr, true, "lini produk", src.Code); err != nil {
				return res, err
			}
		}

		batch = append(batch, itemProductLineCloneRow{
			ID:                              uuid.NewV7().String(),
			SiteID:                          targetSiteID,
			Code:                            src.Code,
			Name:                            src.Name,
			InventoryCOACode:                src.InventoryCOACode,
			CogsCOACode:                     src.CogsCOACode,
			PurchaseDiscountCOACode:         src.PurchaseDiscountCOACode,
			PurchaseTaxCOACode:              src.PurchaseTaxCOACode,
			AssetCOACode:                    src.AssetCOACode,
			AssetAccumulationCOACode:        src.AssetAccumulationCOACode,
			AssetDepreciationExpenseCOACode: src.AssetDepreciationExpenseCOACode,
			IsActive:                        src.IsActive,
			CreatedAt:                       now,
			CreatedBy:                       op,
			UpdatedAt:                       now,
			UpdatedBy:                       op,
		})
	}

	if len(batch) > 0 {
		if err := tx.CreateInBatches(&batch, cloneBatchSize).Error; err != nil {
			return res, fmt.Errorf("gagal menyalin lini produk: %w", err)
		}
		res.Copied = len(batch)
	}
	return res, nil
}

func cloneItemsWithSubtypes(tx *gorm.DB, sourceSiteID, targetSiteID, op string, now time.Time) (CloneSetupEntityCount, error) {
	var res CloneSetupEntityCount
	var sourceItems []itemCloneRow
	if err := tx.Where("site_id = ? AND deleted_at IS NULL", sourceSiteID).
		Order("code ASC").
		Find(&sourceItems).Error; err != nil {
		return res, fmt.Errorf("gagal membaca katalog item site sumber: %w", err)
	}
	if len(sourceItems) == 0 {
		return res, nil
	}

	var existingCodes []string
	if err := tx.Table("items").
		Where("site_id = ? AND deleted_at IS NULL", targetSiteID).
		Pluck("code", &existingCodes).Error; err != nil {
		return res, fmt.Errorf("gagal membaca katalog item site tujuan: %w", err)
	}
	exists := toStringSet(existingCodes)

	srcCatIDToCode, targetCatCodeToID, err := loadIDCodeMaps(tx, "item_categories", sourceSiteID, targetSiteID)
	if err != nil {
		return res, err
	}
	srcPLIDToCode, targetPLCodeToID, err := loadIDCodeMaps(tx, "item_product_lines", sourceSiteID, targetSiteID)
	if err != nil {
		return res, err
	}

	sourceToNewID := make(map[string]string, len(sourceItems))
	sourceItemIDs := make([]string, 0, len(sourceItems))
	batch := make([]itemCloneRow, 0, len(sourceItems))

	for _, src := range sourceItems {
		if exists[src.Code] {
			res.Skipped++
			continue
		}

		catCode, ok := srcCatIDToCode[src.CategoryID]
		if !ok {
			return res, fmt.Errorf("%w: kategori asal item %s tidak ditemukan", ErrCloneMissingTargetCategory, src.Code)
		}
		newCatID, ok := targetCatCodeToID[catCode]
		if !ok {
			return res, fmt.Errorf("%w: kategori %s untuk item %s belum ada di site tujuan", ErrCloneMissingTargetCategory, catCode, src.Code)
		}

		var newPLID *string
		if src.ProductLineID != nil && *src.ProductLineID != "" {
			plCode, ok := srcPLIDToCode[*src.ProductLineID]
			if !ok {
				return res, fmt.Errorf("%w: lini produk asal item %s tidak ditemukan", ErrCloneMissingTargetProdLine, src.Code)
			}
			mappedPLID, ok := targetPLCodeToID[plCode]
			if !ok {
				return res, fmt.Errorf("%w: lini produk %s untuk item %s belum ada di site tujuan", ErrCloneMissingTargetProdLine, plCode, src.Code)
			}
			m := mappedPLID
			newPLID = &m
		}

		newItemID := uuid.NewV7().String()
		sourceToNewID[src.ID] = newItemID
		sourceItemIDs = append(sourceItemIDs, src.ID)
		batch = append(batch, itemCloneRow{
			ID:            newItemID,
			SiteID:        targetSiteID,
			Code:          src.Code,
			Name:          src.Name,
			GenericName:   src.GenericName,
			ItemType:      src.ItemType,
			CategoryID:    newCatID,
			ProductLineID: newPLID,
			IsActive:      src.IsActive,
			CreatedAt:     now,
			CreatedBy:     op,
			UpdatedAt:     now,
			UpdatedBy:     op,
		})
	}

	if len(batch) == 0 {
		return res, nil
	}

	if err := tx.CreateInBatches(&batch, cloneBatchSize).Error; err != nil {
		return res, fmt.Errorf("gagal menyalin header katalog item: %w", err)
	}
	res.Copied = len(batch)

	// Bulk copy sub-tabel CTI & multi-satuan dalam chunk agar aman dari batas parameter PG
	for start := 0; start < len(sourceItemIDs); start += cloneChunkSize {
		end := start + cloneChunkSize
		if end > len(sourceItemIDs) {
			end = len(sourceItemIDs)
		}
		chunk := sourceItemIDs[start:end]

		// item_medications
		var meds []itemMedCloneRow
		if err := tx.Where("item_id IN ?", chunk).Find(&meds).Error; err != nil {
			return res, fmt.Errorf("gagal membaca detail obat sumber: %w", err)
		}
		if len(meds) > 0 {
			for i := range meds {
				meds[i].ItemID = sourceToNewID[meds[i].ItemID]
				meds[i].CreatedAt = now
				meds[i].CreatedBy = op
				meds[i].UpdatedAt = now
				meds[i].UpdatedBy = op
			}
			if err := tx.CreateInBatches(&meds, cloneBatchSize).Error; err != nil {
				return res, fmt.Errorf("gagal menyalin detail obat: %w", err)
			}
		}

		// item_generals
		var gens []itemGenCloneRow
		if err := tx.Where("item_id IN ?", chunk).Find(&gens).Error; err != nil {
			return res, fmt.Errorf("gagal membaca detail barang umum sumber: %w", err)
		}
		if len(gens) > 0 {
			for i := range gens {
				gens[i].ItemID = sourceToNewID[gens[i].ItemID]
				gens[i].CreatedAt = now
				gens[i].CreatedBy = op
				gens[i].UpdatedAt = now
				gens[i].UpdatedBy = op
			}
			if err := tx.CreateInBatches(&gens, cloneBatchSize).Error; err != nil {
				return res, fmt.Errorf("gagal menyalin detail barang umum: %w", err)
			}
		}

		// item_assets
		var assets []itemAssetCloneRow
		if err := tx.Where("item_id IN ?", chunk).Find(&assets).Error; err != nil {
			return res, fmt.Errorf("gagal membaca detail aset sumber: %w", err)
		}
		if len(assets) > 0 {
			for i := range assets {
				assets[i].ItemID = sourceToNewID[assets[i].ItemID]
				assets[i].CreatedAt = now
				assets[i].CreatedBy = op
				assets[i].UpdatedAt = now
				assets[i].UpdatedBy = op
			}
			if err := tx.CreateInBatches(&assets, cloneBatchSize).Error; err != nil {
				return res, fmt.Errorf("gagal menyalin detail aset: %w", err)
			}
		}

		// item_tariffs
		var tariffs []itemTariffCloneInsertRow
		if err := tx.Where("item_id IN ?", chunk).Find(&tariffs).Error; err != nil {
			return res, fmt.Errorf("gagal membaca detail tarif item sumber: %w", err)
		}
		if len(tariffs) > 0 {
			for i := range tariffs {
				tariffs[i].ItemID = sourceToNewID[tariffs[i].ItemID]
				tariffs[i].CreatedAt = now
				tariffs[i].CreatedBy = op
				tariffs[i].UpdatedAt = now
				tariffs[i].UpdatedBy = op
			}
			if err := tx.CreateInBatches(&tariffs, cloneBatchSize).Error; err != nil {
				return res, fmt.Errorf("gagal menyalin detail tarif item: %w", err)
			}
		}

		// item_units
		var units []itemUnitCloneRow
		if err := tx.Where("item_id IN ?", chunk).Find(&units).Error; err != nil {
			return res, fmt.Errorf("gagal membaca satuan item sumber: %w", err)
		}
		if len(units) > 0 {
			for i := range units {
				units[i].ID = uuid.NewV7().String()
				units[i].ItemID = sourceToNewID[units[i].ItemID]
				units[i].CreatedAt = now
				units[i].CreatedBy = op
				units[i].UpdatedAt = now
				units[i].UpdatedBy = op
			}
			if err := tx.CreateInBatches(&units, cloneBatchSize).Error; err != nil {
				return res, fmt.Errorf("gagal menyalin satuan item: %w", err)
			}
		}
	}

	return res, nil
}

func cloneTariffComponents(tx *gorm.DB, sourceSiteID, targetSiteID string, targetCOAMap map[string]coaMeta, op string, now time.Time) (CloneSetupEntityCount, error) {
	var res CloneSetupEntityCount
	var sourceRows []tariffComponentCloneRow
	if err := tx.Where("site_id = ? AND deleted_at IS NULL", sourceSiteID).
		Order("code ASC").
		Find(&sourceRows).Error; err != nil {
		return res, fmt.Errorf("gagal membaca komponen tarif site sumber: %w", err)
	}
	if len(sourceRows) == 0 {
		return res, nil
	}

	var existingCodes []string
	if err := tx.Table("tariff_components").
		Where("site_id = ? AND deleted_at IS NULL", targetSiteID).
		Pluck("code", &existingCodes).Error; err != nil {
		return res, fmt.Errorf("gagal membaca komponen tarif site tujuan: %w", err)
	}
	exists := toStringSet(existingCodes)

	batch := make([]tariffComponentCloneRow, 0, len(sourceRows))
	for _, src := range sourceRows {
		if exists[src.Code] {
			res.Skipped++
			continue
		}
		if err := validateTargetCOACode(targetCOAMap, src.DefaultCOACode, false, "komponen tarif", src.Code); err != nil {
			return res, err
		}
		batch = append(batch, tariffComponentCloneRow{
			ID:                 uuid.NewV7().String(),
			SiteID:             targetSiteID,
			Code:               src.Code,
			Name:               src.Name,
			Description:        src.Description,
			IsHospitalRevenue:  src.IsHospitalRevenue,
			IsOperatorRevenue:  src.IsOperatorRevenue,
			IsParamedicRevenue: src.IsParamedicRevenue,
			ComponentType:      src.ComponentType,
			DefaultCOACode:     src.DefaultCOACode,
			IsActive:           src.IsActive,
			CreatedAt:          now,
			UpdatedAt:          now,
			CreatedBy:          op,
			UpdatedBy:          op,
		})
	}

	if len(batch) > 0 {
		if err := tx.CreateInBatches(&batch, cloneBatchSize).Error; err != nil {
			return res, fmt.Errorf("gagal menyalin komponen tarif: %w", err)
		}
		res.Copied = len(batch)
	}
	return res, nil
}

func loadIDCodeMaps(tx *gorm.DB, table, sourceSiteID, targetSiteID string) (map[string]string, map[string]string, error) {
	var srcRows []struct {
		ID   string `gorm:"column:id"`
		Code string `gorm:"column:code"`
	}
	if err := tx.Table(table).
		Select("id, code").
		Where("site_id = ? AND deleted_at IS NULL", sourceSiteID).
		Scan(&srcRows).Error; err != nil {
		return nil, nil, fmt.Errorf("gagal membaca %s sumber: %w", table, err)
	}
	var dstRows []struct {
		ID   string `gorm:"column:id"`
		Code string `gorm:"column:code"`
	}
	if err := tx.Table(table).
		Select("id, code").
		Where("site_id = ? AND deleted_at IS NULL", targetSiteID).
		Scan(&dstRows).Error; err != nil {
		return nil, nil, fmt.Errorf("gagal membaca %s tujuan: %w", table, err)
	}

	srcIDToCode := make(map[string]string, len(srcRows))
	for _, r := range srcRows {
		srcIDToCode[r.ID] = r.Code
	}
	dstCodeToID := make(map[string]string, len(dstRows))
	for _, r := range dstRows {
		dstCodeToID[r.Code] = r.ID
	}
	return srcIDToCode, dstCodeToID, nil
}

func toStringSet(items []string) map[string]bool {
	s := make(map[string]bool, len(items))
	for _, it := range items {
		s[it] = true
	}
	return s
}
