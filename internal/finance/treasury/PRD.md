# Product Requirement Document (PRD): AP Payment & Supplier Disbursement (Treasury)

## 1. Ringkasan Eksekutif & Tujuan

Sub-modul `internal/finance/treasury` adalah **mesin pembayaran hutang pemasok dan pencairan kas/bank (*Accounts Payable Payment / Supplier Disbursement*)** di HOSIM-GO. Modul ini menjadi penutup siklus **Procure-to-Pay (P2P)** dari [`internal/procurement`](../../procurement/PRD.md) ke [`internal/accounting/journal`](../../accounting/journal/PRD.md) sehingga petugas keuangan rumah sakit **tidak perlu melakukan jurnal manual** untuk membayar faktur PBF maupun vendor lainnya.

PRD ini dirancang sesuai prinsip Clean Architecture dan aturan audit di `AGENTS.md` serta `web/AGENTS.md`:

1. **Zero Manual Journal untuk Pelunasan Hutang**: Pembayaran faktur PBF otomatis menerbitkan jurnal sistem (`SYSTEM_TREASURY`) dan memperbarui status pelunasan faktur secara atomik dalam satu transaksi database.
2. **Sinkronisasi Mutlak Sub-Ledger AP vs Buku Besar (GL)**: Total saldo akun Hutang Usaha PBF (`2110`) di Neraca selalu identik dengan total sisa hutang (`total_amount - credit_note_amount - paid_amount`) pada tabel `purchase_invoices` di modul `procurement`, diperkuat penguncian `is_control_account = true` pada akun `2110` dan akun kliring Nota Kredit (`2118`) serta direkomendasikan pula pada seluruh `payable_coa_code` kustom pemasok lainnya. Migrasi saldo awal hutang PBF **tidak** dilakukan melalui jurnal manual `OPENING` ke akun kontrol `2110` (karena otomatis diblokir oleh `ensureManualAccountsAllowed`), melainkan melalui migrasi faktur terbuka / alat *opening sub-ledger* agar GL dan AP sub-ledger sinkron sejak hari pertama.
3. **Pembayaran Multi-Faktur & Parsial**: Mendukung satu dokumen *Payment Voucher* (PV) untuk melunasi 1 hingga 200 faktur milik satu pemasok, baik pelunasan penuh maupun cicilan bertahap, dengan proteksi anti-*double payment* melalui *pending/reserved allocation guard*.
4. **Kontrol Internal (*Maker-Checker / Segregation of Duties*)**: Menegakkan pemisahan wewenang pembuat/pengubah/pengaju draf (*maker*) dari pejabat penyetuju pencairan (`Approve` / *checker*), serta pemisahan pengeksekusi `PostPayment` dari pembatal `VoidPayment` ketika `enforceMakerChecker` aktif (selaras dengan D7 dan konfigurasi RBAC).
5. **Reversal Atomik Saat Pembatalan (*Void*)**: Pembatalan pembayaran yang sudah `POSTED` membalik jurnal `SYSTEM_TREASURY` sekaligus mengembalikan `paid_amount` dan `payment_status` faktur secara atomik dan idempoten dengan pencatatan `reversal_date` yang eksplisit.

### 1.1 Klasifikasi Jalur Implementasi (`AGENTS.md`)

| Operasi | Jalur | Alasan Arsitektural |
|---|---|---|
| Pembuatan, pengubahan draf, submit, approve, reject, return, cancel, post, dan void `AP Payment` | **Jalur B** | Transaksi finansial dengan state machine ketat, maker-checker, orkestrasi lintas-modul (`procurement`, `accounting`, `audit`), dan *transaction boundary* atomik via `TransactionManager.WithTx`. |
| Daftar hutang terbuka (*Open Payables*), *AP Aging*, dan ringkasan KPI kas keluar | **Read/Query Path** | Query read-only terpaginasi/teragregasi dan ter-scope tanpa membangun aggregate write penuh. |

> **Catatan Ownership Modul (`AGENTS.md` §11 & §20):** Penempatan sub-modul `treasury` di bawah `internal/finance` memperluas batas ownership modul `finance` (yang semula berfokus pada master *payer*/tarif/kebijakan harga). Oleh karena itu, [`AGENTS.md`](../../../AGENTS.md) §11 dan [`internal/finance/README.md`](../README.md) **wajib** diperbarui bersamaan pada fase implementasi untuk mendokumentasikan ownership *AP Payment & Supplier Disbursement*.

### 1.2 Non-Goals (Fase 1)

- Integrasi API transfer bank *Host-to-Host* (H2H), *payroll* bank, atau BI-FAST otomatis.
- Rekonsiliasi rekening koran bank otomatis (impor MT940 / CSV *bank statement*).
- Pencairan kas/bank non-AP (penggajian, *reimbursement* staf, atau pengisian kas kecil operasional umum) — direncanakan pada **Fase 2** `internal/finance/treasury`.
- Penjatahan/alokasi pembayaran mata uang asing (*multi-currency FX gain/loss*) — Fase 1 menggunakan mata uang `IDR`.
- Pemotongan langsung Nota Kredit (`Purchase Return` tipe `CREDIT_NOTE`) di level *Payment Voucher* / pencairan kas — sesuai alur standar `PO -> GRN -> Retur (Nota Kredit) -> Terbitkan AP (- Nota Kredit) -> Treasury` (`00025`), Nota Kredit sudah dikompensasikan saat penerbitan Faktur Pembelian (`purchase_invoices.credit_note_amount`) melalui akun kontrol `2118`, sehingga modul `treasury` cukup melunasi sisa hutang bersih (`total_amount - credit_note_amount - paid_amount`).
- Alur kliring 2-tahap untuk Bilyet Giro / Cek Mundur (*Giro Belum Cair / Post-dated Cheques Payable*) — pada Fase 1, pembayaran `GIRO_CHEQUE` hanya boleh di-`POSTED` pada tanggal kliring/pencairan aktual di bank (`payment_date <= hari ini`).
- *Tiered approval limit* berbasis plafon nominal (mis. batas nominal persetujuan Manajer vs Direktur).
- Pemecahan potongan PPh per-baris faktur & penerbitan e-Bupot otomatis (Fase 1 menyimpan potongan PPh di header voucher beserta atribut jejak `withholding_tax_type` dan `withholding_tax_ref`).

---

## 2. Keputusan Arsitektur (D1–D12)

