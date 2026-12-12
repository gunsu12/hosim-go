package report

import (
	"errors"
	"time"

	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

const (
	DefaultReportLevel        = 4
	MinReportLevel            = 1
	MaxReportLevel            = 5
	DefaultCurrency           = "IDR"
	SystemCurrentEarningsCode = "SYS_CURRENT_EARNINGS"
)

var (
	ErrInvalidFilter       = errors.New("parameter filter laporan tidak valid")
	ErrInvalidDateFormat   = errors.New("format tanggal tidak valid, gunakan format YYYY-MM-DD")
	ErrInvalidDateRange    = errors.New("rentang tanggal tidak valid: start_date tidak boleh melebihi end_date")
	ErrInvalidFiscalPeriod = errors.New("format fiscal_period tidak valid, gunakan format YYYY-MM")
	ErrInvalidLevel        = errors.New("parameter level hierarki akun harus bernilai antara 1 sampai 5")
)

// ReportFilterParams mendefinisikan parameter penyaringan untuk penyusunan laporan keuangan.
type ReportFilterParams struct {
	FiscalPeriod  *string
	StartDate     *time.Time
	EndDate       *time.Time
	Level         int
	ComparePeriod *string
	DepartmentID  *string
}

// AccountMetaRow merepresentasikan metadata bagan akun untuk kebutuhan hierarki dan rollup laporan.
type AccountMetaRow struct {
	ID                string                      `gorm:"column:id"`
	ParentID          *string                     `gorm:"column:parent_id"`
	ParentCode        *string                     `gorm:"column:parent_code"`
	Code              string                      `gorm:"column:code"`
	Name              string                      `gorm:"column:name"`
	Type              enums.AccountType           `gorm:"column:type"`
	Position          enums.AccountPosition       `gorm:"column:position"`
	ReportCategory    enums.AccountReportCategory `gorm:"column:report_category"`
	CashFlowActivity  enums.CashFlowActivity      `gorm:"column:cash_flow_activity"`
	AccountLevel      int                         `gorm:"column:account_level"`
	IsPostable        bool                        `gorm:"column:is_postable"`
	IsTreasuryAccount bool                        `gorm:"column:is_treasury_account"`
	Currency          string                      `gorm:"column:currency"`
}

// AccountBalanceRow merepresentasikan hasil agregasi saldo debit/kredit per akun dari database.
type AccountBalanceRow struct {
	AccountID        string                      `gorm:"column:account_id"`
	AccountCode      string                      `gorm:"column:account_code"`
	AccountName      string                      `gorm:"column:account_name"`
	AccountType      enums.AccountType           `gorm:"column:account_type"`
	Position         enums.AccountPosition       `gorm:"column:position"`
	ReportCategory   enums.AccountReportCategory `gorm:"column:report_category"`
	CashFlowActivity enums.CashFlowActivity      `gorm:"column:cash_flow_activity"`
	TotalDebit       decimal.Decimal             `gorm:"column:total_debit"`
	TotalCredit      decimal.Decimal             `gorm:"column:total_credit"`
}

// CashVoucherLineRow merepresentasikan satu baris jurnal pada voucher yang menyentuh akun treasury.
type CashVoucherLineRow struct {
	JournalEntryID    string                      `gorm:"column:journal_entry_id"`
	AccountID         string                      `gorm:"column:account_id"`
	AccountCode       string                      `gorm:"column:account_code"`
	AccountName       string                      `gorm:"column:account_name"`
	AccountType       enums.AccountType           `gorm:"column:account_type"`
	Position          enums.AccountPosition       `gorm:"column:position"`
	ReportCategory    enums.AccountReportCategory `gorm:"column:report_category"`
	CashFlowActivity  enums.CashFlowActivity      `gorm:"column:cash_flow_activity"`
	IsTreasuryAccount bool                        `gorm:"column:is_treasury_account"`
	EntryPosition     string                      `gorm:"column:entry_position"`
	Amount            decimal.Decimal             `gorm:"column:amount"`
}

// ReportAccountLine merepresentasikan satu baris akun pada laporan keuangan.
type ReportAccountLine struct {
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	AccountLevel int     `json:"account_level"`
	IsContra     bool    `json:"is_contra,omitempty"`
	Amount       float64 `json:"amount"`
}

// ReportSection merepresentasikan kelompok bagian laporan yang berisi daftar akun dan subtotalnya.
type ReportSection struct {
	Code     string              `json:"code"`
	Name     string              `json:"name"`
	Total    float64             `json:"total"`
	Accounts []ReportAccountLine `json:"accounts"`
}

// ComparisonMetric menyajikan perbandingan nilai periode berjalan terhadap periode pembanding.
type ComparisonMetric struct {
	Current     float64 `json:"current"`
	Previous    float64 `json:"previous"`
	Variance    float64 `json:"variance"`
	VariancePct float64 `json:"variance_pct"`
}

// IncomeStatementRevenues memuat rincian pendapatan operasional rumah sakit.
type IncomeStatementRevenues struct {
	Sections     []ReportSection `json:"sections"`
	TotalRevenue float64         `json:"total_revenue"`
}

// IncomeStatementCOGS memuat rincian harga pokok penjualan (HPP) obat & BMHP.
type IncomeStatementCOGS struct {
	Accounts  []ReportAccountLine `json:"accounts"`
	TotalCOGS float64             `json:"total_cogs"`
}

// IncomeStatementOperatingExpenses memuat rincian beban operasional rumah sakit.
type IncomeStatementOperatingExpenses struct {
	Sections      []ReportSection `json:"sections"`
	TotalExpenses float64         `json:"total_expenses"`
}

// IncomeStatementNonOperating memuat pendapatan dan beban di luar usaha pokok rumah sakit.
type IncomeStatementNonOperating struct {
	Income          float64             `json:"income"`
	Expense         float64             `json:"expense"`
	Net             float64             `json:"net"`
	IncomeAccounts  []ReportAccountLine `json:"income_accounts"`
	ExpenseAccounts []ReportAccountLine `json:"expense_accounts"`
}

// IncomeStatementComparison memuat ringkasan perbandingan Laba Rugi antar periode.
type IncomeStatementComparison struct {
	PeriodKey       string           `json:"period_key"`
	StartDate       string           `json:"start_date"`
	EndDate         string           `json:"end_date"`
	TotalRevenue    ComparisonMetric `json:"total_revenue"`
	TotalCOGS       ComparisonMetric `json:"total_cogs"`
	GrossProfit     ComparisonMetric `json:"gross_profit"`
	TotalExpenses   ComparisonMetric `json:"total_expenses"`
	OperatingIncome ComparisonMetric `json:"operating_income"`
	NetIncome       ComparisonMetric `json:"net_income"`
}

// IncomeStatementResponse adalah kontrak response Laporan Laba Rugi.
type IncomeStatementResponse struct {
	PeriodKey         *string                          `json:"period_key,omitempty"`
	StartDate         *string                          `json:"start_date,omitempty"`
	EndDate           *string                          `json:"end_date,omitempty"`
	Currency          string                           `json:"currency"`
	Level             int                              `json:"level"`
	Revenues          IncomeStatementRevenues          `json:"revenues"`
	COGS              IncomeStatementCOGS              `json:"cogs"`
	GrossProfit       float64                          `json:"gross_profit"`
	OperatingExpenses IncomeStatementOperatingExpenses `json:"operating_expenses"`
	OperatingIncome   float64                          `json:"operating_income"`
	NonOperating      IncomeStatementNonOperating      `json:"non_operating"`
	NetIncome         float64                          `json:"net_income"`
	Comparison        *IncomeStatementComparison       `json:"comparison,omitempty"`
	GeneratedAt       time.Time                        `json:"generated_at"`
}

// BalanceSheetGroup memuat daftar akun dan subtotal untuk satu sub-kelompok neraca.
type BalanceSheetGroup struct {
	Accounts []ReportAccountLine `json:"accounts"`
	Total    float64             `json:"total"`
}

// BalanceSheetAssets memuat pengelompokan aset lancar dan aset tetap.
type BalanceSheetAssets struct {
	CurrentAssets BalanceSheetGroup `json:"current_assets"`
	FixedAssets   BalanceSheetGroup `json:"fixed_assets"`
	TotalAssets   float64           `json:"total_assets"`
}

// BalanceSheetLiabilities memuat pengelompokan liabilitas jangka pendek dan jangka panjang.
type BalanceSheetLiabilities struct {
	ShortTerm        BalanceSheetGroup `json:"short_term"`
	LongTerm         BalanceSheetGroup `json:"long_term"`
	TotalLiabilities float64           `json:"total_liabilities"`
}

// BalanceSheetEquity memuat akun ekuitas serta injeksi otomatis laba/rugi periode berjalan.
type BalanceSheetEquity struct {
	Accounts        []ReportAccountLine `json:"accounts"`
	CurrentEarnings float64             `json:"current_earnings"`
	TotalEquity     float64             `json:"total_equity"`
}

// BalanceSheetComparison memuat ringkasan perbandingan posisi Neraca antar periode.
type BalanceSheetComparison struct {
	PeriodKey        string           `json:"period_key"`
	AsOfDate         string           `json:"as_of_date"`
	TotalAssets      ComparisonMetric `json:"total_assets"`
	TotalLiabilities ComparisonMetric `json:"total_liabilities"`
	TotalEquity      ComparisonMetric `json:"total_equity"`
}

// BalanceSheetResponse adalah kontrak response Laporan Posisi Keuangan (Neraca).
type BalanceSheetResponse struct {
	AsOfDate                  string                  `json:"as_of_date"`
	PeriodKey                 *string                 `json:"period_key,omitempty"`
	Currency                  string                  `json:"currency"`
	Level                     int                     `json:"level"`
	Assets                    BalanceSheetAssets      `json:"assets"`
	Liabilities               BalanceSheetLiabilities `json:"liabilities"`
	Equity                    BalanceSheetEquity      `json:"equity"`
	TotalLiabilitiesAndEquity float64                 `json:"total_liabilities_and_equity"`
	IsBalanced                bool                    `json:"is_balanced"`
	Discrepancy               float64                 `json:"discrepancy"`
	Comparison                *BalanceSheetComparison `json:"comparison,omitempty"`
	GeneratedAt               time.Time               `json:"generated_at"`
}

// CashFlowActivitySection memuat rincian arus kas masuk, keluar, dan neto untuk satu aktivitas.
type CashFlowActivitySection struct {
	Items   []ReportAccountLine `json:"items"`
	Inflow  float64             `json:"inflow"`
	Outflow float64             `json:"outflow"`
	Net     float64             `json:"net"`
}

// TreasuryAccountSummary memuat ringkasan saldo awal, mutasi bersih, dan saldo akhir per akun kas/bank.
type TreasuryAccountSummary struct {
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	OpeningBalance float64 `json:"opening_balance"`
	NetChange      float64 `json:"net_change"`
	EndingBalance  float64 `json:"ending_balance"`
}

// CashFlowComparison memuat ringkasan perbandingan Laporan Arus Kas antar periode.
type CashFlowComparison struct {
	PeriodKey         string           `json:"period_key"`
	StartDate         string           `json:"start_date"`
	EndDate           string           `json:"end_date"`
	OperatingNet      ComparisonMetric `json:"operating_net"`
	InvestingNet      ComparisonMetric `json:"investing_net"`
	FinancingNet      ComparisonMetric `json:"financing_net"`
	NetCashChange     ComparisonMetric `json:"net_cash_change"`
	EndingCashBalance ComparisonMetric `json:"ending_cash_balance"`
}

// CashFlowResponse adalah kontrak response Laporan Arus Kas.
type CashFlowResponse struct {
	PeriodKey          *string                  `json:"period_key,omitempty"`
	StartDate          *string                  `json:"start_date,omitempty"`
	EndDate            *string                  `json:"end_date,omitempty"`
	Currency           string                   `json:"currency"`
	Operating          CashFlowActivitySection  `json:"operating"`
	Investing          CashFlowActivitySection  `json:"investing"`
	Financing          CashFlowActivitySection  `json:"financing"`
	OpeningCashBalance float64                  `json:"opening_cash_balance"`
	NetCashChange      float64                  `json:"net_cash_change"`
	EndingCashBalance  float64                  `json:"ending_cash_balance"`
	ActualEndingCash   float64                  `json:"actual_ending_cash"`
	IsReconciled       bool                     `json:"is_reconciled"`
	Discrepancy        float64                  `json:"discrepancy"`
	TreasuryAccounts   []TreasuryAccountSummary `json:"treasury_accounts"`
	Comparison         *CashFlowComparison      `json:"comparison,omitempty"`
	GeneratedAt        time.Time                `json:"generated_at"`
}

// EquityAccountChangeItem memuat pergerakan saldo awal, penambahan, pengurangan, dan saldo akhir komponen ekuitas.
type EquityAccountChangeItem struct {
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	OpeningBalance float64 `json:"opening_balance"`
	Additions      float64 `json:"additions"`
	Deductions     float64 `json:"deductions"`
	EndingBalance  float64 `json:"ending_balance"`
}

// EquityChangesComparison memuat ringkasan perbandingan Perubahan Ekuitas antar periode.
type EquityChangesComparison struct {
	PeriodKey     string           `json:"period_key"`
	StartDate     string           `json:"start_date"`
	EndDate       string           `json:"end_date"`
	OpeningEquity ComparisonMetric `json:"opening_equity"`
	NetIncome     ComparisonMetric `json:"net_income"`
	EndingEquity  ComparisonMetric `json:"ending_equity"`
}

// EquityChangesResponse adalah kontrak response Laporan Perubahan Ekuitas.
type EquityChangesResponse struct {
	PeriodKey           *string                   `json:"period_key,omitempty"`
	StartDate           *string                   `json:"start_date,omitempty"`
	EndDate             *string                   `json:"end_date,omitempty"`
	Currency            string                    `json:"currency"`
	OpeningEquity       float64                   `json:"opening_equity"`
	CapitalAdditions    float64                   `json:"capital_additions"`
	NetIncome           float64                   `json:"net_income"`
	DrawingsOrDividends float64                   `json:"drawings_or_dividends"`
	EndingEquity        float64                   `json:"ending_equity"`
	BalanceSheetEquity  float64                   `json:"balance_sheet_equity"`
	IsReconciled        bool                      `json:"is_reconciled"`
	Discrepancy         float64                   `json:"discrepancy"`
	Items               []EquityAccountChangeItem `json:"items"`
	Comparison          *EquityChangesComparison  `json:"comparison,omitempty"`
	GeneratedAt         time.Time                 `json:"generated_at"`
}
