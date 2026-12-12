package report

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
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

type service struct {
	repo ReportRepository
}

// NewService menginisialisasi ReportService dengan ReportRepository.
func NewService(repo ReportRepository) ReportService {
	return &service{repo: repo}
}

type resolvedFilter struct {
	Level         int
	FiscalPeriod  *string
	StartDate     *time.Time
	EndDate       *time.Time
	AsOfDate      time.Time
	HasDateBound  bool
	ComparePeriod *string
	DepartmentID  *string
}

func normalizeAndValidateFilter(filter ReportFilterParams) (resolvedFilter, error) {
	level := filter.Level
	if level == 0 {
		level = DefaultReportLevel
	}
	if level < MinReportLevel || level > MaxReportLevel {
		return resolvedFilter{}, ErrInvalidLevel
	}

	var fiscalPeriod *string
	var periodStart, periodEnd *time.Time
	if filter.FiscalPeriod != nil {
		trimmed := strings.TrimSpace(*filter.FiscalPeriod)
		if trimmed != "" {
			parsed, err := time.Parse("2006-01", trimmed)
			if err != nil {
				return resolvedFilter{}, ErrInvalidFiscalPeriod
			}
			norm := parsed.Format("2006-01")
			fiscalPeriod = &norm
			ps := time.Date(parsed.Year(), parsed.Month(), 1, 0, 0, 0, 0, time.UTC)
			pe := ps.AddDate(0, 1, -1)
			periodStart = &ps
			periodEnd = &pe
		}
	}

	var comparePeriod *string
	if filter.ComparePeriod != nil {
		trimmed := strings.TrimSpace(*filter.ComparePeriod)
		if trimmed != "" {
			parsed, err := time.Parse("2006-01", trimmed)
			if err != nil {
				return resolvedFilter{}, ErrInvalidFiscalPeriod
			}
			norm := parsed.Format("2006-01")
			comparePeriod = &norm
		}
	}

	var departmentID *string
	if filter.DepartmentID != nil {
		trimmed := strings.TrimSpace(*filter.DepartmentID)
		if trimmed != "" {
			departmentID = &trimmed
		}
	}

	var startDate, endDate *time.Time
	if filter.StartDate != nil {
		s := time.Date(filter.StartDate.Year(), filter.StartDate.Month(), filter.StartDate.Day(), 0, 0, 0, 0, time.UTC)
		startDate = &s
	}
	if filter.EndDate != nil {
		e := time.Date(filter.EndDate.Year(), filter.EndDate.Month(), filter.EndDate.Day(), 0, 0, 0, 0, time.UTC)
		endDate = &e
	}

	if startDate != nil && endDate != nil && startDate.After(*endDate) {
		return resolvedFilter{}, ErrInvalidDateRange
	}

	effectiveStart := startDate
	if effectiveStart == nil && periodStart != nil {
		effectiveStart = periodStart
	}
	effectiveEnd := endDate
	if effectiveEnd == nil && periodEnd != nil {
		effectiveEnd = periodEnd
	}

	if effectiveStart != nil && effectiveEnd != nil && effectiveStart.After(*effectiveEnd) {
		return resolvedFilter{}, ErrInvalidDateRange
	}

	now := time.Now().UTC()
	asOfDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	hasDateBound := false
	if effectiveEnd != nil {
		asOfDate = *effectiveEnd
		hasDateBound = true
	}

	return resolvedFilter{
		Level:         level,
		FiscalPeriod:  fiscalPeriod,
		StartDate:     effectiveStart,
		EndDate:       effectiveEnd,
		AsOfDate:      asOfDate,
		HasDateBound:  hasDateBound,
		ComparePeriod: comparePeriod,
		DepartmentID:  departmentID,
	}, nil
}

func formatDatePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

func roundDec(d decimal.Decimal) float64 {
	f := d.Round(2).InexactFloat64()
	if f == 0 {
		return 0
	}
	return f
}

func isZeroAmount(d decimal.Decimal) bool {
	return d.Round(2).IsZero()
}

func naturalBalance(accType enums.AccountType, debit, credit decimal.Decimal) decimal.Decimal {
	switch accType {
	case enums.AccountTypeAsset, enums.AccountTypeExpense:
		return debit.Sub(credit)
	case enums.AccountTypeLiability, enums.AccountTypeEquity, enums.AccountTypeRevenue:
		return credit.Sub(debit)
	default:
		return debit.Sub(credit)
	}
}

func isContraAccount(accType enums.AccountType, pos enums.AccountPosition) bool {
	return pos != enums.DefaultPositionForAccountType(accType)
}

func makeComparisonMetric(current, previous float64) ComparisonMetric {
	cur := decimal.NewFromFloat(current)
	prev := decimal.NewFromFloat(previous)
	variance := cur.Sub(prev)

	var variancePct float64
	if !prev.IsZero() {
		pct := variance.Div(prev.Abs()).Mul(decimal.NewFromInt(100))
		variancePct = roundDec(pct)
	}

	return ComparisonMetric{
		Current:     roundDec(cur),
		Previous:    roundDec(prev),
		Variance:    roundDec(variance),
		VariancePct: variancePct,
	}
}

type coaNode struct {
	meta     AccountMetaRow
	own      decimal.Decimal
	rolledUp decimal.Decimal
	children []*coaNode
}

func buildCOATree(metas []AccountMetaRow, balances map[string]AccountBalanceRow) []*coaNode {
	nodesByID := make(map[string]*coaNode, len(metas)+len(balances))
	nodesByCode := make(map[string]*coaNode, len(metas)+len(balances))

	for _, m := range metas {
		n := &coaNode{meta: m}
		nodesByID[m.ID] = n
		nodesByCode[m.Code] = n
	}

	// Fallback defensif: pastikan saldo akun tetap terhitung walau metadata tidak ditemukan.
	for _, b := range balances {
		if _, exists := nodesByID[b.AccountID]; !exists {
			n := &coaNode{
				meta: AccountMetaRow{
					ID:               b.AccountID,
					Code:             b.AccountCode,
					Name:             b.AccountName,
					Type:             b.AccountType,
					Position:         b.Position,
					ReportCategory:   b.ReportCategory,
					CashFlowActivity: b.CashFlowActivity,
					AccountLevel:     DefaultReportLevel,
					IsPostable:       true,
					Currency:         DefaultCurrency,
				},
			}
			nodesByID[b.AccountID] = n
			nodesByCode[b.AccountCode] = n
		}
	}

	for id, b := range balances {
		if n, ok := nodesByID[id]; ok {
			n.own = naturalBalance(n.meta.Type, b.TotalDebit, b.TotalCredit)
		}
	}

	var roots []*coaNode
	for _, n := range nodesByID {
		var parent *coaNode
		if n.meta.ParentID != nil && *n.meta.ParentID != "" {
			parent = nodesByID[*n.meta.ParentID]
		}
		if parent == nil && n.meta.ParentCode != nil && *n.meta.ParentCode != "" {
			parent = nodesByCode[*n.meta.ParentCode]
		}
		if parent != nil && parent.meta.ID != n.meta.ID {
			parent.children = append(parent.children, n)
		} else {
			roots = append(roots, n)
		}
	}

	sortNodesRecursively(roots)
	for _, root := range roots {
		computeNodeRollup(root)
	}
	return roots
}

