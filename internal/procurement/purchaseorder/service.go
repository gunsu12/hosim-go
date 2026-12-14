package purchaseorder

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"hosim-go/internal/audit"
	"hosim-go/internal/database"
	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/requisition"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

// OrderItemForReceipt adalah snapshot baris PO yang dibutuhkan modul receipt saat membuat/memposting GRN.
type OrderItemForReceipt struct {
	POItemID         string
	ItemID           string
	UnitID           string
	UnitName         string
	ConversionFactor decimal.Decimal
	OrderedQty       decimal.Decimal
	ReceivedQty      decimal.Decimal
	RemainingQty     decimal.Decimal
	UnitHNA          decimal.Decimal
	UnitPrice        decimal.Decimal
	DiscountPercent  decimal.Decimal
	DiscountAmount   decimal.Decimal
	TaxPercent       decimal.Decimal
}

// OrderForReceipt adalah snapshot header & baris PO untuk validasi GRN.
type OrderForReceipt struct {
	POID             string
	PONumber         string
	SupplierID       string
	TargetStorageID  *string
	IsTaxCapitalized bool
	Status           POStatus
	Items            []OrderItemForReceipt
}

// ReceiptLineAllocation merepresentasikan alokasi qty yang diterima pada satu baris PO.
type ReceiptLineAllocation struct {
	POItemID    string
	ReceivedQty decimal.Decimal
}

// ReturnLineAllocation merepresentasikan alokasi qty retur barang pada satu baris PO.
type ReturnLineAllocation struct {
	POItemID    string
	ReturnedQty decimal.Decimal
}

// ApplyReceiptCommand adalah perintah update received_qty dan status PO secara atomik saat GRN di-post.
type ApplyReceiptCommand struct {
	POID  string
	Lines []ReceiptLineAllocation
	Actor string
}

// OrderAfterReceipt adalah ringkasan status PO setelah GRN di-post.
type OrderAfterReceipt struct {
	POID     string
	PONumber string
	NewState POStatus
}

// ReceiptOrderPort adalah kontrak sempit yang diekspos purchaseorder ke modul receipt.
type ReceiptOrderPort interface {
	GetOrderForReceipt(ctx context.Context, poID string) (*OrderForReceipt, error)
	ApplyReceiptQuantities(ctx context.Context, cmd ApplyReceiptCommand) (*OrderAfterReceipt, error)
	ApplyReturnQuantities(ctx context.Context, lines []ReturnLineAllocation, actor string) error
}

// Service mengelola workflow Purchase Order / Surat Pesanan (Jalur B).
type Service interface {
	ReceiptOrderPort
	CreateDraft(ctx context.Context, req CreatePORequest, actor string) (*POResponse, error)
	UpdateDraft(ctx context.Context, id string, req UpdatePORequest, actor string) (*POResponse, error)
	GetByID(ctx context.Context, id string) (*POResponse, error)
	List(ctx context.Context, params ListParams) ([]POResponse, int64, error)
	Submit(ctx context.Context, id string, actor string) (*POResponse, error)
	ReturnForRevision(ctx context.Context, id string, reason string, actor string) (*POResponse, error)
	Approve(ctx context.Context, id string, actor string) (*POResponse, error)
	Issue(ctx context.Context, id string, actor string) (*POResponse, error)
	CloseShort(ctx context.Context, id string, reason string, actor string) (*POResponse, error)
	Cancel(ctx context.Context, id string, reason string, actor string) (*POResponse, error)
}

// ServiceOption mengonfigurasi dependensi opsional untuk PO Service.
type ServiceOption func(*service)

// WithTransactionManager menyuntikkan TransactionManager untuk atomisitas transaksi & konversi PR.
func WithTransactionManager(tm database.TransactionManager) ServiceOption {
	return func(s *service) { s.txManager = tm }
}

// WithAuditWriter menyuntikkan AuditWriter untuk jejak audit PO.
func WithAuditWriter(aw audit.AuditWriter) ServiceOption {
	return func(s *service) { s.auditWriter = aw }
}

// WithMakerChecker menegakkan pemisahan pembuat dan penyetuju PO.
func WithMakerChecker(enforce bool) ServiceOption {
	return func(s *service) { s.enforceMakerChecker = enforce }
}

type service struct {
	repo                Repository
	supplierReader      supplier.Reader
	prConversion        requisition.ConversionPort
	catalogReader       procurement.CatalogItemReader
	storageReader       procurement.StorageReader
	txManager           database.TransactionManager
	auditWriter         audit.AuditWriter
	enforceMakerChecker bool
}

