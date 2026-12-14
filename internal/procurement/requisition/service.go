package requisition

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
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

// ConsumeItem merepresentasikan pengalokasian kuantitas baris PR ke dalam PO.
type ConsumeItem struct {
	PRItemID string
	ItemID   string
	UnitID   string
	Quantity decimal.Decimal
}

// ConversionPort adalah kontrak sempit yang diekspos requisition ke purchaseorder untuk mengonsumsi dan melepaskan qty PR secara atomik.
type ConversionPort interface {
	ConsumeForPO(ctx context.Context, items []ConsumeItem, actor string) error
	ReleaseForPO(ctx context.Context, items []ConsumeItem, actor string) error
}

// Service mengelola workflow Purchase Requisition (Jalur B).
type Service interface {
	ConversionPort
	CreateDraft(ctx context.Context, req CreatePRRequest, actor string) (*PRResponse, error)
	UpdateDraft(ctx context.Context, id string, req UpdatePRRequest, actor string) (*PRResponse, error)
	GetByID(ctx context.Context, id string) (*PRResponse, error)
	List(ctx context.Context, params ListParams) ([]PRResponse, int64, error)
	SuggestLowStock(ctx context.Context, filter procurement.LowStockFilter) ([]LowStockSuggestionResponse, int64, error)
	Submit(ctx context.Context, id string, actor string) (*PRResponse, error)
	Approve(ctx context.Context, id string, actor string) (*PRResponse, error)
	Reject(ctx context.Context, id string, reason string, actor string) (*PRResponse, error)
	Cancel(ctx context.Context, id string, reason string, actor string) (*PRResponse, error)
}

// ServiceOption mengonfigurasi dependensi opsional untuk PR Service.
type ServiceOption func(*service)

// WithTransactionManager menyuntikkan TransactionManager untuk transaksi DB atomik.
func WithTransactionManager(tm database.TransactionManager) ServiceOption {
	return func(s *service) { s.txManager = tm }
}

// WithAuditWriter menyuntikkan AuditWriter untuk jejak audit PR.
func WithAuditWriter(aw audit.AuditWriter) ServiceOption {
	return func(s *service) { s.auditWriter = aw }
}

// WithMakerChecker menegakkan pemisahan pembuat dan penyetuju PR.
func WithMakerChecker(enforce bool) ServiceOption {
	return func(s *service) { s.enforceMakerChecker = enforce }
}

type service struct {
	repo                Repository
	catalogReader       procurement.CatalogItemReader
	storageReader       procurement.StorageReader
	deptReader          procurement.DepartmentReader
	inventoryPort       procurement.InventoryStockPort
	txManager           database.TransactionManager
	auditWriter         audit.AuditWriter
	enforceMakerChecker bool
}

// NewService membuat instance Service Purchase Requisition.
func NewService(
	repo Repository,
	catalogReader procurement.CatalogItemReader,
	storageReader procurement.StorageReader,
	deptReader procurement.DepartmentReader,
	inventoryPort procurement.InventoryStockPort,
	opts ...ServiceOption,
) Service {
	s := &service{
		repo:          repo,
		catalogReader: catalogReader,
		storageReader: storageReader,
		deptReader:    deptReader,
		inventoryPort: inventoryPort,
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
		ResourceType:  "PURCHASE_REQUISITION",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func (s *service) CreateDraft(ctx context.Context, req CreatePRRequest, actor string) (*PRResponse, error) {
	priority := req.Priority
	if priority == "" {
		priority = PRPriorityNormal
	}
	if !priority.IsValid() {
		return nil, ErrInvalidPriority
	}

	reqDate, err := parseDate(req.RequestDate)
	if err != nil {
		return nil, err
	}
	neededDate, err := parseOptionalDate(req.NeededByDate)
	if err != nil {
		return nil, err
	}

	if err := s.validateHeaderTargets(ctx, req.DepartmentID, req.TargetStorageID); err != nil {
		return nil, err
	}

	items, err := s.buildAndValidateItems(ctx, req.Items)
	if err != nil {
		return nil, err
	}

	op := normalizeActor(actor)
	now := time.Now().UTC()
	var pr *PurchaseRequisition

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		prNum, err := s.repo.NextNumber(txCtx, reqDate)
		if err != nil {
			return err
		}

		pr = &PurchaseRequisition{
			PRNumber:        prNum,
			DepartmentID:    strings.TrimSpace(req.DepartmentID),
			TargetStorageID: trimPtr(req.TargetStorageID),
			RequestDate:     reqDate,
			NeededByDate:    neededDate,
			Priority:        priority,
			Status:          PRStatusDraft,
			Notes:           trimPtr(req.Notes),
			CreatedAt:       now,
			CreatedBy:       op,
			UpdatedAt:       now,
			UpdatedBy:       op,
			Items:           items,
		}
		if err := s.repo.Create(txCtx, pr); err != nil {
			return err
		}
		res := ToPRResponse(pr)
		return s.writeAudit(txCtx, op, "PR_CREATE", pr.ID, nil, res)
	}); err != nil {
		return nil, err
	}

	res := ToPRResponse(pr)
	return &res, nil
}

