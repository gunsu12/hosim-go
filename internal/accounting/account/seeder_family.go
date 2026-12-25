package account

import (
	"errors"
	"log"
	"strings"
	"time"
	"uuid"

	"hosim-go/pkg/enums"

	"gorm.io/gorm"
)

// DefaultFamilyCOA mendefinisikan bagan akun lengkap (Chart of Accounts) untuk akuntansi keuangan keluarga
// Disusun berdasarkan model keuangan keluarga di import/model keuangan.csv
var DefaultFamilyCOA = []SeedCOAItem{
	// =========================================================================
	// LEVEL 1: ROOT HEADER (KLASIFIKASI UTAMA PERSAMAAN AKUNTANSI)
	// =========================================================================
	{
		Code:        "1000",
		ParentCode:  "",
		Name:        "ASET",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Klasifikasi utama seluruh aset dan harta kekayaan keluarga"),
	},
	{
		Code:        "2000",
		ParentCode:  "",
		Name:        "LIABILITAS",
		Type:        enums.AccountTypeLiability,
		Position:    enums.AccountPositionCredit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Klasifikasi utama seluruh kewajiban dan hutang keluarga"),
	},
	{
		Code:        "3000",
		ParentCode:  "",
		Name:        "EKUITAS",
		Type:        enums.AccountTypeEquity,
		Position:    enums.AccountPositionCredit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Klasifikasi utama modal awal dan kekayaan bersih keluarga (Net Worth)"),
	},
	{
		Code:        "4000",
		ParentCode:  "",
		Name:        "PENDAPATAN",
		Type:        enums.AccountTypeRevenue,
		Position:    enums.AccountPositionCredit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Klasifikasi utama seluruh penerimaan dan pendapatan keluarga"),
	},
	{
		Code:        "5000",
		ParentCode:  "",
		Name:        "PENGELUARAN & BEBAN",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Klasifikasi utama seluruh biaya pengeluaran dan kebutuhan rumah tangga"),
	},

	// =========================================================================
	// 1. ASET (1000)
	// =========================================================================

	// LEVEL 2: KELOMPOK ASET
	{
		Code:        "1100",
		ParentCode:  "1000",
		Name:        "ASET LANCAR & KAS",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Aset likuid, kas di bank, dan piutang keluarga"),
	},
	{
		Code:        "1200",
		ParentCode:  "1000",
		Name:        "INVESTASI & PORTOFOLIO (ASET BERGERAK)",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Investasi pasar modal, SBN, emas fisik, dan emas digital"),
	},
	{
		Code:        "1300",
		ParentCode:  "1000",
		Name:        "DANA PENSIUN & JAMINAN HARI TUA (ASET TIDAK BERGERAK)",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Saldo BPJS Ketenagakerjaan JHT dan dana pensiun jangka panjang"),
	},

	// LEVEL 3: SUB-KELOMPOK ASET LANCAR (1100)
	{
		Code:        "1110",
		ParentCode:  "1100",
		Name:        "Kas dan Rekening Bank",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Rekening tabungan dan kas operasional keluarga"),
	},
	{
		Code:        "1120",
		ParentCode:  "1100",
		Name:        "Piutang Keluarga & Kerabat",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Tagihan dan piutang pinjaman kepada keluarga inti"),
	},

	// LEVEL 4: DETAIL KAS & BANK (POSTABLE & TREASURY)
	{
		Code:              "1111",
		ParentCode:        "1110",
		Name:              "Cash BCA",
		Type:              enums.AccountTypeAsset,
		Position:          enums.AccountPositionDebit,
		IsPostable:        true,
		IsTreasuryAccount: true,
		BankName:          strPtr("Bank Central Asia"),
		Currency:          "IDR",
		Description:       strPtr("Rekening operasional Bank BCA (Saldo awal CSV: Rp 21.700.000)"),
	},
	{
		Code:              "1112",
		ParentCode:        "1110",
		Name:              "Cash Mandiri",
		Type:              enums.AccountTypeAsset,
		Position:          enums.AccountPositionDebit,
		IsPostable:        true,
		IsTreasuryAccount: true,
		BankName:          strPtr("Bank Mandiri"),
		Currency:          "IDR",
		Description:       strPtr("Rekening operasional Bank Mandiri (Saldo awal CSV: Rp 742.645)"),
	},
	{
		Code:              "1113",
		ParentCode:        "1110",
		Name:              "Cash BRI",
		Type:              enums.AccountTypeAsset,
		Position:          enums.AccountPositionDebit,
		IsPostable:        true,
		IsTreasuryAccount: true,
		BankName:          strPtr("Bank BRI"),
		Currency:          "IDR",
		Description:       strPtr("Rekening tabungan Bank BRI (Saldo awal CSV: Rp 4.431.080)"),
	},

	// LEVEL 4: DETAIL PIUTANG (POSTABLE)
	{
		Code:        "1121",
		ParentCode:  "1120",
		Name:        "Piutang Pada Keluarga Inti",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Piutang pada keluarga inti (Saldo awal CSV: Rp 13.000.000, Jatuh tempo: 01/01/2027)"),
	},
	{
		Code:        "1122",
		ParentCode:  "1120",
		Name:        "Piutang Harian Keluarga Inti",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Piutang kebutuhan harian keluarga inti (Saldo awal CSV: Rp 3.000.000, Jatuh tempo: 01/01/2027)"),
	},
	{
		Code:        "1123",
		ParentCode:  "1120",
		Name:        "Piutang Kesehatan Keluarga Inti",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Piutang dana talangan kesehatan keluarga inti (Saldo awal CSV: Rp 1.000.000, Jatuh tempo: 01/01/2027)"),
	},

	// LEVEL 3: SUB-KELOMPOK INVESTASI (1200)
	{
		Code:        "1210",
		ParentCode:  "1200",
		Name:        "Logam Mulia & Emas",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Aset lindung nilai emas fisik dan emas digital"),
	},
	{
		Code:        "1220",
		ParentCode:  "1200",
		Name:        "Saham & Pasar Modal",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Portofolio saham di aplikasi sekuritas"),
	},
	{
		Code:        "1230",
		ParentCode:  "1200",
		Name:        "Portofolio Reksadana & Obligasi",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Portofolio obligasi korporasi/reksadana pada platform investasi"),
	},
	{
		Code:        "1240",
		ParentCode:  "1200",
		Name:        "Surat Berharga Negara (SBN)",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Surat Utang Negara ritel ORI dan Sukuk Tabungan ST"),
	},

	// LEVEL 4: DETAIL INVESTASI (POSTABLE)
	{
		Code:        "1211",
		ParentCode:  "1210",
		Name:        "Emas Perhiasan",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Emas perhiasan fisik (Saldo awal CSV: Rp 72.000.000, Lokasi: Fisik)"),
	},
	{
		Code:        "1212",
		ParentCode:  "1210",
		Name:        "Emas Digital (Tring) Gun",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Tabungan emas digital akun Gun (Saldo awal CSV: Rp 4.400.000, Platform: Tring)"),
	},
	{
		Code:        "1213",
		ParentCode:  "1210",
		Name:        "Emas Digital (Tring) Anik",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Tabungan emas digital akun Anik (Saldo awal CSV: Rp 18.874.889, Platform: Tring)"),
	},
	{
		Code:        "1221",
		ParentCode:  "1220",
		Name:        "Saham (Stockbit)",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Portofolio saham di Stockbit (Saldo awal CSV: Rp 3.241.500)"),
	},
	{
		Code:        "1231",
		ParentCode:  "1230",
		Name:        "Portofolio Obligasi Gun",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Portofolio obligasi akun Gun (Saldo awal CSV: Rp 39.956.278, Platform: Bibit Gun)"),
	},
	{
		Code:        "1232",
		ParentCode:  "1230",
		Name:        "Portofolio Obligasi Anik",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Portofolio obligasi akun Anik (Saldo awal CSV: Rp 43.677.974, Platform: Bibit Anik)"),
	},
	{
		Code:        "1241",
		ParentCode:  "1240",
		Name:        "SBN ORI028T3",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Obligasi Negara Ritel ORI028T3 (Saldo awal CSV: Rp 50.000.000, Jatuh tempo: 10-Nov-2028, Kustodian: BRI SBN)"),
	},
	{
		Code:        "1242",
		ParentCode:  "1240",
		Name:        "SBN ST013T4",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Sukuk Tabungan ST013T4 (Saldo awal CSV: Rp 50.000.000, Jatuh tempo: 10-Nov-2028, Kustodian: BRI SBN)"),
	},

	// LEVEL 3: DETAIL DANA PENSIUN / JHT (1300 - POSTABLE)
	{
		Code:        "1310",
		ParentCode:  "1300",
		Name:        "Saldo BPJS TK JHT Gun",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Jaminan Hari Tua BPJS Ketenagakerjaan Gun (Saldo awal CSV: Rp 24.759.898, Aplikasi: JMO)"),
	},
	{
		Code:        "1320",
		ParentCode:  "1300",
		Name:        "Saldo BPJS TK JHT Anik",
		Type:        enums.AccountTypeAsset,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Jaminan Hari Tua BPJS Ketenagakerjaan Anik (Saldo awal CSV: Rp 0 / Belum diketahui, Aplikasi: JMO)"),
	},

	// =========================================================================
	// 2. LIABILITAS (2000)
	// =========================================================================

	// LEVEL 2: KELOMPOK LIABILITAS
	{
		Code:        "2100",
		ParentCode:  "2000",
		Name:        "LIABILITAS JANGKA PENDEK & HUTANG",
		Type:        enums.AccountTypeLiability,
		Position:    enums.AccountPositionCredit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Kewajiban jangka pendek, kartu kredit, paylater, dan pinjaman sosial"),
	},

	// LEVEL 3: SUB-KELOMPOK LIABILITAS (2100)
	{
		Code:        "2110",
		ParentCode:  "2100",
		Name:        "Hutang Konsumtif & Paylater",
		Type:        enums.AccountTypeLiability,
		Position:    enums.AccountPositionCredit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Tagihan kartu kredit dan pinjaman digital paylater"),
	},
	{
		Code:        "2120",
		ParentCode:  "2100",
		Name:        "Hutang Sosial & Paguyuban",
		Type:        enums.AccountTypeLiability,
		Position:    enums.AccountPositionCredit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Kewajiban dan pinjaman pada seka, banjar, atau perkumpulan sosial"),
	},

	// LEVEL 4: DETAIL HUTANG (POSTABLE)
	{
		Code:        "2111",
		ParentCode:  "2110",
		Name:        "Hutang Kartu Kredit",
		Type:        enums.AccountTypeLiability,
		Position:    enums.AccountPositionCredit,
		IsPostable:  true,
		BankName:    strPtr("Bank Mandiri"),
		Currency:    "IDR",
		Description: strPtr("Tagihan Kartu Kredit Bank Mandiri (Saldo CSV: Rp 486.419, Jatuh tempo: 05/11/2026)"),
	},
	{
		Code:        "2112",
		ParentCode:  "2110",
		Name:        "Hutang Shopee Paylater",
		Type:        enums.AccountTypeLiability,
		Position:    enums.AccountPositionCredit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Tagihan Shopee Paylater (Saldo CSV: Rp 118.099, Jatuh tempo: 05/11/2026)"),
	},
	{
		Code:        "2121",
		ParentCode:  "2120",
		Name:        "Hutang Pada Seka Gong",
		Type:        enums.AccountTypeLiability,
		Position:    enums.AccountPositionCredit,
		IsPostable:  true,
		BankName:    strPtr("Bank BRI"),
		Currency:    "IDR",
		Description: strPtr("Pinjaman paguyuban Seka Gong melalui Bank BRI (Saldo CSV: Rp 3.944.300, Jatuh tempo: 01/01/2027)"),
	},

	// =========================================================================
	// 3. EKUITAS (3000)
	// =========================================================================

	// LEVEL 2: KELOMPOK EKUITAS
	{
		Code:        "3100",
		ParentCode:  "3000",
		Name:        "EKUITAS & KEKAYAAN BERSIH KELUARGA",
		Type:        enums.AccountTypeEquity,
		Position:    enums.AccountPositionCredit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Modal awal dan akumulasi surplus/defisit kekayaan bersih keluarga"),
	},

	// LEVEL 3: DETAIL EKUITAS (POSTABLE)
	{
		Code:        "3110",
		ParentCode:  "3100",
		Name:        "Modal Awal Bersih Keluarga",
		Type:        enums.AccountTypeEquity,
		Position:    enums.AccountPositionCredit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Opening Balance Equity / Kekayaan bersih awal per 26 Oktober 2026"),
	},
	{
		Code:        "3210",
		ParentCode:  "3100",
		Name:        "Saldo Akumulasi Surplus / Defisit",
		Type:        enums.AccountTypeEquity,
		Position:    enums.AccountPositionCredit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Retained Earnings / Akumulasi surplus-defisit pendapatan terhadap pengeluaran"),
	},

	// =========================================================================
	// 4. PENDAPATAN (4000)
	// =========================================================================

	// LEVEL 2: KELOMPOK PENDAPATAN
	{
		Code:        "4100",
		ParentCode:  "4000",
		Name:        "PENDAPATAN POKOK & GAJI",
		Type:        enums.AccountTypeRevenue,
		Position:    enums.AccountPositionCredit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Gaji dan penghasilan rutin bulanan"),
	},
	{
		Code:        "4200",
		ParentCode:  "4000",
		Name:        "PENDAPATAN INVESTASI & PASIF",
		Type:        enums.AccountTypeRevenue,
		Position:    enums.AccountPositionCredit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Imbal hasil kupon SBN, dividen saham, dan bunga obligasi"),
	},
	{
		Code:        "4300",
		ParentCode:  "4000",
		Name:        "PENDAPATAN FREELANCE & LAIN-LAIN",
		Type:        enums.AccountTypeRevenue,
		Position:    enums.AccountPositionCredit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Penghasilan sampingan lepas, bonus tahunan, dan THR"),
	},

	// LEVEL 3: DETAIL PENDAPATAN (POSTABLE)
	{
		Code:        "4101",
		ParentCode:  "4100",
		Name:        "Gaji Bulanan Gun",
		Type:        enums.AccountTypeRevenue,
		Position:    enums.AccountPositionCredit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Gaji bulanan Gun (Estimasi rutin: Rp 7.000.000/bulan)"),
	},
	{
		Code:        "4102",
		ParentCode:  "4100",
		Name:        "Gaji Bulanan Anik",
		Type:        enums.AccountTypeRevenue,
		Position:    enums.AccountPositionCredit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Gaji bulanan Anik (Estimasi rutin: Rp 4.200.000/bulan)"),
	},
	{
		Code:        "4201",
		ParentCode:  "4200",
		Name:        "Pendapatan Kupon SBN ORI028T3",
		Type:        enums.AccountTypeRevenue,
		Position:    enums.AccountPositionCredit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Pendapatan kupon bulanan SBN ORI028T3 (Estimasi: Rp 200.000/bulan)"),
	},
	{
		Code:        "4202",
		ParentCode:  "4200",
		Name:        "Pendapatan Kupon SBN ST013T4",
		Type:        enums.AccountTypeRevenue,
		Position:    enums.AccountPositionCredit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Pendapatan kupon bulanan SBN ST013T4 (Estimasi: Rp 240.000/bulan)"),
	},
	{
		Code:        "4301",
		ParentCode:  "4300",
		Name:        "Pendapatan Freelance",
		Type:        enums.AccountTypeRevenue,
		Position:    enums.AccountPositionCredit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Pendapatan proyek freelance / pekerjaan sampingan"),
	},
	{
		Code:        "4401",
		ParentCode:  "4300",
		Name:        "Tunjangan Hari Raya (THR) & Bonus",
		Type:        enums.AccountTypeRevenue,
		Position:    enums.AccountPositionCredit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Tunjangan Hari Raya (THR), bonus tahunan, dan pendapatan insidentil"),
	},

	// =========================================================================
	// 5. PENGELUARAN & BEBAN (5000)
	// =========================================================================

	// LEVEL 2: KELOMPOK BEBAN
	{
		Code:           "5100",
		ParentCode:     "5000",
		Name:           "BEBAN UTILITAS, TRANSPORTASI & DIGITAL",
		Type:           enums.AccountTypeExpense,
		Position:       enums.AccountPositionDebit,
		ReportCategory: enums.ReportCategoryOperatingExpense,
		IsPostable:     false,
		Currency:       "IDR",
		Description:    strPtr("Tagihan utilitas rumah, transportasi BBM, dan langganan cloud/AI"),
	},
	{
		Code:        "5200",
		ParentCode:  "5000",
		Name:        "BEBAN KONSUMSI & RUMAH TANGGA",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Kebutuhan pangan, belanja dapur, konsumsi keluarga, dan laundry"),
	},
	{
		Code:        "5300",
		ParentCode:  "5000",
		Name:        "BEBAN SOSIAL & KEMASYARAKATAN (ADAT)",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Iuran sosial arisan, denda adat, pantus, dan kegiatan paguyuban seka"),
	},
	{
		Code:        "5400",
		ParentCode:  "5000",
		Name:        "BEBAN PENDIDIKAN & PENGEMBANGAN ANAK",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  false,
		Currency:    "IDR",
		Description: strPtr("Biaya sekolah anak, SPP Playgroup, dan les keterampilan"),
	},

	// LEVEL 3: DETAIL BEBAN UTILITAS (POSTABLE)
	{
		Code:        "5101",
		ParentCode:  "5100",
		Name:        "Listrik + Air",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Tagihan listrik PLN dan air PDAM (Estimasi: Rp 200.000/bulan)"),
	},
	{
		Code:        "5102",
		ParentCode:  "5100",
		Name:        "Internet Rumah",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Tagihan WiFi / internet fixed broadband (Estimasi: Rp 266.000/bulan)"),
	},
	{
		Code:        "5103",
		ParentCode:  "5100",
		Name:        "Google AI Pro + Cloud Storage",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Langganan Google AI Pro dan penyimpanan cloud (Estimasi: Rp 342.990/bulan)"),
	},
	{
		Code:        "5104",
		ParentCode:  "5100",
		Name:        "Bensin & Bahan Bakar",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Biaya bahan bakar bensin kendaraan operasional (Estimasi: Rp 400.000/bulan)"),
	},
	{
		Code:        "5105",
		ParentCode:  "5100",
		Name:        "Kuota Mobile",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Paket data seluler smartphone (Estimasi: Rp 100.000/bulan)"),
	},

	// LEVEL 3: DETAIL BEBAN KONSUMSI (POSTABLE)
	{
		Code:        "5201",
		ParentCode:  "5200",
		Name:        "Biaya Konsumsi Gun (Tabungan Gun)",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Konsumsi pribadi Gun yang didanai dari tabungan Gun (Estimasi: Rp 3.000.000/bulan)"),
	},
	{
		Code:        "5202",
		ParentCode:  "5200",
		Name:        "Biaya Konsumsi Anik (Tabungan Gun)",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Konsumsi pribadi Anik yang didanai dari tabungan Gun (Estimasi: Rp 1.000.000/bulan)"),
	},
	{
		Code:        "5203",
		ParentCode:  "5200",
		Name:        "Biaya Konsumsi Anak Harian",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Biaya jajan dan konsumsi harian anak (Estimasi: Rp 400.000/bulan)"),
	},
	{
		Code:        "5204",
		ParentCode:  "5200",
		Name:        "Biaya Konsumsi Anak Mingguan",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Biaya belanja makanan dan gizi anak mingguan (Estimasi: Rp 400.000/bulan)"),
	},
	{
		Code:        "5205",
		ParentCode:  "5200",
		Name:        "Biaya Laundry",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Biaya cuci pakaian dan laundry kiloan keluarga (Estimasi: Rp 200.000/bulan)"),
	},

	// LEVEL 3: DETAIL BEBAN SOSIAL & ADAT (POSTABLE)
	{
		Code:        "5301",
		ParentCode:  "5300",
		Name:        "Iuran Arisan",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Iuran rutin arisan lingkungan / keluarga (Estimasi: Rp 50.000/bulan)"),
	},
	{
		Code:        "5302",
		ParentCode:  "5300",
		Name:        "Biaya Denda dan Pantus",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Biaya denda absen adat dan iuran pantus Seka Gong / Banjar (Estimasi: Rp 100.000/bulan)"),
	},

	// LEVEL 3: DETAIL BEBAN PENDIDIKAN ANAK (POSTABLE)
	{
		Code:        "5401",
		ParentCode:  "5400",
		Name:        "SPP Pelita Bunda PG",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Iuran bulanan SPP Playgroup Pelita Bunda (Estimasi: Rp 550.000/bulan)"),
	},
	{
		Code:        "5402",
		ParentCode:  "5400",
		Name:        "Les Renang",
		Type:        enums.AccountTypeExpense,
		Position:    enums.AccountPositionDebit,
		IsPostable:  true,
		Currency:    "IDR",
		Description: strPtr("Biaya les kursus renang anak (Estimasi: Rp 150.000/bulan)"),
	},
}

