package customer

import (
	"context"
	"strings"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
)

type ListParams struct {
	Page           int
	Limit          int
	Search         string
	CustomerTypeID string
	IsActive       *bool
}

type Repository interface {
	Create(ctx context.Context, customer *Customer) (*Customer, error)
	Update(ctx context.Context, customer *Customer) (*Customer, error)
	Delete(ctx context.Context, id string, deletedBy string) error
	FindByID(ctx context.Context, id string) (*Customer, error)
	FindByCode(ctx context.Context, code string) (*Customer, error)
	FindAll(ctx context.Context, params ListParams) ([]Customer, int64, error)

	FindAllCustomerTypes(ctx context.Context) ([]CustomerType, error)
	FindCustomerTypeByID(ctx context.Context, id string) (*CustomerType, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) Create(ctx context.Context, customer *Customer) (*Customer, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	customer.SiteID = siteID
	if err := database.DBFromContextOr(ctx, r.db).Create(customer).Error; err != nil {
		return nil, err
	}
	return r.FindByID(ctx, customer.ID)
}

func (r *repository) Update(ctx context.Context, customer *Customer) (*Customer, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	res := database.DBFromContextOr(ctx, r.db).Model(&Customer{}).
		Where("id = ? AND site_id = ?", customer.ID, siteID).
		Updates(map[string]any{
			"code":             customer.Code,
			"name":             customer.Name,
			"address":          customer.Address,
			"phone":            customer.Phone,
			"email":            customer.Email,
			"website":          customer.Website,
			"contact_person":   customer.ContactPerson,
			"require_card":     customer.RequireCard,
			"description":      customer.Description,
			"customer_type_id": customer.CustomerTypeID,
			"is_active":        customer.IsActive,
			"updated_by":       customer.UpdatedBy,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return r.FindByID(ctx, customer.ID)
}

func (r *repository) Delete(ctx context.Context, id string, deletedBy string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return database.DBFromContextOr(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Customer{}).Where("id = ? AND site_id = ?", id, siteID).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND site_id = ?", id, siteID).Delete(&Customer{}).Error
	})
}

func (r *repository) FindByID(ctx context.Context, id string) (*Customer, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var c Customer
	if err := database.DBFromContextOr(ctx, r.db).Preload("CustomerType").First(&c, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *repository) FindByCode(ctx context.Context, code string) (*Customer, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var c Customer
	if err := database.DBFromContextOr(ctx, r.db).Preload("CustomerType").First(&c, "code = ? AND site_id = ?", code, siteID).Error; err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *repository) FindAll(ctx context.Context, params ListParams) ([]Customer, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var customers []Customer
	var count int64

	query := database.DBFromContextOr(ctx, r.db).Model(&Customer{}).Where("site_id = ?", siteID)

	if params.CustomerTypeID != "" {
		query = query.Where("customer_type_id = ?", params.CustomerTypeID)
	}

	if params.IsActive != nil {
		query = query.Where("is_active = ?", *params.IsActive)
	}

	if params.Search != "" {
		searchTerm := "%" + strings.ToLower(strings.TrimSpace(params.Search)) + "%"
		query = query.Where(
			"(LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(contact_person) LIKE ?)",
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

	if err := query.Preload("CustomerType").Order("created_at DESC").Limit(params.Limit).Offset(offset).Find(&customers).Error; err != nil {
		return nil, 0, err
	}

	return customers, count, nil
}

func (r *repository) FindAllCustomerTypes(ctx context.Context) ([]CustomerType, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var types []CustomerType
	err = database.DBFromContextOr(ctx, r.db).Where("site_id = ?", siteID).Order("name ASC").Find(&types).Error
	return types, err
}

func (r *repository) FindCustomerTypeByID(ctx context.Context, id string) (*CustomerType, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var ct CustomerType
	if err := database.DBFromContextOr(ctx, r.db).First(&ct, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		return nil, err
	}
	return &ct, nil
}
