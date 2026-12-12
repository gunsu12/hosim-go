package ledger

import (
	"context"
	"strconv"
	"strings"
	"time"

	"hosim-go/internal/accounting/account"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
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

func roundDec(d decimal.Decimal) float64 {
	f := d.Round(2).InexactFloat64()
	if f == 0 {
		return 0
	}
	return f
}

// resolveLedgerFilter menerjemahkan fiscal_period (misal "2026-10" atau "2026-13") menjadi rentang StartDate/EndDate bila belum diisi.
func resolveLedgerFilter(params LedgerFilterParams) LedgerFilterParams {
	if params.FiscalPeriod != nil {
		trimmed := strings.TrimSpace(*params.FiscalPeriod)
		if trimmed != "" {
			params.FiscalPeriod = &trimmed
			if parsed, err := time.Parse("2006-01", trimmed); err == nil {
				ps := time.Date(parsed.Year(), parsed.Month(), 1, 0, 0, 0, 0, time.UTC)
				pe := ps.AddDate(0, 1, -1)
				if params.StartDate == nil {
					params.StartDate = &ps
				}
				if params.EndDate == nil {
					params.EndDate = &pe
				}
			} else if len(trimmed) == 7 && strings.HasSuffix(trimmed, "-13") {
				if yr, err := strconv.Atoi(trimmed[:4]); err == nil {
					dec31 := time.Date(yr, time.December, 31, 0, 0, 0, 0, time.UTC)
					if params.StartDate == nil {
						params.StartDate = &dec31
					}
					if params.EndDate == nil {
						params.EndDate = &dec31
					}
				}
			}
		}
	}
	return params
}

func (s *service) GetAccountLedger(ctx context.Context, idOrCode string, params LedgerFilterParams) (*LedgerAccountResponse, error) {
	params = resolveLedgerFilter(params)

	acc, err := s.repo.FindAccountByIDOrCode(ctx, idOrCode)
	if err != nil {
		return nil, err
	}

	openingBalance := decimal.Zero
	if params.StartDate != nil {
		preDebit, preCredit, err := s.repo.GetOpeningBalance(ctx, acc.ID, *params.StartDate, params.DepartmentID)
		if err != nil {
			return nil, err
		}
		if acc.Position == enums.AccountPositionDebit {
			openingBalance = preDebit.Sub(preCredit).Round(2)
		} else {
			openingBalance = preCredit.Sub(preDebit).Round(2)
		}
	}

	lines, err := s.repo.GetLedgerLines(ctx, acc.ID, params)
	if err != nil {
		return nil, err
	}

	// Hitung delta saldo berjalan untuk baris yang dilewati jika menggunakan paginasi (Offset > 0)
	runningBalance := openingBalance
	if params.Offset > 0 {
		skipDebit, skipCredit, err := s.repo.GetSkippedOffsetDelta(ctx, acc.ID, params)
		if err != nil {
			return nil, err
		}
		if acc.Position == enums.AccountPositionDebit {
			runningBalance = runningBalance.Add(skipDebit.Sub(skipCredit)).Round(2)
		} else {
			runningBalance = runningBalance.Add(skipCredit.Sub(skipDebit)).Round(2)
		}
	}

	entries := make([]LedgerEntryResponse, len(lines))
	pageDebit := decimal.Zero
	pageCredit := decimal.Zero

	for i, l := range lines {
		var debit, credit decimal.Decimal
		amt := l.Amount.Round(2)
		if l.EntryPosition == "DEBIT" {
			debit = amt
			pageDebit = pageDebit.Add(debit)
		} else {
			credit = amt
			pageCredit = pageCredit.Add(credit)
		}

		if acc.Position == enums.AccountPositionDebit {
			runningBalance = runningBalance.Add(debit.Sub(credit)).Round(2)
		} else {
			runningBalance = runningBalance.Add(credit.Sub(debit)).Round(2)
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
			Debit:           roundDec(debit),
			Credit:          roundDec(credit),
			Balance:         roundDec(runningBalance),
			Memo:            l.Memo,
			CreatedAt:       l.CreatedAt,
		}
	}

	// Gunakan ringkasan periode penuh bila tersedia, fallback ke akumulasi halaman jika mock repo mengembalikan 0
	totalDebit := pageDebit
	totalCredit := pageCredit
	totalCount := int64(len(entries))

	sumDebit, sumCredit, sumCount, err := s.repo.GetPeriodSummary(ctx, acc.ID, params)
	if err != nil {
		return nil, err
	}
	if sumCount > 0 || !sumDebit.IsZero() || !sumCredit.IsZero() {
		totalDebit = sumDebit.Round(2)
		totalCredit = sumCredit.Round(2)
		totalCount = sumCount
	}

	endingBalance := openingBalance
	if acc.Position == enums.AccountPositionDebit {
		endingBalance = endingBalance.Add(totalDebit.Sub(totalCredit)).Round(2)
	} else {
		endingBalance = endingBalance.Add(totalCredit.Sub(totalDebit)).Round(2)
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
		AccountID:         acc.ID,
		AccountCode:       acc.Code,
		AccountName:       acc.Name,
		AccountType:       acc.Type,
		Position:          acc.Position,
		Currency:          acc.Currency,
		IsTreasury:        acc.IsTreasuryAccount,
		BankName:          acc.BankName,
		StartDate:         sDate,
		EndDate:           eDate,
		OpeningBalance:    roundDec(openingBalance),
		TotalDebit:        roundDec(totalDebit),
		TotalCredit:       roundDec(totalCredit),
		EndingBalance:     roundDec(endingBalance),
		EntriesCount:      len(entries),
		TotalEntriesCount: totalCount,
		Entries:           entries,
	}, nil
}

type tbNode struct {
	acc           account.ChartOfAccount
	children      []*tbNode
	openDebit     decimal.Decimal
	openCredit    decimal.Decimal
	periodDebit   decimal.Decimal
	periodCredit  decimal.Decimal
	cumDebit      decimal.Decimal
	cumCredit     decimal.Decimal
	rolledOpenD   decimal.Decimal
	rolledOpenC   decimal.Decimal
	rolledPerD    decimal.Decimal
	rolledPerC    decimal.Decimal
	rolledCumD    decimal.Decimal
	rolledCumC    decimal.Decimal
}

func (s *service) GetTrialBalance(ctx context.Context, params LedgerFilterParams) (*TrialBalanceResponse, error) {
	params = resolveLedgerFilter(params)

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
		openingAggregates, err := s.repo.GetOpeningAggregates(ctx, *params.StartDate, params.DepartmentID)
		if err != nil {
			return nil, err
		}
		for _, agg := range openingAggregates {
			openingMap[agg.AccountID] = agg
		}
	}

	nodes := make([]*tbNode, len(accounts))
	nodeByID := make(map[string]*tbNode, len(accounts))
	nodeByCode := make(map[string]*tbNode, len(accounts))

	var totalDebitBalance, totalCreditBalance decimal.Decimal

	for i, acc := range accounts {
		periodAgg := periodMap[acc.ID]
		openingAgg := openingMap[acc.ID]

		// Hitung saldo awal neto per akun (Debit vs Kredit)
		openNet := openingAgg.TotalDebit.Sub(openingAgg.TotalCredit).Round(2)
		var openD, openC decimal.Decimal
		if openNet.IsPositive() {
			openD = openNet
		} else if openNet.IsNegative() {
			openC = openNet.Abs()
		}

		cumD := openingAgg.TotalDebit.Add(periodAgg.TotalDebit).Round(2)
		cumC := openingAgg.TotalCredit.Add(periodAgg.TotalCredit).Round(2)

		// Kontribusi akun ke total global Neraca Saldo: hitung semua akun yang memiliki saldo sendiri (tanpa double counting)
		cumNet := cumD.Sub(cumC).Round(2)
		if cumNet.IsPositive() {
			totalDebitBalance = totalDebitBalance.Add(cumNet)
		} else if cumNet.IsNegative() {
			totalCreditBalance = totalCreditBalance.Add(cumNet.Abs())
		}

		n := &tbNode{
			acc:          acc,
			openDebit:    openD,
			openCredit:   openC,
			periodDebit:  periodAgg.TotalDebit.Round(2),
			periodCredit: periodAgg.TotalCredit.Round(2),
			cumDebit:     cumD,
			cumCredit:    cumC,
		}
		nodes[i] = n
		nodeByID[acc.ID] = n
		nodeByCode[acc.Code] = n
	}

	// Bangun pohon untuk rollup nilai header
	var roots []*tbNode
	for _, n := range nodes {
		var parent *tbNode
		if n.acc.ParentID != nil && *n.acc.ParentID != "" {
			parent = nodeByID[*n.acc.ParentID]
		}
		if parent == nil && n.acc.ParentCode != nil && *n.acc.ParentCode != "" {
			parent = nodeByCode[*n.acc.ParentCode]
		}
		if parent != nil && parent.acc.ID != n.acc.ID {
			parent.children = append(parent.children, n)
		} else {
			roots = append(roots, n)
		}
	}

	var rollup func(n *tbNode)
	rollup = func(n *tbNode) {
		od := n.openDebit
		oc := n.openCredit
		pd := n.periodDebit
		pc := n.periodCredit
		cd := n.cumDebit
		cc := n.cumCredit
		for _, ch := range n.children {
			rollup(ch)
			od = od.Add(ch.rolledOpenD)
			oc = oc.Add(ch.rolledOpenC)
			pd = pd.Add(ch.rolledPerD)
			pc = pc.Add(ch.rolledPerC)
			cd = cd.Add(ch.rolledCumD)
			cc = cc.Add(ch.rolledCumC)
		}
		n.rolledOpenD = od
		n.rolledOpenC = oc
		n.rolledPerD = pd
		n.rolledPerC = pc
		n.rolledCumD = cd
		n.rolledCumC = cc
	}
	for _, r := range roots {
		rollup(r)
	}

	items := make([]TrialBalanceItem, len(nodes))
	for i, n := range nodes {
		acc := n.acc
		// Gunakan nilai rollup untuk node yang memiliki children, dan nilai sendiri untuk leaf
		srcOpenD, srcOpenC := n.openDebit, n.openCredit
		srcPerD, srcPerC := n.periodDebit, n.periodCredit
		srcCumD, srcCumC := n.cumDebit, n.cumCredit
		if len(n.children) > 0 {
			openNet := n.rolledOpenD.Sub(n.rolledOpenC).Round(2)
			if openNet.IsPositive() {
				srcOpenD, srcOpenC = openNet, decimal.Zero
			} else if openNet.IsNegative() {
				srcOpenD, srcOpenC = decimal.Zero, openNet.Abs()
			} else {
				srcOpenD, srcOpenC = decimal.Zero, decimal.Zero
			}
			srcPerD, srcPerC = n.rolledPerD, n.rolledPerC
			srcCumD, srcCumC = n.rolledCumD, n.rolledCumC
		}

		var debitBalance, creditBalance, netBalance decimal.Decimal
		if acc.Position == enums.AccountPositionDebit {
			net := srcCumD.Sub(srcCumC).Round(2)
			netBalance = net
			if !net.IsNegative() {
				debitBalance = net
			} else {
				creditBalance = net.Abs()
			}
		} else {
			net := srcCumC.Sub(srcCumD).Round(2)
			netBalance = net
			if !net.IsNegative() {
				creditBalance = net
			} else {
				debitBalance = net.Abs()
			}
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
			OpeningDebit:  roundDec(srcOpenD),
			OpeningCredit: roundDec(srcOpenC),
			TotalDebit:    roundDec(srcPerD),
			TotalCredit:   roundDec(srcPerC),
			DebitBalance:  roundDec(debitBalance),
			CreditBalance: roundDec(creditBalance),
			NetBalance:    roundDec(netBalance),
		}
	}

	discrepancy := totalDebitBalance.Sub(totalCreditBalance).Abs().Round(2)
	isBalanced := discrepancy.LessThan(decimal.NewFromFloat(0.01))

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
		TotalDebitBalance:  roundDec(totalDebitBalance),
		TotalCreditBalance: roundDec(totalCreditBalance),
		IsBalanced:         isBalanced,
		Discrepancy:        roundDec(discrepancy),
		GeneratedAt:        time.Now().UTC(),
		Items:              items,
	}, nil
}
