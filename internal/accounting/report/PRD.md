# Product Requirement Document (PRD): Financial Reporting Engine (Laporan Keuangan)

## 1. Ringkasan Eksekutif & Tujuan

Sub-modul `internal/accounting/report` adalah **mesin penyusunan laporan keuangan (*financial reporting engine*)** di HOSIM-GO. Modul ini bertanggung jawab mengagregasi, mengompilasi, dan menyajikan seluruh data pembukuan yang bersumber dari Buku Besar ([`internal/accounting/ledger`](../ledger/)) dan Bagan Akun ([`internal/accounting/account`](../account/PRD.md)) menjadi laporan keuangan terstandar untuk manajemen rumah sakit, direksi, auditor, dan regulator kesehatan.

PRD ini dirancang dengan prinsip **kepatuhan akuntansi rumah sakit Indonesia (SAK / Permenkes RI), akurasi matematis tanpa selisih, performa kueri read-only yang optimal, dan arsitektur modular yang bersih**:

1. **Pemenuhan 4 Laporan Keuangan Pokok**:
   - **Laporan Laba Rugi (*Income Statement / Statement of Profit and Loss*)**
   - **Laporan Posisi Keuangan / Neraca (*Statement of Financial Position / Balance Sheet*)**
   - **Laporan Arus Kas (*Statement of Cash Flows*)**
   - **Laporan Perubahan Ekuitas (*Statement of Changes in Equity*)**
2. **Kepatuhan Persamaan Akuntansi Mutlak**:
   - Menjamin bahwa pada Neraca: $\text{ASET} = \text{LIABILITAS} + \text{EKUITAS} + \text{LABA BERJALAN}$.
   - Sistem wajib memvalidasi status keseimbangan (*balancing sanity check*) dan menghitung selisih (*discrepancy*) secara otomatis.
3. **Penyajian Hierarkis Berjenjang (*Multi-Level COA Rollup*)**:
   - Mendukung penyajian ringkas (Level 2/3 untuk direksi/manajemen eksekutif) hingga penyajian rincian mendalam (Level 4/5 untuk akuntan/auditor).
