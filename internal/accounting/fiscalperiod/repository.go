package fiscalperiod

import (
	"context"
	"errors"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func (r *repository) CreateFiscalYearWithPeriods(ctx context.Context, year *FiscalYear, periods []*FiscalPeriod) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	year.SiteID = siteID
	for _, p := range periods {
		p.SiteID = siteID
	}
	run := func(tx *gorm.DB) error {
		// 1. Simpan induk tahun buku
		if err := tx.Create(year).Error; err != nil {
			return err
		}
		// 2. Simpan periode bulanan
		if len(periods) > 0 {
			if err := tx.Create(&periods).Error; err != nil {
				return err
			}
		}
		return nil
	}
	if tx := database.GetTxFromContext(ctx); tx != nil {
		return run(tx.WithContext(ctx))
	}
	return r.db.WithContext(ctx).Transaction(run)
}

func (r *repository) CreatePeriod(ctx context.Context, period *FiscalPeriod) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	period.SiteID = siteID
	return r.conn(ctx).Create(period).Error
}

func (r *repository) FindYearByID(ctx context.Context, id string) (*FiscalYear, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var fy FiscalYear
	err = r.conn(ctx).
		Preload("Periods", func(db *gorm.DB) *gorm.DB {
			return db.Where("site_id = ?", siteID).Order("period_number ASC")
		}).
		First(&fy, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrYearNotFound
		}
		return nil, err
	}
	return &fy, nil
}

func (r *repository) FindYearByYear(ctx context.Context, year int) (*FiscalYear, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var fy FiscalYear
	err = r.conn(ctx).
		Preload("Periods", func(db *gorm.DB) *gorm.DB {
			return db.Where("site_id = ?", siteID).Order("period_number ASC")
		}).
		First(&fy, "year = ? AND site_id = ?", year, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrYearNotFound
		}
		return nil, err
	}
	return &fy, nil
}

func (r *repository) ListYears(ctx context.Context) ([]*FiscalYear, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var years []*FiscalYear
	err = r.conn(ctx).
		Preload("Periods", func(db *gorm.DB) *gorm.DB {
			return db.Where("site_id = ?", siteID).Order("period_number ASC")
		}).
		Where("site_id = ?", siteID).
		Order("year DESC").
		Find(&years).Error
	if err != nil {
		return nil, err
	}
	return years, nil
}

func (r *repository) UpdateYear(ctx context.Context, year *FiscalYear) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	run := func(tx *gorm.DB) error {
		var current FiscalYear
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, "id = ? AND site_id = ?", year.ID, siteID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrYearNotFound
			}
			return err
		}
		if current.IsClosed && !year.IsClosed {
			return ErrYearAlreadyClosed
		}
		return tx.Model(&FiscalYear{}).Where("id = ? AND site_id = ?", year.ID, siteID).Updates(map[string]any{
			"is_closed":                    year.IsClosed,
			"closed_at":                    year.ClosedAt,
			"closed_by":                    year.ClosedBy,
			"closing_journal_id":           year.ClosingJournalID,
			"retained_earnings_account_id": year.RetainedEarningsAccountID,
			"notes":                        year.Notes,
			"updated_at":                   year.UpdatedAt,
			"updated_by":                   year.UpdatedBy,
		}).Error
	}
	if tx := database.GetTxFromContext(ctx); tx != nil {
		return run(tx.WithContext(ctx))
	}
	return r.db.WithContext(ctx).Transaction(run)
}

func (r *repository) FindPeriodByID(ctx context.Context, id string) (*FiscalPeriod, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var p FiscalPeriod
	err = r.conn(ctx).First(&p, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPeriodNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *repository) FindPeriodByKey(ctx context.Context, key string) (*FiscalPeriod, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var p FiscalPeriod
	err = r.conn(ctx).First(&p, "period_key = ? AND site_id = ?", key, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPeriodNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *repository) FindPeriodByDate(ctx context.Context, date time.Time) (*FiscalPeriod, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	dateStr := date.Format("2006-01-02")
	var p FiscalPeriod
	err = r.conn(ctx).
		Where("site_id = ? AND ? BETWEEN start_date AND end_date AND is_adjustment_period = false", siteID, dateStr).
		First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPeriodNotFound
		}
		return nil, err
	}
	return &p, nil
}

func (r *repository) ListPeriodsByYearID(ctx context.Context, yearID string) ([]*FiscalPeriod, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var periods []*FiscalPeriod
	err = r.conn(ctx).
		Where("fiscal_year_id = ? AND site_id = ?", yearID, siteID).
		Order("period_number ASC").
		Find(&periods).Error
	if err != nil {
		return nil, err
	}
	return periods, nil
}

func (r *repository) ListPeriods(ctx context.Context, year *int, status *string) ([]*FiscalPeriod, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	query := r.conn(ctx).Model(&FiscalPeriod{}).Where("fiscal_periods.site_id = ?", siteID)

	if year != nil {
		query = query.Joins("JOIN fiscal_years ON fiscal_years.id = fiscal_periods.fiscal_year_id AND fiscal_years.site_id = ?", siteID).
			Where("fiscal_years.year = ?", *year)
	}

	if status != nil && *status != "" {
		query = query.Where("fiscal_periods.status = ?", *status)
	}

	var periods []*FiscalPeriod
	err = query.Order("fiscal_periods.period_key ASC").Find(&periods).Error
	if err != nil {
		return nil, err
	}
	return periods, nil
}

func (r *repository) UpdatePeriod(ctx context.Context, period *FiscalPeriod) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	run := func(tx *gorm.DB) error {
		var current FiscalPeriod
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, "id = ? AND site_id = ?", period.ID, siteID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrPeriodNotFound
			}
			return err
		}
		if current.Status == PeriodStatusClosed && period.Status != PeriodStatusClosed {
			if period.Status == PeriodStatusOpen {
				return ErrPeriodAlreadyClosed
			}
			return ErrCannotLockClosedPeriod
		}
		return tx.Model(&FiscalPeriod{}).Where("id = ? AND site_id = ?", period.ID, siteID).Updates(map[string]any{
			"status":     period.Status,
			"locked_at":  period.LockedAt,
			"locked_by":  period.LockedBy,
			"closed_at":  period.ClosedAt,
			"closed_by":  period.ClosedBy,
			"notes":      period.Notes,
			"updated_at": period.UpdatedAt,
			"updated_by": period.UpdatedBy,
		}).Error
	}
	if tx := database.GetTxFromContext(ctx); tx != nil {
		return run(tx.WithContext(ctx))
	}
	return r.db.WithContext(ctx).Transaction(run)
}