func sortNodesRecursively(nodes []*coaNode) {
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].meta.Code < nodes[j].meta.Code
	})
	for _, n := range nodes {
		if len(n.children) > 0 {
			sortNodesRecursively(n.children)
		}
	}
}

func computeNodeRollup(n *coaNode) decimal.Decimal {
	total := n.own
	for _, child := range n.children {
		total = total.Add(computeNodeRollup(child))
	}
	n.rolledUp = total
	return total
}

func collectRolledUpLines(nodes []*coaNode, maxLevel int) []ReportAccountLine {
	lines := make([]ReportAccountLine, 0)
	for _, n := range nodes {
		collectNodeLines(n, maxLevel, &lines)
	}
	return lines
}

func collectNodeLines(n *coaNode, maxLevel int, out *[]ReportAccountLine) {
	if n.meta.AccountLevel >= maxLevel || len(n.children) == 0 {
		if !isZeroAmount(n.rolledUp) {
			*out = append(*out, ReportAccountLine{
				Code:         n.meta.Code,
				Name:         n.meta.Name,
				AccountLevel: n.meta.AccountLevel,
				IsContra:     isContraAccount(n.meta.Type, n.meta.Position),
				Amount:       roundDec(n.rolledUp),
			})
		}
		return
	}

	// Jika node induk juga memiliki mutasi langsung yang non-zero, sertakan agar tidak ada saldo hilang.
	if !isZeroAmount(n.own) {
		*out = append(*out, ReportAccountLine{
			Code:         n.meta.Code,
			Name:         n.meta.Name,
			AccountLevel: n.meta.AccountLevel,
			IsContra:     isContraAccount(n.meta.Type, n.meta.Position),
			Amount:       roundDec(n.own),
		})
	}

	for _, child := range n.children {
		collectNodeLines(child, maxLevel, out)
	}
}

func sumNodesTotal(nodes []*coaNode) decimal.Decimal {
	total := decimal.Zero
	for _, n := range nodes {
		total = total.Add(n.rolledUp)
	}
	return total
}

func buildSectionsFromNodes(nodes []*coaNode, maxLevel int) []ReportSection {
	sections := make([]ReportSection, 0)
	for _, n := range nodes {
		if isZeroAmount(n.rolledUp) {
			continue
		}
		var accounts []ReportAccountLine
		if maxLevel <= n.meta.AccountLevel || len(n.children) == 0 {
			accounts = []ReportAccountLine{
				{
					Code:         n.meta.Code,
					Name:         n.meta.Name,
					AccountLevel: n.meta.AccountLevel,
					IsContra:     isContraAccount(n.meta.Type, n.meta.Position),
					Amount:       roundDec(n.rolledUp),
				},
			}
		} else {
			accounts = collectRolledUpLines(n.children, maxLevel)
			if !isZeroAmount(n.own) {
				accounts = append([]ReportAccountLine{
					{
						Code:         n.meta.Code,
						Name:         n.meta.Name,
						AccountLevel: n.meta.AccountLevel,
						IsContra:     isContraAccount(n.meta.Type, n.meta.Position),
						Amount:       roundDec(n.own),
					},
				}, accounts...)
			}
		}

		sections = append(sections, ReportSection{
			Code:     n.meta.Code,
			Name:     n.meta.Name,
			Total:    roundDec(n.rolledUp),
			Accounts: accounts,
		})
	}
	return sections
}

// filterNodesByCategory menyaring daftar metadata & saldo sebelum membangun sub-tree
// agar node tingkat 2 (misal 1100 vs 1200) menjadi root masing-masing kelompok.
func buildSubTree(metas []AccountMetaRow, balances map[string]AccountBalanceRow, include func(AccountMetaRow) bool) []*coaNode {
	subMetas := make([]AccountMetaRow, 0)
	subBalances := make(map[string]AccountBalanceRow)
	includedIDs := make(map[string]struct{})

	for _, m := range metas {
		if include(m) {
			subMetas = append(subMetas, m)
			includedIDs[m.ID] = struct{}{}
		}
	}
	for id, b := range balances {
		if _, ok := includedIDs[id]; ok {
			subBalances[id] = b
			continue
		}
		// Handle saldo akun yang belum ada di metas
		synth := AccountMetaRow{
			ID:               b.AccountID,
			Code:             b.AccountCode,
			Name:             b.AccountName,
			Type:             b.AccountType,
			Position:         b.Position,
			ReportCategory:   b.ReportCategory,
			CashFlowActivity: b.CashFlowActivity,
			AccountLevel:     DefaultReportLevel,
			IsPostable:       true,
			Currency:         DefaultCurrency,
		}
		if include(synth) {
			subBalances[id] = b
		}
	}

	return buildCOATree(subMetas, subBalances)
}

func classifyReportCategory(m AccountMetaRow) enums.AccountReportCategory {
	if m.ReportCategory != "" && m.ReportCategory.IsValid() {
		return m.ReportCategory
	}
	return enums.DefaultReportCategory(m.Type, m.Code, m.Position)
}

func classifyCashFlowActivity(accType enums.AccountType, reportCat enums.AccountReportCategory, cfAct enums.CashFlowActivity) enums.CashFlowActivity {
	if cfAct != "" && cfAct.IsValid() {
		return cfAct
	}
	return enums.DefaultCashFlowActivity(accType, reportCat)
}

func isRootHeaderWithChildren(metas []AccountMetaRow, m AccountMetaRow) bool {
	if m.AccountLevel != 1 && m.Code != "1000" && m.Code != "2000" && m.Code != "3000" && m.Code != "4000" && m.Code != "5000" {
		return false
	}
	for _, other := range metas {
		if other.ID == m.ID && other.Code == m.Code {
			continue
		}
		if other.ParentID != nil && *other.ParentID == m.ID {
			return true
		}
		if other.ParentCode != nil && *other.ParentCode == m.Code {
			return true
		}
	}
	return false
}

