package seeder

import (
	"fmt"
	"log"

	"hosim-go/internal/accounting/account"
	"hosim-go/internal/auth"
	"hosim-go/internal/catalog/item"
	"hosim-go/internal/finance/customer"
	"hosim-go/internal/organization/storage"
	"hosim-go/internal/practitioner"

	"gorm.io/gorm"
)

// RunAll menjalankan seluruh seeder esensial (RBAC, Referensi SatuSehat, Tenaga Medis Default, Master Katalog, Master Customer, COA, Storage/Gudang)
func RunAll(db *gorm.DB) error {
	log.Println("[SEEDER] Memulai proses seeding database...")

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

// RunCatalog menginisialisasi master kategori item dan lini produk persediaan
func RunCatalog(db *gorm.DB) error {
	log.Println("[SEEDER] Menjalankan seeder Master Katalog (Categories & Product Lines)...")
	return item.SeedCatalogMasterData(db)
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