| # | Topik | Keputusan |
|---|---|---|
| **D1** | **Batas Modul, Kepemilikan Data & Sterilitas Dependency** | `internal/finance/treasury` berdiri sebagai sub-domain di bawah `internal/finance` dan menjadi satu-satunya pemilik mutasi tabel `ap_payments`, `ap_payment_allocations`, dan `treasury_sequences`. Core package `internal/finance/treasury` (domain, entity, use cases, dan consumer-owned `ports.go`) **dilarang** mengimpor `gorm`, `gin`, `internal/procurement/*`, maupun `internal/accounting/*`, serta dilarang membaca/mengubah tabel `purchase_invoices`, `purchase_invoice_settlements`, atau `journal_entries` secara langsung. Seluruh adapter lintas-modul ditempatkan di sub-package terpisah `internal/finance/treasury/adapter` atau di composition root `cmd/api`. |
| **D2** | **Validasi Akun Kas/Bank (`is_treasury_account`)** | Kolom `treasury_coa_code` wajib menunjuk akun COA aktif, `is_postable = true`, bertipe `ASSET`, dan **`is_treasury_account = true`** (sesuai kontrak di [`internal/accounting/PRD.md`](../../accounting/PRD.md)). Pelanggaran ditolak dengan `ErrInvalidTreasuryAccount`. |
| **D3** | **Penguncian Akun Kontrol (`is_control_account`) & Implikasi `OPENING`** | Aktifkan `is_control_account = true` pada akun Hutang Usaha PBF (`2110`) melengkapi akun GR-IR (`2119`). Guard `ensureManualAccountsAllowed` di [`internal/accounting/journal/service.go`](../../accounting/journal/service.go) otomatis memblokir jurnal manual (termasuk `JournalTypeOpening`, karena `OPENING` termasuk `IsManualAllowed()`) ke akun `2110` sehingga saldo GL dan AP sub-ledger tidak pernah menyimpang. Saldo awal hutang PBF wajib dimasukkan melalui migrasi faktur terbuka / mekanisme *opening sub-ledger*, dan penguncian `is_control_account = true` juga direkomendasikan untuk setiap `payable_coa_code` kustom pemasok lain. |
| **D4** | **Tipe Jurnal `SYSTEM_TREASURY` & Prefix `"TRS"`** | Migrasi `00024` menambahkan enum `JournalTypeSystemTreasury = "SYSTEM_TREASURY"` ke [`internal/accounting/journal`](../../accounting/journal/PRD.md) dan memperluas `CHECK` constraint `journal_entries.entry_type` (dilengkapi guard rollback aman pada `-- +goose Down`). Selain itu, `GenerateNextEntryNumber` di [`internal/accounting/journal/repository.go`](../../accounting/journal/repository.go) **wajib** menambahkan `case JournalTypeSystemTreasury: prefix = "TRS"` (format `TRS/YYYYMM/00001`) agar nomor jurnal treasury tidak jatuh ke prefix default `"JV"`. |
| **D5** | **Pembayaran Multi-Faktur, Parsial, Presisi & *Pending Allocation Guard*** | Satu voucher `ap_payments` terikat ke tepat satu `supplier_id` dan memuat **1..200 baris** `ap_payment_allocations` (payload guard `max=200`). Setiap baris menunjuk faktur berstatus `POSTED` milik pemasok yang sama (tidak boleh duplikat `purchase_invoice_id` dalam 1 voucher). Seluruh nominal wajib berpresisi maksimal **2 angka di belakang koma** (menolak input `> 2` desimal dengan `ErrInvalidAmountPrecision`, selaras dengan `journal.ErrInvalidAmountPrecision`). Untuk mencegah *double payment* antar-voucher paralel, sistem menegakkan **Pending/Reserved Allocation Guard**: `0 < allocated_amount <= remaining_amount - pending_allocated_amount`, di mana `pending_allocated_amount` adalah total `allocated_amount` faktur yang sama pada PV aktif lain berstatus `SUBMITTED` atau `APPROVED` (`deleted_at IS NULL`). Guard ini diperiksa pada `Submit`, `Approve`, dan dikunci ulang saat `PostPayment`. Baris Debit Hutang Usaha pada jurnal diagregasi per `payable_coa_code`. |
| **D6** | **Komponen Penyesuaian Pembayaran, `vendor_transfer_amount` & Atribut PPh** | Mendukung 3 komponen penyesuaian opsional di tingkat header voucher:<br>- `bank_fee_amount` (`bank_fee_coa_code`, wajib tipe `EXPENSE`) — biaya admin transfer bank;<br>- `early_discount_amount` (`early_discount_coa_code`, wajib tipe `EXPENSE` contra-HPP atau `REVENUE`) — diskon pelunasan cepat;<br>- `withholding_tax_amount` (`withholding_tax_coa_code`, wajib tipe `LIABILITY`) — potongan PPh (didampingi atribut jejak opsional `withholding_tax_type`: `PPH_23`, `PPH_4_2`, `PPH_21`, `OTHER`, serta `withholding_tax_ref` nomor bukti potong).<br>Rumus uang keluar dibagi eksplisit agar potongan tidak pernah melebihi hutang yang dilunasi:<br>- `vendor_transfer_amount = total_allocated_amount - early_discount_amount - withholding_tax_amount`, wajib **`vendor_transfer_amount > 0`** (ekivalen `early_discount_amount + withholding_tax_amount < total_allocated_amount`, pelanggaran ditolak dengan `ErrInvalidPaymentAdjustment`);<br>- `net_cash_amount = vendor_transfer_amount + bank_fee_amount` (otomatis `> 0`).<br>Jika nominal penyesuaian `> 0`, kode COA pasangannya wajib diisi, aktif, postable, dan bertipe sesuai aturan. |
| **D7** | **Segregation of Duties (Maker-Checker)** | Alur wajib `DRAFT -> SUBMITTED -> APPROVED -> POSTED`. Penegakan dikendalikan melalui opsi `WithMakerChecker(cfg.AccountingEnforceMakerChecker)` konsisten dengan `journal`, `requisition`, dan `purchaseorder` (tanpa pengecualian `"SYSTEM"` saat aktif). Saat aktif: (1) pejabat pada transisi `Approve` **dilarang** sama dengan `CreatedBy`, `UpdatedBy`, maupun `SubmittedBy` (`ErrPaymentMakerCheckerViolation`); dan (2) pejabat pada transisi `VoidPayment` **dilarang** sama dengan `PostedBy` (`ErrPaymentVoiderCannotBePoster`). |
| **D8** | **Ekstensi `PayableSettlementPort` & Aturan `reversal_date` Void Payment** | Menambahkan `SettlementID string` pada `PayableSettlementResult`, `ReversalDate time.Time` pada `ReversePayableSettlementCommand`, serta method `ReversePaymentSettlement(ctx, ReversePayableSettlementCommand)` pada [`internal/procurement/ports.go`](../../procurement/ports.go) dan implementasinya di `internal/procurement/invoice`, beserta kolom reversal pada `purchase_invoice_settlements` (`is_reversed`, `reversal_date`, `reversed_at`, `reversed_by`, `reversal_reason`, `reversal_idempotency_key`). Saat `VoidPayment` dijalankan pada voucher `POSTED`: `reversal_date` default **hari ini** sesuai zona waktu bisnis (`WithLocation`), boleh diinput opsional dengan syarat `payment_date <= reversal_date <= today` dan periode `reversal_date` berstatus `OPEN` (divalidasi oleh `journal.ReverseJournal`). Sistem membalik jurnal `SYSTEM_TREASURY` dan mengurangi kembali `paid_amount` faktur (`PAID -> PARTIALLY_PAID` atau `UNPAID`) dalam satu transaksi DB atomik. Penyimpanan `reversal_date` pada `ap_payments` dan `purchase_invoice_settlements` memastikan laporan `AP Aging` historis (`as_of_date`) tetap akurat bila void terjadi pada periode setelah periode `payment_date` ditutup. |
| **D9** | **Proteksi Concurrency & Idempotency (Seluruh Transisi & Derived Key)** | **Locking wajib**: *Seluruh* transisi status (`UpdateDraft`, `Submit`, `Approve`, `Reject`, `ReturnForRevision`, `Cancel`, `PostPayment`, `VoidPayment`) wajib mengunci baris `ap_payments` dengan `SELECT ... FOR UPDATE` disertai conditional status guard (`WHERE id = ? AND status = ?`). Saat `PostPayment` dan `VoidPayment`, baris `purchase_invoices` selalu dikunci terurut menaik berdasarkan `purchase_invoice_id` untuk mencegah deadlock.<br>**Idempotency**: Kolom `idempotency_key` & `void_idempotency_key` bertipe `VARCHAR(120)` sesuai standar repo, dilindungi partial unique index DB (`WHERE ... IS NOT NULL AND deleted_at IS NULL`; SQLSTATE `23505` dipetakan ke `ErrDuplicateIdempotencyKey`). Pola *derived key* yang aman panjangnya (`<= 120` karakter):<br>- `pv-settle:<payment_id>:<allocation_id>` untuk `RecordPaymentSettlement`;<br>- `pv-rev:<payment_id>:<allocation_id>` untuk `ReversePaymentSettlement`;<br>- `pv-jrn:<payment_id>` untuk `PostSystemJournal`.<br>Pada `VoidPayment`, pengecekan `void_idempotency_key` pada `ap_payments` **wajib** dilakukan *sebelum* memanggil `ReversePaymentSettlement` dan `ReverseTreasuryJournal` (karena `journal.ReverseJournal` tidak memiliki parameter `idempotency_key`); penggunaan key yang sama untuk `ap_payment_id` berbeda ditolak dengan `ErrDuplicateIdempotencyKey`. |
| **D10** | **Immutability, Audit Trail & Sumber Identitas Actor** | Dokumen `POSTED` dan `VOIDED` bersifat permanen (haram diedit/dihapus). Soft delete hanya diizinkan pada status `DRAFT`. Identitas actor (`created_by`, `updated_by`, `submitted_by`, `approved_by`, `posted_by`, `voided_by`, `cancelled_by`, `deleted_by`) **wajib** diambil eksklusif dari authenticated JWT context (`middleware.GetPrincipal`), **dilarang** dari request body atau header HTTP mentah (`AGENTS.md` §14). Setiap perubahan state wajib menulis record append-only ke `audit.AuditWriter` dalam transaksi DB yang sama menggunakan kode aksi standar: `AP_PAYMENT_CREATED`, `AP_PAYMENT_UPDATED`, `AP_PAYMENT_SUBMITTED`, `AP_PAYMENT_APPROVED`, `AP_PAYMENT_REJECTED`, `AP_PAYMENT_RETURNED`, `AP_PAYMENT_CANCELLED`, `AP_PAYMENT_POSTED`, `AP_PAYMENT_VOIDED`; kegagalan audit membatalkan seluruh transaksi. |
| **D11** | **Validasi Periode Fiskal, Larangan Tanggal Masa Depan & Fallback Backdate `CASH`** | `payment_date` wajib: (1) berada di periode fiskal berstatus `OPEN` (divalidasi oleh `journal.PostSystemJournal`); (2) tidak mendahului `invoice_date` dari faktur mana pun yang dialokasikan (`ErrPaymentDateBeforeInvoiceDate`); dan (3) **tidak melampaui tanggal hari ini** sesuai zona waktu bisnis (`ErrFutureDateNotAllowed`, selaras dengan `journal.PostSystemJournal`). Untuk mencegah `ErrBackdateReferenceRequired` pada pembayaran `CASH` bertanggal mundur ketika `reference_number` kosong, adapter `AccountingJournalPort` **wajib** mengisi fallback `ReferenceNumber = payment_number` saat memanggil `PostSystemJournal`. |
| **D12** | **Metode Pembayaran, Bukti Referensi & Batasan `GIRO_CHEQUE`** | Enum `payment_method`: `BANK_TRANSFER`, `CASH`, `GIRO_CHEQUE`, `VIRTUAL_ACCOUNT`. Kolom `reference_number` (nomor bukti transfer / giro / VA) **wajib** terisi sebelum atau saat `PostPayment` untuk seluruh metode non-tunai (`BANK_TRANSFER`, `GIRO_CHEQUE`, `VIRTUAL_ACCOUNT`). Pada Fase 1 (tanpa akun kliring 2-tahap), voucher `GIRO_CHEQUE` **hanya boleh di-`POSTED` pada tanggal kliring/pencairan aktual di bank**, bukan saat serah terima bilyet giro/cek mundur. |

