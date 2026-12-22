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

	"github.com/shopspring/decimal"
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

// BatchReader adalah kontrak baca batch supplier untuk menghindari N+1 query lintas modul.
type BatchReader interface {
	GetSuppliersByIDs(ctx context.Context, ids []string) (map[string]SupplierSummary, error)
}

// ItemPriceReader membaca katalog harga & supplier preferensi untuk kebutuhan Smart Reorder, PR, dan PO.
type ItemPriceReader interface {
	GetPreferredPricesByItems(ctx context.Context, itemIDs []string, supplierID *string) (map[string]SupplierItemQuote, error)
}

// Service mengelola master data pemasok / PBF rumah sakit & katalog harga item (Jalur A).
type Service interface {
	Reader
	BatchReader
	ItemPriceReader
	Create(ctx context.Context, req CreateSupplierRequest, operator string) (*SupplierResponse, error)
	Update(ctx context.Context, id string, req UpdateSupplierRequest, operator string) (*SupplierResponse, error)
	Delete(ctx context.Context, id string, operator string) error
	GetByID(ctx context.Context, id string) (*SupplierResponse, error)
	List(ctx context.Context, params ListParams) ([]SupplierResponse, int64, error)

	CreateSupplierItem(ctx context.Context, req UpsertSupplierItemRequest, operator string) (*SupplierItemResponse, error)
	UpdateSupplierItem(ctx context.Context, id string, req UpsertSupplierItemRequest, operator string) (*SupplierItemResponse, error)
	DeleteSupplierItem(ctx context.Context, id, operator string) error
	GetSupplierItemByID(ctx context.Context, id string) (*SupplierItemResponse, error)
	ListSupplierItems(ctx context.Context, params SupplierItemListParams) ([]SupplierItemResponse, int64, error)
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

// WithCatalogReader menyuntikkan pembaca katalog item agar mutasi supplier_items memvalidasi item aktif.
func WithCatalogReader(catalog procurement.CatalogItemReader) ServiceOption {
	return func(s *service) {
		s.catalogReader = catalog
	}
}

type service struct {
	repo            Repository
	accountVerifier procurement.AccountVerifier
	catalogReader   procurement.CatalogItemReader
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

func (s *service) GetSuppliersByIDs(ctx context.Context, ids []string) (map[string]SupplierSummary, error) {
	seen := make(map[string]struct{}, len(ids))
	unique := make([]string, 0, len(ids))
	for _, raw := range ids {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		unique = append(unique, trimmed)
	}
	out := make(map[string]SupplierSummary, len(unique))
	if len(unique) == 0 {
		return out, nil
	}
	rows, err := s.repo.FindByIDs(ctx, unique)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		sup := &rows[i]
		out[sup.ID] = SupplierSummary{
			ID:              sup.ID,
			Code:            sup.Code,
			Name:            sup.Name,
			SupplierType:    sup.SupplierType,
			IsPKP:           sup.IsPKP,
			PaymentTermDays: sup.PaymentTermDays,
			PayableCOACode:  sup.PayableCOACode,
			IsActive:        sup.IsActive,
		}
	}
	return out, nil
}

func validateSupplierItemInput(req UpsertSupplierItemRequest) (decimal.Decimal, int, *time.Time, error) {
	if req.UnitPrice.IsNegative() {
		return decimal.Zero, 0, nil, ErrInvalidUnitPrice
	}
	hundred := decimal.NewFromInt(100)
	if req.Discount1Percent.IsNegative() || req.Discount1Percent.GreaterThan(hundred) ||
		req.Discount2Percent.IsNegative() || req.Discount2Percent.GreaterThan(hundred) {
		return decimal.Zero, 0, nil, ErrInvalidDiscountPercent
	}
	leadTime := 3
	if req.LeadTimeDays != nil {
		if *req.LeadTimeDays < 0 {
			return decimal.Zero, 0, nil, ErrInvalidLeadTime
		}
		leadTime = *req.LeadTimeDays
	}
	minQty := decimal.NewFromInt(1)
	if req.MinOrderQty != nil {
		if !req.MinOrderQty.IsPositive() {
			return decimal.Zero, 0, nil, ErrInvalidMinOrderQty
		}
		minQty = *req.MinOrderQty
	}
	quotedDate, err := parseOptionalDate(req.LastQuotedDate)
	if err != nil {
		return decimal.Zero, 0, nil, err
	}
	return minQty, leadTime, quotedDate, nil
}

// CreateSupplierItem menambahkan katalog harga supplier untuk satu item katalog RS.
func (s *service) CreateSupplierItem(ctx context.Context, req UpsertSupplierItemRequest, operator string) (*SupplierItemResponse, error) {
	minQty, leadTime, quotedDate, err := validateSupplierItemInput(req)
	if err != nil {
		return nil, err
	}
	sup, err := s.repo.FindByID(ctx, strings.TrimSpace(req.SupplierID))
	if err != nil {
		return nil, err
	}
	var itemCode, itemName string
	if s.catalogReader != nil {
		info, err := s.catalogReader.GetPurchasableItem(ctx, strings.TrimSpace(req.ItemID))
		if err != nil {
			return nil, err
		}
		itemCode = info.Code
		itemName = info.Name
	}

	if existing, err := s.repo.FindSupplierItemBySupplierAndItem(ctx, sup.ID, strings.TrimSpace(req.ItemID)); err == nil && existing != nil {
		return nil, ErrDuplicateSupplierItem
	} else if err != nil && !errors.Is(err, ErrSupplierItemNotFound) {
		return nil, err
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	op := normalizeOperator(operator)
	now := time.Now().UTC()
	si := &SupplierItem{
		SupplierID:       sup.ID,
		ItemID:           strings.TrimSpace(req.ItemID),
		UnitID:           trimPtr(req.UnitID),
		SupplierItemCode: trimPtr(req.SupplierItemCode),
		SupplierItemName: trimPtr(req.SupplierItemName),
		UnitPrice:        req.UnitPrice.Round(2),
		Discount1Percent: req.Discount1Percent.Round(2),
		Discount2Percent: req.Discount2Percent.Round(2),
		LeadTimeDays:     leadTime,
		MinOrderQty:      minQty.Round(4),
		IsPreferred:      req.IsPreferred,
		IsActive:         isActive,
		LastQuotedDate:   quotedDate,
		Notes:            trimPtr(req.Notes),
		CreatedAt:        now,
		CreatedBy:        op,
		UpdatedAt:        now,
		UpdatedBy:        op,
	}

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if err := s.repo.CreateSupplierItem(txCtx, si); err != nil {
			return err
		}
		if si.IsPreferred {
			if err := s.repo.ClearPreferredByItemExcept(txCtx, si.ItemID, si.ID, op); err != nil {
				return err
			}
		}
		return s.writeAudit(txCtx, op, "SUPPLIER_ITEM_CREATE", si.ID, nil, ToSupplierItemResponse(si))
	}); err != nil {
		return nil, err
	}

	res := ToSupplierItemResponse(si)
	res.SupplierCode = sup.Code
	res.SupplierName = sup.Name
	res.ItemCode = itemCode
	res.ItemName = itemName
	return &res, nil
}

