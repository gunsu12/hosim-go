package customer

import (
	"context"
	"errors"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/sitecontext"

	"gorm.io/gorm"
)

var (
	ErrCustomerNotFound          = errors.New("customer/penjamin tidak ditemukan")
	ErrCustomerCodeAlreadyExists = errors.New("customer/penjamin dengan kode tersebut sudah terdaftar")
	ErrCustomerImmutable         = errors.New("customer/penjamin ini bersifat sistem/immutable dan tidak boleh dihapus")
	ErrCustomerTypeNotFound      = errors.New("tipe customer/penjamin tidak valid / tidak ditemukan")
	ErrInvalidEmail              = errors.New("format email tidak valid")
	ErrInvalidWebsite            = errors.New("format website tidak valid (harus diawali http:// atau https://)")
	ErrNameRequired              = errors.New("nama customer/penjamin wajib diisi")
	ErrCodeRequired              = errors.New("kode customer/penjamin wajib diisi")
)

type CreateCustomerRequest struct {
	Code           string  `json:"code" binding:"required"`
	Name           string  `json:"name" binding:"required"`
	Address        *string `json:"address"`
	Phone          *string `json:"phone"`
	Email          *string `json:"email"`
	Website        *string `json:"website"`
	ContactPerson  *string `json:"contact_person"`
	RequireCard    *bool   `json:"require_card"`
	Description    *string `json:"description"`
	CustomerTypeID *string `json:"customer_type_id"`
	IsActive       *bool   `json:"is_active"`
}

type UpdateCustomerRequest struct {
	Code           string  `json:"code" binding:"required"`
	Name           string  `json:"name" binding:"required"`
	Address        *string `json:"address"`
	Phone          *string `json:"phone"`
	Email          *string `json:"email"`
	Website        *string `json:"website"`
	ContactPerson  *string `json:"contact_person"`
	RequireCard    *bool   `json:"require_card"`
	Description    *string `json:"description"`
	CustomerTypeID *string `json:"customer_type_id"`
	IsActive       *bool   `json:"is_active"`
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

func validateWebsite(raw *string) (*string, error) {
	sanitized := sanitizeStringPtr(raw)
	if sanitized == nil {
		return nil, nil
	}
	u, err := url.ParseRequestURI(*sanitized)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, ErrInvalidWebsite
	}
	return sanitized, nil
}

type Service interface {
	CreateCustomer(ctx context.Context, req CreateCustomerRequest, operatorID string) (*Customer, error)
	UpdateCustomer(ctx context.Context, id string, req UpdateCustomerRequest, operatorID string) (*Customer, error)
	DeleteCustomer(ctx context.Context, id string, operatorID string) error
	GetCustomerByID(ctx context.Context, id string) (*Customer, error)
	ListCustomers(ctx context.Context, params ListParams) ([]Customer, int64, error)
	ListCustomerTypes(ctx context.Context) ([]CustomerType, error)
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
		ResourceType:  "CUSTOMER",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func (s *service) CreateCustomer(ctx context.Context, req CreateCustomerRequest, operatorID string) (*Customer, error) {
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

	website, err := validateWebsite(req.Website)
	if err != nil {
		return nil, err
	}

	req.CustomerTypeID = sanitizeStringPtr(req.CustomerTypeID)
	if req.CustomerTypeID != nil {
		if _, err := s.repo.FindCustomerTypeByID(ctx, *req.CustomerTypeID); err != nil {
			return nil, ErrCustomerTypeNotFound
		}
	}

	existing, err := s.repo.FindByCode(ctx, req.Code)
	if err == nil && existing != nil {
		return nil, ErrCustomerCodeAlreadyExists
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	requireCard := true
	if req.RequireCard != nil {
		requireCard = *req.RequireCard
	}

	customer := &Customer{
		SiteID:         sitecontext.SiteIDFromContext(ctx),
		Code:           req.Code,
		Name:           req.Name,
		Address:        sanitizeStringPtr(req.Address),
		Phone:          sanitizeStringPtr(req.Phone),
		Email:          req.Email,
		Website:        website,
		ContactPerson:  sanitizeStringPtr(req.ContactPerson),
		RequireCard:    &requireCard,
		Description:    sanitizeStringPtr(req.Description),
		CustomerTypeID: req.CustomerTypeID,
		IsActive:       isActive,
		IsImmutable:    false, // Data immutable sistem hanya dibuat melalui migration/seeder
		CreatedBy:      operatorID,
		UpdatedBy:      operatorID,
	}

	created, err := s.repo.Create(ctx, customer)
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "idx_customers_code") || strings.Contains(err.Error(), "23505") {
			return nil, ErrCustomerCodeAlreadyExists
		}
		return nil, err
	}
	s.writeAudit(ctx, operatorID, "CUSTOMER_CREATED", created.ID, nil, created)
	return created, nil
}

func (s *service) UpdateCustomer(ctx context.Context, id string, req UpdateCustomerRequest, operatorID string) (*Customer, error) {
	customer, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCustomerNotFound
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

	website, err := validateWebsite(req.Website)
	if err != nil {
		return nil, err
	}

	req.CustomerTypeID = sanitizeStringPtr(req.CustomerTypeID)
	if req.CustomerTypeID != nil {
		if _, err := s.repo.FindCustomerTypeByID(ctx, *req.CustomerTypeID); err != nil {
			return nil, ErrCustomerTypeNotFound
		}
	}

	if req.Code != customer.Code {
		existing, err := s.repo.FindByCode(ctx, req.Code)
		if err == nil && existing != nil && existing.ID != id {
			return nil, ErrCustomerCodeAlreadyExists
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	customer.Code = req.Code
	customer.Name = req.Name
	customer.Address = sanitizeStringPtr(req.Address)
	customer.Phone = sanitizeStringPtr(req.Phone)
	customer.Email = req.Email
	customer.Website = website
	customer.ContactPerson = sanitizeStringPtr(req.ContactPerson)
	if req.RequireCard != nil {
		customer.RequireCard = req.RequireCard
	}
	customer.Description = sanitizeStringPtr(req.Description)
	customer.CustomerTypeID = req.CustomerTypeID
	if req.IsActive != nil {
		customer.IsActive = *req.IsActive
	}
	customer.UpdatedBy = operatorID

	updated, err := s.repo.Update(ctx, customer)
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "idx_customers_code") || strings.Contains(err.Error(), "23505") {
			return nil, ErrCustomerCodeAlreadyExists
		}
		return nil, err
	}
	s.writeAudit(ctx, operatorID, "CUSTOMER_UPDATED", updated.ID, nil, updated)
	return updated, nil
}

func (s *service) DeleteCustomer(ctx context.Context, id string, operatorID string) error {
	customer, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCustomerNotFound
		}
		return err
	}

	if customer.IsImmutable {
		return ErrCustomerImmutable
	}

	if err := s.repo.Delete(ctx, id, operatorID); err != nil {
		return err
	}
	s.writeAudit(ctx, operatorID, "CUSTOMER_DELETED", id, customer, nil)
	return nil
}

func (s *service) GetCustomerByID(ctx context.Context, id string) (*Customer, error) {
	customer, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCustomerNotFound
		}
		return nil, err
	}
	return customer, nil
}

func (s *service) ListCustomers(ctx context.Context, params ListParams) ([]Customer, int64, error) {
	return s.repo.FindAll(ctx, params)
}

func (s *service) ListCustomerTypes(ctx context.Context) ([]CustomerType, error) {
	return s.repo.FindAllCustomerTypes(ctx)
}