### 2.1 Komposisi Jurnal Otomatis `SYSTEM_TREASURY`

Saat `PostPayment` dieksekusi, jurnal dijamin seimbang ($\sum \text{Debit} = \sum \text{Kredit}$):

| Posisi | Akun COA | Nominal | Sumber Pengaturan |
|---|---|---|---|
| **Debit** | Hutang Usaha PBF (diagregasi per `payable_coa_code`, mis. `2110`) | `total_allocated_amount` | Snapshot `payable_coa_code` faktur |
| **Debit** *(opsional)* | Beban Administrasi Bank (tipe `EXPENSE`) | `bank_fee_amount` | `bank_fee_coa_code` (bila `> 0`) |
| **Kredit** | Kas / Bank (`is_treasury_account = true`, mis. `1113` Bank Mandiri Operasional / `1114` Bank BCA Operasional) | `net_cash_amount` | `treasury_coa_code` |
| **Kredit** *(opsional)* | Diskon Pelunasan Cepat (`EXPENSE` contra-HPP / `REVENUE`) | `early_discount_amount` | `early_discount_coa_code` (bila `> 0`) |
| **Kredit** *(opsional)* | Hutang Pajak / PPh Dipotong (tipe `LIABILITY`, mis. PPh 23) | `withholding_tax_amount` | `withholding_tax_coa_code` (bila `> 0`) |

**Contoh numerik:** Melunasi faktur Rp 1.110.000 dengan diskon bayar cepat Rp 10.000, potongan PPh 23 Rp 0, dan biaya admin transfer Rp 2.500:
- `vendor_transfer_amount = 1.110.000 - 10.000 - 0 = 1.100.000` (`> 0`, valid)
- `net_cash_amount = 1.100.000 + 2.500 = 1.102.500`
- **Debit** `2110` Hutang Usaha PBF = Rp 1.110.000
- **Debit** Beban Admin Bank = Rp 2.500
- **Kredit** `1113` Bank Mandiri Operasional = Rp 1.102.500
- **Kredit** Diskon Pelunasan Cepat = Rp 10.000
- Total Debit (Rp 1.112.500) = Total Kredit (Rp 1.112.500).

*(Catatan: Di [`internal/accounting/account/seeder.go`](../../accounting/account/seeder.go), `1111` = Kas Kasir Utama, `1112` = Kas Kecil Depo Farmasi & IGD, `1113` = Bank Mandiri Operasional, `1114` = Bank BCA Operasional.)*

---

## 3. Lifecycle & State Transitions

```mermaid
stateDiagram-v2
    [*] --> DRAFT
    DRAFT --> SUBMITTED: Submit
    DRAFT --> CANCELLED: Cancel (soft delete)
    SUBMITTED --> APPROVED: "Approve (Maker != Approver)"
    SUBMITTED --> REJECTED: "Reject (reason wajib)"
    SUBMITTED --> DRAFT: "ReturnForRevision (reason wajib)"
    APPROVED --> POSTED: "PostPayment (idempotency_key wajib)"
    APPROVED --> CANCELLED: "Cancel (reason wajib)"
    POSTED --> VOIDED: "VoidPayment (reason + idempotency_key wajib, Voider != Poster)"
    REJECTED --> [*]
    VOIDED --> [*]
    CANCELLED --> [*]
```

| Transisi | Syarat Invariant |
|---|---|
| `CreateDraft` / `UpdateDraft` | `UpdateDraft` mengunci baris `ap_payments` `FOR UPDATE` dan memastikan status `DRAFT`; `supplier_id` aktif; `treasury_coa_code` valid (`ASSET`, `is_postable`, `is_treasury_account`); `payment_date <= today`; 1..200 baris alokasi unik per `purchase_invoice_id`; seluruh nominal berpresisi maks 2 angka desimal; setiap faktur berstatus `POSTED` (`InvoiceStatus == "POSTED"`), milik `supplier_id` yang sama, `0 < allocated_amount <= remaining_amount - pending_allocated_amount`, dan `payment_date >= invoice_date`; COA penyesuaian valid bila nominal `> 0`; `vendor_transfer_amount > 0` (`early_discount + withholding_tax < total_allocated`); `net_cash_amount = vendor_transfer_amount + bank_fee_amount`. |
| `Submit` | Kunci `ap_payments` `FOR UPDATE`, hanya dari `DRAFT`; validasi ulang seluruh invariant nominal, presisi 2 desimal, `payment_date <= today`, akun COA, `InvoiceStatus == "POSTED"`, dan **pending allocation guard** (`allocated_amount <= remaining_amount - pending_allocated_amount`). Tulis audit `AP_PAYMENT_SUBMITTED`. |
| `Approve` | Kunci `ap_payments` `FOR UPDATE`, hanya dari `SUBMITTED`; actor memiliki permission `finance:payment:approve`; bila `enforceMakerChecker` aktif, actor bukan `CreatedBy`, `UpdatedBy`, atau `SubmittedBy` (`ErrPaymentMakerCheckerViolation`); validasi ulang **pending allocation guard** dan status `POSTED` faktur agar tidak ada approval ganda atas sisa hutang yang sama. Tulis audit `AP_PAYMENT_APPROVED`. |
| `Reject` | Kunci `ap_payments` `FOR UPDATE`, hanya dari `SUBMITTED`; `rejection_reason` wajib diisi. Tulis audit `AP_PAYMENT_REJECTED`. |
| `ReturnForRevision` | Kunci `ap_payments` `FOR UPDATE`, hanya dari `SUBMITTED`; `revision_reason` wajib diisi; status kembali ke `DRAFT` agar pembuat dapat memperbaiki voucher (melepaskan reservasi *pending allocation*). Tulis audit `AP_PAYMENT_RETURNED`. |
| `PostPayment` | **Dalam 1 transaksi DB**: cek `idempotency_key` terlebih dahulu (idempoten bila merujuk voucher yang sama, tolak `ErrDuplicateIdempotencyKey` bila berbeda); kunci `ap_payments` `FOR UPDATE`, pastikan status `APPROVED`; pastikan `payment_date <= today` dan (bila metode non-tunai) `reference_number` wajib terisi serta untuk `GIRO_CHEQUE` merupakan tanggal kliring aktual; kunci faktur terurut menaik (`purchase_invoice_id`); panggil `RecordPaymentSettlement` per faktur dengan derived key `pv-settle:<payment_id>:<allocation_id>` (bila faktur terlanjur di-void setelah `Approve`, gagal dengan `ErrInvoiceNotPayable` dan transaksi di-rollback; bila sisa hutang tidak cukup, gagal dengan `ErrSettlementExceedsBalance`); panggil `PostSystemJournal` (`SYSTEM_TREASURY`, key `pv-jrn:<payment_id>`, fallback `ReferenceNumber = payment_number` bila kosong); simpan `journal_entry_id` & `settlement_id`, ubah status ke `POSTED`, dan tulis audit `AP_PAYMENT_POSTED`. |
| `VoidPayment` | **Dalam 1 transaksi DB**: `void_reason` dan `void_idempotency_key` wajib; cek `void_idempotency_key` pada `ap_payments` **sebelum** memanggil port reversal (idempoten bila merujuk voucher yang sama, tolak `ErrDuplicateIdempotencyKey` bila berbeda); kunci `ap_payments` `FOR UPDATE`, pastikan status `POSTED`; bila `enforceMakerChecker` aktif, actor bukan `PostedBy` (`ErrPaymentVoiderCannotBePoster`); validasi `reversal_date` (default hari ini zona bisnis, wajib `payment_date <= reversal_date <= today`); kunci faktur terurut menaik; panggil `ReversePaymentSettlement` per alokasi dengan `reversal_date` & derived key `pv-rev:<payment_id>:<allocation_id>`; panggil `ReverseTreasuryJournal` atas `journal_entry_id` dengan `reversal_date`; simpan `reversal_journal_entry_id` & `reversal_date`, ubah status ke `VOIDED`, dan tulis audit `AP_PAYMENT_VOIDED`. |
| `Cancel` | Kunci `ap_payments` `FOR UPDATE`, hanya dari `DRAFT` (soft delete `ap_payments` + hapus baris alokasi draft secara eksplisit dalam transaksi) atau `APPROVED` (`cancel_reason` wajib, belum pernah `POSTED`, melepaskan reservasi *pending allocation*). Tulis audit `AP_PAYMENT_CANCELLED`. |