// NewService membuat instance Service Purchase Order.
func NewService(
	repo Repository,
	supplierReader supplier.Reader,
	prConversion requisition.ConversionPort,
	catalogReader procurement.CatalogItemReader,
	storageReader procurement.StorageReader,
	opts ...ServiceOption,
) Service {
	s := &service{
		repo:           repo,
		supplierReader: supplierReader,
		prConversion:   prConversion,
		catalogReader:  catalogReader,
		storageReader:  storageReader,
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
		ResourceType:  "PURCHASE_ORDER",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func (s *service) CreateDraft(ctx context.Context, req CreatePORequest, actor string) (*POResponse, error) {
	if !req.OrderCategory.IsValid() {
		return nil, ErrPOInvalidCategory
	}

	sup, err := s.validateSupplierAndStorage(ctx, req.SupplierID, req.TargetStorageID)
	if err != nil {
		return nil, err
	}

	orderDate, err := parseDate(req.OrderDate)
	if err != nil {
		return nil, err
	}
	expDate, err := parseOptionalDate(req.ExpectedDeliveryDate)
	if err != nil {
		return nil, err
	}

	termDays := sup.PaymentTermDays
	if req.PaymentTermDays != nil {
		if *req.PaymentTermDays < 0 {
			return nil, supplier.ErrInvalidPaymentTerm
		}
		termDays = *req.PaymentTermDays
	}

	items, subtotal, discTotal, taxTotal, grandTotal, prConsumes, err := s.buildItemsAndTotals(ctx, req.OrderCategory, req.Items)
	if err != nil {
		return nil, err
	}

	op := normalizeActor(actor)
	now := time.Now().UTC()
	var po *PurchaseOrder

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if len(prConsumes) > 0 && s.prConversion != nil {
			if err := s.prConversion.ConsumeForPO(txCtx, prConsumes, op); err != nil {
				return err
			}
		}

		poNum, err := s.repo.NextNumber(txCtx, orderDate)
		if err != nil {
			return err
		}

		po = &PurchaseOrder{
			PONumber:             poNum,
			SupplierID:           sup.ID,
			OrderCategory:        req.OrderCategory,
			TargetStorageID:      trimPtr(req.TargetStorageID),
			OrderDate:            orderDate,
			ExpectedDeliveryDate: expDate,
			PaymentTermDays:      termDays,
			IsTaxCapitalized:     req.IsTaxCapitalized,
			PharmacistName:       trimPtr(req.PharmacistName),
			PharmacistSIPA:       trimPtr(req.PharmacistSIPA),
			Status:               POStatusDraft,
			Subtotal:             subtotal,
			DiscountAmount:       discTotal,
			TaxAmount:            taxTotal,
			TotalAmount:          grandTotal,
			Notes:                trimPtr(req.Notes),
			CreatedAt:            now,
			CreatedBy:            op,
			UpdatedAt:            now,
			UpdatedBy:            op,
			Items:                items,
		}
		if err := s.repo.Create(txCtx, po); err != nil {
			return err
		}
		return s.writeAudit(txCtx, op, "PO_CREATE", po.ID, nil, ToPOResponse(po))
	}); err != nil {
		return nil, err
	}

	res := ToPOResponse(po)
	return &res, nil
}

