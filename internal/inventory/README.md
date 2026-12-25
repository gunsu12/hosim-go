# Dokumentasi Modul Inventory & Stok FEFO (`internal/inventory`)

Panduan teknis untuk developer dan AI agent mengenai domain **Manajemen Saldo Stok, Batch FEFO, Kartu Stok, Threshold, dan Mutasi Antar-Depo** di HOSIM-GO. Spesifikasi produk dan model relasional lengkap terdokumentasi pada [PRD.md](PRD.md).

---

## 1. Ikhtisar Arsitektur (Jalur B)

`internal/inventory` adalah *single source of truth* untuk saldo fisik persediaan rumah sakit (`stock_balances`, `stock_batches`, `stock_movements`, dan `inventory_idempotency_keys`):

- **Base Unit Only**: Seluruh kuantitas di tabel inventory disimpan dalam satuan terkecil (*base unit*) item katalog.
- **Kunci Deterministik (`SELECT ... FOR UPDATE`)**: Operasi multi-baris (`ReceivePurchase`, `ReturnPurchase`, `ReserveStock`, `ReleaseStock`, `DispenseStock`, `TransferStock`) mengurutkan `item_id` secara deterministik sebelum penguncian baris guna mencegah deadlock konkuren, sambil menjaga urutan indeks output untuk pemanggil (*caller*).
- **Idempotency Terisolasi**: `inventory_idempotency_keys` menggunakan Composite Primary Key `(operation, idempotency_key)` dengan validasi kesesuaian `reference_id` (dan parameter transfer) serta `response_payload JSONB` nullable (`*string`).
- **Audit Trail Atomik**: Reservasi, pelepasan stok, pembaruan threshold, dan mutasi stok fisik menulis catatan `audit.AuditWriter` dalam transaksi DB yang sama.

---

## 2. Daftar Endpoint REST API (`/api/v1/inventory`)

| Method | Endpoint | Hak Akses (RBAC) | Keterangan |
|---|---|---|---|
| `GET` | `/api/v1/inventory/balances` | `inventory:read` | Daftar saldo stok terpaginasi (`storage_id`, `item_id`, `is_low_stock`). |
| `GET` | `/api/v1/inventory/balances/:id` | `inventory:read` | Detail saldo dan rincian batch aktif (`stock_batches`). |
| `GET` | `/api/v1/inventory/balances/:id/movements` | `inventory:read` | Kartu stok (buku besar mutasi); mengecek eksistensi saldo via `ExistsBalanceByID`. |
| `PUT` | `/api/v1/inventory/balances/:id/threshold` | `inventory:manage` | Ubah `min_stock` & `max_stock` (`ErrInvalidThreshold` bila invalid -> `400`). |
| `POST` | `/api/v1/inventory/transfers` | `inventory:manage` | Mutasi stok antar-gudang berbasis FEFO (`TransferStockResult` berformat `snake_case`). |
| `GET/POST` | `/api/v1/inventory/distribution-requests` | `inventory:distribution:read` / `request` / `manage` | Daftar (read/request/manage) & buat draf permintaan distribusi unit (`OPEN`). |
| `GET/PUT` | `/api/v1/inventory/distribution-requests/:id` | `inventory:distribution:read` / `request` / `manage` | Detail & revisi draf permintaan distribusi (`OPEN`). |
| `POST` | `/api/v1/inventory/distribution-requests/:id/{propose,reject,close,cancel}` | `request` / `manage` | Siklus permintaan: `OPEN -> PROPOSED -> PROCESSED -> CLOSED` (atau `REJECTED` / `CANCELLED`). |
| `GET` | `/api/v1/inventory/distributions/available-batches` | `inventory:distribution:read` / `manage` | Daftar batch aktif FEFO untuk picking manual staf gudang. |
| `GET/POST` | `/api/v1/inventory/distributions` | `read` / `manage` / `confirm` / `request` | Daftar (role terkait) & buat dokumen distribusi/SBBK (dari permintaan atau langsung/push). |
| `GET/PUT` | `/api/v1/inventory/distributions/:id` | `read` / `manage` / `confirm` / `request` | Detail & revisi picking batch draf distribusi (`OPEN`). |
| `POST` | `/api/v1/inventory/distributions/:id/{approve,deliver,cancel}` | `inventory:distribution:manage` | Setujui (`OPEN -> APPROVED`), kirim ke **Lokasi Virtual Transit** (`APPROVED -> DELIVERED`), atau batalkan. |
| `POST` | `/api/v1/inventory/distributions/:id/{confirm,reject}` | `inventory:distribution:confirm` / `inventory:manage` | Konfirmasi penerimaan penuh/parsial (selisih otomatis kembali ke gudang asal) atau tolak penuh (`DELIVERED -> CONFIRMED / REJECTED`). |

Error internal (500) dan kegagalan binding JSON disanitasi dari respons HTTP klien (`detail: nil`) dan dicatat ke server log.

---

## 3. Kontrak Port Lintas-Modul (`contracts.go`)

Modul lain wajib berinteraksi melalui port sempit di [contracts.go](contracts.go):
- **`PurchaseStockPort`**: `ReceivePurchase` & `ReturnPurchase` (diadaptasi modul `procurement`).
- **`PharmacyStockPort`**: `ReserveStock`, `ReleaseStock`, & `DispenseStock`.
- **`StockTransferPort`**: `TransferStock`.
- **`StockAvailabilityReader`**: `GetAvailability` & `ListLowStock`.

Seluruh port berpartisipasi otomatis dalam transaksi `database.TransactionManager.WithTx(ctx, ...)` via `database.DBFromContextOr(ctx, db)`.

---

## 4. Peta File & Verifikasi

- [PRD.md](PRD.md): Spesifikasi arsitektur data, skema tabel, & mekanisme FEFO.
- [contracts.go](contracts.go): Interface port, DTO command/result lintas-modul, & sentinel error.
- [entity.go](entity.go): Entitas `StockBalance`, `StockBatch`, `StockMovement`, & `InventoryIdempotencyKey`.
- [repository.go](repository.go): Query GORM ter-context, row locking `FOR UPDATE`, & idempotency persistence.
- [service.go](service.go): Implementasi use case atomik, FEFO deduction, & audit trail.
- [handler.go](handler.go): HTTP transport Gin, mapping status code, & sanitasi error.
- [distribution_entity.go](distribution_entity.go), [distribution_dto.go](distribution_dto.go), [distribution_repository.go](distribution_repository.go), [distribution_service.go](distribution_service.go), [distribution_handler.go](distribution_handler.go): Domain permintaan distribusi (`DRQ`), distribusi gudang/SBBK (`DST`), transit virtual exact-batch, & konfirmasi penerimaan penuh/parsial/tolak.
- [distribution_service_test.go](distribution_service_test.go): Unit & HTTP handler test alur distribusi lengkap melalui lokasi virtual transit.
- [service_test.go](service_test.go): Unit test saldo, FEFO, threshold, & isolasi idempotency.

```powershell
go test -v ./internal/inventory/...
```
