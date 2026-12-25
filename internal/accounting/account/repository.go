package account

import (
	"context"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository adalah port database persistence untuk bagan akun (Chart of Accounts)
type Repository interface {
	Create(ctx context.Context, acc *ChartOfAccount) error
	CreateWithParentUpdate(ctx context.Context, acc *ChartOfAccount, parentID string) error
	Update(ctx context.Context, acc *ChartOfAccount) error
	Delete(ctx context.Context, id, deletedBy string) error
	DeleteWithParentCheck(ctx context.Context, id string, parentID *string, deletedBy string) error
	FindByID(ctx context.Context, id string) (*ChartOfAccount, error)
	FindByCode(ctx context.Context, code string) (*ChartOfAccount, error)
	FindByCodes(ctx context.Context, codes []string) ([]ChartOfAccount, error)
	FindAll(ctx context.Context, params AccountListParams) ([]ChartOfAccount, int64, error)
	FindAllRaw(ctx context.Context, activeOnly bool) ([]ChartOfAccount, error)
	FindChildrenCount(ctx context.Context, parentID string) (int64, error)
	IsCodeUsedInTariff(ctx context.Context, code string) (bool, error)
	IsAccountUsedInJournal(ctx context.Context, accountID string) (bool, error)
	FindRetainedEarningsAccount(ctx context.Context) (*ChartOfAccount, error)
	SetPostable(ctx context.Context, id string, isPostable bool) error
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

func (r *repository) Create(ctx context.Context, acc *ChartOfAccount) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	acc.SiteID = siteID
	return r.conn(ctx).Select("*").Create(acc).Error
}

func (r *repository) CreateWithParentUpdate(ctx context.Context, acc *ChartOfAccount, parentID string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	acc.SiteID = siteID
	run := func(tx *gorm.DB) error {
		// 1. Lock akun induk agar aman dari konkurensi
		var parent ChartOfAccount
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND site_id = ? AND deleted_at IS NULL", parentID, siteID).
			First(&parent).Error; err != nil {
			return err
		}

		// 2. Pastikan induk bukan akun perbendaharaan (kas/bank) dan belum pernah dijurnal
		if parent.IsTreasuryAccount {
			return ErrCannotAddChildToTreasuryAccount
		}
		var journalCount int64
		if err := tx.Table("journal_entry_lines l").
			Joins("JOIN journal_entries j ON j.id = l.journal_entry_id").
			Where("l.account_id = ? AND j.site_id = ? AND j.deleted_at IS NULL", parentID, siteID).
			Count(&journalCount).Error; err != nil {
			return err
		}
		if journalCount > 0 {
			return ErrCannotAddChildToPostedAccount
		}

		// 3. Simpan akun anak baru
		if err := tx.Select("*").Create(acc).Error; err != nil {
			return err
		}

		// 4. Ubah akun induk menjadi non-postable (is_postable = false)
		if err := tx.Table("chart_of_accounts").
			Where("id = ? AND site_id = ? AND deleted_at IS NULL", parentID, siteID).
			Updates(map[string]any{
				"is_postable": false,
				"updated_at":  time.Now().UTC(),
			}).Error; err != nil {
			return err
		}

		return nil
	}

	if tx := database.GetTxFromContext(ctx); tx != nil {
		return run(tx.WithContext(ctx))
	}
	return r.db.WithContext(ctx).Transaction(run)
}

func (r *repository) Update(ctx context.Context, acc *ChartOfAccount) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	res := r.conn(ctx).
		Model(&ChartOfAccount{}).
		Where("id = ? AND site_id = ? AND deleted_at IS NULL", acc.ID, siteID).
		Select(
			"Name",
			"Description",
			"Position",
			"ReportCategory",
			"CashFlowActivity",
			"IsTreasuryAccount",
			"IsControlAccount",
			"BankName",
			"BankAccountNumber",
			"Currency",
			"IsActive",
			"UpdatedBy",
			"UpdatedAt",
		).
		Updates(acc)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	acc.SiteID = siteID
	return nil
}

func (r *repository) Delete(ctx context.Context, id, deletedBy string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Table("chart_of_accounts").
		Where("id = ? AND site_id = ? AND deleted_at IS NULL", id, siteID).
		Updates(map[string]any{
			"deleted_at": time.Now().UTC(),
			"deleted_by": deletedBy,
		}).Error
}