func (s *service) UpdateDraft(ctx context.Context, id string, req UpdatePORequest, actor string) (*POResponse, error) {
	if !req.OrderCategory.IsValid() {
		return nil, ErrPOInvalidCategory
	}

	sup, err := s.validateSupplierAndStorage(ctx, req.SupplierID, req.TargetStorageID)
	if err != nil {
		return nil, err
	}

	orderDate, err := parseDate(req.OrderDate)
	if err != nil {
		return nil, err
	}
	expDate, err := parseOptionalDate(req.ExpectedDeliveryDate)
	if err != nil {
		return nil, err
	}

	termDays := sup.PaymentTermDays
	if req.PaymentTermDays != nil {
		if *req.PaymentTermDays < 0 {
			return nil, supplier.ErrInvalidPaymentTerm
		}
		termDays = *req.PaymentTermDays
	}

	items, subtotal, discTotal, taxTotal, grandTotal, prConsumes, err := s.buildItemsAndTotals(ctx, req.OrderCategory, req.Items)
	if err != nil {
		return nil, err
	}

	op := normalizeActor(actor)
	var updated *PurchaseOrder

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		po, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if po.Status != POStatusDraft {
			return ErrPONotDraft
		}
		before := ToPOResponse(po)

		if s.prConversion != nil {
			oldPR := aggregatePRConsumesFromPOItems(po.Items)
			newPR := aggregatePRConsumesMap(prConsumes)
			deltaReleases, deltaConsumes := diffPRConsumes(oldPR, newPR)
			if len(deltaReleases) > 0 {
				if err := s.prConversion.ReleaseForPO(txCtx, deltaReleases, op); err != nil {
					return err
				}
			}
			if len(deltaConsumes) > 0 {
				if err := s.prConversion.ConsumeForPO(txCtx, deltaConsumes, op); err != nil {
					return err
				}
			}
		}

		for i := range items {
			items[i].PurchaseOrderID = po.ID
		}
		po.SupplierID = sup.ID
		po.OrderCategory = req.OrderCategory
		po.TargetStorageID = trimPtr(req.TargetStorageID)
		po.OrderDate = orderDate
		po.ExpectedDeliveryDate = expDate
		po.PaymentTermDays = termDays
		po.IsTaxCapitalized = req.IsTaxCapitalized
		po.PharmacistName = trimPtr(req.PharmacistName)
		po.PharmacistSIPA = trimPtr(req.PharmacistSIPA)
		po.Subtotal = subtotal
		po.DiscountAmount = discTotal
		po.TaxAmount = taxTotal
		po.TotalAmount = grandTotal
		po.Notes = trimPtr(req.Notes)
		po.Items = items
		po.UpdatedAt = time.Now().UTC()
		po.UpdatedBy = op

		if err := s.repo.UpdateDraft(txCtx, po); err != nil {
			return err
		}
		updated = po
		return s.writeAudit(txCtx, op, "PO_UPDATE", po.ID, before, ToPOResponse(po))
	}); err != nil {
		return nil, err
	}

	res := ToPOResponse(updated)
	return &res, nil
}

func (s *service) GetByID(ctx context.Context, id string) (*POResponse, error) {
	po, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToPOResponse(po)
	return &res, nil
}

func (s *service) List(ctx context.Context, params ListParams) ([]POResponse, int64, error) {
	rows, total, err := s.repo.List(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	res := make([]POResponse, len(rows))
	for i := range rows {
		res[i] = ToPOResponse(&rows[i])
	}
	return res, total, nil
}

func (s *service) Submit(ctx context.Context, id string, actor string) (*POResponse, error) {
	op := normalizeActor(actor)
	var updated *PurchaseOrder
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		po, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if po.Status != POStatusDraft {
			return ErrPOInvalidTransition
		}
		if len(po.Items) == 0 {
			return ErrPOEmptyItems
		}
		if requiresPharmacist(po.OrderCategory) {
			if trimPtr(po.PharmacistName) == nil || trimPtr(po.PharmacistSIPA) == nil {
				return ErrPOPharmacistRequired
			}
		}

		before := ToPOResponse(po)
		now := time.Now().UTC()
		po.Status = POStatusSubmitted
		po.SubmittedAt = &now
		po.SubmittedBy = &op
		po.UpdatedAt = now
		po.UpdatedBy = op
		if err := s.repo.UpdateStatus(txCtx, po); err != nil {
			return err
		}
		updated = po
		return s.writeAudit(txCtx, op, "PO_SUBMIT", po.ID, before, ToPOResponse(po))
	}); err != nil {
		return nil, err
	}
	res := ToPOResponse(updated)
	return &res, nil
}

func (s *service) ReturnForRevision(ctx context.Context, id string, reason string, actor string) (*POResponse, error) {
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		return nil, ErrPOReasonRequired
	}
	op := normalizeActor(actor)
	var updated *PurchaseOrder
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		po, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if po.Status != POStatusSubmitted {
			return ErrPOInvalidTransition
		}
		before := ToPOResponse(po)
		now := time.Now().UTC()
		po.Status = POStatusDraft
		po.UpdatedAt = now
		po.UpdatedBy = op
		if err := s.repo.UpdateStatus(txCtx, po); err != nil {
			return err
		}
		updated = po
		return s.writeAudit(txCtx, op, "PO_RETURN_REVISION", po.ID, before, map[string]any{"po": ToPOResponse(po), "reason": cleanReason})
	}); err != nil {
		return nil, err
	}
	res := ToPOResponse(updated)
	return &res, nil
}

