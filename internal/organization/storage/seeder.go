package storage

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"hosim-go/pkg/enums"

	"gorm.io/gorm"
)

const (
	// CentralMedicalStorageName adalah nama gudang sentral medis bawaan.
	CentralMedicalStorageName = "Gudang Utama Medis"
	// CentralNonMedicalStorageName adalah nama gudang sentral non-medis bawaan.
	CentralNonMedicalStorageName = "Gudang Utama Non Medis"
	// DepoOutpatientStorageName adalah nama depo farmasi rawat jalan bawaan.
	DepoOutpatientStorageName = "Depo Farmasi Rawat Jalan"
	// DepoInpatientStorageName adalah nama depo farmasi rawat inap bawaan.
	DepoInpatientStorageName = "Depo Farmasi Rawat Inap"
	// VirtualTransitStorageName adalah nama lokasi virtual transit untuk distribusi stok antar-gudang.
	VirtualTransitStorageName = "Lokasi Virtual Transit Distribusi"

	maxStorageTextLen = 150
)

type serviceUnitSeedRow struct {
	ID              string                `gorm:"column:id"`
	Code            string                `gorm:"column:code"`
	Name            string                `gorm:"column:name"`
	DepartementID   *string               `gorm:"column:departement_id"`
	DepartementType enums.DepartementType `gorm:"column:departement_type"`
	Address         *string               `gorm:"column:address"`
	Type            enums.ServiceUnitType `gorm:"column:type"`
	StorageID       *string               `gorm:"column:storage_id"`
	ActiveStorageID *string               `gorm:"column:active_storage_id"`
}

// SeedStorages menginisialisasi data master gudang utama, depo farmasi, serta
// storage untuk setiap unit layanan aktif pada site default secara idempoten.
func SeedStorages(db *gorm.DB) error {
	if db == nil {
		return errors.New("koneksi database tidak boleh nil")
	}

	var siteRow struct {
		ID string `gorm:"column:id"`
	}
	if err := db.Table("sites").Select("id").Where("is_default = ? AND deleted_at IS NULL", true).Order("created_at ASC").Limit(1).Scan(&siteRow).Error; err != nil {
		return fmt.Errorf("gagal menemukan site default: %w", err)
	}
	if siteRow.ID == "" {
		return errors.New("site default belum tersedia; jalankan migrasi/seeder site terlebih dahulu")
	}
	return SeedStoragesForSite(db, siteRow.ID)
}

// SeedVirtualTransitStorageForSite memastikan tepat 1 lokasi virtual transit tersedia untuk siteID.
// Aman dipanggil di dalam transaksi pembuatan site baru.
func SeedVirtualTransitStorageForSite(tx *gorm.DB, siteID string, operator string) (*Storage, bool, error) {
	if tx == nil {
		return nil, false, errors.New("koneksi database tidak boleh nil")
	}
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return nil, false, errors.New("site_id wajib diisi")
	}
	op := strings.TrimSpace(operator)
	if op == "" {
		op = "SYSTEM"
	}

	var existing Storage
	err := tx.Where("site_id = ? AND is_virtual_storage = ? AND deleted_at IS NULL", siteID, true).First(&existing).Error
	if err == nil {
		return &existing, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}

	st := &Storage{
		SiteID:           siteID,
		Name:             VirtualTransitStorageName,
		Type:             enums.StorageTypeVirtual,
		IsVirtualStorage: true,
		Capacity:         0,
		Location:         "Virtual In-Transit (Distribusi Antar-Gudang & Unit)",
		CreatedBy:        op,
		UpdatedBy:        op,
	}
	if err := tx.Create(st).Error; err != nil {
		return nil, false, err
	}
	return st, true, nil
}