func (r *repository) DeleteWithParentCheck(ctx context.Context, id string, parentID *string, deletedBy string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	run := func(tx *gorm.DB) error {
		// 0. Lock baris akun yang akan dihapus
		var target ChartOfAccount
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND site_id = ? AND deleted_at IS NULL", id, siteID).
			First(&target).Error; err != nil {
			return err
		}
		if target.AccountLevel <= 1 {
			return ErrCannotDeleteLevelOneAccount
		}

		// 1. Validasi atomik: pastikan tidak ada anak aktif
		var activeChildren int64
		if err := tx.Table("chart_of_accounts").
			Where("parent_id = ? AND site_id = ? AND deleted_at IS NULL", id, siteID).
			Count(&activeChildren).Error; err != nil {
			return err
		}
		if activeChildren > 0 {
			return ErrCannotDeleteAccountWithChildren
		}

		// 2. Validasi atomik: pastikan akun belum pernah dipakai di jurnal
		var journalCount int64
		if err := tx.Table("journal_entry_lines l").
			Joins("JOIN journal_entries j ON j.id = l.journal_entry_id").
			Where("l.account_id = ? AND j.site_id = ? AND j.deleted_at IS NULL", id, siteID).
			Count(&journalCount).Error; err != nil {
			return err
		}
		if journalCount > 0 {
			return ErrCannotDeleteAccountInUse
		}

		// 3. Soft delete akun terkait
		if err := tx.Table("chart_of_accounts").
			Where("id = ? AND site_id = ? AND deleted_at IS NULL", id, siteID).
			Updates(map[string]any{
				"deleted_at": time.Now().UTC(),
				"deleted_by": deletedBy,
			}).Error; err != nil {
			return err
		}

		// 4. Jika akun memiliki induk, periksa apakah induk masih memiliki anak aktif lain
		if parentID != nil && *parentID != "" {
			var count int64
			err := tx.Table("chart_of_accounts").
				Where("parent_id = ? AND site_id = ? AND deleted_at IS NULL", *parentID, siteID).
				Count(&count).Error
			if err != nil {
				return err
			}

			// Jika tidak ada lagi anak aktif, kembalikan induk menjadi postable HANYA jika bukan Level 1 (root header)
			if count == 0 {
				if err := tx.Table("chart_of_accounts").
					Where("id = ? AND site_id = ? AND deleted_at IS NULL AND account_level > 1", *parentID, siteID).
					Updates(map[string]any{
						"is_postable": true,
						"updated_at":  time.Now().UTC(),
					}).Error; err != nil {
					return err
				}
			}
		}

		return nil
	}

	if tx := database.GetTxFromContext(ctx); tx != nil {
		return run(tx.WithContext(ctx))
	}
	return r.db.WithContext(ctx).Transaction(run)
}