func (s *service) UpdateDraft(ctx context.Context, id string, req UpdatePRRequest, actor string) (*PRResponse, error) {
	priority := req.Priority
	if priority == "" {
		priority = PRPriorityNormal
	}
	if !priority.IsValid() {
		return nil, ErrInvalidPriority
	}

	reqDate, err := parseDate(req.RequestDate)
	if err != nil {
		return nil, err
	}
	neededDate, err := parseOptionalDate(req.NeededByDate)
	if err != nil {
		return nil, err
	}
	if err := s.validateHeaderTargets(ctx, req.DepartmentID, req.TargetStorageID); err != nil {
		return nil, err
	}
	items, err := s.buildAndValidateItems(ctx, req.Items)
	if err != nil {
		return nil, err
	}

	op := normalizeActor(actor)
	var updated *PurchaseRequisition
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		pr, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if pr.Status != PRStatusDraft {
			return ErrPRNotDraft
		}
		before := ToPRResponse(pr)

		for i := range items {
			items[i].PurchaseRequisitionID = pr.ID
		}
		pr.DepartmentID = strings.TrimSpace(req.DepartmentID)
		pr.TargetStorageID = trimPtr(req.TargetStorageID)
		pr.RequestDate = reqDate
		pr.NeededByDate = neededDate
		pr.Priority = priority
		pr.Notes = trimPtr(req.Notes)
		pr.Items = items
		pr.UpdatedAt = time.Now().UTC()
		pr.UpdatedBy = op

		if err := s.repo.UpdateDraft(txCtx, pr); err != nil {
			return err
		}
		updated = pr
		return s.writeAudit(txCtx, op, "PR_UPDATE", pr.ID, before, ToPRResponse(pr))
	}); err != nil {
		return nil, err
	}

	res := ToPRResponse(updated)
	return &res, nil
}

func (s *service) GetByID(ctx context.Context, id string) (*PRResponse, error) {
	pr, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToPRResponse(pr)
	return &res, nil
}

func (s *service) List(ctx context.Context, params ListParams) ([]PRResponse, int64, error) {
	rows, total, err := s.repo.List(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	res := make([]PRResponse, len(rows))
	for i := range rows {
		res[i] = ToPRResponse(&rows[i])
	}
	return res, total, nil
}

func (s *service) SuggestLowStock(ctx context.Context, filter procurement.LowStockFilter) ([]LowStockSuggestionResponse, int64, error) {
	if s.inventoryPort == nil {
		return nil, 0, errors.New("inventory stock port belum tersedia")
	}
	snaps, total, err := s.inventoryPort.ListLowStock(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	out := make([]LowStockSuggestionResponse, len(snaps))
	for i, snap := range snaps {
		target := snap.MaxStock
		if !target.IsPositive() {
			target = snap.MinStock.Mul(decimal.NewFromInt(2))
		}
		suggested := target.Sub(snap.AvailableQuantity)
		if suggested.IsNegative() {
			suggested = decimal.Zero
		}
		out[i] = LowStockSuggestionResponse{
			StorageID:         snap.StorageID,
			ItemID:            snap.ItemID,
			PhysicalQuantity:  snap.PhysicalQuantity,
			ReservedQuantity:  snap.ReservedQuantity,
			AvailableQuantity: snap.AvailableQuantity,
			MinStock:          snap.MinStock,
			MaxStock:          snap.MaxStock,
			SuggestedQty:      suggested,
		}
	}
	return out, total, nil
}

func (s *service) Submit(ctx context.Context, id string, actor string) (*PRResponse, error) {
	op := normalizeActor(actor)
	var updated *PurchaseRequisition
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		pr, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if pr.Status != PRStatusDraft {
			return ErrPRInvalidTransition
		}
		if len(pr.Items) == 0 {
			return ErrPREmptyItems
		}
		before := ToPRResponse(pr)
		now := time.Now().UTC()
		pr.Status = PRStatusSubmitted
		pr.SubmittedAt = &now
		pr.SubmittedBy = &op
		pr.UpdatedAt = now
		pr.UpdatedBy = op

		if err := s.repo.UpdateStatus(txCtx, pr); err != nil {
			return err
		}
		updated = pr
		return s.writeAudit(txCtx, op, "PR_SUBMIT", pr.ID, before, ToPRResponse(pr))
	}); err != nil {
		return nil, err
	}
	res := ToPRResponse(updated)
	return &res, nil
}

