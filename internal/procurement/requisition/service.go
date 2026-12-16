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
	"hosim-go/internal/procurement/supplier"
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
	GetApprovedItemForPO(ctx context.Context, prItemID string) (*ApprovedPRItemInfo, error)
}

// Service mengelola workflow Purchase Requisition (Jalur B).
type Service interface {
	ConversionPort
	procurement.OpenRequisitionQtyReader
	CreateDraft(ctx context.Context, req CreatePRRequest, actor string) (*PRResponse, error)
	UpdateDraft(ctx context.Context, id string, req UpdatePRRequest, actor string) (*PRResponse, error)
	GetByID(ctx context.Context, id string) (*PRResponse, error)
	List(ctx context.Context, params ListParams) ([]PRResponse, int64, error)
	SuggestLowStock(ctx context.Context, filter procurement.LowStockFilter) ([]LowStockSuggestionResponse, int64, error)
	SuggestSmartReorder(ctx context.Context, query SmartReorderQuery) ([]SmartReorderItemResponse, error)
	ListApprovedItemsForWorkbench(ctx context.Context, filter WorkbenchPRItemFilter) ([]WorkbenchPRItemResponse, int64, error)
	Submit(ctx context.Context, id string, actor string) (*PRResponse, error)
	Approve(ctx context.Context, id string, actor string) (*PRResponse, error)
	ApproveWithDecisions(ctx context.Context, id string, req ApprovePRRequest, actor string) (*PRResponse, error)
	CloseItem(ctx context.Context, prID, itemID string, req ClosePRItemRequest, actor string) (*PRResponse, error)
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

// WithOpenOrderQtyReader menyuntikkan pembaca agregasi open PO per item untuk Smart Reorder & PR Workbench.
func WithOpenOrderQtyReader(reader procurement.OpenOrderQtyReader) ServiceOption {
	return func(s *service) { s.openPOReader = reader }
}

// WithSupplierPriceReader menyuntikkan pembaca harga & supplier preferensi dari katalog supplier_items.
func WithSupplierPriceReader(reader supplier.ItemPriceReader) ServiceOption {
	return func(s *service) { s.supplierPriceReader = reader }
}

type service struct {
	repo                Repository
	catalogReader       procurement.CatalogItemReader
	storageReader       procurement.StorageReader
	deptReader          procurement.DepartmentReader
	inventoryPort       procurement.InventoryStockPort
	openPOReader        procurement.OpenOrderQtyReader
	supplierPriceReader supplier.ItemPriceReader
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

	if req.OrderCategory != nil && !req.OrderCategory.IsValid() {
		return nil, ErrInvalidOrderCategory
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
			ProductLineID:   trimPtr(req.ProductLineID),
			OrderCategory:   req.OrderCategory,
			IsCito:          req.IsCito || priority == PRPriorityCito,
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
	if req.OrderCategory != nil && !req.OrderCategory.IsValid() {
		return nil, ErrInvalidOrderCategory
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
		pr.ProductLineID = trimPtr(req.ProductLineID)
		pr.OrderCategory = req.OrderCategory
		pr.IsCito = req.IsCito || priority == PRPriorityCito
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

// GetOpenPRQtyByItems mengembalikan total kuantitas PR terbuka (dalam base unit) per item ID.
func (s *service) GetOpenPRQtyByItems(ctx context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error) {
	return s.repo.AggregateOpenPRQtyByItems(ctx, itemIDs, storageID)
}

// GetApprovedItemForPO membaca satu baris PR APPROVED yang siap dikonversi ke PO oleh modul purchaseorder.
func (s *service) GetApprovedItemForPO(ctx context.Context, prItemID string) (*ApprovedPRItemInfo, error) {
	return s.repo.FindApprovedItemInfo(ctx, strings.TrimSpace(prItemID))
}

// SuggestSmartReorder menghitung saran pengadaan ulang sesuai rumus:
// Qty = max(0, Target(MIN|MAKS) - OnHand(LOCATION|ALL) - OpenPRQty - OpenPOQty).
func (s *service) SuggestSmartReorder(ctx context.Context, query SmartReorderQuery) ([]SmartReorderItemResponse, error) {
	if s.inventoryPort == nil {
		return nil, errors.New("inventory stock port belum tersedia")
	}
	target := strings.ToUpper(strings.TrimSpace(query.Target))
	if target != "MIN" {
		target = "MAKS"
	}
	scope := strings.ToUpper(strings.TrimSpace(query.OnHandScope))
	if scope != "ALL" {
		scope = "LOCATION"
	}
	showMode := strings.ToUpper(strings.TrimSpace(query.ShowMode))
	if showMode != "ALL" {
		showMode = "NEEDED_ONLY"
	}
	limit := query.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}

	balances, err := s.inventoryPort.ListBalancesForReplenishment(ctx, procurement.ReplenishmentFilter{
		StorageID: strings.TrimSpace(query.StorageID),
		OnlyBelow: false,
		Target:    target,
		Limit:     limit,
	})
	if err != nil {
		return nil, err
	}
	if len(balances) == 0 {
		return []SmartReorderItemResponse{}, nil
	}

	seenItems := make(map[string]struct{}, len(balances))
	itemIDs := make([]string, 0, len(balances))
	balByItem := make(map[string]procurement.LowStockSnapshot, len(balances))
	for _, b := range balances {
		if _, ok := seenItems[b.ItemID]; !ok {
			seenItems[b.ItemID] = struct{}{}
			itemIDs = append(itemIDs, b.ItemID)
			balByItem[b.ItemID] = b
		}
	}

	intelMap, err := s.inventoryPort.GetStockIntelligence(ctx, strings.TrimSpace(query.StorageID), itemIDs, query.UsageWindowDays)
	if err != nil {
		return nil, err
	}
	var storagePtr *string
	if sid := strings.TrimSpace(query.StorageID); sid != "" {
		storagePtr = &sid
	}
	openPRMap, err := s.repo.AggregateOpenPRQtyByItems(ctx, itemIDs, storagePtr)
	if err != nil {
		return nil, err
	}
	var openPOMap map[string]decimal.Decimal
	if s.openPOReader != nil {
		openPOMap, err = s.openPOReader.GetOpenPOQtyByItems(ctx, itemIDs, storagePtr)
		if err != nil {
			return nil, err
		}
	}
	var quoteMap map[string]supplier.SupplierItemQuote
	var supFilterPtr *string
	if sup := strings.TrimSpace(query.SupplierID); sup != "" {
		supFilterPtr = &sup
	}
	if s.supplierPriceReader != nil {
		quoteMap, err = s.supplierPriceReader.GetPreferredPricesByItems(ctx, itemIDs, supFilterPtr)
		if err != nil {
			return nil, err
		}
	}

	out := make([]SmartReorderItemResponse, 0, len(itemIDs))
	filterPL := strings.TrimSpace(query.ProductLineID)
	filterCat := strings.ToUpper(strings.TrimSpace(query.OrderCategory))

	for _, itemID := range itemIDs {
		catInfo, err := s.catalogReader.GetPurchasableItem(ctx, itemID)
		if err != nil || catInfo == nil || !catInfo.IsActive || catInfo.ItemType == enums.ItemTypeTariff {
			continue
		}
		if filterPL != "" && (catInfo.ProductLineID == nil || *catInfo.ProductLineID != filterPL) {
			continue
		}
		orderCat := deriveOrderCategory(catInfo)
		if filterCat != "" && string(orderCat) != filterCat {
			continue
		}
		quote, hasQuote := quoteMap[itemID]
		if supFilterPtr != nil && !hasQuote {
			continue
		}
		unit, uErr := resolveUnit(catInfo.Units, "")
		if uErr != nil {
			continue
		}

		bal := balByItem[itemID]
		intel, ok := intelMap[itemID]
		if !ok {
			intel = procurement.StockIntelligenceSnapshot{
				ItemID:         itemID,
				StorageID:      bal.StorageID,
				OnHandLocation: bal.AvailableQuantity,
				OnHandAll:      bal.AvailableQuantity,
				MinStock:       bal.MinStock,
				MaxStock:       bal.MaxStock,
				AvgDailyUsage:  decimal.Zero,
			}
		}

		targetQty := intel.MaxStock
		if target == "MIN" || !targetQty.IsPositive() {
			targetQty = intel.MinStock
		}
		onHand := intel.OnHandLocation
		if scope == "ALL" {
			onHand = intel.OnHandAll
		}
		openPR := openPRMap[itemID]
		openPO := openPOMap[itemID]

		recBase := targetQty.Sub(onHand).Sub(openPR).Sub(openPO)
		if recBase.IsNegative() {
			recBase = decimal.Zero
		}
		if showMode == "NEEDED_ONLY" && !recBase.IsPositive() {
			continue
		}

		orderQty := decimal.Zero
		if recBase.IsPositive() && unit.ConversionFactor.IsPositive() {
			orderQty = recBase.Div(unit.ConversionFactor).Ceil()
		}

		row := SmartReorderItemResponse{
			StorageID:         bal.StorageID,
			ItemID:            itemID,
			ItemCode:          catInfo.Code,
			ItemName:          catInfo.Name,
			ProductLineID:     catInfo.ProductLineID,
			ProductLineName:   catInfo.ProductLineName,
			OrderCategory:     orderCat,
			UnitID:            unit.UnitID,
			UnitName:          unit.UnitName,
			ConversionFactor:  unit.ConversionFactor,
			MinStock:          intel.MinStock,
			MaxStock:          intel.MaxStock,
			AvgDailyUsage:     intel.AvgDailyUsage,
			OnHandLocation:    intel.OnHandLocation,
			OnHandAll:         intel.OnHandAll,
			OpenPRQty:         openPR,
			OpenPOQty:         openPO,
			RecommendedQty:    recBase.Round(4),
			SuggestedOrderQty: orderQty,
			LastUnitPrice:     decimal.Zero,
			Discount1Percent:  decimal.Zero,
			Discount2Percent:  decimal.Zero,
		}
		if hasQuote {
			sid := quote.SupplierID
			row.PreferredSupplierID = &sid
			row.PreferredSupplierCode = quote.SupplierCode
			row.PreferredSupplierName = quote.SupplierName
			row.LastUnitPrice = quote.UnitPrice
			row.Discount1Percent = quote.Discount1Percent
			row.Discount2Percent = quote.Discount2Percent
		}
		out = append(out, row)
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].RecommendedQty.GreaterThan(out[j].RecommendedQty)
	})
	return out, nil
}

// ListApprovedItemsForWorkbench mengembalikan daftar baris PR APPROVED yang masih memiliki sisa qty untuk dikonversi ke PO.
func (s *service) ListApprovedItemsForWorkbench(ctx context.Context, filter WorkbenchPRItemFilter) ([]WorkbenchPRItemResponse, int64, error) {
	rows, total, err := s.repo.ListApprovedItemsForWorkbench(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return []WorkbenchPRItemResponse{}, total, nil
	}

	seen := make(map[string]struct{}, len(rows))
	itemIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if _, ok := seen[r.ItemID]; !ok {
			seen[r.ItemID] = struct{}{}
			itemIDs = append(itemIDs, r.ItemID)
		}
	}

	var intelMap map[string]procurement.StockIntelligenceSnapshot
	if s.inventoryPort != nil {
		intelMap, err = s.inventoryPort.GetStockIntelligence(ctx, strings.TrimSpace(filter.StorageID), itemIDs, 30)
		if err != nil {
			return nil, 0, err
		}
	}
	var storagePtr *string
	if sid := strings.TrimSpace(filter.StorageID); sid != "" {
		storagePtr = &sid
	}
	var openPOMap map[string]decimal.Decimal
	if s.openPOReader != nil {
		openPOMap, err = s.openPOReader.GetOpenPOQtyByItems(ctx, itemIDs, storagePtr)
		if err != nil {
			return nil, 0, err
		}
	}
	var quoteMap map[string]supplier.SupplierItemQuote
	if s.supplierPriceReader != nil {
		quoteMap, err = s.supplierPriceReader.GetPreferredPricesByItems(ctx, itemIDs, nil)
		if err != nil {
			return nil, 0, err
		}
	}

	out := make([]WorkbenchPRItemResponse, len(rows))
	for i, r := range rows {
		catInfo, _ := s.catalogReader.GetPurchasableItem(ctx, r.ItemID)
		orderCat := procurement.OrderCategoryRegular
		if r.OrderCategory != nil && r.OrderCategory.IsValid() {
			orderCat = *r.OrderCategory
		} else if catInfo != nil {
			orderCat = deriveOrderCategory(catInfo)
		}

		intel := intelMap[r.ItemID]
		itemResp := WorkbenchPRItemResponse{
			PRItemID:            r.PRItemID,
			PRID:                r.PRID,
			PRNumber:            r.PRNumber,
			DepartmentID:        r.DepartmentID,
			TargetStorageID:     r.TargetStorageID,
			ProductLineID:       r.ProductLineID,
			PRIsCito:            r.PRIsCito,
			ItemID:              r.ItemID,
			OrderCategory:       orderCat,
			UnitID:              r.UnitID,
			UnitName:            r.UnitName,
			ConversionFactor:    r.ConversionFactor,
			RequestedQty:        r.RequestedQty,
			OrderedQty:          r.OrderedQty,
			RemainingQty:        r.RequestedQty.Sub(r.OrderedQty),
			EstimatedUnitPrice:  r.EstimatedUnitPrice,
			Discount1Percent:    r.Discount1Percent,
			Discount2Percent:    r.Discount2Percent,
			PreferredSupplierID: r.PreferredSupplierID,
			Specifications:      r.Specifications,
			OnHandLocation:      intel.OnHandLocation,
			OnHandAll:           intel.OnHandAll,
			OpenPOQty:           openPOMap[r.ItemID],
			MinStock:            intel.MinStock,
			MaxStock:            intel.MaxStock,
		}
		if catInfo != nil {
			itemResp.ItemCode = catInfo.Code
			itemResp.ItemName = catInfo.Name
		}
		if q, ok := quoteMap[r.ItemID]; ok {
			if itemResp.PreferredSupplierID == nil {
				sid := q.SupplierID
				itemResp.PreferredSupplierID = &sid
			}
			itemResp.PreferredSupplierCode = q.SupplierCode
			itemResp.PreferredSupplierName = q.SupplierName
			if !itemResp.EstimatedUnitPrice.IsPositive() {
				itemResp.EstimatedUnitPrice = q.UnitPrice
			}
		}
		out[i] = itemResp
	}

	if filter.SortByOnHand {
		sort.SliceStable(out, func(i, j int) bool {
			if !out[i].OnHandLocation.Equal(out[j].OnHandLocation) {
				return out[i].OnHandLocation.LessThan(out[j].OnHandLocation)
			}
			return out[i].PRIsCito && !out[j].PRIsCito
		})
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
	return s.ApproveWithDecisions(ctx, id, ApprovePRRequest{}, actor)
}

// ApproveWithDecisions menyetujui PR keseluruhan atau menetapkan keputusan Approve/Reject per baris item secara atomik.
func (s *service) ApproveWithDecisions(ctx context.Context, id string, req ApprovePRRequest, actor string) (*PRResponse, error) {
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

		decisionByID := make(map[string]PRItemDecisionRequest, len(req.Items))
		for _, d := range req.Items {
			pid := strings.TrimSpace(d.PRItemID)
			if pid == "" {
				return ErrInvalidApprovalDecisions
			}
			if _, dup := decisionByID[pid]; dup {
				return ErrInvalidApprovalDecisions
			}
			if !d.Approved && (d.RejectionReason == nil || strings.TrimSpace(*d.RejectionReason) == "") {
				return ErrInvalidApprovalDecisions
			}
			decisionByID[pid] = d
		}

		itemIDSet := make(map[string]struct{}, len(pr.Items))
		for _, it := range pr.Items {
			itemIDSet[it.ID] = struct{}{}
		}
		for pid := range decisionByID {
			if _, ok := itemIDSet[pid]; !ok {
				return ErrPRItemNotFound
			}
		}

		before := ToPRResponse(pr)
		now := time.Now().UTC()

		approvedCount := 0
		var firstRejectReason string
		for i := range pr.Items {
			it := &pr.Items[i]
			approved := true
			var rejReason *string
			if len(decisionByID) > 0 {
				if d, ok := decisionByID[it.ID]; ok {
					approved = d.Approved
					rejReason = trimPtr(d.RejectionReason)
				}
			}
			if approved {
				it.ItemStatus = PRItemStatusApproved
				it.RejectionReason = nil
				approvedCount++
			} else {
				it.ItemStatus = PRItemStatusRejected
				it.RejectionReason = rejReason
				if firstRejectReason == "" && rejReason != nil {
					firstRejectReason = *rejReason
				}
			}
			if err := s.repo.UpdateItem(txCtx, it); err != nil {
				return err
			}
		}

		if len(pr.Items) > 0 && approvedCount == 0 {
			pr.Status = PRStatusRejected
			pr.RejectedAt = &now
			pr.RejectedBy = &op
			if firstRejectReason != "" {
				pr.RejectionReason = &firstRejectReason
			}
		} else {
			pr.Status = PRStatusApproved
			pr.ApprovedAt = &now
			pr.ApprovedBy = &op
		}
		pr.UpdatedAt = now
		pr.UpdatedBy = op

		if err := s.repo.UpdateStatus(txCtx, pr); err != nil {
			return err
		}
		updated = pr
		action := "PR_APPROVE"
		if pr.Status == PRStatusRejected {
			action = "PR_REJECT"
		}
		return s.writeAudit(txCtx, op, action, pr.ID, before, ToPRResponse(pr))
	}); err != nil {
		return nil, err
	}
	res := ToPRResponse(updated)
	return &res, nil
}

