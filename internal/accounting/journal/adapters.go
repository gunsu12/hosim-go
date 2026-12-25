package journal

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"hosim-go/internal/accounting/account"
	"hosim-go/internal/accounting/fiscalperiod"
	"hosim-go/internal/audit"
	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// AccountServiceAdapter mengadaptasi account.Service agar memenuhi interface AccountVerifier.
type AccountServiceAdapter struct {
	svc account.Service
}

func NewAccountServiceAdapter(svc account.Service) AccountVerifier {
	return &AccountServiceAdapter{svc: svc}
}

func (a *AccountServiceAdapter) ValidatePostableAccounts(ctx context.Context, accountIDs []string) (map[string]*AccountSummary, error) {
	summaries := make(map[string]*AccountSummary, len(accountIDs))

	for _, id := range accountIDs {
		// Hindari lookup ganda jika akun yang sama muncul di baris berbeda
		if _, exists := summaries[id]; exists {
			continue
		}

		acc, err := a.svc.GetByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("%w: akun ID '%s' tidak ditemukan", ErrAccountNotPostable, id)
		}

		if !acc.IsActive {
			return nil, fmt.Errorf("%w: akun %s (%s) berstatus non-aktif", ErrAccountNotPostable, acc.Code, acc.Name)
		}

		if !acc.IsPostable {
			return nil, fmt.Errorf("%w: akun %s (%s) adalah akun header induk dan tidak boleh dijurnal", ErrAccountNotPostable, acc.Code, acc.Name)
		}

		summaries[id] = &AccountSummary{
			ID:               acc.ID,
			Code:             acc.Code,
			Name:             acc.Name,
			IsActive:         acc.IsActive,
			IsPostable:       acc.IsPostable,
			IsControlAccount: acc.IsControlAccount,
		}
	}

	return summaries, nil
}

// PeriodClosingGuardAdapter mengimplementasikan fiscalperiod.PeriodClosingGuard untuk memvalidasi kesiapan tutup buku.
type PeriodClosingGuardAdapter struct {
	db *gorm.DB
}

func NewPeriodClosingGuardAdapter(db *gorm.DB) fiscalperiod.PeriodClosingGuard {
	return &PeriodClosingGuardAdapter{db: db}
}

func (g *PeriodClosingGuardAdapter) CountDraftEntriesInPeriod(ctx context.Context, periodID string) (int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return 0, err
	}
	var count int64
	err = database.DBFromContextOr(ctx, g.db).
		Table("journal_entries").
		Where("site_id = ? AND fiscal_period_id = ? AND status = ? AND deleted_at IS NULL", siteID, periodID, JournalStatusDraft).
		Count(&count).Error
	return count, err
}

func (g *PeriodClosingGuardAdapter) CountDraftEntriesInYear(ctx context.Context, startDate, endDate time.Time) (int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return 0, err
	}
	var count int64
	err = database.DBFromContextOr(ctx, g.db).
		Table("journal_entries").
		Where("site_id = ? AND entry_date >= ? AND entry_date <= ? AND status = ? AND deleted_at IS NULL",
			siteID,
			startDate.Format("2006-01-02"),
			endDate.Format("2006-01-02"),
			JournalStatusDraft,
		).
		Count(&count).Error
	return count, err
}

func (g *PeriodClosingGuardAdapter) CheckPeriodTrialBalanceDiscrepancy(ctx context.Context, periodID string) (decimal.Decimal, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return decimal.Zero, err
	}
	var discrepancy decimal.Decimal
	err = database.DBFromContextOr(ctx, g.db).Raw(`
		SELECT COALESCE(ROUND(SUM(CASE WHEN jel.entry_position = 'DEBIT' THEN jel.amount ELSE -jel.amount END), 4), 0)
		FROM journal_entry_lines jel
		JOIN journal_entries je ON je.id = jel.journal_entry_id
		WHERE je.site_id = ? AND je.fiscal_period_id = ? AND je.status IN ('POSTED', 'REVERSED') AND je.deleted_at IS NULL
	`, siteID, periodID).Scan(&discrepancy).Error
	if err != nil {
		return decimal.Zero, err
	}
	return discrepancy, nil
}

// NominalAccountBalance merepresentasikan saldo akhir akun nominal (Pendapatan/Beban) dalam satu tahun buku.
type NominalAccountBalance struct {
	AccountID   string          `gorm:"column:account_id"`
	AccountCode string          `gorm:"column:account_code"`
	AccountName string          `gorm:"column:account_name"`
	AccountType string          `gorm:"column:account_type"`
	TotalDebit  decimal.Decimal `gorm:"column:total_debit"`
	TotalCredit decimal.Decimal `gorm:"column:total_credit"`
}

