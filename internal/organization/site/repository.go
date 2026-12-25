package site

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/database"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository mendefinisikan kontrak persistensi domain Site.
type Repository interface {
	List(ctx context.Context, params ListParams) ([]Site, int64, error)
	FindByID(ctx context.Context, id string) (*Site, error)
	FindByIDForUpdate(ctx context.Context, id string) (*Site, error)
	FindByCode(ctx context.Context, code string) (*Site, error)
	FindDefault(ctx context.Context) (*Site, error)
	FindByIDs(ctx context.Context, ids []string) ([]Site, error)
	ClearDefaultFlag(ctx context.Context, excludeID string) error
	Create(ctx context.Context, s *Site) error
	Update(ctx context.Context, s *Site) error
	SoftDelete(ctx context.Context, id string, deletedBy string) error
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository membuat implementasi Repository Site berbasis GORM.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) List(ctx context.Context, params ListParams) ([]Site, int64, error) {
	page := params.Page
	if page <= 0 {
		page = 1
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	db := database.DBFromContextOr(ctx, r.db)
	q := db.Model(&Site{})

	if st := strings.ToUpper(strings.TrimSpace(params.SiteType)); st != "" {
		q = q.Where("site_type = ?", st)
	}
	if params.IsActive != nil {
		q = q.Where("is_active = ?", *params.IsActive)
	}
	if search := strings.TrimSpace(params.Search); search != "" {
		like := "%" + escapeLike(search) + "%"
		q = q.Where(`code ILIKE ? ESCAPE '\' OR name ILIKE ? ESCAPE '\' OR city ILIKE ? ESCAPE '\' OR kemenkes_code ILIKE ? ESCAPE '\'`, like, like, like, like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []Site
	err := q.Order("is_default DESC, code ASC").
		Offset((page - 1) * limit).
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) FindByID(ctx context.Context, id string) (*Site, error) {
	db := database.DBFromContextOr(ctx, r.db)
	var s Site
	if err := db.First(&s, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSiteNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) FindByIDForUpdate(ctx context.Context, id string) (*Site, error) {
	db := database.DBFromContextOr(ctx, r.db)
	var s Site
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&s, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSiteNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) FindByCode(ctx context.Context, code string) (*Site, error) {
	db := database.DBFromContextOr(ctx, r.db)
	var s Site
	if err := db.Where("UPPER(code) = ?", strings.ToUpper(strings.TrimSpace(code))).First(&s).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSiteNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) FindDefault(ctx context.Context) (*Site, error) {
	db := database.DBFromContextOr(ctx, r.db)
	var s Site
	if err := db.Where("is_default = ? AND is_active = ?", true, true).Order("created_at ASC").First(&s).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSiteNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) FindByIDs(ctx context.Context, ids []string) ([]Site, error) {
	if len(ids) == 0 {
		return []Site{}, nil
	}
	db := database.DBFromContextOr(ctx, r.db)
	var rows []Site
	if err := db.Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *gormRepository) ClearDefaultFlag(ctx context.Context, excludeID string) error {
	db := database.DBFromContextOr(ctx, r.db)
	q := db.Model(&Site{}).Where("is_default = ?", true)
	if strings.TrimSpace(excludeID) != "" {
		q = q.Where("id <> ?", excludeID)
	}
	return q.Updates(map[string]any{
		"is_default": false,
		"updated_at": time.Now().UTC(),
	}).Error
}

func (r *gormRepository) Create(ctx context.Context, s *Site) error {
	db := database.DBFromContextOr(ctx, r.db)
	return db.Create(s).Error
}

func (r *gormRepository) Update(ctx context.Context, s *Site) error {
	db := database.DBFromContextOr(ctx, r.db)
	return db.Model(&Site{}).
		Where("id = ?", s.ID).
		Updates(map[string]any{
			"code":                s.Code,
			"name":                s.Name,
			"site_type":           s.SiteType,
			"hospital_class":      s.HospitalClass,
			"kemenkes_code":       s.KemenkesCode,
			"bpjs_ppk_code":       s.BPJSPPKCode,
			"ihs_organization_id": s.IHSOrganizationID,
			"npwp":                s.NPWP,
			"address":             s.Address,
			"city":                s.City,
			"province":            s.Province,
			"phone":               s.Phone,
			"email":               s.Email,
			"timezone":            s.Timezone,
			"is_default":          s.IsDefault,
			"is_active":           s.IsActive,
			"updated_at":          s.UpdatedAt,
			"updated_by":          s.UpdatedBy,
		}).Error
}

func (r *gormRepository) SoftDelete(ctx context.Context, id string, deletedBy string) error {
	db := database.DBFromContextOr(ctx, r.db)
	now := time.Now().UTC()
	if err := db.Model(&Site{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"is_active":  false,
			"deleted_by": deletedBy,
			"updated_at": now,
			"updated_by": deletedBy,
		}).Error; err != nil {
		return err
	}
	return db.Delete(&Site{}, "id = ?", id).Error
}

func escapeLike(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(strings.TrimSpace(s))
}
