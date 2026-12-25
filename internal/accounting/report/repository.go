package report

import (
	"context"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/enums"

	"gorm.io/gorm"
)

// ReportRepository mendefinisikan port kueri agregasi database yang bersifat read-only.
type ReportRepository interface {
	// GetAccountsByTypes mengambil metadata bagan akun (termasuk yang non-aktif selama belum soft-delete) untuk rollup hierarki.
	GetAccountsByTypes(ctx context.Context, types []enums.AccountType) ([]AccountMetaRow, error)

	// GetAccountBalancesByTypes mengambil agregasi saldo kumulatif per akun untuk tipe-tipe akun tertentu.
	GetAccountBalancesByTypes(ctx context.Context, types []string, asOfDate *time.Time, fiscalPeriod *string, departmentID *string) ([]AccountBalanceRow, error)

	// GetPeriodBalancesByTypes mengambil agregasi mutasi periode per akun dengan opsi mengecualikan jurnal penutup (CLOSING).
	GetPeriodBalancesByTypes(ctx context.Context, types []string, startDate, endDate *time.Time, fiscalPeriod *string, excludeClosing bool, departmentID *string) ([]AccountBalanceRow, error)

	// GetClosingEquityTransfers mengambil mutasi jurnal penutup (CLOSING) pada akun ekuitas di periode berjalan.
	GetClosingEquityTransfers(ctx context.Context, startDate, endDate *time.Time, fiscalPeriod *string) ([]AccountBalanceRow, error)

	// GetCashVoucherLines mengambil seluruh baris pada jurnal non-closing yang menyentuh minimal satu akun treasury.
	GetCashVoucherLines(ctx context.Context, startDate, endDate *time.Time, fiscalPeriod *string, departmentID *string) ([]CashVoucherLineRow, error)

	// GetTreasuryBalances mengambil agregasi mutasi akun treasury (is_treasury_account = true) sampai tanggal cut-off.
	GetTreasuryBalances(ctx context.Context, asOfDate *time.Time, exclusive bool) ([]AccountBalanceRow, error)
}

type repository struct {
	db *gorm.DB
}

// NewRepository menginisialisasi implementasi GORM untuk ReportRepository.
func NewRepository(db *gorm.DB) ReportRepository {
	return &repository{db: db}
}

