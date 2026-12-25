package site

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"hosim-go/internal/audit"
	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrSiteNotFound            = errors.New("rumah sakit / site tidak ditemukan")
	ErrSiteCodeAlreadyExists   = errors.New("kode site tersebut sudah digunakan oleh rumah sakit lain")
	ErrInvalidSiteCode         = errors.New("kode site harus tepat 4 karakter huruf kapital atau angka (contoh: RS01, RSIA)")
	ErrInvalidSiteType         = errors.New("tipe site tidak valid (pilihan: RSU, RSIA, RSK, KLINIK)")
	ErrInvalidHospitalClass    = errors.New("kelas rumah sakit tidak valid (pilihan: A, B, C, D, NON_KELAS)")
	ErrInvalidTimezone         = errors.New("zona waktu tidak valid (gunakan format IANA, contoh: Asia/Jakarta)")
	ErrInvalidEmail            = errors.New("format email tidak valid")
	ErrNameRequired            = errors.New("nama rumah sakit / site wajib diisi")
	ErrNameTooLong             = errors.New("nama rumah sakit / site maksimal 150 karakter")
	ErrSiteCodeImmutable       = errors.New("kode site tidak dapat diubah karena sudah memiliki data atau transaksi aktif")
	ErrCannotDeleteDefaultSite = errors.New("site default tidak dapat dihapus")
	ErrCannotDeactivateDefault = errors.New("site default tidak dapat dinonaktifkan")
	ErrSiteHasDependencies     = errors.New("tidak dapat menghapus site karena masih memiliki data aktif")
)

const maxSiteNameLen = 150

// Provisioner melakukan auto-provisioning atomik saat site baru dibuat
// (Virtual Transit Storage, customer_types/penjamin immutable, patient_mrn_sequences).
type Provisioner interface {
	ProvisionNewSite(ctx context.Context, siteID string, operator string) error
}

// DependencyChecker memeriksa apakah site masih memiliki data operasional aktif sebelum dihapus.
type DependencyChecker interface {
	FindActiveDependency(ctx context.Context, siteID string) (string, error)
}

// TransactionChecker memeriksa apakah site sudah memiliki transaksi/data yang mengunci kode site.
type TransactionChecker interface {
	HasTransactions(ctx context.Context, siteID string) (bool, error)
}

// CacheInvalidator membersihkan cache middleware site context saat metadata site berubah.
type CacheInvalidator interface {
	InvalidateSite(siteID string)
}

// Option mengatur dependency opsional Service Site.
type Option func(*service)

func WithTransactionManager(tm database.TransactionManager) Option {
	return func(s *service) { s.txManager = tm }
}

func WithAuditWriter(w audit.AuditWriter) Option {
	return func(s *service) { s.auditWriter = w }
}

func WithProvisioner(p Provisioner) Option {
	return func(s *service) { s.provisioner = p }
}

func WithDependencyChecker(d DependencyChecker) Option {
	return func(s *service) { s.depChecker = d }
}

func WithTransactionChecker(t TransactionChecker) Option {
	return func(s *service) { s.txChecker = t }
}

func WithCacheInvalidator(c CacheInvalidator) Option {
	return func(s *service) { s.cacheInvalidator = c }
}

// Service mendefinisikan kontrak aplikasi master Site / Rumah Sakit.
type Service interface {
	ListSites(ctx context.Context, params ListParams) ([]SiteResponse, int64, error)
	GetSiteByID(ctx context.Context, id string) (*SiteResponse, error)
	GetDefaultSite(ctx context.Context) (*SiteResponse, error)
	CreateSite(ctx context.Context, req CreateSiteRequest, operator string) (*SiteResponse, error)
	UpdateSite(ctx context.Context, id string, req UpdateSiteRequest, operator string) (*SiteResponse, error)
	DeleteSite(ctx context.Context, id string, operator string) error
	CloneSiteSetup(ctx context.Context, targetSiteID string, req CloneSetupRequest, operator string) (*CloneSetupResult, error)
}

type service struct {
	repo             Repository
	txManager        database.TransactionManager
	auditWriter      audit.AuditWriter
	provisioner      Provisioner
	depChecker       DependencyChecker
	txChecker        TransactionChecker
	cacheInvalidator CacheInvalidator
	setupCloner      SetupCloner
}

// NewService membuat instance Service Site.
func NewService(repo Repository, opts ...Option) Service {
	s := &service{repo: repo}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *service) ListSites(ctx context.Context, params ListParams) ([]SiteResponse, int64, error) {
	if st := strings.ToUpper(strings.TrimSpace(params.SiteType)); st != "" && !SiteType(st).IsValid() {
		return nil, 0, ErrInvalidSiteType
	}
	rows, total, err := s.repo.List(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	res := make([]SiteResponse, len(rows))
	for i := range rows {
		res[i] = ToSiteResponse(&rows[i])
	}
	return res, total, nil
}

func (s *service) GetSiteByID(ctx context.Context, id string) (*SiteResponse, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrSiteNotFound
	}
	row, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	resp := ToSiteResponse(row)
	return &resp, nil
}

