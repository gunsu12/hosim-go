# Product Requirement Document (PRD): Procurement (Procure-to-Pay) Domain

## 1. Ringkasan Eksekutif & Tujuan

Domain `internal/procurement` adalah modul bisnis tingkat atas (*top-level domain*) yang bertanggung jawab atas seluruh siklus **Procure-to-Pay (P2P)** rumah sakit di HOSIM-GO: pengelolaan master pemasok / Pedagang Besar Farmasi (PBF), usulan pengadaan (*Purchase Requisition* / PR), pemesanan / Surat Pesanan (*Purchase Order* / PO), penerimaan barang fisik dan BAST aset (*Goods Receipt Note* / GRN), retur pembelian ke pemasok (*Purchase Return*), serta verifikasi faktur pembelian (*Purchase Invoice* & *3-Way Matching*) untuk pengakuan Hutang Usaha (`2110`).

Pemisahan `internal/procurement` dari [`internal/inventory`](../inventory/PRD.md) dilakukan untuk menjaga batas kepemilikan data (*bounded context*), mendukung **Segregation of Duties (SoD)** sesuai standar audit dan akreditasi rumah sakit (petugas pengadaan ≠ petugas penerimaan gudang ≠ petugas keuangan), serta mengakomodasi pengadaan barang non-stok seperti aset modal (`ASSET`) dan barang/jasa umum.

### 1.1 Klasifikasi Jalur Implementasi (`AGENTS.md`)

| Sub-domain | Jalur | Alasan Arsitektural |
|---|---|---|
| `supplier` | **Jalur A** | Master data vendor/PBF; operasi CRUD, validasi NPWP/izin CDOB/termin, dan lookup akun COA hutang. |
| `requisition` | **Jalur B** | Workflow usulan pengadaan lintas departemen dengan state transition (`DRAFT -> SUBMITTED -> APPROVED -> CONVERTED`). |
| `purchaseorder` | **Jalur B** | Transaksi bisnis Surat Pesanan (PO/SP) reguler & khusus (Narkotika/Psikotropika/Prekursor), locking sisa qty saat konversi PR dan partial receiving. |
| `receipt` | **Jalur B** | Transaksi atomik penerimaan barang (GRN) & retur pembelian yang memutasi stok `inventory`, mem-posting jurnal GR-IR, dan menulis audit trail dalam satu transaksi DB. |
| `invoice` | **Jalur B** | *3-Way Matching* (PO vs GRN vs Faktur PBF), pengakuan Hutang Usaha PBF, serta ekspos kontrak read & settlement ke modul `finance`/kasir. |

### 1.2 Non-Goals (Fase 1)
- Proses *Request for Quotation* (RFQ) dan *e-Tender* / lelang multi-vendor otomatis.
- Eksekusi pembayaran keluar (*disbursement* / transfer bank / pencairan kas) ke pemasok — menjadi tanggung jawab modul `finance`/treasury yang nantinya memanggil `PayableSettlementPort`.
- Manajemen registrasi nomor inventaris detail dan jadwal penyusutan bulanan aktiva tetap setelah BAST (`item_assets`) — cukup ditangani pengadaan s.d. penerimaan & penjurnalan aset.

---

## 2. Keputusan Arsitektur