func (s *service) Approve(ctx context.Context, id string, actor string) (*POResponse, error) {
	op := normalizeActor(actor)
	var updated *PurchaseOrder
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		po, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if po.Status != POStatusSubmitted {
			return ErrPOInvalidTransition
		}
		if s.enforceMakerChecker && isSameMaker(po, op) {
			return ErrPOMakerCheckerViolation
		}
		before := ToPOResponse(po)
		now := time.Now().UTC()
		po.Status = POStatusApproved
		po.ApprovedAt = &now
		po.ApprovedBy = &op
		po.UpdatedAt = now
		po.UpdatedBy = op
		if err := s.repo.UpdateStatus(txCtx, po); err != nil {
			return err
		}
		updated = po
		return s.writeAudit(txCtx, op, "PO_APPROVE", po.ID, before, ToPOResponse(po))
	}); err != nil {
		return nil, err
	}
	res := ToPOResponse(updated)
	return &res, nil
}

func (s *service) Issue(ctx context.Context, id string, actor string) (*POResponse, error) {
	op := normalizeActor(actor)
	var updated *PurchaseOrder
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		po, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if po.Status != POStatusApproved {
			return ErrPOInvalidTransition
		}
		before := ToPOResponse(po)
		now := time.Now().UTC()
		po.Status = POStatusIssued
		po.IssuedAt = &now
		po.IssuedBy = &op
		po.UpdatedAt = now
		po.UpdatedBy = op
		if err := s.repo.UpdateStatus(txCtx, po); err != nil {
			return err
		}
		updated = po
		return s.writeAudit(txCtx, op, "PO_ISSUE", po.ID, before, ToPOResponse(po))
	}); err != nil {
		return nil, err
	}
	res := ToPOResponse(updated)
	return &res, nil
}

func (s *service) CloseShort(ctx context.Context, id string, reason string, actor string) (*POResponse, error) {
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		return nil, ErrPOReasonRequired
	}
	op := normalizeActor(actor)
	var updated *PurchaseOrder
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		po, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if po.Status != POStatusPartiallyReceived && po.Status != POStatusReceived {
			return ErrPOInvalidTransition
		}
		before := ToPOResponse(po)
		now := time.Now().UTC()
		po.Status = POStatusClosed
		po.ClosedAt = &now
		po.ClosedBy = &op
		po.CloseReason = &cleanReason
		po.UpdatedAt = now
		po.UpdatedBy = op
		if err := s.repo.UpdateStatus(txCtx, po); err != nil {
			return err
		}
		updated = po
		return s.writeAudit(txCtx, op, "PO_CLOSE", po.ID, before, ToPOResponse(po))
	}); err != nil {
		return nil, err
	}
	res := ToPOResponse(updated)
	return &res, nil
}

func (s *service) Cancel(ctx context.Context, id string, reason string, actor string) (*POResponse, error) {
	cleanReason := strings.TrimSpace(reason)
	op := normalizeActor(actor)
	var updated *PurchaseOrder
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		po, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if po.Status != POStatusDraft && po.Status != POStatusApproved && po.Status != POStatusIssued {
			return ErrPOInvalidTransition
		}
		if po.Status != POStatusDraft && cleanReason == "" {
			return ErrPOReasonRequired
		}
		for _, it := range po.Items {
			if it.ReceivedQty.IsPositive() {
				return ErrPOHasReceipts
			}
		}

		before := ToPOResponse(po)
		if s.prConversion != nil {
			oldPR := aggregatePRConsumesFromPOItems(po.Items)
			if len(oldPR) > 0 {
				releases := sortedConsumeMapValues(oldPR)
				if err := s.prConversion.ReleaseForPO(txCtx, releases, op); err != nil {
					return err
				}
			}
		}

		now := time.Now().UTC()
		po.Status = POStatusCancelled
		po.CancelledAt = &now
		po.CancelledBy = &op
		if cleanReason != "" {
			po.CancelReason = &cleanReason
		}
		po.UpdatedAt = now
		po.UpdatedBy = op
		if err := s.repo.UpdateStatus(txCtx, po); err != nil {
			return err
		}
		updated = po
		return s.writeAudit(txCtx, op, "PO_CANCEL", po.ID, before, ToPOResponse(po))
	}); err != nil {
		return nil, err
	}
	res := ToPOResponse(updated)
	return &res, nil
}

