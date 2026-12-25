# PRD: Arsitektur Multi-Site (1 Perusahaan, Banyak RS), Isolasi Data & Akuntansi, dan Scope RBAC Lokasi

> **Status**: `FINALIZED — Siap Implementasi Bertahap (v2 — Post-Critique Hardened)`  
> **Lokasi Dokumen**: `internal/organization/site/PRD.md`  
> **Target Sistem**: HOSIM-GO (Modular Monolith — Go / Gin / GORM / PostgreSQL + Svelte 5)  
> **Referensi Arsitektur**: [`AGENTS.md`](../../../AGENTS.md), [`web/AGENTS.md`](../../../web/AGENTS.md), [`internal/organization/storage/README.md`](../storage/README.md)

---

## 1. Tujuan, Ruang Lingkup, & Non-Goals

### 1.1. Tujuan
Menetapkan pondasi arsitektur **Multi-Site (Multi-Rumah Sakit)** pada satu instalasi HOSIM-GO milik **1 Perusahaan (PT / Yayasan)** dengan banyak unit usaha rumah sakit (misalnya RSU, RSIA, RSK, Klinik). Pondasi ini mengisolasi penuh data pasien & tenaga medis (kepatuhan UU PDP), master katalog, debitur/penjamin, struktur organisasi, akuntansi, stok, pengadaan, penomoran dokumen per site, serta pembatasan akses berbasis peran (`ADMIN` vs `SITE_ADMIN` vs staf) dan lokasi (`user_storages` & `user_service_units`).

### 1.2. Prinsip Utama
- **Satu Data Center PostgreSQL, Isolasi Logis & Struktural Penuh**: Pemisahan data antar-RS ditegakkan melalui kolom `site_id` pada application service, query repository, constraint `UNIQUE`, dan **Composite Foreign Key `(site_id, id)`** pada relasi kritis.
- **Kepatuhan UU PDP (UU No. 27 Tahun 2022)**: Setiap RS adalah Pengendali Data Pribadi (*Data Controller*) yang bertanggung jawab atas *informed consent*, rekam medis pasien, dan data pribadi/SIP tenaga medisnya, sementara PT/Holding bertindak sebagai pengelola data center (*Prosesor Data*).
- **Kemandirian Operasional & Pembukuan per Site**: Setiap RS memiliki COA, periode fiskal, jurnal, kategori & katalog item, lini produk, penjamin, komponen tarif, tenaga medis, pasien, stok, pengadaan, dan penomoran transaksi sendiri.
- **Minim Kompleksitas Lintas-Entitas**: Menghindari akuntansi *inter-branch* (RAK / *Due To – Due From*) dan mutasi stok langsung antar-RS.
- **Secure by Default & Least Privilege**: Konteks `site_id` dan scope lokasi selalu diverifikasi server-side dari authenticated context, bukan dari input bebas request body.

### 1.3. Non-Goals (Di Luar Ruang Lingkup Saat Ini)
- Tidak membuat tabel `companies` / `legal_entities` (fokus saat ini **1 PT banyak RS**).
- Tidak mendukung mutasi/distribusi stok langsung antar-site.
- Tidak membangun jurnal konsolidasi otomatis atau eliminasi akun RAK (Rekening Antar-Kantor).
- Tidak menggunakan Master Patient Index (MPI) gabungan lintas-RS; setiap RS mengelola identitas pasien dan No. RM sendiri.
- Tidak mendukung akses multi-site simultan maupun multi-role berbeda per site untuk user non-`ADMIN` (perpindahan RS dilakukan melalui workflow atomik `TransferUserSite`).

---

## 2. Keputusan Arsitektur yang Sudah Dikunci

| # | Area | Keputusan Final |
|---|---|---|
| D1 | **Struktur Organisasi & Kode Site** | Domain tunggal `sites` di `internal/organization/site` (tanpa layer `companies`). `sites.code` berpanjang tepat **4 karakter** uppercase alfanumerik (`[A-Z0-9]{4}`, contoh: `RS01`, `RS02`, `RSIA`). |
| D2 | **Isolasi Penuh Akuntansi, Katalog, Penjamin, & Tenaga Medis** | `chart_of_accounts`, `fiscal_years`, `fiscal_periods`, `journal_entries`, `item_categories`, `item_product_lines`, `items` (+ sub-tabel), `tariff_classes`, `tariff_components`, `tariff_price_plans`, `price_schemas`, `customer_types`, `customers`, `referals`, `suppliers`, `supplier_items`, dan **`practitioners`** diisolasi penuh per `site_id`. Hanya `professions` dan `specialties` yang tetap global. Tersedia fitur **Clone Setup** antar-site. |
| D3 | **Stok & Perpindahan Antar-RS** | Mutasi stok antar-site **dilarang**. Jika ada perpindahan barang/aset dari RS A ke RS B, RS pengirim diperlakukan sebagai distributor/supplier dan diproses melalui alur pengadaan (`PO -> GRN -> Invoice -> AP Payment`). |
| D4 | **Penomoran Dokumen & MRN** | Format dokumen transaksi `<PREFIX>/<SITE_CODE>/<YYYYMM>/<00001>` dengan `SITE_CODE` 4 karakter (contoh: `DRQ/RS01/202612/00001`). Penomoran MRN pasien memakai tabel sequence atomik `patient_mrn_sequences` per `site_id`. |
| D5 | **Isolasi Pasien per-Site (UU PDP)** | `patients` beserta seluruh sub-tabel demografi/klinis & No. RM bersifat **lokal per RS (`site_id NOT NULL`)** sesuai **UU No. 27 Tahun 2022 tentang Pelindungan Data Pribadi (UU PDP)**. |
| D6 | **RBAC, Role Tier, & Transfer User** | `users.username`, `users.email`, dan `uq_users_practitioner_id` tetap **global unique**. Role **`ADMIN`** (Holding/Platform) mengelola `sites`, `clone-setup`, `transfer-site`, dan akun `SITE_ADMIN`. Role **`SITE_ADMIN`** terkunci ke `users.site_id` untuk mengelola user dan master data lokal RS-nya sendiri. Perpindahan staf antar-RS dilakukan melalui endpoint atomik `POST /api/v1/users/:id/transfer-site`. |
| D7 | **Scope Lokasi & Visibilitas Stok DRQ** | Dalam 1 site, mutasi stok/distribusi dibatasi oleh `user_storages` (`all_storages` override) dan pelayanan klinis oleh `user_service_units` (`all_service_units` override). Saat membuat DRQ, pemegang `inventory:distribution:request` boleh melihat **saldo agregat** (`GET /inventory/balances`) dalam `ctx.SiteID` yang sama; detail batch HNA/harga beli (`GET /inventory/balances/:id`) dan kartu stok penuh (`GET /inventory/balances/:id/movements`) tetap terkunci ke `inventory:read`. |

---

## 3. Spesifikasi Domain `Site` (`internal/organization/site`)

### 3.1. Diagram Relasi Tingkat Atas