4. **Pemisahan Jalur Read-Model (CQRS Query Service)**:
   - Mengikuti aturan [`AGENTS.md`](../../AGENTS.md#L47), modul `report` murni bersifat *read-only*. Tidak ada mutasi tabel atau lock transaksi database, sehingga kueri laporan dapat dieksekusi cepat tanpa membebani transaksi kasir/billing yang sedang berjalan.
5. **Dukungan Analisis Komparasi Periode (*MoM & YoY Analysis*)**:
   - Kemampuan membandingkan performa keuangan periode berjalan dengan periode sebelumnya (*Month-over-Month*) atau tahun sebelumnya (*Year-over-Year*).

---

## 2. Alur Data & Arsitektur Pelaporan

Modul pelaporan mengagregasi data dari Buku Besar yang sudah divalidasi oleh Neraca Saldo (*Trial Balance*).

```mermaid
flowchart TD
    COA[Bagan Akun / Chart of Accounts] -->|Struktur Hierarki & Saldo Normal| REP[Financial Reporting Engine]
    JE[Jurnal Transaksi POSTED] -->|Agregasi Mutasi| GL[Buku Besar / General Ledger]
    FP[Periode Fiskal / Fiscal Period] -->|Filter Cut-Off Tanggal| GL
    GL -->|Saldo Akhir per Akun| TB[Neraca Saldo / Trial Balance]
    
    TB -->|Akun REVENUE & EXPENSE| IS[Laporan Laba Rugi / Income Statement]
    TB -->|Akun ASSET, LIABILITY, EQUITY| BS[Laporan Neraca / Balance Sheet]
    TB -->|Akun is_treasury_account| CF[Laporan Arus Kas / Cash Flow]
    
    IS -->|Laba/Rugi Bersih Periode Berjalan| EQ[Laporan Perubahan Ekuitas]
    IS -->|Laba/Rugi Bersih Periode Berjalan| BS
    EQ -->|Saldo Akhir Ekuitas| BS
    
    BS -->|Validasi Keseimbangan A = L + E| OUT[Response API JSON / UI / PDF Export]
```

---

## 3. Invariant & Aturan Bisnis Finansial (Non-Negotiable)

### 3.1 Integritas Data Sumber
1. **Hanya Jurnal `POSTED`**: Seluruh kueri laporan keuangan **HANYA** memperhitungkan voucher jurnal yang berstatus `status = 'POSTED'` dan tidak berstatus `deleted_at IS NOT NULL`. Jurnal berstatus `DRAFT` atau `REVERSED` dilarang masuk ke kalkulasi laporan keuangan resmi.
2. **Cut-Off Waktu Tegas**: Agregasi saldo dibatasi secara mutlak oleh parameter tanggal (`entry_date <= end_date`) atau periode fiskal (`fiscal_period = :period_key`).

### 3.2 Keseimbangan Neraca (*Balance Sheet Equilibrium*)
1. Formula utama Neraca:
   $$\text{Total Aset} = \text{Total Liabilitas} + \text{Total Ekuitas} + \text{Laba/(Rugi) Bersih Periode Berjalan}$$
2. Karena akun nominal (Pendapatan dan Beban) belum ditutup ke Ekuitas sebelum penutupan akhir tahun (*Year-End Closing*), sistem **WAJIB secara otomatis menginjeksi baris Laba/(Rugi) Periode Berjalan (*Current Period Net Income*)** ke dalam kelompok Ekuitas pada Laporan Neraca.
3. Status `is_balanced = true` hanya jika $\left|\text{Total Aset} - (\text{Total Liabilitas} + \text{Total Ekuitas})\right| < 0.01$. Jika ada selisih, field `discrepancy` wajib menampilkan nilai selisih secara transparan untuk investigasi audit.

### 3.3 Penanganan Akun Kontra (*Contra Accounts*)
1. Akun Aset dengan posisi `CREDIT` (misal: *1219 - Akumulasi Penyusutan Alat Medis*) wajib mengurangi total kelompok Aset Tetap, bukan menambah kredit.
2. Akun Pendapatan dengan posisi `DEBIT` (misal: *Diskon/Retur Penjualan*) wajib mengurangi Pendapatan Bruto untuk menghasilkan Pendapatan Bersih (*Net Revenue*).
3. Akun Ekuitas dengan posisi `DEBIT` (misal: *Prive / Deviden*) wajib mengurangi Total Ekuitas.

---

## 4. Spesifikasi Struktur Laporan Keuangan

### 4.1 Laporan Laba Rugi (*Income Statement*)
Struktur standar mengikuti bagan akun rumah sakit:

```text
4000 - PENDAPATAN OPERASIONAL
  ├── 4100 - Pendapatan Pelayanan Medis
  │     ├── 4101 - Pendapatan Jasa Sarana & Kamar RS
  │     ├── 4102 - Pendapatan Jasa Medis Tindakan Dokter
  │     ├── 4103 - Pendapatan Paramedis & Asuhan Keperawatan
  │     └── 4104 - Pendapatan Tindakan Laboratorium & Radiologi
  └── 4200 - Pendapatan Farmasi & BMHP
        ├── 4201 - Penjualan Obat Rawat Jalan
        └── 4202 - Penjualan Obat Rawat Inap
TOTAL PENDAPATAN OPERASIONAL (A)

5100 - HARGA POKOK PENJUALAN (HPP)
  └── 5101 - HPP Obat & BMHP Terjual
TOTAL HARGA POKOK PENJUALAN (B)

LABA KOTOR / GROSS PROFIT = (A - B)

5200 - 5400 - BEBAN OPERASIONAL
  ├── 5200 - Beban Jasa Dokter & Paramedis
  ├── 5300 - Beban Gaji & Kesejahteraan Karyawan
  ├── 5400 - Beban Pemeliharaan & Operasional Sarana RS
  └── 5500 - Beban Penyusutan & Amortisasi
TOTAL BEBAN OPERASIONAL (C)

LABA OPERASIONAL / OPERATING INCOME (EBIT) = (LABA KOTOR - C)

6000 & 7000 - PENDAPATAN & (BEBAN) NON-OPERASIONAL
  ├── 6100 - Pendapatan Jasa Giro & Bunga Bank
  └── 7100 - Beban Administrasi Bank & Pajak
TOTAL NON-OPERASIONAL NETTO (D)

LABA / (RUGI) BERSIH / NET INCOME = (LABA OPERASIONAL + D)
```

### 4.2 Laporan Posisi Keuangan / Neraca (*Balance Sheet*)
```text
ASET
  1100 - ASET LANCAR
    ├── 1110 - Kas dan Setara Kas (Kasir, Bank Mandiri, Bank BCA)
    ├── 1120 - Piutang Pelayanan (Pasien Umum, BPJS Kesehatan, Asuransi)
    ├── 1130 - Persediaan (Obat Farmasi, BMHP, Logistik Umum)
    └── 1140 - Beban Dibayar di Muka (Uang Muka Sewa/Asuransi)
    Subtotal Aset Lancar
  1200 - ASET TETAP
    ├── 1210 - Peralatan Medis & Laboratorium
    ├── 1219 - Akumulasi Penyusutan Alat Medis (KONTRA: Minus)
    ├── 1220 - Bangunan & Prasarana RS
    └── 1229 - Akumulasi Penyusutan Bangunan (KONTRA: Minus)
    Subtotal Aset Tetap
TOTAL ASET (X)

LIABILITAS
  2100 - LIABILITAS JANGKA PENDEK
    ├── 2110 - Hutang Usaha Pembelian Obat PBF
    ├── 2120 - Hutang Jasa Medis Dokter
    └── 2140 - Uang Muka Biaya Perawatan Pasien
    Subtotal Liabilitas Jangka Pendek
  2200 - LIABILITAS JANGKA PANJANG
    └── 2210 - Hutang Investasi Bank
    Subtotal Liabilitas Jangka Panjang
TOTAL LIABILITAS (Y)

EKUITAS
  3100 - Modal Disetor / Modal Pemilik
  3200 - Saldo Laba Ditahan (Retained Earnings Tahun Lalu)
  [SYSTEM INJECTED] - Laba / (Rugi) Bersih Periode Berjalan
TOTAL EKUITAS (Z)

TOTAL LIABILITAS & EKUITAS = (Y + Z)
[VALIDASI: TOTAL ASET (X) == TOTAL LIABILITAS & EKUITAS (Y + Z)]
```

### 4.3 Laporan Arus Kas (*Statement of Cash Flows*)
Disusun menggunakan metode pergerakan akun kas/bank (`is_treasury_account = true`):
1. **Aktivitas Operasi (*Operating Activities*)**:
   - Penerimaan kas dari pasien umum & klaim BPJS Kesehatan.
   - Pembayaran kas ke pemasok obat/PBF dan pengeluaran BMHP.
   - Pembayaran kas untuk gaji, jasa dokter, dan operasional rumah sakit.
2. **Aktivitas Investasi (*Investing Activities*)**:
   - Pembelian aset tetap (alat kesehatan baru, renovasi ruang perawatan).
   - Penjualan/pelepasan aset tetap lama.
3. **Aktivitas Pendanaan (*Financing Activities*)**:
   - Penambahan setoran modal pemilik/yayasan RS.
   - Penarikan atau pelunasan pinjaman bank jangka panjang.
4. **Rekonsiliasi Kas**:
   $$\text{Kas Awal Periode} + \text{Kenaikan/(Penurunan) Kas Bersih} = \text{Kas Akhir Periode}$$
   *(Wajib cocok 100% dengan total saldo akun Kas & Bank pada Neraca).*

### 4.4 Laporan Perubahan Ekuitas (*Statement of Changes in Equity*)
1. Saldo Awal Ekuitas (per awal periode).
2. Ditambah: Tambahan modal disetor selama periode.
3. Ditambah / (Dikurangi): Laba / (Rugi) bersih periode berjalan.
4. Dikurangi: Prive / Dividen / Distribusi surplus yayasan.
5. Saldo Akhir Ekuitas (wajib sama persis dengan angka Ekuitas di Neraca).

---

## 5. Desain Endpoint REST API

Semua rute pelaporan berada di bawah prefix `/api/v1/accounting/reports` dengan proteksi otorisasi permission `accounting:read`.

### 5.1 Ringkasan Daftar Endpoint

| Method | Endpoint | Permission | Keterangan |
|---|---|---|---|
| `GET` | `/api/v1/accounting/reports/income-statement` | `accounting:read` | Laporan Laba Rugi dengan filter periode / tanggal |
| `GET` | `/api/v1/accounting/reports/balance-sheet` | `accounting:read` | Laporan Neraca Posisi Keuangan & cek keseimbangan |
| `GET` | `/api/v1/accounting/reports/cash-flow` | `accounting:read` | Laporan Arus Kas (Metode Kas/Bank) |
| `GET` | `/api/v1/accounting/reports/equity-changes` | `accounting:read` | Laporan Perubahan Modal/Ekuitas |

### 5.2 Parameter Kueri Standar (*Query Parameters*)

| Parameter | Tipe | Contoh | Keterangan |
|---|---|---|---|
| `fiscal_period` | string | `2026-10` | Filter berdasarkan bulan kalender fiskal spesifik |
| `start_date` | string (YYYY-MM-DD) | `2026-10-01` | Filter rentang tanggal awal |
| `end_date` | string (YYYY-MM-DD) | `2026-10-31` | Filter rentang tanggal akhir |
| `level` | integer | `2`, `3`, `4` | Batas kedalaman hierarki akun (default: `4` detail) |
| `compare_period`| string | `2026-09` | Opsional: Periode pembanding untuk analisis MoM/YoY |

---

## 6. Contoh Kontrak Data (DTO Schema)

### 6.1 Response: Laporan Laba Rugi (`GET /api/v1/accounting/reports/income-statement`)
```json
{
  "status": "success",
  "code": 200,
  "data": {
    "period_key": "2026-10",
    "start_date": "2026-10-01",
    "end_date": "2026-10-31",
    "currency": "IDR",
    "revenues": {
      "sections": [
        {
          "code": "4100",
          "name": "Pendapatan Pelayanan Medis",
          "total": 850000000.00,
          "accounts": [
            { "code": "4101", "name": "Pendapatan Jasa Sarana & Kamar RS", "amount": 300000000.00 },
            { "code": "4102", "name": "Pendapatan Jasa Medis Dokter", "amount": 350000000.00 },
            { "code": "4104", "name": "Pendapatan Lab & Radiologi", "amount": 200000000.00 }
          ]
        },
        {
          "code": "4200",
          "name": "Pendapatan Farmasi & BMHP",
          "total": 450000000.00,
          "accounts": [
            { "code": "4201", "name": "Penjualan Obat Rawat Jalan", "amount": 250000000.00 },
            { "code": "4202", "name": "Penjualan Obat Rawat Inap", "amount": 200000000.00 }
          ]
        }
      ],
      "total_revenue": 1300000000.00
    },
    "cogs": {
      "accounts": [
        { "code": "5100", "name": "HPP Obat & BMHP", "amount": 320000000.00 }
      ],
      "total_cogs": 320000000.00
    },
    "gross_profit": 980000000.00,
    "operating_expenses": {
      "sections": [
        { "code": "5200", "name": "Beban Jasa Dokter & Paramedis", "amount": 400000000.00 },
        { "code": "5300", "name": "Beban Gaji Karyawan", "amount": 250000000.00 },
        { "code": "5400", "name": "Beban Operasional & Pemeliharaan RS", "amount": 80000000.00 }
      ],
      "total_expenses": 730000000.00
    },
    "operating_income": 250000000.00,
    "non_operating": {
      "income": 5000000.00,
      "expense": 2000000.00,
      "net": 3000000.00
    },
    "net_income": 253000000.00
  }
}
```

### 6.2 Response: Laporan Neraca (`GET /api/v1/accounting/reports/balance-sheet`)
```json
{
  "status": "success",
  "code": 200,
  "data": {
    "as_of_date": "2026-10-31",
    "period_key": "2026-10",
    "currency": "IDR",
    "assets": {
      "current_assets": {
        "accounts": [
          { "code": "1110", "name": "Kas dan Setara Kas", "amount": 450000000.00 },
          { "code": "1120", "name": "Piutang Pelayanan & BPJS", "amount": 680000000.00 },
          { "code": "1130", "name": "Persediaan Obat & BMHP", "amount": 220000000.00 }
        ],
        "total": 1350000000.00
      },
      "fixed_assets": {
        "accounts": [
          { "code": "1210", "name": "Peralatan Medis & Lab", "amount": 1500000000.00 },
          { "code": "1219", "name": "Akumulasi Penyusutan Alat Medis", "amount": -300000000.00 }
        ],
        "total": 1200000000.00
      },
      "total_assets": 2550000000.00
    },
    "liabilities": {
      "short_term": {
        "accounts": [
          { "code": "2110", "name": "Hutang Usaha Pembelian Obat PBF", "amount": 210000000.00 },
          { "code": "2120", "name": "Hutang Jasa Medis Dokter", "amount": 87000000.00 }
        ],
        "total": 297000000.00
      },
      "long_term": {
        "accounts": [],
        "total": 0.00
      },
      "total_liabilities": 297000000.00
    },
    "equity": {
      "accounts": [
        { "code": "3100", "name": "Modal Disetor", "amount": 1800000000.00 },
        { "code": "3200", "name": "Saldo Laba Ditahan", "amount": 200000000.00 },
        { "code": "SYS_CURRENT_EARNINGS", "name": "Laba Bersih Periode Berjalan", "amount": 253000000.00 }
      ],
      "total_equity": 2253000000.00
    },
    "total_liabilities_and_equity": 2550000000.00,
    "is_balanced": true,
    "discrepancy": 0.00
  }
}
```

---

## 7. Service Contract & Go Interface

Sesuai arsitektur *clean port* HOSIM-GO:

```go
package report

import (
	"context"
	"time"
)

// ReportService mendefinisikan port bisnis untuk penyusunan laporan keuangan.
type ReportService interface {
	// GetIncomeStatement menyusun Laporan Laba Rugi untuk rentang periode yang diminta.
	GetIncomeStatement(ctx context.Context, filter ReportFilterParams) (*IncomeStatementResponse, error)

	// GetBalanceSheet menyusun Laporan Neraca Posisi Keuangan per tanggal tertentu.
	GetBalanceSheet(ctx context.Context, filter ReportFilterParams) (*BalanceSheetResponse, error)

	// GetCashFlow menyusun Laporan Arus Kas dari pergerakan akun kas & bank.
	GetCashFlow(ctx context.Context, filter ReportFilterParams) (*CashFlowResponse, error)

	// GetEquityChanges menyusun Laporan Perubahan Ekuitas.
	GetEquityChanges(ctx context.Context, filter ReportFilterParams) (*EquityChangesResponse, error)
}

// ReportRepository mendefinisikan port kueri agregasi database.
type ReportRepository interface {
	// GetAccountBalancesByTypes mengambil agregasi saldo per akun untuk tipe-tipe akun tertentu.
	GetAccountBalancesByTypes(ctx context.Context, types []string, asOfDate *time.Time, fiscalPeriod *string) ([]AccountBalanceRow, error)

	// GetCashMovements mengambil mutasi debit/kredit pada seluruh akun treasury.
	GetCashMovements(ctx context.Context, startDate, endDate *time.Time, fiscalPeriod *string) ([]CashMovementRow, error)
}
```

---

## 8. Struktur Direktori & Rencana Implementasi

```text
internal/accounting/report/
├── PRD.md              <- Dokumen spesifikasi kebutuhan produk (file ini)
├── doc.go              <- Dokumentasi package
├── dto.go              <- Definisi struct Request & Response (IncomeStatement, BalanceSheet, CashFlow, Equity)
├── repository.go       <- Implementasi GORM query aggregasi saldo dan pergerakan kas
├── service.go          <- Logika kalkulasi bisnis (Gross Profit, Operating Profit, Net Income, Injeksi Laba ke Neraca)
├── handler.go          <- Gin HTTP Handler & pendaftaran rute /api/v1/accounting/reports/*
└── service_test.go     <- Unit test pembuktian keseimbangan Neraca & perhitungan Laba Rugi
```

---

## 9. Checklist Verifikasi & Kriteria Penerimaan (Acceptance Criteria)

1. [ ] **Income Statement**:
   - Seluruh akun `REVENUE` dan `EXPENSE` teragregasi secara benar.
   - Perhitungan `Laba Bersih = Total Pendapatan - Total HPP - Total Beban Operasional + Non-Operasional Netto` akurat tanpa pembulatan menyimpang.
2. [ ] **Balance Sheet**:
   - Formula `Total Aset == Total Liabilitas + Total Ekuitas` selalu terpenuhi.
   - `Laba Bersih Periode Berjalan` dari Laba Rugi otomatis terinjeksi ke Ekuitas Neraca.
   - Akun kontra (seperti akumulasi penyusutan) mengurangi aset secara benar.
   - Status `is_balanced` bernilai `true` dan `discrepancy` bernilai `0.00`.
3. [ ] **Cash Flow**:
   - Kenaikan/penurunan bersih kas cocok dengan mutasi riil pada akun-akun `is_treasury_account`.
4. [ ] **Performa & Keamanan**:
   - Respon endpoint $\le 200\text{ ms}$ untuk rentang 1 tahun buku.
   - Hanya user dengan izin `accounting:read` yang dapat mengakses data laporan keuangan.
