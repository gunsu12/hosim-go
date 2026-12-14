package storage

import (
	"context"
	"strings"

	"hosim-go/pkg/enums"

	"gorm.io/gorm"
)

// ListParams memuat filter dan paginasi daftar gudang/depo.
type ListParams struct {
	ExcludeVirtual bool
	Search         string
	Page           int
	Limit          int
}

// Repository adalah kontrak query read-only master lokasi storage.
type Repository interface {
	List(ctx context.Context, params ListParams) ([]Storage, int64, error)
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository membuat instance Repository storage berbasis GORM.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) List(ctx context.Context, params ListParams) ([]Storage, int64, error) {
	page := params.Page
	if page <= 0 {
		page = 1
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}

	q := r.db.WithContext(ctx).
		Model(&Storage{}).
		Select("id", "departement_id", "name", "type", "location")

	if params.ExcludeVirtual {
		q = q.Where("type <> ?", enums.StorageTypeVirtual)
	}
	if search := strings.TrimSpace(params.Search); search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR location ILIKE ?", like, like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []Storage
	if err := q.Order("name ASC, id ASC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