func (s *service) GetIncomeStatement(ctx context.Context, filter ReportFilterParams) (*IncomeStatementResponse, error) {
	rf, err := normalizeAndValidateFilter(filter)
	if err != nil {
		return nil, err
	}

	metas, err := s.repo.GetAccountsByTypes(ctx, []enums.AccountType{enums.AccountTypeRevenue, enums.AccountTypeExpense})
	if err != nil {
		return nil, err
	}

	balanceRows, err := s.repo.GetPeriodBalancesByTypes(
		ctx,
		[]string{string(enums.AccountTypeRevenue), string(enums.AccountTypeExpense)},
		rf.StartDate,
		rf.EndDate,
		rf.FiscalPeriod,
		true, // Kecualikan jurnal CLOSING agar pendapatan & beban periode tetap terbaca
		rf.DepartmentID,
	)
	if err != nil {
		return nil, err
	}

	balMap := make(map[string]AccountBalanceRow, len(balanceRows))
	for _, r := range balanceRows {
		balMap[r.AccountID] = r
	}

	revOpRoots := buildSubTree(metas, balMap, func(m AccountMetaRow) bool {
		if m.Type != enums.AccountTypeRevenue || classifyReportCategory(m) != enums.ReportCategoryOperatingRevenue {
			return false
		}
		if isRootHeaderWithChildren(metas, m) {
			_, hasOwn := balMap[m.ID]
			return hasOwn
		}
		return true
	})

	revNonOpRoots := buildSubTree(metas, balMap, func(m AccountMetaRow) bool {
		return m.Type == enums.AccountTypeRevenue && classifyReportCategory(m) == enums.ReportCategoryNonOperatingRevenue
	})

	cogsRoots := buildSubTree(metas, balMap, func(m AccountMetaRow) bool {
		return m.Type == enums.AccountTypeExpense && classifyReportCategory(m) == enums.ReportCategoryCOGS
	})

	opExpRoots := buildSubTree(metas, balMap, func(m AccountMetaRow) bool {
		if m.Type != enums.AccountTypeExpense || classifyReportCategory(m) != enums.ReportCategoryOperatingExpense {
			return false
		}
		if isRootHeaderWithChildren(metas, m) {
			_, hasOwn := balMap[m.ID]
			return hasOwn
		}
		return true
	})

	expNonOpRoots := buildSubTree(metas, balMap, func(m AccountMetaRow) bool {
		return m.Type == enums.AccountTypeExpense && classifyReportCategory(m) == enums.ReportCategoryNonOperatingExpense
	})

	totalRevDec := sumNodesTotal(revOpRoots)
	totalCOGSDec := sumNodesTotal(cogsRoots)
	grossProfitDec := totalRevDec.Sub(totalCOGSDec)
	totalOpExpDec := sumNodesTotal(opExpRoots)
	operatingIncomeDec := grossProfitDec.Sub(totalOpExpDec)
	nonOpIncomeDec := sumNodesTotal(revNonOpRoots)
	nonOpExpenseDec := sumNodesTotal(expNonOpRoots)
	nonOpNetDec := nonOpIncomeDec.Sub(nonOpExpenseDec)
	netIncomeDec := operatingIncomeDec.Add(nonOpNetDec)

	res := &IncomeStatementResponse{
		PeriodKey: rf.FiscalPeriod,
		StartDate: formatDatePtr(rf.StartDate),
		EndDate:   formatDatePtr(rf.EndDate),
		Currency:  DefaultCurrency,
		Level:     rf.Level,
		Revenues: IncomeStatementRevenues{
			Sections:     buildSectionsFromNodes(revOpRoots, rf.Level),
			TotalRevenue: roundDec(totalRevDec),
		},
		COGS: IncomeStatementCOGS{
			Accounts:  collectRolledUpLines(cogsRoots, rf.Level),
			TotalCOGS: roundDec(totalCOGSDec),
		},
		GrossProfit: roundDec(grossProfitDec),
		OperatingExpenses: IncomeStatementOperatingExpenses{
			Sections:      buildSectionsFromNodes(opExpRoots, rf.Level),
			TotalExpenses: roundDec(totalOpExpDec),
		},
		OperatingIncome: roundDec(operatingIncomeDec),
		NonOperating: IncomeStatementNonOperating{
			Income:          roundDec(nonOpIncomeDec),
			Expense:         roundDec(nonOpExpenseDec),
			Net:             roundDec(nonOpNetDec),
			IncomeAccounts:  collectRolledUpLines(revNonOpRoots, rf.Level),
			ExpenseAccounts: collectRolledUpLines(expNonOpRoots, rf.Level),
		},
		NetIncome:   roundDec(netIncomeDec),
		GeneratedAt: time.Now().UTC(),
	}

	if rf.ComparePeriod != nil {
		comp, err := s.GetIncomeStatement(ctx, ReportFilterParams{
			FiscalPeriod: rf.ComparePeriod,
			Level:        rf.Level,
			DepartmentID: rf.DepartmentID,
		})
		if err != nil {
			return nil, err
		}
		var compStart, compEnd string
		if comp.StartDate != nil {
			compStart = *comp.StartDate
		}
		if comp.EndDate != nil {
			compEnd = *comp.EndDate
		}
		res.Comparison = &IncomeStatementComparison{
			PeriodKey:       *rf.ComparePeriod,
			StartDate:       compStart,
			EndDate:         compEnd,
			TotalRevenue:    makeComparisonMetric(res.Revenues.TotalRevenue, comp.Revenues.TotalRevenue),
			TotalCOGS:       makeComparisonMetric(res.COGS.TotalCOGS, comp.COGS.TotalCOGS),
			GrossProfit:     makeComparisonMetric(res.GrossProfit, comp.GrossProfit),
			TotalExpenses:   makeComparisonMetric(res.OperatingExpenses.TotalExpenses, comp.OperatingExpenses.TotalExpenses),
			OperatingIncome: makeComparisonMetric(res.OperatingIncome, comp.OperatingIncome),
			NetIncome:       makeComparisonMetric(res.NetIncome, comp.NetIncome),
		}
	}

	return res, nil
}

