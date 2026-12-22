# Product Requirement Document (PRD): Inventory Stock Balances Domain

## 1. Ringkasan Eksekutif & Tujuan

Domain `internal/inventory` bertanggung jawab atas pengelolaan saldo stok fisik, kartu stok (buku besar mutasi), pelacakan nomor batch & tanggal kedaluwarsa (*expiry date*), serta manajemen kuantitas booking (*reserved quantity*) di seluruh gudang dan depo rumah sakit.

PRD ini dirancang secara **pragmatis dan terstandar**, membatasi kompleksitas berlebih (tanpa worker otomatis atau mekanisme check-in berbelit), namun tetap mempertahankan prinsip dasar keandalan data medis:
1. **Pencatatan Saldo Tunggal (Base Unit Only)**: Seluruh saldo disimpan dalam satuan terkecil produk untuk menghindari pecahan desimal.
2. **Konsep `reserved_quantity`**: Menjaga integritas ketersediaan stok saat ada alokasi resep yang belum diserahkan.
3. **Pelacakan Batch & FEFO (*First Expired, First Out*)**: Memprioritaskan pengeluaran obat dengan masa kedaluwarsa terdekat.
4. **Buku Besar Append-Only (`stock_movements`)**: Riwayat pergerakan barang tidak boleh diubah/dihapus demi keperluan audit finansial dan medis.

---

## 2. Arsitektur Data & Model Relasional

