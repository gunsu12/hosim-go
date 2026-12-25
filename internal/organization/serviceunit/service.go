package serviceunit

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/enums"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

var (
	ErrServiceUnitNotFound          = errors.New("unit layanan tidak ditemukan")
	ErrServiceUnitCodeAlreadyExists = errors.New("unit layanan dengan kode tersebut sudah terdaftar")
	ErrInvalidEmail                 = errors.New("format email tidak valid")
	ErrCodeRequired                 = errors.New("kode unit layanan wajib diisi")
	ErrNameRequired                 = errors.New("nama unit layanan wajib diisi")
	ErrDepartmentNotFound           = errors.New("departemen tidak ditemukan pada site aktif")
	ErrStorageNotFound              = errors.New("storage tidak ditemukan pada site aktif")
)

type CreateServiceUnitRequest struct {
	Code                 string                 `json:"code" binding:"required"`
	Name                 string                 `json:"name" binding:"required"`
	DepartementID        *string                `json:"departement_id"`
	Address              *string                `json:"address"`
	Phone                *string                `json:"phone"`
	Email                *string                `json:"email"`
	Website              *string                `json:"website"`
	Description          *string                `json:"description"`
	IhsLocationId        *string                `json:"ihs_location_id"`
	IsRegistrationTarget *bool                  `json:"is_registration_target"`
	IsActive             *bool                  `json:"is_active"`
	Type                 *enums.ServiceUnitType `json:"type"`
	StorageID            *string                `json:"storage_id"`
	DefaultClassID       *string                `json:"default_class_id"`
}

type UpdateServiceUnitRequest struct {
	Code                 string                 `json:"code" binding:"required"`
	Name                 string                 `json:"name" binding:"required"`
	DepartementID        *string                `json:"departement_id"`
	Address              *string                `json:"address"`
	Phone                *string                `json:"phone"`
	Email                *string                `json:"email"`
	Website              *string                `json:"website"`
	Description          *string                `json:"description"`
	IhsLocationId        *string                `json:"ihs_location_id"`
	IsRegistrationTarget *bool                  `json:"is_registration_target"`
	IsActive             *bool                  `json:"is_active"`
	Type                 *enums.ServiceUnitType `json:"type"`
	StorageID            *string                `json:"storage_id"`
	DefaultClassID       *string                `json:"default_class_id"`
}