```mermaid
erDiagram
    SITE ||--o{ DEPARTMENT : "memiliki"
    SITE ||--o{ SERVICE_UNIT : "memiliki"
    SITE ||--o{ ROOM : "memiliki"
    SITE ||--o{ STORAGE : "memiliki (termasuk 1 Virtual Transit)"
    SITE ||--o{ PATIENT : "Pengendali Data (UU PDP)"
    SITE ||--o{ PRACTITIONER : "memiliki tenaga medis & SIP"
    SITE ||--o{ ITEM : "memiliki katalog item"
    SITE ||--o{ CUSTOMER : "memiliki debitur/penjamin"
    SITE ||--o{ CHART_OF_ACCOUNT : "memiliki COA sendiri"
    SITE ||--o{ FISCAL_YEAR : "memiliki kalender fiskal"
    SITE ||--o{ JOURNAL_ENTRY : "memiliki pembukuan"
    SITE ||--o{ SUPPLIER : "memiliki master PBF/distributor"
    SITE ||--o{ SITE_INTEGRATION_CREDENTIAL : "kredensial BPJS/SATUSEHAT terenkripsi"
    SITE ||--o{ USER : "mengisolasi user non-ADMIN"

    USER ||--o{ USER_STORAGE : "diberi akses"
    STORAGE ||--o{ USER_STORAGE : "diakses oleh"
    USER ||--o{ USER_SERVICE_UNIT : "ditugaskan di"
    SERVICE_UNIT ||--o{ USER_SERVICE_UNIT : "ditempati oleh"

    SITE {
        varchar id PK "UUID v7"
        varchar code UK "Exact 4 char [A-Z0-9]"
        varchar name "Nama Rumah Sakit"
        varchar site_type "RSU | RSIA | RSK | KLINIK"
        varchar hospital_class "A | B | C | D | NON_KELAS"
        varchar kemenkes_code "Kode RS Kemenkes (opsional)"
        varchar bpjs_ppk_code "Kode PPK BPJS (opsional)"
        varchar ihs_organization_id "ID Org SATUSEHAT (opsional)"
        varchar timezone "Default Asia/Jakarta"
        bool is_default "Maks 1 site default"
        bool is_active "Status operasional"
    }
```

### 3.2. Skema Tabel `sites`

| Kolom | Tipe PostgreSQL | Constraint | Keterangan |
|---|---|---|---|
| `id` | `VARCHAR(36)` | `PRIMARY KEY` | UUID v7 |
| `code` | `VARCHAR(4)` | `NOT NULL`, `CHECK` | Tepat 4 karakter uppercase alfanumerik `^[A-Z0-9]{4}$` (cth: `RS01`, `RSIA`) |
| `name` | `VARCHAR(150)` | `NOT NULL` | Nama lengkap rumah sakit / site |
| `site_type` | `VARCHAR(20)` | `NOT NULL`, `CHECK` | `RSU`, `RSIA`, `RSK`, `KLINIK` |
| `hospital_class` | `VARCHAR(20)` | `NOT NULL`, `CHECK` | `A`, `B`, `C`, `D`, `NON_KELAS` |
| `kemenkes_code` | `VARCHAR(30)` | nullable | Kode registrasi fasyankes Kemenkes |
| `bpjs_ppk_code` | `VARCHAR(30)` | nullable | Kode PPK / faskes BPJS |
| `ihs_organization_id` | `VARCHAR(100)` | nullable | Organization ID SATUSEHAT |
| `npwp` | `VARCHAR(30)` | nullable | NPWP / identitas cabang pajak (opsional) |
| `address` | `TEXT` | nullable | Alamat lengkap site |
| `city` | `VARCHAR(100)` | nullable | Kota / kabupaten |
| `province` | `VARCHAR(100)` | nullable | Provinsi |
| `phone` | `VARCHAR(30)` | nullable | Nomor telepon utama |
| `email` | `VARCHAR(120)` | nullable | Email operasional site |
| `timezone` | `VARCHAR(50)` | `NOT NULL DEFAULT 'Asia/Jakarta'` | Zona waktu bisnis site (format IANA) |
| `is_default` | `BOOLEAN` | `NOT NULL DEFAULT FALSE` | Partial unique index: maksimal 1 baris aktif bernilai `TRUE` |
| `is_active` | `BOOLEAN` | `NOT NULL DEFAULT TRUE` | Menonaktifkan login/transaksi baru non-`ADMIN` di site tsb |
| `created_at` / `updated_at` | `TIMESTAMPTZ` | `NOT NULL` | Disimpan dalam UTC |
| `deleted_at` | `TIMESTAMPTZ` | nullable | Soft-delete |
| `created_by` / `updated_by` / `deleted_by` | `VARCHAR(50)` | `NOT NULL` / nullable | Operator dari JWT context |

**Constraint tambahan**:
- `ALTER TABLE sites ADD CONSTRAINT chk_sites_code_format CHECK (code ~ '^[A-Z0-9]{4}$');`
- `CREATE UNIQUE INDEX uq_sites_code_active ON sites(code) WHERE deleted_at IS NULL;`
- `CREATE UNIQUE INDEX uq_sites_single_default ON sites(is_default) WHERE is_default = TRUE AND deleted_at IS NULL;`

### 3.3. Invariant Bisnis Domain `Site`
1. **Imutabilitas Kode Site**: `sites.code` **tidak dapat diubah** setelah site memiliki transaksi atau jurnal (karena sudah tertanam di nomor dokumen transaksi).
2. **Proteksi Site Default**: Site dengan `is_default = TRUE` tidak dapat dihapus (soft-delete).
3. **Proteksi Penghapusan Site**: Site tidak dapat dihapus jika masih memiliki `departements`, `service_units`, `storages` (non-virtual), `patients`, `practitioners`, `users`, atau `journal_entries` aktif.
4. **Auto-Provisioning Atomik Saat Buat Site Baru**: Setiap pembuatan `Site` baru **WAJIB** sekaligus men-seed data minimum berikut di dalam transaksi database yang sama:
   - 1 lokasi **Virtual Transit Storage** (`is_virtual_storage = true`, `type = 'virtual'`, `site_id = newSite.ID`) untuk alur distribusi stok.
   - Master **`customer_types` & penjamin default `is_immutable = true`** (*Pribadi/Umum*, *Asing*, *KITAS*, dll.) beserta inisialisasi baris `patient_mrn_sequences (site_id, last_seq = 0)`.
5. **Satu Virtual Transit per Site**: Aturan proteksi duplikasi virtual storage (`ErrVirtualStorageAlreadyExists`) disesuaikan menjadi **maksimal 1 virtual storage aktif per `site_id`**.

### 3.4. Kontrak REST API (`/api/v1/sites`)

| Method & Path | Permission | Fungsi |
|---|---|---|
| `GET /api/v1/sites` | `site:read` *(atau `ADMIN`)* | Daftar seluruh site aktif (Master Site & Site Switcher TopBar) |
| `GET /api/v1/sites/:id` | `site:read` | Detail satu site (tanpa secret kredensial eksternal) |
| `POST /api/v1/sites` | `site:create` | Tambah site baru (+ auto-provision Virtual Transit, penjamin immutable, & MRN sequence) |
| `PUT /api/v1/sites/:id` | `site:update` | Ubah profil site (`code` terkunci jika sudah ada transaksi) |
| `DELETE /api/v1/sites/:id` | `site:delete` | Soft-delete site (dengan guard dependensi) |
| `POST /api/v1/sites/:id/clone-setup` | `site:clone` | Menyalin COA, kategori item, lini produk, komponen tarif, dan/atau katalog item dari `source_site_id` ke `:id` |

