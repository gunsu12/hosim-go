package ledger

import (
	"time"

	"hosim-go/pkg/enums"
)

// LedgerEntryResponse adalah satu baris mutasi transaksi pada Buku Besar.
type LedgerEntryResponse struct {
	LineID          string    `json:"line_id"`
	JournalEntryID  string    `json:"journal_entry_id"`
	EntryNumber     string    `json:"entry_number"`
	EntryDate       string    `json:"entry_date"`
	FiscalPeriod    string    `json:"fiscal_period"`
	Description     string    `json:"description"`
	ReferenceNumber *string   `json:"reference_number,omitempty"`
	EntryPosition   string    `json:"entry_position"`
	Debit           float64   `json:"debit"`
	Credit          float64   `json:"credit"`
	Balance         float64   `json:"balance"`
	Memo            *string   `json:"memo,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

// LedgerAccountResponse adalah hasil query Buku Besar lengkap untuk satu akun.
type LedgerAccountResponse struct {
	AccountID         string                `json:"account_id"`
	AccountCode       string                `json:"account_code"`
	AccountName       string                `json:"account_name"`
	AccountType       enums.AccountType     `json:"account_type"`
	Position          enums.AccountPosition `json:"position"`
	Currency          string                `json:"currency"`
	IsTreasury        bool                  `json:"is_treasury"`
	BankName          *string               `json:"bank_name,omitempty"`
	StartDate         *string               `json:"start_date,omitempty"`
	EndDate           *string               `json:"end_date,omitempty"`
	OpeningBalance    float64               `json:"opening_balance"`
	TotalDebit        float64               `json:"total_debit"`
	TotalCredit       float64               `json:"total_credit"`
	EndingBalance     float64               `json:"ending_balance"`
	EntriesCount      int                   `json:"entries_count"`
	TotalEntriesCount int64                 `json:"total_entries_count,omitempty"`
	Entries           []LedgerEntryResponse `json:"entries"`
}

// TrialBalanceItem adalah baris akun pada Neraca Saldo.
type TrialBalanceItem struct {
	AccountID     string                `json:"account_id"`
	AccountCode   string                `json:"account_code"`
	AccountName   string                `json:"account_name"`
	ParentCode    *string               `json:"parent_code,omitempty"`
	AccountType   enums.AccountType     `json:"account_type"`
	Position      enums.AccountPosition `json:"position"`
	AccountLevel  int                   `json:"account_level"`
	IsPostable    bool                  `json:"is_postable"`
	OpeningDebit  float64               `json:"opening_debit"`
	OpeningCredit float64               `json:"opening_credit"`
	TotalDebit    float64               `json:"total_debit"`
	TotalCredit   float64               `json:"total_credit"`
	DebitBalance  float64               `json:"debit_balance"`
	CreditBalance float64               `json:"credit_balance"`
	NetBalance    float64               `json:"net_balance"`
}

// TrialBalanceResponse adalah lembar Neraca Saldo lengkap seluruh akun.
type TrialBalanceResponse struct {
	PeriodKey          *string            `json:"period_key,omitempty"`
	StartDate          *string            `json:"start_date,omitempty"`
	EndDate            *string            `json:"end_date,omitempty"`
	TotalDebitBalance  float64            `json:"total_debit_balance"`
	TotalCreditBalance float64            `json:"total_credit_balance"`
	IsBalanced         bool               `json:"is_balanced"`
	Discrepancy        float64            `json:"discrepancy"`
	GeneratedAt        time.Time          `json:"generated_at"`
	Items              []TrialBalanceItem `json:"items"`
}

// LedgerFilterParams membawa parameter filter pencarian buku besar / neraca saldo.
type LedgerFilterParams struct {
	StartDate    *time.Time
	EndDate      *time.Time
	FiscalPeriod *string
	DepartmentID *string
	Limit        int
	Offset       int
}
