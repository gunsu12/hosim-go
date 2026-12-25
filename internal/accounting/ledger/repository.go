package ledger

import (
	"context"
	"errors"
	"time"

	"hosim-go/internal/accounting/account"
	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var (
	ErrAccountNotFound = errors.New("akun tidak ditemukan")
)

type RawLedgerLine struct {
	LineID          string          `gorm:"column:line_id"`
	JournalEntryID  string          `gorm:"column:journal_entry_id"`
	EntryNumber     string          `gorm:"column:entry_number"`
	EntryDate       time.Time       `gorm:"column:entry_date"`
	FiscalPeriod    string          `gorm:"column:fiscal_period"`
	Description     string          `gorm:"column:description"`
	ReferenceNumber *string         `gorm:"column:reference_number"`
	EntryPosition   string          `gorm:"column:entry_position"`
	Amount          decimal.Decimal `gorm:"column:amount"`
	Memo            *string         `gorm:"column:memo"`
	CreatedAt       time.Time       `gorm:"column:created_at"`
}

type AccountAggregate struct {
	AccountID   string          `gorm:"column:account_id"`
	TotalDebit  decimal.Decimal `gorm:"column:total_debit"`
	TotalCredit decimal.Decimal `gorm:"column:total_credit"`
}

type Repository interface {
	FindAccountByIDOrCode(ctx context.Context, idOrCode string) (*account.ChartOfAccount, error)
	GetOpeningBalance(ctx context.Context, accountID string, beforeDate time.Time, departmentID *string) (debit decimal.Decimal, credit decimal.Decimal, err error)
	GetLedgerLines(ctx context.Context, accountID string, params LedgerFilterParams) ([]RawLedgerLine, error)
	GetPeriodSummary(ctx context.Context, accountID string, params LedgerFilterParams) (totalDebit decimal.Decimal, totalCredit decimal.Decimal, totalCount int64, err error)
	GetSkippedOffsetDelta(ctx context.Context, accountID string, params LedgerFilterParams) (debit decimal.Decimal, credit decimal.Decimal, err error)
	GetAllAccounts(ctx context.Context) ([]account.ChartOfAccount, error)
	GetAggregates(ctx context.Context, params LedgerFilterParams) ([]AccountAggregate, error)
	GetOpeningAggregates(ctx context.Context, beforeDate time.Time, departmentID *string) ([]AccountAggregate, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func (r *repository) FindAccountByIDOrCode(ctx context.Context, idOrCode string) (*account.ChartOfAccount, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var acc account.ChartOfAccount
	err = r.conn(ctx).
		Where("site_id = ? AND deleted_at IS NULL AND (id = ? OR code = ?)", siteID, idOrCode, idOrCode).
		First(&acc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAccountNotFound
		}
		return nil, err
	}
	return &acc, nil
}

func (r *repository) GetOpeningBalance(ctx context.Context, accountID string, beforeDate time.Time, departmentID *string) (decimal.Decimal, decimal.Decimal, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return decimal.Zero, decimal.Zero, err
	}
	var result struct {
		TotalDebit  decimal.Decimal `gorm:"column:total_debit"`
		TotalCredit decimal.Decimal `gorm:"column:total_credit"`
	}

	query := r.conn(ctx).
		Table("journal_entry_lines l").
		Select(`
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit
		`).
		Joins("JOIN journal_entries j ON l.journal_entry_id = j.id").
		Where("j.site_id = ? AND l.account_id = ? AND j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL AND j.entry_date < ?", siteID, accountID, beforeDate.Format("2006-01-02"))

	if departmentID != nil && *departmentID != "" {
		query = query.Where("l.department_id = ?", *departmentID)
	}

	err = query.Scan(&result).Error
	return result.TotalDebit, result.TotalCredit, err
}

func (r *repository) applyLedgerLineFilters(query *gorm.DB, siteID, accountID string, params LedgerFilterParams) *gorm.DB {
	query = query.
		Joins("JOIN journal_entries j ON l.journal_entry_id = j.id").
		Where("j.site_id = ? AND l.account_id = ? AND j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL", siteID, accountID)

	if params.StartDate != nil {
		query = query.Where("j.entry_date >= ?", params.StartDate.Format("2006-01-02"))
	}
	if params.EndDate != nil {
		query = query.Where("j.entry_date <= ?", params.EndDate.Format("2006-01-02"))
	}
	if params.FiscalPeriod != nil && *params.FiscalPeriod != "" {
		query = query.Where("j.fiscal_period = ?", *params.FiscalPeriod)
	}
	if params.DepartmentID != nil && *params.DepartmentID != "" {
		query = query.Where("l.department_id = ?", *params.DepartmentID)
	}
	return query
}

func (r *repository) GetLedgerLines(ctx context.Context, accountID string, params LedgerFilterParams) ([]RawLedgerLine, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	query := r.conn(ctx).
		Table("journal_entry_lines l").
		Select(`
			l.id AS line_id,
			l.journal_entry_id,
			j.entry_number,
			j.entry_date,
			j.fiscal_period,
			j.description,
			j.reference_number,
			l.entry_position,
			l.amount,
			l.memo,
			l.created_at
		`)
	query = r.applyLedgerLineFilters(query, siteID, accountID, params)

	limit := params.Limit
	if limit <= 0 || limit > 2000 {
		limit = 1000
	}
	query = query.Order("j.entry_date ASC, j.entry_number ASC, l.line_number ASC").Limit(limit)
	if params.Offset > 0 {
		query = query.Offset(params.Offset)
	}

	var lines []RawLedgerLine
	if err := query.Scan(&lines).Error; err != nil {
		return nil, err
	}
	return lines, nil
}

func (r *repository) GetPeriodSummary(ctx context.Context, accountID string, params LedgerFilterParams) (decimal.Decimal, decimal.Decimal, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return decimal.Zero, decimal.Zero, 0, err
	}
	var result struct {
		TotalDebit  decimal.Decimal `gorm:"column:total_debit"`
		TotalCredit decimal.Decimal `gorm:"column:total_credit"`
		TotalCount  int64           `gorm:"column:total_count"`
	}

	query := r.conn(ctx).
		Table("journal_entry_lines l").
		Select(`
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit,
			COUNT(*) AS total_count
		`)
	query = r.applyLedgerLineFilters(query, siteID, accountID, params)

	err = query.Scan(&result).Error
	return result.TotalDebit, result.TotalCredit, result.TotalCount, err
}

