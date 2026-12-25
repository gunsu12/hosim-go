package seeder

import (
	"fmt"
	"log"

	"hosim-go/internal/accounting/account"
	"hosim-go/internal/auth"
	"hosim-go/internal/catalog/item"
	"hosim-go/internal/finance/customer"
	"hosim-go/internal/organization/site"
	"hosim-go/internal/organization/storage"
	"hosim-go/internal/practitioner"

	"gorm.io/gorm"
)

// RunAll menjalankan seluruh seeder esensial dengan urutan Multi-Site:
// site -> auth (RBAC) -> customer -> referensi SatuSehat -> practitioner -> catalog -> accounting COA -> storage
func RunAll(db *gorm.DB) error {
	log.Println("[SEEDER] Memulai proses seeding database...")

	if err := RunSite(db); err != nil {
		return fmt.Errorf("seeder site gagal: %w", err)
	}

	if err := RunRBAC(db); err != nil {
		return fmt.Errorf("seeder RBAC gagal: %w", err)
	}

	if err := RunCustomer(db); err != nil {
		return fmt.Errorf("seeder customer gagal: %w", err)
	}

	if err := RunSatuSehatReferences(db); err != nil {
		return fmt.Errorf("seeder referensi SatuSehat gagal: %w", err)
	}

	if err := RunPractitioners(db); err != nil {
		return fmt.Errorf("seeder practitioner gagal: %w", err)
	}

	if err := RunCatalog(db); err != nil {
		return fmt.Errorf("seeder catalog gagal: %w", err)
	}

	if err := RunAccountingCOA(db); err != nil {
		return fmt.Errorf("seeder accounting COA gagal: %w", err)
	}

	if err := RunStorages(db); err != nil {
		return fmt.Errorf("seeder storage/gudang gagal: %w", err)
	}

	log.Println("[SEEDER] Seluruh data seeder berhasil diinisialisasi.")
	return nil
}

// RunSite menginisialisasi site default (RS01) secara idempoten.
func RunSite(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Site default (RS01)...")
	_, err := site.SeedDefaultSite(db)
	return err
}

// RunRBAC menginisialisasi permissions, roles, mapping role-permission, dan superadmin
func RunRBAC(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Roles, Permissions & Default Admin...")
	return auth.SeedRBAC(db)
}

// RunSatuSehatReferences menginisialisasi data master Profesi dan Spesialisasi standar SatuSehat
func RunSatuSehatReferences(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Profesi & Spesialisasi (SatuSehat)...")
	return practitioner.SeedProfessionsAndSpecialties(db)
}

// RunPractitioners menginisialisasi contoh data dokter spesialis default
func RunPractitioners(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Tenaga Medis (Dokter)...")
	return practitioner.SeedDefaultPractitioner(db)
}

// RunCatalog menginisialisasi master kategori item, lini produk persediaan, dan item katalog (obat, barang umum, tarif)
func RunCatalog(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Master Katalog (Categories, Product Lines & Items)...")
	return item.SeedCatalogMasterData(db)
}

// RunCatalogItems menginisialisasi seluruh item katalog (obat, barang umum, dan tarif layanan)
func RunCatalogItems(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Item Katalog (Obat, Barang Umum & Tarif)...")
	return item.SeedCatalogItems(db)
}

// RunCatalogMedications menginisialisasi data master item obat (MEDICATION)
func RunCatalogMedications(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Item Obat (MEDICATION)...")
	return item.SeedMedicationItems(db)
}

// RunCatalogGenerals menginisialisasi data master item barang umum / BMHP (GENERAL)
func RunCatalogGenerals(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Item Barang Umum (GENERAL)...")
	return item.SeedGeneralItems(db)
}

// RunCatalogTariffs menginisialisasi data master item tarif layanan (TARIFF)
func RunCatalogTariffs(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Item Tarif Layanan (TARIFF)...")
	return item.SeedTariffItems(db)
}

// RunAccountingCOA menginisialisasi bagan akun (Chart of Accounts) standar rumah sakit
func RunAccountingCOA(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Bagan Akun Lengkap (Chart of Accounts)...")
	return account.SeedChartOfAccounts(db)
}

// RunCustomer menginisialisasi master kategori penjamin dan penjamin sistem immutable (Personal, KITAS, Pasport/Asing)
func RunCustomer(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Debitur & Penjamin (Customer & Customer Types)...")
	return customer.SeedDefaultImmutableCustomers(db)
}

// RunAccountingHeadAccounts menginisialisasi khusus akun kepala / induk (Header Accounts)
func RunAccountingHeadAccounts(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Akun Kepala / Induk (Chart of Accounts)...")
	return account.SeedHeadAccounts(db)
}

// RunFamilyCOA menginisialisasi bagan akun keuangan keluarga (Family COA)
func RunFamilyCOA(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Bagan Akun Keuangan Keluarga...")
	return account.SeedFamilyChartOfAccounts(db)
}

// RunStorages menginisialisasi gudang utama, depo farmasi, dan storage unit layanan aktif
func RunStorages(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Gudang Utama, Depo & Storage Unit Layanan...")
	return storage.SeedStorages(db)
}
