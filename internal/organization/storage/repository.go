package storage

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/pkg/enums"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ListParams memuat filter dan paginasi daftar gudang/depo.
type ListParams struct {
	ExcludeVirtual bool
	StorageType    string
	DepartementID  string
	Search         string
	Page           int
	Limit          int
}

// Repository adalah kontrak persistensi master lokasi storage.
type Repository interface {
	List(ctx context.Context, params ListParams) ([]Storage, int64, error)
	FindByID(ctx context.Context, id string) (*Storage, error)
	FindByIDForUpdate(ctx context.Context, id string) (*Storage, error)
	Create(ctx context.Context, s *Storage) error
	Update(ctx context.Context, s *Storage) error
	SoftDelete(ctx context.Context, id string, deletedBy string) error
	CountActiveChildren(ctx context.Context, parentID string) (int64, error)
	CountActiveByType(ctx context.Context, storageType enums.StorageType) (int64, error)
	CountLinkedServiceUnits(ctx context.Context, storageID string) (int64, error)
	LockHierarchy(ctx context.Context) error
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

	db := database.DBFromContextOr(ctx, r.db)
	q := db.Model(&Storage{})

	if params.ExcludeVirtual {
		q = q.Where("is_virtual_storage = ? AND type <> ?", false, enums.StorageTypeVirtual)
	}
	if st := strings.TrimSpace(params.StorageType); st != "" {
		q = q.Where("type = ?", st)
	}
	if deptID := strings.TrimSpace(params.DepartementID); deptID != "" {
		q = q.Where("departement_id = ?", deptID)
	}
	if like := escapeLikePattern(params.Search); like != "" {
		q = q.Where(`name ILIKE ? ESCAPE '\' OR location ILIKE ? ESCAPE '\'`, like, like)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []Storage
	err := q.
		Select("id", "departement_id", "name", "type", "is_virtual_storage", "capacity", "storage_parent_id", "location", "created_at", "updated_at").
		Preload("Departement", func(tx *gorm.DB) *gorm.DB {
			return tx.Select("id", "name")
		}).
		Preload("StorageParent", func(tx *gorm.DB) *gorm.DB {
			return tx.Select("id", "name", "type")
		}).
		Order("name ASC, id ASC").
		Offset((page - 1) * limit).
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) FindByID(ctx context.Context, id string) (*Storage, error) {
	db := database.DBFromContextOr(ctx, r.db)
	var s Storage
	err := db.
		Preload("Departement", func(tx *gorm.DB) *gorm.DB {
			return tx.Select("id", "name")
		}).
		Preload("StorageParent", func(tx *gorm.DB) *gorm.DB {
			return tx.Select("id", "name", "type")
		}).
		First(&s, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrStorageNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) FindByIDForUpdate(ctx context.Context, id string) (*Storage, error) {
	db := database.DBFromContextOr(ctx, r.db)
	var s Storage
	err := db.
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&s, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrStorageNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *gormRepository) Create(ctx context.Context, s *Storage) error {
	db := database.DBFromContextOr(ctx, r.db)
	return db.Create(s).Error
}

func (r *gormRepository) Update(ctx context.Context, s *Storage) error {
	db := database.DBFromContextOr(ctx, r.db)
	return db.Model(&Storage{}).
		Where("id = ?", s.ID).
		Select("departement_id", "name", "type", "is_virtual_storage", "capacity", "storage_parent_id", "location", "updated_at", "updated_by").
		Updates(map[string]any{
			"departement_id":     s.DepartementID,
			"name":               s.Name,
			"type":               s.Type,
			"is_virtual_storage": s.IsVirtualStorage,
			"capacity":           s.Capacity,
			"storage_parent_id":  s.StorageParentID,
			"location":           s.Location,
			"updated_at":         s.UpdatedAt,
			"updated_by":         s.UpdatedBy,
		}).Error
}

func (r *gormRepository) SoftDelete(ctx context.Context, id string, deletedBy string) error {
	db := database.DBFromContextOr(ctx, r.db)
	now := time.Now().UTC()
	if err := db.Model(&Storage{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"deleted_by": deletedBy,
			"updated_at": now,
			"updated_by": deletedBy,
		}).Error; err != nil {
		return err
	}
	return db.Delete(&Storage{}, "id = ?", id).Error
}

func (r *gormRepository) CountActiveChildren(ctx context.Context, parentID string) (int64, error) {
	db := database.DBFromContextOr(ctx, r.db)
	var count int64
	err := db.Model(&Storage{}).
		Where("storage_parent_id = ?", parentID).
		Count(&count).Error
	return count, err
}

func (r *gormRepository) CountActiveByType(ctx context.Context, storageType enums.StorageType) (int64, error) {
	db := database.DBFromContextOr(ctx, r.db)
	var count int64
	err := db.Model(&Storage{}).
		Where("type = ?", storageType).
		Count(&count).Error
	return count, err
}

func (r *gormRepository) CountLinkedServiceUnits(ctx context.Context, storageID string) (int64, error) {
	db := database.DBFromContextOr(ctx, r.db)
	var count int64
	err := db.Table("service_units").
		Where("storage_id = ? AND deleted_at IS NULL", storageID).
		Count(&count).Error
	return count, err
}

func (r *gormRepository) LockHierarchy(ctx context.Context) error {
	db := database.DBFromContextOr(ctx, r.db)
	if db.Dialector != nil && db.Dialector.Name() == "postgres" {
		return db.Exec("SELECT pg_advisory_xact_lock(78014202)").Error
	}
	return nil
}

func escapeLikePattern(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) > 100 {
		trimmed = string(runes[:100])
	}
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(trimmed) + "%"
}
