package site

import (
	"errors"
	"log"
	"time"

	"gorm.io/gorm"
)

// SeedDefaultSite memastikan site default RS01 tersedia di database secara idempoten.
func SeedDefaultSite(db *gorm.DB) (*Site, error) {
	if db == nil {
		return nil, errors.New("koneksi database tidak boleh nil")
	}

	var existing Site
	err := db.Where("is_default = ? AND deleted_at IS NULL", true).First(&existing).Error
	if err == nil {
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// Fallback jika RS01 sudah ada tetapi belum bertanda default
	err = db.Where("code = ? AND deleted_at IS NULL", DefaultSiteCode).First(&existing).Error
	if err == nil {
		if err := db.Model(&existing).Updates(map[string]any{
			"is_default": true,
			"is_active":  true,
			"updated_at": time.Now().UTC(),
			"updated_by": "SEEDER",
		}).Error; err != nil {
			return nil, err
		}
		existing.IsDefault = true
		existing.IsActive = true
		return &existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	now := time.Now().UTC()
	def := Site{
		ID:            DefaultSiteID,
		Code:          DefaultSiteCode,
		Name:          "Rumah Sakit Utama (Default)",
		SiteType:      SiteTypeRSU,
		HospitalClass: HospitalClassC,
		Timezone:      DefaultTimezone,
		IsDefault:     true,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedBy:     "SEEDER",
		UpdatedBy:     "SEEDER",
	}

	if err := db.Create(&def).Error; err != nil {
		return nil, err
	}
	log.Printf("[SEEDER] Default site '%s' (%s) berhasil dibuat.", def.Code, def.Name)
	return &def, nil
}

// ResolveDefaultSiteID mengembalikan ID site default aktif (membuatnya bila belum ada).
func ResolveDefaultSiteID(db *gorm.DB) (string, error) {
	def, err := SeedDefaultSite(db)
	if err != nil {
		return "", err
	}
	return def.ID, nil
}