func (s *service) GetBalanceSheet(ctx context.Context, filter ReportFilterParams) (*BalanceSheetResponse, error) {
	rf, err := normalizeAndValidateFilter(filter)
	if err != nil {
		return nil, err
	}

	allTypes := []enums.AccountType{
		enums.AccountTypeAsset,
		enums.AccountTypeLiability,
		enums.AccountTypeEquity,
		enums.AccountTypeRevenue,
		enums.AccountTypeExpense,
	}
	metas, err := s.repo.GetAccountsByTypes(ctx, allTypes)
	if err != nil {
		return nil, err
	}

	allTypeStrings := []string{
		string(enums.AccountTypeAsset),
		string(enums.AccountTypeLiability),
		string(enums.AccountTypeEquity),
		string(enums.AccountTypeRevenue),
		string(enums.AccountTypeExpense),
	}

	// Neraca bersifat kumulatif dari awal buku sampai dengan as_of_date (termasuk jurnal CLOSING).
	// Parameter fiscalPeriod sengaja nil agar agregasi tidak terpotong 1 bulan saja.
	balanceRows, err := s.repo.GetAccountBalancesByTypes(ctx, allTypeStrings, &rf.AsOfDate, nil, rf.DepartmentID)
	if err != nil {
		return nil, err
	}

	balMap := make(map[string]AccountBalanceRow, len(balanceRows))
	totalRevKumulatif := decimal.Zero
	totalExpKumulatif := decimal.Zero
	for _, r := range balanceRows {
		balMap[r.AccountID] = r
		switch r.AccountType {
		case enums.AccountTypeRevenue:
			totalRevKumulatif = totalRevKumulatif.Add(naturalBalance(enums.AccountTypeRevenue, r.TotalDebit, r.TotalCredit))
		case enums.AccountTypeExpense:
			totalExpKumulatif = totalExpKumulatif.Add(naturalBalance(enums.AccountTypeExpense, r.TotalDebit, r.TotalCredit))
		}
	}
	currentEarningsDec := totalRevKumulatif.Sub(totalExpKumulatif)

	currentAssetRoots := buildSubTree(metas, balMap, func(m AccountMetaRow) bool {
		if m.Type != enums.AccountTypeAsset || classifyReportCategory(m) != enums.ReportCategoryCurrentAsset {
			return false
		}
		if isRootHeaderWithChildren(metas, m) {
			_, hasOwn := balMap[m.ID]
			return hasOwn
		}
		return true
	})

	fixedAssetRoots := buildSubTree(metas, balMap, func(m AccountMetaRow) bool {
		if m.Type != enums.AccountTypeAsset {
			return false
		}
		cat := classifyReportCategory(m)
		if cat != enums.ReportCategoryFixedAsset && cat != enums.ReportCategoryOtherAsset {
			return false
		}
		if isRootHeaderWithChildren(metas, m) {
			_, hasOwn := balMap[m.ID]
			return hasOwn
		}
		return true
	})

	shortTermLiabRoots := buildSubTree(metas, balMap, func(m AccountMetaRow) bool {
		if m.Type != enums.AccountTypeLiability || classifyReportCategory(m) != enums.ReportCategoryShortTermLiability {
			return false
		}
		if isRootHeaderWithChildren(metas, m) {
			_, hasOwn := balMap[m.ID]
			return hasOwn
		}
		return true
	})

	longTermLiabRoots := buildSubTree(metas, balMap, func(m AccountMetaRow) bool {
		if m.Type != enums.AccountTypeLiability || classifyReportCategory(m) != enums.ReportCategoryLongTermLiability {
			return false
		}
		if isRootHeaderWithChildren(metas, m) {
			_, hasOwn := balMap[m.ID]
			return hasOwn
		}
		return true
	})

	equityRoots := buildSubTree(metas, balMap, func(m AccountMetaRow) bool {
		if m.Type != enums.AccountTypeEquity {
			return false
		}
		if isRootHeaderWithChildren(metas, m) {
			_, hasOwn := balMap[m.ID]
			return hasOwn
		}
		return true
	})

	currentAssetsDec := sumNodesTotal(currentAssetRoots)
	fixedAssetsDec := sumNodesTotal(fixedAssetRoots)
	totalAssetsDec := currentAssetsDec.Add(fixedAssetsDec)

	shortTermLiabDec := sumNodesTotal(shortTermLiabRoots)
	longTermLiabDec := sumNodesTotal(longTermLiabRoots)
	totalLiabilitiesDec := shortTermLiabDec.Add(longTermLiabDec)

	equityAccounts := collectRolledUpLines(equityRoots, rf.Level)
	earningsLabel := "Laba Bersih Periode Berjalan"
	if currentEarningsDec.IsNegative() {
		earningsLabel = "Rugi Bersih Periode Berjalan"
	}
	equityAccounts = append(equityAccounts, ReportAccountLine{
		Code:         SystemCurrentEarningsCode,
		Name:         earningsLabel,
		AccountLevel: 2,
		Amount:       roundDec(currentEarningsDec),
	})

	equityBaseDec := sumNodesTotal(equityRoots)
	totalEquityDec := equityBaseDec.Add(currentEarningsDec)
	totalLiabAndEquityDec := totalLiabilitiesDec.Add(totalEquityDec)

	discrepancyFloat := math.Abs(roundDec(totalAssetsDec) - roundDec(totalLiabAndEquityDec))
	discrepancyFloat = roundDec(decimal.NewFromFloat(discrepancyFloat))
	isBalanced := discrepancyFloat < 0.01

	res := &BalanceSheetResponse{
		AsOfDate:  rf.AsOfDate.Format("2006-01-02"),
		PeriodKey: rf.FiscalPeriod,
		Currency:  DefaultCurrency,
		Level:     rf.Level,
		Assets: BalanceSheetAssets{
			CurrentAssets: BalanceSheetGroup{
				Accounts: collectRolledUpLines(currentAssetRoots, rf.Level),
				Total:    roundDec(currentAssetsDec),
			},
			FixedAssets: BalanceSheetGroup{
				Accounts: collectRolledUpLines(fixedAssetRoots, rf.Level),
				Total:    roundDec(fixedAssetsDec),
			},
			TotalAssets: roundDec(totalAssetsDec),
		},
		Liabilities: BalanceSheetLiabilities{
			ShortTerm: BalanceSheetGroup{
				Accounts: collectRolledUpLines(shortTermLiabRoots, rf.Level),
				Total:    roundDec(shortTermLiabDec),
			},
			LongTerm: BalanceSheetGroup{
				Accounts: collectRolledUpLines(longTermLiabRoots, rf.Level),
				Total:    roundDec(longTermLiabDec),
			},
			TotalLiabilities: roundDec(totalLiabilitiesDec),
		},
		Equity: BalanceSheetEquity{
			Accounts:        equityAccounts,
			CurrentEarnings: roundDec(currentEarningsDec),
			TotalEquity:     roundDec(totalEquityDec),
		},
		TotalLiabilitiesAndEquity: roundDec(totalLiabAndEquityDec),
		IsBalanced:                isBalanced,
		Discrepancy:               discrepancyFloat,
		GeneratedAt:               time.Now().UTC(),
	}

	if rf.ComparePeriod != nil {
		comp, err := s.GetBalanceSheet(ctx, ReportFilterParams{
			FiscalPeriod: rf.ComparePeriod,
			Level:        rf.Level,
		})
		if err != nil {
			return nil, err
		}
		res.Comparison = &BalanceSheetComparison{
			PeriodKey:        *rf.ComparePeriod,
			AsOfDate:         comp.AsOfDate,
			TotalAssets:      makeComparisonMetric(res.Assets.TotalAssets, comp.Assets.TotalAssets),
			TotalLiabilities: makeComparisonMetric(res.Liabilities.TotalLiabilities, comp.Liabilities.TotalLiabilities),
			TotalEquity:      makeComparisonMetric(res.Equity.TotalEquity, comp.Equity.TotalEquity),
		}
	}

	return res, nil
}

