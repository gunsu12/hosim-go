package serviceunit

import (
	"context"
	"strings"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
)

type ListParams struct {
	Page                 int
	Limit                int
	Search               string
	DepartementID        string
	IsRegistrationTarget *bool
	IsActive             *bool
}

type Repository interface {
	Create(ctx context.Context, su *ServiceUnit) (*ServiceUnit, error)
	Update(ctx context.Context, su *ServiceUnit) (*ServiceUnit, error)
	Delete(ctx context.Context, id string, deletedBy string) error
	FindByID(ctx context.Context, id string) (*ServiceUnit, error)
	FindByCode(ctx context.Context, code string) (*ServiceUnit, error)
	FindAll(ctx context.Context, params ListParams) ([]ServiceUnit, int64, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) Create(ctx context.Context, su *ServiceUnit) (*ServiceUnit, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	su.SiteID = siteID
	if err := database.DBFromContextOr(ctx, r.db).Create(su).Error; err != nil {
		return nil, err
	}
	return r.FindByID(ctx, su.ID)
}

func (r *repository) Update(ctx context.Context, su *ServiceUnit) (*ServiceUnit, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	res := database.DBFromContextOr(ctx, r.db).Model(&ServiceUnit{}).
		Where("id = ? AND site_id = ?", su.ID, siteID).
		Updates(map[string]any{
			"code":                   su.Code,
			"name":                   su.Name,
			"departement_id":         su.DepartementID,
			"address":                su.Address,
			"phone":                  su.Phone,
			"email":                  su.Email,
			"website":                su.Website,
			"description":            su.Description,
			"ihs_location_id":        su.IhsLocationId,
			"is_registration_target": su.IsRegistrationTarget,
			"is_active":              su.IsActive,
			"type":                   su.Type,
			"storage_id":             su.StorageID,
			"default_class_id":       su.DefaultClassID,
			"updated_by":             su.UpdatedBy,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return r.FindByID(ctx, su.ID)
}

func (r *repository) Delete(ctx context.Context, id string, deletedBy string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return database.DBFromContextOr(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&ServiceUnit{}).Where("id = ? AND site_id = ?", id, siteID).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND site_id = ?", id, siteID).Delete(&ServiceUnit{}).Error
	})
}

func (r *repository) FindByID(ctx context.Context, id string) (*ServiceUnit, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var su ServiceUnit
	if err := database.DBFromContextOr(ctx, r.db).Preload("Departement").First(&su, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		return nil, err
	}
	return &su, nil
}

func (r *repository) FindByCode(ctx context.Context, code string) (*ServiceUnit, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var su ServiceUnit
	if err := database.DBFromContextOr(ctx, r.db).Preload("Departement").First(&su, "code = ? AND site_id = ?", code, siteID).Error; err != nil {
		return nil, err
	}
	return &su, nil
}

func (r *repository) FindAll(ctx context.Context, params ListParams) ([]ServiceUnit, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var units []ServiceUnit
	var count int64

	query := database.DBFromContextOr(ctx, r.db).Model(&ServiceUnit{}).Where("site_id = ?", siteID)

	if params.DepartementID != "" {
		query = query.Where("departement_id = ?", params.DepartementID)
	}

	if params.IsRegistrationTarget != nil {
		query = query.Where("is_registration_target = ?", *params.IsRegistrationTarget)
	}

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

	if err := query.Preload("Departement").Order("created_at DESC").Limit(params.Limit).Offset(offset).Find(&units).Error; err != nil {
		return nil, 0, err
	}

	return units, count, nil
}
