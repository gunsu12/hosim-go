# Modul Finance (Keuangan & Tarif Rumah Sakit)

Dokumentasi arsitektur dan bisnis modul `finance` di HOSIM-GO.

---

## 1. 🎯 Peran & Batasan Modul (Module Boundary)

Sesuai [AGENTS.md § 11](../../AGENTS.md), modul `finance` bertanggung jawab atas **master data keuangan, penentuan kebijakan tarif, serta pencairan hutang pemasok (AP Payment / Treasury)** rumah sakit:
- **Payer / Customer**: Penjamin pembayaran pasien (Umum/Personal, BPJS Kesehatan, Asuransi Swasta, Korporat).
- **Tariff Class**: Kelas layanan tarif (VVIP, VIP, Kelas I, II, III, Non-Kelas).
- **Tariff Component**: Pos alokasi pecahan tarif (Jasa RS/Sarana, Jasa Medis Dokter, Jasa Paramedis).
- **Price Plan (Buku Tarif)**: Kebijakan dan matriks nominal tarif berdasarkan layanan, kelas tarif, dan masa berlaku.
- **Treasury (AP Payment & Supplier Disbursement)**: Pembayaran faktur hutang PBF/vendor, alokasi multi-faktur, *maker-checker*, *AP Aging*, dan jurnal otomatis `SYSTEM_TREASURY`.

Modul ini menyediakan referensi finansial yang nantinya diorkestrasi oleh modul **Billing / Kasir** saat menghitung total tagihan kunjungan (*encounter*).

---

## 2. 🧩 Sub-Modul dalam `internal/finance`

```text
internal/finance/
├── customer/            # Master Penjamin / Payer (BPJS, Asuransi, Korporat, Umum)
├── customercontract/    # Master Kontrak Kerja Sama (PKS) Penjamin
├── tariffclass/         # Master Kelas Tarif (VIP, Kelas 1, 2, 3, Non-Kelas)
├── tariffcomponent/     # Master Komponen Tarif (Jasa RS, Jasa Dokter, Paramedis)
├── priceplan/           # Kebijakan Buku Tarif Dasar & Matriks Harga Layanan
├── priceschema/         # Skema Penyesuaian Harga per PKS Customer (Markup/Diskon)
└── treasury/            # AP Payment & Supplier Disbursement (Payment Voucher & AP Aging)
```

| Sub-Modul | Deskripsi | Jalur Arsitektur |
|---|---|---|
| [`customer`](customer/README.md) | Data penjamin bayar dan tipe customer | Jalur A (Master Data) |
| [`customercontract`](customercontract/PRD.md) | Kontrak PKS penjamin: lifecycle, termin, batas kredit, syarat jaminan | Jalur B (Business Workflow) |
| [`tariffclass`](tariffclass/README.md) | Kategori kelas tarif untuk akomodasi dan tindakan | Jalur A (Master Data) |
| [`tariffcomponent`](tariffcomponent/README.md) | Pos pembagian pendapatan (*revenue split*) | Jalur A (Master Data) |
| [`priceplan`](priceplan/PRD.md) | Buku tarif layanan dasar, matriks harga per kelas, dan riwayat revisi | Jalur B (Business Workflow) |
| [`priceschema`](priceschema/README.md) | Aturan penyesuaian tarif per PKS (override bertingkat & cost sharing) | Jalur B (Business Workflow) |
| [`treasury`](treasury/PRD.md) | Pembayaran hutang pemasok (PV), alokasi multi-faktur, *AP Aging*, dan reversal atomik | Jalur B (Business Workflow) |

---

## 3. 📊 Konsep Alur Penentuan Tarif

```mermaid
flowchart TD
    subgraph Pasien_Encounter [Pendaftaran & Kunjungan]
        ENC[Encounter Pasien]
    end

    subgraph Master_Finansial [Modul Finance]
        CUST[Customer / Penjamin<br/>BPJS / Umum / Asuransi]
        TC[Tariff Class<br/>VIP / Kelas 1 / Non-Kelas]
        COMP[Tariff Component<br/>Jasa RS, Dokter, Paramedis]
        PP[Price Plan / Buku Tarif<br/>Matriks Tarif Efektif]
    end

    subgraph Modul_Billing [Modul Billing]
        BILL[Kalkulasi Tagihan & Invoice]
    end

    ENC -->|Ditanggung oleh| CUST
    ENC -->|Memilih kelas layanan| TC
    TC -->|Menentukan kelas harga| PP
    COMP -->|Rincian pecahan pos| PP
    PP -->|Menghasilkan rincian biaya| BILL
```

---

## 4. 🛡️ Aturan Bisnis & Integritas Data

1. **Pemisahan Penjamin vs Kelas Layanan**:
   - `Customer` menentukan **siapa** yang menanggung pembayaran.
   - `TariffClass` menentukan **acuan kelas biaya** yang digunakan.
2. **Audit & Ketertelusuran**:
   - Seluruh mutasi master data mencatat `created_by`, `updated_by`, dan `deleted_by`.
   - Modifikasi tarif aktif memerlukan riwayat versi (*effective dates*) agar tagihan historis tidak berubah.
3. **Soft Delete**:
   - Data referensi yang sudah digunakan dalam transaksi tagihan atau rekam medis aktif dilarang dihapus secara permanen (*hard delete*).
