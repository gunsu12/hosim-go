package enums

// AccountType mendefinisikan 5 klasifikasi baku tipe akun akuntansi
type AccountType string

const (
	AccountTypeAsset     AccountType = "ASSET"
	AccountTypeLiability AccountType = "LIABILITY"
	AccountTypeEquity    AccountType = "EQUITY"
	AccountTypeRevenue   AccountType = "REVENUE"
	AccountTypeExpense   AccountType = "EXPENSE"
)

func (t AccountType) IsValid() bool {
	switch t {
	case AccountTypeAsset, AccountTypeLiability, AccountTypeEquity, AccountTypeRevenue, AccountTypeExpense:
		return true
	default:
		return false
	}
}

func (t AccountType) String() string {
	return string(t)
}

// AccountPosition mendefinisikan posisi saldo normal akun (Debit / Kredit)
type AccountPosition string

const (
	AccountPositionDebit  AccountPosition = "DEBIT"
	AccountPositionCredit AccountPosition = "CREDIT"
)

func (p AccountPosition) IsValid() bool {
	switch p {
	case AccountPositionDebit, AccountPositionCredit:
		return true
	default:
		return false
	}
}

func (p AccountPosition) String() string {
	return string(p)
}

// DefaultPositionForAccountType mengembalikan saldo normal default berdasarkan persamaan dasar akuntansi
func DefaultPositionForAccountType(t AccountType) AccountPosition {
	switch t {
	case AccountTypeAsset, AccountTypeExpense:
		return AccountPositionDebit
	case AccountTypeLiability, AccountTypeEquity, AccountTypeRevenue:
		return AccountPositionCredit
	default:
		return AccountPositionDebit
	}
}

// AccountReportCategory mendefinisikan klasifikasi eksplisit akun untuk laporan keuangan (Neraca, Laba Rugi, Perubahan Ekuitas).
type AccountReportCategory string

const (
	ReportCategoryCurrentAsset        AccountReportCategory = "CURRENT_ASSET"
	ReportCategoryFixedAsset          AccountReportCategory = "FIXED_ASSET"
	ReportCategoryOtherAsset          AccountReportCategory = "OTHER_ASSET"
	ReportCategoryShortTermLiability  AccountReportCategory = "SHORT_TERM_LIABILITY"
	ReportCategoryLongTermLiability   AccountReportCategory = "LONG_TERM_LIABILITY"
	ReportCategoryPaidInCapital       AccountReportCategory = "PAID_IN_CAPITAL"
	ReportCategoryRetainedEarnings    AccountReportCategory = "RETAINED_EARNINGS"
	ReportCategoryDrawingsDividends   AccountReportCategory = "DRAWINGS_DIVIDENDS"
	ReportCategoryOtherEquity         AccountReportCategory = "OTHER_EQUITY"
	ReportCategoryOperatingRevenue    AccountReportCategory = "OPERATING_REVENUE"
	ReportCategoryNonOperatingRevenue AccountReportCategory = "NON_OPERATING_REVENUE"
	ReportCategoryCOGS                AccountReportCategory = "COGS"
	ReportCategoryOperatingExpense    AccountReportCategory = "OPERATING_EXPENSE"
	ReportCategoryNonOperatingExpense AccountReportCategory = "NON_OPERATING_EXPENSE"
)

func (c AccountReportCategory) IsValid() bool {
	switch c {
	case ReportCategoryCurrentAsset,
		ReportCategoryFixedAsset,
		ReportCategoryOtherAsset,
		ReportCategoryShortTermLiability,
		ReportCategoryLongTermLiability,
		ReportCategoryPaidInCapital,
		ReportCategoryRetainedEarnings,
		ReportCategoryDrawingsDividends,
		ReportCategoryOtherEquity,
		ReportCategoryOperatingRevenue,
		ReportCategoryNonOperatingRevenue,
		ReportCategoryCOGS,
		ReportCategoryOperatingExpense,
		ReportCategoryNonOperatingExpense:
		return true
	default:
		return false
	}
}

