package ledger

import (
	"context"
	"testing"
	"time"

	"hosim-go/internal/accounting/account"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

type mockLedgerRepo struct {
	accounts          []account.ChartOfAccount
	accountMap        map[string]*account.ChartOfAccount
	openingDebit      decimal.Decimal
	openingCredit     decimal.Decimal
	lines             []RawLedgerLine
	periodAggregates  []AccountAggregate
	openingAggregates []AccountAggregate
	summaryDebit      decimal.Decimal
	summaryCredit     decimal.Decimal
	summaryCount      int64
	skippedDebit      decimal.Decimal
	skippedCredit     decimal.Decimal

	lastOpeningBefore *time.Time
	lastOpenAggBefore *time.Time
}

func (m *mockLedgerRepo) FindAccountByIDOrCode(ctx context.Context, idOrCode string) (*account.ChartOfAccount, error) {
	acc, found := m.accountMap[idOrCode]
	if !found {
		return nil, ErrAccountNotFound
	}
	return acc, nil
}

func (m *mockLedgerRepo) GetOpeningBalance(ctx context.Context, accountID string, beforeDate time.Time, departmentID *string) (decimal.Decimal, decimal.Decimal, error) {
	m.lastOpeningBefore = &beforeDate
	return m.openingDebit, m.openingCredit, nil
}

func (m *mockLedgerRepo) GetLedgerLines(ctx context.Context, accountID string, params LedgerFilterParams) ([]RawLedgerLine, error) {
	return m.lines, nil
}

func (m *mockLedgerRepo) GetPeriodSummary(ctx context.Context, accountID string, params LedgerFilterParams) (decimal.Decimal, decimal.Decimal, int64, error) {
	return m.summaryDebit, m.summaryCredit, m.summaryCount, nil
}

func (m *mockLedgerRepo) GetSkippedOffsetDelta(ctx context.Context, accountID string, params LedgerFilterParams) (decimal.Decimal, decimal.Decimal, error) {
	return m.skippedDebit, m.skippedCredit, nil
}

func (m *mockLedgerRepo) GetAllAccounts(ctx context.Context) ([]account.ChartOfAccount, error) {
	return m.accounts, nil
}

func (m *mockLedgerRepo) GetAggregates(ctx context.Context, params LedgerFilterParams) ([]AccountAggregate, error) {
	return m.periodAggregates, nil
}

func (m *mockLedgerRepo) GetOpeningAggregates(ctx context.Context, beforeDate time.Time, departmentID *string) ([]AccountAggregate, error) {
	m.lastOpenAggBefore = &beforeDate
	return m.openingAggregates, nil
}

func TestGetAccountLedger(t *testing.T) {
	ctx := context.Background()
	acc := &account.ChartOfAccount{
		ID:         "acc-cash",
		Code:       "1111",
		Name:       "Kas Utama",
		Type:       enums.AccountTypeAsset,
		Position:   enums.AccountPositionDebit,
		IsPostable: true,
	}

	startDate := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	repo := &mockLedgerRepo{
		accountMap: map[string]*account.ChartOfAccount{
			"acc-cash": acc,
			"1111":     acc,
		},
		openingDebit:  decimal.NewFromInt(1000000),
		openingCredit: decimal.NewFromInt(200000),
		lines: []RawLedgerLine{
			{
				LineID:        "line-1",
				EntryNumber:   "JV/202610/0001",
				EntryDate:     time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC),
				EntryPosition: "DEBIT",
				Amount:        decimal.NewFromInt(500000),
				Description:   "Penerimaan Kas",
			},
			{
				LineID:        "line-2",
				EntryNumber:   "JV/202610/0002",
				EntryDate:     time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC),
				EntryPosition: "CREDIT",
				Amount:        decimal.NewFromInt(300000),
				Description:   "Pembayaran Beban",
			},
		},
	}

	svc := NewService(repo)

	res, err := svc.GetAccountLedger(ctx, "1111", LedgerFilterParams{StartDate: &startDate})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Opening balance: 1,000,000 - 200,000 = 800,000
	if res.OpeningBalance != 800000 {
		t.Errorf("expected OpeningBalance 800000, got %f", res.OpeningBalance)
	}
	if res.TotalDebit != 500000 {
		t.Errorf("expected TotalDebit 500000, got %f", res.TotalDebit)
	}
	if res.TotalCredit != 300000 {
		t.Errorf("expected TotalCredit 300000, got %f", res.TotalCredit)
	}
	if res.EndingBalance != 1000000 {
		t.Errorf("expected EndingBalance 1000000, got %f", res.EndingBalance)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(res.Entries))
	}
	if res.Entries[0].Balance != 1300000 {
		t.Errorf("expected entry 1 balance 1300000, got %f", res.Entries[0].Balance)
	}
	if res.Entries[1].Balance != 1000000 {
		t.Errorf("expected entry 2 balance 1000000, got %f", res.Entries[1].Balance)
	}
}