---

## 4. Arsitektur Data & Skema Basis Data (Migrasi `00024`)

```mermaid
erDiagram
    SUPPLIERS ||--o{ PURCHASE_INVOICES : "owns"
    SUPPLIERS ||--o{ AP_PAYMENTS : "receives payment"
    AP_PAYMENTS ||--|{ AP_PAYMENT_ALLOCATIONS : "allocates (1 to 200)"
    PURCHASE_INVOICES ||--o{ AP_PAYMENT_ALLOCATIONS : "settled by"
    PURCHASE_INVOICES ||--o{ PURCHASE_INVOICE_SETTLEMENTS : "records settlement"
    AP_PAYMENT_ALLOCATIONS ||--o| PURCHASE_INVOICE_SETTLEMENTS : "links via settlement_id"
    CHART_OF_ACCOUNTS ||--o{ AP_PAYMENTS : "treasury & adjustment COA"
    JOURNAL_ENTRIES ||--o| AP_PAYMENTS : "posts / reverses"

    TREASURY_SEQUENCES {
        varchar prefix PK "Mis. PV"
        varchar period_key PK "Format: YYYYMM"
        bigint last_seq "Counter atomik bulanan"
        timestamptz updated_at "Waktu pembaruan terakhir"
    }

    AP_PAYMENTS {
        varchar id PK "UUID v7"
        varchar payment_number UK "Format: PV/YYYYMM/NNNNN"
        varchar supplier_id FK "Merujuk ke suppliers.id"
        date payment_date "Tanggal pencairan kas/bank (<= today)"
        varchar payment_method "BANK_TRANSFER | CASH | GIRO_CHEQUE | VIRTUAL_ACCOUNT"
        varchar treasury_coa_code "Akun kas/bank (is_treasury_account = true)"
        varchar reference_number "No bukti transfer / giro / VA"
        decimal total_allocated_amount "Jumlah seluruh alokasi faktur"
        decimal bank_fee_amount "Biaya admin bank (>= 0)"
        varchar bank_fee_coa_code "Nullable: akun EXPENSE"
        decimal early_discount_amount "Diskon pelunasan cepat (>= 0)"
        varchar early_discount_coa_code "Nullable: akun EXPENSE/REVENUE"
        decimal withholding_tax_amount "Potongan pajak PPh (>= 0)"
        varchar withholding_tax_coa_code "Nullable: akun LIABILITY"
        varchar withholding_tax_type "Nullable: PPH_23 | PPH_4_2 | PPH_21 | OTHER"
        varchar withholding_tax_ref "Nullable: nomor bukti potong PPh"
        decimal vendor_transfer_amount "Allocated - Discount - WHT (> 0)"
        decimal net_cash_amount "Vendor transfer + Bank fee (> 0)"
        varchar status "DRAFT | SUBMITTED | APPROVED | REJECTED | POSTED | VOIDED | CANCELLED"
        varchar idempotency_key UK "VARCHAR(120), nullable, wajib saat POSTED"
        varchar void_idempotency_key UK "VARCHAR(120), nullable, wajib saat VOIDED"
        varchar journal_entry_id FK "Nullable: journal_entries.id"
        varchar reversal_journal_entry_id FK "Nullable: jurnal pembalik"
        date reversal_date "Nullable: tanggal efektif reversal void"
    }

    AP_PAYMENT_ALLOCATIONS {
        varchar id PK "UUID v7"
        varchar ap_payment_id FK "ap_payments.id ON DELETE RESTRICT"
        varchar purchase_invoice_id FK "purchase_invoices.id ON DELETE RESTRICT"
        varchar invoice_number "Snapshot nomor faktur"
        varchar payable_coa_code "Snapshot COA hutang faktur"
        decimal allocated_amount "Nominal dialokasikan (> 0)"
        varchar settlement_id FK "Nullable: purchase_invoice_settlements.id"
    }
```

### 4.1 Tabel `treasury_sequences` (Penomoran Dokumen Atomik)

Sesuai D1 & `AGENTS.md` §11, `treasury` memiliki tabel sequence sendiri (dilarang meminjam `procurement_sequences` atau `journal_sequences`):

| Kolom | Tipe Data | Constraint | Penjelasan |
|---|---|---|---|
| `prefix` | `VARCHAR(20)` | Primary Key (komposit) | Prefix dokumen (mis. `'PV'`) |
| `period_key` | `VARCHAR(10)` | Primary Key (komposit) | Periode bulan format `YYYYMM` |
| `last_seq` | `BIGINT` | Not Null, Default `0` | Nomor urut terakhir yang dihasilkan secara atomik |
| `updated_at` | `TIMESTAMPTZ` | Not Null, Default `CURRENT_TIMESTAMP` | Waktu terakhir diperbarui |

Format keluaran `payment_number` menggunakan **5 digit** (`PV/YYYYMM/NNNNN`, mis. `PV/202612/00001`), konsisten dengan [`internal/procurement/numbering.go`](../../procurement/numbering.go) dan [`internal/accounting/journal/repository.go`](../../accounting/journal/repository.go).

### 4.2 Tabel `ap_payments` (Header Payment Voucher)

| Kolom | Tipe Data | Constraint | Penjelasan |
|---|---|---|---|
| `id` | `VARCHAR(36)` | Primary Key | UUID v7 |
| `payment_number` | `VARCHAR(50)` | Not Null, Unique (aktif) | Nomor voucher bulanan atomik, mis. `PV/202612/00001` |
| `supplier_id` | `VARCHAR(36)` | Not Null, FK `suppliers.id` `ON DELETE RESTRICT` | Pemasok/PBF penerima pembayaran |
| `payment_date` | `DATE` | Not Null | Tanggal transaksi pembayaran (periode fiskal `OPEN`, `<= today`) |
| `payment_method` | `VARCHAR(30)` | Not Null, `CHECK` | `BANK_TRANSFER`, `CASH`, `GIRO_CHEQUE`, `VIRTUAL_ACCOUNT` |
| `treasury_coa_code` | `VARCHAR(50)` | Not Null | Kode COA kas/bank sumber dana (`is_treasury_account = true`) |
| `reference_number` | `VARCHAR(100)` | Nullable | Nomor bukti transfer, cek/giro, atau virtual account |
| `total_allocated_amount` | `NUMERIC(18,2)` | Not Null, `CHECK (> 0)` | Total akumulasi `allocated_amount` dari seluruh baris alokasi |
| `bank_fee_amount` | `NUMERIC(18,2)` | Not Null, Default `0`, `CHECK (>= 0)` | Biaya administrasi bank |
| `bank_fee_coa_code` | `VARCHAR(50)` | Nullable | Wajib terisi bila `bank_fee_amount > 0` |
| `early_discount_amount` | `NUMERIC(18,2)` | Not Null, Default `0`, `CHECK (>= 0)` | Diskon pelunasan cepat |
| `early_discount_coa_code` | `VARCHAR(50)` | Nullable | Wajib terisi bila `early_discount_amount > 0` |
| `withholding_tax_amount` | `NUMERIC(18,2)` | Not Null, Default `0`, `CHECK (>= 0)` | Potongan pajak (PPh 23/dll.) |
| `withholding_tax_coa_code` | `VARCHAR(50)` | Nullable | Wajib terisi bila `withholding_tax_amount > 0` |
| `withholding_tax_type` | `VARCHAR(30)` | Nullable, `CHECK` | Jenis PPh opsional: `PPH_23`, `PPH_4_2`, `PPH_21`, `OTHER` |
| `withholding_tax_ref` | `VARCHAR(100)` | Nullable | Nomor bukti potong PPh opsional |
| `vendor_transfer_amount` | `NUMERIC(18,2)` | Not Null, `CHECK (> 0)` | Nilai bersih dibayarkan ke vendor (`allocated - discount - tax`) |
| `net_cash_amount` | `NUMERIC(18,2)` | Not Null, `CHECK (> 0)` | Total uang keluar bersih (`vendor_transfer + bank_fee`) |
| `notes` | `TEXT` | Nullable | Catatan internal pembayaran |
| `status` | `VARCHAR(20)` | Not Null, Default `'DRAFT'`, `CHECK` | `DRAFT`, `SUBMITTED`, `APPROVED`, `REJECTED`, `POSTED`, `VOIDED`, `CANCELLED` |
| `idempotency_key` | `VARCHAR(120)` | Nullable, Unique (aktif) | Kunci idempotensi saat `PostPayment` |
| `void_idempotency_key` | `VARCHAR(120)` | Nullable, Unique (aktif) | Kunci idempotensi saat `VoidPayment` |
| `journal_entry_id` | `VARCHAR(36)` | Nullable, FK `journal_entries.id` `ON DELETE RESTRICT` | ID jurnal otomatis `SYSTEM_TREASURY` saat `POSTED` |
| `reversal_journal_entry_id` | `VARCHAR(36)` | Nullable, FK `journal_entries.id` `ON DELETE RESTRICT` | ID jurnal pembalik saat `VOIDED` |
| `reversal_date` | `DATE` | Nullable | Tanggal efektif pembalikan jurnal & settlement saat `VOIDED` |
| `submitted_at` / `submitted_by` | `TIMESTAMPTZ` / `VARCHAR(50)` | Nullable | Jejak pengajuan maker |
| `approved_at` / `approved_by` | `TIMESTAMPTZ` / `VARCHAR(50)` | Nullable | Jejak persetujuan checker |
| `rejected_at` / `rejected_by` / `rejection_reason` | `TIMESTAMPTZ` / `VARCHAR(50)` / `TEXT` | Nullable | Jejak penolakan |
| `posted_at` / `posted_by` | `TIMESTAMPTZ` / `VARCHAR(50)` | Nullable | Jejak posting jurnal & settlement |
| `voided_at` / `voided_by` / `void_reason` | `TIMESTAMPTZ` / `VARCHAR(50)` / `TEXT` | Nullable | Jejak pembatalan pembayaran `POSTED` |
| `cancelled_at` / `cancelled_by` / `cancel_reason` | `TIMESTAMPTZ` / `VARCHAR(50)` / `TEXT` | Nullable | Jejak pembatalan draf/approved |
| `created_at` / `created_by` | `TIMESTAMPTZ` / `VARCHAR(50)` | Not Null | Audit pembuatan |
| `updated_at` / `updated_by` | `TIMESTAMPTZ` / `VARCHAR(50)` | Not Null | Audit perubahan |
| `deleted_at` / `deleted_by` | `TIMESTAMPTZ` / `VARCHAR(50)` | Nullable | Soft delete khusus `DRAFT` |