// CloseItem menutup sisa kuantitas satu baris item PR berstatus APPROVED agar tidak lagi muncul di antrian PO.
func (s *service) CloseItem(ctx context.Context, prID, itemID string, req ClosePRItemRequest, actor string) (*PRResponse, error) {
	op := normalizeActor(actor)
	var updated *PurchaseRequisition
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		pr, err := s.repo.FindByIDForUpdate(txCtx, prID)
		if err != nil {
			return err
		}
		if pr.Status != PRStatusApproved {
			return ErrPRNotApproved
		}

		targetIdx := -1
		for i := range pr.Items {
			if pr.Items[i].ID == itemID {
				targetIdx = i
				break
			}
		}
		if targetIdx < 0 {
			return ErrPRItemNotFound
		}
		it := &pr.Items[targetIdx]
		if (it.ItemStatus != "" && it.ItemStatus != PRItemStatusApproved) || !it.RemainingQty().IsPositive() {
			return ErrPRItemNotCloseable
		}

		before := ToPRResponse(pr)
		it.ItemStatus = PRItemStatusClosed
		if r := strings.TrimSpace(req.Reason); r != "" {
			it.RejectionReason = &r
		}
		if err := s.repo.UpdateItem(txCtx, it); err != nil {
			return err
		}

		unfinished, err := s.repo.CountUnfinishedItems(txCtx, pr.ID)
		if err != nil {
			return err
		}
		if unfinished == 0 {
			pr.Status = PRStatusConverted
		}
		pr.UpdatedAt = time.Now().UTC()
		pr.UpdatedBy = op
		if err := s.repo.UpdateStatus(txCtx, pr); err != nil {
			return err
		}
		updated = pr
		return s.writeAudit(txCtx, op, "PR_ITEM_CLOSE", pr.ID, before, ToPRResponse(pr))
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

		for i := range pr.Items {
			pr.Items[i].ItemStatus = PRItemStatusRejected
			pr.Items[i].RejectionReason = &cleanReason
			if err := s.repo.UpdateItem(txCtx, &pr.Items[i]); err != nil {
				return err
			}
		}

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
			if prItem.ItemStatus != "" && prItem.ItemStatus != PRItemStatusApproved {
				return ErrPRNotApproved
			}
			if prItem.OrderedQty.Add(req.Quantity).GreaterThan(prItem.RequestedQty) {
				return ErrPRQtyExceeded
			}
			prItem.OrderedQty = prItem.OrderedQty.Add(req.Quantity)
			if prItem.OrderedQty.GreaterThanOrEqual(prItem.RequestedQty) {
				prItem.ItemStatus = PRItemStatusConverted
			} else if prItem.ItemStatus == "" {
				prItem.ItemStatus = PRItemStatusApproved
			}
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
			if prItem.OrderedQty.LessThan(prItem.RequestedQty) && prItem.ItemStatus == PRItemStatusConverted {
				prItem.ItemStatus = PRItemStatusApproved
			}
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
		hundred := decimal.NewFromInt(100)
		if ri.Discount1Percent.IsNegative() || ri.Discount1Percent.GreaterThan(hundred) ||
			ri.Discount2Percent.IsNegative() || ri.Discount2Percent.GreaterThan(hundred) {
			return nil, ErrInvalidDiscountPercent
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
			ItemID:              catItem.ItemID,
			UnitID:              unit.UnitID,
			UnitName:            unit.UnitName,
			ConversionFactor:    unit.ConversionFactor,
			RequestedQty:        ri.RequestedQty,
			OrderedQty:          decimal.Zero,
			EstimatedUnitPrice:  ri.EstimatedUnitPrice.Round(2),
			ItemStatus:          PRItemStatusPending,
			PreferredSupplierID: trimPtr(ri.PreferredSupplierID),
			Discount1Percent:    ri.Discount1Percent.Round(2),
			Discount2Percent:    ri.Discount2Percent.Round(2),
			Specifications:      trimPtr(ri.Specifications),
			Notes:               trimPtr(ri.Notes),
		})
	}
	return items, nil
}

func deriveOrderCategory(cat *procurement.CatalogItemInfo) procurement.OrderCategory {
	if cat == nil {
		return procurement.OrderCategoryRegular
	}
	if cat.MedicationType != nil {
		switch *cat.MedicationType {
		case enums.MedicationTypeNarkotika:
			return procurement.OrderCategoryNarcotic
		case enums.MedicationTypePsikotropika:
			return procurement.OrderCategoryPsychotropic
		case enums.MedicationTypePrekursor:
			return procurement.OrderCategoryPrecursor
		}
	}
	switch cat.ItemType {
	case enums.ItemTypeAsset:
		return procurement.OrderCategoryAsset
	case enums.ItemTypeGeneral:
		return procurement.OrderCategoryNonMedical
	default:
		return procurement.OrderCategoryRegular
	}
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
