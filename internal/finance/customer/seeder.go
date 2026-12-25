package customer

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"uuid"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DefaultCustomerTypes memuat referensi kategori/tipe penjamin rumah sakit standar
var DefaultCustomerTypes = []CustomerType{
	{
		Code: "PERSONAL",
		Name: "Pribadi / Perorangan / Umum",
	},
	{
		Code: "BPJS",
		Name: "Pemerintah / BPJS Kesehatan",
	},
	{
		Code: "ASURANSI",
		Name: "Asuransi Swasta Komersial",
	},
	{
		Code: "PERUSAHAAN",
		Name: "Perusahaan / Korporasi Rekanan",
	},
}

func resolveDefaultSiteID(db *gorm.DB) (string, error) {
	var row struct {
		ID string `gorm:"column:id"`
	}
	if err := db.Table("sites").Select("id").Where("is_default = ? AND deleted_at IS NULL", true).Order("created_at ASC").Limit(1).Scan(&row).Error; err != nil {
		return "", fmt.Errorf("gagal mencari site default: %w", err)
	}
	if row.ID == "" {
		return "", errors.New("site default belum tersedia; jalankan migrasi/seeder site terlebih dahulu")
	}
	return row.ID, nil
}

// SeedCustomerTypes mengisi master kategori/tipe penjamin pada site default secara idempoten.
func SeedCustomerTypes(db *gorm.DB) error {
	siteID, err := resolveDefaultSiteID(db)
	if err != nil {
		return err
	}
	return SeedCustomerTypesForSite(db, siteID, "system-seeder")
}

// SeedCustomerTypesForSite mengisi master kategori/tipe penjamin untuk satu site secara idempoten.
func SeedCustomerTypesForSite(db *gorm.DB, siteID string, operator string) error {
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return errors.New("site_id wajib diisi")
	}
	op := strings.TrimSpace(operator)
	if op == "" {
		op = "system-seeder"
	}

	log.Printf("[SEEDER] Memeriksa & melakukan seeding master Kategori Penjamin (site=%s)...", siteID)
	now := time.Now().UTC()

	for _, ct := range DefaultCustomerTypes {
		var count int64
		if err := db.Model(&CustomerType{}).Where("site_id = ? AND code = ?", siteID, ct.Code).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			ct.ID = uuid.NewV7().String()
			ct.SiteID = siteID
			ct.CreatedBy = op
			ct.UpdatedBy = op
			ct.CreatedAt = now
			ct.UpdatedAt = now
			if err := db.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "site_id"}, {Name: "code"}},
				DoNothing: true,
			}).Create(&ct).Error; err != nil {
				return err
			}
		}
	}

	log.Printf("[SEEDER] Seeding master Kategori Penjamin berhasil (site=%s).", siteID)
	return nil
}

// SeedDefaultImmutableCustomers menginisialisasi tipe penjamin dan customer immutable pada site default.
func SeedDefaultImmutableCustomers(db *gorm.DB) error {
	siteID, err := resolveDefaultSiteID(db)
	if err != nil {
		return err
	}
	return SeedDefaultImmutableCustomersForSite(db, siteID, "system-seeder")
}

// SeedDefaultImmutableCustomersForSite menginisialisasi tipe penjamin dan customer immutable untuk siteID.
// Aman dipanggil di dalam transaksi pembuatan site baru.
func SeedDefaultImmutableCustomersForSite(db *gorm.DB, siteID string, operator string) error {
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return errors.New("site_id wajib diisi")
	}
	op := strings.TrimSpace(operator)
	if op == "" {
		op = "system-seeder"
	}

	if err := SeedCustomerTypesForSite(db, siteID, op); err != nil {
		return err
	}

	log.Printf("[SEEDER] Memeriksa & melakukan seeding penjamin immutable (site=%s)...", siteID)

	var personalType CustomerType
	if err := db.Where("site_id = ? AND code = ?", siteID, "PERSONAL").First(&personalType).Error; err != nil {
		return err
	}

	falseVal := false
	trueVal := true
	descPersonal := "Penjamin untuk pasien umum / personal / bayar mandiri (out-of-pocket)."
	descKitas := "Penjamin untuk Warga Negara Asing (WNA) pemegang kartu izin tinggal terbatas/tetap (KITAS/KITAP)."
	descPassport := "Penjamin untuk Warga Negara Asing (WNA) wisatawan / pemegang paspor non-KITAS."

	immutableCustomers := []Customer{
		{
			SiteID:         siteID,
			Code:           "PERSONAL",
			Name:           "Pasien Personal / Umum (Pribadi)",
			CustomerTypeID: &personalType.ID,
			RequireCard:    &falseVal,
			Description:    &descPersonal,
			IsActive:       true,
			IsImmutable:    true,
		},
		{
			SiteID:         siteID,
			Code:           "KITAS",
			Name:           "Pasien WNA Pemegang KITAS / KITAP",
			CustomerTypeID: &personalType.ID,
			RequireCard:    &trueVal,
			Description:    &descKitas,
			IsActive:       true,
			IsImmutable:    true,
		},
		{
			SiteID:         siteID,
			Code:           "PASSPORT",
			Name:           "Pasien WNA Paspor / Asing (Turis)",
			CustomerTypeID: &personalType.ID,
			RequireCard:    &trueVal,
			Description:    &descPassport,
			IsActive:       true,
			IsImmutable:    true,
		},
	}

	now := time.Now().UTC()
	for _, cust := range immutableCustomers {
		var existing Customer
		err := db.Where("site_id = ? AND code = ?", siteID, cust.Code).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			cust.ID = uuid.NewV7().String()
			cust.SiteID = siteID
			cust.CreatedBy = op
			cust.UpdatedBy = op
			cust.CreatedAt = now
			cust.UpdatedAt = now
			if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&cust).Error; err != nil {
				return err
			}
			log.Printf("[SEEDER] Penjamin immutable '%s' (%s) berhasil dibuat untuk site %s.\n", cust.Code, cust.Name, siteID)
		} else if err == nil {
			updates := map[string]any{
				"is_immutable":     true,
				"customer_type_id": personalType.ID,
			}
			if err := db.Model(&existing).Updates(updates).Error; err != nil {
				return err
			}
		} else {
			return err
		}
	}

	log.Printf("[SEEDER] Seeding penjamin immutable berhasil (site=%s).", siteID)
	return nil
}