### 4.3 Tabel `ap_payment_allocations` (Rincian Alokasi Faktur)

| Kolom | Tipe Data | Constraint | Penjelasan |
|---|---|---|---|
| `id` | `VARCHAR(36)` | Primary Key | UUID v7 |
| `ap_payment_id` | `VARCHAR(36)` | Not Null, FK `ap_payments.id` `ON DELETE RESTRICT` | Header Payment Voucher (penghapusan baris saat edit/cancel draft dilakukan eksplisit dalam transaksi, konsisten dengan migrasi `00021`) |
| `purchase_invoice_id` | `VARCHAR(36)` | Not Null, FK `purchase_invoices.id` `ON DELETE RESTRICT` | Faktur pembelian yang dilunasi |
| `invoice_number` | `VARCHAR(50)` | Not Null | Snapshot nomor faktur internal |
| `payable_coa_code` | `VARCHAR(50)` | Not Null | Snapshot kode COA hutang usaha faktur |
| `allocated_amount` | `NUMERIC(18,2)` | Not Null, `CHECK (> 0)` | Nominal pembayaran yang dialokasikan ke faktur ini |
| `settlement_id` | `VARCHAR(36)` | Nullable, FK `purchase_invoice_settlements.id` `ON DELETE RESTRICT` | ID baris pada `purchase_invoice_settlements` hasil `RecordPaymentSettlement` |
| `notes` | `TEXT` | Nullable | Catatan per faktur |

### 4.4 Perubahan Skema Terkait pada Migrasi `00024_create_ap_payment_tables.sql`

1. **Perluasan `CHECK` constraint `journal_entries.entry_type`**:
   - Menambahkan nilai `'SYSTEM_TREASURY'`.
   - `-- +goose Down` wajib menyertakan guard `DO $$ ... RAISE EXCEPTION` apabila masih terdapat baris `entry_type = 'SYSTEM_TREASURY'` agar rollback tidak merusak histori jurnal.
2. **Penambahan kolom reversal pada `purchase_invoice_settlements`**:
   - `is_reversed BOOLEAN NOT NULL DEFAULT FALSE`
   - `reversal_date DATE NULL` (untuk akurasi rekonstruksi saldo *AP Aging* historis per `as_of_date`)
   - `reversed_at TIMESTAMPTZ NULL`
   - `reversed_by VARCHAR(50) NULL`
   - `reversal_reason TEXT NULL`
   - `reversal_idempotency_key VARCHAR(120) NULL` (dengan partial unique index `WHERE reversal_idempotency_key IS NOT NULL`).
3. **Penguncian akun kontrol Hutang Usaha PBF (`2110`)**:
   - `UPDATE chart_of_accounts SET is_control_account = true WHERE code = '2110' AND is_postable = true;`
   - Diperkuat juga pada `internal/accounting/account/seeder.go` agar environment baru otomatis menyetel `IsControlAccount: true` pada `2110`.
   - *(Catatan operasional: Karena `JournalTypeOpening` ikut terblokir oleh `is_control_account = true`, migrasi saldo awal hutang PBF dilakukan via opening sub-ledger faktur terbuka. Akun hutang pemasok kustom lain disarankan ikut disetel `is_control_account = true`.)*

### 4.5 Indeks & Constraint Tambahan

- `UNIQUE INDEX idx_ap_payments_number ON ap_payments(payment_number) WHERE deleted_at IS NULL`
- `UNIQUE INDEX idx_ap_payments_idempotency ON ap_payments(idempotency_key) WHERE idempotency_key IS NOT NULL AND deleted_at IS NULL`
- `UNIQUE INDEX idx_ap_payments_void_idempotency ON ap_payments(void_idempotency_key) WHERE void_idempotency_key IS NOT NULL AND deleted_at IS NULL`
- `UNIQUE INDEX idx_ap_payment_allocations_pair ON ap_payment_allocations(ap_payment_id, purchase_invoice_id)`
- `INDEX idx_ap_payments_supplier_status ON ap_payments(supplier_id, status, payment_date)`
- `INDEX idx_ap_payments_deleted_at ON ap_payments(deleted_at)`
- `INDEX idx_ap_payments_journal_entry_id ON ap_payments(journal_entry_id) WHERE journal_entry_id IS NOT NULL`
- `INDEX idx_ap_payments_reversal_journal_entry_id ON ap_payments(reversal_journal_entry_id) WHERE reversal_journal_entry_id IS NOT NULL`
- `INDEX idx_ap_payment_allocations_invoice ON ap_payment_allocations(purchase_invoice_id)`
- `INDEX idx_ap_payment_allocations_settlement ON ap_payment_allocations(settlement_id) WHERE settlement_id IS NOT NULL`
- `CHECK (vendor_transfer_amount = total_allocated_amount - early_discount_amount - withholding_tax_amount)`
- `CHECK (vendor_transfer_amount > 0)`
- `CHECK (net_cash_amount = vendor_transfer_amount + bank_fee_amount)`
- `CHECK (bank_fee_amount = 0 OR bank_fee_coa_code IS NOT NULL)`
- `CHECK (early_discount_amount = 0 OR early_discount_coa_code IS NOT NULL)`
- `CHECK (withholding_tax_amount = 0 OR withholding_tax_coa_code IS NOT NULL)`
- `CHECK (withholding_tax_type IS NULL OR withholding_tax_type IN ('PPH_23', 'PPH_4_2', 'PPH_21', 'OTHER'))`

---

## 5. Integrasi Antar-Modul, Kontrak Port & Transaksi Atomik

### 5.1 Arah Dependency (Bebas Circular Import & Steril Infrastructure)

```text
internal/finance/treasury (domain + entity + use cases + consumer-owned ports.go)
   └── bebas import gorm, gin, internal/procurement/*, maupun internal/accounting/*

internal/finance/treasury/persistence (model GORM + repository_gorm + numbering)
   └── implements repository & numbering ports milik internal/finance/treasury

internal/finance/treasury/adapter (adapter lintas-modul)
   ├── implements SupplierReader, PayableInvoiceReader, PayableSettlementPort (via internal/procurement)
   ├── implements AccountVerifier, AccountingJournalPort (via internal/accounting)
   └── implements AuditWriter (via internal/audit)

internal/finance/treasury/transport/http (Gin handler + request/response DTO)
   └── memanggil use cases & query service internal/finance/treasury

cmd/api/main.go (composition root)
   └── me-wire repository, adapter lintas-modul, TransactionManager, use cases, dan HTTP handler
```

### 5.2 Kontrak Port di `internal/finance/treasury/ports.go` & Ekstensi `procurement`

- **Ekstensi [`internal/procurement/ports.go`](../../procurement/ports.go)**:
  - Menambahkan `InvoiceStatus string` dan `CreditNoteAmount decimal.Decimal` (`00025`) pada `PayableInvoiceSummary` (agar `CreateDraft`, `Submit`, `Approve` dapat membedakan faktur `POSTED` vs `DRAFT`/`MATCHED`, dan UI `OpenPayablesTab` menampilkan potongan Nota Kredit di bawah `Total Faktur` sementara `RemainingAmount = total_amount - credit_note_amount - paid_amount`).
  - Menambahkan method agregasi tanpa batas pagination `limit <= 100` pada `PayableInvoiceReader`:
    - `GetPayableAging(ctx context.Context, asOfDate time.Time, supplierID *string) ([]PayableAgingRow, error)` (menghitung bucket `Belum Jatuh Tempo`, `1-30`, `31-60`, `61-90`, `> 90` hari berdasarkan `as_of_date` serta memperhitungkan `credit_note_amount`, `settlement.payment_date <= asOfDate`, dan `reversal_date`).
    - `GetPayableSummaryKPI(ctx context.Context, asOfDate time.Time) (*PayableKPI, error)` (menghitung `total_open_payable`, `due_today`, `due_this_week`, `total_overdue` berbasis `total_amount - credit_note_amount - settled`).
  - Menambahkan `SettlementID string` pada `PayableSettlementResult` (agar `ap_payment_allocations` dapat menyimpan FK langsung ke `purchase_invoice_settlements.id`).
  - Menambahkan `ReversePayableSettlementCommand`: `InvoiceID`, `SettlementID`, `ReversalDate`, `Reason`, `IdempotencyKey`, `Actor`.
  - Menambahkan `ReversePaymentSettlement(ctx context.Context, cmd ReversePayableSettlementCommand) (*PayableSettlementResult, error)` pada `PayableSettlementPort`.