func (s *service) GetDefaultSite(ctx context.Context) (*SiteResponse, error) {
	row, err := s.repo.FindDefault(ctx)
	if err != nil {
		return nil, err
	}
	resp := ToSiteResponse(row)
	return &resp, nil
}

func (s *service) CreateSite(ctx context.Context, req CreateSiteRequest, operator string) (*SiteResponse, error) {
	code, err := ValidateSiteCode(req.Code)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if utf8.RuneCountInString(name) > maxSiteNameLen {
		return nil, ErrNameTooLong
	}
	siteType := SiteType(strings.ToUpper(strings.TrimSpace(string(req.SiteType))))
	if !siteType.IsValid() {
		return nil, ErrInvalidSiteType
	}
	hospitalClass := HospitalClass(strings.ToUpper(strings.TrimSpace(string(req.HospitalClass))))
	if !hospitalClass.IsValid() {
		return nil, ErrInvalidHospitalClass
	}
	email := sanitizePtr(req.Email)
	if email != nil {
		if _, err := mail.ParseAddress(*email); err != nil {
			return nil, ErrInvalidEmail
		}
	}
	tz := strings.TrimSpace(req.Timezone)
	if tz == "" {
		tz = DefaultTimezone
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return nil, ErrInvalidTimezone
	}

	isDefault := false
	if req.IsDefault != nil {
		isDefault = *req.IsDefault
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	if isDefault && !isActive {
		return nil, ErrCannotDeactivateDefault
	}

	op := normalizeOperator(operator)
	var created *Site

	run := func(txCtx context.Context) error {
		if existing, err := s.repo.FindByCode(txCtx, code); err == nil && existing != nil {
			return ErrSiteCodeAlreadyExists
		} else if err != nil && !errors.Is(err, ErrSiteNotFound) {
			return err
		}

		if isDefault {
			if err := s.repo.ClearDefaultFlag(txCtx, ""); err != nil {
				return err
			}
		}

		now := time.Now().UTC()
		entity := &Site{
			Code:              code,
			Name:              name,
			SiteType:          siteType,
			HospitalClass:     hospitalClass,
			KemenkesCode:      sanitizePtr(req.KemenkesCode),
			BPJSPPKCode:       sanitizePtr(req.BPJSPPKCode),
			IHSOrganizationID: sanitizePtr(req.IHSOrganizationID),
			NPWP:              sanitizePtr(req.NPWP),
			Address:           sanitizePtr(req.Address),
			City:              sanitizePtr(req.City),
			Province:          sanitizePtr(req.Province),
			Phone:             sanitizePtr(req.Phone),
			Email:             email,
			Timezone:          tz,
			IsDefault:         isDefault,
			IsActive:          isActive,
			CreatedAt:         now,
			UpdatedAt:         now,
			CreatedBy:         op,
			UpdatedBy:         op,
		}

		if err := s.repo.Create(txCtx, entity); err != nil {
			return translateSitePGError(err)
		}

		if s.provisioner != nil {
			if err := s.provisioner.ProvisionNewSite(txCtx, entity.ID, op); err != nil {
				return fmt.Errorf("gagal melakukan auto-provisioning site baru: %w", err)
			}
		}

		created = entity
		return s.writeAudit(txCtx, op, "SITE_CREATED", entity.ID, nil, ToSiteResponse(entity))
	}

	if s.txManager != nil {
		if err := s.txManager.WithTx(ctx, run); err != nil {
			return nil, err
		}
	} else {
		if err := run(ctx); err != nil {
			return nil, err
		}
	}

	if s.cacheInvalidator != nil && created != nil {
		s.cacheInvalidator.InvalidateSite(created.ID)
	}

	resp := ToSiteResponse(created)
	return &resp, nil
}

func (s *service) UpdateSite(ctx context.Context, id string, req UpdateSiteRequest, operator string) (*SiteResponse, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, ErrSiteNotFound
	}
	code, err := ValidateSiteCode(req.Code)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, ErrNameRequired
	}
	if utf8.RuneCountInString(name) > maxSiteNameLen {
		return nil, ErrNameTooLong
	}
	siteType := SiteType(strings.ToUpper(strings.TrimSpace(string(req.SiteType))))
	if !siteType.IsValid() {
		return nil, ErrInvalidSiteType
	}
	hospitalClass := HospitalClass(strings.ToUpper(strings.TrimSpace(string(req.HospitalClass))))
	if !hospitalClass.IsValid() {
		return nil, ErrInvalidHospitalClass
	}
	email := sanitizePtr(req.Email)
	if email != nil {
		if _, err := mail.ParseAddress(*email); err != nil {
			return nil, ErrInvalidEmail
		}
	}
	tz := strings.TrimSpace(req.Timezone)
	if tz == "" {
		tz = DefaultTimezone
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return nil, ErrInvalidTimezone
	}

	op := normalizeOperator(operator)
	var updated *Site

	run := func(txCtx context.Context) error {
		existing, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		before := ToSiteResponse(existing)

		if code != existing.Code {
			if s.txChecker != nil {
				hasTx, err := s.txChecker.HasTransactions(txCtx, id)
				if err != nil {
					return err
				}
				if hasTx {
					return ErrSiteCodeImmutable
				}
			}
			if other, err := s.repo.FindByCode(txCtx, code); err == nil && other != nil && other.ID != id {
				return ErrSiteCodeAlreadyExists
			} else if err != nil && !errors.Is(err, ErrSiteNotFound) {
				return err
			}
		}

		isDefault := existing.IsDefault
		if req.IsDefault != nil {
			isDefault = *req.IsDefault
		}
		isActive := existing.IsActive
		if req.IsActive != nil {
			isActive = *req.IsActive
		}
		if (existing.IsDefault || isDefault) && !isActive {
			return ErrCannotDeactivateDefault
		}

		if isDefault && !existing.IsDefault {
			if err := s.repo.ClearDefaultFlag(txCtx, id); err != nil {
				return err
			}
		}

		existing.Code = code
		existing.Name = name
		existing.SiteType = siteType
		existing.HospitalClass = hospitalClass
		existing.KemenkesCode = sanitizePtr(req.KemenkesCode)
		existing.BPJSPPKCode = sanitizePtr(req.BPJSPPKCode)
		existing.IHSOrganizationID = sanitizePtr(req.IHSOrganizationID)
		existing.NPWP = sanitizePtr(req.NPWP)
		existing.Address = sanitizePtr(req.Address)
		existing.City = sanitizePtr(req.City)
		existing.Province = sanitizePtr(req.Province)
		existing.Phone = sanitizePtr(req.Phone)
		existing.Email = email
		existing.Timezone = tz
		existing.IsDefault = isDefault
		existing.IsActive = isActive
		existing.UpdatedAt = time.Now().UTC()
		existing.UpdatedBy = op

		if err := s.repo.Update(txCtx, existing); err != nil {
			return translateSitePGError(err)
		}

		updated = existing
		return s.writeAudit(txCtx, op, "SITE_UPDATED", existing.ID, before, ToSiteResponse(existing))
	}

	if s.txManager != nil {
		if err := s.txManager.WithTx(ctx, run); err != nil {
			return nil, err
		}
	} else {
		if err := run(ctx); err != nil {
			return nil, err
		}
	}

	if s.cacheInvalidator != nil && updated != nil {
		s.cacheInvalidator.InvalidateSite(updated.ID)
	}

	resp := ToSiteResponse(updated)
	return &resp, nil
}