> [!IMPORTANT]
> Seluruh izin `site:*` secara bawaan **hanya diberikan kepada role `ADMIN`** (`AGENTS.md §14` — *default deny*). `SITE_ADMIN` tidak boleh mengakses daftar/detail site lain.

### 3.5. Pemisahan Kredensial Integrasi Eksternal (`site_integration_credentials`)
Tabel `sites` **hanya** menyimpan identifier publik (`kemenkes_code`, `bpjs_ppk_code`, `ihs_organization_id`). Kredensial rahasia per RS (misalnya `BPJS ConsID / SecretKey / UserKey` atau `SATUSEHAT ClientID / ClientSecret`) wajib disimpan pada tabel terpisah terenkripsi saat fase bridging:
- `site_integration_credentials (id, site_id, provider, environment, encrypted_config, is_active, updated_at, updated_by)`
- Tujuannya agar `GET /api/v1/sites` tidak pernah membocorkan secret ke frontend maupun ke log audit biasa.

---

## 4. Matriks Klasifikasi Tabel Database (Global vs Per-Site)

Berdasarkan inventarisasi aktual seluruh tabel di `migrations/00001` s.d. `migrations/00029`:

### 4.1. Tabel Global (Shared — Tanpa `site_id`)
| Modul | Tabel | Alasan |
|---|---|---|
| `auth` | `permissions`, `roles`, `role_permissions`, `refresh_tokens` | Katalog role & izin global; `users.username`, `users.email`, dan `uq_users_practitioner_id` tetap unique global. |
| `practitioner` | `professions`, `specialties` | Referensi profesi & spesialisasi medis standar nasional. |

### 4.2. Tabel Per-Site (`site_id NOT NULL`)
| Modul | Tabel | Catatan Relasi / Constraint |
|---|---|---|
| `organization` | `departements`, `service_units`, `rooms`, `storages`, `referals` | Unique `(site_id, code)` pada `departements`, `service_units`, `rooms`, dan `referals`. `storages` punya maks 1 `is_virtual_storage = true` per `site_id`. |
| `patient` | `patients` *(sub-tabel terisolasi via `patient_id`: `patient_emergency_contacts`, `patient_relations`, `patient_allergies`, `patient_addresses`, `patient_drug_histories`, `patient_chronical_diseases`)* | **Kepatuhan UU PDP** (*Data Controller* per RS). MRN, NIK, dan `ihs_patient_id` unique per `site_id`. |
| `practitioner` | `practitioners` | **Isolasi penuh per RS** karena `SIP`, `SIPExpiryDate`, `NIP`, dan data pribadi (NIK) tenaga medis berbeda di tiap RS. |
| `catalog` | `item_categories`, `item_product_lines`, `items` *(sub-tabel terisolasi via `item_id`: `item_medications`, `item_generals`, `item_assets`, `item_tariffs`, `item_units`)* | Isolasi penuh katalog per RS. `item_categories` & `item_product_lines` memvalidasi `*_coa_code` ke `chart_of_accounts` milik `site_id` yang sama. |
| `finance` | `customer_types`, `customers`, `tariff_classes`, `tariff_components`, `tariff_price_plans`, `price_schemas` | Sub-tabel (`tariff_price_plan_items`, `tariff_price_plan_item_components`, `price_schema_rules`) mengikuti header. |
| `accounting` | `chart_of_accounts`, `fiscal_years`, `fiscal_periods`, `journal_entries` *(header)* | `journal_entry_lines` mengikuti `site_id` header. Seluruh `account_id` baris dan `parent_id` COA wajib berasal dari `site_id` yang sama. |
| `procurement` | `suppliers`, `supplier_items`, `purchase_requisitions`, `purchase_orders`, `goods_receipts`, `purchase_returns`, `purchase_invoices` | Sub-tabel item/term/settlement/cost mengikuti header. RS A dapat didaftarkan sebagai `supplier` di RS B untuk transaksi antar-unit usaha. |
| `treasury` | `ap_payments`, `purchase_return_refunds` | `ap_payment_allocations` & `purchase_invoice_credit_allocations` mengikuti header. |
| `inventory` | `stock_balances`, `inventory_idempotency_keys`, `stock_opnames`, `stock_transfer_requests`, `distribution_requests`, `stock_distributions` | `stock_batches`, `stock_movements`, dan seluruh tabel `*_items` mengikuti header/balance. Unique `(site_id, storage_id, item_id)` pada `stock_balances`. |
| `audit` | `audit_logs` | **`site_id` nullable** (`NULL` hanya untuk event global seperti login atau CRUD `sites`; wajib terisi untuk semua operasi dalam konteks site). Wajib index `CREATE INDEX idx_audit_logs_site_created ON audit_logs(site_id, created_at DESC);`. |

### 4.3. Kepatuhan UU PDP untuk Isolasi Data Pasien (`patients`) & Nakes (`practitioners`)
- **Dasar Hukum**: Mengacu pada **UU No. 27 Tahun 2022 tentang Pelindungan Data Pribadi (UU PDP)**, setiap rumah sakit merupakan **Pengendali Data Pribadi (*Data Controller*)** yang memegang *informed consent* pasiennya masing-masing, meskipun infrastruktur server/data center dikelola oleh PT/Holding sebagai **Prosesor Data**.
- **Aturan Teknis Wajib**:
  1. Seluruh query baca/tulis pada `internal/patient` dan `internal/practitioner` wajib memfilter `site_id = ctx.SiteID`.
  2. `patients.customer_id` wajib merujuk ke baris `customers` dengan `site_id` yang sama (ditegakkan juga lewat composite FK).
  3. Setiap create, update, soft-delete, dan akses sensitif rekam medis pasien wajib mencatat `audit_logs.site_id` yang sesuai (termasuk saat `ADMIN` mengakses site melalui Site Switcher).
  4. Non-`ADMIN` dan `SITE_ADMIN` dari Site A tidak dapat melihat, mencari, maupun mengetahui keberadaan pasien atau nakes Site B walaupun menggunakan NIK atau No. RM yang sama.

### 4.4. Daftar Lengkap Perubahan `UNIQUE INDEX` Global → Komposit Per-Site
Berdasarkan audit seluruh `migrations/00001` s.d. `migrations/00028`:

