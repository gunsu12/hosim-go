# Storage (Gudang, Depo, & Lemari Penyimpanan)

Dokumentasi ini ditujukan bagi kontributor (developer dan AI agent) agar memahami konteks bisnis, integritas data, dan aturan operasional entitas `Storage` di HOSIM-GO.

---

## 1. 🎯 Gambaran & Konteks Bisnis

`Storage` mengelola seluruh titik fisik dan logis penyimpanan barang (obat, alat kesehatan, linen, perlengkapan medis, dan logistik umum) di rumah sakit. 

Manajemen persediaan rumah sakit memiliki hierarki bertingkat untuk menjamin ketersediaan obat secara cepat di dekat pasien (*point of care*) sekaligus menjaga keamanan obat berisiko tinggi (*high alert / narkotika*).

---

## 2. 🏷️ Klasifikasi Tipe Storage (`StorageType`)

Definisi enum terpusat di [`pkg/enums/storage.go`](file:///c:/laragon/www/hosim-go/pkg/enums/storage.go):

| Tipe Enum | Nilai DB | Tingkat Hierarki | Peran & Contoh Nyata |
|---|---|:---:|---|
| `StorageTypeCentral` | `central` | Tier 1 (Utama) | **Gudang Induk**: Tempat penerimaan awal barang dari distributor/PBF (cth: Gudang Sentral Farmasi, Gudang Logistik Umum). |
| `StorageTypeDepo` | `depo` | Tier 2 (Distribusi) | **Depo Pelayanan**: Satelit farmasi di unit layanan (cth: Depo Farmasi IGD, Depo Rawat Inap Lt. 2, Depo OK/IBS). |
| `StorageTypeCabinet` | `cabinet` | Tier 3 (Penyimpanan Khusus) | **Lemari / Troli**: Unit penyimpanan terkecil di ruangan (cth: Lemari Narkotika, Troli Emergensi/Resusitasi, Lemari Linen). |
| `StorageTypeVirtual` | `virtual` | Pembantu (Transit) | **Lokasi Virtual**: Menampung stok yang sedang dalam perjalanan distribusi antar-gudang sebelum dikonfirmasi oleh penerima (*In-Transit*). |

---

## 3. 📊 Relasi & Kardinalitas Data

```mermaid
erDiagram
    STORAGE ||--o{ STORAGE : "parent-child hierarchy (1:N)"
    DEPARTMENT ||--o{ STORAGE : "menaungi (opsional 1:N)"
    SERVICE_UNIT }o--|| STORAGE : "menggunakan sebagai depo operasional"

    STORAGE {
        string id PK "UUID v7"
        string name "Nama Titik Simpan (cth: Depo Ranap Lt 1)"
        string storage_type "Enum: central | depo | cabinet | virtual"
        bool is_virtual_storage "Flag eksplisit proteksi lokasi virtual"
        float capacity "Kapasitas muat maksimal"
        string storage_parent_id FK "Referensi self-join ke Storage induk"
        string departement_id FK "Departemen penanggung jawab (opsional)"
        string location "Keterangan denah/lokasi fisik"
    }
```

- **Hierarki Bertingkat (Self-Referencing)**:
  - `StorageParentID` menghubungkan `Cabinet` ke `Depo` induknya, dan `Depo` ke `Central` induknya.
- **Relasi ke Service Unit**:
  - `ServiceUnit` menunjuk ke satu `Storage` (biasanya bertipe `depo`) sebagai sumber perbekalan harian.
- **Relasi ke Department**:
  - Kolom `departement_id` bersifat opsional (*nullable*). Gudang sentral dapat berdiri independen di bawah logistik rumah sakit atau di bawah Instalasi Farmasi.

---

## 4. 📦 Alur Distribusi Persediaan (Supply Chain Workflow)

Pergerakan stok fisik di rumah sakit mengikuti siklus berikut:

```mermaid
sequenceDiagram
    autonumber
    actor Vendor as PBF / Supplier
    participant Central as Storage (Central)
    participant Virtual as Storage (Virtual Transit)
    participant Depo as Storage (Depo)
    participant Cab as Storage (Cabinet)
    actor Patient as Pasien / Pelayanan

    Vendor->>Central: Penerimaan Faktur & Barang (Stok Masuk)
    Central->>Virtual: Pengiriman Distribusi (Mutasi Antar-Gudang)
    Virtual->>Depo: Konfirmasi Penerimaan Barang (Stok Diterima)
    Depo->>Cab: Restock Lemari / Troli Emergensi
    Depo->>Patient: Dispensing Resep Obat
    Cab->>Patient: Pemakaian Obat Cito / Emergensi
```

> [!IMPORTANT]
> **Kaitan dengan Modul Inventory & Stock**:
> Batch barang dan saldo kuantitas stok **TIDAK** dicatat di entitas `Storage` ini, melainkan di modul `inventory` / `pharmacy`. Entitas `Storage` bertindak sebagai master lokasi (*location identifier*).

---

## 5. 🛡️ Invariant & Aturan Bisnis (Non-Negotiable)

1. **Integritas Siklus Hierarki (No Circular Hierarchy)**:
   - Suatu storage tidak boleh menunjuk dirinya sendiri atau turunannya sebagai `storage_parent_id`.
2. **Kapasitas Non-Negatif**:
   - `capacity` harus berupa nilai numerik `>= 0`.
3. **Integritas Penghapusan & Proteksi Lokasi Virtual (`is_virtual_storage`)**:
   - Kolom `is_virtual_storage` dijaga konsisten terhadap kolom `type` oleh database CHECK constraint `chk_storages_virtual_flag` (`(type = 'virtual' AND is_virtual_storage = TRUE) OR (type <> 'virtual' AND is_virtual_storage = FALSE)`).
   - Lokasi virtual (`is_virtual_storage = true`) bersifat permanen: **tidak dapat dihapus** (`DELETE` selalu mengembalikan HTTP `422`) dan **tidak dapat diubah menjadi tipe non-virtual** (`PUT` selalu mengembalikan HTTP `422`).
   - Dilarang menghapus Storage jika masih menaungi child storage (sub-depo/lemari) aktif.
   - Dilarang menghapus Storage jika masih memiliki saldo stok aktif di modul inventori.

---

## 6. 🌐 Endpoint REST API (`/api/v1/storages`)

- **`GET /api/v1/storages`**:
  - **Otorisasi RBAC**: Menggunakan `middleware.RequireAnyPermission("storage:read", "inventory:read", "inventory:distribution:read", "inventory:distribution:request", "inventory:distribution:manage", "inventory:distribution:confirm", "procurement:requisition:read", "procurement:po:read", "procurement:receipt:read", "procurement:return:read")` agar seluruh divisi klinis, inventory, distribusi, dan pengadaan dapat memilih lokasi gudang/depo.
  - **Query Parameters**:
    - `exclude_virtual` (`true`/`false`): Menyaring lokasi virtual transit agar tidak dipilih saat penerimaan barang/PR/PO.
    - `storage_type` (`central`, `depo`, `cabinet`, `virtual`), `departement_id`, & `search` (`ILIKE` nama/lokasi).
    - `page` & `limit` (paginasi server-side; default `200`, batas maksimum `500`).
  - **Kompatibilitas JSON**: Menyertakan field lama (`id`, `departement_id`, `name`, `storage_type`, `location`) serta field tambahan (`departement_name`, `is_virtual_storage`, `capacity`, `storage_parent_id`, `storage_parent_name`, `created_at`, `updated_at`).
- **`GET /api/v1/storages/:id`**:
  - **Otorisasi RBAC**: `RequireAnyPermission("storage:read", "inventory:read", "inventory:distribution:read")`.
- **`POST /api/v1/storages`**:
  - **Otorisasi RBAC**: `storage:create`. Memvalidasi nama, lokasi, tipe, konsistensi `is_virtual_storage`, kapasitas `>= 0`, dan keberadaan `storage_parent_id`.
- **`PUT /api/v1/storages/:id`**:
  - **Otorisasi RBAC**: `storage:update`. Berjalan atomik dalam transaksi dengan `FOR UPDATE`, menolak siklus hierarki (`422`), dan menolak penurunan status lokasi virtual (`is_virtual_storage = true`) ke tipe non-virtual (`422`).
- **`DELETE /api/v1/storages/:id`**:
  - **Otorisasi RBAC**: `storage:delete`. Soft-delete atomik dalam transaksi dengan `FOR UPDATE`: menolak tanpa syarat jika `is_virtual_storage = true` (atau `type = 'virtual'`), masih memiliki sub-storage aktif, masih tertaut ke `service_units` aktif, atau masih memiliki saldo stok aktif (`quantity > 0`) di `stock_balances` (`422`).
- **Sanitasi Error**: Kegagalan query internal mencatat error ke log server dan mengembalikan HTTP 500 standar tanpa detail SQL mentah (`detail: nil`).

---

## 7. 🌱 Default Seeder Topologi Gudang & Unit Layanan

Seeder pada [`seeder.go`](file:///c:/laragon/www/hosim-go/internal/organization/storage/seeder.go) secara idempoten membentuk hierarki storage awal rumah sakit:
1. **Gudang Utama (Central)**: `Gudang Utama Medis` dan `Gudang Utama Non-Medis`.
2. **Depo Farmasi (Depo)**: `Depo Farmasi Rawat Jalan` dan `Depo Farmasi Rawat Inap` (di bawah `Gudang Utama Medis`).
3. **Storage per Unit Layanan (`ServiceUnit`)**: Membentuk atau memperbarui lokasi penyimpanan untuk setiap `ServiceUnit` aktif (`Gudang Utama Non-Medis` untuk unit non-medis; `Depo Farmasi Rawat Inap` / `Depo Farmasi Rawat Jalan` / `Gudang Utama Medis` untuk unit medis sesuai `DepartmentType`).
4. **Keamanan Concurrency & Penamaan**: Menggunakan `pg_advisory_xact_lock(78014201)` pada PostgreSQL, timestamp UTC, serta deteksi tabrakan nama terhadap `usedStorageIDs` sebelum mutasi storage (otomatis disambiguasi dengan kode/ID unit).

---

## 8. 📂 Peta File Sumber Daya (Code Tour)

- [`entity.go`](file:///c:/laragon/www/hosim-go/internal/organization/storage/entity.go): Definisi struct `Storage`, relasi self-join parent, relasi `Department`, dan hook auto-UUID.
- [`repository.go`](file:///c:/laragon/www/hosim-go/internal/organization/storage/repository.go): Query dan persistensi master storage berbasis context & transaction propagation.
- [`service.go`](file:///c:/laragon/www/hosim-go/internal/organization/storage/service.go): Business rules CRUD, validasi hierarki anti-siklus, dan guard penghapusan atomik.
- [`service_test.go`](file:///c:/laragon/www/hosim-go/internal/organization/storage/service_test.go): Unit test validasi, hierarki melingkar, dan guard penghapusan.
- [`handler.go`](file:///c:/laragon/www/hosim-go/internal/organization/storage/handler.go): HTTP handler CRUD `/storages`, RBAC, & sanitasi error.
- [`seeder.go`](file:///c:/laragon/www/hosim-go/internal/organization/storage/seeder.go): Seeder idempoten gudang utama, depo farmasi, dan storage unit layanan.
- [`seeder_test.go`](file:///c:/laragon/www/hosim-go/internal/organization/storage/seeder_test.go): Unit test resolusi parent storage, penamaan, dan guard disambiguasi.
- [`doc.go`](file:///c:/laragon/www/hosim-go/internal/organization/storage/doc.go): Dokumentasi ringkas package storage.