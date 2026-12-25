package auth

import (
	"log"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DefaultPermissions memuat seluruh permission bawaan sistem
var DefaultPermissions = []Permission{
	// Master Site / Rumah Sakit (Multi-Site - khusus ADMIN)
	{Code: "site:read", Name: "Lihat Daftar Rumah Sakit / Site", Module: "Master Site & Organisasi"},
	{Code: "site:create", Name: "Tambah Rumah Sakit / Site", Module: "Master Site & Organisasi"},
	{Code: "site:update", Name: "Ubah Rumah Sakit / Site", Module: "Master Site & Organisasi"},
	{Code: "site:delete", Name: "Hapus Rumah Sakit / Site", Module: "Master Site & Organisasi"},
	{Code: "site:clone", Name: "Clone Setup Antar Site", Module: "Master Site & Organisasi"},

	// Departemen
	{Code: "department:read", Name: "Lihat Departemen", Module: "Master Departemen"},
	{Code: "department:create", Name: "Tambah Departemen", Module: "Master Departemen"},
	{Code: "department:update", Name: "Ubah Departemen", Module: "Master Departemen"},
	{Code: "department:delete", Name: "Hapus Departemen", Module: "Master Departemen"},

	// Ruangan
	{Code: "room:read", Name: "Lihat Ruangan", Module: "Master Ruangan"},
	{Code: "room:create", Name: "Tambah Ruangan", Module: "Master Ruangan"},
	{Code: "room:update", Name: "Ubah Ruangan", Module: "Master Ruangan"},
	{Code: "room:delete", Name: "Hapus Ruangan", Module: "Master Ruangan"},

	// Unit Layanan
	{Code: "service_unit:read", Name: "Lihat Unit Layanan", Module: "Master Unit Layanan"},
	{Code: "service_unit:create", Name: "Tambah Unit Layanan", Module: "Master Unit Layanan"},
	{Code: "service_unit:update", Name: "Ubah Unit Layanan", Module: "Master Unit Layanan"},
	{Code: "service_unit:delete", Name: "Hapus Unit Layanan", Module: "Master Unit Layanan"},

	// Customer / Penjamin
	{Code: "customer:read", Name: "Lihat Customer/Penjamin", Module: "Master Customer"},
	{Code: "customer:create", Name: "Tambah Customer/Penjamin", Module: "Master Customer"},
	{Code: "customer:update", Name: "Ubah Customer/Penjamin", Module: "Master Customer"},
	{Code: "customer:delete", Name: "Hapus Customer/Penjamin", Module: "Master Customer"},

	// Rujukan
	{Code: "referal:read", Name: "Lihat Rujukan", Module: "Master Rujukan"},
	{Code: "referal:create", Name: "Tambah Rujukan", Module: "Master Rujukan"},
	{Code: "referal:update", Name: "Ubah Rujukan", Module: "Master Rujukan"},
	{Code: "referal:delete", Name: "Hapus Rujukan", Module: "Master Rujukan"},

	// Kelas Tarif
	{Code: "tariff_class:read", Name: "Lihat Kelas Tarif", Module: "Master Kelas Tarif"},
	{Code: "tariff_class:create", Name: "Tambah Kelas Tarif", Module: "Master Kelas Tarif"},
	{Code: "tariff_class:update", Name: "Ubah Kelas Tarif", Module: "Master Kelas Tarif"},
	{Code: "tariff_class:delete", Name: "Hapus Kelas Tarif", Module: "Master Kelas Tarif"},

	// Komponen Tarif
	{Code: "tariff_component:read", Name: "Lihat Komponen Tarif", Module: "Master Komponen Tarif"},
	{Code: "tariff_component:create", Name: "Tambah Komponen Tarif", Module: "Master Komponen Tarif"},
	{Code: "tariff_component:update", Name: "Ubah Komponen Tarif", Module: "Master Komponen Tarif"},
	{Code: "tariff_component:delete", Name: "Hapus Komponen Tarif", Module: "Master Komponen Tarif"},

	// Buku Tarif (Price Plan)
	{Code: "price_plan:read", Name: "Lihat Buku Tarif", Module: "Buku Tarif"},
	{Code: "price_plan:create", Name: "Tambah Buku Tarif", Module: "Buku Tarif"},
	{Code: "price_plan:update", Name: "Ubah Buku Tarif", Module: "Buku Tarif"},
	{Code: "price_plan:delete", Name: "Hapus Buku Tarif", Module: "Buku Tarif"},
	{Code: "price_plan:submit", Name: "Ajukan Buku Tarif", Module: "Buku Tarif"},
	{Code: "price_plan:approve", Name: "Setujui Buku Tarif", Module: "Buku Tarif"},
	{Code: "price_plan:activate", Name: "Aktifkan Buku Tarif", Module: "Buku Tarif"},
	{Code: "price_plan:archive", Name: "Arsipkan Buku Tarif", Module: "Buku Tarif"},
	// Skema Harga & Penyesuaian Tarif PKS (Price Schema)
	{Code: "price_schema:read", Name: "Lihat Skema Harga", Module: "Skema Harga"},
	{Code: "price_schema:create", Name: "Tambah Skema Harga", Module: "Skema Harga"},
	{Code: "price_schema:update", Name: "Ubah Skema Harga", Module: "Skema Harga"},
	{Code: "price_schema:delete", Name: "Hapus Skema Harga", Module: "Skema Harga"},
	{Code: "price_schema:simulate", Name: "Simulasi Perhitungan Skema Tarif", Module: "Skema Harga"},

	// Akuntansi - Bagan Akun (Chart of Accounts)
	{Code: "accounting:read", Name: "Lihat Bagan Akun (COA)", Module: "Akuntansi"},
	{Code: "accounting:create", Name: "Tambah Bagan Akun (COA)", Module: "Akuntansi"},
	{Code: "accounting:update", Name: "Ubah Bagan Akun (COA)", Module: "Akuntansi"},
	{Code: "accounting:delete", Name: "Hapus Bagan Akun (COA)", Module: "Akuntansi"},
	{Code: "accounting:period:read", Name: "Lihat Periode Fiskal", Module: "Akuntansi"},
	{Code: "accounting:period:manage", Name: "Kelola & Kunci Periode Fiskal", Module: "Akuntansi"},
	{Code: "accounting:period:close", Name: "Tutup Buku Periode Fiskal", Module: "Akuntansi"},
	{Code: "accounting:journal:read", Name: "Lihat Jurnal Transaksi", Module: "Akuntansi"},
	{Code: "accounting:journal:create", Name: "Tambah Draf Jurnal", Module: "Akuntansi"},
	{Code: "accounting:journal:update", Name: "Ubah Draf Jurnal", Module: "Akuntansi"},
	{Code: "accounting:journal:delete", Name: "Hapus Draf Jurnal", Module: "Akuntansi"},
	{Code: "accounting:journal:post", Name: "Sahkan Jurnal (Posting)", Module: "Akuntansi"},
	{Code: "accounting:journal:reverse", Name: "Batalkan Jurnal (Reversal)", Module: "Akuntansi"},

	// Pasien
	{Code: "patient:read", Name: "Lihat Pasien", Module: "Master Pasien"},
	{Code: "patient:create", Name: "Tambah Pasien", Module: "Master Pasien"},
	{Code: "patient:update", Name: "Ubah Pasien", Module: "Master Pasien"},
	{Code: "patient:delete", Name: "Hapus Pasien", Module: "Master Pasien"},

	// Tenaga Medis
	{Code: "practitioner:read", Name: "Lihat Tenaga Medis", Module: "Master Tenaga Medis"},
	{Code: "practitioner:create", Name: "Tambah Tenaga Medis", Module: "Master Tenaga Medis"},
	{Code: "practitioner:update", Name: "Ubah Tenaga Medis", Module: "Master Tenaga Medis"},
	{Code: "practitioner:delete", Name: "Hapus Tenaga Medis", Module: "Master Tenaga Medis"},

	// Modul Rawat Jalan (Outpatient & Appointment)
	{Code: "outpatient:view", Name: "Buka Menu Rawat Jalan", Module: "Rawat Jalan"},
	{Code: "outpatient:register", Name: "Pendaftaran Rawat Jalan", Module: "Rawat Jalan"},
	{Code: "appointment:view", Name: "Lihat Jadwal Janji Temu", Module: "Rawat Jalan"},
	{Code: "appointment:create", Name: "Buat Janji Temu", Module: "Rawat Jalan"},

	// Manajemen Pengguna & Hak Akses
	{Code: "user:read", Name: "Lihat Pengguna", Module: "Manajemen Pengguna"},
	{Code: "user:create", Name: "Tambah Pengguna", Module: "Manajemen Pengguna"},
	{Code: "user:update", Name: "Ubah Pengguna", Module: "Manajemen Pengguna"},
	{Code: "user:delete", Name: "Hapus Pengguna", Module: "Manajemen Pengguna"},
	{Code: "user:link_practitioner", Name: "Hubungkan Pengguna ke Tenaga Medis", Module: "Manajemen Pengguna"},

	// Manajemen Peran (Roles)
	{Code: "role:read", Name: "Lihat Peran", Module: "Manajemen Pengguna"},
	{Code: "role:create", Name: "Tambah Peran", Module: "Manajemen Pengguna"},
	{Code: "role:update", Name: "Ubah Peran", Module: "Manajemen Pengguna"},
	{Code: "role:delete", Name: "Hapus Peran", Module: "Manajemen Pengguna"},

	// Master Gudang & Depo (Storage)
	{Code: "storage:read", Name: "Lihat Daftar Gudang & Depo", Module: "Master Gudang & Depo"},
	{Code: "storage:create", Name: "Tambah Gudang & Depo", Module: "Master Gudang & Depo"},
	{Code: "storage:update", Name: "Ubah Gudang & Depo", Module: "Master Gudang & Depo"},
	{Code: "storage:delete", Name: "Hapus Gudang & Depo", Module: "Master Gudang & Depo"},

	// Inventory / Logistik Stok
	{Code: "inventory:read", Name: "Lihat Saldo & Kartu Stok", Module: "Inventory"},
	{Code: "inventory:manage", Name: "Kelola Threshold & Mutasi Stok", Module: "Inventory"},
	{Code: "inventory:opname:read", Name: "Lihat Dokumen Stock Opname & Penyesuaian", Module: "Inventory"},
	{Code: "inventory:opname:manage", Name: "Kelola & Posting Stock Opname / Saldo Awal", Module: "Inventory"},
	{Code: "inventory:transfer_request:read", Name: "Lihat Permintaan Mutasi Depo", Module: "Inventory"},
	{Code: "inventory:transfer_request:create", Name: "Buat Permintaan Mutasi Depo", Module: "Inventory"},
	{Code: "inventory:transfer_request:approve", Name: "Setujui & Penuhi Permintaan Mutasi Depo", Module: "Inventory"},
	{Code: "inventory:distribution:read", Name: "Lihat Permintaan & Dokumen Distribusi Stok", Module: "Inventory"},
	{Code: "inventory:distribution:request", Name: "Buat & Ajukan Permintaan Distribusi Stok", Module: "Inventory"},
	{Code: "inventory:distribution:manage", Name: "Proses, Setujui, & Kirim Distribusi Gudang", Module: "Inventory"},
	{Code: "inventory:distribution:confirm", Name: "Konfirmasi / Tolak Penerimaan Distribusi Unit", Module: "Inventory"},

	// Procurement - Supplier / PBF
	{Code: "procurement:supplier:read", Name: "Lihat Master Pemasok/PBF", Module: "Pengadaan"},
	{Code: "procurement:supplier:create", Name: "Tambah Pemasok/PBF", Module: "Pengadaan"},
	{Code: "procurement:supplier:update", Name: "Ubah Pemasok/PBF", Module: "Pengadaan"},
	{Code: "procurement:supplier:delete", Name: "Hapus Pemasok/PBF", Module: "Pengadaan"},

	// Procurement - Purchase Requisition (PR)
	{Code: "procurement:requisition:read", Name: "Lihat Usulan Pengadaan (PR)", Module: "Pengadaan"},
	{Code: "procurement:requisition:create", Name: "Buat Usulan Pengadaan (PR)", Module: "Pengadaan"},
	{Code: "procurement:requisition:update", Name: "Ubah Draf PR", Module: "Pengadaan"},
	{Code: "procurement:requisition:submit", Name: "Ajukan Usulan Pengadaan (PR)", Module: "Pengadaan"},
	{Code: "procurement:requisition:approve", Name: "Setujui/Tolak Usulan Pengadaan (PR)", Module: "Pengadaan"},
	{Code: "procurement:requisition:cancel", Name: "Batalkan Usulan Pengadaan (PR)", Module: "Pengadaan"},

	// Procurement - Purchase Order (PO / Surat Pesanan)
	{Code: "procurement:po:read", Name: "Lihat Purchase Order (PO)", Module: "Pengadaan"},
	{Code: "procurement:po:create", Name: "Buat Purchase Order (PO)", Module: "Pengadaan"},
	{Code: "procurement:po:update", Name: "Ubah Draf Purchase Order (PO)", Module: "Pengadaan"},
	{Code: "procurement:po:submit", Name: "Ajukan Purchase Order (PO)", Module: "Pengadaan"},
	{Code: "procurement:po:approve", Name: "Setujui Purchase Order (PO)", Module: "Pengadaan"},
	{Code: "procurement:po:issue", Name: "Terbitkan PO ke Pemasok", Module: "Pengadaan"},
	{Code: "procurement:po:close", Name: "Tutup Sisa Purchase Order (PO)", Module: "Pengadaan"},
	{Code: "procurement:po:cancel", Name: "Batalkan Purchase Order (PO)", Module: "Pengadaan"},

	// Procurement - Goods Receipt Note (GRN)
	{Code: "procurement:receipt:read", Name: "Lihat Penerimaan Barang (GRN)", Module: "Pengadaan"},
	{Code: "procurement:receipt:create", Name: "Buat Draf Penerimaan Barang (GRN)", Module: "Pengadaan"},
	{Code: "procurement:receipt:update", Name: "Ubah Draf Penerimaan Barang (GRN)", Module: "Pengadaan"},
	{Code: "procurement:receipt:post", Name: "Sahkan Penerimaan Barang (GRN)", Module: "Pengadaan"},
	{Code: "procurement:receipt:cancel", Name: "Batalkan Draf Penerimaan Barang (GRN)", Module: "Pengadaan"},

	// Procurement - Purchase Return
	{Code: "procurement:return:read", Name: "Lihat Retur Pembelian", Module: "Pengadaan"},
	{Code: "procurement:return:create", Name: "Buat Draf Retur Pembelian", Module: "Pengadaan"},
	{Code: "procurement:return:post", Name: "Sahkan Retur Pembelian", Module: "Pengadaan"},
	{Code: "procurement:return:refund", Name: "Catat & Batalkan Penerimaan Refund Retur", Module: "Pengadaan"},
	{Code: "procurement:return:cancel", Name: "Batalkan Draf Retur Pembelian", Module: "Pengadaan"},

	// Procurement - Laporan Pengadaan
	{Code: "procurement:report:read", Name: "Lihat Laporan Ringkasan Pengadaan", Module: "Pengadaan"},

	// Procurement - Purchase Invoice (3-Way Matching & AP)
	{Code: "procurement:invoice:read", Name: "Lihat Faktur Pembelian", Module: "Pengadaan"},
	{Code: "procurement:invoice:create", Name: "Buat Draf Faktur Pembelian", Module: "Pengadaan"},
	{Code: "procurement:invoice:match", Name: "Verifikasi 3-Way Matching Faktur", Module: "Pengadaan"},
	{Code: "procurement:invoice:post", Name: "Sahkan Faktur & Akui Hutang PBF", Module: "Pengadaan"},
	{Code: "procurement:invoice:void", Name: "Batalkan Faktur Pembelian", Module: "Pengadaan"},

	// Keuangan & Treasury - AP Payment & Supplier Disbursement
	{Code: "finance:payable:read", Name: "Lihat Daftar Hutang & AP Aging", Module: "Keuangan & Treasury"},
	{Code: "finance:payment:read", Name: "Lihat Payment Voucher (AP)", Module: "Keuangan & Treasury"},
	{Code: "finance:payment:create", Name: "Buat Draf Payment Voucher", Module: "Keuangan & Treasury"},
	{Code: "finance:payment:update", Name: "Ubah Draf Payment Voucher", Module: "Keuangan & Treasury"},
	{Code: "finance:payment:submit", Name: "Ajukan Payment Voucher", Module: "Keuangan & Treasury"},
	{Code: "finance:payment:approve", Name: "Setujui / Tolak Pencairan PV", Module: "Keuangan & Treasury"},
	{Code: "finance:payment:post", Name: "Sahkan & Posting Pembayaran AP", Module: "Keuangan & Treasury"},
	{Code: "finance:payment:void", Name: "Batalkan Pembayaran AP Posted", Module: "Keuangan & Treasury"},
	{Code: "finance:payment:cancel", Name: "Batalkan Draf / Approved PV", Module: "Keuangan & Treasury"},
}

// SeedRBAC menginisialisasi tabel permissions, roles, mapping role_permissions, dan default admin
func SeedRBAC(db *gorm.DB) error {
	// 1. Seed Permissions (Upsert berdasarkan Code)
	for _, p := range DefaultPermissions {
		perm := p
		if err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "code"}},
			DoUpdates: clause.AssignmentColumns([]string{"name", "module"}),
		}).Create(&perm).Error; err != nil {
			return err
		}
	}

	// Ambil semua permissions dari database
	var allPerms []Permission
	if err := db.Find(&allPerms).Error; err != nil {
		return err
	}

	permMap := make(map[string]Permission, len(allPerms))
	for _, p := range allPerms {
		permMap[p.Code] = p
	}

	// 2. Definisi Roles Bawaan
	defaultRoles := []struct {
		Role        Role
		PermCodes   []string
		AllPermFlag bool
	}{
		{
			Role: Role{
				Code:        "ADMIN",
				Name:        "Administrator Sistem",
				Description: "Akses penuh seluruh modul dan konfigurasi",
			},
			AllPermFlag: true,
		},
		{
			Role: Role{
				Code:        "DOCTOR",
				Name:        "Dokter / Practitioner",
				Description: "Pelayanan medis, rekam medis, dan pendaftaran",
			},
			PermCodes: []string{
				"department:read", "room:read", "service_unit:read", "storage:read", "customer:read", "referal:read", "tariff_class:read",
				"practitioner:read", "patient:read", "patient:create", "patient:update",
				"outpatient:view", "appointment:view",
			},
		},
		{
			Role: Role{
				Code:        "PARAMEDIC",
				Name:        "Perawat / Paramedis",
				Description: "Petugas keperawatan dan pendaftaran rawat jalan",
			},
			PermCodes: []string{
				"department:read", "room:read", "service_unit:read", "storage:read", "customer:read", "referal:read", "tariff_class:read",
				"patient:read", "patient:create", "patient:update",
				"outpatient:view", "outpatient:register", "appointment:view",
			},
		},
		{
			Role: Role{
				Code:        "STAFF",
				Name:        "Staf Administrasi",
				Description: "Melihat data master umum",
			},
			PermCodes: []string{
				"department:read", "room:read", "service_unit:read", "storage:read", "customer:read", "referal:read", "tariff_class:read",
				"practitioner:read", "patient:read",
			},
		},
	}

	for _, dr := range defaultRoles {
		role := dr.Role
		// Cari apakah role sudah ada
		var existingRole Role
		if err := db.Where("code = ?", role.Code).First(&existingRole).Error; err != nil {
			if err := db.Create(&role).Error; err != nil {
				return err
			}
			existingRole = role
		}

		// Tentukan permissions untuk role ini
		var assignedPerms []Permission
		if dr.AllPermFlag {
			assignedPerms = allPerms
		} else {
			for _, code := range dr.PermCodes {
				if p, ok := permMap[code]; ok {
					assignedPerms = append(assignedPerms, p)
				}
			}
		}

		// Tambahkan permission default secara aditif tanpa menimpa izin kustom yang telah diberikan admin.
		if err := db.Model(&existingRole).Association("Permissions").Append(assignedPerms); err != nil {
			return err
		}
	}

	// Resolve default site ID untuk akun bawaan (jika tabel sites sudah ada)
	var defaultSiteID *string
	var siteRow struct {
		ID string `gorm:"column:id"`
	}
	if err := db.Table("sites").Select("id").Where("is_default = ? AND deleted_at IS NULL", true).Order("created_at ASC").Limit(1).Scan(&siteRow).Error; err == nil && siteRow.ID != "" {
		idCopy := siteRow.ID
		defaultSiteID = &idCopy
	}

	// 3. Seed Default Admin User
	var adminRole Role
	if err := db.Where("code = ?", "ADMIN").First(&adminRole).Error; err != nil {
		return err
	}

	var adminCount int64
	db.Model(&User{}).Where("username = ?", "admin").Count(&adminCount)
	if adminCount == 0 {
		hashedPassword, err := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
		if err != nil {
			return err
		}

		admin := User{
			Username:     "admin",
			Email:        "admin@hosim.local",
			Password:     string(hashedPassword),
			Name:         "Administrator Sistem",
			RoleID:       &adminRole.ID,
			SiteID:       defaultSiteID,
			ScopeVersion: 1,
			IsActive:     true,
			CreatedBy:    "SEEDER",
			UpdatedBy:    "SEEDER",
		}

		if err := db.Create(&admin).Error; err != nil {
			return err
		}
		log.Println("[SEEDER] Default akun admin berhasil dibuat (username: admin, password: admin123)")
	}

	// 4. Seed Default Practitioner / Doctor User
	var doctorRole Role
	if err := db.Where("code = ?", "DOCTOR").First(&doctorRole).Error; err == nil {
		var doctorCount int64
		db.Model(&User{}).Where("username = ?", "dokter").Count(&doctorCount)
		if doctorCount == 0 {
			hashedPassword, err := bcrypt.GenerateFromPassword([]byte("dokter123"), bcrypt.DefaultCost)
			if err != nil {
				return err
			}

			doctor := User{
				Username:     "dokter",
				Email:        "hendra.wijaya@hosim.local",
				Password:     string(hashedPassword),
				Name:         "dr. Hendra Wijaya, Sp.B",
				RoleID:       &doctorRole.ID,
				SiteID:       defaultSiteID,
				ScopeVersion: 1,
				IsActive:     true,
				CreatedBy:    "SEEDER",
				UpdatedBy:    "SEEDER",
			}

			if err := db.Create(&doctor).Error; err != nil {
				return err
			}
			log.Println("[SEEDER] Default akun dokter berhasil dibuat (username: dokter, password: dokter123)")
		}
	}

	log.Println("[SEEDER] Seluruh Role & Permission RBAC berhasil diinisialisasi.")
	return nil
}