func (r *repository) FindByID(ctx context.Context, id string) (*ChartOfAccount, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var acc ChartOfAccount
	err = r.conn(ctx).
		Where("id = ? AND site_id = ? AND deleted_at IS NULL", id, siteID).
		First(&acc).Error
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

func (r *repository) FindByCode(ctx context.Context, code string) (*ChartOfAccount, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var acc ChartOfAccount
	err = r.conn(ctx).
		Where("code = ? AND site_id = ? AND deleted_at IS NULL", code, siteID).
		First(&acc).Error
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

func (r *repository) FindByCodes(ctx context.Context, codes []string) ([]ChartOfAccount, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var accounts []ChartOfAccount
	err = r.conn(ctx).
		Where("code IN ? AND site_id = ? AND deleted_at IS NULL", codes, siteID).
		Find(&accounts).Error
	if err != nil {
		return nil, err
	}
	return accounts, nil
}

func (r *repository) FindAll(ctx context.Context, params AccountListParams) ([]ChartOfAccount, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var accounts []ChartOfAccount
	var total int64

	query := r.conn(ctx).
		Table("chart_of_accounts").
		Where("site_id = ? AND deleted_at IS NULL", siteID)

	if params.Search != "" {
		s := "%" + strings.ToLower(params.Search) + "%"
		query = query.Where("(LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(description) LIKE ?)", s, s, s)
	}
	if params.Type != nil && *params.Type != "" {
		query = query.Where("type = ?", *params.Type)
	}
	if params.Position != nil && *params.Position != "" {
		query = query.Where("position = ?", *params.Position)
	}
	if params.ParentID != nil {
		if *params.ParentID == "" {
			query = query.Where("parent_id IS NULL")
		} else {
			query = query.Where("parent_id = ?", *params.ParentID)
		}
	}
	if params.IsPostable != nil {
		query = query.Where("is_postable = ?", *params.IsPostable)
	}
	if params.IsTreasury != nil {
		query = query.Where("is_treasury_account = ?", *params.IsTreasury)
	}
	if params.IsActive != nil {
		query = query.Where("is_active = ?", *params.IsActive)
	}
	if params.Level != nil {
		query = query.Where("account_level = ?", *params.Level)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if params.Limit <= 0 {
		params.Limit = 20
	}
	if params.Page <= 0 {
		params.Page = 1
	}
	offset := (params.Page - 1) * params.Limit

	err = query.Order("code ASC").
		Limit(params.Limit).
		Offset(offset).
		Find(&accounts).Error

	return accounts, total, err
}

func (r *repository) FindAllRaw(ctx context.Context, activeOnly bool) ([]ChartOfAccount, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var accounts []ChartOfAccount
	query := r.conn(ctx).
		Table("chart_of_accounts").
		Where("site_id = ? AND deleted_at IS NULL", siteID)

	if activeOnly {
		query = query.Where("is_active = true")
	}

	err = query.Order("account_level ASC, code ASC").Find(&accounts).Error
	return accounts, err
}

func (r *repository) FindChildrenCount(ctx context.Context, parentID string) (int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return 0, err
	}
	var count int64
	err = r.conn(ctx).
		Table("chart_of_accounts").
		Where("parent_id = ? AND site_id = ? AND deleted_at IS NULL", parentID, siteID).
		Count(&count).Error
	return count, err
}

func (r *repository) IsCodeUsedInTariff(ctx context.Context, code string) (bool, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return false, err
	}
	// 1. Cek di master komponen tarif
	var compCount int64
	err = r.conn(ctx).
		Table("tariff_components").
		Where("site_id = ? AND default_coa_code = ? AND deleted_at IS NULL", siteID, code).
		Count(&compCount).Error
	if err != nil {
		return false, err
	}
	if compCount > 0 {
		return true, nil
	}

	// 2. Cek di rincian komponen buku tarif
	var planCompCount int64
	err = r.conn(ctx).
		Table("tariff_price_plan_item_components tppic").
		Joins("JOIN tariff_price_plan_items tppi ON tppi.id = tppic.plan_item_id AND tppi.deleted_at IS NULL").
		Joins("JOIN tariff_price_plans tpp ON tpp.id = tppi.price_plan_id AND tpp.deleted_at IS NULL").
		Where("tpp.site_id = ? AND tppic.coa_code = ?", siteID, code).
		Count(&planCompCount).Error
	if err != nil {
		return false, err
	}
	if planCompCount > 0 {
		return true, nil
	}

	return false, nil
}

func (r *repository) IsAccountUsedInJournal(ctx context.Context, accountID string) (bool, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return false, err
	}
	var count int64
	err = r.conn(ctx).
		Table("journal_entry_lines l").
		Joins("JOIN journal_entries j ON j.id = l.journal_entry_id").
		Where("l.account_id = ? AND j.site_id = ? AND j.deleted_at IS NULL", accountID, siteID).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *repository) FindRetainedEarningsAccount(ctx context.Context) (*ChartOfAccount, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var acc ChartOfAccount
	err = r.conn(ctx).
		Where("site_id = ? AND deleted_at IS NULL AND is_active = true AND is_postable = true AND type = 'EQUITY' AND (report_category = 'RETAINED_EARNINGS' OR code = '3200')", siteID).
		Order("CASE WHEN report_category = 'RETAINED_EARNINGS' THEN 0 ELSE 1 END, code ASC").
		First(&acc).Error
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

func (r *repository) SetPostable(ctx context.Context, id string, isPostable bool) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Table("chart_of_accounts").
		Where("id = ? AND site_id = ? AND deleted_at IS NULL", id, siteID).
		Updates(map[string]any{
			"is_postable": isPostable,
			"updated_at":  time.Now().UTC(),
		}).Error
}