// SeedStoragesForSite menginisialisasi data master gudang utama, depo farmasi, virtual transit,
// dan storage unit layanan untuk satu site secara idempoten.
func SeedStoragesForSite(db *gorm.DB, siteID string) error {
	if db == nil {
		return errors.New("koneksi database tidak boleh nil")
	}
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return errors.New("site_id wajib diisi")
	}

	return db.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector != nil && tx.Dialector.Name() == "postgres" {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(78014201)").Error; err != nil {
				return fmt.Errorf("gagal memperoleh advisory lock storage seeder: %w", err)
			}
		}

		coreSpecs := []Storage{
			{
				SiteID:   siteID,
				Name:     CentralMedicalStorageName,
				Type:     enums.StorageTypeCentral,
				Capacity: 10000,
				Location: "Gedung Logistik Medis / Farmasi Lt. 1",
			},
			{
				SiteID:   siteID,
				Name:     CentralNonMedicalStorageName,
				Type:     enums.StorageTypeCentral,
				Capacity: 10000,
				Location: "Gedung Logistik Umum Lt. 1",
			},
		}

		centralCreated := 0
		centralExisting := 0

		gudangMedis, created, err := ensureStorage(tx, coreSpecs[0])
		if err != nil {
			return fmt.Errorf("gagal seeding %s: %w", CentralMedicalStorageName, err)
		}
		if created {
			centralCreated++
		} else {
			centralExisting++
		}

		gudangNonMedis, created, err := ensureStorage(tx, coreSpecs[1])
		if err != nil {
			return fmt.Errorf("gagal seeding %s: %w", CentralNonMedicalStorageName, err)
		}
		if created {
			centralCreated++
		} else {
			centralExisting++
		}

		depoSpecs := []Storage{
			{
				SiteID:          siteID,
				Name:            DepoOutpatientStorageName,
				Type:            enums.StorageTypeDepo,
				Capacity:        3000,
				StorageParentID: &gudangMedis.ID,
				Location:        "Instalasi Farmasi Rawat Jalan Lt. 1",
			},
			{
				SiteID:          siteID,
				Name:            DepoInpatientStorageName,
				Type:            enums.StorageTypeDepo,
				Capacity:        3000,
				StorageParentID: &gudangMedis.ID,
				Location:        "Instalasi Farmasi Rawat Inap Lt. 1",
			},
		}

		depoCreated := 0
		depoExisting := 0

		depoRajal, created, err := ensureStorage(tx, depoSpecs[0])
		if err != nil {
			return fmt.Errorf("gagal seeding %s: %w", DepoOutpatientStorageName, err)
		}
		if created {
			depoCreated++
		} else {
			depoExisting++
		}

		depoRanap, created, err := ensureStorage(tx, depoSpecs[1])
		if err != nil {
			return fmt.Errorf("gagal seeding %s: %w", DepoInpatientStorageName, err)
		}
		if created {
			depoCreated++
		} else {
			depoExisting++
		}

		virtualCreated := 0
		virtualExisting := 0
		if _, vCreated, err := SeedVirtualTransitStorageForSite(tx, siteID, "SYSTEM"); err != nil {
			return fmt.Errorf("gagal seeding %s: %w", VirtualTransitStorageName, err)
		} else if vCreated {
			virtualCreated++
		} else {
			virtualExisting++
		}

		var units []serviceUnitSeedRow
		if err := tx.Table("service_units su").
			Select("su.id, su.code, su.name, su.departement_id, d.departement_type, su.address, su.type, su.storage_id, st.id AS active_storage_id").
			Joins("LEFT JOIN departements d ON d.id = su.departement_id AND d.site_id = su.site_id AND d.deleted_at IS NULL").
			Joins("LEFT JOIN storages st ON st.id = su.storage_id AND st.site_id = su.site_id AND st.deleted_at IS NULL").
			Where("su.site_id = ? AND su.deleted_at IS NULL", siteID).
			Order("su.name ASC, su.code ASC").
			Scan(&units).Error; err != nil {
			return fmt.Errorf("gagal membaca daftar unit layanan aktif: %w", err)
		}

		usedStorageIDs := make(map[string]bool, len(units))
		for _, u := range units {
			if u.ActiveStorageID != nil && *u.ActiveStorageID != "" {
				usedStorageIDs[*u.ActiveStorageID] = true
			}
		}

		unitStorageCreated := 0
		unitStorageExisting := 0
		unitLinked := 0
		unitSkipped := 0

		for _, u := range units {
			if u.ActiveStorageID != nil && *u.ActiveStorageID != "" {
				unitSkipped++
				continue
			}

			parentID := resolveServiceUnitParentID(
				u.Type,
				u.DepartementType,
				gudangMedis.ID,
				gudangNonMedis.ID,
				depoRajal.ID,
				depoRanap.ID,
			)
			location := buildServiceUnitStorageLocation(u.Name, u.Address)
			storageName := buildServiceUnitStorageName(u.Name, "")

			var existingByName Storage
			lookupErr := tx.Where("site_id = ? AND name = ? AND type = ?", siteID, storageName, enums.StorageTypeCabinet).First(&existingByName).Error
			if lookupErr == nil && usedStorageIDs[existingByName.ID] {
				suffix := strings.TrimSpace(u.Code)
				if suffix == "" {
					if len(u.ID) > 8 {
						suffix = u.ID[:8]
					} else {
						suffix = u.ID
					}
				}
				storageName = buildServiceUnitStorageName(u.Name, suffix)
			} else if lookupErr != nil && !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
				return fmt.Errorf("gagal memeriksa storage unit layanan %s: %w", u.Name, lookupErr)
			}

			st, stCreated, err := ensureStorage(tx, Storage{
				SiteID:          siteID,
				DepartementID:   u.DepartementID,
				Name:            storageName,
				Type:            enums.StorageTypeCabinet,
				Capacity:        500,
				StorageParentID: &parentID,
				Location:        location,
			})
			if err != nil {
				return fmt.Errorf("gagal menyiapkan storage untuk unit layanan %s: %w", u.Name, err)
			}

			if stCreated {
				unitStorageCreated++
			} else {
				unitStorageExisting++
			}

			usedStorageIDs[st.ID] = true

			if err := tx.Table("service_units").
				Where("id = ? AND site_id = ? AND deleted_at IS NULL", u.ID, siteID).
				Updates(map[string]any{
					"storage_id": st.ID,
					"updated_at": time.Now().UTC(),
					"updated_by": "SYSTEM",
				}).Error; err != nil {
				return fmt.Errorf("gagal menautkan storage ke unit layanan %s: %w", u.Name, err)
			}
			unitLinked++
		}

		log.Printf(
			"[SEEDER][STORAGE][site=%s] Gudang Utama (baru: %d, existing: %d) | Depo (baru: %d, existing: %d) | Virtual Transit (baru: %d, existing: %d) | Unit Layanan (storage baru: %d, existing: %d, ditautkan: %d, sudah memiliki storage: %d)",
			siteID,
			centralCreated,
			centralExisting,
			depoCreated,
			depoExisting,
			virtualCreated,
			virtualExisting,
			unitStorageCreated,
			unitStorageExisting,
			unitLinked,
			unitSkipped,
		)

		return nil
	})
}

