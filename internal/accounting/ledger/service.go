package ledger

import (
	"context"
	"math"
	"time"

	"hosim-go/pkg/enums"
)

type Service interface {
	GetAccountLedger(ctx context.Context, idOrCode string, params LedgerFilterParams) (*LedgerAccountResponse, error)
	GetTrialBalance(ctx context.Context, params LedgerFilterParams) (*TrialBalanceResponse, error)
}

type service struct {
	repo Repository
}

func NewService(repo Repository) Service {
	return &service{repo: repo}
}

func roundMoney(val float64) float64 {
	return math.Round(val*100) / 100
}

func (s *service) GetAccountLedger(ctx context.Context, idOrCode string, params LedgerFilterParams) (*LedgerAccountResponse, error) {
	acc, err := s.repo.FindAccountByIDOrCode(ctx, idOrCode)
	if err != nil {
		return nil, err
	}

	var openingBalance float64
	if params.StartDate != nil {
		preDebit, preCredit, err := s.repo.GetOpeningBalance(ctx, acc.ID, *params.StartDate)
		if err != nil {
			return nil, err
		}
		if acc.Position == enums.AccountPositionDebit {
			openingBalance = roundMoney(preDebit - preCredit)
		} else {
			openingBalance = roundMoney(preCredit - preDebit)
		}
	}

	lines, err := s.repo.GetLedgerLines(ctx, acc.ID, params)
	if err != nil {
		return nil, err
	}

	entries := make([]LedgerEntryResponse, len(lines))
	runningBalance := openingBalance
	var totalDebit, totalCredit float64

	for i, l := range lines {
		var debit, credit float64
		if l.EntryPosition == "DEBIT" {
			debit = roundMoney(l.Amount)
			totalDebit = roundMoney(totalDebit + debit)
		} else {
			credit = roundMoney(l.Amount)
			totalCredit = roundMoney(totalCredit + credit)
		}

		if acc.Position == enums.AccountPositionDebit {
			runningBalance = roundMoney(runningBalance + (debit - credit))
		} else {
			runningBalance = roundMoney(runningBalance + (credit - debit))
		}

		entries[i] = LedgerEntryResponse{
			LineID:          l.LineID,
			JournalEntryID:  l.JournalEntryID,
			EntryNumber:     l.EntryNumber,
			EntryDate:       l.EntryDate.Format("2006-01-02"),
			FiscalPeriod:    l.FiscalPeriod,
			Description:     l.Description,
			ReferenceNumber: l.ReferenceNumber,
			EntryPosition:   l.EntryPosition,
			Debit:           debit,
			Credit:          credit,
			Balance:         runningBalance,
			Memo:            l.Memo,
			CreatedAt:       l.CreatedAt,
		}
	}

	var sDate, eDate *string
	if params.StartDate != nil {
		str := params.StartDate.Format("2006-01-02")
		sDate = &str
	}
	if params.EndDate != nil {
		str := params.EndDate.Format("2006-01-02")
		eDate = &str
	}

	return &LedgerAccountResponse{
		AccountID:      acc.ID,
		AccountCode:    acc.Code,
		AccountName:    acc.Name,
		AccountType:    acc.Type,
		Position:       acc.Position,
		Currency:       acc.Currency,
		IsTreasury:     acc.IsTreasuryAccount,
		BankName:       acc.BankName,
		StartDate:      sDate,
		EndDate:        eDate,
		OpeningBalance: openingBalance,
		TotalDebit:     totalDebit,
		TotalCredit:    totalCredit,
		EndingBalance:  runningBalance,
		EntriesCount:   len(entries),
		Entries:        entries,
	}, nil
}

func (s *service) GetTrialBalance(ctx context.Context, params LedgerFilterParams) (*TrialBalanceResponse, error) {
	accounts, err := s.repo.GetAllAccounts(ctx)
	if err != nil {
		return nil, err
	}

	periodAggregates, err := s.repo.GetAggregates(ctx, params)
	if err != nil {
		return nil, err
	}

	periodMap := make(map[string]AccountAggregate, len(periodAggregates))
	for _, agg := range periodAggregates {
		periodMap[agg.AccountID] = agg
	}

	openingMap := make(map[string]AccountAggregate)
	if params.StartDate != nil {
		openingAggregates, err := s.repo.GetOpeningAggregates(ctx, *params.StartDate)
		if err != nil {
			return nil, err
		}
		for _, agg := range openingAggregates {
			openingMap[agg.AccountID] = agg
		}
	}

	items := make([]TrialBalanceItem, len(accounts))
	var totalDebitBalance, totalCreditBalance float64

	for i, acc := range accounts {
		periodAgg := periodMap[acc.ID]
		openingAgg := openingMap[acc.ID]

		cumDebit := openingAgg.TotalDebit + periodAgg.TotalDebit
		cumCredit := openingAgg.TotalCredit + periodAgg.TotalCredit

		var debitBalance, creditBalance, netBalance float64

		if acc.Position == enums.AccountPositionDebit {
			net := roundMoney(cumDebit - cumCredit)
			netBalance = net
			if net >= 0 {
				debitBalance = net
				creditBalance = 0
			} else {
				debitBalance = 0
				creditBalance = roundMoney(-net)
			}
		} else {
			net := roundMoney(cumCredit - cumDebit)
			netBalance = net
			if net >= 0 {
				creditBalance = net
				debitBalance = 0
			} else {
				creditBalance = 0
				debitBalance = roundMoney(-net)
			}
		}

		if acc.IsPostable {
			totalDebitBalance = roundMoney(totalDebitBalance + debitBalance)
			totalCreditBalance = roundMoney(totalCreditBalance + creditBalance)
		}

		items[i] = TrialBalanceItem{
			AccountID:     acc.ID,
			AccountCode:   acc.Code,
			AccountName:   acc.Name,
			ParentCode:    acc.ParentCode,
			AccountType:   acc.Type,
			Position:      acc.Position,
			AccountLevel:  acc.AccountLevel,
			IsPostable:    acc.IsPostable,
			TotalDebit:    roundMoney(periodAgg.TotalDebit),
			TotalCredit:   roundMoney(periodAgg.TotalCredit),
			DebitBalance:  debitBalance,
			CreditBalance: creditBalance,
			NetBalance:    netBalance,
		}
	}

	discrepancy := roundMoney(math.Abs(totalDebitBalance - totalCreditBalance))
	isBalanced := discrepancy < 0.001

	var sDate, eDate *string
	if params.StartDate != nil {
		str := params.StartDate.Format("2006-01-02")
		sDate = &str
	}
	if params.EndDate != nil {
		str := params.EndDate.Format("2006-01-02")
		eDate = &str
	}

	return &TrialBalanceResponse{
		PeriodKey:          params.FiscalPeriod,
		StartDate:          sDate,
		EndDate:            eDate,
		TotalDebitBalance:  totalDebitBalance,
		TotalCreditBalance: totalCreditBalance,
		IsBalanced:         isBalanced,
		Discrepancy:        discrepancy,
		GeneratedAt:        time.Now().UTC(),
		Items:              items,
	}, nil
}