func (s *service) GetCashFlow(ctx context.Context, filter ReportFilterParams) (*CashFlowResponse, error) {
	rf, err := normalizeAndValidateFilter(filter)
	if err != nil {
		return nil, err
	}

	allMetas, err := s.repo.GetAccountsByTypes(ctx, nil)
	if err != nil {
		return nil, err
	}

	voucherLines, err := s.repo.GetCashVoucherLines(ctx, rf.StartDate, rf.EndDate, rf.FiscalPeriod, rf.DepartmentID)
	if err != nil {
		return nil, err
	}

	var openingRows []AccountBalanceRow
	if rf.StartDate != nil {
		openingRows, err = s.repo.GetTreasuryBalances(ctx, rf.StartDate, true)
		if err != nil {
			return nil, err
		}
	}

	var endingCutoff *time.Time
	if rf.HasDateBound {
		endingCutoff = &rf.AsOfDate
	}
	endingRows, err := s.repo.GetTreasuryBalances(ctx, endingCutoff, false)
	if err != nil {
		return nil, err
	}

	// Kelompokkan baris per voucher agar jurnal majemuk (compound entry) dialokasikan secara proporsional terhadap kas riil
	voucherOrder := make([]string, 0)
	linesByVoucher := make(map[string][]CashVoucherLineRow)
	for _, row := range voucherLines {
		if _, seen := linesByVoucher[row.JournalEntryID]; !seen {
			voucherOrder = append(voucherOrder, row.JournalEntryID)
		}
		linesByVoucher[row.JournalEntryID] = append(linesByVoucher[row.JournalEntryID], row)
	}

	type cashFlowAccAgg struct {
		meta   AccountMetaRow
		impact decimal.Decimal
	}
	accountImpacts := make(map[string]*cashFlowAccAgg)
	metaByID := make(map[string]AccountMetaRow, len(allMetas))
	for _, m := range allMetas {
		metaByID[m.ID] = m
	}

	addAllocatedImpact := func(line CashVoucherLineRow, share decimal.Decimal) {
		if share.IsZero() {
			return
		}
		agg, ok := accountImpacts[line.AccountID]
		if !ok {
			meta, hasMeta := metaByID[line.AccountID]
			if !hasMeta {
				meta = AccountMetaRow{
					ID:               line.AccountID,
					Code:             line.AccountCode,
					Name:             line.AccountName,
					Type:             line.AccountType,
					Position:         line.Position,
					ReportCategory:   line.ReportCategory,
					CashFlowActivity: line.CashFlowActivity,
				}
			}
			agg = &cashFlowAccAgg{meta: meta}
			accountImpacts[line.AccountID] = agg
		}
		agg.impact = agg.impact.Add(share)
	}

	for _, voucherID := range voucherOrder {
		vLines := linesByVoucher[voucherID]
		netCash := decimal.Zero
		nonTreasury := make([]CashVoucherLineRow, 0, len(vLines))

		for _, l := range vLines {
			if l.IsTreasuryAccount {
				if l.EntryPosition == "DEBIT" {
					netCash = netCash.Add(l.Amount)
				} else {
					netCash = netCash.Sub(l.Amount)
				}
			} else {
				nonTreasury = append(nonTreasury, l)
			}
		}

		netCash = netCash.Round(2)
		if netCash.IsZero() || len(nonTreasury) == 0 {
			continue // Transfer internal antar kas/bank atau tidak ada mutasi kas bersih
		}

		// Pilih sisi akun lawan yang menjadi penyebab langsung arus kas (CREDIT saat kas masuk, DEBIT saat kas keluar)
		targetPos := "CREDIT"
		if netCash.IsNegative() {
			targetPos = "DEBIT"
		}

		oppLines := make([]CashVoucherLineRow, 0, len(nonTreasury))
		oppTotal := decimal.Zero
		for _, l := range nonTreasury {
			if l.EntryPosition == targetPos {
				oppLines = append(oppLines, l)
				oppTotal = oppTotal.Add(l.Amount)
			}
		}

		// Fallback jika tidak ada baris bersisi targetPos: gunakan semua akun non-treasury dengan bobot Credit-Debit
		if len(oppLines) == 0 || oppTotal.IsZero() {
			fallbackWeights := make([]decimal.Decimal, len(nonTreasury))
			totalWeight := decimal.Zero
			for i, l := range nonTreasury {
				w := l.Amount
				if l.EntryPosition == "DEBIT" {
					w = w.Neg()
				}
				fallbackWeights[i] = w
				totalWeight = totalWeight.Add(w)
			}
			if totalWeight.IsZero() {
				continue
			}
			allocatedSum := decimal.Zero
			for i, l := range nonTreasury {
				share := netCash.Mul(fallbackWeights[i]).Div(totalWeight).Round(2)
				allocatedSum = allocatedSum.Add(share)
				if i != len(nonTreasury)-1 {
					addAllocatedImpact(l, share)
				} else {
					// Pastikan total alokasi tepat sama dengan netCash
					lastShare := share.Add(netCash.Sub(allocatedSum))
					addAllocatedImpact(l, lastShare)
				}
			}
			continue
		}

		// Alokasikan netCash secara proporsional ke baris lawan dengan penyesuaian pembulatan pada baris terbesar
		shares := make([]decimal.Decimal, len(oppLines))
		allocatedSum := decimal.Zero
		maxIdx := 0
		for i, l := range oppLines {
			if l.Amount.GreaterThan(oppLines[maxIdx].Amount) {
				maxIdx = i
			}
			share := netCash.Mul(l.Amount).Div(oppTotal).Round(2)
			shares[i] = share
			allocatedSum = allocatedSum.Add(share)
		}
		if diff := netCash.Sub(allocatedSum); !diff.IsZero() {
			shares[maxIdx] = shares[maxIdx].Add(diff)
		}
		for i, l := range oppLines {
			addAllocatedImpact(l, shares[i])
		}
	}

	sortedImpacts := make([]*cashFlowAccAgg, 0, len(accountImpacts))
	for _, agg := range accountImpacts {
		if !isZeroAmount(agg.impact) {
			sortedImpacts = append(sortedImpacts, agg)
		}
	}
	sort.Slice(sortedImpacts, func(i, j int) bool {
		return sortedImpacts[i].meta.Code < sortedImpacts[j].meta.Code
	})

	opSection := newCashFlowSectionBuilder()
	invSection := newCashFlowSectionBuilder()
	finSection := newCashFlowSectionBuilder()

	for _, agg := range sortedImpacts {
		line := ReportAccountLine{
			Code:         agg.meta.Code,
			Name:         agg.meta.Name,
			AccountLevel: agg.meta.AccountLevel,
			Amount:       roundDec(agg.impact),
		}

		cat := classifyReportCategory(agg.meta)
		activity := classifyCashFlowActivity(agg.meta.Type, cat, agg.meta.CashFlowActivity)
		switch activity {
		case enums.CashFlowActivityInvesting:
			invSection.add(line, agg.impact)
		case enums.CashFlowActivityFinancing:
			finSection.add(line, agg.impact)
		default:
			opSection.add(line, agg.impact)
		}
	}

	openingMap := make(map[string]decimal.Decimal, len(openingRows))
	openingTotalDec := decimal.Zero
	for _, r := range openingRows {
		bal := naturalBalance(enums.AccountTypeAsset, r.TotalDebit, r.TotalCredit)
		openingMap[r.AccountID] = bal
		openingTotalDec = openingTotalDec.Add(bal)
	}

	endingMap := make(map[string]decimal.Decimal, len(endingRows))
	actualEndingDec := decimal.Zero
	for _, r := range endingRows {
		bal := naturalBalance(enums.AccountTypeAsset, r.TotalDebit, r.TotalCredit)
		endingMap[r.AccountID] = bal
		actualEndingDec = actualEndingDec.Add(bal)
	}

	treasurySummaries := make([]TreasuryAccountSummary, 0)
	seenTreasury := make(map[string]struct{})
	for _, m := range allMetas {
		if !m.IsTreasuryAccount {
			continue
		}
		seenTreasury[m.ID] = struct{}{}
		openBal := openingMap[m.ID]
		endBal := endingMap[m.ID]
		netChange := endBal.Sub(openBal)
		treasurySummaries = append(treasurySummaries, TreasuryAccountSummary{
			Code:           m.Code,
			Name:           m.Name,
			OpeningBalance: roundDec(openBal),
			NetChange:      roundDec(netChange),
			EndingBalance:  roundDec(endBal),
		})
	}
	// Fallback jika ada akun treasury dari hasil balance yang belum ada di allMetas
	for _, r := range endingRows {
		if _, ok := seenTreasury[r.AccountID]; ok {
			continue
		}
		openBal := openingMap[r.AccountID]
		endBal := endingMap[r.AccountID]
		treasurySummaries = append(treasurySummaries, TreasuryAccountSummary{
			Code:           r.AccountCode,
			Name:           r.AccountName,
			OpeningBalance: roundDec(openBal),
			NetChange:      roundDec(endBal.Sub(openBal)),
			EndingBalance:  roundDec(endBal),
		})
	}
	sort.Slice(treasurySummaries, func(i, j int) bool {
		return treasurySummaries[i].Code < treasurySummaries[j].Code
	})

	opRes := opSection.build()
	invRes := invSection.build()
	finRes := finSection.build()

	netCashChangeDec := opSection.net.Add(invSection.net).Add(finSection.net)
	endingCashDec := openingTotalDec.Add(netCashChangeDec)

	discrepancyFloat := math.Abs(roundDec(endingCashDec) - roundDec(actualEndingDec))
	discrepancyFloat = roundDec(decimal.NewFromFloat(discrepancyFloat))
	isReconciled := discrepancyFloat < 0.01

	res := &CashFlowResponse{
		PeriodKey:          rf.FiscalPeriod,
		StartDate:          formatDatePtr(rf.StartDate),
		EndDate:            formatDatePtr(rf.EndDate),
		Currency:           DefaultCurrency,
		Operating:          opRes,
		Investing:          invRes,
		Financing:          finRes,
		OpeningCashBalance: roundDec(openingTotalDec),
		NetCashChange:      roundDec(netCashChangeDec),
		EndingCashBalance:  roundDec(endingCashDec),
		ActualEndingCash:   roundDec(actualEndingDec),
		IsReconciled:       isReconciled,
		Discrepancy:        discrepancyFloat,
		TreasuryAccounts:   treasurySummaries,
		GeneratedAt:        time.Now().UTC(),
	}

	if rf.ComparePeriod != nil {
		comp, err := s.GetCashFlow(ctx, ReportFilterParams{
			FiscalPeriod: rf.ComparePeriod,
			Level:        rf.Level,
		})
		if err != nil {
			return nil, err
		}
		var compStart, compEnd string
		if comp.StartDate != nil {
			compStart = *comp.StartDate
		}
		if comp.EndDate != nil {
			compEnd = *comp.EndDate
		}
		res.Comparison = &CashFlowComparison{
			PeriodKey:         *rf.ComparePeriod,
			StartDate:         compStart,
			EndDate:           compEnd,
			OperatingNet:      makeComparisonMetric(res.Operating.Net, comp.Operating.Net),
			InvestingNet:      makeComparisonMetric(res.Investing.Net, comp.Investing.Net),
			FinancingNet:      makeComparisonMetric(res.Financing.Net, comp.Financing.Net),
			NetCashChange:     makeComparisonMetric(res.NetCashChange, comp.NetCashChange),
			EndingCashBalance: makeComparisonMetric(res.EndingCashBalance, comp.EndingCashBalance),
		}
	}

	return res, nil
}