| Modul / Tabel | Migrasi Asal | Index Global Lama → Komposit Baru |
|---|---|---|
| `patients` | `00006` | `idx_patients_mrn`: `(site_id, medical_record_no)`<br>`idx_patients_nik`: `(site_id, nik) WHERE nik IS NOT NULL AND nik != '' AND deleted_at IS NULL`<br>`idx_patients_ihs`: `(site_id, ihs_patient_id) WHERE ihs_patient_id IS NOT NULL AND ihs_patient_id != '' AND deleted_at IS NULL` |
| `practitioners` | `00005` | `idx_practitioners_nik`, `idx_practitioners_nip`, `idx_practitioners_ihs` → komposit `(site_id, ...)` dengan filter `IS NOT NULL AND != '' AND deleted_at IS NULL` |
| `departements`, `service_units`, `rooms` | `00003` | `idx_departements_code`, `idx_service_units_code`, `idx_rooms_code` → `(site_id, code)` |
| `referals`, `tariff_classes` | `00004` | `idx_referals_code`, `idx_tariff_classes_code` → `(site_id, code)` |
| `customer_types`, `customers` | `00002`, `00012` | `idx_customer_types_code` → `(site_id, code)`; `idx_customers_code` → `(site_id, code) WHERE deleted_at IS NULL` |
| `tariff_components` | `00007` | `idx_tariff_components_code` → `(site_id, code)` |
| `item_categories`, `item_product_lines`, `items` | `00009` | `(site_id, code) WHERE deleted_at IS NULL` |
| `tariff_price_plans` | `00010` | `idx_tariff_price_plans_code` → `(site_id, code) WHERE deleted_at IS NULL` |
| `price_schemas` | `00014` | `idx_price_schemas_code` → `(site_id, code)` |
| `chart_of_accounts` | `00011` | `idx_chart_of_accounts_code` → `(site_id, code) WHERE deleted_at IS NULL` |
| `fiscal_years`, `fiscal_periods` | `00017` | `idx_fiscal_years_year` → `(site_id, year)`; `idx_fiscal_periods_period_key` → `(site_id, period_key)` |
| `stock_balances` | `00020` | `uq_stock_balances_storage_item` → `(site_id, storage_id, item_id)` |
| `purchase_invoices` | `00021` | `idx_purchase_invoices_vendor_no` → `(site_id, supplier_id, vendor_invoice_number) WHERE status <> 'VOIDED' AND deleted_at IS NULL` |
| Nomor Dokumen Transaksi | `00018`, `00021`, `00024`, `00026`, `00028` | `journal_entries`, `purchase_requisitions`, `purchase_orders`, `goods_receipts`, `purchase_returns`, `purchase_invoices`, `ap_payments`, `purchase_return_refunds`, `stock_opnames`, `stock_transfer_requests`, `distribution_requests`, `stock_distributions` → `(site_id, <nomor_dokumen>) WHERE deleted_at IS NULL` |
| Idempotency Keys | `00020`, `00021`, `00024`, `00026`, `00028` | `inventory_idempotency_keys`, `goods_receipts`, `purchase_returns`, `purchase_invoices`, `ap_payments` (`idempotency_key` & `void_idempotency_key`), `purchase_return_refunds` (`idempotency_key` & `void_idempotency_key`), `stock_opnames`, `stock_transfer_requests`, `stock_distributions` (`deliver_idempotency_key` & `confirm_idempotency_key`) → komposit `(site_id, ...)` |

> **Tetap Global Unique (tidak diubah)**: `permissions.code`, `roles.code`, `users.username`, `users.email`, `uq_users_practitioner_id`, `refresh_tokens.token`, `professions.code`, dan `specialties.code`.

### 4.5. Pertahanan Database: Composite Foreign Key `(site_id, id)` (`AGENTS.md §7`)
Untuk memastikan kebocoran relasi lintas-site **mustahil terjadi di level PostgreSQL** bahkan jika ada bug pada satu endpoint aplikasi, tabel induk kritis wajib memiliki `UNIQUE (site_id, id)` dan tabel anak menggunakan composite foreign key:
- `storages (site_id, departement_id)` → `departements (site_id, id)`
- `storages (site_id, storage_parent_id)` → `storages (site_id, id)`
- `service_units (site_id, departement_id)` → `departements (site_id, id)`
- `service_units (site_id, storage_id)` → `storages (site_id, id)`
- `patients (site_id, customer_id)` → `customers (site_id, id)`
- `user_storages (site_id, storage_id)` → `storages (site_id, id)`
- `user_service_units (site_id, service_unit_id)` → `service_units (site_id, id)`
- `stock_balances (site_id, storage_id)` → `storages (site_id, id)` & `(site_id, item_id)` → `items (site_id, id)`

---

## 5. Standar Penomoran Transaksi & MRN Per Site

### 5.1. Format Baku Nomor Transaksi
```text
<PREFIX>/<SITE_CODE>/<YYYYMM>/<00001>
```
**Contoh** (dengan `SITE_CODE` tepat 4 karakter):
- `DRQ/RS01/202612/00001` — Permintaan Distribusi di Site `RS01`
- `DST/RSIA/202612/00001` — Dokumen Distribusi / SBBK di Site `RSIA`
- `PO/RS01/202612/00001` — Purchase Order di Site `RS01`
- `GRN/RSIA/202612/00001` — Penerimaan Barang di Site `RSIA`
- `JRN/RS01/202612/00001` — Jurnal Transaksi di Site `RS01`
- `PV/RS01/202612/00001` — Payment Voucher AP di Site `RS01`

Panjang karakter: `3 + 1 + 4 + 1 + 6 + 1 + 5 = 21` karakter (atau 22 karakter jika prefix 4 huruf) — seragam dan aman di dalam kolom `VARCHAR(50)` yang digunakan seluruh tabel.

### 5.2. Perubahan Tabel Sequence Transaksi
| Tabel Sequence | PK Lama | PK Baru |
|---|---|---|
| `journal_sequences` | `(prefix, period_key)` | `(site_id, prefix, period_key)` |
| `inventory_sequences` | `(prefix, period_key)` | `(site_id, prefix, period_key)` |
| `procurement_sequences` | `(prefix, period_key)` | `(site_id, prefix, period_key)` |
| `treasury_sequences` | `(prefix, period_key)` | `(site_id, prefix, period_key)` |

Seluruh generator nomor (`NextDocumentNumber` di `inventory`, `procurement`, `journal`, `treasury`) wajib menerima `siteID` dan `siteCode`, lalu menaikkan sequence secara atomik per `(site_id, prefix, period_key)`.

### 5.3. Daftar Prefix Terdampak
- **Inventory**: `OPN` (Stock Opname), `TRF` (Mutasi), `DRQ` (Permintaan Distribusi), `DST` (Distribusi SBBK).
- **Procurement**: `PR`, `PO`, `GRN`, `RET`, `INV`.
- **Accounting**: `JRN` (dan prefix jurnal tipe khusus bila ada).
- **Treasury**: `PV` (Payment Voucher AP).

### 5.4. Sequence Atomik Nomor Rekam Medis Pasien (`patient_mrn_sequences`)
Implementasi saat ini ([`internal/patient/repository.go:267`](../../../internal/patient/repository.go), [`service.go:661`](../../../internal/patient/service.go)) menghitung `MAX(medical_record_no)` secara global tanpa lock. Di arsitektur Multi-Site ini diganti menjadi tabel sequence atomik per site:
- `patient_mrn_sequences (site_id VARCHAR(36) PRIMARY KEY REFERENCES sites(id) ON DELETE RESTRICT, last_seq BIGINT NOT NULL DEFAULT 0, updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP)`
- Menggunakan `INSERT ... ON CONFLICT (site_id) DO UPDATE SET last_seq = patient_mrn_sequences.last_seq + 1 RETURNING last_seq` dan memformat hasil ke 8 digit `%08d`, bebas *race condition* antar-pendaftaran konkuren.

---

## 6. Isolasi Akuntansi, Fitur Clone Setup, & Isolasi Stok

### 6.1. Fitur Clone Setup Antar-Site (`POST /api/v1/sites/:id/clone-setup`)
Agar pembukaan RS baru (misal dari RSU `RS01` ke RSIA `RSIA`) cepat dan minim salah input:
- **Payload**:
  ```json
  {
    "source_site_id": "<uuid-site-asal>",
    "clone_coa": true,
    "clone_item_categories": true,
    "clone_product_lines": true,
    "clone_items": false,
    "clone_tariff_components": true
  }
  ```