// UpdateSupplierItem memperbarui katalog harga, diskon bertingkat, lead time, dan flag preferred supplier item.
func (s *service) UpdateSupplierItem(ctx context.Context, id string, req UpsertSupplierItemRequest, operator string) (*SupplierItemResponse, error) {
	minQty, leadTime, quotedDate, err := validateSupplierItemInput(req)
	if err != nil {
		return nil, err
	}
	sup, err := s.repo.FindByID(ctx, strings.TrimSpace(req.SupplierID))
	if err != nil {
		return nil, err
	}
	if s.catalogReader != nil {
		if _, err := s.catalogReader.GetPurchasableItem(ctx, strings.TrimSpace(req.ItemID)); err != nil {
			return nil, err
		}
	}

	op := normalizeOperator(operator)
	var res SupplierItemResponse
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		si, err := s.repo.FindSupplierItemByID(txCtx, id)
		if err != nil {
			return err
		}
		if dup, err := s.repo.FindSupplierItemBySupplierAndItem(txCtx, sup.ID, strings.TrimSpace(req.ItemID)); err == nil && dup != nil && dup.ID != id {
			return ErrDuplicateSupplierItem
		} else if err != nil && !errors.Is(err, ErrSupplierItemNotFound) {
			return err
		}

		before := ToSupplierItemResponse(si)
		si.SupplierID = sup.ID
		si.ItemID = strings.TrimSpace(req.ItemID)
		si.UnitID = trimPtr(req.UnitID)
		si.SupplierItemCode = trimPtr(req.SupplierItemCode)
		si.SupplierItemName = trimPtr(req.SupplierItemName)
		si.UnitPrice = req.UnitPrice.Round(2)
		si.Discount1Percent = req.Discount1Percent.Round(2)
		si.Discount2Percent = req.Discount2Percent.Round(2)
		si.LeadTimeDays = leadTime
		si.MinOrderQty = minQty.Round(4)
		si.IsPreferred = req.IsPreferred
		if req.IsActive != nil {
			si.IsActive = *req.IsActive
		}
		si.LastQuotedDate = quotedDate
		si.Notes = trimPtr(req.Notes)
		si.UpdatedAt = time.Now().UTC()
		si.UpdatedBy = op

		if err := s.repo.UpdateSupplierItem(txCtx, si); err != nil {
			return err
		}
		if si.IsPreferred {
			if err := s.repo.ClearPreferredByItemExcept(txCtx, si.ItemID, si.ID, op); err != nil {
				return err
			}
		}
		res = ToSupplierItemResponse(si)
		res.SupplierCode = sup.Code
		res.SupplierName = sup.Name
		return s.writeAudit(txCtx, op, "SUPPLIER_ITEM_UPDATE", si.ID, before, res)
	}); err != nil {
		return nil, err
	}
	return &res, nil
}

