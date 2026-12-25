package practitioner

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
	Create(ctx context.Context, practitioner *Practitioner) (*Practitioner, error)
	Update(ctx context.Context, practitioner *Practitioner) (*Practitioner, error)
	Delete(ctx context.Context, id string, deletedBy string) error
	FindByID(ctx context.Context, id string) (*Practitioner, error)
	FindByNIK(ctx context.Context, nik string) (*Practitioner, error)
	FindByNIP(ctx context.Context, nip string) (*Practitioner, error)
	FindByIhsPractitionerID(ctx context.Context, ihsPractitionerID string) (*Practitioner, error)
	FindAll(ctx context.Context, params ListParams) ([]Practitioner, int, error)
	FindAllProfessions(ctx context.Context) ([]Profession, error)
	FindAllSpecialties(ctx context.Context) ([]Specialty, error)
}

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{db: db}
}

func (r *repository) Create(ctx context.Context, practitioner *Practitioner) (*Practitioner, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	practitioner.SiteID = siteID
	if err := database.DBFromContextOr(ctx, r.db).Create(practitioner).Error; err != nil {
		return nil, err
	}
	return practitioner, nil
}

func (r *repository) Update(ctx context.Context, practitioner *Practitioner) (*Practitioner, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	res := database.DBFromContextOr(ctx, r.db).Model(&Practitioner{}).
		Where("id = ? AND site_id = ?", practitioner.ID, siteID).
		Updates(map[string]any{
			"nik":                   practitioner.NIK,
			"nip":                   practitioner.NIP,
			"name":                  practitioner.Name,
			"gender":                practitioner.Gender,
			"sip":                   practitioner.SIP,
			"sip_expiry_date":       practitioner.SIPExpiryDate,
			"str":                   practitioner.STR,
			"profession_id":         practitioner.ProfessionID,
			"specialty_id":          practitioner.SpecialtyID,
			"phone":                 practitioner.Phone,
			"email":                 practitioner.Email,
			"ihs_practitioner_id":   practitioner.IhsPractitionerID,
			"ihs_practitioner_name": practitioner.IhsPractitionerName,
			"is_active":             practitioner.IsActive,
			"updated_by":            practitioner.UpdatedBy,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	practitioner.SiteID = siteID
	return practitioner, nil
}

func (r *repository) Delete(ctx context.Context, id string, deletedBy string) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return database.DBFromContextOr(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Practitioner{}).Where("id = ? AND site_id = ?", id, siteID).Update("deleted_by", deletedBy).Error; err != nil {
			return err
		}
		return tx.Where("id = ? AND site_id = ?", id, siteID).Delete(&Practitioner{}).Error
	})
}

func (r *repository) FindByID(ctx context.Context, id string) (*Practitioner, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var practitioner Practitioner
	err = database.DBFromContextOr(ctx, r.db).
		Preload("Profession").
		Preload("Specialty").
		First(&practitioner, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		return nil, err
	}
	return &practitioner, nil
}

func (r *repository) FindByNIK(ctx context.Context, nik string) (*Practitioner, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var practitioner Practitioner
	err = database.DBFromContextOr(ctx, r.db).
		Preload("Profession").
		Preload("Specialty").
		First(&practitioner, "nik = ? AND site_id = ?", nik, siteID).Error
	if err != nil {
		return nil, err
	}
	return &practitioner, nil
}

func (r *repository) FindByNIP(ctx context.Context, nip string) (*Practitioner, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var practitioner Practitioner
	err = database.DBFromContextOr(ctx, r.db).
		Preload("Profession").
		Preload("Specialty").
		First(&practitioner, "nip = ? AND site_id = ?", nip, siteID).Error
	if err != nil {
		return nil, err
	}
	return &practitioner, nil
}

func (r *repository) FindByIhsPractitionerID(ctx context.Context, ihsPractitionerID string) (*Practitioner, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var practitioner Practitioner
	err = database.DBFromContextOr(ctx, r.db).
		Preload("Profession").
		Preload("Specialty").
		First(&practitioner, "ihs_practitioner_id = ? AND site_id = ?", ihsPractitionerID, siteID).Error
	if err != nil {
		return nil, err
	}
	return &practitioner, nil
}

func (r *repository) FindAll(ctx context.Context, params ListParams) ([]Practitioner, int, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var practitioners []Practitioner
	var count int64

	query := database.DBFromContextOr(ctx, r.db).Model(&Practitioner{}).Where("site_id = ?", siteID)

	if params.Search != "" {
		searchTerm := "%" + strings.TrimSpace(params.Search) + "%"
		query = query.Where(
			"(name ILIKE ? OR nip ILIKE ? OR nik ILIKE ? OR phone ILIKE ?)",
			searchTerm, searchTerm, searchTerm, searchTerm,
		)
	}

	if err := query.Count(&count).Error; err != nil {
		return nil, 0, err
	}

	offset := (params.Page - 1) * params.Limit
	err = query.
		Preload("Profession").
		Preload("Specialty").
		Order("created_at DESC").
		Limit(params.Limit).
		Offset(offset).
		Find(&practitioners).Error

	if err != nil {
		return nil, 0, err
	}

	return practitioners, int(count), nil
}

// FindAllProfessions mengembalikan referensi profesi medis global (tanpa filter site_id).
func (r *repository) FindAllProfessions(ctx context.Context) ([]Profession, error) {
	var professions []Profession
	err := database.DBFromContextOr(ctx, r.db).Order("name ASC").Find(&professions).Error
	if err != nil {
		return nil, err
	}
	return professions, nil
}

// FindAllSpecialties mengembalikan referensi spesialisasi medis global (tanpa filter site_id).
func (r *repository) FindAllSpecialties(ctx context.Context) ([]Specialty, error) {
	var specialties []Specialty
	err := database.DBFromContextOr(ctx, r.db).Order("name ASC").Find(&specialties).Error
	if err != nil {
		return nil, err
	}
	return specialties, nil
}
