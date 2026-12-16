# Dokumentasi Modul Procurement / Procure-to-Pay (`internal/procurement`)

Panduan developer & coding agent untuk domain **Pengadaan Rumah Sakit (Supplier/PBF, Purchase Requisition, Purchase Order/Surat Pesanan, Goods Receipt, Purchase Return, dan Purchase Invoice 3-Way Matching)**. Spesifikasi lengkap siklus hidup dan skema database terdokumentasi di [PRD.md](PRD.md).

---

## 1. Sub-domain & Kepemilikan

| Package | Jalur (`AGENTS.md`) | Tanggung Jawab Utama |
|---|---|---|
| `supplier` | **Jalur A** | Master pemasok & PBF, izin CDOB, katalog harga kontrak `supplier_items` (`ItemPriceReader`), akun hutang `LIABILITY`, cek PO aktif via `ActivePOChecker`. |
| `requisition` | **Jalur B** | Usulan pengadaan (PR), Smart Reorder (`ItemStockIntelligence`), approval per-item maker-checker, tutup item, workbench `approved-items`, & alokasi/pelepasan kuota PO. |
| `purchaseorder` | **Jalur B** | PO & Surat Pesanan reguler/khusus, diskon bertingkat & bonus, biaya tambahan, workbench auto-split PR-to-PO, *Close & New PO*, serta tracking `received_qty` & `returned_qty`. |
| `receipt` | **Jalur B** | GRN reguler (`PO_RECEIPT`), Pembelian Tunai (`DIRECT_CASH`), Donasi/Hibah (`DONATION`), batch terpisah `*-BONUS` (`HPP = 0`), & Retur Pembelian ke PBF. |
| `invoice` | **Jalur B** | Faktur PBF, *3-Way Matching* (PO vs GRN `PO_RECEIPT` vs Faktur), biaya tambahan faktur, pengakuan Hutang Usaha, & Void dengan journal reversal. |

---

## 2. Wiring & Batas Antar-Modul (`cmd/api/main.go`)

- Seluruh adapter eksternal (Catalog, Storage, Department, Inventory, AccountVerifier, Journal) didefinisikan sebagai port di [ports.go](ports.go) dan diimplementasikan di [adapters.go](adapters.go).
- Untuk menghindari *circular dependency* maupun query lintas-tabel di `supplier`, `requisition`, dan `purchaseorder`, composition root [`cmd/api/main.go`](../../cmd/api/main.go) menyuntikkan:
  - `poRepo` sebagai `supplier.WithActivePOChecker(poRepo)` dan `requisition.WithOpenOrderQtyReader(poRepo)`.
  - `catalogAdapter` sebagai `requisition.WithCatalogReader(...)`.
  - `supplierService` sebagai `requisition.WithSupplierPriceReader(...)` dan `purchaseorder.WithSupplierPriceReader(...)`.
- Kebijakan Akuntansi & Stok Khusus (`00023`):
  - **Item Bonus (`is_bonus = true`)**: Masuk ke batch FEFO terpisah `*-BONUS` (maks 50 karakter) dengan `HPP = 0` dan `LineTotal = 0`, sehingga HPP batch berbayar tidak tercemar.
  - **Pembelian Tunai (`DIRECT_CASH`)**: Tanpa PO, movement `DIRECT_PURCHASE`, mengkredit COA Kas/Bank (default `1112`), dikecualikan dari 3-way AP matching.
  - **Donasi/Hibah (`DONATION`)**: Movement `DONATION_RECEIPT`. Jika nilai wajar > 0 → jurnal Debit Persediaan vs Kredit Pendapatan Hibah (default `4301`); jika nilai wajar = 0 → masuk stok dengan `HPP = 0` tanpa jurnal nol.
- Seluruh layanan menggunakan `database.TransactionManager.WithTx` dan `audit.AuditWriter` di dalam transaksi yang sama untuk menjaga konsistensi status, stok, jurnal akuntansi, dan audit trail.

---

## 3. Aturan Keamanan, Concurrency & Idempotency

- **RBAC Granular**: Setiap endpoint berada di bawah `/api/v1/procurement/*` dan dijaga `middleware.RequirePermission(...)` (`procurement:supplier:*`, `procurement:requisition:*`, `procurement:po:*`, `procurement:receipt:*`, `procurement:return:*`, `procurement:invoice:*`).
- **Pembatasan Ukuran Payload**: Seluruh DTO item (`CreatePRRequest`, `UpdatePRRequest`, `CreatePORequest`, `UpdatePORequest`, `CreateGRNRequest`, `CreateReturnRequest`, `CreateInvoiceRequest`) membatasi `Items` dengan `binding:"required,min=1,max=200"`.
- **Sanitasi Error HTTP**: Error binding JSON dan error internal tak terduga (HTTP 500) dikembalikan tanpa detail teknis mentah (`detail: nil`), sedangkan detail asli dicatat pada log server per sub-domain.
- **Maker-Checker (SoD)**: Pada `requisition.Approve` dan `purchaseorder.Approve` saat `enforceMakerChecker = true`, approver diperiksa terhadap `CreatedBy`, `UpdatedBy`, dan `SubmittedBy` secara *case-insensitive* tanpa pengecualian `"SYSTEM"`.
- **Validasi Akun COA `LIABILITY`**: Seluruh akun hutang/GR-IR/retur (`PayableCOACode`, `GRIRCOACode`, `CreditCOACode`) harus postable dan bertipe `LIABILITY`. Faktur wajib memakai `GRIRCOACode` yang sama dengan GRN yang dicocokkan (`ErrInvoiceGRIRCOAMismatch`).
- **Deterministic Row Locking & SQLSTATE Mapping**: Penguncian multi-baris (`ConsumeForPO`, `ReleaseForPO`, `ApplyReceiptQuantities`, `ApplyReturnQuantities`, `adjustGRNInvoicedQty`) mengurutkan ID baris sebelum `SELECT ... FOR UPDATE`. Pelanggaran unique index PostgreSQL (`23505` melalui [`dberr.go`](dberr.go)) dipetakan ke error domain (`ErrSupplierCodeAlreadyExists`, `ErrInvoiceDuplicateVendorNo`, `ErrDuplicateIdempotencyKey`).

---

## 4. Verifikasi & Pengujian

```powershell
# Unit test seluruh paket procurement
go test -v ./internal/procurement/...

# Verifikasi skema tag GORM terhadap migrasi SQL 00021, 00022, & 00023
go test -v ./internal/procurement -run TestSchema
```