type cashFlowSectionBuilder struct {
	items   []ReportAccountLine
	inflow  decimal.Decimal
	outflow decimal.Decimal
	net     decimal.Decimal
}

func newCashFlowSectionBuilder() *cashFlowSectionBuilder {
	return &cashFlowSectionBuilder{
		items: make([]ReportAccountLine, 0),
	}
}

func (b *cashFlowSectionBuilder) add(line ReportAccountLine, impact decimal.Decimal) {
	b.items = append(b.items, line)
	if impact.IsPositive() {
		b.inflow = b.inflow.Add(impact)
	} else {
		b.outflow = b.outflow.Add(impact.Abs())
	}
	b.net = b.net.Add(impact)
}

func (b *cashFlowSectionBuilder) build() CashFlowActivitySection {
	return CashFlowActivitySection{
		Items:   b.items,
		Inflow:  roundDec(b.inflow),
		Outflow: roundDec(b.outflow),
		Net:     roundDec(b.net),
	}
}

func (s *service) GetEquityChanges(ctx context.Context, filter ReportFilterParams) (*EquityChangesResponse, error) {
	rf, err := normalizeAndValidateFilter(filter)
	if err != nil {
		return nil, err
	}

	eqRevExpTypes := []enums.AccountType{enums.AccountTypeEquity, enums.AccountTypeRevenue, enums.AccountTypeExpense}
	eqRevExpStrings := []string{string(enums.AccountTypeEquity), string(enums.AccountTypeRevenue), string(enums.AccountTypeExpense)}

	metas, err := s.repo.GetAccountsByTypes(ctx, eqRevExpTypes)
	if err != nil {
		return nil, err
	}

	// 1. Saldo awal ekuitas sebelum startDate (termasuk laba ditahan belum tutup buku dari periode sebelumnya)
	openingMap := make(map[string]decimal.Decimal)
	openingEquityDec := decimal.Zero
	openingEarningsDec := decimal.Zero

	if rf.StartDate != nil {
		dayBefore := rf.StartDate.AddDate(0, 0, -1)
		openingRows, err := s.repo.GetAccountBalancesByTypes(ctx, eqRevExpStrings, &dayBefore, nil, rf.DepartmentID)
		if err != nil {
			return nil, err
		}
		var openRev, openExp decimal.Decimal
		for _, r := range openingRows {
			nat := naturalBalance(r.AccountType, r.TotalDebit, r.TotalCredit)
			switch r.AccountType {
			case enums.AccountTypeEquity:
				openingMap[r.AccountID] = nat
				openingEquityDec = openingEquityDec.Add(nat)
			case enums.AccountTypeRevenue:
				openRev = openRev.Add(nat)
			case enums.AccountTypeExpense:
				openExp = openExp.Add(nat)
			}
		}
		openingEarningsDec = openRev.Sub(openExp)
		openingEquityDec = openingEquityDec.Add(openingEarningsDec)
	}

	// 2. Laba/rugi bersih & mutasi ekuitas non-closing pada periode berjalan
	periodRows, err := s.repo.GetPeriodBalancesByTypes(ctx, eqRevExpStrings, rf.StartDate, rf.EndDate, rf.FiscalPeriod, true, rf.DepartmentID)
	if err != nil {
		return nil, err
	}

	var periodRev, periodExp decimal.Decimal
	periodEquityMap := make(map[string]AccountBalanceRow)
	for _, r := range periodRows {
		switch r.AccountType {
		case enums.AccountTypeRevenue:
			periodRev = periodRev.Add(naturalBalance(enums.AccountTypeRevenue, r.TotalDebit, r.TotalCredit))
		case enums.AccountTypeExpense:
			periodExp = periodExp.Add(naturalBalance(enums.AccountTypeExpense, r.TotalDebit, r.TotalCredit))
		case enums.AccountTypeEquity:
			periodEquityMap[r.AccountID] = r
		}
	}
	netIncomeDec := periodRev.Sub(periodExp)

	// 2b. Mutasi transfer tutup buku (CLOSING) ke akun ekuitas (mis. Laba Ditahan 3200) pada periode berjalan
	closingEquityRows, err := s.repo.GetClosingEquityTransfers(ctx, rf.StartDate, rf.EndDate, rf.FiscalPeriod)
	if err != nil {
		return nil, err
	}
	closingMap := make(map[string]decimal.Decimal, len(closingEquityRows))
	totalClosingToEquity := decimal.Zero
	for _, r := range closingEquityRows {
		netClosing := r.TotalCredit.Sub(r.TotalDebit)
		closingMap[r.AccountID] = netClosing
		totalClosingToEquity = totalClosingToEquity.Add(netClosing)
	}

	// 3. Saldo Neraca aktual per akhir periode untuk rekonsiliasi
	var endCutoff *time.Time
	if rf.HasDateBound {
		endCutoff = &rf.AsOfDate
	}
	bsRows, err := s.repo.GetAccountBalancesByTypes(ctx, eqRevExpStrings, endCutoff, nil, rf.DepartmentID)
	if err != nil {
		return nil, err
	}
	var bsEquityTotal, bsRev, bsExp decimal.Decimal
	for _, r := range bsRows {
		nat := naturalBalance(r.AccountType, r.TotalDebit, r.TotalCredit)
		switch r.AccountType {
		case enums.AccountTypeEquity:
			bsEquityTotal = bsEquityTotal.Add(nat)
		case enums.AccountTypeRevenue:
			bsRev = bsRev.Add(nat)
		case enums.AccountTypeExpense:
			bsExp = bsExp.Add(nat)
		}
	}
	balanceSheetEquityDec := bsEquityTotal.Add(bsRev.Sub(bsExp))

	// 4. Rincian perubahan per akun ekuitas
	capitalAdditionsDec := decimal.Zero
	drawingsDec := decimal.Zero
	items := make([]EquityAccountChangeItem, 0)

	seenAccounts := make(map[string]struct{})
	equityMetas := make([]AccountMetaRow, 0)
	for _, m := range metas {
		if m.Type == enums.AccountTypeEquity {
			_, hasOpen := openingMap[m.ID]
			_, hasPeriod := periodEquityMap[m.ID]
			_, hasClosing := closingMap[m.ID]
			if m.IsPostable || hasOpen || hasPeriod || hasClosing {
				equityMetas = append(equityMetas, m)
				seenAccounts[m.ID] = struct{}{}
			}
		}
	}
	for id, r := range periodEquityMap {
		if _, ok := seenAccounts[id]; !ok {
			equityMetas = append(equityMetas, AccountMetaRow{
				ID:               r.AccountID,
				Code:             r.AccountCode,
				Name:             r.AccountName,
				Type:             r.AccountType,
				Position:         r.Position,
				ReportCategory:   r.ReportCategory,
				CashFlowActivity: r.CashFlowActivity,
				IsPostable:       true,
			})
			seenAccounts[id] = struct{}{}
		}
	}
	for _, r := range closingEquityRows {
		if _, ok := seenAccounts[r.AccountID]; !ok {
			equityMetas = append(equityMetas, AccountMetaRow{
				ID:               r.AccountID,
				Code:             r.AccountCode,
				Name:             r.AccountName,
				Type:             r.AccountType,
				Position:         r.Position,
				ReportCategory:   r.ReportCategory,
				CashFlowActivity: r.CashFlowActivity,
				IsPostable:       true,
			})
			seenAccounts[r.AccountID] = struct{}{}
		}
	}
	sort.Slice(equityMetas, func(i, j int) bool {
		return equityMetas[i].Code < equityMetas[j].Code
	})

	for _, m := range equityMetas {
		openBal := openingMap[m.ID]
		r := periodEquityMap[m.ID]
		debit := r.TotalDebit
		credit := r.TotalCredit

		var additions, deductions decimal.Decimal
		cat := classifyReportCategory(m)
		if cat == enums.ReportCategoryDrawingsDividends || m.Position == enums.AccountPositionDebit {
			// Akun kontra ekuitas (misal Prive / Dividen) mengurangi total ekuitas saat didebit
			netDebit := debit.Sub(credit)
			if netDebit.IsNegative() {
				additions = netDebit.Abs()
			} else {
				deductions = netDebit
			}
		} else {
			additions = credit
			deductions = debit
		}

		// Ringkasan CapitalAdditions & DrawingsOrDividends hanya berasal dari mutasi non-closing
		capitalAdditionsDec = capitalAdditionsDec.Add(additions)
		drawingsDec = drawingsDec.Add(deductions)

		// Pada rincian per-akun (Items), sertakan transfer tutup buku (CLOSING) agar EndingBalance cocok dengan Neraca
		itemAdditions := additions
		itemDeductions := deductions
		if closingTransfer := closingMap[m.ID]; !closingTransfer.IsZero() {
			if m.Position == enums.AccountPositionDebit {
				if closingTransfer.IsNegative() {
					itemDeductions = itemDeductions.Add(closingTransfer.Abs())
				} else {
					itemAdditions = itemAdditions.Add(closingTransfer)
				}
			} else {
				if closingTransfer.IsPositive() {
					itemAdditions = itemAdditions.Add(closingTransfer)
				} else {
					itemDeductions = itemDeductions.Add(closingTransfer.Abs())
				}
			}
		}

		endBal := openBal.Add(itemAdditions).Sub(itemDeductions)

		if !isZeroAmount(openBal) || !isZeroAmount(itemAdditions) || !isZeroAmount(itemDeductions) || !isZeroAmount(endBal) {
			items = append(items, EquityAccountChangeItem{
				Code:           m.Code,
				Name:           m.Name,
				OpeningBalance: roundDec(openBal),
				Additions:      roundDec(itemAdditions),
				Deductions:     roundDec(itemDeductions),
				EndingBalance:  roundDec(endBal),
			})
		}
	}

	// Sertakan komponen Laba/(Rugi) Periode Berjalan yang belum dipindahkan oleh jurnal CLOSING
	unclosedPeriodEarnings := netIncomeDec.Sub(totalClosingToEquity)
	var netIncAdd, netIncDed decimal.Decimal
	if unclosedPeriodEarnings.IsNegative() {
		netIncDed = unclosedPeriodEarnings.Abs()
	} else {
		netIncAdd = unclosedPeriodEarnings
	}
	items = append(items, EquityAccountChangeItem{
		Code:           SystemCurrentEarningsCode,
		Name:           "Laba / (Rugi) Bersih Periode Berjalan",
		OpeningBalance: roundDec(openingEarningsDec),
		Additions:      roundDec(netIncAdd),
		Deductions:     roundDec(netIncDed),
		EndingBalance:  roundDec(openingEarningsDec.Add(unclosedPeriodEarnings)),
	})

	endingEquityDec := openingEquityDec.Add(capitalAdditionsDec).Add(netIncomeDec).Sub(drawingsDec)
	discrepancyFloat := math.Abs(roundDec(endingEquityDec) - roundDec(balanceSheetEquityDec))
	discrepancyFloat = roundDec(decimal.NewFromFloat(discrepancyFloat))
	isReconciled := discrepancyFloat < 0.01

	res := &EquityChangesResponse{
		PeriodKey:           rf.FiscalPeriod,
		StartDate:           formatDatePtr(rf.StartDate),
		EndDate:             formatDatePtr(rf.EndDate),
		Currency:            DefaultCurrency,
		OpeningEquity:       roundDec(openingEquityDec),
		CapitalAdditions:    roundDec(capitalAdditionsDec),
		NetIncome:           roundDec(netIncomeDec),
		DrawingsOrDividends: roundDec(drawingsDec),
		EndingEquity:        roundDec(endingEquityDec),
		BalanceSheetEquity:  roundDec(balanceSheetEquityDec),
		IsReconciled:        isReconciled,
		Discrepancy:         discrepancyFloat,
		Items:               items,
		GeneratedAt:         time.Now().UTC(),
	}

	if rf.ComparePeriod != nil {
		comp, err := s.GetEquityChanges(ctx, ReportFilterParams{
			FiscalPeriod: rf.ComparePeriod,
			Level:        rf.Level,
		})
		if err != nil {
			return nil, err
		}
		var compStart, compEnd string
		if comp.StartDate != nil {
			compStart = *comp.StartDate
		}
		if comp.EndDate != nil {
			compEnd = *comp.EndDate
		}
		res.Comparison = &EquityChangesComparison{
			PeriodKey:     *rf.ComparePeriod,
			StartDate:     compStart,
			EndDate:       compEnd,
			OpeningEquity: makeComparisonMetric(res.OpeningEquity, comp.OpeningEquity),
			NetIncome:     makeComparisonMetric(res.NetIncome, comp.NetIncome),
			EndingEquity:  makeComparisonMetric(res.EndingEquity, comp.EndingEquity),
		}
	}

	return res, nil
}