func (r *repository) GetSkippedOffsetDelta(ctx context.Context, accountID string, params LedgerFilterParams) (decimal.Decimal, decimal.Decimal, error) {
	if params.Offset <= 0 {
		return decimal.Zero, decimal.Zero, nil
	}
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return decimal.Zero, decimal.Zero, err
	}

	subQuery := r.conn(ctx).
		Table("journal_entry_lines l").
		Select("l.entry_position, l.amount")
	subQuery = r.applyLedgerLineFilters(subQuery, siteID, accountID, params)
	subQuery = subQuery.Order("j.entry_date ASC, j.entry_number ASC, l.line_number ASC").Limit(params.Offset)

	var result struct {
		TotalDebit  decimal.Decimal `gorm:"column:total_debit"`
		TotalCredit decimal.Decimal `gorm:"column:total_credit"`
	}
	err = r.conn(ctx).
		Table("(?) AS skipped", subQuery).
		Select(`
			COALESCE(SUM(CASE WHEN entry_position = 'DEBIT' THEN amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN entry_position = 'CREDIT' THEN amount ELSE 0 END), 0) AS total_credit
		`).
		Scan(&result).Error
	return result.TotalDebit, result.TotalCredit, err
}

func (r *repository) GetAllAccounts(ctx context.Context) ([]account.ChartOfAccount, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var accounts []account.ChartOfAccount
	// Sertakan seluruh akun yang belum dihapus (termasuk non-aktif) agar saldo historis tidak hilang dari Neraca Saldo
	err = r.conn(ctx).
		Where("site_id = ? AND deleted_at IS NULL", siteID).
		Order("code ASC").
		Find(&accounts).Error
	return accounts, err
}

func (r *repository) GetAggregates(ctx context.Context, params LedgerFilterParams) ([]AccountAggregate, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	query := r.conn(ctx).
		Table("journal_entry_lines l").
		Select(`
			l.account_id,
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit
		`).
		Joins("JOIN journal_entries j ON l.journal_entry_id = j.id").
		Where("j.site_id = ? AND j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL", siteID)

	if params.StartDate != nil {
		query = query.Where("j.entry_date >= ?", params.StartDate.Format("2006-01-02"))
	}
	if params.EndDate != nil {
		query = query.Where("j.entry_date <= ?", params.EndDate.Format("2006-01-02"))
	}
	if params.FiscalPeriod != nil && *params.FiscalPeriod != "" {
		query = query.Where("j.fiscal_period = ?", *params.FiscalPeriod)
	}
	if params.DepartmentID != nil && *params.DepartmentID != "" {
		query = query.Where("l.department_id = ?", *params.DepartmentID)
	}

	query = query.Group("l.account_id")

	var aggregates []AccountAggregate
	if err := query.Scan(&aggregates).Error; err != nil {
		return nil, err
	}
	return aggregates, nil
}

func (r *repository) GetOpeningAggregates(ctx context.Context, beforeDate time.Time, departmentID *string) ([]AccountAggregate, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	query := r.conn(ctx).
		Table("journal_entry_lines l").
		Select(`
			l.account_id,
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit
		`).
		Joins("JOIN journal_entries j ON l.journal_entry_id = j.id").
		Where("j.site_id = ? AND j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL AND j.entry_date < ?", siteID, beforeDate.Format("2006-01-02"))

	if departmentID != nil && *departmentID != "" {
		query = query.Where("l.department_id = ?", *departmentID)
	}

	query = query.Group("l.account_id")

	var aggregates []AccountAggregate
	if err := query.Scan(&aggregates).Error; err != nil {
		return nil, err
	}
	return aggregates, nil
}