func (c AccountReportCategory) IsCompatibleWithAccountType(t AccountType) bool {
	switch t {
	case AccountTypeAsset:
		return c == ReportCategoryCurrentAsset || c == ReportCategoryFixedAsset || c == ReportCategoryOtherAsset
	case AccountTypeLiability:
		return c == ReportCategoryShortTermLiability || c == ReportCategoryLongTermLiability
	case AccountTypeEquity:
		return c == ReportCategoryPaidInCapital || c == ReportCategoryRetainedEarnings || c == ReportCategoryDrawingsDividends || c == ReportCategoryOtherEquity
	case AccountTypeRevenue:
		return c == ReportCategoryOperatingRevenue || c == ReportCategoryNonOperatingRevenue
	case AccountTypeExpense:
		return c == ReportCategoryCOGS || c == ReportCategoryOperatingExpense || c == ReportCategoryNonOperatingExpense
	default:
		return false
	}
}

// DefaultReportCategory menentukan kategori laporan standar berdasarkan tipe akun, kode, dan posisi saldo normal.
func DefaultReportCategory(accType AccountType, code string, pos AccountPosition) AccountReportCategory {
	switch accType {
	case AccountTypeAsset:
		if len(code) >= 2 && code[:2] == "11" {
			return ReportCategoryCurrentAsset
		}
		return ReportCategoryFixedAsset
	case AccountTypeLiability:
		if len(code) >= 2 && code[0] == '2' && code[1] >= '2' && code[1] <= '9' {
			return ReportCategoryLongTermLiability
		}
		return ReportCategoryShortTermLiability
	case AccountTypeEquity:
		if len(code) >= 2 && code[:2] == "32" {
			return ReportCategoryRetainedEarnings
		}
		if pos == AccountPositionDebit {
			return ReportCategoryDrawingsDividends
		}
		return ReportCategoryPaidInCapital
	case AccountTypeRevenue:
		if len(code) >= 1 && code[0] == '6' {
			return ReportCategoryNonOperatingRevenue
		}
		return ReportCategoryOperatingRevenue
	case AccountTypeExpense:
		if len(code) >= 2 && code[:2] == "51" {
			return ReportCategoryCOGS
		}
		if len(code) >= 1 && code[0] == '7' {
			return ReportCategoryNonOperatingExpense
		}
		return ReportCategoryOperatingExpense
	default:
		return ReportCategoryOperatingExpense
	}
}

// CashFlowActivity mendefinisikan klasifikasi aktivitas arus kas sesuai PSAK 2 / IAS 7.
type CashFlowActivity string

const (
	CashFlowActivityOperating CashFlowActivity = "OPERATING"
	CashFlowActivityInvesting CashFlowActivity = "INVESTING"
	CashFlowActivityFinancing CashFlowActivity = "FINANCING"
)

func (a CashFlowActivity) IsValid() bool {
	switch a {
	case CashFlowActivityOperating, CashFlowActivityInvesting, CashFlowActivityFinancing:
		return true
	default:
		return false
	}
}

// DefaultCashFlowActivity menentukan aktivitas arus kas standar dari tipe dan kategori laporan akun.
func DefaultCashFlowActivity(accType AccountType, cat AccountReportCategory) CashFlowActivity {
	switch cat {
	case ReportCategoryFixedAsset, ReportCategoryOtherAsset:
		return CashFlowActivityInvesting
	case ReportCategoryLongTermLiability, ReportCategoryPaidInCapital, ReportCategoryRetainedEarnings, ReportCategoryDrawingsDividends, ReportCategoryOtherEquity:
		return CashFlowActivityFinancing
	}
	if accType == AccountTypeEquity {
		return CashFlowActivityFinancing
	}
	return CashFlowActivityOperating
}