func (s *service) Approve(ctx context.Context, id string, actor string) (*PRResponse, error) {
	op := normalizeActor(actor)
	var updated *PurchaseRequisition
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		pr, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if pr.Status != PRStatusSubmitted {
			return ErrPRInvalidTransition
		}
		if s.enforceMakerChecker && isSameMaker(pr, op) {
			return ErrPRMakerCheckerViolation
		}
		before := ToPRResponse(pr)
		now := time.Now().UTC()
		pr.Status = PRStatusApproved
		pr.ApprovedAt = &now
		pr.ApprovedBy = &op
		pr.UpdatedAt = now
		pr.UpdatedBy = op

		if err := s.repo.UpdateStatus(txCtx, pr); err != nil {
			return err
		}
		updated = pr
		return s.writeAudit(txCtx, op, "PR_APPROVE", pr.ID, before, ToPRResponse(pr))
	}); err != nil {
		return nil, err
	}
	res := ToPRResponse(updated)
	return &res, nil
}

func (s *service) Reject(ctx context.Context, id string, reason string, actor string) (*PRResponse, error) {
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		return nil, ErrPRReasonRequired
	}
	op := normalizeActor(actor)
	var updated *PurchaseRequisition
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		pr, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if pr.Status != PRStatusSubmitted {
			return ErrPRInvalidTransition
		}
		before := ToPRResponse(pr)
		now := time.Now().UTC()
		pr.Status = PRStatusRejected
		pr.RejectedAt = &now
		pr.RejectedBy = &op
		pr.RejectionReason = &cleanReason
		pr.UpdatedAt = now
		pr.UpdatedBy = op

		if err := s.repo.UpdateStatus(txCtx, pr); err != nil {
			return err
		}
		updated = pr
		return s.writeAudit(txCtx, op, "PR_REJECT", pr.ID, before, ToPRResponse(pr))
	}); err != nil {
		return nil, err
	}
	res := ToPRResponse(updated)
	return &res, nil
}

func (s *service) Cancel(ctx context.Context, id string, reason string, actor string) (*PRResponse, error) {
	cleanReason := strings.TrimSpace(reason)
	op := normalizeActor(actor)
	var updated *PurchaseRequisition
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		pr, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if pr.Status != PRStatusDraft && pr.Status != PRStatusApproved {
			return ErrPRInvalidTransition
		}
		if pr.Status == PRStatusApproved {
			if cleanReason == "" {
				return ErrPRReasonRequired
			}
			for _, it := range pr.Items {
				if it.OrderedQty.IsPositive() {
					return ErrPRAlreadyOrdered
				}
			}
		}
		before := ToPRResponse(pr)
		now := time.Now().UTC()
		pr.Status = PRStatusCancelled
		pr.CancelledAt = &now
		pr.CancelledBy = &op
		if cleanReason != "" {
			pr.CancelReason = &cleanReason
		}
		pr.UpdatedAt = now
		pr.UpdatedBy = op

		if err := s.repo.UpdateStatus(txCtx, pr); err != nil {
			return err
		}
		updated = pr
		return s.writeAudit(txCtx, op, "PR_CANCEL", pr.ID, before, ToPRResponse(pr))
	}); err != nil {
		return nil, err
	}
	res := ToPRResponse(updated)
	return &res, nil
}

