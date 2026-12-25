package referal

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
	Type   string
}

type Repository interface {
	Create(ctx context.Context, ref *Referal) (*Referal, error)
	Update(ctx context.Context, ref *Referal) (*Referal, error)
	Delete(ctx context.Context, id string, deletedBy string) error
	FindByID(ctx context.Context, id string) (*Referal, error)
	FindByCode(ctx context.Context, code string) (*Referal, error)
	FindAll(ctx context.Context, params ListParams) ([]Referal, int64, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) Create(ctx context.Context, ref *Referal) (*Referal, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	ref.SiteID = siteID
	if err := database.DBFromContextOr(ctx, r.db).Create(ref).Error; err != nil {
		return nil, err
	}
	return ref, nil
}

func (r *repository) Update(ctx context.Context, ref *Referal) (*Referal, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	res := database.DBFromContextOr(ctx, r.db).Model(&Referal{}).
		Where("id = ? AND site_id = ?", ref.ID, siteID).
		Updates(map[string]any{
			"code":       ref.Code,
			"name":       ref.Name,
			"type":       ref.Type,
			"address":    ref.Address,
			"phone":      ref.Phone,
			"email":      ref.Email,
			"updated_by": ref.UpdatedBy,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	ref.SiteID = siteID
	return ref, nil
}

func (r *repository) Delete(ctx context.Context, id string, deletedBy string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return database.DBFromContextOr(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Referal{}).Where("id = ? AND site_id = ?", id, siteID).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND site_id = ?", id, siteID).Delete(&Referal{}).Error
	})
}

func (r *repository) FindByID(ctx context.Context, id string) (*Referal, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var ref Referal
	if err := database.DBFromContextOr(ctx, r.db).First(&ref, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		return nil, err
	}
	return &ref, nil
}

func (r *repository) FindByCode(ctx context.Context, code string) (*Referal, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var ref Referal
	if err := database.DBFromContextOr(ctx, r.db).First(&ref, "code = ? AND site_id = ?", code, siteID).Error; err != nil {
		return nil, err
	}
	return &ref, nil
}

func (r *repository) FindAll(ctx context.Context, params ListParams) ([]Referal, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var refs []Referal
	var count int64

	query := database.DBFromContextOr(ctx, r.db).Model(&Referal{}).Where("site_id = ?", siteID)

	if params.Type != "" {
		query = query.Where("type = ?", params.Type)
	}

	if params.Search != "" {
		searchTerm := "%" + strings.ToLower(strings.TrimSpace(params.Search)) + "%"
		query = query.Where(
			"(LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(phone) LIKE ?)",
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

	if err := query.Order("created_at DESC").Limit(params.Limit).Offset(offset).Find(&refs).Error; err != nil {
		return nil, 0, err
	}

	return refs, count, nil
}