Modul inventory menghubungkan data katalog ([`internal/catalog/item`](file:///c:/laragon/www/hosim-go/internal/catalog/item)) dengan lokasi fisik penyimpanan ([`internal/organization/storage`](file:///c:/laragon/www/hosim-go/internal/organization/storage)).

```mermaid
erDiagram
    STORAGES ||--o{ STOCK_BALANCES : "lokasi gudang / depo"
    ITEMS ||--o{ STOCK_BALANCES : "katalog item (FK universal)"
    STOCK_BALANCES ||--o{ STOCK_BATCHES : "detail batch & ED"
    STOCK_BALANCES ||--o{ STOCK_MOVEMENTS : "kartu stok (append-only ledger)"
    STOCK_BATCHES ||--o{ STOCK_MOVEMENTS : "batch referensi mutasi"

    STOCK_BALANCES {
        uuid id PK
        uuid storage_id FK "Relasi ke organization storages"
        uuid item_id FK "Relasi ke catalog items"
        numeric quantity "Stok fisik riil (Base Unit)"
        numeric reserved_quantity "Stok di-booking (alokasi resep)"
        numeric min_stock "Titik batas peringatan order ulang"
        numeric max_stock "Kapasitas simpan maksimum"
        timestamp created_at
        string created_by
        timestamp updated_at
        string updated_by
    }

    STOCK_BATCHES {
        uuid id PK
        uuid stock_balance_id FK "Relasi ke saldo induk"
        string batch_number "Nomor batch dari pabrikan"
        date expired_date "Tanggal kedaluwarsa (Kunci FEFO)"
        numeric quantity "Sisa stok fisik per batch"
        numeric hna "Harga Netto Apotek resmi (acuan margin & HET)"
        numeric purchase_price "HPP / Harga beli riil satuan (dasar COGS)"
        boolean is_active "Status aktif / karantina"
    }

    STOCK_MOVEMENTS {
        uuid id PK
        uuid stock_balance_id FK
        uuid stock_batch_id FK "Nullable: Batch terkait jika ada"
        enum movement_type "Tipe transaksi pergerakan"
        numeric quantity "Mutasi: (+) Masuk, (-) Keluar"
        numeric balance_before "Saldo fisik sebelum transaksi"
        numeric balance_after "Saldo fisik sesudah transaksi"
        string reference_type "DISPENSING | PO_RECEIPT | PO_RETURN | TRANSFER | OPNAME"
        string reference_id "ID Dokumen transaksi eksternal"
        text notes "Keterangan opsional"
        timestamp created_at
        string created_by
    }
```

---

## 3. Spesifikasi Kolom & Integritas Basis Data

### 3.1 Tabel `stock_balances` (Saldo Agregat per Depo)

| Kolom | Tipe Data | Constraint | Penjelasan |
|---|---|---|---|
| `id` | `UUID` | Primary Key | UUID v7 |
| `storage_id` | `UUID` | Foreign Key, Not Null | Merujuk ke `storages.id` (Gudang/Depo) |
| `item_id` | `UUID` | Foreign Key, Not Null | Merujuk ke `items.id` |
| `quantity` | `NUMERIC(15,4)` | Not Null, Default 0 | Saldo fisik riil saat ini (selalu dalam base unit) |
| `reserved_quantity` | `NUMERIC(15,4)` | Not Null, Default 0 | Kuantitas yang sedang dibooking oleh resep/alokasi |
| `min_stock` | `NUMERIC(15,4)` | Not Null, Default 0 | Batas stok minimum |
| `max_stock` | `NUMERIC(15,4)` | Not Null, Default 0 | Batas stok maksimum |

#### Integritas Database (Constraints):
- **Unique Constraint**: `UNIQUE (storage_id, item_id)` — Memastikan hanya ada 1 baris saldo per item di satu lokasi depo.
- **Check Constraint Saldo Positif**: `CHECK (quantity >= 0)` — Mencegah stok fisik minus di level database.
- **Check Constraint Booking Valid**: `CHECK (reserved_quantity >= 0 AND reserved_quantity <= quantity)` — Mencegah kuantitas booking minus atau melebihi stok fisik riil.
- **Check Constraint Batas Min/Max**: `CHECK (max_stock = 0 OR max_stock >= min_stock)` (`chk_stock_balances_max_ge_min` pada migrasi `00022`) — Menjamin batas maksimum tidak lebih kecil dari minimum bila diaktifkan (`max_stock > 0`).

---

### 3.2 Tabel `stock_batches` (Detail Batch & FEFO)

| Kolom | Tipe Data | Constraint | Penjelasan |
|---|---|---|---|
| `id` | `UUID` | Primary Key | UUID v7 |
| `stock_balance_id` | `UUID` | Foreign Key, Not Null | Relasi ke `stock_balances.id` |
| `batch_number` | `VARCHAR(50)` | Not Null | Nomor Lot/Batch dari produsen |
| `expired_date` | `DATE` | Not Null, Index | Tanggal kedaluwarsa untuk pengurutan FEFO |
| `quantity` | `NUMERIC(15,4)` | Not Null, Default 0 | Sisa stok fisik pada batch ini |
| `hna` | `NUMERIC(15,2)` | Default 0 | Harga Netto Apotek resmi (acuan dasar formulasi harga jual & HET) |
| `purchase_price` | `NUMERIC(15,2)` | Default 0 | HPP / Harga beli bersih satuan setelah diskon faktur (dasar COGS) |
| `is_active` | `BOOLEAN` | Default true | `false` jika obat ditarik/rusak/dikarantina |

#### Catatan Finansial & Akuntansi Persediaan (HNA vs HPP / COGS):
- **`hna` (Harga Netto Apotek)**: Harga patokan resmi/katalog dari PBF sebelum diskon faktur dan PPN. Nilai ini menjadi basis penghitungan **Harga Jual Pasien / Tarif Farmasi** (`HNA * (1 + margin) + PPN`) serta kontrol kepatuhan regulasi batas HET Kemenkes RI.
- **`purchase_price` (HPP)**: Harga perolehan riil per satuan setelah dipotong diskon faktur pembelian. Nilai ini menjadi basis pengakuan beban persediaan dan penghitungan **COGS (*Cost of Goods Sold*)** saat obat dikeluarkan (`Dispense`):
  $$\text{COGS} = \text{Kuantitas Dispense} \times \text{purchase\_price (HPP)}$$

#### Integritas Database:
- **Unique Constraint**: `UNIQUE (stock_balance_id, batch_number, expired_date)`.
- **Check Constraint**: `CHECK (quantity >= 0)`.

---

### 3.3 Tabel `stock_movements` (Kartu Stok / Audit Ledger)

Tabel ini bersifat **Append-Only** (hanya `INSERT`, dilarang `UPDATE` atau `DELETE`).

| Kolom | Tipe Data | Constraint | Penjelasan |
|---|---|---|---|
| `id` | `UUID` | Primary Key | UUID v7 |
| `stock_balance_id` | `UUID` | Foreign Key, Not Null | Saldo item & lokasi terkait |
| `stock_batch_id` | `UUID` | Foreign Key, Nullable | Batch fisik yang bergerak (jika ada) |
| `movement_type` | `VARCHAR(30)` | Not Null | Jenis transaksi (`DISPENSE`, `PURCHASE_RECEIPT`, `DIRECT_PURCHASE`, `DONATION_RECEIPT`, `RETURN_REPLACEMENT`, `PURCHASE_RETURN`, `TRANSFER_IN`, `TRANSFER_OUT`, `OPNAME_ADJUSTMENT`) |
| `quantity` | `NUMERIC(15,4)` | Not Null | Nilai pergerakan: Positif (+) atau Negatif (-) |
| `balance_before` | `NUMERIC(15,4)` | Not Null | Saldo fisik sebelum mutasi |
| `balance_after` | `NUMERIC(15,4)` | Not Null | Saldo fisik setelah mutasi |
| `reference_type` | `VARCHAR(50)` | Not Null | Asal transaksi: `DISPENSING`, `PO_RECEIPT`, `DIRECT_PURCHASE`, `DONATION_RECEIPT`, `RETURN_REPLACEMENT`, `PO_RETURN`, `TRANSFER`, `OPNAME` |
| `reference_id` | `VARCHAR(36)` | Not Null | UUID referensi transaksi asal |
| `notes` | `TEXT` | Nullable | Catatan mutasi |
| `created_at` | `TIMESTAMP` | Not Null | Waktu pencatatan mutasi |
| `created_by` | `VARCHAR(50)` | Not Null | Identitas staf/user penanggung jawab |

---

### 3.4 Tabel `inventory_idempotency_keys` (Idempotency Transaksi Stok)

Menjaga keamananan retry atas operasi stok (`RECEIVE_PURCHASE`, `RETURN_PURCHASE`, `DISPENSE`, `RESERVE`, `RELEASE`, `TRANSFER`):

| Kolom | Tipe Data | Constraint | Penjelasan |
|---|---|---|---|
| `operation` | `VARCHAR(40)` | Composite Primary Key | Jenis operasi stok agar key identik tidak bertabrakan lintas operasi |
| `idempotency_key` | `VARCHAR(120)` | Composite Primary Key | Key unik dari pemanggil (`00022`: composite PK `(operation, idempotency_key)`) |
| `reference_id` | `VARCHAR(36)` | Not Null | ID dokumen/entitas target (divalidasi saat replay) |
| `response_payload` | `JSONB` | Nullable | Snapshot hasil transaksi (`*string`, ditulis SQL `NULL` bila kosong) |
| `created_at` | `TIMESTAMPTZ` | Not Null | Waktu pencatatan key |

- Replay dengan `(operation, idempotency_key)` yang sama wajib mencocokkan `reference_id` (serta parameter `storage`, `item_id`, `quantity` pada `TransferStock`). Pelanggaran mengembalikan `ErrDuplicateIdempotencyKey` (422). Unique constraint violation (PostgreSQL `23505`) pada `SaveIdempotency` juga dipetakan ke `ErrDuplicateIdempotencyKey`.

---

## 4. Mekanisme Standar Operasional Kuantitas Stok

### 4.1 Rumus Ketersediaan Bebas (`Available Quantity`)

$$\text{Available Quantity} = \text{quantity} - \text{reserved\_quantity}$$

- **Stok Fisik (`quantity`)**: Jumlah obat yang secara kasat mata ada di rak/lemari depo.
- **Stok Bebas (`Available`)**: Jumlah obat yang aman untuk diresepkan dokter lain.

---

### 4.2 Alur Dasar Transaksi Stok

#### 1. Reservasi Stok (`Reserve`)
- **Trigger**: Resep obat diterbitkan / disimpan oleh dokter.
- **Operasi Database**:
  - Validasi `SELECT ... FOR UPDATE` dengan urutan kunci `item_id` terurut secara deterministik untuk menghindari deadlock multi-baris.
  - Validasi bahwa `(quantity - reserved_quantity) >= request_qty`.
  - Naikkan kuantitas booking: `reserved_quantity = reserved_quantity + request_qty`.
  - Catat jejak audit (`AuditWriter`) dalam transaksi DB yang sama.
  - *Stok fisik (`quantity`) TIDAK berubah. Tidak mencatat `stock_movements`.*

#### 2. Penyerahan Obat (`Dispense`)
- **Trigger**: Kasir farmasi menyelesaikan penyerahan obat fisik ke pasien.
- **Operasi Database (Dalam 1 DB Transaction)**:
  - Kunci baris secara terurut (`item_id`), kurangi stok fisik: `quantity = quantity - request_qty`.
  - Lepas kuantitas booking: `reserved_quantity = reserved_quantity - request_qty`.
  - Kurangi stok batch terkait (sesuai urutan FEFO).
  - Catat kartu stok di `stock_movements` (`quantity = -request_qty`, `movement_type = 'DISPENSE'`).

#### 3. Pembatalan Resep (`Release / Cancel`)
- **Trigger**: Resep dibatalkan oleh dokter atau pasien membatalkan pengambilan.
- **Operasi Database**:
  - Mendukung `IdempotencyKey` opsional pada `ReleaseStockCommand`.
  - Lepas kuantitas booking: `reserved_quantity = reserved_quantity - request_qty`, lalu tulis jejak audit dalam transaksi yang sama.
  - *Stok fisik (`quantity`) TIDAK berubah. Stok bebas otomatis pulih.*

#### 4. Penerimaan Barang Pengadaan (`Purchase Receipt`)
- **Trigger**: Gudang menerima pengiriman barang dari PBF/Vendor melalui dokumen Goods Receipt (`POST /goods-receipts/:id/post`).
- **Operasi Database**:
  - Tambah stok fisik: `quantity = quantity + received_qty`.
  - Tambah atau buat row baru di `stock_batches` dengan kuantitas, tanggal ED, `hna`, dan `purchase_price` (HPP).
  - Catat kartu stok di `stock_movements` (`quantity = +received_qty`, `movement_type = 'PURCHASE_RECEIPT'`, `reference_type = 'PO_RECEIPT'`).

#### 5. Retur Pembelian ke PBF (`Purchase Return`)
- **Trigger**: Gudang mengembalikan barang ke PBF/Vendor karena rusak, recall, atau mendekati ED melalui dokumen Purchase Return (`POST /returns/:id/post`).
- **Operasi Database (Dalam 1 DB Transaction dengan `SELECT ... FOR UPDATE`)**:
  - Kunci row `stock_balances` dan `stock_batches` terkait.
  - Validasi batch target berstatus `is_active = TRUE`, sisa stok batch mencukupi (`batch.quantity >= return_qty`), serta stok bebas mencukupi (`(balance.quantity - balance.reserved_quantity) >= return_qty`) agar stok yang sudah dialokasikan untuk resep pasien tidak ikut terpotong.
  - Kurangi stok fisik pada `stock_balances`: `quantity = quantity - return_qty`.
  - Kurangi stok pada `stock_batches`: `quantity = quantity - return_qty`.
  - Catat kartu stok di `stock_movements` (`quantity = -return_qty`, `movement_type = 'PURCHASE_RETURN'`, `reference_type = 'PO_RETURN'`).
  - Kembalikan snapshot `purchase_price` batch pada result agar modul pengadaan/akuntansi dapat menjurnal nilai persediaan retur secara akurat.

---

## 5. Algoritma Pengeluaran Barang FEFO (*First Expired, First Out*)

Ketika melakukan pemotongan stok obat (`Dispense`), sistem memilih batch berdasarkan tanggal kedaluwarsa terdekat:

```sql
SELECT id, batch_number, expired_date, quantity
FROM stock_batches
WHERE stock_balance_id = :balance_id
  AND is_active = TRUE
  AND quantity > 0
ORDER BY expired_date ASC, created_at ASC;
```

Jika kuantitas yang dibutuhkan melebihi sisa 1 batch, sistem secara otomatis memotong batch pertama hingga habis (0), lalu melanjutkan pemotongan ke batch berikutnya (*multi-batch allocation*).

---

## 6. Desain Endpoint API & Service Interface

### 6.1 Endpoint REST API (`/api/v1/inventory`)
- `GET /api/v1/inventory/balances` (`inventory:read`): Daftar stok per depo dengan filter `storage_id`, `item_id`, `is_low_stock` (stok tersedia `< min_stock`), pagination.
- `GET /api/v1/inventory/balances/:id` (`inventory:read`): Detail saldo tertentu beserta rincian batch aktifnya (`stock_batches`).
- `GET /api/v1/inventory/balances/:id/movements` (`inventory:read`): Laporan kartu stok (buku besar riwayat mutasi); memeriksa eksistensi balance via `ExistsBalanceByID` terlebih dahulu.
- `PUT /api/v1/inventory/balances/:id/threshold` (`inventory:manage`): Pembaruan `min_stock` & `max_stock` dengan validasi `ErrInvalidThreshold` (`400 Bad Request`).
- `POST /api/v1/inventory/transfers` (`inventory:manage`): Mutasi stok antar-gudang secara FEFO dalam transaksi atomik; mengembalikan payload `TransferStockResult` berformat `snake_case` (`from_storage_id`, `to_storage_id`, `item_id`, `quantity`, `from_balance_before`, `from_balance_after`, `to_balance_before`, `to_balance_after`).
- `GET /api/v1/inventory/stock-intelligence` (`inventory:read`): Mengembalikan snapshot kecerdasan stok (`ItemStockIntelligence`: `on_hand_location`, `on_hand_all`, `min_stock`, `max_stock`, `avg_daily_usage`) berdasarkan `storage_id`, `usage_window_days`, serta daftar item untuk mendukung Smart Reorder pengadaan.

> Seluruh error tak terduga (HTTP 500) dan error validasi JSON disanitasi pada handler (`detail: nil`), sedangkan detail teknis dicatat di log server.

### 6.2 Service Contract (Jalur B Use Case)

Modul lain (`pharmacy`, `inpatient`, `procurement`) berinteraksi dengan inventory melalui port sempit yang didefinisikan pada [`contracts.go`](file:///c:/laragon/www/hosim-go/internal/inventory/contracts.go). Seluruh implementasi mutasi wajib menghormati transaksi database dari context (`database.DBFromContextOr(ctx, db)`) agar dapat berpartisipasi dalam transaksi atomik milik use case pemanggil (`database.TransactionManager.WithTx`).

Pada `ReceivePurchaseCommand`, pemanggil (`procurement/receipt`) dapat meneruskan `MovementType` dan `ReferenceType` opsional untuk membedakan mutasi penerimaan reguler (`PO_RECEIPT`), pembelian tunai (`DIRECT_PURCHASE`), penerimaan hibah/donasi (`DONATION_RECEIPT`), dan penerimaan barang pengganti retur (`RETURN_REPLACEMENT`).

```go
type PurchaseStockPort interface {
	ReceivePurchase(ctx context.Context, cmd ReceivePurchaseCommand) (*ReceivePurchaseResult, error)
	ReturnPurchase(ctx context.Context, cmd ReturnPurchaseCommand) (*ReturnPurchaseResult, error)
}

type PharmacyStockPort interface {
	ReserveStock(ctx context.Context, cmd ReserveStockCommand) error
	ReleaseStock(ctx context.Context, cmd ReleaseStockCommand) error
	DispenseStock(ctx context.Context, cmd DispenseStockCommand) (*DispenseStockResult, error)
}

type StockTransferPort interface {
	TransferStock(ctx context.Context, cmd TransferStockCommand) (*TransferStockResult, error)
}

type StockAvailabilityReader interface {
	GetAvailability(ctx context.Context, storageID, itemID string) (*StockAvailability, error)
	ListLowStock(ctx context.Context, query LowStockQuery) ([]StockAvailability, int64, error)
	GetStockIntelligence(ctx context.Context, query ReplenishmentQuery) ([]ItemStockIntelligence, error)
	ListBalancesForReplenishment(ctx context.Context, query ReplenishmentQuery) ([]ItemStockIntelligence, error)
}

type StockService interface {
	PurchaseStockPort
	PharmacyStockPort
	StockTransferPort
	StockAvailabilityReader
}
```

---

## 7. Struktur Kode & Organisasi Package

Untuk menjaga kode tetap pragmatis, mudah dipelihara, dan mencegah masalah **Circular Import** di bahasa Go, seluruh entitas inti saldo dan mutasi stok diorganisasikan dalam satu package flat di `internal/inventory`:

### 7.1 Rationale (Alasan Arsitektural)
1. **Single Aggregate Boundary**: `StockBalance`, `StockBatch`, dan `StockMovement` merupakan satu kesatuan data yang selalu di-query, divalidasi, dan di-commit dalam satu transaksi database yang sama.
2. **Bebas Circular Dependency**: Memisahkan `stockbalance` dan `stockmovement` ke dalam sub-folder berbeda akan menyebabkan ketergantungan melingkar antar-package yang dilarang oleh Go compiler.

### 7.2 Struktur Layout File

```text
internal/inventory/
├── PRD.md              <- Dokumen spesifikasi kebutuhan produk
├── README.md           <- Panduan teknis, endpoint RBAC, & operasi inventory
├── doc.go              <- Dokumentasi package inventory
├── contracts.go        <- Port sempit, command/result, enum, & sentinel error lintas-modul
├── entity.go           <- Struct domain: StockBalance, StockBatch, StockMovement (GORM tags, UUID v7)
├── dto.go              <- Request & Response DTO untuk HTTP transport
├── repository.go       <- Port & implementasi database (GORM queries, row-level locking)
├── service.go          <- Logika bisnis Jalur B: Reserve, Dispense, Release, Purchase Receipt & Return
├── handler.go          <- Gin HTTP Handler & routing endpoint stok
└── service_test.go     <- Unit testing validasi saldo, pencegahan race condition, & FEFO
```