// ConsumeForPO mengunci baris PR dan menambahkan ordered_qty secara atomik saat konversi PR menjadi PO.
func (s *service) ConsumeForPO(ctx context.Context, items []ConsumeItem, actor string) error {
	if len(items) == 0 {
		return nil
	}
	sorted := sortedConsumeItems(items)
	op := normalizeActor(actor)
	return s.runInTx(ctx, func(txCtx context.Context) error {
		touchedPRs := make(map[string]struct{})
		for _, req := range sorted {
			if !req.Quantity.IsPositive() {
				return ErrInvalidQuantity
			}
			prItem, err := s.repo.FindItemByIDForUpdate(txCtx, req.PRItemID)
			if err != nil {
				return err
			}
			if !matchesConsumeTarget(prItem, req) {
				return ErrPRItemMismatch
			}
			pr, err := s.repo.FindByIDForUpdate(txCtx, prItem.PurchaseRequisitionID)
			if err != nil {
				return err
			}
			if pr.Status != PRStatusApproved {
				return ErrPRNotApproved
			}
			if prItem.OrderedQty.Add(req.Quantity).GreaterThan(prItem.RequestedQty) {
				return ErrPRQtyExceeded
			}
			prItem.OrderedQty = prItem.OrderedQty.Add(req.Quantity)
			if err := s.repo.UpdateItemOrderedQty(txCtx, prItem); err != nil {
				return err
			}
			touchedPRs[pr.ID] = struct{}{}
		}

		for _, prID := range sortedMapKeys(touchedPRs) {
			unfinished, err := s.repo.CountUnfinishedItems(txCtx, prID)
			if err != nil {
				return err
			}
			pr, err := s.repo.FindByIDForUpdate(txCtx, prID)
			if err != nil {
				return err
			}
			before := ToPRResponse(pr)
			if unfinished == 0 && pr.Status != PRStatusConverted {
				pr.Status = PRStatusConverted
				pr.UpdatedAt = time.Now().UTC()
				pr.UpdatedBy = op
				if err := s.repo.UpdateStatus(txCtx, pr); err != nil {
					return err
				}
			}
			if err := s.writeAudit(txCtx, op, "PR_CONSUME_FOR_PO", pr.ID, before, ToPRResponse(pr)); err != nil {
				return err
			}
		}
		return nil
	})
}

// ReleaseForPO melepaskan kembali ordered_qty PR saat draf PO diubah atau dibatalkan.
func (s *service) ReleaseForPO(ctx context.Context, items []ConsumeItem, actor string) error {
	if len(items) == 0 {
		return nil
	}
	sorted := sortedConsumeItems(items)
	op := normalizeActor(actor)
	return s.runInTx(ctx, func(txCtx context.Context) error {
		touchedPRs := make(map[string]struct{})
		for _, req := range sorted {
			if !req.Quantity.IsPositive() {
				return ErrInvalidQuantity
			}
			prItem, err := s.repo.FindItemByIDForUpdate(txCtx, req.PRItemID)
			if err != nil {
				return err
			}
			if !matchesConsumeTarget(prItem, req) {
				return ErrPRItemMismatch
			}
			nextQty := prItem.OrderedQty.Sub(req.Quantity)
			if nextQty.IsNegative() {
				nextQty = decimal.Zero
			}
			prItem.OrderedQty = nextQty
			if err := s.repo.UpdateItemOrderedQty(txCtx, prItem); err != nil {
				return err
			}
			touchedPRs[prItem.PurchaseRequisitionID] = struct{}{}
		}

		for _, prID := range sortedMapKeys(touchedPRs) {
			unfinished, err := s.repo.CountUnfinishedItems(txCtx, prID)
			if err != nil {
				return err
			}
			pr, err := s.repo.FindByIDForUpdate(txCtx, prID)
			if err != nil {
				return err
			}
			before := ToPRResponse(pr)
			if pr.Status == PRStatusConverted && unfinished > 0 {
				pr.Status = PRStatusApproved
				pr.UpdatedAt = time.Now().UTC()
				pr.UpdatedBy = op
				if err := s.repo.UpdateStatus(txCtx, pr); err != nil {
					return err
				}
			}
			if err := s.writeAudit(txCtx, op, "PR_RELEASE_FROM_PO", pr.ID, before, ToPRResponse(pr)); err != nil {
				return err
			}
		}
		return nil
	})
}