// DeleteSupplierItem menghapus lunak katalog harga supplier item.
func (s *service) DeleteSupplierItem(ctx context.Context, id, operator string) error {
	op := normalizeOperator(operator)
	return s.runInTx(ctx, func(txCtx context.Context) error {
		si, err := s.repo.FindSupplierItemByID(txCtx, id)
		if err != nil {
			return err
		}
		before := ToSupplierItemResponse(si)
		if err := s.repo.SoftDeleteSupplierItem(txCtx, id, op); err != nil {
			return err
		}
		return s.writeAudit(txCtx, op, "SUPPLIER_ITEM_DELETE", id, before, nil)
	})
}

// GetSupplierItemByID membaca detail satu entri katalog harga supplier item.
func (s *service) GetSupplierItemByID(ctx context.Context, id string) (*SupplierItemResponse, error) {
	si, err := s.repo.FindSupplierItemByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToSupplierItemResponse(si)
	if sup, err := s.repo.FindByID(ctx, si.SupplierID); err == nil && sup != nil {
		res.SupplierCode = sup.Code
		res.SupplierName = sup.Name
	}
	return &res, nil
}

// ListSupplierItems membaca daftar katalog harga item per supplier secara terpaginasi.
func (s *service) ListSupplierItems(ctx context.Context, params SupplierItemListParams) ([]SupplierItemResponse, int64, error) {
	return s.repo.ListSupplierItems(ctx, params)
}

// GetPreferredPricesByItems mengembalikan harga & supplier preferensi untuk daftar item ID.
func (s *service) GetPreferredPricesByItems(ctx context.Context, itemIDs []string, supplierID *string) (map[string]SupplierItemQuote, error) {
	return s.repo.FindBestQuotesByItems(ctx, itemIDs, supplierID)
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