- **Port lokal di `internal/finance/treasury/ports.go`**:
  - `SupplierReader`: `GetSupplierInfo(ctx, supplierID)`.
  - `PayableInvoiceReader`: `GetPayableSummary(ctx, invoiceID)`, `ListUnpaidPayables(ctx, filter)`, `GetPayableAging(ctx, asOfDate, supplierID)`, `GetPayableSummaryKPI(ctx, asOfDate)`.
  - `PayableSettlementPort`: `RecordPaymentSettlement(ctx, cmd)`, `ReversePaymentSettlement(ctx, cmd)`.
  - `AccountVerifier`: `ResolvePostableAccountByCode(ctx, code)` (mengembalikan `ID`, `Code`, `Name`, `Type`, `IsPostable`, `IsTreasuryAccount`, `IsControlAccount`).
  - `AccountingJournalPort`: `PostTreasuryJournal(ctx, input)` (memanggil `journal.PostSystemJournal` dengan `EntryType = JournalTypeSystemTreasury` dan fallback `ReferenceNumber = payment_number` bila kosong), `ReverseTreasuryJournal(ctx, journalEntryID, reversalDate, reason, actor)`.
  - `AuditWriter` dan `TransactionManager`.

### 5.3 Alur Transaksi Atomik: Post AP Payment

```mermaid
sequenceDiagram
    autonumber
    actor Fin as Petugas Keuangan
    participant UC as PostAPPayment UseCase
    participant TM as TransactionManager
    participant PAY as APPayment Repository
    participant PROC as PayableSettlementPort
    participant ACC as AccountingJournalPort
    participant AUD as AuditWriter

    Fin->>UC: Execute(PostAPPaymentCommand + IdempotencyKey)
    UC->>UC: Validasi IdempotencyKey, ReferenceNumber (non-tunai), payment_date <= today, COA
    UC->>TM: WithTx(ctx, fn)
    TM->>PAY: Cek idempotency_key (return idempoten / ErrDuplicateIdempotencyKey)
    TM->>PAY: SELECT ... FOR UPDATE ap_payments & allocations
    PAY-->>TM: Verifikasi status = APPROVED
    loop Setiap alokasi (terurut purchase_invoice_id)
        TM->>PROC: RecordPaymentSettlement(txCtx, InvoiceID, Amount, "pv-settle:<pv>:<alloc>")
        Note over PROC: Lock purchase_invoices FOR UPDATE, cek status=POSTED & remaining >= amount
        PROC-->>TM: PayableSettlementResult (SettlementID, PaidAmount, PaymentStatus)
    end
    TM->>ACC: PostTreasuryJournal(txCtx, key="pv-jrn:<pv>", ref=reference_number || payment_number)
    Note over ACC: PostSystemJournal SYSTEM_TREASURY (prefix TRS/YYYYMM/NNNNN)
    ACC-->>TM: JournalEntryID & EntryNumber
    TM->>PAY: Update status = POSTED, simpan journal_entry_id & settlement_id
    TM->>AUD: Write(txCtx, AP_PAYMENT_POSTED)
    TM-->>UC: COMMIT
    UC-->>Fin: APPaymentResult
```

### 5.4 Alur Transaksi Atomik: Void AP Payment (Reversal)

```mermaid
sequenceDiagram
    autonumber
    actor Mgr as Manajer Keuangan
    participant UC as VoidAPPayment UseCase
    participant TM as TransactionManager
    participant PAY as APPayment Repository
    participant PROC as PayableSettlementPort
    participant ACC as AccountingJournalPort
    participant AUD as AuditWriter

    Mgr->>UC: Execute(VoidAPPaymentCommand + Reason + VoidIdempotencyKey + ReversalDate?)
    UC->>TM: WithTx(ctx, fn)
    TM->>PAY: Cek void_idempotency_key SEBELUM panggil port reversal
    Note over PAY: Jika key sama & PV sama -> return idempoten; PV beda -> ErrDuplicateIdempotencyKey
    TM->>PAY: SELECT ... FOR UPDATE ap_payments & allocations
    PAY-->>TM: Verifikasi status = POSTED, Voider != PostedBy, payment_date <= reversal_date <= today
    loop Setiap alokasi (terurut purchase_invoice_id)
        TM->>PROC: ReversePaymentSettlement(txCtx, InvoiceID, SettlementID, reversal_date, Reason, "pv-rev:<pv>:<alloc>")
        Note over PROC: Tandai settlement is_reversed = true + reversal_date, kurangi paid_amount
        PROC-->>TM: PayableSettlementResult
    end
    TM->>ACC: ReverseTreasuryJournal(txCtx, journal_entry_id, reversal_date, Reason, actor)
    ACC-->>TM: ReversalJournalEntryID
    TM->>PAY: Update status = VOIDED, simpan reversal_journal_entry_id & reversal_date
    TM->>AUD: Write(txCtx, AP_PAYMENT_VOIDED)
    TM-->>UC: COMMIT
    UC-->>Mgr: APPaymentResult
```

---

## 6. Desain REST API Endpoint & Otorisasi RBAC

### 6.1 Endpoint REST API (Prefix `/api/v1/finance`)

| Kelompok | Method & Path | Jalur | Keterangan |
|---|---|---|---|
| **AP Read / Aging** | `GET /payables/open` | Read | Daftar faktur `POSTED` dengan status `UNPAID` / `PARTIALLY_PAID` (filter `supplier_id`, `due_before`, `only_overdue`, termasuk kolom `pending_allocated_amount` & `available_to_allocate`, pagination). |
| | `GET /payables/aging` | Read | Laporan umur hutang per pemasok (agregasi penuh DB tanpa batas `limit <= 100`) dalam bucket `Belum Jatuh Tempo`, `1-30 Hari`, `31-60 Hari`, `61-90 Hari`, `> 90 Hari` (berdasarkan `as_of_date`). |
| | `GET /payables/summary` | Read | KPI ringkas: `total_open_payable`, `due_today`, `due_this_week`, `total_overdue`, dan `total_paid_this_month` (sumber `ap_payments` berstatus `POSTED`). |
| **AP Payments** | `GET /ap-payments` | Read | Daftar Payment Voucher (filter `supplier_id`, `status`, `payment_method`, rentang `payment_date`, pencarian nomor PV). |
| | `GET /ap-payments/:id` | Read | Detail lengkap PV beserta rincian alokasi faktur, status jurnal, dan metadata approval/void. |
| | `POST /ap-payments` | B | Membuat draf Payment Voucher baru (`DRAFT`). |
| | `PUT /ap-payments/:id` | B | Mengubah draf Payment Voucher (`DRAFT`). |
| | `POST /ap-payments/:id/submit` | B | Mengajukan PV untuk persetujuan (`DRAFT -> SUBMITTED`). |
| | `POST /ap-payments/:id/approve` | B | Menyetujui pencairan (`SUBMITTED -> APPROVED`, Maker != Approver). |
| | `POST /ap-payments/:id/reject` | B | Menolak PV (`SUBMITTED -> REJECTED`, `reason` wajib). |
| | `POST /ap-payments/:id/return` | B | Mengembalikan PV untuk revisi (`SUBMITTED -> DRAFT`, `reason` wajib). |
| | `POST /ap-payments/:id/post` | B | Mengeksekusi settlement faktur & posting jurnal `SYSTEM_TREASURY` (`idempotency_key` wajib). |
| | `POST /ap-payments/:id/void` | B | Membatalkan PV `POSTED` dengan reversal jurnal & settlement (`reason` + `idempotency_key` wajib, `reversal_date` opsional). |
| | `POST /ap-payments/:id/cancel` | B | Membatalkan PV `DRAFT` (soft delete) atau `APPROVED` (`reason` wajib). |

### 6.2 RBAC Permissions (`internal/auth/seeder.go`)

Mengikuti konvensi `module:resource:action` pada `internal/auth/seeder.go`. Saat ini seeder hanya membuat 4 role bawaan (`ADMIN`, `DOCTOR`, `PARAMEDIC`, `STAFF`); **Fase 1 menambahkan 9 permission berikut ke `DefaultPermissions`** (otomatis terpasang pada role `ADMIN`). Matriks 4 role keuangan di bawah adalah **rekomendasi konfigurasi RBAC** yang dapat dibuat admin melalui menu Manajemen Peran:

