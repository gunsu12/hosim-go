package supplier

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/database"
	"hosim-go/internal/procurement"
	"hosim-go/pkg/enums"
)

const defaultPayableCOACode = "2110"

// ActivePOChecker memeriksa apakah supplier masih memiliki Purchase Order aktif melalui modul pemilik PO.
type ActivePOChecker interface {
	HasActiveBySupplier(ctx context.Context, supplierID string) (bool, error)
}

// Reader adalah kontrak baca sempit untuk sub-domain procurement lain (PO & Invoice).
type Reader interface {
	GetSupplierInfo(ctx context.Context, id string) (*SupplierSummary, error)
}

// Service mengelola master data pemasok / PBF rumah sakit (Jalur A).
type Service interface {
	Reader
	Create(ctx context.Context, req CreateSupplierRequest, operator string) (*SupplierResponse, error)
	Update(ctx context.Context, id string, req UpdateSupplierRequest, operator string) (*SupplierResponse, error)
	Delete(ctx context.Context, id string, operator string) error
	GetByID(ctx context.Context, id string) (*SupplierResponse, error)
	List(ctx context.Context, params ListParams) ([]SupplierResponse, int64, error)
}

// ServiceOption mengonfigurasi dependensi opsional untuk Supplier Service.
type ServiceOption func(*service)

// WithTransactionManager menyuntikkan TransactionManager untuk atomisitas mutasi & audit.
func WithTransactionManager(txManager database.TransactionManager) ServiceOption {
	return func(s *service) {
		s.txManager = txManager
	}
}

// WithAuditWriter menyuntikkan AuditWriter untuk mencatat jejak audit master supplier.
func WithAuditWriter(auditWriter audit.AuditWriter) ServiceOption {
	return func(s *service) {
		s.auditWriter = auditWriter
	}
}

// WithActivePOChecker menyuntikkan pengecek PO aktif lintas modul agar supplier tidak membaca tabel purchase_orders secara langsung.
func WithActivePOChecker(checker ActivePOChecker) ServiceOption {
	return func(s *service) {
		s.poChecker = checker
	}
}

type service struct {
	repo            Repository
	accountVerifier procurement.AccountVerifier
	txManager       database.TransactionManager
	auditWriter     audit.AuditWriter
	poChecker       ActivePOChecker
}

