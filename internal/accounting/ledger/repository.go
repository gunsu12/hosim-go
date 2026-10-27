package ledger

import (
	"context"
	"errors"
	"time"

	"hosim-go/internal/accounting/account"

	"gorm.io/gorm"
)

var (
	ErrAccountNotFound = errors.New("akun tidak ditemukan")
)

type RawLedgerLine struct {
	LineID          string    `gorm:"column:line_id"`
	JournalEntryID  string    `gorm:"column:journal_entry_id"`
	EntryNumber     string    `gorm:"column:entry_number"`
	EntryDate       time.Time `gorm:"column:entry_date"`
	FiscalPeriod    string    `gorm:"column:fiscal_period"`
	Description     string    `gorm:"column:description"`
	ReferenceNumber *string   `gorm:"column:reference_number"`
	EntryPosition   string    `gorm:"column:entry_position"`
	Amount          float64   `gorm:"column:amount"`
	Memo            *string   `gorm:"column:memo"`
	CreatedAt       time.Time `gorm:"column:created_at"`
}

type AccountAggregate struct {
	AccountID   string  `gorm:"column:account_id"`
	TotalDebit  float64 `gorm:"column:total_debit"`
	TotalCredit float64 `gorm:"column:total_credit"`
}

type Repository interface {
	FindAccountByIDOrCode(ctx context.Context, idOrCode string) (*account.ChartOfAccount, error)
	GetOpeningBalance(ctx context.Context, accountID string, beforeDate time.Time) (debit float64, credit float64, err error)
	GetLedgerLines(ctx context.Context, accountID string, params LedgerFilterParams) ([]RawLedgerLine, error)
	GetAllAccounts(ctx context.Context) ([]account.ChartOfAccount, error)
	GetAggregates(ctx context.Context, params LedgerFilterParams) ([]AccountAggregate, error)
	GetOpeningAggregates(ctx context.Context, beforeDate time.Time) ([]AccountAggregate, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) FindAccountByIDOrCode(ctx context.Context, idOrCode string) (*account.ChartOfAccount, error) {
	var acc account.ChartOfAccount
	err := r.db.WithContext(ctx).
		Where("id = ? OR code = ?", idOrCode, idOrCode).
		First(&acc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAccountNotFound
		}
		return nil, err
	}
	return &acc, nil
}

func (r *repository) GetOpeningBalance(ctx context.Context, accountID string, beforeDate time.Time) (float64, float64, error) {
	var result struct {
		TotalDebit  float64 `gorm:"column:total_debit"`
		TotalCredit float64 `gorm:"column:total_credit"`
	}

	query := `
		SELECT 
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit
		FROM journal_entry_lines l
		JOIN journal_entries j ON l.journal_entry_id = j.id
		WHERE l.account_id = ? 
		  AND j.status IN ('POSTED', 'REVERSED') 
		  AND j.deleted_at IS NULL
		  AND j.entry_date < ?
	`
	err := r.db.WithContext(ctx).Raw(query, accountID, beforeDate.Format("2006-01-02")).Scan(&result).Error
	return result.TotalDebit, result.TotalCredit, err
}

func (r *repository) GetLedgerLines(ctx context.Context, accountID string, params LedgerFilterParams) ([]RawLedgerLine, error) {
	query := r.db.WithContext(ctx).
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
		`).
		Joins("JOIN journal_entries j ON l.journal_entry_id = j.id").
		Where("l.account_id = ? AND j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL", accountID)

	if params.StartDate != nil {
		query = query.Where("j.entry_date >= ?", params.StartDate.Format("2006-01-02"))
	}
	if params.EndDate != nil {
		query = query.Where("j.entry_date <= ?", params.EndDate.Format("2006-01-02"))
	}
	if params.FiscalPeriod != nil && *params.FiscalPeriod != "" {
		query = query.Where("j.fiscal_period = ?", *params.FiscalPeriod)
	}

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

func (r *repository) GetAllAccounts(ctx context.Context) ([]account.ChartOfAccount, error) {
	var accounts []account.ChartOfAccount
	err := r.db.WithContext(ctx).
		Where("is_active = true").
		Order("code ASC").
		Find(&accounts).Error
	return accounts, err
}

func (r *repository) GetAggregates(ctx context.Context, params LedgerFilterParams) ([]AccountAggregate, error) {
	query := r.db.WithContext(ctx).
		Table("journal_entry_lines l").
		Select(`
			l.account_id,
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit
		`).
		Joins("JOIN journal_entries j ON l.journal_entry_id = j.id").
		Where("j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL")

	if params.StartDate != nil {
		query = query.Where("j.entry_date >= ?", params.StartDate.Format("2006-01-02"))
	}
	if params.EndDate != nil {
		query = query.Where("j.entry_date <= ?", params.EndDate.Format("2006-01-02"))
	}
	if params.FiscalPeriod != nil && *params.FiscalPeriod != "" {
		query = query.Where("j.fiscal_period = ?", *params.FiscalPeriod)
	}

	query = query.Group("l.account_id")

	var aggregates []AccountAggregate
	if err := query.Scan(&aggregates).Error; err != nil {
		return nil, err
	}
	return aggregates, nil
}

func (r *repository) GetOpeningAggregates(ctx context.Context, beforeDate time.Time) ([]AccountAggregate, error) {
	query := r.db.WithContext(ctx).
		Table("journal_entry_lines l").
		Select(`
			l.account_id,
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit
		`).
		Joins("JOIN journal_entries j ON l.journal_entry_id = j.id").
		Where("j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL AND j.entry_date < ?", beforeDate.Format("2006-01-02")).
		Group("l.account_id")

	var aggregates []AccountAggregate
	if err := query.Scan(&aggregates).Error; err != nil {
		return nil, err
	}
	return aggregates, nil
}