func (r *repository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func (r *repository) GetAccountsByTypes(ctx context.Context, types []enums.AccountType) ([]AccountMetaRow, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	query := r.conn(ctx).
		Table("chart_of_accounts").
		Select(`
			id,
			parent_id,
			parent_code,
			code,
			name,
			type,
			position,
			report_category,
			cash_flow_activity,
			account_level,
			is_postable,
			is_treasury_account,
			currency
		`).
		Where("site_id = ? AND deleted_at IS NULL", siteID)

	if len(types) > 0 {
		query = query.Where("type IN ?", types)
	}

	var rows []AccountMetaRow
	if err := query.Order("code ASC").Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *repository) GetAccountBalancesByTypes(ctx context.Context, types []string, asOfDate *time.Time, fiscalPeriod *string, departmentID *string) ([]AccountBalanceRow, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	// Invariant Storno Reversal: jurnal yang dibatalkan berstatus 'REVERSED' tetap memiliki
	// voucher pembalik berstatus 'POSTED'. Keduanya wajib diikutsertakan agar saling menolkan
	// dan tidak menimbulkan saldo hantu negatif.
	query := r.conn(ctx).
		Table("journal_entry_lines l").
		Select(`
			c.id AS account_id,
			c.code AS account_code,
			c.name AS account_name,
			c.type AS account_type,
			c.position AS position,
			c.report_category AS report_category,
			c.cash_flow_activity AS cash_flow_activity,
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit
		`).
		Joins("JOIN journal_entries j ON j.id = l.journal_entry_id").
		Joins("JOIN chart_of_accounts c ON c.id = l.account_id").
		Where("j.site_id = ? AND c.site_id = ? AND j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL AND c.deleted_at IS NULL", siteID, siteID)

	if len(types) > 0 {
		query = query.Where("c.type IN ?", types)
	}
	if asOfDate != nil {
		query = query.Where("j.entry_date <= ?", asOfDate.Format("2006-01-02"))
	}
	if fiscalPeriod != nil && *fiscalPeriod != "" {
		query = query.Where("j.fiscal_period = ?", *fiscalPeriod)
	}
	if departmentID != nil && *departmentID != "" {
		query = query.Where("l.department_id = ?", *departmentID)
	}

	query = query.Group("c.id, c.code, c.name, c.type, c.position, c.report_category, c.cash_flow_activity").Order("c.code ASC")

	var rows []AccountBalanceRow
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *repository) GetPeriodBalancesByTypes(ctx context.Context, types []string, startDate, endDate *time.Time, fiscalPeriod *string, excludeClosing bool, departmentID *string) ([]AccountBalanceRow, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	// Invariant Storno Reversal: sertakan 'POSTED' dan 'REVERSED' agar jurnal pembalik saling menihilkan.
	query := r.conn(ctx).
		Table("journal_entry_lines l").
		Select(`
			c.id AS account_id,
			c.code AS account_code,
			c.name AS account_name,
			c.type AS account_type,
			c.position AS position,
			c.report_category AS report_category,
			c.cash_flow_activity AS cash_flow_activity,
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit
		`).
		Joins("JOIN journal_entries j ON j.id = l.journal_entry_id").
		Joins("JOIN chart_of_accounts c ON c.id = l.account_id").
		Where("j.site_id = ? AND c.site_id = ? AND j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL AND c.deleted_at IS NULL", siteID, siteID)

	if excludeClosing {
		query = query.Where("j.entry_type <> ?", "CLOSING")
	}
	if len(types) > 0 {
		query = query.Where("c.type IN ?", types)
	}
	if startDate != nil {
		query = query.Where("j.entry_date >= ?", startDate.Format("2006-01-02"))
	}
	if endDate != nil {
		query = query.Where("j.entry_date <= ?", endDate.Format("2006-01-02"))
	}
	if fiscalPeriod != nil && *fiscalPeriod != "" {
		query = query.Where("j.fiscal_period = ?", *fiscalPeriod)
	}
	if departmentID != nil && *departmentID != "" {
		query = query.Where("l.department_id = ?", *departmentID)
	}

	query = query.Group("c.id, c.code, c.name, c.type, c.position, c.report_category, c.cash_flow_activity").Order("c.code ASC")

	var rows []AccountBalanceRow
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *repository) GetClosingEquityTransfers(ctx context.Context, startDate, endDate *time.Time, fiscalPeriod *string) ([]AccountBalanceRow, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	query := r.conn(ctx).
		Table("journal_entry_lines l").
		Select(`
			c.id AS account_id,
			c.code AS account_code,
			c.name AS account_name,
			c.type AS account_type,
			c.position AS position,
			c.report_category AS report_category,
			c.cash_flow_activity AS cash_flow_activity,
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit
		`).
		Joins("JOIN journal_entries j ON j.id = l.journal_entry_id").
		Joins("JOIN chart_of_accounts c ON c.id = l.account_id").
		Where("j.site_id = ? AND c.site_id = ? AND j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL AND c.deleted_at IS NULL", siteID, siteID).
		Where("j.entry_type = ? AND c.type = ?", "CLOSING", string(enums.AccountTypeEquity))

	if startDate != nil {
		query = query.Where("j.entry_date >= ?", startDate.Format("2006-01-02"))
	}
	if endDate != nil {
		query = query.Where("j.entry_date <= ?", endDate.Format("2006-01-02"))
	}
	if fiscalPeriod != nil && *fiscalPeriod != "" {
		query = query.Where("j.fiscal_period = ?", *fiscalPeriod)
	}

	query = query.Group("c.id, c.code, c.name, c.type, c.position, c.report_category, c.cash_flow_activity").Order("c.code ASC")

	var rows []AccountBalanceRow
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *repository) GetCashVoucherLines(ctx context.Context, startDate, endDate *time.Time, fiscalPeriod *string, departmentID *string) ([]CashVoucherLineRow, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	query := r.conn(ctx).
		Table("journal_entry_lines l").
		Select(`
			j.id AS journal_entry_id,
			c.id AS account_id,
			c.code AS account_code,
			c.name AS account_name,
			c.type AS account_type,
			c.position AS position,
			c.report_category AS report_category,
			c.cash_flow_activity AS cash_flow_activity,
			c.is_treasury_account AS is_treasury_account,
			l.entry_position AS entry_position,
			l.amount AS amount
		`).
		Joins("JOIN journal_entries j ON j.id = l.journal_entry_id").
		Joins("JOIN chart_of_accounts c ON c.id = l.account_id").
		Where("j.site_id = ? AND c.site_id = ? AND j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL AND c.deleted_at IS NULL", siteID, siteID).
		Where("j.entry_type <> ?", "CLOSING").
		Where(`EXISTS (
			SELECT 1
			FROM journal_entry_lines tl
			JOIN chart_of_accounts tc ON tc.id = tl.account_id
			WHERE tl.journal_entry_id = j.id
			  AND tc.site_id = ?
			  AND tc.is_treasury_account = true
			  AND tc.deleted_at IS NULL
		)`, siteID)

	if startDate != nil {
		query = query.Where("j.entry_date >= ?", startDate.Format("2006-01-02"))
	}
	if endDate != nil {
		query = query.Where("j.entry_date <= ?", endDate.Format("2006-01-02"))
	}
	if fiscalPeriod != nil && *fiscalPeriod != "" {
		query = query.Where("j.fiscal_period = ?", *fiscalPeriod)
	}
	if departmentID != nil && *departmentID != "" {
		query = query.Where("l.department_id = ?", *departmentID)
	}

	query = query.Order("j.id ASC, l.line_number ASC")

	var rows []CashVoucherLineRow
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *repository) GetTreasuryBalances(ctx context.Context, asOfDate *time.Time, exclusive bool) ([]AccountBalanceRow, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	// Invariant Storno Reversal: sertakan 'POSTED' dan 'REVERSED' agar jurnal pembalik saling menihilkan.
	query := r.conn(ctx).
		Table("journal_entry_lines l").
		Select(`
			c.id AS account_id,
			c.code AS account_code,
			c.name AS account_name,
			c.type AS account_type,
			c.position AS position,
			c.report_category AS report_category,
			c.cash_flow_activity AS cash_flow_activity,
			COALESCE(SUM(CASE WHEN l.entry_position = 'DEBIT' THEN l.amount ELSE 0 END), 0) AS total_debit,
			COALESCE(SUM(CASE WHEN l.entry_position = 'CREDIT' THEN l.amount ELSE 0 END), 0) AS total_credit
		`).
		Joins("JOIN journal_entries j ON j.id = l.journal_entry_id").
		Joins("JOIN chart_of_accounts c ON c.id = l.account_id").
		Where("j.site_id = ? AND c.site_id = ? AND j.status IN ('POSTED', 'REVERSED') AND j.deleted_at IS NULL AND c.deleted_at IS NULL", siteID, siteID).
		Where("c.is_treasury_account = true")

	if asOfDate != nil {
		dateStr := asOfDate.Format("2006-01-02")
		if exclusive {
			query = query.Where("j.entry_date < ?", dateStr)
		} else {
			query = query.Where("j.entry_date <= ?", dateStr)
		}
	}

	query = query.Group("c.id, c.code, c.name, c.type, c.position, c.report_category, c.cash_flow_activity").Order("c.code ASC")

	var rows []AccountBalanceRow
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