// GetOrderForReceipt mengembalikan snapshot PO beserta sisa kuantitas yang dapat diterima.
func (s *service) GetOrderForReceipt(ctx context.Context, poID string) (*OrderForReceipt, error) {
	po, err := s.repo.FindByID(ctx, poID)
	if err != nil {
		return nil, err
	}
	items := make([]OrderItemForReceipt, len(po.Items))
	for i := range po.Items {
		it := &po.Items[i]
		items[i] = OrderItemForReceipt{
			POItemID:         it.ID,
			ItemID:           it.ItemID,
			UnitID:           it.UnitID,
			UnitName:         it.UnitName,
			ConversionFactor: it.ConversionFactor,
			OrderedQty:       it.OrderedQty,
			ReceivedQty:      it.ReceivedQty,
			RemainingQty:     it.RemainingQty(),
			UnitHNA:          it.UnitHNA,
			UnitPrice:        it.UnitPrice,
			DiscountPercent:  it.DiscountPercent,
			DiscountAmount:   it.DiscountAmount,
			TaxPercent:       it.TaxPercent,
		}
	}
	return &OrderForReceipt{
		POID:             po.ID,
		PONumber:         po.PONumber,
		SupplierID:       po.SupplierID,
		TargetStorageID:  po.TargetStorageID,
		IsTaxCapitalized: po.IsTaxCapitalized,
		Status:           po.Status,
		Items:            items,
	}, nil
}