- **Urutan & Aturan Transaksi (Atomik)**:
  1. Berjalan dalam 1 transaksi DB (`TransactionManager.WithTx`) dengan advisory lock per target site agar aman dari klik ganda.
  2. **COA (`chart_of_accounts`)**: Menyalin pohon Level 1 → daun ke `target_site_id`, me-remap `parent_id` ke ID baru di site target, tanpa menyalin saldo maupun jurnal.
  3. **Kategori Item (`item_categories`)**: Menyalin kategori dan memvalidasi `income/discount/sales_tax_coa_code` terhadap COA target.
  4. **Lini Produk (`item_product_lines`)**: Menyalin lini produk dan memvalidasi seluruh kode COA (`inventory_coa_code`, `cogs_coa_code`, dll.) benar-benar ada & *postable* di COA target.
  5. **Katalog Item (`items` + sub-tabel) — *opsional***: Menyalin master item beserta `item_medications`/`item_generals`/`item_assets`/`item_tariffs`/`item_units` dengan me-remap `category_id` dan `product_line_id` ke ID baru di site target (prasyarat: kategori & lini produk terkait sudah ada di target).
  6. **Komponen Tarif (`tariff_components`)**: Menyalin komponen tarif dan memvalidasi mapping COA terhadap COA target.
  7. **Idempoten**: Mode *skip jika `code` sudah ada di target* (tanpa overwrite destruktif).
  8. **Audit**: Mencatat 1 audit entry `SITE_SETUP_CLONED` berisi `source_site_id`, `target_site_id`, dan ringkasan jumlah record yang disalin per entitas.
- **Performa & Batas Timeout HTTP**:
  - Karena `cmd/api/main.go` menetapkan `WriteTimeout: 15s`, `clone-setup` **WAJIB** memakai **bulk SQL (`INSERT ... SELECT`) atau batched inserts (`CreateInBatches`)**, bukan insert *row-by-row*—terutama saat `clone_items = true`. Jika katalog item melebihi ~1.000 item, pertimbangkan endpoint terpisah khusus clone katalog item.

### 6.2. Larangan Mutasi & Distribusi Stok Antar-Site
- Pada seluruh operasi stok (`TransferStock`, `TransferRequest`, `DistributionRequest`, `StockDistribution`), use case **WAJIB** memverifikasi:
  ```text
  fromStorage.SiteID == ctx.SiteID
  AND toStorage.SiteID == ctx.SiteID
  AND virtualStorage.SiteID == ctx.SiteID
  ```
- Jika tidak sama, transaksi ditolak dengan `422 Unprocessable Entity` (`ErrCrossSiteOperationNotAllowed`).
- **Skenario Perpindahan Barang Antar-RS**: RS B mendaftarkan RS A sebagai `Supplier` di site RS B dan memproses `PO -> GRN -> Invoice -> AP Payment` menggunakan alur Procurement normal.

---

## 7. Arsitektur RBAC, Hierarki Role, `TransferUserSite`, & Scope Lokasi

### 7.1. Perubahan Skema Auth (`internal/auth`)

**Kolom baru pada tabel `users`**:
| Kolom | Tipe | Aturan |
|---|---|---|
| `site_id` | `VARCHAR(36) REFERENCES sites(id)` | *(Ditambahkan di Fase 1)* `NOT NULL` untuk user non-`ADMIN` (termasuk `SITE_ADMIN`). Untuk `ADMIN`, opsional sebagai site default saat login (fallback ke `is_default` site). |
| `scope_version` | `INT NOT NULL DEFAULT 1` | *(Ditambahkan di Fase 1)* Dinaikkan setiap kali site user dipindahkan atau scope berubah untuk membatalkan JWT/cache lama seketika. |
| `all_storages` | `BOOLEAN NOT NULL DEFAULT FALSE` | *(Fase 4)* Jika `TRUE`, user boleh mengakses seluruh `storages` di `site_id`-nya. |
| `all_service_units` | `BOOLEAN NOT NULL DEFAULT FALSE` | *(Fase 4)* Jika `TRUE`, user boleh mengakses seluruh `service_units` di `site_id`-nya. |

**Tabel assignment baru (Fase 4)**:
1. **`user_storages`**: `(user_id, site_id, storage_id, created_at, created_by)` — `PRIMARY KEY (user_id, storage_id)`, composite FK `(site_id, storage_id) REFERENCES storages(site_id, id)`.
2. **`user_service_units`**: `(user_id, site_id, service_unit_id, created_at, created_by)` — `PRIMARY KEY (user_id, service_unit_id)`, composite FK `(site_id, service_unit_id) REFERENCES service_units(site_id, id)`.

> [!WARNING]
> **Jangan menyimpan `allowed_storage_ids` atau `allowed_service_unit_ids` di dalam JWT.**  
> Daftar scope lokasi wajib dimuat **server-side** agar pencabutan akses staf langsung berlaku seketika tanpa menunggu JWT kedaluwarsa.

### 7.2. Hierarki Role (`ADMIN` vs `SITE_ADMIN` vs Staf Operasional)

| Role | Scope Site | Wewenang Utama |
|---|---|---|
| **`ADMIN`** (Holding / Platform) | Lintas seluruh site (via header `X-Site-ID` / Site Switcher) | Mengelola `sites`, `clone-setup`, `transfer-site`, membuat/mengelola `SITE_ADMIN`, serta supervisi penuh seluruh site. |
| **`SITE_ADMIN`** (Admin RS Lokal) | **Terkunci ketat pada `users.site_id`** (dilarang lintas site) | Mengelola master data lokal, user operasional RS-nya sendiri, serta assignment `user_storages` & `user_service_units` di RS-nya. Tidak dapat mengakses rekam medis atau master RS lain, dan tidak dapat membuat role `ADMIN` maupun memindahkan user lintas site. |
| **Staf Operasional** (Dokter, Perawat, Farmasi, Logistik, Kasir, dll.) | **Terkunci ketat pada `users.site_id`** + `user_storages` / `user_service_units` | Menjalankan tugas sesuai permission & lokasi yang ditugaskan. |

### 7.3. Alur Transaksional `TransferUserSite` (`POST /api/v1/users/:id/transfer-site`)
Hanya boleh dijalankan oleh role `ADMIN` (Jalur B — atomik dalam 1 transaksi DB):
1. Validasi `target_site_id` aktif dan berbeda dari `user.site_id` saat ini.
2. **Revoke seluruh `refresh_tokens`** milik user tersebut.
3. **Bersihkan seluruh assignment lokasi lama**: hapus baris `user_storages` & `user_service_units` milik user, serta reset `all_storages = FALSE`, `all_service_units = FALSE`.
4. **Putus tautan `practitioner_id`** (`users.practitioner_id = NULL`) karena data `practitioners` (termasuk SIP) terisolasi per RS — admin site tujuan menautkannya ke record praktisi RS baru bila relevan.
5. **Update `users.site_id = target_site_id` & naikkan `scope_version = scope_version + 1`**, lalu catat audit trail `USER_SITE_TRANSFERRED` (`from_site_id`, `to_site_id`, `reason`). Riwayat `audit_logs` lama di Site asal tetap utuh.

### 7.4. Alur Resolusi Konteks Request (Site Context Middleware + Lazy `ScopeResolver`)