func isSameMaker(pr *PurchaseRequisition, actor string) bool {
	if strings.EqualFold(pr.CreatedBy, actor) || strings.EqualFold(pr.UpdatedBy, actor) {
		return true
	}
	if pr.SubmittedBy != nil && strings.EqualFold(*pr.SubmittedBy, actor) {
		return true
	}
	return false
}

func matchesConsumeTarget(prItem *PurchaseRequisitionItem, req ConsumeItem) bool {
	if id := strings.TrimSpace(req.ItemID); id != "" && prItem.ItemID != id {
		return false
	}
	if uid := strings.TrimSpace(req.UnitID); uid != "" && prItem.UnitID != uid {
		return false
	}
	return true
}

func sortedConsumeItems(items []ConsumeItem) []ConsumeItem {
	sorted := append([]ConsumeItem(nil), items...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].PRItemID < sorted[j].PRItemID
	})
	return sorted
}

func sortedMapKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (s *service) validateHeaderTargets(ctx context.Context, deptID string, storageID *string) error {
	if s.deptReader != nil {
		active, err := s.deptReader.IsActiveDepartment(ctx, strings.TrimSpace(deptID))
		if err != nil {
			return err
		}
		if !active {
			return procurement.ErrDepartmentNotFound
		}
	}
	if sid := trimPtr(storageID); sid != nil && s.storageReader != nil {
		st, err := s.storageReader.GetStorageInfo(ctx, *sid)
		if err != nil {
			return err
		}
		if !st.IsActive || st.Type == enums.StorageTypeVirtual {
			return procurement.ErrStorageNotReceivable
		}
	}
	return nil
}

func (s *service) buildAndValidateItems(ctx context.Context, reqItems []RequisitionItemRequest) ([]PurchaseRequisitionItem, error) {
	if len(reqItems) == 0 {
		return nil, ErrPREmptyItems
	}
	if s.catalogReader == nil {
		return nil, errors.New("catalog item reader belum tersedia")
	}
	itemCache := make(map[string]*procurement.CatalogItemInfo, len(reqItems))
	items := make([]PurchaseRequisitionItem, 0, len(reqItems))
	for _, ri := range reqItems {
		if !ri.RequestedQty.IsPositive() {
			return nil, ErrInvalidQuantity
		}
		if ri.EstimatedUnitPrice.IsNegative() {
			return nil, ErrInvalidPrice
		}
		itemID := strings.TrimSpace(ri.ItemID)
		catItem, cached := itemCache[itemID]
		if !cached {
			var err error
			catItem, err = s.catalogReader.GetPurchasableItem(ctx, itemID)
			if err != nil {
				return nil, err
			}
			if !catItem.IsActive {
				return nil, fmt.Errorf("%w: %s", procurement.ErrItemInactive, catItem.Code)
			}
			if catItem.ItemType == enums.ItemTypeTariff {
				return nil, fmt.Errorf("%w: %s", procurement.ErrItemNotPurchasable, catItem.Code)
			}
			itemCache[itemID] = catItem
		}

		unit, err := resolveUnit(catItem.Units, strings.TrimSpace(ri.UnitID))
		if err != nil {
			return nil, err
		}

		items = append(items, PurchaseRequisitionItem{
			ItemID:             catItem.ItemID,
			UnitID:             unit.UnitID,
			UnitName:           unit.UnitName,
			ConversionFactor:   unit.ConversionFactor,
			RequestedQty:       ri.RequestedQty,
			OrderedQty:         decimal.Zero,
			EstimatedUnitPrice: ri.EstimatedUnitPrice.Round(2),
			Notes:              trimPtr(ri.Notes),
		})
	}
	return items, nil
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