func (s *service) DeleteSite(ctx context.Context, id string, operator string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return ErrSiteNotFound
	}
	op := normalizeOperator(operator)

	run := func(txCtx context.Context) error {
		existing, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if existing.IsDefault {
			return ErrCannotDeleteDefaultSite
		}
		if s.depChecker != nil {
			dep, err := s.depChecker.FindActiveDependency(txCtx, id)
			if err != nil {
				return err
			}
			if strings.TrimSpace(dep) != "" {
				return fmt.Errorf("%w: %s", ErrSiteHasDependencies, dep)
			}
		}

		before := ToSiteResponse(existing)
		if err := s.repo.SoftDelete(txCtx, id, op); err != nil {
			return err
		}
		return s.writeAudit(txCtx, op, "SITE_DELETED", id, before, nil)
	}

	if s.txManager != nil {
		if err := s.txManager.WithTx(ctx, run); err != nil {
			return err
		}
	} else {
		if err := run(ctx); err != nil {
			return err
		}
	}

	if s.cacheInvalidator != nil {
		s.cacheInvalidator.InvalidateSite(id)
	}
	return nil
}

func (s *service) writeAudit(ctx context.Context, operator, action, resourceID string, before, after any) error {
	if s.auditWriter == nil {
		return nil
	}
	actor := audit.ResolveActor(ctx, operator)
	// Audit manajemen master sites adalah event global (site_id = NULL)
	globalCtx := sitecontext.WithScope(ctx, sitecontext.Scope{})
	return s.auditWriter.Write(globalCtx, audit.AuditEntry{
		SiteID:        nil,
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        action,
		ResourceType:  "SITE",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func translateSitePGError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	if pgErr.Code == "23505" && strings.Contains(strings.ToLower(pgErr.ConstraintName), "code") {
		return ErrSiteCodeAlreadyExists
	}
	return err
}

func sanitizePtr(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func normalizeOperator(operator string) string {
	op := strings.TrimSpace(operator)
	if op == "" {
		return "SYSTEM"
	}
	return op
}