```mermaid
sequenceDiagram
    autonumber
    actor Client as Frontend (Svelte)
    participant MW as Auth & SiteContext Middleware
    participant Cache as UserSiteCache / DB
    participant UC as Application Use Case
    participant SR as Lazy ScopeResolver

    Client->>MW: Request + Bearer JWT + optional Header X-Site-ID
    MW->>MW: Validasi JWT (user_id, role, scope_version)
    MW->>Cache: Cek user.site_id, scope_version, site.is_active
    alt JWT scope_version != DB scope_version
        MW-->>Client: 401 Unauthorized (Sesi tidak berlaku, silakan login ulang)
    else Role == ADMIN
        MW->>MW: active_site_id = X-Site-ID (bila valid) ?? user.site_id ?? defaultSite
        MW->>UC: Inject SiteScopeContext (site_id, site_code, is_admin=true)
    else Role SITE_ADMIN / Non-ADMIN
        alt X-Site-ID dikirim DAN != user.site_id
            MW-->>Client: 403 Forbidden (Akses lintas site ditolak)
        else
            MW->>UC: Inject SiteScopeContext (site_id=user.site_id, site_code)
            opt Modul membutuhkan scope lokasi (Inventory / Klinis)
                UC->>SR: Load allowed_storage_ids / allowed_service_unit_ids
                SR-->>UC: Return scope aktif dari DB
            end
        end
    end
    UC-->>Client: Response terscope ketat
```

> **Catatan Performa**: `SiteContext Middleware` cukup melakukan 1 lookup ringan (bisa di-cache in-memory dengan invalidasi saat `TransferUserSite` / mutasi status site), sedangkan query `user_storages` / `user_service_units` hanya dipanggil secara **lazy** lewat `ScopeResolver` pada modul yang membutuhkannya (Inventory, Procurement, Klinis).

### 7.5. Matriks Enforcement Scope Lokasi (Menutup `HIGH-1` Audit Secara Penuh)

| Modul / Aksi | Validasi `site_id` | Validasi Scope Lokasi (non-`ADMIN` & `all_* = false`) |
|---|---|---|
| `GET /inventory/balances` *(saldo agregat)* | Wajib `storage.site_id == ctx.SiteID` | **Terbuka dalam `ctx.SiteID` yang sama** bagi pemegang `inventory:read` / `inventory:distribution:request` / `inventory:distribution:manage` agar staf poli dapat melihat angka stok tersedia gudang asal saat membuat DRQ. |
| `GET /inventory/balances/:id` & `/movements` | Wajib `site_id == ctx.SiteID` | **Terkunci ketat** ke `inventory:read` (bukan `inventory:distribution:request`); detail batch HNA/harga beli & kartu stok penuh hanya untuk pemegang akses saldo gudang. |
| `DRQ` Create / Edit / Propose / Cancel | `from` & `to` ∈ `ctx.SiteID` | **`to_storage_id ∈ allowed_storages`** (unit peminta). |
| `DRQ` Reject / Close | `from` & `to` ∈ `ctx.SiteID` | **`from_storage_id ∈ allowed_storages`** (gudang pengirim). |
| `DST` Create / Edit / Approve / Deliver / Cancel | `from`, `virtual`, `to` ∈ `ctx.SiteID` | **`from_storage_id ∈ allowed_storages`** (gudang pengirim). |
| `DST` Confirm / Reject | `from`, `virtual`, `to` ∈ `ctx.SiteID` | **`to_storage_id ∈ allowed_storages`** (unit penerima). |
| `GET /inventory/distribution-requests` & `/distributions` | Wajib `site_id == ctx.SiteID` | Hanya dokumen yang `from_storage_id ∈ allowed_storages OR to_storage_id ∈ allowed_storages`. |
| Pelayanan Klinis (`outpatient`, `emergency`, `inpatient`) | Wajib `site_id == ctx.SiteID` | Hanya data `service_unit_id ∈ allowed_service_units` (kecuali `all_service_units = true`). |
| `patients` & `practitioners` | Wajib `site_id == ctx.SiteID` | Terisolasi ketat per RS (UU PDP); wajib catat `audit_logs.site_id`. |
| `GET/POST/PUT/DELETE /sites`, `clone-setup`, `transfer-site` | Global / target `:id` | Khusus `ADMIN` (bukan `SITE_ADMIN`). |

### 7.6. Dampak Frontend (`web/`)
1. **Master Data RS → Site / Rumah Sakit** (`/master/site`): Halaman CRUD khusus `ADMIN` + dialog **Clone Setup**.
2. **TopBar Site Switcher**:
   - Bagi `ADMIN`: dropdown `M3Select` untuk memilih site aktif; mengganti site menyimpan pilihan lokal, mengirim header `X-Site-ID` di `authFetch`, dan me-refresh data modul aktif.
   - Bagi `SITE_ADMIN` & staf: badge statis nama & kode RS 4 karakter (tidak bisa diganti).
3. **Kelola Pengguna (`auth-users`)**:
   - Untuk `ADMIN`: dropdown Site + tombol aksi **Transfer Site** (membuka modal konfirmasi alasan transfer sesuai alur `TransferUserSite`).
   - Untuk `SITE_ADMIN`: otomatis terkunci ke site sendiri dan tidak bisa membuat/mengedit user `ADMIN`.
   - Section **Akses Gudang & Depo (`user_storages`)** (`all_storages` toggle) dan **Akses Unit Layanan (`user_service_units`)** (`all_service_units` toggle + tombol bantu *"Otomatis pilih storage milik unit layanan ini"*).

---

## 8. Strategi Migrasi Data Eksisting (Safe Rollout — `AGENTS.md §10`)

Semua perubahan schema wajib melalui file Goose migration baru tanpa mengedit `00001..00029`:

1. **Expand**:
   - Buat tabel `sites` dan seed **1 Default Site** (`code = 'RS01'`, `is_default = TRUE`).
   - Tambah kolom `site_id` (awalnya *nullable*) pada seluruh tabel target, serta `users.site_id`, `users.scope_version`, `patient_mrn_sequences`, dan `audit_logs.site_id`.
2. **Deterministic Backfill**:
   - `UPDATE <table> SET site_id = '<default-site-id>' WHERE site_id IS NULL;` secara idempoten untuk seluruh baris eksisting (termasuk inisialisasi `patient_mrn_sequences` dari `MAX(medical_record_no)` eksisting).
3. **Contract / Tighten**:
   - Ubah `site_id` menjadi `NOT NULL` (kecuali `users.site_id` untuk `ADMIN` dan `audit_logs.site_id` untuk event global).
   - Tambahkan `UNIQUE (site_id, id)` pada tabel induk kritis + **Composite Foreign Key `(site_id, ...)`**.
   - Ganti seluruh `UNIQUE INDEX` global di Bagian 4.4 menjadi komposit `(site_id, ...)`.
   - Update PK pada 4 tabel sequence transaksi (`journal_sequences`, `inventory_sequences`, `procurement_sequences`, `treasury_sequences`).
4. **Update Urutan Seeder (`cmd/seed`)**:
   ```text
   site -> auth (permissions, roles ADMIN/SITE_ADMIN, default admin) -> customer (immutable per site) -> department -> service_unit -> room -> storage (per site + virtual transit) -> practitioner -> account (per site) -> item_categories / product_lines / items (per site) -> ...
   ```

