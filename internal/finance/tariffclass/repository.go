package tariffclass

import (
	"context"
	"strings"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
)

type ListParams struct {
	Page     int
	Limit    int
	Search   string
	IsActive *bool
}

type Repository interface {
	Create(ctx context.Context, tc *TariffClass) (*TariffClass, error)
	Update(ctx context.Context, tc *TariffClass) (*TariffClass, error)
	Delete(ctx context.Context, id string, deletedBy string) error
	FindByID(ctx context.Context, id string) (*TariffClass, error)
	FindByCode(ctx context.Context, code string) (*TariffClass, error)
	FindAll(ctx context.Context, params ListParams) ([]TariffClass, int64, error)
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

func (r *repository) Create(ctx context.Context, tc *TariffClass) (*TariffClass, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	tc.SiteID = siteID
	if err := r.conn(ctx).Create(tc).Error; err != nil {
		return nil, err
	}
	return tc, nil
}

func (r *repository) Update(ctx context.Context, tc *TariffClass) (*TariffClass, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	res := r.conn(ctx).Model(&TariffClass{}).
		Where("id = ? AND site_id = ?", tc.ID, siteID).
		Select("code", "name", "is_active", "description", "updated_by", "updated_at").
		Updates(tc)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	tc.SiteID = siteID
	return tc, nil
}

func (r *repository) Delete(ctx context.Context, id string, deletedBy string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	run := func(tx *gorm.DB) error {
		res := tx.Model(&TariffClass{}).Where("id = ? AND site_id = ?", id, siteID).Update("deleted_by", deletedBy)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Where("id = ? AND site_id = ?", id, siteID).Delete(&TariffClass{}).Error
	}
	if tx := database.GetTxFromContext(ctx); tx != nil {
		return run(tx.WithContext(ctx))
	}
	return r.db.WithContext(ctx).Transaction(run)
}

func (r *repository) FindByID(ctx context.Context, id string) (*TariffClass, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var tc TariffClass
	err = r.conn(ctx).First(&tc, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		return nil, err
	}
	return &tc, nil
}

func (r *repository) FindByCode(ctx context.Context, code string) (*TariffClass, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var tc TariffClass
	err = r.conn(ctx).First(&tc, "code = ? AND site_id = ?", code, siteID).Error
	if err != nil {
		return nil, err
	}
	return &tc, nil
}

func (r *repository) FindAll(ctx context.Context, params ListParams) ([]TariffClass, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var classes []TariffClass
	var count int64

	query := r.conn(ctx).Model(&TariffClass{}).Where("site_id = ?", siteID)

	if params.IsActive != nil {
		query = query.Where("is_active = ?", *params.IsActive)
	}

	if params.Search != "" {
		searchTerm := "%" + strings.ToLower(strings.TrimSpace(params.Search)) + "%"
		query = query.Where(
			"(LOWER(code) LIKE ? OR LOWER(name) LIKE ?)",
			searchTerm, searchTerm,
		)
	}

	if err := query.Count(&count).Error; err != nil {
		return nil, 0, err
	}

	if params.Page <= 0 {
		params.Page = 1
	}
	if params.Limit <= 0 {
		params.Limit = 10
	}
	offset := (params.Page - 1) * params.Limit

	err = query.Order("created_at DESC").Limit(params.Limit).Offset(offset).Find(&classes).Error
	if err != nil {
		return nil, 0, err
	}

	return classes, count, nil
}