| # | Topik | Keputusan |
|---|---|---|
| **D1** | **Pemisahan Domain & Batas Kepemilikan** | `internal/procurement` berdiri sebagai modul top-level tersendiri, bukan sub-domain di dalam `internal/inventory`. `procurement` memanggil `inventory` melalui port [`InventoryStockPort`](file:///c:/laragon/www/hosim-go/internal/procurement/ports.go). Di dalam modul procurement, sub-domain `supplier` **dilarang** membaca tabel `purchase_orders` secara langsung dan menggunakan port [`ActivePOChecker`](file:///c:/laragon/www/hosim-go/internal/procurement/supplier/service.go) (`HasActiveBySupplier` yang di-wire dari `purchaseorder.Repository` di `cmd/api/main.go`). |
| **D2** | **Klasifikasi Item yang Dapat Dibeli** | Mengacu ke [`internal/catalog/item/PRD.md`](../catalog/item/PRD.md): `MEDICATION` dan `GENERAL` diterima masuk ke stok fisik `inventory` (`ReceivePurchase`); `ASSET` diterima lewat GRN sebagai BAST dan dijurnal ke akun aset (`AssetCOACode`) **tanpa** membuat kartu stok di `inventory`; `TARIFF` **dilarang** digunakan pada transaksi pengadaan (`ErrItemNotPurchasable`). |
| **D3** | **Regulasi Surat Pesanan Obat (SP)** | PO memiliki `order_category`: `REGULAR`, `NARCOTIC`, `PSYCHOTROPIC`, `PRECURSOR`, `OOT`, `ASSET`, `NON_MEDICAL`. Sesuai regulasi BPOM/Kemenkes RI: (a) item `MEDICATION` dengan `medication_type = 'Narkotika'` hanya boleh dipesan lewat PO kategori `NARCOTIC` dan 1 SP Narkotika tidak boleh dicampur golongan lain; (b) `Psikotropika` wajib di `PSYCHOTROPIC` dan `Prekursor` di `PRECURSOR`; (c) SP obat keras/prekursor/psikotropika/narkotika mewajibkan identitas Apoteker Penanggung Jawab (`pharmacist_name`, `pharmacist_sipa`) pada dokumen PO. |
| **D4** | **Multi-UOM & Snapshot Satuan** | Item dipesan/diterima menggunakan satuan pembelian (`item_units`, misal `Box`, `Carton`) dengan `conversion_factor` ke satuan terkecil (*base unit*). `purchase_requisition_items`, `purchase_order_items`, `goods_receipt_items`, dan `purchase_return_items` wajib menyimpan snapshot `unit_id`, `unit_name`, dan `conversion_factor` saat dokumen dibuat agar perubahan master katalog di masa depan tidak merusak histori transaksi. |
| **D5** | **Kalkulasi HNA, Diskon, PPN & HPP** | Harga beli disimpan pada presisi `NUMERIC(18,2)` untuk uang dan `NUMERIC(15,4)` untuk kuantitas. Saat GRN di-post untuk item stok (`MEDICATION`/`GENERAL`), procurement menghitung nilai per **base unit**:<br>- `base_qty = received_qty * conversion_factor`<br>- `hna_per_base_unit = hna_per_purchase_unit / conversion_factor`<br>- `hpp_per_base_unit = net_line_total / base_qty` (setelah diskon baris, alokasi diskon faktur proporsional bila ada, serta PPN apabila `is_tax_capitalized = TRUE`). |
| **D6** | **Kebijakan Pajak Masukan (PPN)** | Header PO, GRN, dan Invoice memiliki flag `is_tax_capitalized` (default `false` untuk RS berstatus PKP). Jika `false`, PPN Masukan dibukukan terpisah ke `purchase_tax_coa_code` pada saat faktur/GRN dan tidak menambah HPP persediaan. Jika `true` (RS non-PKP / pajak tidak dapat dikreditkan), PPN ditambahkan secara proporsional ke `hpp_per_base_unit` dan nilai persediaan. |
| **D7** | **Lokasi Gudang Penerima** | GRN wajib menunjuk `storage_id` aktif dari [`internal/organization/storage`](../organization/storage/entity.go) untuk item stok (`MEDICATION`/`GENERAL`). Storage bertipe `virtual` (`enums.StorageTypeVirtual`) **dilarang** menerima GRN langsung (`ErrStorageNotReceivable`); penerimaan fisik diarahkan ke `central` atau `depo` yang sah. |
| **D8** | **Partial Receipt, Proteksi Concurrency & Payload Guard** | Satu PO dapat diterima bertahap melalui beberapa GRN. Saat membuat/mem-post GRN, duplikat `po_item_id` diagregasi dan dikunci `SELECT ... FOR UPDATE` secara terurut (`POItemID`) agar `received_qty + current_qty <= ordered_qty` tidak dilanggar. Retur terkait `grn_item_id` secara atomik memperbarui `purchase_order_items.returned_qty` via `ApplyReturnQuantities` (`returned_qty <= received_qty`). Seluruh payload DTO transaksi (PR, PO, GRN, Return, Invoice) membatasi maksimal **200 baris item** per dokumen (`max=200`). |
| **D9** | **Akuntansi 2-Tahap (GR-IR Clearing & Validasi COA `LIABILITY`)** | Untuk menghindari selisih waktu antara kedatangan barang dan datangnya faktur PBF:<br>1. **Validasi Akun COA**: `supplier.payable_coa_code`, `grn.gr_ir_coa_code`, `return.credit_coa_code` (untuk `CREDIT_NOTE`/`GRIR_REDUCTION`), dan `invoice.gr_ir_coa_code` divalidasi postable dan wajib bertipe `LIABILITY`; sedangkan `REPLACEMENT` (`1139`) dan `CASH_REFUND` (`1129`) wajib bertipe `ASSET` (`ErrInvalidAccountType`).<br>2. **Saat GRN `POSTED`**: Diskon PO persentase maupun diskon flat pro-rata PO diperhitungkan (`discAmt <= gross`), lalu Debit Persediaan/Aset (+ PPN bila terpisah), Kredit `gr_ir_coa_code` (`2119`).<br>3. **Saat Invoice `POSTED` (*3-Way Matched*)**: `invoice.gr_ir_coa_code` wajib cocok persis dengan `grn.gr_ir_coa_code` (`ErrInvoiceGRIRCOAMismatch`). Bila ada alokasi Nota Kredit (`purchase_invoice_credit_allocations`), saldo retur `CREDIT_NOTE` dikunci & dikonsumsi atomik, lalu jurnal mem-posting Debit `gr_ir_coa_code`, selisih bila ada, Kredit akun Nota Kredit (`2118`) sebesar `credit_note_amount`, dan Kredit Hutang Usaha PBF (`2110`) sebesar `net_payable_amount = total_amount - credit_note_amount`. Jika `net_payable_amount == 0`, status bayar otomatis `PAID`. |
| **D10** | **Akuntansi Retur Pembelian Multi-Resolution (`00025`)** | `Purchase Return` mendukung 4 opsi penyelesaian (`resolution_type`):<br>1. **`CREDIT_NOTE`** (default, COA `2118` kontra-liabilitas kontrol): Boleh dibuat pasca-faktur; mendukung pembalikan PPN Masukan (`tax_percent`/`tax_amount` & `tax_return_note_number`) serta penyimpanan `vendor_credit_note_number`. Setelah `POSTED`, status menjadi `OPEN` (`PARTIALLY_APPLIED` -> `APPLIED` saat dialokasikan ke Faktur AP).<br>2. **`REPLACEMENT`** (tukar guling, COA `1139` aset kontrol): Tanpa PPN; setelah `POSTED` berstatus `AWAITING_REPLACEMENT`. Penerimaan barang pengganti dicatat lewat GRN tipe `RETURN_REPLACEMENT` (`purchase_return_id` wajib, `grn.total_amount <= remaining_replacement_amount`), mendebit Persediaan & mengkredit `1139`, lalu memutakhirkan status retur ke `PARTIALLY_REPLACED` / `REPLACED`.<br>3. **`GRIR_REDUCTION`** (retur pra-faktur, COA `2119` harus sama dengan GRN): Langsung memotong sisa qty matchable GRN (`returned_grir_qty`) agar faktur fisik PBF datang sebesar nilai neto (`SETTLED`).<br>4. **`CASH_REFUND`** (COA `1129` piutang refund): Untuk pembelian tunai / faktur lunas (`AWAITING_REFUND` -> `REFUNDED`).<br>**Anti Double-Deduction**: `goods_receipt_items` melacak `returned_qty` (semua retur) dan `returned_grir_qty` (khusus `GRIR_REDUCTION`). `GetGRNItemForMatch` menghitung `RemainingQty = received_qty - returned_grir_qty - invoiced_qty`, dan retur `CREDIT_NOTE`/`REPLACEMENT`/`CASH_REFUND` hanya dibatasi `received_qty - returned_qty`. Saat `PostReturn`, jurnal mendebit `credit_coa_code` = `total_amount` dan mengkredit Persediaan (`subtotal`) + PPN Masukan (`tax_amount`, jika `> 0`). |
| **D11** | **Tipe Jurnal `SYSTEM_PROCUREMENT` & Reversal Otomatis** | Migrasi `00021` (dengan guard rollback pada `-- +goose Down`) telah menambahkan `JournalTypeSystemProcurement = "SYSTEM_PROCUREMENT"` ke [`internal/accounting/journal`](../accounting/journal/PRD.md). `AccountingJournalPort` menyediakan `PostProcurementJournal` dan `ReverseProcurementJournal`; saat `VoidInvoice` dijalankan pada faktur `POSTED` (dengan `paid_amount == 0`), sistem secara atomik melepaskan `invoiced_qty` GRN, **mengembalikan `applied_credit_amount` pada retur `CREDIT_NOTE` (`OPEN`/`PARTIALLY_APPLIED`)**, dan membalik jurnal akuntansi. |
| **D12** | **Idempotency & Error Mapping** | Operasi kritikal (`PostGRN`, `PostReturn`, `PostInvoice`, `RecordPaymentSettlement`) wajib menyertakan `idempotency_key` unik yang divalidasi & dilindungi unique index DB (pelanggaran SQLSTATE `23505` dipetakan ke `ErrDuplicateIdempotencyKey`). Pengiriman ulang key identik untuk dokumen sama bersifat idempoten tanpa menggandakan stok atau jurnal. |
| **D13** | **Immutability Dokumen Posted** | Dokumen berstatus `POSTED`, `PARTIALLY_PAID`, `PAID`, atau `CLOSED` **haram diubah atau dihapus**. Koreksi barang hanya melalui dokumen `Purchase Return`; koreksi faktur melalui proses void/credit memo sebelum pelunasan. |
| **D14** | **Transaksi Atomik & Audit Trail** | Seluruh transisi status dokumen pengadaan, mutasi stok `inventory`, posting jurnal `accounting`, dan pencatatan `audit.AuditWriter` dijalankan dalam satu `database.TransactionManager.WithTx(ctx, ...)`. Kegagalan pada salah satu komponen wajib me-rollback seluruh transaksi. |

---

## 3. Lifecycle & State Transitions

### 3.1 Purchase Requisition (PR)

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> SUBMITTED: Submit
    DRAFT --> CANCELLED: Cancel (soft delete / void)
    SUBMITTED --> APPROVED: Approve (Maker != Approver)
    SUBMITTED --> REJECTED: Reject (reason wajib)
    APPROVED --> CONVERTED: ConvertToPO (seluruh qty dikonversi)
    CONVERTED --> APPROVED: ReleaseForPO (PO draft diubah / dibatalkan)
    APPROVED --> CANCELLED: Cancel (reason wajib, belum jadi PO)
    REJECTED --> [*]
    CONVERTED --> [*]
    CANCELLED --> [*]
```

| Transisi | Syarat Invariant |
|---|---|
| `Submit` | Minimal 1 baris item aktif (maks 200), `requested_qty > 0`, `department_id` aktif. |
| `Approve` | Hanya dari `SUBMITTED`; actor memiliki otoritas approver dan tidak boleh sama dengan `CreatedBy`, `UpdatedBy`, maupun `SubmittedBy` (tanpa pengecualian `"SYSTEM"`) jika maker-checker aktif (`ErrPRMakerCheckerViolation`). |
| `Reject` | Hanya dari `SUBMITTED`; `rejection_reason` wajib diisi. |
| `ConvertToPO` | Hanya dari `APPROVED`; baris PR dikunci `FOR UPDATE` secara terurut (`PRItemID`), memvalidasi kecocokan `ItemID`/`UnitID` (`ErrPRItemMismatch`), mengakumulasi `ordered_qty` hingga penuh menjadi `CONVERTED`, dan menulis audit. |
| `ReleaseForPO` | Dipanggil atomik oleh PO saat `UpdateDraft` mengurangi/menghapus baris PR atau `Cancel` PO; mengurangi `ordered_qty`, mengembalikan status `CONVERTED -> APPROVED` bila masih ada sisa qty, dan menulis audit. |
| `Cancel` | Dari `DRAFT` atau `APPROVED` yang belum memiliki PO aktif (`ordered_qty == 0`); `cancel_reason` wajib jika sudah `APPROVED`. |

### 3.2 Purchase Order / Surat Pesanan (PO)

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> SUBMITTED: Submit
    DRAFT --> CANCELLED: Cancel
    SUBMITTED --> APPROVED: Approve
    SUBMITTED --> DRAFT: ReturnForRevision (reason wajib)
    APPROVED --> ISSUED: IssueToSupplier
    APPROVED --> CANCELLED: Cancel (reason wajib)
    ISSUED --> PARTIALLY_RECEIVED: PostGRN (sebagian qty diterima)
    ISSUED --> RECEIVED: PostGRN (seluruh qty diterima)
    PARTIALLY_RECEIVED --> RECEIVED: PostGRN (sisa qty penuh)
    PARTIALLY_RECEIVED --> CLOSED: CloseShort (reason wajib)
    ISSUED --> CANCELLED: Cancel (reason wajib, belum ada GRN)
    RECEIVED --> CLOSED: Auto/ManualClose
    CLOSED --> [*]
    CANCELLED --> [*]
```

| Transisi | Syarat Invariant |
|---|---|
| `Create/UpdateDraft` | `DiscountPercent` & `TaxPercent` dibatasi `0..100`; duplikat `PRItemID` diagregasi & dicek kesesuaian `ItemID`/`UnitID`; pada `UpdateDraft`, delta pengurangan/penghapusan baris PR dilepas via `ReleaseForPO` dan penambahan dikonsumsi via `ConsumeForPO` secara atomik. |
| `Submit` | Supplier aktif; minimal 1 item (maks 200); kepatuhan kategori SP (`order_category` sesuai `ItemType`/`MedicationType`); jika `NARCOTIC`/`PSYCHOTROPIC`/`PRECURSOR`, `pharmacist_name` & `pharmacist_sipa` wajib terisi. |
| `Approve` | Hanya dari `SUBMITTED`; bila maker-checker aktif, approver tidak boleh sama dengan `CreatedBy`, `UpdatedBy`, maupun `SubmittedBy` (`ErrPOMakerCheckerViolation`, tanpa pengecualian `"SYSTEM"`). |
| `IssueToSupplier` | Hanya dari `APPROVED`; menerbitkan `issued_at` dan nomor SP resmi; setelah `ISSUED`, kuantitas & harga PO tidak dapat diedit langsung. |
| `PostGRN` | Hanya dari `ISSUED` atau `PARTIALLY_RECEIVED`; mengunci baris PO terurut berdasarkan `POItemID`, memperbarui `received_qty` via `ApplyReceiptQuantities`, dan menulis audit. |
| `PostReturn` | Retur yang terhubung `grn_item_id` memperbarui `returned_qty` via `ApplyReturnQuantities` (`returned_qty <= received_qty`, `ErrPOOverReturn`) dalam transaksi yang sama. |
| `CloseShort` | Menutup sisa PO yang tidak akan dikirim ulang oleh vendor; `close_reason` wajib diisi. |
| `Cancel` | Hanya diizinkan bila `received_qty == 0` dan belum ada GRN berstatus `POSTED`; otomatis melepaskan kuota `PRItemID` via `ReleaseForPO` dalam transaksi yang sama. |

### 3.3 Goods Receipt Note (GRN) & Purchase Return

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> POSTED: Post (Atomik: Stok + Jurnal GR-IR + Audit)
    DRAFT --> CANCELLED: Cancel
    POSTED --> [*]
    CANCELLED --> [*]
```

| Dokumen | Transisi `Post` Invariant |
|---|---|
| **Goods Receipt (GRN)** | Status harus `DRAFT`; `idempotency_key` unik; untuk `PO_RECEIPT`, PO berstatus `ISSUED`/`PARTIALLY_RECEIVED` dan `received_qty <= ordered_qty - received_qty`; untuk `RETURN_REPLACEMENT`, retur induk berstatus `POSTED`, bertipe `REPLACEMENT` (`AWAITING_REPLACEMENT`/`PARTIALLY_REPLACED`), dan `total_amount <= remaining_replacement_amount`; jika memuat item stok (`MEDICATION`/`GENERAL`), `storage_id` valid & bukan `virtual`, `batch_number` & `expired_date` wajib terisi. |
| **Purchase Return** | Status harus `DRAFT`; `idempotency_key` unik; `reason` wajib; `resolution_type` (`CREDIT_NOTE` \| `REPLACEMENT` \| `GRIR_REDUCTION` \| `CASH_REFUND`); item stok wajib menunjuk `batch_number` & `expired_date` valid dan tidak melebihi `available_quantity`. Bila merujuk `grn_item_id`: wajib `<= received_qty - returned_qty`, dan khusus `GRIR_REDUCTION` wajib `<= received_qty - invoiced_qty - returned_grir_qty`. |

### 3.4 Purchase Invoice (Faktur PBF / AP)

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> MATCHED: Match3Way (PO vs GRN vs Faktur)
    DRAFT --> VOIDED: Void (reason wajib)
    MATCHED --> POSTED: PostAP (Jurnal Hutang PBF 2110)
    MATCHED --> VOIDED: Void (reason wajib)
    POSTED --> PARTIALLY_PAID: RecordSettlement (0 < paid < total)
    POSTED --> PAID: RecordSettlement (paid == total)
    PARTIALLY_PAID --> PAID: RecordSettlement (paid == total)
    POSTED --> VOIDED: VoidWithReversal (belum ada pembayaran, reason wajib)
    PAID --> [*]
    VOIDED --> [*]
```

---

## 4. Arsitektur Data & Skema PostgreSQL

> Konvensi mengikuti standar migrasi HOSIM-GO (`migrations/00021_create_procurement_tables.sql` & `migrations/00022_harden_inventory_and_procurement_integrity.sql`): Primary Key `VARCHAR(36)` berisi UUID v7, timestamp `TIMESTAMPTZ` (UTC), kolom audit `created_by`/`updated_by`, soft delete terbatas pada master & dokumen `DRAFT` dengan indeks `deleted_at`, serta FK `ON DELETE RESTRICT` termasuk untuk `journal_entry_id`, `stock_batch_id`, dan `stock_movement_id`.

### 4.1 Diagram Relasional (ERD)

```mermaid
erDiagram
    SUPPLIERS ||--o{ PURCHASE_ORDERS : "dipasok oleh"
    SUPPLIERS ||--o{ PURCHASE_RETURNS : "diretur ke"
    SUPPLIERS ||--o{ PURCHASE_INVOICES : "ditagih oleh"

    PURCHASE_REQUISITIONS ||--|{ PURCHASE_REQUISITION_ITEMS : "memiliki baris"
    PURCHASE_REQUISITION_ITEMS ||--o{ PURCHASE_ORDER_ITEMS : "dikonversi menjadi"

    PURCHASE_ORDERS ||--|{ PURCHASE_ORDER_ITEMS : "memiliki baris"
    PURCHASE_ORDERS ||--o{ GOODS_RECEIPTS : "diterima melalui"
    PURCHASE_ORDER_ITEMS ||--o{ GOODS_RECEIPT_ITEMS : "realisasi penerimaan"

    GOODS_RECEIPTS ||--|{ GOODS_RECEIPT_ITEMS : "memiliki baris"
    GOODS_RECEIPTS ||--o{ PURCHASE_RETURNS : "sumber retur opsional"
    GOODS_RECEIPTS ||--o{ PURCHASE_INVOICE_ITEMS : "dasar 3-way matching"

    PURCHASE_RETURNS ||--|{ PURCHASE_RETURN_ITEMS : "memiliki baris"
    PURCHASE_INVOICES ||--|{ PURCHASE_INVOICE_ITEMS : "memiliki baris"

    SUPPLIERS {
        varchar id PK
        varchar code UK
        varchar name
        varchar supplier_type
        varchar payable_coa_code
        integer payment_term_days
        boolean is_pkp
        boolean is_active
    }

    PURCHASE_REQUISITIONS {
        varchar id PK
        varchar pr_number UK
        varchar department_id FK
        varchar target_storage_id FK
        date request_date
        varchar status
    }

    PURCHASE_ORDERS {
        varchar id PK
        varchar po_number UK
        varchar supplier_id FK
        varchar order_category
        date order_date
        varchar status
        boolean is_tax_capitalized
        numeric total_amount
    }

    GOODS_RECEIPTS {
        varchar id PK
        varchar grn_number UK
        varchar purchase_order_id FK
        varchar storage_id FK
        varchar idempotency_key UK
        varchar journal_entry_id
        varchar status
    }

    PURCHASE_RETURNS {
        varchar id PK
        varchar return_number UK
        varchar supplier_id FK
        varchar storage_id FK
        varchar idempotency_key UK
        varchar journal_entry_id
        varchar status
    }

    PURCHASE_INVOICES {
        varchar id PK
        varchar invoice_number UK
        varchar vendor_invoice_number
        varchar supplier_id FK
        varchar idempotency_key UK
        varchar journal_entry_id
        varchar status
        varchar payment_status
        numeric total_amount
        numeric paid_amount
    }
```

### 4.2 Spesifikasi Tabel Inti

#### 1. `suppliers` (Jalur A — Master PBF & Vendor)
| Kolom | Tipe Data | Constraint | Penjelasan |
|---|---|---|---|
| `id` | `VARCHAR(36)` | Primary Key | UUID v7 |
| `code` | `VARCHAR(50)` | Not Null, Partial Unique (`deleted_at IS NULL`) | Kode pemasok internal (misal `PBF-001`) |
| `name` | `VARCHAR(200)` | Not Null | Nama badan usaha PBF/vendor |
| `supplier_type` | `VARCHAR(30)` | Not Null | `PBF_FARMASI`, `ALKES`, `UMUM`, `JASA` |
| `npwp` | `VARCHAR(30)` | Nullable | Nomor Pokok Wajib Pajak |
| `pbf_license_number` | `VARCHAR(100)` | Nullable | Nomor Izin PBF / CDOB (wajib untuk `PBF_FARMASI`) |
| `pbf_license_expiry` | `DATE` | Nullable | Tanggal berlaku izin PBF |
| `is_pkp` | `BOOLEAN` | Not Null, Default false | Status Pengusaha Kena Pajak (PPN) |
| `payment_term_days` | `INTEGER` | Not Null, Default 30 | Termin kredit standar (hari, `0` = COD/Tunai) |
| `payable_coa_code` | `VARCHAR(50)` | Not Null | Kode akun COA Hutang Usaha (misal `2110`) |
| `phone` | `VARCHAR(50)` | Nullable | Telepon kantor/sales |
| `email` | `VARCHAR(150)` | Nullable | Email korespondensi PO |
| `address` | `TEXT` | Nullable | Alamat gudang/kantor PBF |
| `bank_name` | `VARCHAR(100)` | Nullable | Nama bank rekening pembayaran vendor |
| `bank_account_number` | `VARCHAR(50)` | Nullable | Nomor rekening vendor |
| `bank_account_holder` | `VARCHAR(150)` | Nullable | Nama pemilik rekening |
| `is_active` | `BOOLEAN` | Not Null, Default true | Status aktif pemasok |
| `created_at`, `created_by`, `updated_at`, `updated_by`, `deleted_at`, `deleted_by` | Audit cols | Standard HOSIM-GO | Soft delete hanya jika belum ada PO aktif |

#### 1B. `supplier_items` (Katalog Harga & Item PBF — `00023`)
- **`supplier_items`**: `id` (`VARCHAR(36)` PK), `supplier_id` (`VARCHAR(36)` FK `suppliers.id`), `item_id` (`VARCHAR(36)` FK `items.id`), `unit_id` (`VARCHAR(36)` Nullable FK `item_units.id`), `supplier_item_code` (`VARCHAR(100)`), `supplier_item_name` (`VARCHAR(200)`), `unit_price` (`NUMERIC(18,2)`), `discount_1_percent` (`NUMERIC(5,2)`), `discount_2_percent` (`NUMERIC(5,2)`), `lead_time_days` (`INTEGER`), `min_order_qty` (`NUMERIC(15,4)`), `is_preferred` (`BOOLEAN` — eksklusif per `item_id`), `is_active` (`BOOLEAN`), `last_quoted_date` (`DATE`), `notes`, audit columns.

#### 2. `purchase_requisitions` & `purchase_requisition_items`
- **`purchase_requisitions`**: `id` (`VARCHAR(36)` PK), `pr_number` (`VARCHAR(50)` Unique), `department_id` (`VARCHAR(36)` FK `departments.id`), `target_storage_id` (`VARCHAR(36)` Nullable FK `storages.id`), `product_line_id` (`VARCHAR(36)` Nullable — `00023`), `order_category` (`VARCHAR(30)` Nullable — `00023`), `is_cito` (`BOOLEAN` Not Null Default false — `00023`), `request_date` (`DATE`), `needed_by_date` (`DATE` Nullable), `priority` (`VARCHAR(20)` `NORMAL|URGENT|CITO`), `status` (`VARCHAR(20)` `DRAFT|SUBMITTED|APPROVED|REJECTED|CONVERTED|CANCELLED`), `notes` (`TEXT`), `submitted_at/by`, `approved_at/by`, `rejected_at/by`, `rejection_reason`, `cancelled_at/by`, `cancel_reason`, audit columns.
- **`purchase_requisition_items`**: `id` (`VARCHAR(36)` PK), `purchase_requisition_id` (`VARCHAR(36)` FK `ON DELETE CASCADE` khusus draft), `item_id` (`VARCHAR(36)` FK `items.id` `ON DELETE RESTRICT`), `unit_id` (`VARCHAR(36)` FK `item_units.id`), `unit_name` (`VARCHAR(50)`), `conversion_factor` (`NUMERIC(15,4)` `CHECK (conversion_factor > 0)`), `requested_qty` (`NUMERIC(15,4)` `CHECK (requested_qty > 0)`), `ordered_qty` (`NUMERIC(15,4)` Default 0 `CHECK (ordered_qty >= 0 AND ordered_qty <= requested_qty)`), `estimated_unit_price` (`NUMERIC(18,2)` Default 0), `item_status` (`VARCHAR(20)` `PENDING|APPROVED|REJECTED|CONVERTED|CLOSED` — `00023`), `rejection_reason` (`TEXT` — `00023`), `preferred_supplier_id` (`VARCHAR(36)` Nullable — `00023`), `discount_1_percent` (`NUMERIC(5,2)` — `00023`), `discount_2_percent` (`NUMERIC(5,2)` — `00023`), `specifications` (`TEXT` — `00023`), `notes` (`TEXT`).

#### 3. `purchase_orders`, `purchase_order_items`, & `purchase_order_additional_costs`
- **`purchase_orders`**: `id` (`VARCHAR(36)` PK), `po_number` (`VARCHAR(50)` Unique), `supplier_id` (`VARCHAR(36)` FK `suppliers.id` `ON DELETE RESTRICT`), `order_category` (`VARCHAR(30)` `REGULAR|NARCOTIC|PSYCHOTROPIC|PRECURSOR|OOT|ASSET|NON_MEDICAL`), `target_storage_id` (`VARCHAR(36)` Nullable FK `storages.id`), `order_date` (`DATE`), `expired_date` (`DATE` Nullable — `00023`), `expected_delivery_date` (`DATE` Nullable), `is_cito` (`BOOLEAN` Default false — `00023`), `purchase_type` (`VARCHAR(30)` `ROUTINE|NON_ROUTINE|CITO` — `00023`), `product_line_id` (`VARCHAR(36)` Nullable — `00023`), `cost_center_id` (`VARCHAR(36)` Nullable — `00023`), `delivery_term` (`VARCHAR(30)` `BUYER_WAREHOUSE|SUPPLIER_WAREHOUSE|CIF|FOB` — `00023`), `reference_number` (`VARCHAR(100)` — `00023`), `secondary_reference_number` (`VARCHAR(100)` — `00023`), `payment_term_days` (`INTEGER` Not Null), `payment_terms_note` (`TEXT` — `00023`), `use_installment_terms` (`BOOLEAN` Default false — `00023`), `is_tax_capitalized` (`BOOLEAN` Not Null Default false), `pharmacist_name` (`VARCHAR(150)` Nullable), `pharmacist_sipa` (`VARCHAR(100)` Nullable), `status` (`VARCHAR(30)`), `subtotal` (`NUMERIC(18,2)`), `discount_amount` (`NUMERIC(18,2)`), `tax_amount` (`NUMERIC(18,2)`), `additional_cost_amount` (`NUMERIC(18,2)` Default 0 — `00023`), `total_amount` (`NUMERIC(18,2)`), `issued_at/by`, `approved_at/by`, `closed_at/by`, `close_reason`, `close_reason_code` (`VARCHAR(50)` — `00023`), `replaced_by_po_id` (`VARCHAR(36)` Nullable — `00023`), `replaces_po_id` (`VARCHAR(36)` Nullable — `00023`), `cancelled_at/by`, `cancel_reason`, `notes`, audit columns.
- **`purchase_order_items`**: `id` (`VARCHAR(36)` PK), `purchase_order_id` (`VARCHAR(36)` FK `ON DELETE RESTRICT`), `pr_item_id` (`VARCHAR(36)` Nullable FK `purchase_requisition_items.id`), `item_id` (`VARCHAR(36)` FK `items.id` `ON DELETE RESTRICT`), `unit_id` (`VARCHAR(36)` FK `item_units.id`), `unit_name` (`VARCHAR(50)`), `conversion_factor` (`NUMERIC(15,4)` `CHECK (conversion_factor > 0)`), `ordered_qty` (`NUMERIC(15,4)` `CHECK (ordered_qty > 0)`), `received_qty` (`NUMERIC(15,4)` Default 0 `CHECK (received_qty >= 0 AND received_qty <= ordered_qty)`), `returned_qty` (`NUMERIC(15,4)` Default 0 `CHECK (returned_qty >= 0 AND returned_qty <= received_qty)` via `00022`), `is_bonus` (`BOOLEAN` Default false — `00023`, bonus item dipaksa total 0), `supplier_item_code` (`VARCHAR(100)` — `00023`), `budget_category` (`VARCHAR(30)` `ROUTINE|NON_ROUTINE|EMERGENCY|HIBAH` — `00023`), `unit_hna` (`NUMERIC(18,2)` Default 0 `CHECK (unit_hna >= 0)`), `unit_price` (`NUMERIC(18,2)` `CHECK (unit_price >= 0)`), `discount_percent` (`NUMERIC(5,2)` Default 0), `discount_amount` (`NUMERIC(18,2)` Default 0), `discount_2_percent` (`NUMERIC(5,2)` Default 0 — `00023`), `discount_2_amount` (`NUMERIC(18,2)` Default 0 — `00023`), `tax_percent` (`NUMERIC(5,2)` Default 0), `tax_amount` (`NUMERIC(18,2)` Default 0), `line_total` (`NUMERIC(18,2)`), `specifications` (`TEXT` — `00023`).
- **`purchase_order_additional_costs`** (`00023`): `id` (`VARCHAR(36)` PK), `purchase_order_id` (`VARCHAR(36)` FK `ON DELETE CASCADE`), `cost_type` (`VARCHAR(50)`), `description` (`VARCHAR(200)`), `amount` (`NUMERIC(18,2)`), `coa_code` (`VARCHAR(50)` Nullable).

#### 4. `goods_receipts` & `goods_receipt_items`
- **`goods_receipts`**: `id` (`VARCHAR(36)` PK), `grn_number` (`VARCHAR(50)` Unique), `receipt_type` (`VARCHAR(30)` `PO_RECEIPT|DIRECT_CASH|DONATION|RETURN_REPLACEMENT` — `00023`/`00025`), `purchase_order_id` (`VARCHAR(36)` Nullable FK `purchase_orders.id` `ON DELETE RESTRICT`), `purchase_return_id` (`VARCHAR(36)` Nullable FK `purchase_returns.id` `ON DELETE RESTRICT` — `00025`), `supplier_id` (`VARCHAR(36)` Nullable FK `suppliers.id` `ON DELETE RESTRICT`), `donor_name` (`VARCHAR(200)` Nullable — `00023`), `storage_id` (`VARCHAR(36)` Nullable FK `storages.id` — wajib jika memuat item stok), `delivery_note_number` (`VARCHAR(100)` Not Null — No. Surat Jalan/Nota/BAST), `received_date` (`DATE` Not Null), `is_tax_capitalized` (`BOOLEAN` Not Null Default false), `gr_ir_coa_code` (`VARCHAR(50)` Not Null), `cash_coa_code` (`VARCHAR(50)` Nullable — default `1112` untuk `DIRECT_CASH`), `donation_coa_code` (`VARCHAR(50)` Nullable — default `4301` untuk `DONATION`), `subtotal` (`NUMERIC(18,2)`), `discount_amount` (`NUMERIC(18,2)`), `tax_amount` (`NUMERIC(18,2)`), `additional_cost_amount` (`NUMERIC(18,2)` Default 0 — `00023`), `total_amount` (`NUMERIC(18,2)`), `status` (`VARCHAR(20)` `DRAFT|POSTED|CANCELLED`), `idempotency_key` (`VARCHAR(100)` Unique Nullable, wajib saat `POSTED`), `journal_entry_id` (`VARCHAR(36)` Nullable), `posted_at/by`, `cancelled_at/by`, `cancel_reason`, audit columns.
- **`goods_receipt_items`**: `id` (`VARCHAR(36)` PK), `goods_receipt_id` (`VARCHAR(36)` FK), `po_item_id` (`VARCHAR(36)` Nullable FK `purchase_order_items.id` `ON DELETE RESTRICT`), `item_id` (`VARCHAR(36)` FK `items.id` `ON DELETE RESTRICT`), `item_type` (`VARCHAR(20)` Snapshot), `unit_id` (`VARCHAR(36)`), `unit_name` (`VARCHAR(50)`), `conversion_factor` (`NUMERIC(15,4)`), `received_qty` (`NUMERIC(15,4)` `CHECK (received_qty > 0)`), `invoiced_qty` (`NUMERIC(15,4)` Default 0), `returned_qty` (`NUMERIC(15,4)` Default 0 — `00025`), `returned_grir_qty` (`NUMERIC(15,4)` Default 0 — `00025`, `CHECK (invoiced_qty + returned_grir_qty <= received_qty)`), `base_qty` (`NUMERIC(15,4)` `CHECK (base_qty > 0)`), `is_bonus` (`BOOLEAN` Default false — `00023`, masuk batch terpisah `*-BONUS` max 50 char dengan `base_hpp = 0`), `batch_number` (`VARCHAR(50)` Nullable — wajib untuk `MEDICATION`/`GENERAL`), `expired_date` (`DATE` Nullable — wajib untuk `MEDICATION`/`GENERAL`), `unit_hna` (`NUMERIC(18,2)`), `unit_price` (`NUMERIC(18,2)`), `discount_amount` (`NUMERIC(18,2)`), `discount_2_amount` (`NUMERIC(18,2)` Default 0 — `00023`), `tax_amount` (`NUMERIC(18,2)`), `line_total` (`NUMERIC(18,2)`), `base_hpp` (`NUMERIC(18,4)` — HPP per base unit), `stock_batch_id` (`VARCHAR(36)` Nullable), `stock_movement_id` (`VARCHAR(36)` Nullable), `serial_number` (`VARCHAR(100)` Nullable — opsional untuk `ASSET`).

#### 5. `purchase_returns` & `purchase_return_items` (`00025`)
- **`purchase_returns`**: `id` (`VARCHAR(36)` PK), `return_number` (`VARCHAR(50)` Unique), `supplier_id` (`VARCHAR(36)` FK), `goods_receipt_id` (`VARCHAR(36)` Nullable FK `goods_receipts.id`), `storage_id` (`VARCHAR(36)` FK `storages.id`), `return_date` (`DATE` Not Null), `reason` (`TEXT` Not Null), `resolution_type` (`VARCHAR(30)` `CREDIT_NOTE|REPLACEMENT|GRIR_REDUCTION|CASH_REFUND`), `settlement_status` (`VARCHAR(30)` `PENDING|OPEN|PARTIALLY_APPLIED|APPLIED|AWAITING_REPLACEMENT|PARTIALLY_REPLACED|REPLACED|AWAITING_REFUND|REFUNDED|SETTLED|CANCELLED`), `vendor_credit_note_number` (`VARCHAR(100)` Nullable), `tax_return_note_number` (`VARCHAR(100)` Nullable), `credit_coa_code` (`VARCHAR(50)` Not Null — default `2118`/`1139`/`2119`/`1129` sesuai `resolution_type`), `subtotal` (`NUMERIC(18,2)`), `tax_amount` (`NUMERIC(18,2)`), `total_amount` (`NUMERIC(18,2)`), `applied_credit_amount` (`NUMERIC(18,2)` Default 0), `replaced_amount` (`NUMERIC(18,2)` Default 0), `status` (`VARCHAR(20)` `DRAFT|POSTED|CANCELLED`), `idempotency_key` (`VARCHAR(120)` Unique Nullable), `journal_entry_id` (`VARCHAR(36)` Nullable), `posted_at/by`, audit columns.
- **`purchase_return_items`**: `id` (`VARCHAR(36)` PK), `purchase_return_id` (`VARCHAR(36)` FK), `grn_item_id` (`VARCHAR(36)` Nullable FK `goods_receipt_items.id`), `item_id` (`VARCHAR(36)` FK), `unit_id` (`VARCHAR(36)`), `unit_name` (`VARCHAR(50)`), `conversion_factor` (`NUMERIC(15,4)`), `return_qty` (`NUMERIC(15,4)` `CHECK (return_qty > 0)`), `base_qty` (`NUMERIC(15,4)` `CHECK (base_qty > 0)`), `batch_number` (`VARCHAR(50)` Not Null), `expired_date` (`DATE` Not Null), `unit_hpp_snapshot` (`NUMERIC(18,4)` Default 0), `tax_percent` (`NUMERIC(5,2)` Default 0), `tax_amount` (`NUMERIC(18,2)` Default 0), `line_total` (`NUMERIC(18,2)`), `stock_batch_id` (`VARCHAR(36)` Nullable), `stock_movement_id` (`VARCHAR(36)` Nullable).

#### 6. `purchase_invoices`, `purchase_invoice_items`, & `purchase_invoice_credit_allocations` (`00025`)
- **`purchase_invoices`**: `id` (`VARCHAR(36)` PK), `invoice_number` (`VARCHAR(50)` Unique), `vendor_invoice_number` (`VARCHAR(100)` Not Null — Unique per `supplier_id` pada faktur aktif), `tax_invoice_number` (`VARCHAR(100)` Nullable — No. Seri Faktur Pajak e-Faktur), `supplier_id` (`VARCHAR(36)` FK `suppliers.id`), `invoice_date` (`DATE` Not Null), `due_date` (`DATE` Not Null), `payable_coa_code` (`VARCHAR(50)` Not Null), `subtotal` (`NUMERIC(18,2)`), `discount_amount` (`NUMERIC(18,2)`), `tax_amount` (`NUMERIC(18,2)`), `additional_cost_amount` (`NUMERIC(18,2)` Default 0 — `00023`), `total_amount` (`NUMERIC(18,2)`), `credit_note_amount` (`NUMERIC(18,2)` Default 0 — `00025`), `paid_amount` (`NUMERIC(18,2)` Default 0 `CHECK (paid_amount + credit_note_amount <= total_amount)`), `status` (`VARCHAR(20)` `DRAFT|MATCHED|POSTED|VOIDED`), `payment_status` (`VARCHAR(20)` `UNPAID|PARTIALLY_PAID|PAID|VOIDED`), `idempotency_key` (`VARCHAR(120)` Unique Nullable), `journal_entry_id` (`VARCHAR(36)` Nullable), `posted_at/by`, audit columns.
- **`purchase_invoice_items`**: `id` (`VARCHAR(36)` PK), `purchase_invoice_id` (`VARCHAR(36)` FK), `po_item_id` (`VARCHAR(36)` FK `purchase_order_items.id`), `grn_item_id` (`VARCHAR(36)` FK `goods_receipt_items.id`), `item_id` (`VARCHAR(36)` FK `items.id`), `invoiced_qty` (`NUMERIC(15,4)` `CHECK (invoiced_qty > 0)`), `unit_price` (`NUMERIC(18,2)`), `discount_amount` (`NUMERIC(18,2)`), `tax_amount` (`NUMERIC(18,2)`), `line_total` (`NUMERIC(18,2)`), `grn_matched_amount` (`NUMERIC(18,2)`), `variance_amount` (`NUMERIC(18,2)` Default 0).
- **`purchase_invoice_credit_allocations`** (`00025`): `id` (`VARCHAR(36)` PK), `purchase_invoice_id` (`VARCHAR(36)` FK `purchase_invoices.id` `ON DELETE RESTRICT`), `purchase_return_id` (`VARCHAR(36)` FK `purchase_returns.id` `ON DELETE RESTRICT`), `return_number` (`VARCHAR(50)` Snapshot), `vendor_credit_note_number` (`VARCHAR(100)` Nullable Snapshot), `credit_coa_code` (`VARCHAR(50)` Snapshot), `allocated_amount` (`NUMERIC(18,2)` `CHECK (allocated_amount > 0)`), `created_at` (`TIMESTAMPTZ`). Unique per `(purchase_invoice_id, purchase_return_id)`.

---

## 5. Integrasi Antar-Modul, Kontrak Port & Transaksi Atomik

Seluruh boundary antar-modul diikat melalui interface Go murni tanpa ketergantungan ke package persistence atau concrete repository modul lain:

- Kontrak sisi `inventory`: [`internal/inventory/contracts.go`](file:///c:/laragon/www/hosim-go/internal/inventory/contracts.go) (`PurchaseStockPort`, `StockAvailabilityReader`, `ReceivePurchaseCommand`, `ReturnPurchaseCommand`).
- Kontrak sisi `procurement`: [`internal/procurement/ports.go`](file:///c:/laragon/www/hosim-go/internal/procurement/ports.go) (`CatalogItemReader`, `StorageReader`, `DepartmentReader`, `InventoryStockPort`, `AccountingJournalPort`, `AccountVerifier`, `PayableInvoiceReader`, `PayableSettlementPort`).
- Adapter anti-korupsi `procurement -> inventory`: [`internal/procurement/adapters.go`](file:///c:/laragon/www/hosim-go/internal/procurement/adapters.go) (`InventoryAdapter`).

### 5.1 Arah Dependency (Bebas Circular Import)

```text
internal/procurement (domain + ports + use cases)
   ├── menggunakan interface lokal di ports.go (tanpa import internal/catalog, internal/organization, internal/accounting)
   └── InventoryAdapter mengadaptasi --> internal/inventory (contracts.go)

cmd/api (composition root)
   ├── menyuntikkan adapter catalog/item    --> procurement.CatalogItemReader
   ├── menyuntikkan adapter organization    --> procurement.StorageReader & DepartmentReader
   ├── menyuntikkan procurement.InventoryAdapter --> procurement.InventoryStockPort
   └── menyuntikkan adapter accounting      --> procurement.AccountingJournalPort & AccountVerifier
```

### 5.2 Alur Transaksi Atomik: Post Goods Receipt (GRN)

```mermaid
sequenceDiagram
    autonumber
    actor Gudang as Staf Gudang
    participant UC as PostGoodsReceipt UseCase
    participant TM as TransactionManager
    participant PO as PO Repository
    participant INV as InventoryStockPort
    participant ACC as AccountingJournalPort
    participant AUD as AuditWriter

    Gudang->>UC: Execute(PostGRNCommand + IdempotencyKey)
    UC->>UC: Validasi Idempotency, CatalogItemInfo, StorageInfo (non-virtual)
    UC->>TM: WithTx(ctx, fn)
    TM->>PO: SELECT ... FOR UPDATE purchase_order_items
    PO-->>TM: Verify received_qty + qty <= ordered_qty & update received_qty
    alt Item Stok (MEDICATION / GENERAL)
        TM->>INV: ReceivePurchase(txCtx, StockReceiptInput dalam base unit & HPP)
        INV-->>TM: StockReceiptOutput (StockBatchID, StockMovementID)
    else Item Modal (ASSET)
        TM->>TM: Catat penerimaan BAST aset tanpa mutasi stok inventory
    end
    TM->>ACC: PostProcurementJournal(txCtx, Debit Persediaan/Aset + PPN, Credit GR-IR)
    ACC-->>TM: JournalEntryID & EntryNumber
    TM->>PO: Update GRN status = POSTED, simpan journal_entry_id & PO status
    TM->>AUD: Write(txCtx, GOODS_RECEIPT_POSTED)
    TM-->>UC: COMMIT
    UC-->>Gudang: GoodsReceiptResult
```

### 5.3 Alur Transaksi Atomik: Post Purchase Return

```mermaid
sequenceDiagram
    autonumber
    actor Gudang as Staf Gudang
    participant UC as PostPurchaseReturn UseCase
    participant TM as TransactionManager
    participant RET as Return Repository
    participant INV as InventoryStockPort
    participant ACC as AccountingJournalPort
    participant AUD as AuditWriter

    Gudang->>UC: Execute(PostReturnCommand + IdempotencyKey + Reason)
    UC->>TM: WithTx(ctx, fn)
    TM->>RET: Lock draft PurchaseReturn (FOR UPDATE) & cek idempotency
    TM->>INV: ReturnPurchase(txCtx, StockReturnInput dalam base unit & batch)
    Note over INV: Validasi batch aktif & available_quantity >= qty
    INV-->>TM: StockReturnOutput (UnitPurchasePrice snapshot, StockMovementID)
    TM->>ACC: PostProcurementJournal(txCtx, Debit GR-IR/Hutang PBF, Credit Persediaan)
    ACC-->>TM: JournalEntryID
    TM->>RET: Update status = POSTED, simpan unit_hpp_snapshot & stock_movement_id
    TM->>AUD: Write(txCtx, PURCHASE_RETURN_POSTED)
    TM-->>UC: COMMIT
    UC-->>Gudang: PurchaseReturnResult
```

---

## 6. Desain REST API Endpoint

Seluruh endpoint berada di bawah prefix `/api/v1/procurement` dengan middleware autentikasi dan otorisasi peran RS:

| Sub-domain | Method & Path | Jalur | Keterangan |
|---|---|---|---|
| **Suppliers** | `GET /suppliers`, `POST /suppliers`, `GET /suppliers/:id`, `PUT /suppliers/:id`, `DELETE /suppliers/:id` | A | Master PBF & vendor |
| **Supplier Items** | `GET /supplier-items`, `POST /supplier-items`, `PUT /supplier-items/:id`, `DELETE /supplier-items/:id` | A | Katalog harga kontrak PBF & flag `is_preferred` |
| **Requisitions** | `GET /requisitions`, `POST /requisitions`, `GET /requisitions/:id`, `PUT /requisitions/:id` | B | Daftar, buat, detail, edit PR `DRAFT` |
| | `GET /requisitions/low-stock-suggestions`, `GET /requisitions/reorder-suggestions` | Read | Saran stok menipis & Smart Reorder (`max(0, Target - OnHand - OpenPR - OpenPO)`) |
| | `GET /requisitions/approved-items` | Read | Workbench item PR disetujui siap diproses ke PO (`RemainingQty > 0`) |
| | `POST /requisitions/:id/submit`, `POST /requisitions/:id/approve`, `POST /requisitions/:id/reject`, `POST /requisitions/:id/cancel`, `POST /requisitions/:id/items/:item_id/close` | B | Transisi workflow PR, approval per-item, & tutup sisa baris PR |
| **Purchase Orders** | `GET /purchase-orders`, `POST /purchase-orders`, `POST /purchase-orders/from-pr-workbench`, `GET /purchase-orders/:id`, `PUT /purchase-orders/:id` | B | Buat PO langsung / konversi PR auto-split `(supplier_id, order_category)` |
| | `GET /purchase-orders/open-qty`, `POST /purchase-orders/:id/submit`, `POST /purchase-orders/:id/approve`, `POST /purchase-orders/:id/issue`, `POST /purchase-orders/:id/close`, `POST /purchase-orders/:id/close-and-new`, `POST /purchase-orders/:id/cancel` | B | Info qty sedang dipesan & transisi workflow PO termasuk *Close & New* |
| **Goods Receipts** | `GET /goods-receipts`, `POST /goods-receipts`, `PUT /goods-receipts/:id`, `POST /goods-receipts/direct-cash`, `POST /goods-receipts/donation`, `POST /goods-receipts/return-replacement`, `GET /goods-receipts/:id` | B | Draf GRN reguler (dari PO), edit draf, Pembelian Tunai (`1112`), Donasi/Hibah (`4301`), & Penerimaan Barang Pengganti (`RETURN_REPLACEMENT` -> kredit `1139`) |
| | `POST /goods-receipts/:id/post`, `POST /goods-receipts/:id/cancel` | B | Posting atomik ke `inventory` (termasuk batch `*-BONUS` HPP 0) + `accounting` |
| **Purchase Returns** | `GET /returns`, `POST /returns`, `PUT /returns/:id`, `GET /returns/:id`, `PATCH /returns/:id/credit-note` | B | Draf retur multi-resolution (`CREDIT_NOTE`/`REPLACEMENT`/`GRIR_REDUCTION`/`CASH_REFUND`), edit draf `DRAFT`, filter `only_open_credit_notes`, & pembaruan No. Nota Kredit / Nota Retur PPN |
| | `POST /returns/:id/post`, `POST /returns/:id/cancel` | B | Pengurangan stok batch + jurnal retur (+ pembalikan PPN Masukan) |
| **Purchase Invoices** | `GET /invoices`, `POST /invoices`, `GET /invoices/:id` | B | Pencatatan faktur PBF terhadap GRN beserta alokasi opsional Nota Kredit retur (`credit_allocations`) |
| | `POST /invoices/:id/match`, `POST /invoices/:id/post`, `POST /invoices/:id/void` | B | *3-way matching*, konsumsi atomik saldo Nota Kredit (`2118`), pengakuan Hutang Usaha PBF bersih (`2110`), & pelepasan saldo Nota Kredit saat Void |

---

## 7. Struktur Kode & Roadmap Implementasi Bertahap

### 7.1 Target Layout Package `internal/procurement`

```text
internal/procurement/
├── PRD.md                   <- Dokumen spesifikasi produk & arsitektur P2P
├── README.md                <- Panduan developer, batas modul, & verifikasi testing
├── doc.go                   <- Dokumentasi package procurement
├── ports.go                 <- Consumer-owned outbound & inbound cross-module ports
├── adapters.go              <- InventoryAdapter & adapter lintas-modul (Catalog, Storage, Dept, Journal)
├── adapters_test.go         <- Unit test adapter & error translation
├── dberr.go                 <- Deteksi SQLSTATE PostgreSQL (unique constraint 23505)
├── numbering.go             <- Generator nomor urut dokumen bulanan atomik
├── schema_test.go           <- Verifikasi sinkronisasi GORM tag & kolom DB
├── supplier/                <- Jalur A: entity, dto, repository, service, handler, service_test
├── requisition/             <- Jalur B: PR entity, use cases (ConsumeForPO/ReleaseForPO), repository, handler
├── purchaseorder/           <- Jalur B: PO / Surat Pesanan, validasi regulasi obat & ActivePOChecker
├── receipt/                 <- Jalur B: GRN & Purchase Return (atomik WithTx + ApplyReturnQuantities)
└── invoice/                 <- Jalur B: 3-way matching, AP Payable ports, & Void dengan journal reversal
```

### 7.2 Status Implementasi

1. **Fase 1 — Fondasi & Master Supplier (`supplier`) [Selesai]**:
   - Tabel `suppliers`, Jalur A CRUD, validasi `payable_coa_code` bertipe `LIABILITY` via `AccountVerifier`, lock `FindByIDForUpdate`, serta pengecekan PO aktif via `ActivePOChecker`.
2. **Fase 2 — Usulan & Pemesanan (`requisition` & `purchaseorder`) [Selesai]**:
   - Tabel PR & PO, saran stok menipis (`ListLowStock`), konversi PR -> PO dengan agregasi & diff release/consume terurut, pembebasan PR saat cancel PO, penegakan maker-checker, serta aturan SP Narkotika/Psikotropika/Prekursor.
3. **Fase 3 — Penerimaan & Retur (`receipt` + `inventory`) [Selesai]**:
   - Implementasi `inventory.PurchaseStockPort`, tabel GRN & Purchase Return + constraint `00022`, `JournalTypeSystemProcurement`, validasi `GoodsReceiptID`/`GRNItemID`, serta sinkronisasi `returned_qty` PO.
4. **Fase 4 — Faktur & Hutang Usaha (`invoice`) [Selesai]**:
   - Tabel `purchase_invoices`, *3-way matching* (PO vs GRN vs Faktur), validasi kesesuaian `GRIRCOACode` (eksklusi GRN `DIRECT_CASH` & `DONATION`), dukungan `additional_cost_amount`, posting Hutang PBF (`2110`), reversal jurnal otomatis saat `VoidInvoice`, dan kontrak `PayableSettlementPort`.
5. **Fase 5 — Peningkatan Operasional Pengadaan P0+P1+P2 (`00023`) [Selesai]**:
   - Katalog harga kontrak PBF (`supplier_items` & `ItemPriceReader`), Smart Reorder berbasis `ItemStockIntelligence` & `OpenPR/OpenPO`, approval per-item & penutupan sisa baris PR, PR-to-PO Workbench auto-split by `(supplier_id, order_category)`, diskon bertingkat Disc 1% + Disc 2%, item bonus (`*-BONUS`, `HPP = 0`), biaya tambahan PO, *Close & New PO*, Pembelian Tunai (`DIRECT_CASH`), dan Penerimaan Donasi/Hibah (`DONATION`).
6. **Fase 6 — Retur Pembelian Multi-Resolution & Alokasi Nota Kredit AP (`00025`) [Selesai]**:
   - Opsi penyelesaian retur (`CREDIT_NOTE`, `REPLACEMENT`, `GRIR_REDUCTION`, `CASH_REFUND`) dengan akun COA kliring standar (`2118` kontra-liabilitas kontrol, `1139` aset kontrol, `2119` GR-IR, `1129` piutang refund).
   - Pembalikan PPN Masukan (`tax_percent`/`tax_amount` & `tax_return_note_number`), pelacakan anti double-deduction (`returned_qty` vs `returned_grir_qty`), serta dukungan retur pasca-faktur.
   - Alokasi M:N Nota Kredit pada `PurchaseInvoice` (`purchase_invoice_credit_allocations` & `credit_note_amount`), jurnal bersih `Dr 2119 / Cr 2118 + Cr 2110`, auto-`PAID` saat `net_payable == 0`, reversal atomik saat `VoidInvoice`, serta GRN penerimaan barang pengganti (`RETURN_REPLACEMENT`).