---

## 9. Roadmap Implementasi Bertahap (4 Fase)

| Fase | Deliverable Utama | Risiko / Catatan | Kriteria Selesai (DoD) |
|---|---|---|---|
| **Fase 1: Pondasi Site, User Site Isolation, Organisasi, Pasien & Nakes (UU PDP)** | Tabel `sites` (`code` exact 4 char), `users.site_id` & `scope_version`, endpoint `POST /users/:id/transfer-site`, `audit_logs.site_id` + index `(site_id, created_at DESC)`, `patient_mrn_sequences`, `site_id` + composite FK pada `departements`, `service_units`, `rooms`, `storages` (1 Virtual Transit per site), `referals`, `customer_types`, `customers` (auto-seed immutable per site), `patients`, dan `practitioners`; CRUD `internal/organization/site`; `SiteContext Middleware`; UI Master Site & TopBar Site Switcher. | Isolasi site untuk non-`ADMIN` langsung aktif 100% sejak Fase 1; menjaga kompatibilitas backfill `RS01`. | Migration naik/turun bersih di PG; buat site baru otomatis membentuk Virtual Transit, penjamin default, & MRN sequence; `ADMIN` bisa switch site & transfer user; data pasien/nakes terisolasi per `site_id`. |
| **Fase 2: Isolasi Akuntansi, Katalog Item, & Tarif + Clone Setup** | `site_id` + composite FK pada `chart_of_accounts`, `fiscal_years`, `fiscal_periods`, `journal_entries`, `item_categories`, `item_product_lines`, `items` (+ sub-tabel), `tariff_classes`, `tariff_components`, `tariff_price_plans`, `price_schemas`, `suppliers`, `supplier_items`; endpoint & UI **Clone Setup** (bulk SQL); update `journal_sequences`. | Refactor seluruh query `GetByCode` dan validasi COA agar selalu menerima `site_id`. | RSU & RSIA punya kode COA, katalog item, & periode tutup buku independen; `clone-setup` cepat (<15s) dan tidak menyalin saldo. |
| **Fase 3: Isolasi Inventory, Procurement, Treasury & Penomoran 4-Char** | `site_id` + composite FK pada seluruh tabel stok, distribusi, PR/PO/GRN/Return/Invoice, AP Payment; tolak mutasi lintas-site (`422`); update seluruh unique index idempotency & nomor dokumen; update `inventory_sequences`, `procurement_sequences`, `treasury_sequences` ke format `<PREFIX>/<SITE_CODE>/<YYYYMM>/<00001>`. | Audit menyeluruh unique index idempotency di seluruh modul. | Mutasi lintas-site ditolak backend; nomor dokumen `RS01` & `RSIA` punya counter terpisah dengan kode site 4 karakter. |
| **Fase 4: Role `SITE_ADMIN` & Scope Lokasi Intra-Site (RBAC Penuh)** | Seed role `SITE_ADMIN` + guard anti-eskalasi; `users.all_storages` & `all_service_units`; tabel `user_storages` & `user_service_units` dengan composite FK; lazy `ScopeResolver`; UI assignment di *Kelola Pengguna*; enforcement anti-BOLA penuh di inventory, distribusi, dan klinis. | Menghindari *stale scope* di JWT dan overhead query global. | Regression test membuktikan user Poli A tidak bisa mengakses/memodifikasi DRQ/DST Poli B maupun `SITE_ADMIN` RS A menyentuh data RS B (`403`). |

---

## 10. Log Keputusan Review Final (`Q1` – `Q10`)

Seluruh keputusan desain & hasil kritik teknis telah dikunci pada **25 Desember 2026**:

| ID | Topik | Keputusan Final | Catatan Alasan |
|---|---|---|---|
| **Q1** | Nasib tabel katalog `items` | **Isolasi penuh per `site_id`** | Konsisten dengan isolasi `item_product_lines` & `item_categories` per site (termasuk opsi clone setup). |
| **Q2** | Scope `customers` & `referals` | **Isolasi penuh per `site_id`** | Setiap RS mengelola debitur/penjamin, kontrak, dan faskes rujukan sendiri. |
| **Q3** | Visibilitas stok gudang asal saat buat DRQ | **Saldo agregat terlihat dalam `ctx.SiteID`** | `GET /inventory/balances` tetap terlihat dalam site yang sama; detail batch HNA/harga beli (`/:id`) & `/movements` tetap terkunci ke `inventory:read`. |
| **Q4** | User non-`ADMIN` lintas RS & Email | **1 user = 1 site; `username` & `email` tetap unique global** | Pemindahan staf antar-RS memakai alur atomik `POST /users/:id/transfer-site` (revoke token, hapus scope lama, unlink `practitioner_id`). |
| **Q5** | Format & panjang `sites.code` | **Tepat 4 karakter `[A-Z0-9]{4}`** | Seragam & ringkas untuk penomoran dokumen (cth: `DRQ/RS01/202612/00001`). |
| **Q6** | Identitas pasien (`patients` / No. RM) | **Lokal per RS (`site_id NOT NULL`)** | Kepatuhan **UU PDP (UU No. 27 Tahun 2022)**: tiap RS adalah *Data Controller* atas *informed consent* & penyimpanan data pribadi pasiennya. |
| **Q7** | Tenaga medis (`practitioners`) | **Isolasi penuh per `site_id`** | Sederhana & sesuai regulasi karena `SIP`, masa berlaku SIP, NIP, dan NIK (UU PDP) berbeda di tiap RS. |
| **Q8** | Role admin lokal RS | **Tambahkan role `SITE_ADMIN`** | Menjaga prinsip *least privilege* & UU PDP agar admin RS lokal tidak otomatis memiliki akses lintas site seperti `ADMIN` Holding. |
| **Q9** | Penempatan `users.site_id` di roadmap | **Dipindahkan ke Fase 1** | Memastikan `SiteContext Middleware` dan isolasi non-`ADMIN` nyata sejak Fase 1 selesai. |
| **Q10** | Hardening DB, penomoran, & performa | **Composite FK, sequence MRN atomik, auto-seed immutable, bulk clone, & `site_integration_credentials`** | Menutup seluruh celah unique index terlewat (`fiscal_periods`, `rooms`, `tariff_price_plans`, `price_schemas`, semua `idempotency_key`), timeout 15s, dan kebocoran secret bridging. |

---

## 11. Checklist Progress Implementasi

> Perbarui checkbox ini setiap kali satu deliverable selesai dan lolos verifikasi.

