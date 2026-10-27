package ledger

import (
	"context"
	"testing"
	"time"

	"hosim-go/internal/accounting/account"
	"hosim-go/pkg/enums"
)

type mockLedgerRepo struct {
	accounts          []account.ChartOfAccount
	accountMap        map[string]*account.ChartOfAccount
	openingDebit      float64
	openingCredit     float64
	lines             []RawLedgerLine
	periodAggregates  []AccountAggregate
	openingAggregates []AccountAggregate
}

func (m *mockLedgerRepo) FindAccountByIDOrCode(ctx context.Context, idOrCode string) (*account.ChartOfAccount, error) {
	acc, found := m.accountMap[idOrCode]
	if !found {
		return nil, ErrAccountNotFound
	}
	return acc, nil
}

func (m *mockLedgerRepo) GetOpeningBalance(ctx context.Context, accountID string, beforeDate time.Time) (float64, float64, error) {
	return m.openingDebit, m.openingCredit, nil
}

func (m *mockLedgerRepo) GetLedgerLines(ctx context.Context, accountID string, params LedgerFilterParams) ([]RawLedgerLine, error) {
	return m.lines, nil
}

func (m *mockLedgerRepo) GetAllAccounts(ctx context.Context) ([]account.ChartOfAccount, error) {
	return m.accounts, nil
}

func (m *mockLedgerRepo) GetAggregates(ctx context.Context, params LedgerFilterParams) ([]AccountAggregate, error) {
	return m.periodAggregates, nil
}

func (m *mockLedgerRepo) GetOpeningAggregates(ctx context.Context, beforeDate time.Time) ([]AccountAggregate, error) {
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
		openingDebit:  1000000,
		openingCredit: 200000,
		lines: []RawLedgerLine{
			{
				LineID:        "line-1",
				EntryNumber:   "JV/202610/0001",
				EntryDate:     time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC),
				EntryPosition: "DEBIT",
				Amount:        500000,
				Description:   "Penerimaan Kas",
			},
			{
				LineID:        "line-2",
				EntryNumber:   "JV/202610/0002",
				EntryDate:     time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC),
				EntryPosition: "CREDIT",
				Amount:        300000,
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

	// Total Debit in period: 500,000
	if res.TotalDebit != 500000 {
		t.Errorf("expected TotalDebit 500000, got %f", res.TotalDebit)
	}

	// Total Credit in period: 300,000
	if res.TotalCredit != 300000 {
		t.Errorf("expected TotalCredit 300000, got %f", res.TotalCredit)
	}

	// Ending Balance: 800,000 + 500,000 - 300,000 = 1,000,000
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

func TestGetTrialBalance_CumulativeWithPeriod(t *testing.T) {
	ctx := context.Background()

	accCash := account.ChartOfAccount{
		ID:         "acc-cash",
		Code:       "1111",
		Name:       "Kas BCA",
		Type:       enums.AccountTypeAsset,
		Position:   enums.AccountPositionDebit,
		IsPostable: true,
	}
	accEquity := account.ChartOfAccount{
		ID:         "acc-equity",
		Code:       "3110",
		Name:       "Modal Awal",
		Type:       enums.AccountTypeEquity,
		Position:   enums.AccountPositionCredit,
		IsPostable: true,
	}
	accExpense := account.ChartOfAccount{
		ID:         "acc-exp",
		Code:       "5101",
		Name:       "Beban Listrik",
		Type:       enums.AccountTypeExpense,
		Position:   enums.AccountPositionDebit,
		IsPostable: true,
	}

	startDate := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

	// Saldo Awal sebelum 1 Okt:
	// Kas: Debit 10,000,000
	// Modal: Credit 10,000,000
	openingAggs := []AccountAggregate{
		{AccountID: "acc-cash", TotalDebit: 10000000, TotalCredit: 0},
		{AccountID: "acc-equity", TotalDebit: 0, TotalCredit: 10000000},
	}

	// Mutasi Periode 1 Okt s/d 31 Okt:
	// Beban Listrik: Debit 500,000
	// Kas: Credit 500,000
	periodAggs := []AccountAggregate{
		{AccountID: "acc-exp", TotalDebit: 500000, TotalCredit: 0},
		{AccountID: "acc-cash", TotalDebit: 0, TotalCredit: 500000},
	}

	repo := &mockLedgerRepo{
		accounts:          []account.ChartOfAccount{accCash, accEquity, accExpense},
		openingAggregates: openingAggs,
		periodAggregates:  periodAggs,
	}

	svc := NewService(repo)

	tb, err := svc.GetTrialBalance(ctx, LedgerFilterParams{StartDate: &startDate})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 1. Kas BCA: Saldo Akhir = 10,000,000 - 500,000 = 9,500,000 (Debit)
	var cashItem, equityItem, expItem *TrialBalanceItem
	for i := range tb.Items {
		if tb.Items[i].AccountID == "acc-cash" {
			cashItem = &tb.Items[i]
		}
		if tb.Items[i].AccountID == "acc-equity" {
			equityItem = &tb.Items[i]
		}
		if tb.Items[i].AccountID == "acc-exp" {
			expItem = &tb.Items[i]
		}
	}

	if cashItem == nil || equityItem == nil || expItem == nil {
		t.Fatalf("missing expected accounts in trial balance")
	}

	if cashItem.TotalCredit != 500000 {
		t.Errorf("expected period mutasi credit 500000 for cash, got %f", cashItem.TotalCredit)
	}
	if cashItem.DebitBalance != 9500000 {
		t.Errorf("expected ending DebitBalance 9500000 for cash, got %f", cashItem.DebitBalance)
	}

	// 2. Modal Awal: Saldo Akhir = 10,000,000 (Credit)
	if equityItem.CreditBalance != 10000000 {
		t.Errorf("expected ending CreditBalance 10000000 for equity, got %f", equityItem.CreditBalance)
	}

	// 3. Beban Listrik: Saldo Akhir = 500,000 (Debit)
	if expItem.DebitBalance != 500000 {
		t.Errorf("expected ending DebitBalance 500000 for expense, got %f", expItem.DebitBalance)
	}

	// 4. Keseimbangan Neraca Saldo:
	// Total Debit: 9,500,000 (Kas) + 500,000 (Beban) = 10,000,000
	// Total Credit: 10,000,000 (Modal)
	if tb.TotalDebitBalance != 10000000 {
		t.Errorf("expected TotalDebitBalance 10000000, got %f", tb.TotalDebitBalance)
	}
	if tb.TotalCreditBalance != 10000000 {
		t.Errorf("expected TotalCreditBalance 10000000, got %f", tb.TotalCreditBalance)
	}
	if !tb.IsBalanced {
		t.Errorf("expected trial balance to be balanced, discrepancy is %f", tb.Discrepancy)
	}
}
