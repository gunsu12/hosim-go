package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"hosim-go/internal/config"
	"hosim-go/internal/database"
	"hosim-go/internal/database/seeder"
)

const usage = `Perintah Seeder Database (PostgreSQL)

Penggunaan:
  go run cmd/seed/main.go [opsi]

Opsi Flag:
  -type string   Kategori seeder yang ingin dijalankan (default: "all")
                 Pilihan: all, site, rbac, customer, satusehat, practitioner, catalog, catalog-items, item-medications, item-generals, item-tariffs, accounting, coa-head, family, family-coa, storage

Contoh:
  go run cmd/seed/main.go
  go run cmd/seed/main.go -type=site
  go run cmd/seed/main.go -type=family
  go run cmd/seed/main.go -type=accounting
  go run cmd/seed/main.go -type=customer
  go run cmd/seed/main.go -type=coa-head
  go run cmd/seed/main.go -type=catalog
  go run cmd/seed/main.go -type=catalog-items
  go run cmd/seed/main.go -type=item-medications
  go run cmd/seed/main.go -type=item-generals
  go run cmd/seed/main.go -type=item-tariffs
  go run cmd/seed/main.go -type=storage
  go run cmd/seed/main.go -type=rbac
`

func main() {
	seedType := flag.String("type", "all", "Kategori seeder: all | rbac | customer | satusehat | practitioner | catalog | catalog-items | item-medications | item-generals | item-tariffs | accounting | coa-head | family | family-coa | storage")
	flag.Usage = func() {
		fmt.Print(usage)
	}
	flag.Parse()

	// 1. Baca Konfigurasi
	cfg := config.LoadConfig()

	// 2. Hubungkan ke Database PostgreSQL
	db, err := database.NewDatabase(cfg)
	if err != nil {
		log.Fatalf("[FATAL] Gagal membuka koneksi database: %v\n", err)
	}

	// 3. Eksekusi Seeder Sesuai Tipe
	log.Printf("[SEEDER] Menjalankan kategori seeder '%s' pada database %s...\n", *seedType, cfg.DBName)

	var seedErr error
	switch *seedType {
	case "all":
		seedErr = seeder.RunAll(db)
	case "site", "sites":
		seedErr = seeder.RunSite(db)
	case "rbac":
		seedErr = seeder.RunRBAC(db)
	case "customer", "finance-customer":
		seedErr = seeder.RunCustomer(db)
	case "satusehat":
		seedErr = seeder.RunSatuSehatReferences(db)
	case "practitioner":
		seedErr = seeder.RunPractitioners(db)
	case "catalog":
		seedErr = seeder.RunCatalog(db)
	case "catalog-items", "items":
		seedErr = seeder.RunCatalogItems(db)
	case "item-medications", "medications":
		seedErr = seeder.RunCatalogMedications(db)
	case "item-generals", "generals":
		seedErr = seeder.RunCatalogGenerals(db)
	case "item-tariffs", "tariffs":
		seedErr = seeder.RunCatalogTariffs(db)
	case "accounting", "coa":
		seedErr = seeder.RunAccountingCOA(db)
	case "accounting-head", "coa-head":
		seedErr = seeder.RunAccountingHeadAccounts(db)
	case "family", "family-coa":
		seedErr = seeder.RunFamilyCOA(db)
	case "storage", "storages":
		seedErr = seeder.RunStorages(db)
	default:
		log.Printf("[ERROR] Tipe seeder '%s' tidak valid. Gunakan: all, rbac, customer, satusehat, practitioner, catalog, catalog-items, item-medications, item-generals, item-tariffs, accounting, coa-head, family, storage\n", *seedType)
		flag.Usage()
		os.Exit(1)
	}

	if seedErr != nil {
		log.Fatalf("[FATAL] Eksekusi seeder gagal: %v\n", seedErr)
	}

	log.Println("[SUCCESS] Seeding data database selesai.")
}