### Fase 1 — Pondasi Site, User Site Isolation, Organisasi, Pasien & Nakes (UU PDP)
- [x] Goose migration: buat tabel `sites` (`code` exact 4 char `^[A-Z0-9]{4}$`, partial unique `code` & `is_default`) dan seed Default Site (`RS01`).
- [x] Goose migration: tambah `users.site_id`, `users.scope_version`, `audit_logs.site_id` + index `idx_audit_logs_site_created`, dan tabel `patient_mrn_sequences` (backfill dari `MAX(medical_record_no)`).
- [x] Goose migration: tambah `site_id`, backfill ke `RS01`, set `NOT NULL`, ganti unique index komposit, dan tambah composite FK `(site_id, id)` pada `departements`, `service_units`, `rooms`, `storages`, `referals`, `customer_types`, `customers`, `patients`, dan `practitioners`.
- [x] Backend `internal/organization/site`: entity, repository, service, handler CRUD (`/api/v1/sites`), invariant imutabilitas `code`, proteksi hapus, serta auto-provisioning atomik (1 Virtual Transit Storage + `customer_types`/penjamin immutable + `patient_mrn_sequences`).
- [x] RBAC `internal/auth/seeder.go`: tambah izin `site:read`, `site:create`, `site:update`, `site:delete`, `site:clone` (khusus `ADMIN`).
- [x] Auth & Middleware: JWT membawa `site_id` & `scope_version`, implementasi `SiteContext Middleware` (header `X-Site-ID` khusus `ADMIN`, tolak lintas site `403` untuk non-`ADMIN`, cek `scope_version` & `site.is_active`), serta endpoint atomik `POST /api/v1/users/:id/transfer-site`.
- [x] Update modul `department`, `serviceunit`, `room`, `storage` (maks 1 virtual storage per `site_id`), `referal`, `customer`, `patient` (pakai `patient_mrn_sequences`), dan `practitioner` agar seluruh query/write ter-scope `ctx.SiteID` dan menulis `audit_logs.site_id`.
- [x] Update urutan seeder di `cmd/seed` (`site -> auth -> customer -> department -> service_unit -> room -> storage -> practitioner -> ...`).
- [x] Frontend: halaman **Master Site / Rumah Sakit** (`/master/site`) khusus `ADMIN`, **Site Switcher** di `TopBar.svelte` (badge statis 4-char untuk non-`ADMIN`), kirim header `X-Site-ID` di `authFetch`, dan aksi **Transfer Site** di *Kelola Pengguna*.
- [x] Unit & integration test Fase 1 (auto-provisioning site baru, isolasi pasien/nakes lintas site, `TransferUserSite`, sequence MRN atomik).

### Fase 2 — Isolasi Akuntansi, Katalog Item, & Tarif + Clone Setup
- [x] Goose migration: tambah `site_id`, backfill ke `RS01`, set `NOT NULL`, ganti unique index komposit, dan tambah composite FK pada `chart_of_accounts`, `fiscal_years`, `fiscal_periods` (`(site_id, period_key)`), `journal_entries`, `item_categories`, `item_product_lines`, `items` (+ sub-tabel), `tariff_classes`, `tariff_components`, `tariff_price_plans`, `price_schemas`, `suppliers`, dan `supplier_items`.
- [x] Goose migration: tambah `site_id` pada `journal_sequences` dan ubah PK ke `(site_id, prefix, period_key)`.
- [x] Update modul `accounting` (`account`, `fiscalperiod`, `journal`, `ledger`, `report`), `catalog/item`, `finance` (`tariffclass`, `tariffcomponent`, `priceplan`, `priceschema`), dan `procurement/supplier` agar seluruh query `GetByCode`, validasi COA, dan tutup buku terisolasi per `site_id`.
- [x] Implementasi `POST /api/v1/sites/:id/clone-setup` dengan **bulk SQL / batched inserts** (aman terhadap `WriteTimeout: 15s`), advisory lock per target site, mode idempoten skip-existing, remap `parent_id`/`category_id`/`product_line_id`, validasi COA target, dan audit `SITE_SETUP_CLONED`.
- [x] Frontend: dialog **Clone Setup** di halaman Master Site + sinkronisasi refresh modul saat `ADMIN` mengganti site di TopBar.
- [x] Unit & integration test Fase 2 (COA & periode tutup buku independen antara 2 site, `clone-setup` tanpa saldo, penolakan lintas site).

### Fase 3 — Isolasi Inventory, Procurement, Treasury & Penomoran 4-Char
- [x] Goose migration: tambah `site_id`, backfill ke `RS01`, set `NOT NULL`, composite FK, dan unique index komposit (nomor dokumen & seluruh `idempotency_key`) pada `stock_balances`, `inventory_idempotency_keys`, `stock_opnames`, `stock_transfer_requests`, `distribution_requests`, `stock_distributions`, `purchase_requisitions`, `purchase_orders`, `goods_receipts`, `purchase_returns`, `purchase_invoices`, `ap_payments`, dan `purchase_return_refunds`.
- [x] Goose migration: tambah `site_id` pada `inventory_sequences`, `procurement_sequences`, dan `treasury_sequences` (PK baru `(site_id, prefix, period_key)`).
- [x] Update seluruh generator nomor dokumen (`OPN`, `TRF`, `DRQ`, `DST`, `PR`, `PO`, `GRN`, `RET`, `INV`, `JRN`, `PV`) ke format `<PREFIX>/<SITE_CODE>/<YYYYMM>/<00001>`.
- [x] Update `internal/inventory` (`VirtualStorageResolver` per `site_id`, tolak mutasi/distribusi lintas site `422 ErrCrossSiteOperationNotAllowed`), `internal/procurement`, dan `internal/finance/treasury` agar seluruh transaksi ter-scope `ctx.SiteID`.
- [x] Test Fase 3 (counter nomor dokumen terpisah antar-site, penolakan mutasi lintas site, idempotency key per site).

### Fase 4 — Role `SITE_ADMIN` & Scope Lokasi Intra-Site (RBAC Penuh)
- [ ] Seed role `SITE_ADMIN` (terkunci ke `users.site_id`, guard anti-eskalasi agar tidak bisa membuat/mengubah `ADMIN`, mengakses site lain, atau memanggil `transfer-site`/`clone-setup`).
- [ ] Goose migration: tambah `users.all_storages`, `users.all_service_units`, tabel `user_storages` & `user_service_units` dengan composite FK `(site_id, storage_id)` & `(site_id, service_unit_id)`.
- [ ] Implementasi lazy `ScopeResolver` (lookup server-side, tidak ditanam di JWT) untuk modul `inventory`, `procurement`, dan klinis (`outpatient`, `emergency`, `inpatient`).
- [ ] Enforcement anti-BOLA penuh di `internal/inventory` sesuai matriks Bagian 7.5 (`DRQ`, `DST`, `GET /inventory/balances` agregat dalam `ctx.SiteID`, `/:id` & `/movements` tetap khusus `inventory:read`).
- [ ] Frontend *Kelola Pengguna*: section **Akses Gudang & Depo** (`all_storages` toggle), section **Akses Unit Layanan** (`all_service_units` toggle + tombol bantu *"Otomatis pilih storage milik unit layanan ini"*), serta penguncian UI bagi `SITE_ADMIN`.
- [ ] Regression test keamanan Fase 4 (user Poli A ditolak `403` saat mutasi DRQ/DST Poli B; `SITE_ADMIN` RS A ditolak `403` saat akses RS B).

### Verifikasi & Kualitas Lintas Fase
- [ ] Uji migration `Up -> Down -> Up` pada database PostgreSQL kosong dan upgrade dari schema `00029`.
- [ ] Catat/siapkan rencana tabel terenkripsi `site_integration_credentials` sebelum mengaktifkan bridging BPJS/SATUSEHAT multi-site.
- [ ] `gofmt`, `go vet ./...`, `go test ./...` (dan `go test -race` di environment dengan `CGO_ENABLED=1`), serta `npm run build` di `web/` lulus seluruhnya.
- [ ] Perbarui dokumentasi modul terkait (`README.md`) dan `web/AGENTS.md` bila ada pola baru yang perlu dibakukan.