// NewService membuat instance Service master supplier.
func NewService(repo Repository, accountVerifier procurement.AccountVerifier, opts ...ServiceOption) Service {
	s := &service{
		repo:            repo,
		accountVerifier: accountVerifier,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *service) runInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *service) writeAudit(ctx context.Context, operator, action, resourceID string, before, after any) error {
	if s.auditWriter == nil {
		return nil
	}
	actor := audit.ResolveActor(ctx, operator)
	return s.auditWriter.Write(ctx, audit.AuditEntry{
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        action,
		ResourceType:  "SUPPLIER",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func (s *service) resolveLiabilityCOA(ctx context.Context, code string) error {
	if s.accountVerifier == nil {
		return nil
	}
	acc, err := s.accountVerifier.ResolvePostableAccountByCode(ctx, code)
	if err != nil {
		return err
	}
	if acc.AccountType != "" && acc.AccountType != enums.AccountTypeLiability {
		return procurement.ErrInvalidAccountType
	}
	return nil
}

func (s *service) Create(ctx context.Context, req CreateSupplierRequest, operator string) (*SupplierResponse, error) {
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	name := strings.TrimSpace(req.Name)
	if code == "" || name == "" {
		return nil, ErrInvalidSupplierInput
	}
	if !req.SupplierType.IsValid() {
		return nil, ErrInvalidSupplierType
	}
	if req.SupplierType == SupplierTypePBFFarmasi && trimPtr(req.PBFLicenseNumber) == nil {
		return nil, ErrPBFLicenseRequired
	}

	termDays := 30
	if req.PaymentTermDays != nil {
		if *req.PaymentTermDays < 0 {
			return nil, ErrInvalidPaymentTerm
		}
		termDays = *req.PaymentTermDays
	}

	coaCode := strings.TrimSpace(req.PayableCOACode)
	if coaCode == "" {
		coaCode = defaultPayableCOACode
	}
	if err := s.resolveLiabilityCOA(ctx, coaCode); err != nil {
		return nil, err
	}

	expDate, err := parseOptionalDate(req.PBFLicenseExpiry)
	if err != nil {
		return nil, err
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	now := time.Now().UTC()
	op := normalizeOperator(operator)
	sup := &Supplier{
		Code:              code,
		Name:              name,
		SupplierType:      req.SupplierType,
		NPWP:              trimPtr(req.NPWP),
		PBFLicenseNumber:  trimPtr(req.PBFLicenseNumber),
		PBFLicenseExpiry:  expDate,
		IsPKP:             req.IsPKP,
		PaymentTermDays:   termDays,
		PayableCOACode:    coaCode,
		Phone:             trimPtr(req.Phone),
		Email:             trimPtr(req.Email),
		Address:           trimPtr(req.Address),
		BankName:          trimPtr(req.BankName),
		BankAccountNumber: trimPtr(req.BankAccountNumber),
		BankAccountHolder: trimPtr(req.BankAccountHolder),
		IsActive:          isActive,
		CreatedAt:         now,
		CreatedBy:         op,
		UpdatedAt:         now,
		UpdatedBy:         op,
	}

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if existing, err := s.repo.FindByCode(txCtx, code); err == nil && existing != nil {
			return ErrSupplierCodeAlreadyExists
		} else if err != nil && !errors.Is(err, ErrSupplierNotFound) {
			return err
		}
		if err := s.repo.Create(txCtx, sup); err != nil {
			if procurement.IsUniqueViolation(err) {
				return ErrSupplierCodeAlreadyExists
			}
			return err
		}
		res := ToResponse(sup)
		return s.writeAudit(txCtx, op, "SUPPLIER_CREATE", sup.ID, nil, res)
	}); err != nil {
		return nil, err
	}

	res := ToResponse(sup)
	return &res, nil
}

func (s *service) Update(ctx context.Context, id string, req UpdateSupplierRequest, operator string) (*SupplierResponse, error) {
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	name := strings.TrimSpace(req.Name)
	if code == "" || name == "" {
		return nil, ErrInvalidSupplierInput
	}
	if !req.SupplierType.IsValid() {
		return nil, ErrInvalidSupplierType
	}
	if req.SupplierType == SupplierTypePBFFarmasi && trimPtr(req.PBFLicenseNumber) == nil {
		return nil, ErrPBFLicenseRequired
	}
	if req.PaymentTermDays != nil && *req.PaymentTermDays < 0 {
		return nil, ErrInvalidPaymentTerm
	}

	expDate, err := parseOptionalDate(req.PBFLicenseExpiry)
	if err != nil {
		return nil, err
	}

	op := normalizeOperator(operator)
	var updated *Supplier
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		sup, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		before := ToResponse(sup)

		if code != sup.Code {
			if existing, err := s.repo.FindByCode(txCtx, code); err == nil && existing != nil && existing.ID != id {
				return ErrSupplierCodeAlreadyExists
			} else if err != nil && !errors.Is(err, ErrSupplierNotFound) {
				return err
			}
		}

		if req.PaymentTermDays != nil {
			sup.PaymentTermDays = *req.PaymentTermDays
		}

		coaCode := strings.TrimSpace(req.PayableCOACode)
		if coaCode == "" {
			coaCode = sup.PayableCOACode
			if coaCode == "" {
				coaCode = defaultPayableCOACode
			}
		}
		if err := s.resolveLiabilityCOA(txCtx, coaCode); err != nil {
			return err
		}

		sup.Code = code
		sup.Name = name
		sup.SupplierType = req.SupplierType
		sup.NPWP = trimPtr(req.NPWP)
		sup.PBFLicenseNumber = trimPtr(req.PBFLicenseNumber)
		sup.PBFLicenseExpiry = expDate
		sup.IsPKP = req.IsPKP
		sup.PayableCOACode = coaCode
		sup.Phone = trimPtr(req.Phone)
		sup.Email = trimPtr(req.Email)
		sup.Address = trimPtr(req.Address)
		sup.BankName = trimPtr(req.BankName)
		sup.BankAccountNumber = trimPtr(req.BankAccountNumber)
		sup.BankAccountHolder = trimPtr(req.BankAccountHolder)
		if req.IsActive != nil {
			sup.IsActive = *req.IsActive
		}
		sup.UpdatedAt = time.Now().UTC()
		sup.UpdatedBy = op

		if err := s.repo.Update(txCtx, sup); err != nil {
			if procurement.IsUniqueViolation(err) {
				return ErrSupplierCodeAlreadyExists
			}
			return err
		}
		after := ToResponse(sup)
		if err := s.writeAudit(txCtx, op, "SUPPLIER_UPDATE", sup.ID, before, after); err != nil {
			return err
		}
		updated = sup
		return nil
	}); err != nil {
		return nil, err
	}

	res := ToResponse(updated)
	return &res, nil
}

func (s *service) Delete(ctx context.Context, id string, operator string) error {
	op := normalizeOperator(operator)
	return s.runInTx(ctx, func(txCtx context.Context) error {
		sup, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if s.poChecker != nil {
			hasPO, err := s.poChecker.HasActiveBySupplier(txCtx, id)
			if err != nil {
				return err
			}
			if hasPO {
				return ErrSupplierHasActivePO
			}
		}
		before := ToResponse(sup)
		if err := s.repo.SoftDelete(txCtx, id, op); err != nil {
			return err
		}
		return s.writeAudit(txCtx, op, "SUPPLIER_DELETE", id, before, nil)
	})
}

func (s *service) GetByID(ctx context.Context, id string) (*SupplierResponse, error) {
	sup, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToResponse(sup)
	return &res, nil
}

func (s *service) List(ctx context.Context, params ListParams) ([]SupplierResponse, int64, error) {
	rows, total, err := s.repo.List(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	res := make([]SupplierResponse, len(rows))
	for i := range rows {
		res[i] = ToResponse(&rows[i])
	}
	return res, total, nil
}

func (s *service) GetSupplierInfo(ctx context.Context, id string) (*SupplierSummary, error) {
	sup, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &SupplierSummary{
		ID:              sup.ID,
		Code:            sup.Code,
		Name:            sup.Name,
		SupplierType:    sup.SupplierType,
		IsPKP:           sup.IsPKP,
		PaymentTermDays: sup.PaymentTermDays,
		PayableCOACode:  sup.PayableCOACode,
		IsActive:        sup.IsActive,
	}, nil
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*p)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func parseOptionalDate(s *string) (*time.Time, error) {
	trimmed := trimPtr(s)
	if trimmed == nil {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", *trimmed)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidDateFormat, err)
	}
	utc := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return &utc, nil
}

func normalizeOperator(op string) string {
	trimmed := strings.TrimSpace(op)
	if trimmed == "" {
		return "SYSTEM"
	}
	return trimmed
}