// SeedFamilyChartOfAccounts mengeksekusi inisialisasi bagan akun keluarga secara terstruktur dan idempotent.
func SeedFamilyChartOfAccounts(db *gorm.DB) error {
	siteID, err := resolveDefaultSiteID(db)
	if err != nil {
		return err
	}
	return SeedFamilyChartOfAccountsForSite(db, siteID)
}

func SeedFamilyChartOfAccountsForSite(db *gorm.DB, siteID string) error {
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return errors.New("site_id wajib diisi")
	}
	log.Printf("[SEEDER] Memeriksa & melakukan seeding Bagan Akun Keuangan Keluarga (Family COA) (site=%s)...", siteID)

	now := time.Now()
	accountMap := make(map[string]ChartOfAccount)

	// 1. Muat akun yang sudah ada di database untuk site ini
	var existingAccounts []ChartOfAccount
	if err := db.Where("site_id = ?", siteID).Find(&existingAccounts).Error; err != nil {
		return err
	}
	for _, acc := range existingAccounts {
		accountMap[acc.Code] = acc
	}

	// 2. Iterasi akun keluarga dan lakukan upsert terarah
	for _, item := range DefaultFamilyCOA {
		reportCat := item.ReportCategory
		if reportCat == "" {
			if strings.HasPrefix(item.Code, "51") && item.Type == enums.AccountTypeExpense {
				reportCat = enums.ReportCategoryOperatingExpense
			} else {
				reportCat = enums.DefaultReportCategory(item.Type, item.Code, item.Position)
			}
		}
		cfActivity := item.CashFlowActivity
		if cfActivity == "" {
			cfActivity = enums.DefaultCashFlowActivity(item.Type, reportCat)
		}

		existing, found := accountMap[item.Code]
		if found {
			// Perbarui metadata akun agar sesuai model keluarga
			updates := map[string]interface{}{
				"name":                item.Name,
				"description":         item.Description,
				"report_category":     reportCat,
				"cash_flow_activity":  cfActivity,
				"is_postable":         item.IsPostable,
				"is_treasury_account": item.IsTreasuryAccount,
				"bank_name":           item.BankName,
				"bank_account_number": item.BankAccountNumber,
				"currency":            item.Currency,
				"updated_at":          now,
				"updated_by":          "system-family-seeder",
			}
			if err := db.Model(&ChartOfAccount{}).Where("site_id = ? AND id = ?", siteID, existing.ID).Updates(updates).Error; err != nil {
				return err
			}
			// Update cache lokal
			existing.Name = item.Name
			existing.Description = item.Description
			existing.IsPostable = item.IsPostable
			existing.IsTreasuryAccount = item.IsTreasuryAccount
			existing.BankName = item.BankName
			existing.BankAccountNumber = item.BankAccountNumber
			accountMap[item.Code] = existing
			continue
		}

		// Hitung relasi parent dan kedalaman level pohon
		var parentID *string
		var parentCode *string
		level := 1

		if item.ParentCode != "" {
			parent, parentFound := accountMap[item.ParentCode]
			if parentFound {
				pID := parent.ID
				pCode := parent.Code
				parentID = &pID
				parentCode = &pCode
				level = parent.AccountLevel + 1

				// Jika parent sebelumnya ditandai postable, jadikan header (non-postable)
				if parent.IsPostable {
					if err := db.Model(&ChartOfAccount{}).Where("site_id = ? AND id = ?", siteID, parent.ID).Update("is_postable", false).Error; err != nil {
						return err
					}
					parent.IsPostable = false
					accountMap[item.ParentCode] = parent
				}
			}
		}

		newAccount := ChartOfAccount{
			ID:                uuid.NewV7().String(),
			SiteID:            siteID,
			ParentID:          parentID,
			ParentCode:        parentCode,
			Code:              strings.TrimSpace(item.Code),
			Name:              strings.TrimSpace(item.Name),
			Description:       item.Description,
			Type:              item.Type,
			Position:          item.Position,
			ReportCategory:    reportCat,
			CashFlowActivity:  cfActivity,
			AccountLevel:      level,
			IsPostable:        item.IsPostable,
			IsTreasuryAccount: item.IsTreasuryAccount,
			IsControlAccount:  item.IsControlAccount,
			BankName:          item.BankName,
			BankAccountNumber: item.BankAccountNumber,
			Currency:          item.Currency,
			IsActive:          true,
			CreatedBy:         "system-family-seeder",
			UpdatedBy:         "system-family-seeder",
			CreatedAt:         now,
			UpdatedAt:         now,
		}

		if err := db.Select("*").Create(&newAccount).Error; err != nil {
			return err
		}

		accountMap[newAccount.Code] = newAccount
	}

	log.Printf("[SEEDER] Berhasil menyemai %d akun dalam Bagan Akun Keuangan Keluarga.\n", len(DefaultFamilyCOA))
	return nil
}