func ensureStorage(tx *gorm.DB, spec Storage) (*Storage, bool, error) {
	var existing Storage
	err := tx.Where("site_id = ? AND name = ? AND type = ?", spec.SiteID, spec.Name, spec.Type).First(&existing).Error
	if err == nil {
		updates := make(map[string]any)
		if existing.StorageParentID == nil && spec.StorageParentID != nil {
			updates["storage_parent_id"] = *spec.StorageParentID
			existing.StorageParentID = spec.StorageParentID
		}
		if existing.DepartementID == nil && spec.DepartementID != nil {
			updates["departement_id"] = *spec.DepartementID
			existing.DepartementID = spec.DepartementID
		}
		if spec.IsVirtualStorage && !existing.IsVirtualStorage {
			updates["is_virtual_storage"] = true
			existing.IsVirtualStorage = true
		}
		if len(updates) > 0 {
			updates["updated_at"] = time.Now().UTC()
			updates["updated_by"] = "SYSTEM"
			if err := tx.Model(&existing).Updates(updates).Error; err != nil {
				return nil, false, err
			}
		}
		return &existing, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}

	spec.CreatedBy = "SYSTEM"
	spec.UpdatedBy = "SYSTEM"
	if err := tx.Create(&spec).Error; err != nil {
		return nil, false, err
	}
	return &spec, true, nil
}

func resolveServiceUnitParentID(
	unitType enums.ServiceUnitType,
	deptType enums.DepartementType,
	centralMedicalID string,
	centralNonMedicalID string,
	depoOutpatientID string,
	depoInpatientID string,
) string {
	if unitType == enums.ServiceUnitNonMedical {
		return centralNonMedicalID
	}
	switch deptType {
	case enums.DepartementTypeInpatient:
		return depoInpatientID
	case enums.DepartementTypeOutpatient:
		return depoOutpatientID
	default:
		return centralMedicalID
	}
}

func buildServiceUnitStorageName(unitName, unitCode string) string {
	trimmedName := strings.TrimSpace(unitName)
	base := trimmedName
	if !strings.HasPrefix(strings.ToLower(trimmedName), "storage ") {
		base = "Storage " + trimmedName
	}

	trimmedCode := strings.TrimSpace(unitCode)
	if trimmedCode != "" {
		suffix := " (" + trimmedCode + ")"
		maxBaseLen := maxStorageTextLen - utf8.RuneCountInString(suffix)
		if maxBaseLen > 0 {
			base = truncateRunes(base, maxBaseLen)
		}
		return truncateRunes(base+suffix, maxStorageTextLen)
	}

	return truncateRunes(base, maxStorageTextLen)
}

func buildServiceUnitStorageLocation(unitName string, address *string) string {
	if address != nil {
		if trimmed := strings.TrimSpace(*address); trimmed != "" {
			return truncateRunes(trimmed, maxStorageTextLen)
		}
	}
	return truncateRunes("Unit Layanan "+strings.TrimSpace(unitName), maxStorageTextLen)
}

func truncateRunes(s string, maxLen int) string {
	if maxLen <= 0 || utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxLen])
}
