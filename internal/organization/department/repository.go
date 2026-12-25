package department

import (
	"context"
	"strings"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
)

type ListParams struct {
	Page   int
	Limit  int
	Search string
}

type Repository interface {
	Create(ctx context.Context, dept *Department) (*Department, error)
	Update(ctx context.Context, dept *Department) (*Department, error)
	Delete(ctx context.Context, id string, deletedBy string) error
	FindByID(ctx context.Context, id string) (*Department, error)
	FindByCode(ctx context.Context, code string) (*Department, error)
	FindAll(ctx context.Context, params ListParams) ([]Department, int64, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) Create(ctx context.Context, dept *Departement) (*Departement, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	dept.SiteID = siteID
	if err := database.DBFromContextOr(ctx, r.db).Create(dept).Error; err != nil {
		return nil, err
	}
	return dept, nil
}

func (r *repository) Update(ctx context.Context, dept *Departement) (*Departement, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	res := database.DBFromContextOr(ctx, r.db).Model(&Departement{}).
		Where("id = ? AND site_id = ?", dept.ID, siteID).
		Updates(map[string]any{
			"code":                dept.Code,
			"name":                dept.Name,
			"address":             dept.Address,
			"phone":               dept.Phone,
			"email":               dept.Email,
			"website":             dept.Website,
			"description":         dept.Description,
			"departement_type":    dept.DepartementType,
			"ihs_organization_id": dept.IhsOrganizationId,
			"is_active":           dept.IsActive,
			"updated_by":          dept.UpdatedBy,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	dept.SiteID = siteID
	return dept, nil
}

func (r *repository) Delete(ctx context.Context, id string, deletedBy string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return database.DBFromContextOr(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Departement{}).Where("id = ? AND site_id = ?", id, siteID).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND site_id = ?", id, siteID).Delete(&Departement{}).Error
	})
}

func (r *repository) FindByID(ctx context.Context, id string) (*Departement, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var dept Departement
	if err := database.DBFromContextOr(ctx, r.db).First(&dept, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		return nil, err
	}
	return &dept, nil
}

func (r *repository) FindByCode(ctx context.Context, code string) (*Departement, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var dept Departement
	if err := database.DBFromContextOr(ctx, r.db).First(&dept, "code = ? AND site_id = ?", code, siteID).Error; err != nil {
		return nil, err
	}
	return &dept, nil
}

func (r *repository) FindAll(ctx context.Context, params ListParams) ([]Departement, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var depts []Departement
	var count int64

	query := database.DBFromContextOr(ctx, r.db).Model(&Departement{}).Where("site_id = ?", siteID)

	if params.Search != "" {
		searchTerm := "%" + strings.ToLower(strings.TrimSpace(params.Search)) + "%"
		query = query.Where(
			"(LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(departement_type) LIKE ?)",
			searchTerm, searchTerm, searchTerm,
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

	if err := query.Order("created_at DESC").Limit(params.Limit).Offset(offset).Find(&depts).Error; err != nil {
		return nil, 0, err
	}

	return depts, count, nil
}