func sanitizeStringPtr(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

type Service interface {
	CreateServiceUnit(ctx context.Context, req CreateServiceUnitRequest, operatorID string) (*ServiceUnit, error)
	UpdateServiceUnit(ctx context.Context, id string, req UpdateServiceUnitRequest, operatorID string) (*ServiceUnit, error)
	DeleteServiceUnit(ctx context.Context, id string, operatorID string) error
	GetServiceUnitByID(ctx context.Context, id string) (*ServiceUnit, error)
	ListServiceUnits(ctx context.Context, params ListParams) ([]ServiceUnit, int64, error)
}

type Option func(*service)

func WithAuditWriter(w audit.AuditWriter) Option {
	return func(s *service) { s.auditWriter = w }
}

type service struct {
	repo        Repository
	auditWriter audit.AuditWriter
}

func NewService(repo Repository, opts ...Option) Service {
	s := &service{repo: repo}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *service) writeAudit(ctx context.Context, operator, action, resourceID string, before, after any) {
	if s.auditWriter == nil {
		return
	}
	actor := audit.ResolveActor(ctx, operator)
	_ = s.auditWriter.Write(ctx, audit.AuditEntry{
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        action,
		ResourceType:  "SERVICE_UNIT",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func translateServiceUnitPGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	if pgErr.Code == "23503" {
		msg := strings.ToLower(pgErr.ConstraintName)
		if strings.Contains(msg, "departement") {
			return ErrDepartmentNotFound
		}
		if strings.Contains(msg, "storage") {
			return ErrStorageNotFound
		}
	}
	return err
}

func (s *service) CreateServiceUnit(ctx context.Context, req CreateServiceUnitRequest, operatorID string) (*ServiceUnit, error) {
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	if req.Code == "" {
		return nil, ErrCodeRequired
	}
	if req.Name == "" {
		return nil, ErrNameRequired
	}

	req.Email = sanitizeStringPtr(req.Email)
	if req.Email != nil {
		if _, err := mail.ParseAddress(*req.Email); err != nil {
			return nil, ErrInvalidEmail
		}
	}

	existing, err := s.repo.FindByCode(ctx, req.Code)
	if err == nil && existing != nil {
		return nil, ErrServiceUnitCodeAlreadyExists
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	isRegistrationTarget := true
	if req.IsRegistrationTarget != nil {
		isRegistrationTarget = *req.IsRegistrationTarget
	}

	unitType := enums.ServiceUnitMedical
	if req.Type != nil && *req.Type != "" {
		if *req.Type != enums.ServiceUnitMedical && *req.Type != enums.ServiceUnitNonMedical {
			return nil, errors.New("tipe unit layanan tidak valid (pilihan: medical, nonmedical)")
		}
		unitType = *req.Type
	}

	su := &ServiceUnit{
		SiteID:               sitecontext.SiteIDFromContext(ctx),
		Code:                 req.Code,
		Name:                 req.Name,
		DepartementID:        sanitizeStringPtr(req.DepartementID),
		Address:              sanitizeStringPtr(req.Address),
		Phone:                sanitizeStringPtr(req.Phone),
		Email:                req.Email,
		Website:              sanitizeStringPtr(req.Website),
		Description:          sanitizeStringPtr(req.Description),
		IhsLocationId:        sanitizeStringPtr(req.IhsLocationId),
		IsRegistrationTarget: isRegistrationTarget,
		IsActive:             isActive,
		Type:                 unitType,
		StorageID:            sanitizeStringPtr(req.StorageID),
		DefaultClassID:       sanitizeStringPtr(req.DefaultClassID),
		CreatedBy:            operatorID,
		UpdatedBy:            operatorID,
	}

	created, err := s.repo.Create(ctx, su)
	if err != nil {
		return nil, translateServiceUnitPGError(err)
	}
	s.writeAudit(ctx, operatorID, "SERVICE_UNIT_CREATED", created.ID, nil, created)
	return created, nil
}

func (s *service) UpdateServiceUnit(ctx context.Context, id string, req UpdateServiceUnitRequest, operatorID string) (*ServiceUnit, error) {
	su, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrServiceUnitNotFound
		}
		return nil, err
	}

	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	if req.Code == "" {
		return nil, ErrCodeRequired
	}
	if req.Name == "" {
		return nil, ErrNameRequired
	}

	req.Email = sanitizeStringPtr(req.Email)
	if req.Email != nil {
		if _, err := mail.ParseAddress(*req.Email); err != nil {
			return nil, ErrInvalidEmail
		}
	}

	if req.Code != su.Code {
		existing, err := s.repo.FindByCode(ctx, req.Code)
		if err == nil && existing != nil && existing.ID != id {
			return nil, ErrServiceUnitCodeAlreadyExists
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	su.Code = req.Code
	su.Name = req.Name
	su.DepartementID = sanitizeStringPtr(req.DepartementID)
	su.Address = sanitizeStringPtr(req.Address)
	su.Phone = sanitizeStringPtr(req.Phone)
	su.Email = req.Email
	su.Website = sanitizeStringPtr(req.Website)
	su.Description = sanitizeStringPtr(req.Description)
	su.IhsLocationId = sanitizeStringPtr(req.IhsLocationId)
	if req.IsRegistrationTarget != nil {
		su.IsRegistrationTarget = *req.IsRegistrationTarget
	}
	if req.IsActive != nil {
		su.IsActive = *req.IsActive
	}
	if req.Type != nil && *req.Type != "" {
		if *req.Type != enums.ServiceUnitMedical && *req.Type != enums.ServiceUnitNonMedical {
			return nil, errors.New("tipe unit layanan tidak valid (pilihan: medical, nonmedical)")
		}
		su.Type = *req.Type
	}
	if req.StorageID != nil {
		su.StorageID = sanitizeStringPtr(req.StorageID)
	}
	if req.DefaultClassID != nil {
		su.DefaultClassID = sanitizeStringPtr(req.DefaultClassID)
	}
	su.UpdatedBy = operatorID

	updated, err := s.repo.Update(ctx, su)
	if err != nil {
		return nil, translateServiceUnitPGError(err)
	}
	s.writeAudit(ctx, operatorID, "SERVICE_UNIT_UPDATED", updated.ID, nil, updated)
	return updated, nil
}

func (s *service) DeleteServiceUnit(ctx context.Context, id string, operatorID string) error {
	su, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrServiceUnitNotFound
		}
		return err
	}
	if err := s.repo.Delete(ctx, id, operatorID); err != nil {
		return err
	}
	s.writeAudit(ctx, operatorID, "SERVICE_UNIT_DELETED", id, su, nil)
	return nil
}

func (s *service) GetServiceUnitByID(ctx context.Context, id string) (*ServiceUnit, error) {
	su, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrServiceUnitNotFound
		}
		return nil, err
	}
	return su, nil
}

func (s *service) ListServiceUnits(ctx context.Context, params ListParams) ([]ServiceUnit, int64, error) {
	return s.repo.FindAll(ctx, params)
}
