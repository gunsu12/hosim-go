package room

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
	ServiceUnitID string
	RoomType      string
}

type Repository interface {
	Create(ctx context.Context, r *Room) (*Room, error)
	Update(ctx context.Context, r *Room) (*Room, error)
	Delete(ctx context.Context, id string, deletedBy string) error
	FindByID(ctx context.Context, id string) (*Room, error)
	FindByCode(ctx context.Context, code string) (*Room, error)
	FindAll(ctx context.Context, params ListParams) ([]Room, int64, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) Create(ctx context.Context, room *Room) (*Room, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	room.SiteID = siteID
	if err := database.DBFromContextOr(ctx, r.db).Create(room).Error; err != nil {
		return nil, err
	}
	return r.FindByID(ctx, room.ID)
}

func (r *repository) Update(ctx context.Context, room *Room) (*Room, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	res := database.DBFromContextOr(ctx, r.db).Model(&Room{}).
		Where("id = ? AND site_id = ?", room.ID, siteID).
		Updates(map[string]any{
			"code":            room.Code,
			"name":            room.Name,
			"capacity":        room.Capacity,
			"location":        room.Location,
			"room_type":       room.RoomType,
			"service_unit_id": room.ServiceUnitID,
			"updated_by":      room.UpdatedBy,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return r.FindByID(ctx, room.ID)
}

func (r *repository) Delete(ctx context.Context, id string, deletedBy string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return database.DBFromContextOr(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Room{}).Where("id = ? AND site_id = ?", id, siteID).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND site_id = ?", id, siteID).Delete(&Room{}).Error
	})
}

func (r *repository) FindByID(ctx context.Context, id string) (*Room, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rm Room
	if err := database.DBFromContextOr(ctx, r.db).Preload("ServiceUnit").First(&rm, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		return nil, err
	}
	return &rm, nil
}

func (r *repository) FindByCode(ctx context.Context, code string) (*Room, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rm Room
	if err := database.DBFromContextOr(ctx, r.db).Preload("ServiceUnit").First(&rm, "code = ? AND site_id = ?", code, siteID).Error; err != nil {
		return nil, err
	}
	return &rm, nil
}

func (r *repository) FindAll(ctx context.Context, params ListParams) ([]Room, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var rooms []Room
	var count int64

	query := database.DBFromContextOr(ctx, r.db).Model(&Room{}).Where("site_id = ?", siteID)

	if params.ServiceUnitID != "" {
		query = query.Where("service_unit_id = ?", params.ServiceUnitID)
	}

	if params.RoomType != "" {
		query = query.Where("room_type = ?", params.RoomType)
	}

	if params.Search != "" {
		searchTerm := "%" + strings.ToLower(strings.TrimSpace(params.Search)) + "%"
		query = query.Where(
			"(LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(location) LIKE ?)",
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

	if err := query.Preload("ServiceUnit").Order("created_at DESC").Limit(params.Limit).Offset(offset).Find(&rooms).Error; err != nil {
		return nil, 0, err
	}

	return rooms, count, nil
}