// NominalBalanceReader membaca agregasi saldo akun nominal untuk proses tutup buku tahunan.
type NominalBalanceReader interface {
	GetNominalBalancesForYear(ctx context.Context, startDate, endDate time.Time) ([]NominalAccountBalance, error)
}

type gormNominalBalanceReader struct {
	db *gorm.DB
}

func (r *gormNominalBalanceReader) GetNominalBalancesForYear(ctx context.Context, startDate, endDate time.Time) ([]NominalAccountBalance, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rows []NominalAccountBalance
	err = database.DBFromContextOr(ctx, r.db).
		Table("journal_entry_lines l").
		Select(`
			c.id AS account_id,
			c.code AS account_code,
			c.name AS account_name,
			c.type AS account_type,
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit
		`).
		Joins("JOIN journal_entries j ON j.id = l.journal_entry_id").
		Joins("JOIN chart_of_accounts c ON c.id = l.account_id").
		Where("j.site_id = ? AND c.site_id = ? AND j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL AND c.deleted_at IS NULL", siteID, siteID).
		Where("c.type IN ?", []string{string(enums.AccountTypeRevenue), string(enums.AccountTypeExpense)}).
		Where("j.entry_date >= ? AND j.entry_date <= ?", startDate.Format("2006-01-02"), endDate.Format("2006-01-02")).
		Group("c.id, c.code, c.name, c.type").
		Order("c.code ASC").
		Scan(&rows).Error
	return rows, err
}

// YearClosingAdapter mengimplementasikan fiscalperiod.YearClosingExecutor untuk membentuk jurnal penutup akhir tahun.
type YearClosingAdapter struct {
	reader      NominalBalanceReader
	accountRepo account.Repository
	journalRepo Repository
	auditWriter audit.AuditWriter
}

func NewYearClosingAdapter(db *gorm.DB, accountRepo account.Repository, journalRepo Repository, auditWriter audit.AuditWriter) fiscalperiod.YearClosingExecutor {
	return &YearClosingAdapter{
		reader:      &gormNominalBalanceReader{db: db},
		accountRepo: accountRepo,
		journalRepo: journalRepo,
		auditWriter: auditWriter,
	}
}

// NewYearClosingAdapterWithReader digunakan untuk pengujian unit dengan reader tiruan.
func NewYearClosingAdapterWithReader(reader NominalBalanceReader, accountRepo account.Repository, journalRepo Repository, auditWriter audit.AuditWriter) fiscalperiod.YearClosingExecutor {
	return &YearClosingAdapter{
		reader:      reader,
		accountRepo: accountRepo,
		journalRepo: journalRepo,
		auditWriter: auditWriter,
	}
}