// ApplyReceiptQuantities mengunci baris PO dengan FOR UPDATE, mencegah over-receiving, dan memperbarui status PO.
func (s *service) ApplyReceiptQuantities(ctx context.Context, cmd ApplyReceiptCommand) (*OrderAfterReceipt, error) {
	if len(cmd.Lines) == 0 {
		return nil, ErrPOEmptyItems
	}
	sortedLines := append([]ReceiptLineAllocation(nil), cmd.Lines...)
	sort.Slice(sortedLines, func(i, j int) bool {
		return sortedLines[i].POItemID < sortedLines[j].POItemID
	})
	op := normalizeActor(cmd.Actor)
	var out *OrderAfterReceipt

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		po, err := s.repo.FindByIDForUpdate(txCtx, cmd.POID)
		if err != nil {
			return err
		}
		if po.Status != POStatusIssued && po.Status != POStatusPartiallyReceived {
			return ErrPONotReceivable
		}
		before := ToPOResponse(po)

		for _, alloc := range sortedLines {
			if !alloc.ReceivedQty.IsPositive() {
				return ErrInvalidQuantity
			}
			poItem, err := s.repo.FindItemByIDForUpdate(txCtx, alloc.POItemID)
			if err != nil {
				return err
			}
			if poItem.PurchaseOrderID != po.ID {
				return ErrPOItemNotFound
			}
			if poItem.ReceivedQty.Add(alloc.ReceivedQty).GreaterThan(poItem.OrderedQty) {
				return ErrPOOverReceive
			}
			poItem.ReceivedQty = poItem.ReceivedQty.Add(alloc.ReceivedQty)
			if err := s.repo.UpdateItemQuantities(txCtx, poItem); err != nil {
				return err
			}
		}

		unreceived, err := s.repo.CountUnreceivedItems(txCtx, po.ID)
		if err != nil {
			return err
		}
		if unreceived == 0 {
			po.Status = POStatusReceived
		} else {
			po.Status = POStatusPartiallyReceived
		}
		po.UpdatedAt = time.Now().UTC()
		po.UpdatedBy = op
		if err := s.repo.UpdateStatus(txCtx, po); err != nil {
			return err
		}

		if err := s.writeAudit(txCtx, op, "PO_RECEIPT_APPLIED", po.ID, before, map[string]any{
			"new_status": po.Status,
			"lines":      sortedLines,
		}); err != nil {
			return err
		}

		out = &OrderAfterReceipt{
			POID:     po.ID,
			PONumber: po.PONumber,
			NewState: po.Status,
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return out, nil
}

// ApplyReturnQuantities mencatat kenaikan returned_qty baris PO secara atomik saat retur pembelian diposting.
func (s *service) ApplyReturnQuantities(ctx context.Context, lines []ReturnLineAllocation, actor string) error {
	if len(lines) == 0 {
		return nil
	}
	sortedLines := append([]ReturnLineAllocation(nil), lines...)
	sort.Slice(sortedLines, func(i, j int) bool {
		return sortedLines[i].POItemID < sortedLines[j].POItemID
	})
	op := normalizeActor(actor)

	return s.runInTx(ctx, func(txCtx context.Context) error {
		touchedPOs := make(map[string]struct{})
		for _, alloc := range sortedLines {
			if !alloc.ReturnedQty.IsPositive() {
				return ErrInvalidQuantity
			}
			poItem, err := s.repo.FindItemByIDForUpdate(txCtx, alloc.POItemID)
			if err != nil {
				return err
			}
			if poItem.ReturnedQty.Add(alloc.ReturnedQty).GreaterThan(poItem.ReceivedQty) {
				return ErrPOOverReturn
			}
			poItem.ReturnedQty = poItem.ReturnedQty.Add(alloc.ReturnedQty)
			if err := s.repo.UpdateItemQuantities(txCtx, poItem); err != nil {
				return err
			}
			touchedPOs[poItem.PurchaseOrderID] = struct{}{}
		}

		poIDs := make([]string, 0, len(touchedPOs))
		for poID := range touchedPOs {
			poIDs = append(poIDs, poID)
		}
		sort.Strings(poIDs)
		for _, poID := range poIDs {
			po, err := s.repo.FindByID(txCtx, poID)
			if err != nil {
				return err
			}
			if err := s.writeAudit(txCtx, op, "PO_RETURN_APPLIED", po.ID, nil, map[string]any{
				"po_number": po.PONumber,
				"lines":     sortedLines,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *service) validateSupplierAndStorage(ctx context.Context, supplierID string, storageID *string) (*supplier.SupplierSummary, error) {
	if s.supplierReader == nil {
		return nil, errors.New("supplier reader belum tersedia")
	}
	sup, err := s.supplierReader.GetSupplierInfo(ctx, strings.TrimSpace(supplierID))
	if err != nil {
		return nil, err
	}
	if !sup.IsActive {
		return nil, ErrPOSupplierInactive
	}
	if sid := trimPtr(storageID); sid != nil && s.storageReader != nil {
		st, err := s.storageReader.GetStorageInfo(ctx, *sid)
		if err != nil {
			return nil, err
		}
		if !st.IsActive || st.Type == enums.StorageTypeVirtual {
			return nil, procurement.ErrStorageNotReceivable
		}
	}
	return sup, nil
}

func (s *service) buildItemsAndTotals(
	ctx context.Context,
	cat procurement.OrderCategory,
	reqItems []POItemRequest,
) (
	items []PurchaseOrderItem,
	subtotal, discTotal, taxTotal, grandTotal decimal.Decimal,
	prConsumes []requisition.ConsumeItem,
	err error,
) {
	if len(reqItems) == 0 {
		return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, nil, ErrPOEmptyItems
	}
	if s.catalogReader == nil {
		return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, nil, errors.New("catalog item reader belum tersedia")
	}

	items = make([]PurchaseOrderItem, 0, len(reqItems))
	subtotal = decimal.Zero
	discTotal = decimal.Zero
	taxTotal = decimal.Zero
	grandTotal = decimal.Zero
	itemCache := make(map[string]*procurement.CatalogItemInfo, len(reqItems))
	prConsumeMap := make(map[string]requisition.ConsumeItem)
	hundred := decimal.NewFromInt(100)

	for _, ri := range reqItems {
		if !ri.OrderedQty.IsPositive() {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, nil, ErrInvalidQuantity
		}
		if ri.UnitHNA.IsNegative() || ri.UnitPrice.IsNegative() ||
			ri.DiscountPercent.IsNegative() || ri.DiscountPercent.GreaterThan(hundred) ||
			ri.DiscountAmount.IsNegative() ||
			ri.TaxPercent.IsNegative() || ri.TaxPercent.GreaterThan(hundred) {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, nil, ErrPOInvalidPriceOrDiscount
		}

		itemID := strings.TrimSpace(ri.ItemID)
		catItem, cached := itemCache[itemID]
		if !cached {
			catItem, err = s.catalogReader.GetPurchasableItem(ctx, itemID)
			if err != nil {
				return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, nil, err
			}
			if !catItem.IsActive {
				return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, nil, fmt.Errorf("%w: %s", procurement.ErrItemInactive, catItem.Code)
			}
			if catItem.ItemType == enums.ItemTypeTariff {
				return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, nil, fmt.Errorf("%w: %s", procurement.ErrItemNotPurchasable, catItem.Code)
			}
			itemCache[itemID] = catItem
		}
		if err := validateCategoryRule(cat, catItem); err != nil {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, nil, err
		}

		unit, err := resolveUnit(catItem.Units, strings.TrimSpace(ri.UnitID))
		if err != nil {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, nil, err
		}

		gross := ri.OrderedQty.Mul(ri.UnitPrice).Round(2)
		discAmt := ri.DiscountAmount.Round(2)
		if discAmt.IsZero() && ri.DiscountPercent.IsPositive() {
			discAmt = gross.Mul(ri.DiscountPercent).Div(hundred).Round(2)
		}
		if discAmt.GreaterThan(gross) {
			return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, nil, ErrPOInvalidPriceOrDiscount
		}

		net := gross.Sub(discAmt)
		taxAmt := net.Mul(ri.TaxPercent).Div(hundred).Round(2)
		lineTotal := net.Add(taxAmt)

		subtotal = subtotal.Add(gross)
		discTotal = discTotal.Add(discAmt)
		taxTotal = taxTotal.Add(taxAmt)
		grandTotal = grandTotal.Add(lineTotal)

		var prItemPtr *string
		if ri.PRItemID != nil && strings.TrimSpace(*ri.PRItemID) != "" {
			pid := strings.TrimSpace(*ri.PRItemID)
			prItemPtr = &pid
			existing, seen := prConsumeMap[pid]
			if seen {
				if existing.ItemID != catItem.ItemID || existing.UnitID != unit.UnitID {
					return nil, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, nil, requisition.ErrPRItemMismatch
				}
				existing.Quantity = existing.Quantity.Add(ri.OrderedQty)
				prConsumeMap[pid] = existing
			} else {
				prConsumeMap[pid] = requisition.ConsumeItem{
					PRItemID: pid,
					ItemID:   catItem.ItemID,
					UnitID:   unit.UnitID,
					Quantity: ri.OrderedQty,
				}
			}
		}

		items = append(items, PurchaseOrderItem{
			PRItemID:         prItemPtr,
			ItemID:           catItem.ItemID,
			UnitID:           unit.UnitID,
			UnitName:         unit.UnitName,
			ConversionFactor: unit.ConversionFactor,
			OrderedQty:       ri.OrderedQty,
			UnitHNA:          ri.UnitHNA.Round(2),
			UnitPrice:        ri.UnitPrice.Round(2),
			DiscountPercent:  ri.DiscountPercent.Round(2),
			DiscountAmount:   discAmt,
			TaxPercent:       ri.TaxPercent.Round(2),
			TaxAmount:        taxAmt,
			LineTotal:        lineTotal,
		})
	}

	prConsumes = sortedConsumeMapValues(prConsumeMap)
	return items, subtotal, discTotal, taxTotal, grandTotal, prConsumes, nil
}

func isSameMaker(po *PurchaseOrder, actor string) bool {
	if strings.EqualFold(po.CreatedBy, actor) || strings.EqualFold(po.UpdatedBy, actor) {
		return true
	}
	if po.SubmittedBy != nil && strings.EqualFold(*po.SubmittedBy, actor) {
		return true
	}
	return false
}

func aggregatePRConsumesFromPOItems(poItems []PurchaseOrderItem) map[string]requisition.ConsumeItem {
	agg := make(map[string]requisition.ConsumeItem)
	for _, it := range poItems {
		if it.PRItemID == nil || strings.TrimSpace(*it.PRItemID) == "" {
			continue
		}
		pid := strings.TrimSpace(*it.PRItemID)
		cur, exists := agg[pid]
		if exists {
			cur.Quantity = cur.Quantity.Add(it.OrderedQty)
			agg[pid] = cur
		} else {
			agg[pid] = requisition.ConsumeItem{
				PRItemID: pid,
				ItemID:   it.ItemID,
				UnitID:   it.UnitID,
				Quantity: it.OrderedQty,
			}
		}
	}
	return agg
}

func aggregatePRConsumesMap(items []requisition.ConsumeItem) map[string]requisition.ConsumeItem {
	agg := make(map[string]requisition.ConsumeItem, len(items))
	for _, it := range items {
		cur, exists := agg[it.PRItemID]
		if exists {
			cur.Quantity = cur.Quantity.Add(it.Quantity)
			agg[it.PRItemID] = cur
		} else {
			agg[it.PRItemID] = it
		}
	}
	return agg
}

func diffPRConsumes(oldMap, newMap map[string]requisition.ConsumeItem) (releases, consumes []requisition.ConsumeItem) {
	keySet := make(map[string]struct{}, len(oldMap)+len(newMap))
	for k := range oldMap {
		keySet[k] = struct{}{}
	}
	for k := range newMap {
		keySet[k] = struct{}{}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, pid := range keys {
		oldItem, hasOld := oldMap[pid]
		newItem, hasNew := newMap[pid]
		switch {
		case hasOld && !hasNew:
			if oldItem.Quantity.IsPositive() {
				releases = append(releases, oldItem)
			}
		case !hasOld && hasNew:
			if newItem.Quantity.IsPositive() {
				consumes = append(consumes, newItem)
			}
		case hasOld && hasNew:
			if newItem.Quantity.GreaterThan(oldItem.Quantity) {
				delta := newItem
				delta.Quantity = newItem.Quantity.Sub(oldItem.Quantity)
				consumes = append(consumes, delta)
			} else if oldItem.Quantity.GreaterThan(newItem.Quantity) {
				delta := oldItem
				delta.Quantity = oldItem.Quantity.Sub(newItem.Quantity)
				releases = append(releases, delta)
			}
		}
	}
	return releases, consumes
}

func sortedConsumeMapValues(m map[string]requisition.ConsumeItem) []requisition.ConsumeItem {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]requisition.ConsumeItem, 0, len(keys))
	for _, k := range keys {
		out = append(out, m[k])
	}
	return out
}

func validateCategoryRule(cat procurement.OrderCategory, item *procurement.CatalogItemInfo) error {
	var medType enums.MedicationType
	if item.MedicationType != nil {
		medType = *item.MedicationType
	}

	switch cat {
	case procurement.OrderCategoryNarcotic:
		if item.ItemType != enums.ItemTypeMedication || medType != enums.MedicationTypeNarkotika {
			return fmt.Errorf("%w: SP NARCOTIC hanya boleh berisi obat golongan Narkotika", ErrPOCategoryMismatch)
		}
	case procurement.OrderCategoryPsychotropic:
		if item.ItemType != enums.ItemTypeMedication || medType != enums.MedicationTypePsikotropika {
			return fmt.Errorf("%w: SP PSYCHOTROPIC hanya boleh berisi obat golongan Psikotropika", ErrPOCategoryMismatch)
		}
	case procurement.OrderCategoryPrecursor:
		if item.ItemType != enums.ItemTypeMedication || medType != enums.MedicationTypePrekursor {
			return fmt.Errorf("%w: SP PRECURSOR hanya boleh berisi obat golongan Prekursor", ErrPOCategoryMismatch)
		}
	case procurement.OrderCategoryRegular, procurement.OrderCategoryOOT:
		if item.ItemType != enums.ItemTypeMedication && item.ItemType != enums.ItemTypeGeneral {
			return fmt.Errorf("%w: PO %s hanya untuk obat/BMHP reguler", ErrPOCategoryMismatch, cat)
		}
		if medType == enums.MedicationTypeNarkotika || medType == enums.MedicationTypePsikotropika || medType == enums.MedicationTypePrekursor {
			return fmt.Errorf("%w: obat golongan %s wajib menggunakan Surat Pesanan khusus tersendiri", ErrPOCategoryMismatch, medType)
		}
	case procurement.OrderCategoryAsset:
		if item.ItemType != enums.ItemTypeAsset {
			return fmt.Errorf("%w: PO ASSET hanya boleh berisi item bertipe ASSET", ErrPOCategoryMismatch)
		}
	case procurement.OrderCategoryNonMedical:
		if item.ItemType != enums.ItemTypeGeneral && item.ItemType != enums.ItemTypeAsset {
			return fmt.Errorf("%w: PO NON_MEDICAL tidak boleh berisi obat medis", ErrPOCategoryMismatch)
		}
	}
	return nil
}

func requiresPharmacist(cat procurement.OrderCategory) bool {
	return cat == procurement.OrderCategoryNarcotic ||
		cat == procurement.OrderCategoryPsychotropic ||
		cat == procurement.OrderCategoryPrecursor
}

func resolveUnit(units []procurement.CatalogUnitInfo, unitID string) (procurement.CatalogUnitInfo, error) {
	if len(units) == 0 {
		return procurement.CatalogUnitInfo{}, procurement.ErrPurchaseUnitNotFound
	}
	if unitID != "" {
		for _, u := range units {
			if u.UnitID == unitID {
				if !u.ConversionFactor.IsPositive() {
					return procurement.CatalogUnitInfo{}, procurement.ErrInvalidConversionFactor
				}
				return u, nil
			}
		}
		return procurement.CatalogUnitInfo{}, procurement.ErrPurchaseUnitNotFound
	}
	for _, u := range units {
		if u.IsPurchaseUnit && u.ConversionFactor.IsPositive() {
			return u, nil
		}
	}
	for _, u := range units {
		if u.IsBaseUnit && u.ConversionFactor.IsPositive() {
			return u, nil
		}
	}
	return units[0], nil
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

func parseDate(s string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %v", ErrInvalidDateFormat, err)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
}

func parseOptionalDate(s *string) (*time.Time, error) {
	p := trimPtr(s)
	if p == nil {
		return nil, nil
	}
	t, err := parseDate(*p)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func normalizeActor(actor string) string {
	a := strings.TrimSpace(actor)
	if a == "" {
		return "SYSTEM"
	}
	return a
}