| Permission Code | Nama | Staf Keuangan | Manajer Keuangan | Direktur | Auditor |
|---|---|:---:|:---:|:---:|:---:|
| `finance:payable:read` | Lihat Daftar Hutang & AP Aging | Ya | Ya | Ya | Ya |
| `finance:payment:read` | Lihat Payment Voucher (AP) | Ya | Ya | Ya | Ya |
| `finance:payment:create` | Buat Draf Payment Voucher | Ya | Ya | - | - |
| `finance:payment:update` | Ubah Draf Payment Voucher | Ya | Ya | - | - |
| `finance:payment:submit` | Ajukan Payment Voucher | Ya | Ya | - | - |
| `finance:payment:approve` | Setujui / Tolak Pencairan PV | - | Ya | Ya | - |
| `finance:payment:post` | Sahkan & Posting Pembayaran AP | Ya | Ya | - | - |
| `finance:payment:void` | Batalkan Pembayaran AP Posted | - | Ya | Ya | - |
| `finance:payment:cancel` | Batalkan Draf / Approved PV | Ya | Ya | - | - |

---

## 7. Desain Antarmuka Pengguna (Frontend Svelte 5)

Seluruh halaman dan komponen wajib mematuhi [`web/AGENTS.md`](../../../web/AGENTS.md): menggunakan **`M3Modal.svelte`**, **`M3Select.svelte`**, **`M3Button.svelte`**, Svelte 5 Runes (`$state`, `$derived`, `$props`, `$effect`), single-row filter bar + status pills horizontal, 1 tombol aksi cepat + `MoreVertical` anti-clipping (`fixed` + smart flipping), floating toast notification (`fixed bottom-6 right-6`), full dark mode adaptif (`dark:...`), serta target ukuran file **~500 baris per komponen**.

Menambahkan 2 halaman utama di bawah menu **Keuangan / Treasury**:

### 7.1 Halaman AP Aging & Daftar Hutang Terbuka (`APPayablesPage.svelte`)
- **Kartu KPI Ringkas** (selaras dengan `GET /payables/summary`): Total Hutang Terbuka, Jatuh Tempo Hari Ini, Jatuh Tempo Minggu Ini, Lewat Jatuh Tempo (*Overdue*), dan Total Pembayaran Bulan Berjalan.
- **Tab Tampilan** (diekstrak per komponen tab):
  1. **Daftar Faktur Terbuka**: tabel dengan filter Pemasok (`SupplierLookupInput.svelte`, server-side search debounce 300ms), Status (`UNPAID` / `PARTIALLY_PAID`), *Only Overdue*, kolom *Sedang Diajukan/Disetujui* (`pending_allocated_amount`) & *Sisa Tersedia*, serta checklist multi-select faktur untuk satu pemasok dengan tombol aksi cepat **"Buat Pembayaran"** yang langsung membuka form Payment Voucher terisi otomatis.
  2. **Rekap Aging per Pemasok**: matriks bucket `Belum Jatuh Tempo`, `1-30 hr`, `31-60 hr`, `61-90 hr`, `> 90 hr` berbasis `as_of_date`, serta total per baris & kolom (siap ekspor CSV/Excel di iterasi lanjutan).

### 7.2 Halaman Pembayaran Hutang / Payment Voucher (`APPaymentsPage.svelte`)
- **Tabel Voucher**: Nomor PV, Tanggal Bayar, Pemasok, Akun Kas/Bank, Metode, Transfer Vendor, Biaya Bank, Nominal Bersih Keluar, Status Badge (`DRAFT`, `SUBMITTED`, `APPROVED`, `POSTED`, `VOIDED`, `CANCELLED`), dan aksi kontekstual (1 tombol *Detail* + `MoreVertical`) sesuai status & permission.
- **Prinsip "One Dialog per Intent" (`web/AGENTS.md` §6.3)**: dialog dipisahkan berdasarkan tujuan bisnis:
  1. **`APPaymentFormModal.svelte`** (khusus Create/Edit `DRAFT`):
     - Pilihan **Pemasok** via **`SupplierLookupInput.svelte`** (server-side search debounce 300ms, dilarang `<select>` native) → otomatis memuat faktur `POSTED` belum lunas milik pemasok tersebut beserta `pending_allocated_amount`.
     - Tabel pemilihan **Multi-Faktur** dengan input `allocated_amount` (mendukung tombol *"Bayar Penuh"* per baris maupun input nominal parsial).
     - Pilihan **Akun Kas/Bank** via **`CoaLookupInput.svelte`** dengan prop baru **`onlyTreasury={true}`** *(wajib ditambahkan pada `web/src/lib/components/CoaLookupInput.svelte` pada Fase 3)*, Metode Pembayaran (`M3Select`), Tanggal Bayar (`<= today`), dan Nomor Referensi / Bukti Transfer.
     - Bagian opsional **Penyesuaian Pembayaran**: Biaya Admin Bank, Diskon Pelunasan Cepat, dan Potongan Pajak (PPh lengkap dengan jenis PPh & nomor bukti potong) beserta `CoaLookupInput` masing-masing.
     - **Live Preview Jurnal Debit/Kredit** secara *real-time* beserta indikator `vendor_transfer_amount`, `bank_fee_amount`, dan `net_cash_amount` sebelum disimpan.
  2. **`APPaymentDetailModal.svelte`** (read-only + cetak BKK): ringkasan header, tabel alokasi faktur, **tautan langsung ke Jurnal Akuntansi** (`journal_entry_id` dan `reversal_journal_entry_id` jika `VOIDED`), jejak waktu *maker-checker*, dan tombol **Cetak Bukti Kas/Bank Keluar (BKK)**.
  3. **`APPaymentApproveModal.svelte`**: konfirmasi persetujuan pencairan (`SUBMITTED -> APPROVED`).
  4. **`APPaymentRejectReturnModal.svelte`**: dialog penolakan (`REJECTED`) atau pengembalian revisi (`DRAFT`) dengan alasan wajib.
  5. **`APPaymentPostModal.svelte`**: konfirmasi eksekusi posting (`APPROVED -> POSTED`) dengan input/verifikasi **`reference_number`** (wajib untuk non-tunai), peringatan tanggal kliring aktual untuk `GIRO_CHEQUE`, dan `idempotency_key` otomatis dari client.
  6. **`APPaymentVoidModal.svelte`**: pembatalan voucher `POSTED` dengan input **`void_reason`** wajib, **`reversal_date`** (default hari ini, `payment_date <= reversal_date <= today`), dan `void_idempotency_key` otomatis.
  7. **`APPaymentCancelModal.svelte`**: pembatalan `DRAFT` (soft delete) atau `APPROVED` (`cancel_reason` wajib).
- **Spesifikasi Cetak Bukti Kas/Bank Keluar (BKK)**: tampilan cetak client-side (`@media print`) memuat kop RS, nomor PV, pemasok, metode & referensi bayar, rincian alokasi faktur, ringkasan `vendor_transfer_amount` + `bank_fee_amount` = `net_cash_amount`, nomor jurnal `TRS/YYYYMM/NNNNN`, blok tanda tangan *Dibuat / Disetujui / Dibayar / Diterima*, serta watermark diagonal wajib:
  - **`DRAFT — BELUM SAH`** untuk status selain `POSTED`/`VOIDED`;
  - **`VOID — DIBATALKAN`** untuk status `VOIDED`.

---

## 8. Struktur Kode, Strategi Verifikasi & Roadmap Implementasi

### 8.1 Target Layout Package `internal/finance/treasury`

Sesuai `AGENTS.md` §3, §4, §5, §16, dan §18 (bebas `service.go` raksasa, domain terpisah dari GORM/Gin, dan adapter lintas-modul di luar package core):

```text
internal/finance/treasury/
├── PRD.md                       <- Dokumen spesifikasi produk & arsitektur AP Payment
├── doc.go                       <- Dokumentasi package treasury
├── errors.go                    <- Sentinel / typed errors domain treasury
├── entity.go                    <- Domain entity APPayment, APPaymentAllocation, enums, & invariants (TANPA tag GORM/Gin)
├── ports.go                     <- Consumer-owned repository, numbering, & cross-module ports
├── create_draft.go              <- Use case CreateAPPaymentDraft
├── update_draft.go              <- Use case UpdateAPPaymentDraft
├── submit_payment.go            <- Use case SubmitAPPayment
├── approve_payment.go           <- Use case ApproveAPPayment
├── reject_payment.go            <- Use case RejectAPPayment
├── return_payment.go            <- Use case ReturnAPPaymentForRevision
├── cancel_payment.go            <- Use case CancelAPPayment
├── post_payment.go              <- Use case PostAPPayment (atomic settlement + journal + audit)
├── void_payment.go              <- Use case VoidAPPayment (atomic reversal + audit)
├── queries.go                   <- Read/Query service (Open Payables, AP Aging, Summary KPI, Detail/List PV)
├── usecase_test.go              <- Unit test invariants, maker-checker, idempotency, rollback, void
├── persistence/
│   ├── model.go                 <- GORM persistence records (ap_payments, ap_payment_allocations)
│   ├── numbering.go             <- Generator nomor PV/YYYYMM/NNNNN atomik via treasury_sequences
│   ├── repository_gorm.go       <- Implementasi Repository & PendingAllocationReader GORM PostgreSQL
│   └── schema_test.go           <- Verifikasi sinkronisasi GORM tag & kolom migrasi 00024
├── adapter/
│   ├── procurement.go           <- Adapter SupplierReader, PayableInvoiceReader, PayableSettlementPort
│   ├── accounting.go            <- Adapter AccountVerifier & AccountingJournalPort (fallback ref CASH)
│   └── audit.go                 <- Adapter AuditWriter
└── transport/http/
    ├── dto.go                   <- Request/Response DTO HTTP & query filters
    └── handler.go               <- HTTP Gin handlers (/api/v1/finance/...)
```