func (a *YearClosingAdapter) ExecuteYearEndClosing(ctx context.Context, req fiscalperiod.YearEndClosingRequest) (*fiscalperiod.YearEndClosingResult, error) {
	// 1. Resolusi akun Saldo Laba Ditahan (Retained Earnings)
	var reAcc *account.ChartOfAccount
	var err error
	if req.RetainedEarningsAccountID != nil && *req.RetainedEarningsAccountID != "" {
		reAcc, err = a.accountRepo.FindByID(ctx, *req.RetainedEarningsAccountID)
		if err != nil || reAcc == nil || !reAcc.IsActive || !reAcc.IsPostable || reAcc.Type != enums.AccountTypeEquity {
			return nil, fiscalperiod.ErrRetainedEarningsAccountRequired
		}
	} else {
		reAcc, err = a.accountRepo.FindRetainedEarningsAccount(ctx)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, fiscalperiod.ErrRetainedEarningsAccountRequired
			}
			return nil, err
		}
	}

	// 2. Ambil saldo seluruh akun nominal (REVENUE & EXPENSE) tahun buku bersangkutan
	balances, err := a.reader.GetNominalBalancesForYear(ctx, req.StartDate, req.EndDate)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	entryID := uuid.NewV7().String()
	lines := make([]*JournalEntryLine, 0, len(balances)+1)
	lineNo := 1
	totalClosingDebit := decimal.Zero
	totalClosingCredit := decimal.Zero

	for _, b := range balances {
		net := b.TotalDebit.Sub(b.TotalCredit).Round(2)
		if net.IsZero() {
			continue
		}

		// Jika akun bersaldo DEBIT (misal Beban), tutup dengan CREDIT; jika bersaldo CREDIT (misal Pendapatan), tutup dengan DEBIT.
		var pos EntryPosition
		var amt decimal.Decimal
		if net.IsPositive() {
			pos = EntryPositionCredit
			amt = net
			totalClosingCredit = totalClosingCredit.Add(amt)
		} else {
			pos = EntryPositionDebit
			amt = net.Abs()
			totalClosingDebit = totalClosingDebit.Add(amt)
		}

		memo := fmt.Sprintf("Penutupan saldo akun %s (%s) tahun buku %d", b.AccountCode, b.AccountName, req.Year)
		lines = append(lines, &JournalEntryLine{
			ID:             uuid.NewV7().String(),
			JournalEntryID: entryID,
			LineNumber:     lineNo,
			AccountID:      b.AccountID,
			AccountCode:    b.AccountCode,
			AccountName:    b.AccountName,
			EntryPosition:  pos,
			Amount:         amt,
			Memo:           &memo,
			CreatedAt:      now,
		})
		lineNo++
	}

	// Jika tidak ada saldo nominal non-zero sama sekali, tidak perlu membuat jurnal penutup kosong
	if len(lines) == 0 {
		return &fiscalperiod.YearEndClosingResult{
			ClosingJournalID:          nil,
			RetainedEarningsAccountID: reAcc.ID,
			NetIncome:                 decimal.Zero,
		}, nil
	}

	// 3. Hitung Laba/Rugi Bersih: selisih debit penutup (pendapatan) - kredit penutup (beban)
	netIncome := totalClosingDebit.Sub(totalClosingCredit).Round(2)
	if !netIncome.IsZero() {
		var rePos EntryPosition
		var reMemo string
		reAmt := netIncome.Abs()
		if netIncome.IsPositive() {
			rePos = EntryPositionCredit
			reMemo = fmt.Sprintf("Pemindahan Laba Bersih tahun buku %d ke Laba Ditahan", req.Year)
		} else {
			rePos = EntryPositionDebit
			reMemo = fmt.Sprintf("Pemindahan Rugi Bersih tahun buku %d ke Laba Ditahan", req.Year)
		}
		lines = append(lines, &JournalEntryLine{
			ID:             uuid.NewV7().String(),
			JournalEntryID: entryID,
			LineNumber:     lineNo,
			AccountID:      reAcc.ID,
			AccountCode:    reAcc.Code,
			AccountName:    reAcc.Name,
			EntryPosition:  rePos,
			Amount:         reAmt,
			Memo:           &reMemo,
			CreatedAt:      now,
		})
	}

	// 4. Generate nomor voucher penutup CLS/YYYY13/00001
	entryNumber, err := a.journalRepo.GenerateNextEntryNumber(ctx, JournalTypeClosing, req.ClosingPeriodKey)
	if err != nil {
		return nil, err
	}

	refNum := fmt.Sprintf("CLOSE-FY-%d", req.Year)
	actor := req.Actor
	if actor == "" {
		actor = "SYSTEM"
	}
	closingDate := time.Date(req.Year, time.December, 31, 0, 0, 0, 0, time.UTC)

	closingEntry := &JournalEntry{
		ID:              entryID,
		EntryNumber:     entryNumber,
		EntryDate:       closingDate,
		FiscalPeriodID:  req.ClosingPeriodID,
		FiscalPeriod:    req.ClosingPeriodKey,
		EntryType:       JournalTypeClosing,
		Status:          JournalStatusPosted,
		Description:     fmt.Sprintf("Jurnal Penutup Akhir Tahun Buku %d", req.Year),
		ReferenceNumber: &refNum,
		PostedAt:        &now,
		PostedBy:        &actor,
		CreatedAt:       now,
		UpdatedAt:       now,
		CreatedBy:       actor,
		UpdatedBy:       actor,
		Lines:           lines,
	}

	if err := closingEntry.Validate(); err != nil {
		return nil, err
	}

	if err := a.journalRepo.CreatePostedEntry(ctx, closingEntry); err != nil {
		return nil, err
	}

	if a.auditWriter != nil {
		actorInfo := audit.ResolveActor(ctx, actor)
		if err := a.auditWriter.Write(ctx, audit.AuditEntry{
			ActorID:       actorInfo.ActorID,
			ActorUsername: actorInfo.ActorUsername,
			ActorRole:     actorInfo.ActorRole,
			Action:        "JOURNAL_CLOSING_POST",
			ResourceType:  "JOURNAL_ENTRY",
			ResourceID:    closingEntry.ID,
			After:         ToJournalResponse(closingEntry),
			CorrelationID: actorInfo.CorrelationID,
			Timestamp:     now,
		}); err != nil {
			return nil, err
		}
	}

	return &fiscalperiod.YearEndClosingResult{
		ClosingJournalID:          &closingEntry.ID,
		RetainedEarningsAccountID: reAcc.ID,
		NetIncome:                 netIncome,
	}, nil
}
