package tariffcomponent

import (
	"context"
	"strings"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
)

type ListParams struct {
	Page          int
	Limit         int
	Search        string
	IsActive      *bool
	ComponentType string
}

type Repository interface {
	Create(ctx context.Context, tc *TariffComponent) (*TariffComponent, error)
	Update(ctx context.Context, tc *TariffComponent) (*TariffComponent, error)
	Delete(ctx context.Context, id string, deletedBy string) error
	FindByID(ctx context.Context, id string) (*TariffComponent, error)
	FindByCode(ctx context.Context, code string) (*TariffComponent, error)
	FindAll(ctx context.Context, params ListParams) ([]TariffComponent, int64, error)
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

func (r *repository) Create(ctx context.Context, tc *TariffComponent) (*TariffComponent, error) {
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

func (r *repository) Update(ctx context.Context, tc *TariffComponent) (*TariffComponent, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	res := r.conn(ctx).Model(&TariffComponent{}).
		Where("id = ? AND site_id = ?", tc.ID, siteID).
		Select(
			"code", "name", "description", "is_hospital_revenue", "is_operator_revenue",
			"is_paramedic_revenue", "component_type", "default_coa_code", "is_active",
			"updated_by", "updated_at",
		).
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
		res := tx.Model(&TariffComponent{}).Where("id = ? AND site_id = ?", id, siteID).Update("deleted_by", deletedBy)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Where("id = ? AND site_id = ?", id, siteID).Delete(&TariffComponent{}).Error
	}
	if tx := database.GetTxFromContext(ctx); tx != nil {
		return run(tx.WithContext(ctx))
	}
	return r.db.WithContext(ctx).Transaction(run)
}

func (r *repository) FindByID(ctx context.Context, id string) (*TariffComponent, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var tc TariffComponent
	err = r.conn(ctx).First(&tc, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		return nil, err
	}
	return &tc, nil
}

func (r *repository) FindByCode(ctx context.Context, code string) (*TariffComponent, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var tc TariffComponent
	err = r.conn(ctx).First(&tc, "code = ? AND site_id = ?", code, siteID).Error
	if err != nil {
		return nil, err
	}
	return &tc, nil
}

func (r *repository) FindAll(ctx context.Context, params ListParams) ([]TariffComponent, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	components := make([]TariffComponent, 0)
	var count int64

	query := r.conn(ctx).Model(&TariffComponent{}).Where("site_id = ?", siteID)

	if params.Search != "" {
		searchTerm := "%" + strings.ToLower(strings.TrimSpace(params.Search)) + "%"
		query = query.Where(
			"(LOWER(code) LIKE ? OR LOWER(name) LIKE ?)",
			searchTerm, searchTerm,
		)
	}

	if params.IsActive != nil {
		query = query.Where("is_active = ?", *params.IsActive)
	}

	if params.ComponentType != "" && params.ComponentType != "ALL" {
		query = query.Where("component_type = ?", params.ComponentType)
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

	err = query.Order("created_at DESC").Limit(params.Limit).Offset(offset).Find(&components).Error
	if err != nil {
		return nil, 0, err
	}

	return components, count, nil
}