func TestGetAccountLedger_FiscalPeriodAndPagination(t *testing.T) {
	ctx := context.Background()
	acc := &account.ChartOfAccount{
		ID:         "acc-cash",
		Code:       "1111",
		Name:       "Kas Utama",
		Type:       enums.AccountTypeAsset,
		Position:   enums.AccountPositionDebit,
		IsPostable: true,
	}

	fp := "2026-10"
	repo := &mockLedgerRepo{
		accountMap: map[string]*account.ChartOfAccount{
			"1111": acc,
		},
		openingDebit:  decimal.NewFromInt(1000000),
		openingCredit: decimal.Zero,
		// Skipped page 1 had +250,000 debit -> running balance before page 2 = 1,250,000
		skippedDebit:  decimal.NewFromInt(250000),
		skippedCredit: decimal.Zero,
		lines: []RawLedgerLine{
			{
				LineID:        "line-2",
				EntryNumber:   "JV/202610/0002",
				EntryDate:     time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC),
				EntryPosition: "DEBIT",
				Amount:        decimal.NewFromInt(150000),
				Description:   "Halaman 2",
			},
		},
		summaryDebit:  decimal.NewFromInt(400000),
		summaryCredit: decimal.Zero,
		summaryCount:  2,
	}

	svc := NewService(repo)
	res, err := svc.GetAccountLedger(ctx, "1111", LedgerFilterParams{
		FiscalPeriod: &fp,
		Limit:        1,
		Offset:       1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.lastOpeningBefore == nil || repo.lastOpeningBefore.Format("2006-01-02") != "2026-10-01" {
		t.Errorf("expected fiscal_period 2026-10 to resolve opening before 2026-10-01, got %v", repo.lastOpeningBefore)
	}
	if res.OpeningBalance != 1000000 {
		t.Errorf("expected OpeningBalance 1000000, got %f", res.OpeningBalance)
	}
	// Page 2 running balance: 1,000,000 + 250,000 (skipped) + 150,000 = 1,400,000
	if len(res.Entries) != 1 || res.Entries[0].Balance != 1400000 {
		t.Errorf("expected page 2 running balance 1400000, got %+v", res.Entries)
	}
	if res.TotalDebit != 400000 || res.EndingBalance != 1400000 || res.TotalEntriesCount != 2 {
		t.Errorf("expected full period summary (400k, ending 1.4M, count 2), got debit=%f ending=%f total=%d", res.TotalDebit, res.EndingBalance, res.TotalEntriesCount)
	}
}

func TestGetTrialBalance_CumulativeWithPeriodAndHeaderRollup(t *testing.T) {
	ctx := context.Background()

	headAssetID := "acc-1000"
	accHeadAsset := account.ChartOfAccount{
		ID:           headAssetID,
		Code:         "1000",
		Name:         "ASET",
		Type:         enums.AccountTypeAsset,
		Position:     enums.AccountPositionDebit,
		AccountLevel: 1,
		IsPostable:   false,
		IsActive:     true,
	}
	accCash := account.ChartOfAccount{
		ID:           "acc-cash",
		ParentID:     &headAssetID,
		Code:         "1111",
		Name:         "Kas BCA",
		Type:         enums.AccountTypeAsset,
		Position:     enums.AccountPositionDebit,
		AccountLevel: 2,
		IsPostable:   true,
		IsActive:     true,
	}
	// Akun non-aktif yang masih memiliki saldo historis tidak boleh dibuang dari Neraca Saldo
	accInactiveBank := account.ChartOfAccount{
		ID:           "acc-old-bank",
		ParentID:     &headAssetID,
		Code:         "1119",
		Name:         "Bank Lama (Nonaktif)",
		Type:         enums.AccountTypeAsset,
		Position:     enums.AccountPositionDebit,
		AccountLevel: 2,
		IsPostable:   true,
		IsActive:     false,
	}
	accEquity := account.ChartOfAccount{
		ID:           "acc-equity",
		Code:         "3110",
		Name:         "Modal Awal",
		Type:         enums.AccountTypeEquity,
		Position:     enums.AccountPositionCredit,
		AccountLevel: 1,
		IsPostable:   true,
		IsActive:     true,
	}
	accExpense := account.ChartOfAccount{
		ID:           "acc-exp",
		Code:         "5101",
		Name:         "Beban Listrik",
		Type:         enums.AccountTypeExpense,
		Position:     enums.AccountPositionDebit,
		AccountLevel: 1,
		IsPostable:   true,
		IsActive:     true,
	}

	fp := "2026-10"
	openingAggs := []AccountAggregate{
		{AccountID: "acc-cash", TotalDebit: decimal.NewFromInt(8000000), TotalCredit: decimal.Zero},
		{AccountID: "acc-old-bank", TotalDebit: decimal.NewFromInt(2000000), TotalCredit: decimal.Zero},
		{AccountID: "acc-equity", TotalDebit: decimal.Zero, TotalCredit: decimal.NewFromInt(10000000)},
	}
	periodAggs := []AccountAggregate{
		{AccountID: "acc-exp", TotalDebit: decimal.NewFromInt(500000), TotalCredit: decimal.Zero},
		{AccountID: "acc-cash", TotalDebit: decimal.Zero, TotalCredit: decimal.NewFromInt(500000)},
	}

	repo := &mockLedgerRepo{
		accounts:          []account.ChartOfAccount{accHeadAsset, accCash, accInactiveBank, accEquity, accExpense},
		openingAggregates: openingAggs,
		periodAggregates:  periodAggs,
	}

	svc := NewService(repo)

	tb, err := svc.GetTrialBalance(ctx, LedgerFilterParams{FiscalPeriod: &fp})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.lastOpenAggBefore == nil || repo.lastOpenAggBefore.Format("2006-01-02") != "2026-10-01" {
		t.Errorf("expected opening aggregates before 2026-10-01, got %v", repo.lastOpenAggBefore)
	}

	byID := make(map[string]TrialBalanceItem)
	for _, it := range tb.Items {
		byID[it.AccountID] = it
	}

	// Header 1000 rolled up: OpeningDebit = 8M + 2M = 10M, TotalCredit = 500k, DebitBalance = 9.5M
	head := byID[headAssetID]
	if head.OpeningDebit != 10000000 || head.TotalCredit != 500000 || head.DebitBalance != 9500000 {
		t.Errorf("unexpected header rollup for 1000: %+v", head)
	}
	if byID["acc-old-bank"].DebitBalance != 2000000 {
		t.Errorf("expected inactive historical account included with 2000000, got %+v", byID["acc-old-bank"])
	}
	if byID["acc-cash"].OpeningDebit != 8000000 || byID["acc-cash"].DebitBalance != 7500000 {
		t.Errorf("unexpected cash item: %+v", byID["acc-cash"])
	}
	if byID["acc-equity"].OpeningCredit != 10000000 || byID["acc-equity"].CreditBalance != 10000000 {
		t.Errorf("unexpected equity item: %+v", byID["acc-equity"])
	}
	if byID["acc-exp"].DebitBalance != 500000 {
		t.Errorf("unexpected expense item: %+v", byID["acc-exp"])
	}

	// Total global tanpa double-counting header: 7.5M + 2M + 500k = 10M Debit vs 10M Credit
	if tb.TotalDebitBalance != 10000000 || tb.TotalCreditBalance != 10000000 || !tb.IsBalanced {
		t.Errorf("expected balanced 10M vs 10M without double counting, got D=%f C=%f balanced=%v", tb.TotalDebitBalance, tb.TotalCreditBalance, tb.IsBalanced)
	}
}
