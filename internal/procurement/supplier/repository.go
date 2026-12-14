package supplier

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/database"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository adalah port persistence untuk master supplier.
type Repository interface {
	Create(ctx context.Context, s *Supplier) error
	Update(ctx context.Context, s *Supplier) error
	SoftDelete(ctx context.Context, id, actor string) error
	FindByID(ctx context.Context, id string) (*Supplier, error)
	FindByIDForUpdate(ctx context.Context, id string) (*Supplier, error)
	FindByCode(ctx context.Context, code string) (*Supplier, error)
	List(ctx context.Context, params ListParams) ([]Supplier, int64, error)
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository membuat instance Repository supplier berbasis GORM.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func (r *gormRepository) Create(ctx context.Context, s *Supplier) error {
	return r.conn(ctx).Create(s).Error
}

func (r *gormRepository) Update(ctx context.Context, s *Supplier) error {
	return r.conn(ctx).
		Model(&Supplier{}).
		Where("id = ?", s.ID).
		Select(
			"code", "name", "supplier_type", "npwp",
			"pbf_license_number", "pbf_license_expiry", "is_pkp",
			"payment_term_days", "payable_coa_code", "phone", "email",
			"address", "bank_name", "bank_account_number", "bank_account_holder",
			"is_active", "updated_at", "updated_by",
		).
		Updates(s).Error
}

func (r *gormRepository) SoftDelete(ctx context.Context, id, actor string) error {
	now := time.Now().UTC()
	return r.conn(ctx).
		Model(&Supplier{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]any{
			"deleted_at": gorm.DeletedAt{Time: now, Valid: true},
			"deleted_by": actor,
			"updated_at": now,
			"updated_by": actor,
		}).Error
}

func (r *gormRepository) FindByID(ctx context.Context, id string) (*Supplier, error) {
	var s Supplier
	err := r.conn(ctx).First(&s, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSupplierNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) FindByIDForUpdate(ctx context.Context, id string) (*Supplier, error) {
	var s Supplier
	err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&s, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSupplierNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) FindByCode(ctx context.Context, code string) (*Supplier, error) {
	var s Supplier
	err := r.conn(ctx).First(&s, "code = ?", code).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSupplierNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) List(ctx context.Context, params ListParams) ([]Supplier, int64, error) {
	page := params.Page
	if page <= 0 {
		page = 1
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	q := r.conn(ctx).Model(&Supplier{})
	if search := strings.TrimSpace(params.Search); search != "" {
		like := "%" + search + "%"
		q = q.Where("code ILIKE ? OR name ILIKE ?", like, like)
	}
	if params.SupplierType != nil && params.SupplierType.IsValid() {
		q = q.Where("supplier_type = ?", *params.SupplierType)
	}
	if params.IsActive != nil {
		q = q.Where("is_active = ?", *params.IsActive)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []Supplier
	if err := q.Order("name ASC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