### 8.2 Strategi Verifikasi & Pengujian Wajib

1. **Unit Test Invariant & Rumus Jurnal (`usecase_test.go`)**:
   - Pembayaran penuh 1 faktur, pembayaran parsial bertahap (`UNPAID -> PARTIALLY_PAID -> PAID`), dan pembayaran multi-faktur dalam 1 PV (termasuk agregasi Debit per `payable_coa_code`).
   - Kalkulasi & keseimbangan jurnal untuk seluruh kombinasi `bank_fee_amount`, `early_discount_amount`, dan `withholding_tax_amount` (termasuk `withholding_tax_type`/`withholding_tax_ref`), serta penolakan jika `vendor_transfer_amount <= 0` (`early_discount + withholding_tax >= total_allocated`) atau COA penyesuaian kosong/salah tipe.
   - Penolakan nominal berpresisi `> 2` angka desimal (`ErrInvalidAmountPrecision`).
   - Penolakan `treasury_coa_code` non-treasury / non-postable / non-`ASSET`.
   - Penolakan faktur non-`POSTED` (`DRAFT`/`MATCHED`) di `CreateDraft`/`Submit`/`Approve` menggunakan `InvoiceStatus`.
   - **Pending Allocation Guard**: dua PV berbeda atas faktur yang sama yang total alokasinya melebihi `remaining_amount` ditolak saat `Submit`/`Approve`.
   - Penegakan Maker-Checker (`CreatedBy`/`UpdatedBy`/`SubmittedBy` tidak boleh melakukan `Approve`, dan `PostedBy` tidak boleh melakukan `VoidPayment` saat `enforceMakerChecker` aktif).
   - Validasi tanggal: penolakan `payment_date < invoice_date`, penolakan `payment_date > today` (`ErrFutureDateNotAllowed`), validasi `payment_date <= reversal_date <= today`, dan penolakan `reference_number` kosong untuk metode non-tunai saat `PostPayment`.
   - **Fallback Reference Backdate `CASH`**: memastikan adapter `AccountingJournalPort` mengisi `ReferenceNumber = payment_number` untuk pembayaran `CASH` bertanggal mundur tanpa `reference_number`.
2. **Idempotency & Concurrency Test**:
   - Pengiriman ulang `PostPayment` dan `VoidPayment` dengan `idempotency_key` / `void_idempotency_key` sama tidak menggandakan jurnal maupun settlement (dan key sama untuk PV berbeda ditolak `ErrDuplicateIdempotencyKey`).
   - Derived key `pv-settle:<pv>:<alloc>` dan `pv-rev:<pv>:<alloc>` terverifikasi `<= 120` karakter.
   - Race condition test (`FOR UPDATE` + conditional status guard) pada **semua** transisi status (`UpdateDraft`, `Submit`, `Approve`, `Reject`, `ReturnForRevision`, `Cancel`, `PostPayment`, `VoidPayment`).
   - Simulasi dua voucher konkuren yang mencoba melunasi faktur yang sama melebihi `remaining_amount` menolak salah satu dengan `ErrSettlementExceedsBalance`.
3. **Atomicity, Rollback & Boundary Test**:
   - Jika `PostTreasuryJournal` atau `AuditWriter` gagal saat `PostPayment`, mutasi `purchase_invoice_settlements` dan `paid_amount` wajib ikut ter-rollback.
   - Jika faktur di-void di antara `Approve` dan `PostPayment`, `PostPayment` gagal dengan `ErrInvoiceNotPayable` dan transaksi bersih.
   - Jika `VoidPayment` gagal di tengah jalan, status PV, faktur, dan jurnal tetap konsisten.
   - Verifikasi arah dependency (`go list`): package core `internal/finance/treasury` tidak mengimpor `gorm`, `gin`, `internal/procurement/*`, maupun `internal/accounting/*`.
4. **Control Account, Prefix Jurnal & Aging Aggregation Test**:
   - Memastikan jurnal manual (termasuk `OPENING`) ke akun `2110` ditolak oleh `journal.CreateDraft` dengan `ErrControlAccountManualPostingNotAllowed`.
   - Memastikan jurnal `SYSTEM_TREASURY` mendapat nomor berprefix **`TRS/YYYYMM/00001`** (bukan `"JV"`).
   - Memastikan `GetPayableAging` dan `GetPayableSummaryKPI` akurat untuk **`> 100` faktur terbuka** (tidak terpotong pagination) serta akurat terhadap `as_of_date` ketika ada settlement yang di-void pada periode berikutnya.
5. **Migration & Schema Sync Test**:
   - Verifikasi migrasi `00024` (termasuk tabel `treasury_sequences`, FK `ON DELETE RESTRICT`, `CHECK` `vendor_transfer_amount > 0`, panjang `VARCHAR(120)`, `idx_ap_payments_deleted_at`) dari database kosong dan upgrade dari `00023`, uji guard `-- +goose Down` saat ada jurnal `SYSTEM_TREASURY`, serta `schema_test.go`.
6. **Frontend Build & Verifikasi UI**:
   - `npm run build` di `web/` berhasil tanpa error Svelte/TypeScript.
   - Verifikasi manual modal terpisah per intent, `CoaLookupInput onlyTreasury={true}`, `SupplierLookupInput`, live preview jurnal, serta cetak BKK ber-watermark `DRAFT`/`VOID`.

### 8.3 Roadmap Implementasi Bertahap

1. **Fase 1 — Migrasi, Kontrak Lintas-Modul & Dokumentasi Ownership**:
   - Migrasi `00024_create_ap_payment_tables.sql` (tabel `treasury_sequences`, `ap_payments`, `ap_payment_allocations`, enum `SYSTEM_TREASURY`, kolom reversal + `reversal_date` pada `purchase_invoice_settlements`, lock `is_control_account = true` pada `2110`).
   - Penambahan `JournalTypeSystemTreasury` di `internal/accounting/journal/entity.go` dan `case JournalTypeSystemTreasury: prefix = "TRS"` di `internal/accounting/journal/repository.go`.
   - Ekstensi [`internal/procurement/ports.go`](../../procurement/ports.go) (`InvoiceStatus`, `GetPayableAging`, `GetPayableSummaryKPI`, `SettlementID`, `ReversalDate`, `ReversePaymentSettlement`) dan implementasinya di `internal/procurement/invoice`.
   - Pembaruan seeder `2110` di `internal/accounting/account/seeder.go`, 9 RBAC permission `finance:*` di `internal/auth/seeder.go`, serta dokumentasi ownership modul di `AGENTS.md` §11 dan `internal/finance/README.md`.
2. **Fase 2 — Backend `internal/finance/treasury` & Wiring**:
   - Implementasi core (`entity.go`, `errors.go`, `ports.go`, use case per-intent, `queries.go`), `persistence/` (`model.go`, `numbering.go`, `repository_gorm.go`, `schema_test.go`), `adapter/` (`procurement.go`, `accounting.go`, `audit.go`), `transport/http/` (`dto.go`, `handler.go`), wiring di `cmd/api/main.go`, serta unit test & schema test.
3. **Fase 3 — Frontend Svelte 5 (`web/AGENTS.md`)**:
   - Ekstensi prop `onlyTreasury?: boolean` pada `web/src/lib/components/CoaLookupInput.svelte` dan pembuatan `SupplierLookupInput.svelte` (server-side search debounce 300ms).
   - Halaman `APPayablesPage.svelte` (*Open Payables* & *AP Aging* dengan KPI sinkron) dan `APPaymentsPage.svelte` (*Payment Voucher* dengan arsitektur *One Dialog per Intent*: Form, Detail + Cetak BKK ber-watermark, Approve, Reject/Return, Post, Void, Cancel), beserta tipe & API client.
4. **Fase 4 — Perluasan Masa Depan (di luar Fase 1)**:
   - Pencairan kas/bank non-AP (*General Disbursement*), alur kliring 2-tahap Giro/Cek Mundur, *tiered approval limit*, pemecahan PPh per-faktur / e-Bupot, *auto-offset Debit Note / Purchase Return*, impor rekening koran, dan integrasi pembayaran bank H2H/BI-FAST.
