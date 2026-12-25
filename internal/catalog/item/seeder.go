package item

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"uuid"

	"hosim-go/pkg/enums"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func strPtr(s string) *string {
	return &s
}

func isLegacyDottedCOA(val *string) bool {
	return val != nil && strings.Contains(*val, ".")
}

// DefaultItemCategories memuat data referensi kategori item standar rumah sakit
var DefaultItemCategories = []ItemCategory{
	// MEDICATION
	{
		Code:            "CAT-MED-PATEN",
		Name:            "Obat Paten & Resep",
		ItemType:        enums.ItemTypeMedication,
		IncomeCOACode:   strPtr("4201"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},
	{
		Code:            "CAT-MED-GENERIK",
		Name:            "Obat Generik",
		ItemType:        enums.ItemTypeMedication,
		IncomeCOACode:   strPtr("4201"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},
	{
		Code:            "CAT-MED-OTC",
		Name:            "Obat Bebas & OTC (Over The Counter)",
		ItemType:        enums.ItemTypeMedication,
		IncomeCOACode:   strPtr("4201"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},
	{
		Code:            "CAT-MED-KRONIS",
		Name:            "Obat Kronis & PRB (Program Rujuk Balik)",
		ItemType:        enums.ItemTypeMedication,
		IncomeCOACode:   strPtr("4201"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},

	// GENERAL (BMHP, Linen, Logistik)
	{
		Code:            "CAT-GEN-BMHP-MEDIS",
		Name:            "Bahan Medis Habis Pakai (BMHP) Bedah & Rawat",
		ItemType:        enums.ItemTypeGeneral,
		IncomeCOACode:   strPtr("4202"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},
	{
		Code:            "CAT-GEN-LINEN-CSSD",
		Name:            "Linen Steril & Instrumen CSSD",
		ItemType:        enums.ItemTypeGeneral,
		IncomeCOACode:   strPtr("4202"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},
	{
		Code:            "CAT-GEN-LOGISTIK",
		Name:            "Logistik Umum, ATK & Kebersihan",
		ItemType:        enums.ItemTypeGeneral,
		IncomeCOACode:   strPtr("4202"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},

	// ASSET (Alat Modal / Alkes)
	{
		Code:            "CAT-AST-MEDIS",
		Name:            "Alat Kesehatan & Modal Medis",
		ItemType:        enums.ItemTypeAsset,
		IncomeCOACode:   strPtr("4301"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},
	{
		Code:            "CAT-AST-NONMEDIS",
		Name:            "Aset Tetap & Peralatan Non-Medis",
		ItemType:        enums.ItemTypeAsset,
		IncomeCOACode:   strPtr("4301"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},

	// TARIFF (Layanan & Tindakan Jasa Pasien)
	{
		Code:            "CAT-TAR-ADM",
		Name:            "Administrasi Pendaftaran & Rekam Medis",
		ItemType:        enums.ItemTypeTariff,
		IncomeCOACode:   strPtr("4101"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},
	{
		Code:            "CAT-TAR-POLI",
		Name:            "Konsultasi & Pemeriksaan Poliklinik Rawat Jalan",
		ItemType:        enums.ItemTypeTariff,
		IncomeCOACode:   strPtr("4102"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},
	{
		Code:            "CAT-TAR-RANAP",
		Name:            "Akomodasi & Sewa Kamar Rawat Inap",
		ItemType:        enums.ItemTypeTariff,
		IncomeCOACode:   strPtr("4101"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},
	{
		Code:            "CAT-TAR-TINDAKAN",
		Name:            "Jasa Tindakan Medis & Keperawatan (OK/IGD)",
		ItemType:        enums.ItemTypeTariff,
		IncomeCOACode:   strPtr("4103"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},
	{
		Code:            "CAT-TAR-PENUNJANG",
		Name:            "Pemeriksaan Penunjang (Laboratorium & Radiologi)",
		ItemType:        enums.ItemTypeTariff,
		IncomeCOACode:   strPtr("4104"),
		DiscountCOACode: strPtr("4209"),
		SalesTaxCOACode: strPtr("2151"),
		IsActive:        true,
	},
}

// DefaultItemProductLines memuat data referensi lini produk persediaan standar rumah sakit
var DefaultItemProductLines = []ItemProductLine{
	{
		Code:                    "PL-OBAT-FARMASI",
		Name:                    "Persediaan Obat Paten & Generik Farmasi",
		InventoryCOACode:        strPtr("1131"),
		CogsCOACode:             strPtr("5100"),
		PurchaseDiscountCOACode: strPtr("5109"),
		PurchaseTaxCOACode:      strPtr("1151"),
		IsActive:                true,
	},
	{
		Code:                    "PL-BMHP-MEDIS",
		Name:                    "Persediaan Bahan Medis Habis Pakai (BMHP)",
		InventoryCOACode:        strPtr("1132"),
		CogsCOACode:             strPtr("5100"),
		PurchaseDiscountCOACode: strPtr("5109"),
		PurchaseTaxCOACode:      strPtr("1151"),
		IsActive:                true,
	},
	{
		Code:                    "PL-LOGISTIK-UMUM",
		Name:                    "Persediaan Logistik Umum & ATK",
		InventoryCOACode:        strPtr("1133"),
		CogsCOACode:             strPtr("5100"),
		PurchaseDiscountCOACode: strPtr("5109"),
		PurchaseTaxCOACode:      strPtr("1151"),
		IsActive:                true,
	},
	{
		Code:                    "PL-GIZI-DAPUR",
		Name:                    "Persediaan Bahan Makanan & Gizi",
		InventoryCOACode:        strPtr("1134"),
		CogsCOACode:             strPtr("5100"),
		PurchaseDiscountCOACode: strPtr("5109"),
		PurchaseTaxCOACode:      strPtr("1151"),
		IsActive:                true,
	},
	{
		Code:                            "PL-ASET-MEDIS",
		Name:                            "Aset Tetap Peralatan Medis & Alkes Modal",
		InventoryCOACode:                strPtr("1210"),
		CogsCOACode:                     strPtr("5410"),
		AssetCOACode:                    strPtr("1210"),
		AssetAccumulationCOACode:        strPtr("1219"),
		AssetDepreciationExpenseCOACode: strPtr("5410"),
		IsActive:                        true,
	},
	{
		Code:                            "PL-ASET-NONMEDIS",
		Name:                            "Aset Tetap Peralatan Non-Medis & Kantor",
		InventoryCOACode:                strPtr("1220"),
		CogsCOACode:                     strPtr("5410"),
		AssetCOACode:                    strPtr("1220"),
		AssetAccumulationCOACode:        strPtr("1229"),
		AssetDepreciationExpenseCOACode: strPtr("5410"),
		IsActive:                        true,
	},
}

func resolveDefaultSiteID(db *gorm.DB) (string, error) {
	if db == nil {
		return "", errors.New("koneksi database tidak boleh nil")
	}
	var row struct {
		ID string `gorm:"column:id"`
	}
	if err := db.Table("sites").
		Select("id").
		Where("is_default = ? AND deleted_at IS NULL", true).
		Order("created_at ASC").
		Limit(1).
		Scan(&row).Error; err != nil {
		return "", fmt.Errorf("gagal mencari site default: %w", err)
	}
	if row.ID == "" {
		return "", errors.New("site default belum tersedia; jalankan migrasi/seeder site terlebih dahulu")
	}
	return row.ID, nil
}

// SeedItemCategories mengisi data master kategori item pada site default secara idempoten
func SeedItemCategories(db *gorm.DB) error {
	siteID, err := resolveDefaultSiteID(db)
	if err != nil {
		return err
	}
	return SeedItemCategoriesForSite(db, siteID)
}

// SeedItemCategoriesForSite mengisi data master kategori item untuk satu site secara idempoten
func SeedItemCategoriesForSite(db *gorm.DB, siteID string) error {
	if db == nil {
		return errors.New("koneksi database tidak boleh nil")
	}
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return errors.New("site_id wajib diisi")
	}

	log.Printf("[SEEDER] Memeriksa & melakukan seeding master Kategori Item (site=%s)...", siteID)
	now := time.Now().UTC()

	for _, cat := range DefaultItemCategories {
		var existing ItemCategory
		err := db.Where("site_id = ? AND code = ?", siteID, cat.Code).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			cat.ID = uuid.NewV7().String()
			cat.SiteID = siteID
			cat.CreatedBy = catalogSeederActor
			cat.UpdatedBy = catalogSeederActor
			cat.CreatedAt = now
			cat.UpdatedAt = now
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&cat).Error; err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("gagal memeriksa kategori item %s: %w", cat.Code, err)
		}

		// Auto-repair hanya kolom COA yang masih menggunakan format legacy bertitik (mis. 410.02.001).
		updates := make(map[string]any)
		if isLegacyDottedCOA(existing.IncomeCOACode) && cat.IncomeCOACode != nil {
			updates["income_coa_code"] = *cat.IncomeCOACode
		}
		if isLegacyDottedCOA(existing.DiscountCOACode) && cat.DiscountCOACode != nil {
			updates["discount_coa_code"] = *cat.DiscountCOACode
		}
		if isLegacyDottedCOA(existing.SalesTaxCOACode) && cat.SalesTaxCOACode != nil {
			updates["sales_tax_coa_code"] = *cat.SalesTaxCOACode
		}
		if len(updates) > 0 {
			updates["updated_at"] = now
			updates["updated_by"] = catalogSeederActor
			if err := db.Model(&ItemCategory{}).Where("site_id = ? AND id = ?", siteID, existing.ID).Updates(updates).Error; err != nil {
				return fmt.Errorf("gagal memperbarui COA legacy kategori item %s: %w", cat.Code, err)
			}
		}
	}

	log.Println("[SEEDER] Seeding master Kategori Item berhasil.")
	return nil
}

// SeedItemProductLines mengisi data master lini produk persediaan pada site default secara idempoten
func SeedItemProductLines(db *gorm.DB) error {
	siteID, err := resolveDefaultSiteID(db)
	if err != nil {
		return err
	}
	return SeedItemProductLinesForSite(db, siteID)
}

// SeedItemProductLinesForSite mengisi data master lini produk persediaan untuk satu site secara idempoten
func SeedItemProductLinesForSite(db *gorm.DB, siteID string) error {
	if db == nil {
		return errors.New("koneksi database tidak boleh nil")
	}
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return errors.New("site_id wajib diisi")
	}

	log.Printf("[SEEDER] Memeriksa & melakukan seeding master Lini Produk Item (site=%s)...", siteID)
	now := time.Now().UTC()

	for _, pl := range DefaultItemProductLines {
		var existing ItemProductLine
		err := db.Where("site_id = ? AND code = ?", siteID, pl.Code).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			pl.ID = uuid.NewV7().String()
			pl.SiteID = siteID
			pl.CreatedBy = catalogSeederActor
			pl.UpdatedBy = catalogSeederActor
			pl.CreatedAt = now
			pl.UpdatedAt = now
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&pl).Error; err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("gagal memeriksa lini produk item %s: %w", pl.Code, err)
		}

		// Auto-repair hanya kolom COA yang masih menggunakan format legacy bertitik (mis. 114.01.001).
		updates := make(map[string]any)
		if isLegacyDottedCOA(existing.InventoryCOACode) && pl.InventoryCOACode != nil {
			updates["inventory_coa_code"] = *pl.InventoryCOACode
		}
		if isLegacyDottedCOA(existing.CogsCOACode) && pl.CogsCOACode != nil {
			updates["cogs_coa_code"] = *pl.CogsCOACode
		}
		if isLegacyDottedCOA(existing.PurchaseDiscountCOACode) && pl.PurchaseDiscountCOACode != nil {
			updates["purchase_discount_coa_code"] = *pl.PurchaseDiscountCOACode
		}
		if isLegacyDottedCOA(existing.PurchaseTaxCOACode) && pl.PurchaseTaxCOACode != nil {
			updates["purchase_tax_coa_code"] = *pl.PurchaseTaxCOACode
		}
		if isLegacyDottedCOA(existing.AssetCOACode) && pl.AssetCOACode != nil {
			updates["asset_coa_code"] = *pl.AssetCOACode
		}
		if isLegacyDottedCOA(existing.AssetAccumulationCOACode) && pl.AssetAccumulationCOACode != nil {
			updates["asset_accumulation_coa_code"] = *pl.AssetAccumulationCOACode
		}
		if isLegacyDottedCOA(existing.AssetDepreciationExpenseCOACode) && pl.AssetDepreciationExpenseCOACode != nil {
			updates["asset_depreciation_expense_coa_code"] = *pl.AssetDepreciationExpenseCOACode
		}
		if len(updates) > 0 {
			updates["updated_at"] = now
			updates["updated_by"] = catalogSeederActor
			if err := db.Model(&ItemProductLine{}).Where("site_id = ? AND id = ?", siteID, existing.ID).Updates(updates).Error; err != nil {
				return fmt.Errorf("gagal memperbarui COA legacy lini produk item %s: %w", pl.Code, err)
			}
		}
	}

	log.Println("[SEEDER] Seeding master Lini Produk Item berhasil.")
	return nil
}

// SeedCatalogMasterData menjalankan seluruh seeder untuk master kategori, lini produk, dan item katalog pada site default
func SeedCatalogMasterData(db *gorm.DB) error {
	siteID, err := resolveDefaultSiteID(db)
	if err != nil {
		return err
	}
	return SeedCatalogMasterDataForSite(db, siteID)
}

// SeedCatalogMasterDataForSite menjalankan seluruh seeder untuk master kategori, lini produk, dan item katalog untuk satu site
func SeedCatalogMasterDataForSite(db *gorm.DB, siteID string) error {
	if db == nil {
		return errors.New("koneksi database tidak boleh nil")
	}
	if err := SeedItemCategoriesForSite(db, siteID); err != nil {
		return err
	}
	if err := SeedItemProductLinesForSite(db, siteID); err != nil {
		return err
	}
	return seedAllItemsForSite(db, siteID)
}
