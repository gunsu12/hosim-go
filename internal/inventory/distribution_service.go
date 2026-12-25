package inventory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"uuid"

	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

func (s *service) resolveVirtualTransitStorage(ctx context.Context) (*StorageInfo, error) {
	if s.virtualStorageResolver == nil {
		return nil, ErrVirtualStorageNotFound
	}
	info, err := s.virtualStorageResolver.GetVirtualTransitStorage(ctx)
	if err != nil {
		return nil, err
	}
	if activeSiteID := sitecontext.SiteIDFromContext(ctx); activeSiteID != "" && info.SiteID != "" && info.SiteID != activeSiteID {
		return nil, ErrCrossSiteOperationNotAllowed
	}
	return info, nil
}

func (s *service) ensureStockableItem(ctx context.Context, itemID string) error {
	if s.catalogReader == nil {
		return nil
	}
	ci, err := s.catalogReader.GetStockableItem(ctx, itemID)
	if err != nil {
		return err
	}
	if ci.ItemType != enums.ItemTypeMedication && ci.ItemType != enums.ItemTypeGeneral {
		return fmt.Errorf("%w: %s (%s)", ErrOpnameItemNotStockable, ci.Code, ci.ItemType)
	}
	return nil
}

func (s *service) validateDistributionRequestItems(ctx context.Context, reqItems []DistributionRequestItemInput) ([]DistributionRequestItem, error) {
	if len(reqItems) == 0 {
		return nil, ErrDistributionRequestEmptyItems
	}
	seen := make(map[string]struct{}, len(reqItems))
	items := make([]DistributionRequestItem, 0, len(reqItems))
	for _, ri := range reqItems {
		itemID := strings.TrimSpace(ri.ItemID)
		if itemID == "" {
			return nil, ErrInvalidReference
		}
		if _, exists := seen[itemID]; exists {
			return nil, fmt.Errorf("%w: %s", ErrDistributionRequestDuplicateItem, itemID)
		}
		seen[itemID] = struct{}{}
		if !ri.RequestedQty.IsPositive() {
			return nil, ErrInvalidQuantity
		}
		if err := s.ensureStockableItem(ctx, itemID); err != nil {
			return nil, err
		}
		items = append(items, DistributionRequestItem{
			ID:           uuid.NewV7().String(),
			ItemID:       itemID,
			RequestedQty: ri.RequestedQty,
			DeliveredQty: decimal.Zero,
			ConfirmedQty: decimal.Zero,
			Notes:        trimOpsPtr(ri.Notes),
		})
	}
	return items, nil
}

// ==================== Distribution Requests (DRQ) ====================

func (s *service) CreateDistributionRequest(ctx context.Context, req CreateDistributionRequestPayload, actor string) (*DistributionRequestResponse, error) {
	fromID := strings.TrimSpace(req.FromStorageID)
	toID := strings.TrimSpace(req.ToStorageID)
	if fromID == "" || toID == "" {
		return nil, ErrInvalidReference
	}
	if fromID == toID {
		return nil, ErrDistributionRequestSameStorage
	}
	reqDate, err := parseOpsDate(req.RequestDate)
	if err != nil {
		return nil, err
	}
	priority := req.Priority
	if !priority.IsValid() {
		priority = TransferPriorityNormal
	}
	if err := s.ensureReceivableStorage(ctx, fromID); err != nil {
		return nil, err
	}
	if err := s.ensureReceivableStorage(ctx, toID); err != nil {
		return nil, err
	}
	items, err := s.validateDistributionRequestItems(ctx, req.Items)
	if err != nil {
		return nil, err
	}

	op := normalizeActor(actor)
	var saved *DistributionRequest
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		num, err := s.distRepo.NextDistributionRequestNumber(txCtx, reqDate)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		doc := &DistributionRequest{
			ID:            uuid.NewV7().String(),
			RequestNumber: num,
			FromStorageID: fromID,
			ToStorageID:   toID,
			RequestDate:   reqDate,
			Priority:      priority,
			Status:        DistributionRequestStatusOpen,
			Notes:         trimOpsPtr(req.Notes),
			CreatedAt:     now,
			CreatedBy:     op,
			UpdatedAt:     now,
			UpdatedBy:     op,
			Items:         items,
		}
		for i := range doc.Items {
			doc.Items[i].DistributionRequestID = doc.ID
		}
		if err := s.distRepo.CreateDistributionRequest(txCtx, doc); err != nil {
			return err
		}
		saved = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_REQUEST_CREATED", "DISTRIBUTION_REQUEST", doc.ID, nil, ToDistributionRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionRequestResponse(saved)
	return &res, nil
}

func (s *service) UpdateDistributionRequest(ctx context.Context, id string, req UpdateDistributionRequestPayload, actor string) (*DistributionRequestResponse, error) {
	fromID := strings.TrimSpace(req.FromStorageID)
	toID := strings.TrimSpace(req.ToStorageID)
	if fromID == "" || toID == "" {
		return nil, ErrInvalidReference
	}
	if fromID == toID {
		return nil, ErrDistributionRequestSameStorage
	}
	reqDate, err := parseOpsDate(req.RequestDate)
	if err != nil {
		return nil, err
	}
	priority := req.Priority
	if !priority.IsValid() {
		priority = TransferPriorityNormal
	}
	if err := s.ensureReceivableStorage(ctx, fromID); err != nil {
		return nil, err
	}
	if err := s.ensureReceivableStorage(ctx, toID); err != nil {
		return nil, err
	}
	items, err := s.validateDistributionRequestItems(ctx, req.Items)
	if err != nil {
		return nil, err
	}

	op := normalizeActor(actor)
	var updated *DistributionRequest
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.distRepo.FindDistributionRequestByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != DistributionRequestStatusOpen {
			return ErrDistributionRequestInvalidState
		}
		before := ToDistributionRequestResponse(doc)
		doc.FromStorageID = fromID
		doc.ToStorageID = toID
		doc.RequestDate = reqDate
		doc.Priority = priority
		doc.Notes = trimOpsPtr(req.Notes)
		doc.Items = items
		doc.UpdatedAt = time.Now().UTC()
		doc.UpdatedBy = op
		if err := s.distRepo.UpdateDistributionRequestDraft(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_REQUEST_UPDATED", "DISTRIBUTION_REQUEST", doc.ID, before, ToDistributionRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionRequestResponse(updated)
	return &res, nil
}

func (s *service) GetDistributionRequestByID(ctx context.Context, id string) (*DistributionRequestResponse, error) {
	doc, err := s.distRepo.FindDistributionRequestByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToDistributionRequestResponse(doc)
	return &res, nil
}

func (s *service) ListDistributionRequests(ctx context.Context, params ListDistributionRequestsParams) ([]DistributionRequestResponse, int64, error) {
	rows, total, err := s.distRepo.ListDistributionRequests(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	out := make([]DistributionRequestResponse, len(rows))
	for i := range rows {
		out[i] = ToDistributionRequestResponse(&rows[i])
	}
	return out, total, nil
}

func (s *service) ProposeDistributionRequest(ctx context.Context, id string, actor string) (*DistributionRequestResponse, error) {
	op := normalizeActor(actor)
	var updated *DistributionRequest
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.distRepo.FindDistributionRequestByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != DistributionRequestStatusOpen {
			return ErrDistributionRequestInvalidState
		}
		if len(doc.Items) == 0 {
			return ErrDistributionRequestEmptyItems
		}
		before := ToDistributionRequestResponse(doc)
		now := time.Now().UTC()
		doc.Status = DistributionRequestStatusProposed
		doc.ProposedAt = &now
		doc.ProposedBy = &op
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.distRepo.UpdateDistributionRequestStatus(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_REQUEST_PROPOSED", "DISTRIBUTION_REQUEST", doc.ID, before, ToDistributionRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionRequestResponse(updated)
	return &res, nil
}

func (s *service) RejectDistributionRequest(ctx context.Context, id string, reason string, actor string) (*DistributionRequestResponse, error) {
	r := strings.TrimSpace(reason)
	if r == "" {
		return nil, ErrReasonRequired
	}
	op := normalizeActor(actor)
	var updated *DistributionRequest
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.distRepo.FindDistributionRequestByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != DistributionRequestStatusProposed {
			return ErrDistributionRequestInvalidState
		}
		before := ToDistributionRequestResponse(doc)
		now := time.Now().UTC()
		doc.Status = DistributionRequestStatusRejected
		doc.RejectedAt = &now
		doc.RejectedBy = &op
		doc.RejectionReason = &r
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.distRepo.UpdateDistributionRequestStatus(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_REQUEST_REJECTED", "DISTRIBUTION_REQUEST", doc.ID, before, ToDistributionRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionRequestResponse(updated)
	return &res, nil
}

func (s *service) CloseDistributionRequest(ctx context.Context, id string, reason string, actor string) (*DistributionRequestResponse, error) {
	op := normalizeActor(actor)
	var updated *DistributionRequest
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.distRepo.FindDistributionRequestByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != DistributionRequestStatusProcessed {
			return ErrDistributionRequestInvalidState
		}
		anyDelivered := false
		for i := range doc.Items {
			if doc.Items[i].DeliveredQty.IsPositive() {
				anyDelivered = true
				break
			}
		}
		if !anyDelivered {
			return ErrDistributionRequestCannotClose
		}
		before := ToDistributionRequestResponse(doc)
		now := time.Now().UTC()
		doc.Status = DistributionRequestStatusClosed
		doc.ClosedAt = &now
		doc.ClosedBy = &op
		if r := strings.TrimSpace(reason); r != "" {
			doc.CloseReason = &r
		}
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.distRepo.UpdateDistributionRequestStatus(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_REQUEST_CLOSED", "DISTRIBUTION_REQUEST", doc.ID, before, ToDistributionRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionRequestResponse(updated)
	return &res, nil
}

func (s *service) CancelDistributionRequest(ctx context.Context, id string, reason string, actor string) (*DistributionRequestResponse, error) {
	op := normalizeActor(actor)
	var updated *DistributionRequest
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.distRepo.FindDistributionRequestByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != DistributionRequestStatusOpen && doc.Status != DistributionRequestStatusProposed {
			return ErrDistributionRequestInvalidState
		}
		before := ToDistributionRequestResponse(doc)
		now := time.Now().UTC()
		doc.Status = DistributionRequestStatusCancelled
		doc.CancelledAt = &now
		doc.CancelledBy = &op
		if r := strings.TrimSpace(reason); r != "" {
			doc.CancelReason = &r
		}
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.distRepo.UpdateDistributionRequestStatus(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_REQUEST_CANCELLED", "DISTRIBUTION_REQUEST", doc.ID, before, ToDistributionRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionRequestResponse(updated)
	return &res, nil
}

// ==================== Stock Distributions (DST / Virtual Transit) ====================

func (s *service) ListAvailableBatches(ctx context.Context, storageID, itemID string) ([]AvailableBatchResponse, error) {
	sid := strings.TrimSpace(storageID)
	iid := strings.TrimSpace(itemID)
	if sid == "" || iid == "" {
		return nil, ErrInvalidReference
	}
	if err := s.ensureReceivableStorage(ctx, sid); err != nil {
		return nil, err
	}
	return s.distRepo.ListAvailableBatchesForStorageItem(ctx, sid, iid)
}

func (s *service) resolveDistributionItems(ctx context.Context, fromStorageID string, reqItems []DistributionItemInput, reqItemLimits map[string]decimal.Decimal) ([]StockDistributionItem, error) {
	if len(reqItems) == 0 {
		return nil, ErrDistributionEmptyItems
	}

	resolved := make([]StockDistributionItem, 0, len(reqItems))
	seenBatchKey := make(map[string]struct{}, len(reqItems))
	totalByItem := make(map[string]decimal.Decimal, len(reqItems))

	// Cache available balance per item so multiple batch lines share the same available guard.
	availByItem := make(map[string]decimal.Decimal)
	batchesCache := make(map[string][]AvailableBatchResponse)

	getAvailBatches := func(itemID string) ([]AvailableBatchResponse, decimal.Decimal, error) {
		if list, ok := batchesCache[itemID]; ok {
			return list, availByItem[itemID], nil
		}
		list, err := s.distRepo.ListAvailableBatchesForStorageItem(ctx, fromStorageID, itemID)
		if err != nil {
			return nil, decimal.Zero, err
		}
		avail := decimal.Zero
		if len(list) > 0 {
			avail = list[0].AvailableBalanceQty
		}
		batchesCache[itemID] = list
		availByItem[itemID] = avail
		return list, avail, nil
	}

	addResolved := func(it StockDistributionItem) error {
		key := it.ItemID + "|" + it.BatchNumber + "|" + it.ExpiredDate.Format("2006-01-02")
		if _, dup := seenBatchKey[key]; dup {
			return fmt.Errorf("%w: item %s batch %s (%s)", ErrDistributionDuplicateBatch, it.ItemID, it.BatchNumber, it.ExpiredDate.Format("2006-01-02"))
		}
		seenBatchKey[key] = struct{}{}
		totalByItem[it.ItemID] = totalByItem[it.ItemID].Add(it.DispatchedQty)
		resolved = append(resolved, it)
		return nil
	}

	for _, ri := range reqItems {
		itemID := strings.TrimSpace(ri.ItemID)
		if itemID == "" {
			return nil, ErrInvalidReference
		}
		if !ri.DispatchedQty.IsPositive() {
			return nil, ErrInvalidQuantity
		}
		if err := s.ensureStockableItem(ctx, itemID); err != nil {
			return nil, err
		}
		if reqItemLimits != nil {
			if _, ok := reqItemLimits[itemID]; !ok {
				return nil, fmt.Errorf("%w: %s", ErrDistributionItemNotInRequest, itemID)
			}
		}

		batches, availBal, err := getAvailBatches(itemID)
		if err != nil {
			return nil, err
		}
		if availBal.LessThan(ri.DispatchedQty) {
			return nil, fmt.Errorf("%w: item %s (tersedia %s, diminta %s)", ErrInsufficientStock, itemID, availBal.String(), ri.DispatchedQty.String())
		}

		bn := strings.TrimSpace(ri.BatchNumber)
		if bn == "" {
			// Auto-FEFO allocation across active batches.
			rem := ri.DispatchedQty
			for _, b := range batches {
				if !rem.IsPositive() {
					break
				}
				expDate, err := parseOpsDate(b.ExpiredDate)
				if err != nil {
					return nil, err
				}
				bKey := itemID + "|" + b.BatchNumber + "|" + expDate.Format("2006-01-02")
				if _, alreadyPicked := seenBatchKey[bKey]; alreadyPicked {
					continue
				}
				take := rem
				if b.Quantity.LessThan(take) {
					take = b.Quantity
				}
				if err := addResolved(StockDistributionItem{
					ID:            uuid.NewV7().String(),
					ItemID:        itemID,
					BatchNumber:   b.BatchNumber,
					ExpiredDate:   expDate,
					DispatchedQty: take,
					ReceivedQty:   decimal.Zero,
					ReturnedQty:   decimal.Zero,
					UnitHNA:       b.HNA,
					UnitCost:      b.PurchasePrice,
					Notes:         trimOpsPtr(ri.Notes),
				}); err != nil {
					return nil, err
				}
				rem = rem.Sub(take)
			}
			if rem.IsPositive() {
				return nil, fmt.Errorf("%w: batch aktif item %s tidak mencukupi (kurang %s)", ErrInsufficientBatchStock, itemID, rem.String())
			}
		} else {
			if strings.TrimSpace(ri.ExpiredDate) == "" {
				return nil, ErrBatchAndExpiryRequired
			}
			expDate, err := parseOpsDate(ri.ExpiredDate)
			if err != nil {
				return nil, err
			}
			expStr := expDate.Format("2006-01-02")
			var matched *AvailableBatchResponse
			for i := range batches {
				if batches[i].BatchNumber == bn && batches[i].ExpiredDate == expStr {
					matched = &batches[i]
					break
				}
			}
			if matched == nil {
				return nil, fmt.Errorf("%w: batch %s (%s) untuk item %s tidak aktif atau tidak ditemukan", ErrBatchNotFound, bn, expStr, itemID)
			}
			if matched.Quantity.LessThan(ri.DispatchedQty) {
				return nil, fmt.Errorf("%w: batch %s tersisa %s, diminta %s", ErrInsufficientBatchStock, bn, matched.Quantity.String(), ri.DispatchedQty.String())
			}
			if err := addResolved(StockDistributionItem{
				ID:            uuid.NewV7().String(),
				ItemID:        itemID,
				BatchNumber:   matched.BatchNumber,
				ExpiredDate:   expDate,
				DispatchedQty: ri.DispatchedQty,
				ReceivedQty:   decimal.Zero,
				ReturnedQty:   decimal.Zero,
				UnitHNA:       matched.HNA,
				UnitCost:      matched.PurchasePrice,
				Notes:         trimOpsPtr(ri.Notes),
			}); err != nil {
				return nil, err
			}
		}
	}

	// Aggregate validation per item against balance available qty and request remaining qty.
	for itemID, totQty := range totalByItem {
		if avail := availByItem[itemID]; avail.LessThan(totQty) {
			return nil, fmt.Errorf("%w: total alokasi item %s (%s) melebihi stok tersedia (%s)", ErrInsufficientStock, itemID, totQty.String(), avail.String())
		}
		if reqItemLimits != nil {
			remLimit := reqItemLimits[itemID]
			if totQty.GreaterThan(remLimit) {
				return nil, fmt.Errorf("%w: item %s (alokasi %s, sisa permintaan %s)", ErrDistributionQtyExceedsRequest, itemID, totQty.String(), remLimit.String())
			}
		}
	}

	return resolved, nil
}

func (s *service) CreateDistribution(ctx context.Context, req CreateDistributionPayload, actor string) (*DistributionResponse, error) {
	distDate, err := parseOpsDate(req.DistributionDate)
	if err != nil {
		return nil, err
	}
	virtualStorage, err := s.resolveVirtualTransitStorage(ctx)
	if err != nil {
		return nil, err
	}

	op := normalizeActor(actor)
	var saved *StockDistribution
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		var fromID, toID string
		var linkedReq *DistributionRequest
		var reqItemLimits map[string]decimal.Decimal
		reqItemsInput := req.Items

		if req.DistributionRequestID != nil && strings.TrimSpace(*req.DistributionRequestID) != "" {
			reqID := strings.TrimSpace(*req.DistributionRequestID)
			drq, err := s.distRepo.FindDistributionRequestByIDForUpdate(txCtx, reqID)
			if err != nil {
				return err
			}
			if drq.Status != DistributionRequestStatusProposed && drq.Status != DistributionRequestStatusProcessed {
				return ErrDistributionRequestInvalidState
			}
			linkedReq = drq
			fromID = drq.FromStorageID
			toID = drq.ToStorageID
			reqItemLimits = make(map[string]decimal.Decimal, len(drq.Items))
			for i := range drq.Items {
				it := &drq.Items[i]
				rem := it.RequestedQty.Sub(it.DeliveredQty)
				if rem.IsNegative() {
					rem = decimal.Zero
				}
				reqItemLimits[it.ItemID] = rem
			}
			if len(reqItemsInput) == 0 {
				for i := range drq.Items {
					it := &drq.Items[i]
					rem := reqItemLimits[it.ItemID]
					if rem.IsPositive() {
						reqItemsInput = append(reqItemsInput, DistributionItemInput{
							ItemID:        it.ItemID,
							DispatchedQty: rem,
							Notes:         it.Notes,
						})
					}
				}
			}
		} else {
			fromID = strings.TrimSpace(req.FromStorageID)
			toID = strings.TrimSpace(req.ToStorageID)
			if fromID == "" || toID == "" {
				return ErrInvalidReference
			}
			if fromID == toID {
				return ErrDistributionSameStorage
			}
		}

		if err := s.ensureReceivableStorage(txCtx, fromID); err != nil {
			return err
		}
		if err := s.ensureReceivableStorage(txCtx, toID); err != nil {
			return err
		}
		if fromID == virtualStorage.ID || toID == virtualStorage.ID {
			return ErrStorageNotAllowed
		}

		resolvedItems, err := s.resolveDistributionItems(txCtx, fromID, reqItemsInput, reqItemLimits)
		if err != nil {
			return err
		}

		num, err := s.distRepo.NextDistributionNumber(txCtx, distDate)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		var reqIDPtr *string
		if linkedReq != nil {
			rid := linkedReq.ID
			reqIDPtr = &rid
		}
		doc := &StockDistribution{
			ID:                    uuid.NewV7().String(),
			DistributionNumber:    num,
			DistributionRequestID: reqIDPtr,
			FromStorageID:         fromID,
			VirtualStorageID:      virtualStorage.ID,
			ToStorageID:           toID,
			DistributionDate:      distDate,
			Status:                DistributionStatusOpen,
			HasDiscrepancy:        false,
			Notes:                 trimOpsPtr(req.Notes),
			CreatedAt:             now,
			CreatedBy:             op,
			UpdatedAt:             now,
			UpdatedBy:             op,
			Items:                 resolvedItems,
		}
		for i := range doc.Items {
			doc.Items[i].DistributionID = doc.ID
		}
		if err := s.distRepo.CreateDistribution(txCtx, doc); err != nil {
			return err
		}

		if linkedReq != nil && linkedReq.Status == DistributionRequestStatusProposed {
			linkedReq.Status = DistributionRequestStatusProcessed
			linkedReq.ProcessedAt = &now
			linkedReq.ProcessedBy = &op
			linkedReq.UpdatedAt = now
			linkedReq.UpdatedBy = op
			if err := s.distRepo.UpdateDistributionRequestStatus(txCtx, linkedReq); err != nil {
				return err
			}
		}

		saved = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_CREATED", "STOCK_DISTRIBUTION", doc.ID, nil, ToDistributionResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionResponse(saved)
	return &res, nil
}

func (s *service) UpdateDistribution(ctx context.Context, id string, req UpdateDistributionPayload, actor string) (*DistributionResponse, error) {
	distDate, err := parseOpsDate(req.DistributionDate)
	if err != nil {
		return nil, err
	}
	op := normalizeActor(actor)
	var updated *StockDistribution
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.distRepo.FindDistributionByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != DistributionStatusOpen {
			return ErrDistributionInvalidState
		}
		var reqItemLimits map[string]decimal.Decimal
		if doc.DistributionRequestID != nil && *doc.DistributionRequestID != "" {
			drq, err := s.distRepo.FindDistributionRequestByIDForUpdate(txCtx, *doc.DistributionRequestID)
			if err != nil {
				return err
			}
			reqItemLimits = make(map[string]decimal.Decimal, len(drq.Items))
			for i := range drq.Items {
				it := &drq.Items[i]
				rem := it.RequestedQty.Sub(it.DeliveredQty)
				if rem.IsNegative() {
					rem = decimal.Zero
				}
				reqItemLimits[it.ItemID] = rem
			}
		}
		resolvedItems, err := s.resolveDistributionItems(txCtx, doc.FromStorageID, req.Items, reqItemLimits)
		if err != nil {
			return err
		}
		before := ToDistributionResponse(doc)
		doc.DistributionDate = distDate
		doc.Notes = trimOpsPtr(req.Notes)
		doc.Items = resolvedItems
		doc.UpdatedAt = time.Now().UTC()
		doc.UpdatedBy = op
		if err := s.distRepo.UpdateDistributionDraft(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_UPDATED", "STOCK_DISTRIBUTION", doc.ID, before, ToDistributionResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionResponse(updated)
	return &res, nil
}

func (s *service) GetDistributionByID(ctx context.Context, id string) (*DistributionResponse, error) {
	doc, err := s.distRepo.FindDistributionByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToDistributionResponse(doc)
	return &res, nil
}

func (s *service) ListDistributions(ctx context.Context, params ListDistributionsParams) ([]DistributionResponse, int64, error) {
	rows, total, err := s.distRepo.ListDistributions(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	out := make([]DistributionResponse, len(rows))
	for i := range rows {
		out[i] = ToDistributionResponse(&rows[i])
	}
	return out, total, nil
}

func (s *service) ApproveDistribution(ctx context.Context, id string, actor string) (*DistributionResponse, error) {
	op := normalizeActor(actor)
	var updated *StockDistribution
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.distRepo.FindDistributionByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != DistributionStatusOpen {
			return ErrDistributionInvalidState
		}
		if len(doc.Items) == 0 {
			return ErrDistributionEmptyItems
		}
		if s.enforceMakerChecker && strings.EqualFold(doc.CreatedBy, op) {
			return ErrDistributionMakerChecker
		}
		before := ToDistributionResponse(doc)
		now := time.Now().UTC()
		doc.Status = DistributionStatusApproved
		doc.ApprovedAt = &now
		doc.ApprovedBy = &op
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.distRepo.UpdateDistributionStatus(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_APPROVED", "STOCK_DISTRIBUTION", doc.ID, before, ToDistributionResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionResponse(updated)
	return &res, nil
}

// lockBalancesSorted mengunci daftar saldo storage untuk satu item dalam urutan ascending storage_id (bebas deadlock).
func (s *service) lockBalancesSorted(ctx context.Context, itemID string, createSet map[string]bool, storageIDs []string, actor string) (map[string]*StockBalance, error) {
	seen := make(map[string]struct{}, len(storageIDs))
	uniq := make([]string, 0, len(storageIDs))
	for _, sid := range storageIDs {
		if _, ok := seen[sid]; ok {
			continue
		}
		seen[sid] = struct{}{}
		uniq = append(uniq, sid)
	}
	sort.Strings(uniq)

	out := make(map[string]*StockBalance, len(uniq))
	for _, sid := range uniq {
		var bal *StockBalance
		var err error
		if createSet[sid] {
			bal, err = s.repo.FindOrCreateBalanceForUpdate(ctx, sid, itemID, actor)
		} else {
			bal, err = s.repo.FindBalanceForUpdate(ctx, sid, itemID)
		}
		if err != nil {
			return nil, err
		}
		out[sid] = bal
	}
	return out, nil
}

// DeliverDistribution memindahkan stok fisik dari gudang asal ke lokasi virtual transit per exact batch.
func (s *service) DeliverDistribution(ctx context.Context, id string, req DeliverDistributionPayload, actor string) (*DistributionResponse, error) {
	cleanKey := strings.TrimSpace(req.IdempotencyKey)
	if cleanKey == "" {
		return nil, ErrIdempotencyRequired
	}
	op := normalizeActor(actor)
	var delivered *StockDistribution

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		existing, err := s.distRepo.FindDistributionByDeliverIdempotencyKey(txCtx, cleanKey)
		if err == nil && existing != nil {
			if existing.ID != id {
				return ErrDuplicateIdempotencyKey
			}
			delivered = existing
			return nil
		}
		if err != nil && !errors.Is(err, ErrDistributionNotFound) {
			return err
		}

		doc, err := s.distRepo.FindDistributionByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != DistributionStatusApproved {
			return ErrDistributionInvalidState
		}
		if len(doc.Items) == 0 {
			return ErrDistributionEmptyItems
		}
		if err := s.ensureReceivableStorage(txCtx, doc.FromStorageID); err != nil {
			return err
		}
		if err := s.ensureReceivableStorage(txCtx, doc.ToStorageID); err != nil {
			return err
		}
		if err := s.ensureVirtualStorageInActiveSite(txCtx, doc.VirtualStorageID); err != nil {
			return err
		}
		before := ToDistributionResponse(doc)

		var linkedReq *DistributionRequest
		if doc.DistributionRequestID != nil && *doc.DistributionRequestID != "" {
			drq, err := s.distRepo.FindDistributionRequestByIDForUpdate(txCtx, *doc.DistributionRequestID)
			if err != nil {
				return err
			}
			if drq.Status != DistributionRequestStatusProposed && drq.Status != DistributionRequestStatusProcessed {
				return ErrDistributionRequestInvalidState
			}
			linkedReq = drq
		}

		// Group items by sorted item_id for deadlock-free locking.
		groups := make(map[string][]*StockDistributionItem)
		itemIDs := make([]string, 0)
		for i := range doc.Items {
			it := &doc.Items[i]
			if _, ok := groups[it.ItemID]; !ok {
				itemIDs = append(itemIDs, it.ItemID)
			}
			groups[it.ItemID] = append(groups[it.ItemID], it)
		}
		sort.Strings(itemIDs)

		dispatchedByItem := make(map[string]decimal.Decimal, len(itemIDs))
		for _, itemID := range itemIDs {
			sum := decimal.Zero
			for _, it := range groups[itemID] {
				sum = sum.Add(it.DispatchedQty)
			}
			dispatchedByItem[itemID] = sum
		}

		if linkedReq != nil {
			reqMap := make(map[string]*DistributionRequestItem, len(linkedReq.Items))
			for i := range linkedReq.Items {
				reqMap[linkedReq.Items[i].ItemID] = &linkedReq.Items[i]
			}
			for _, itemID := range itemIDs {
				ri, ok := reqMap[itemID]
				if !ok {
					return fmt.Errorf("%w: %s", ErrDistributionItemNotInRequest, itemID)
				}
				rem := ri.RequestedQty.Sub(ri.DeliveredQty)
				if dispatchedByItem[itemID].GreaterThan(rem) {
					return fmt.Errorf("%w: item %s (kirim %s, sisa permintaan %s)", ErrDistributionQtyExceedsRequest, itemID, dispatchedByItem[itemID].String(), rem.String())
				}
			}
		}

		now := time.Now().UTC()
		noteText := fmt.Sprintf("Kirim distribusi %s ke lokasi virtual transit", doc.DistributionNumber)
		notePtr := &noteText

		for _, itemID := range itemIDs {
			lines := groups[itemID]
			sort.Slice(lines, func(i, j int) bool {
				if lines[i].BatchNumber != lines[j].BatchNumber {
					return lines[i].BatchNumber < lines[j].BatchNumber
				}
				return lines[i].ExpiredDate.Before(lines[j].ExpiredDate)
			})

			bals, err := s.lockBalancesSorted(txCtx, itemID, map[string]bool{doc.VirtualStorageID: true}, []string{doc.FromStorageID, doc.VirtualStorageID}, op)
			if err != nil {
				return err
			}
			fromBal := bals[doc.FromStorageID]
			virtBal := bals[doc.VirtualStorageID]

			totItemQty := dispatchedByItem[itemID]
			if fromBal.AvailableQuantity().LessThan(totItemQty) {
				return fmt.Errorf("%w: item %s (tersedia %s, dikirim %s)", ErrInsufficientStock, itemID, fromBal.AvailableQuantity().String(), totItemQty.String())
			}

			fromRunning := fromBal.Quantity
			virtRunning := virtBal.Quantity

			for _, line := range lines {
				srcBatch, err := s.repo.FindBatchForUpdate(txCtx, fromBal.ID, line.BatchNumber, line.ExpiredDate)
				if err != nil {
					return err
				}
				if !srcBatch.IsActive {
					return ErrBatchInactive
				}
				if srcBatch.Quantity.LessThan(line.DispatchedQty) {
					return fmt.Errorf("%w: batch %s (tersisa %s, dikirim %s)", ErrInsufficientBatchStock, line.BatchNumber, srcBatch.Quantity.String(), line.DispatchedQty.String())
				}

				srcBatch.Quantity = srcBatch.Quantity.Sub(line.DispatchedQty)
				srcBatch.UpdatedAt = now
				srcBatch.UpdatedBy = op
				if err := s.repo.UpdateBatch(txCtx, srcBatch); err != nil {
					return err
				}

				virtBatch, isNew, err := s.repo.FindOrCreateBatchForUpdate(txCtx, virtBal.ID, srcBatch.BatchNumber, srcBatch.ExpiredDate, srcBatch.HNA, srcBatch.PurchasePrice, op)
				if err != nil {
					return err
				}
				if isNew || !virtBatch.Quantity.IsPositive() {
					virtBatch.PurchasePrice = srcBatch.PurchasePrice
					virtBatch.HNA = srcBatch.HNA
				} else {
					prevVal := virtBatch.Quantity.Mul(virtBatch.PurchasePrice)
					addVal := line.DispatchedQty.Mul(srcBatch.PurchasePrice)
					virtBatch.PurchasePrice = prevVal.Add(addVal).Div(virtBatch.Quantity.Add(line.DispatchedQty)).Round(4)
					if srcBatch.HNA.IsPositive() {
						virtBatch.HNA = srcBatch.HNA
					}
				}
				virtBatch.Quantity = virtBatch.Quantity.Add(line.DispatchedQty)
				virtBatch.IsActive = true
				virtBatch.UpdatedAt = now
				virtBatch.UpdatedBy = op
				if err := s.repo.UpdateBatch(txCtx, virtBatch); err != nil {
					return err
				}

				line.UnitHNA = srcBatch.HNA
				line.UnitCost = srcBatch.PurchasePrice
				srcID := srcBatch.ID
				virtID := virtBatch.ID
				line.SourceBatchID = &srcID
				line.VirtualBatchID = &virtID

				fromBefore := fromRunning
				fromRunning = fromRunning.Sub(line.DispatchedQty)
				if err := s.repo.AppendMovement(txCtx, &StockMovement{
					ID: uuid.NewV7().String(), StockBalanceID: fromBal.ID, StockBatchID: &srcBatch.ID,
					MovementType: MovementTypeDistributionOut, Quantity: line.DispatchedQty.Neg(),
					BalanceBefore: fromBefore, BalanceAfter: fromRunning, UnitPurchasePrice: srcBatch.PurchasePrice,
					ReferenceType: ReferenceTypeDistribution, ReferenceID: doc.ID, Notes: notePtr,
					CreatedAt: now, CreatedBy: op,
				}); err != nil {
					return err
				}

				virtBefore := virtRunning
				virtRunning = virtRunning.Add(line.DispatchedQty)
				if err := s.repo.AppendMovement(txCtx, &StockMovement{
					ID: uuid.NewV7().String(), StockBalanceID: virtBal.ID, StockBatchID: &virtBatch.ID,
					MovementType: MovementTypeDistributionTransitIn, Quantity: line.DispatchedQty,
					BalanceBefore: virtBefore, BalanceAfter: virtRunning, UnitPurchasePrice: srcBatch.PurchasePrice,
					ReferenceType: ReferenceTypeDistribution, ReferenceID: doc.ID, Notes: notePtr,
					CreatedAt: now, CreatedBy: op,
				}); err != nil {
					return err
				}
			}

			fromBal.Quantity = fromRunning
			fromBal.UpdatedAt = now
			fromBal.UpdatedBy = op
			if err := s.repo.UpdateBalance(txCtx, fromBal); err != nil {
				return err
			}

			virtBal.Quantity = virtRunning
			virtBal.UpdatedAt = now
			virtBal.UpdatedBy = op
			if err := s.repo.UpdateBalance(txCtx, virtBal); err != nil {
				return err
			}
		}

		doc.Status = DistributionStatusDelivered
		doc.DeliverIdempotencyKey = &cleanKey
		doc.DeliveredAt = &now
		doc.DeliveredBy = &op
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.distRepo.UpdateDistributionDelivered(txCtx, doc); err != nil {
			if isUniqueErr(err) {
				return ErrDuplicateIdempotencyKey
			}
			return err
		}

		if linkedReq != nil {
			allFulfilled := true
			for i := range linkedReq.Items {
				ri := &linkedReq.Items[i]
				if add, ok := dispatchedByItem[ri.ItemID]; ok {
					ri.DeliveredQty = ri.DeliveredQty.Add(add)
				}
				if ri.DeliveredQty.LessThan(ri.RequestedQty) {
					allFulfilled = false
				}
			}
			if linkedReq.Status == DistributionRequestStatusProposed {
				linkedReq.Status = DistributionRequestStatusProcessed
				linkedReq.ProcessedAt = &now
				linkedReq.ProcessedBy = &op
			}
			if allFulfilled || req.CloseRequest {
				linkedReq.Status = DistributionRequestStatusClosed
				linkedReq.ClosedAt = &now
				linkedReq.ClosedBy = &op
				if !allFulfilled && req.CloseRequest {
					r := "Ditutup saat pengiriman parsial oleh gudang"
					linkedReq.CloseReason = &r
				}
			}
			linkedReq.UpdatedAt = now
			linkedReq.UpdatedBy = op
			if err := s.distRepo.UpdateDistributionRequestProgress(txCtx, linkedReq); err != nil {
				return err
			}
		}

		delivered = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_DELIVERED", "STOCK_DISTRIBUTION", doc.ID, before, ToDistributionResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionResponse(delivered)
	return &res, nil
}

// ConfirmDistribution mengonfirmasi penerimaan barang (penuh atau parsial) oleh unit tujuan.
// Seluruh dispatched_qty dikeluarkan dari lokasi virtual transit:
// - received_qty masuk ke to_storage_id (DISTRIBUTION_IN)
// - returned_qty = dispatched_qty - received_qty otomatis kembali ke from_storage_id (DISTRIBUTION_RETURN_IN).
func (s *service) ConfirmDistribution(ctx context.Context, id string, req ConfirmDistributionPayload, actor string) (*DistributionResponse, error) {
	cleanKey := strings.TrimSpace(req.IdempotencyKey)
	if cleanKey == "" {
		return nil, ErrIdempotencyRequired
	}
	op := normalizeActor(actor)
	var confirmed *StockDistribution

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		existing, err := s.distRepo.FindDistributionByConfirmIdempotencyKey(txCtx, cleanKey)
		if err == nil && existing != nil {
			if existing.ID != id || existing.Status != DistributionStatusConfirmed {
				return ErrDuplicateIdempotencyKey
			}
			confirmed = existing
			return nil
		}
		if err != nil && !errors.Is(err, ErrDistributionNotFound) {
			return err
		}

		doc, err := s.distRepo.FindDistributionByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != DistributionStatusDelivered {
			return ErrDistributionInvalidState
		}
		if s.enforceMakerChecker && doc.DeliveredBy != nil && strings.EqualFold(*doc.DeliveredBy, op) {
			return ErrDistributionReceiverSameAsDeliverer
		}
		before := ToDistributionResponse(doc)

		validLineIDs := make(map[string]struct{}, len(doc.Items))
		for i := range doc.Items {
			validLineIDs[doc.Items[i].ID] = struct{}{}
		}
		inputByLine := make(map[string]ConfirmDistributionItemInput, len(req.Items))
		for _, it := range req.Items {
			lineID := strings.TrimSpace(it.ID)
			if lineID == "" {
				return fmt.Errorf("%w: id baris distribusi tidak boleh kosong", ErrDistributionInvalidReceiveQty)
			}
			if _, ok := validLineIDs[lineID]; !ok {
				return fmt.Errorf("%w: id baris distribusi '%s' tidak ditemukan pada dokumen ini", ErrDistributionInvalidReceiveQty, lineID)
			}
			if _, dup := inputByLine[lineID]; dup {
				return fmt.Errorf("%w: id baris distribusi '%s' duplikat", ErrDistributionInvalidReceiveQty, lineID)
			}
			inputByLine[lineID] = it
		}

		totalReceived := decimal.Zero
		hasDiscrepancy := false
		headerNote := ""
		if req.Notes != nil {
			headerNote = strings.TrimSpace(*req.Notes)
		}

		for i := range doc.Items {
			line := &doc.Items[i]
			recvQty := line.DispatchedQty
			var lineNote *string
			if len(inputByLine) > 0 {
				inp, ok := inputByLine[line.ID]
				if ok {
					recvQty = inp.ReceivedQty
					lineNote = trimOpsPtr(inp.Notes)
				}
			}
			if recvQty.IsNegative() || recvQty.GreaterThan(line.DispatchedQty) {
				return fmt.Errorf("%w: baris batch %s (diterima %s, dikirim %s)", ErrDistributionInvalidReceiveQty, line.BatchNumber, recvQty.String(), line.DispatchedQty.String())
			}
			retQty := line.DispatchedQty.Sub(recvQty)
			if retQty.IsPositive() {
				hasDiscrepancy = true
				if headerNote == "" && lineNote == nil {
					return fmt.Errorf("%w: batch %s selisih %s", ErrDistributionDiscrepancyReasonReq, line.BatchNumber, retQty.String())
				}
			}
			line.ReceivedQty = recvQty
			line.ReturnedQty = retQty
			line.ReceiptNotes = lineNote
			totalReceived = totalReceived.Add(recvQty)
		}

		if err := s.ensureReceivableStorage(txCtx, doc.ToStorageID); err != nil {
			return err
		}
		if err := s.ensureReceivableStorage(txCtx, doc.FromStorageID); err != nil {
			return err
		}
		if err := s.ensureVirtualStorageInActiveSite(txCtx, doc.VirtualStorageID); err != nil {
			return err
		}

		if !totalReceived.IsPositive() {
			return fmt.Errorf("%w: total diterima harus > 0; gunakan aksi tolak distribusi bila seluruh barang ditolak", ErrDistributionInvalidReceiveQty)
		}

		groups := make(map[string][]*StockDistributionItem)
		itemIDs := make([]string, 0)
		for i := range doc.Items {
			it := &doc.Items[i]
			if _, ok := groups[it.ItemID]; !ok {
				itemIDs = append(itemIDs, it.ItemID)
			}
			groups[it.ItemID] = append(groups[it.ItemID], it)
		}
		sort.Strings(itemIDs)

		confirmedByItem := make(map[string]decimal.Decimal, len(itemIDs))
		returnedByItem := make(map[string]decimal.Decimal, len(itemIDs))
		now := time.Now().UTC()

		for _, itemID := range itemIDs {
			lines := groups[itemID]
			sort.Slice(lines, func(i, j int) bool {
				if lines[i].BatchNumber != lines[j].BatchNumber {
					return lines[i].BatchNumber < lines[j].BatchNumber
				}
				return lines[i].ExpiredDate.Before(lines[j].ExpiredDate)
			})

			itemDispatched := decimal.Zero
			itemReceived := decimal.Zero
			itemReturned := decimal.Zero
			for _, l := range lines {
				itemDispatched = itemDispatched.Add(l.DispatchedQty)
				itemReceived = itemReceived.Add(l.ReceivedQty)
				itemReturned = itemReturned.Add(l.ReturnedQty)
			}
			confirmedByItem[itemID] = itemReceived
			returnedByItem[itemID] = itemReturned

			storageIDs := []string{doc.VirtualStorageID}
			createSet := map[string]bool{}
			if itemReceived.IsPositive() {
				storageIDs = append(storageIDs, doc.ToStorageID)
				createSet[doc.ToStorageID] = true
			}
			if itemReturned.IsPositive() {
				storageIDs = append(storageIDs, doc.FromStorageID)
				createSet[doc.FromStorageID] = true
			}

			bals, err := s.lockBalancesSorted(txCtx, itemID, createSet, storageIDs, op)
			if err != nil {
				return err
			}
			virtBal := bals[doc.VirtualStorageID]
			if virtBal.AvailableQuantity().LessThan(itemDispatched) {
				return fmt.Errorf("%w: stok transit virtual item %s tidak mencukupi (tersedia %s, dibutuhkan %s)", ErrInsufficientStock, itemID, virtBal.AvailableQuantity().String(), itemDispatched.String())
			}

			virtRunning := virtBal.Quantity
			var toRunning, fromRunning decimal.Decimal
			toBal := bals[doc.ToStorageID]
			fromBal := bals[doc.FromStorageID]
			if toBal != nil {
				toRunning = toBal.Quantity
			}
			if fromBal != nil {
				fromRunning = fromBal.Quantity
			}

			for _, line := range lines {
				virtBatch, err := s.repo.FindBatchForUpdate(txCtx, virtBal.ID, line.BatchNumber, line.ExpiredDate)
				if err != nil {
					return err
				}
				if virtBatch.Quantity.LessThan(line.DispatchedQty) {
					return fmt.Errorf("%w: batch transit %s tidak mencukupi", ErrInsufficientBatchStock, line.BatchNumber)
				}

				// Deduct full dispatched qty from virtual batch.
				virtBatch.Quantity = virtBatch.Quantity.Sub(line.DispatchedQty)
				virtBatch.UpdatedAt = now
				virtBatch.UpdatedBy = op
				if err := s.repo.UpdateBatch(txCtx, virtBatch); err != nil {
					return err
				}

				if line.ReceivedQty.IsPositive() {
					dstBatch, isNew, err := s.repo.FindOrCreateBatchForUpdate(txCtx, toBal.ID, line.BatchNumber, line.ExpiredDate, line.UnitHNA, line.UnitCost, op)
					if err != nil {
						return err
					}
					if isNew || !dstBatch.Quantity.IsPositive() {
						dstBatch.PurchasePrice = line.UnitCost
						dstBatch.HNA = line.UnitHNA
					} else {
						prevVal := dstBatch.Quantity.Mul(dstBatch.PurchasePrice)
						addVal := line.ReceivedQty.Mul(line.UnitCost)
						dstBatch.PurchasePrice = prevVal.Add(addVal).Div(dstBatch.Quantity.Add(line.ReceivedQty)).Round(4)
						if line.UnitHNA.IsPositive() {
							dstBatch.HNA = line.UnitHNA
						}
					}
					dstBatch.Quantity = dstBatch.Quantity.Add(line.ReceivedQty)
					dstBatch.IsActive = true
					dstBatch.UpdatedAt = now
					dstBatch.UpdatedBy = op
					if err := s.repo.UpdateBatch(txCtx, dstBatch); err != nil {
						return err
					}
					dstID := dstBatch.ID
					line.DestinationBatchID = &dstID

					recvNote := fmt.Sprintf("Konfirmasi penerimaan distribusi %s", doc.DistributionNumber)
					if headerNote != "" {
						recvNote += ": " + headerNote
					}
					vBefore := virtRunning
					virtRunning = virtRunning.Sub(line.ReceivedQty)
					if err := s.repo.AppendMovement(txCtx, &StockMovement{
						ID: uuid.NewV7().String(), StockBalanceID: virtBal.ID, StockBatchID: &virtBatch.ID,
						MovementType: MovementTypeDistributionTransitOut, Quantity: line.ReceivedQty.Neg(),
						BalanceBefore: vBefore, BalanceAfter: virtRunning, UnitPurchasePrice: line.UnitCost,
						ReferenceType: ReferenceTypeDistribution, ReferenceID: doc.ID, Notes: &recvNote,
						CreatedAt: now, CreatedBy: op,
					}); err != nil {
						return err
					}

					tBefore := toRunning
					toRunning = toRunning.Add(line.ReceivedQty)
					if err := s.repo.AppendMovement(txCtx, &StockMovement{
						ID: uuid.NewV7().String(), StockBalanceID: toBal.ID, StockBatchID: &dstBatch.ID,
						MovementType: MovementTypeDistributionIn, Quantity: line.ReceivedQty,
						BalanceBefore: tBefore, BalanceAfter: toRunning, UnitPurchasePrice: line.UnitCost,
						ReferenceType: ReferenceTypeDistribution, ReferenceID: doc.ID, Notes: &recvNote,
						CreatedAt: now, CreatedBy: op,
					}); err != nil {
						return err
					}
				}

				if line.ReturnedQty.IsPositive() {
					srcBatch, isNew, err := s.repo.FindOrCreateBatchForUpdate(txCtx, fromBal.ID, line.BatchNumber, line.ExpiredDate, line.UnitHNA, line.UnitCost, op)
					if err != nil {
						return err
					}
					if isNew || !srcBatch.Quantity.IsPositive() {
						srcBatch.PurchasePrice = line.UnitCost
						srcBatch.HNA = line.UnitHNA
					} else {
						prevVal := srcBatch.Quantity.Mul(srcBatch.PurchasePrice)
						addVal := line.ReturnedQty.Mul(line.UnitCost)
						srcBatch.PurchasePrice = prevVal.Add(addVal).Div(srcBatch.Quantity.Add(line.ReturnedQty)).Round(4)
					}
					srcBatch.Quantity = srcBatch.Quantity.Add(line.ReturnedQty)
					srcBatch.IsActive = true
					srcBatch.UpdatedAt = now
					srcBatch.UpdatedBy = op
					if err := s.repo.UpdateBatch(txCtx, srcBatch); err != nil {
						return err
					}

					retReason := headerNote
					if line.ReceiptNotes != nil && *line.ReceiptNotes != "" {
						retReason = *line.ReceiptNotes
					}
					retNote := fmt.Sprintf("Pengembalian selisih distribusi %s ke gudang asal", doc.DistributionNumber)
					if retReason != "" {
						retNote += ": " + retReason
					}

					vBefore := virtRunning
					virtRunning = virtRunning.Sub(line.ReturnedQty)
					if err := s.repo.AppendMovement(txCtx, &StockMovement{
						ID: uuid.NewV7().String(), StockBalanceID: virtBal.ID, StockBatchID: &virtBatch.ID,
						MovementType: MovementTypeDistributionTransitOut, Quantity: line.ReturnedQty.Neg(),
						BalanceBefore: vBefore, BalanceAfter: virtRunning, UnitPurchasePrice: line.UnitCost,
						ReferenceType: ReferenceTypeDistribution, ReferenceID: doc.ID, Notes: &retNote,
						CreatedAt: now, CreatedBy: op,
					}); err != nil {
						return err
					}

					fBefore := fromRunning
					fromRunning = fromRunning.Add(line.ReturnedQty)
					if err := s.repo.AppendMovement(txCtx, &StockMovement{
						ID: uuid.NewV7().String(), StockBalanceID: fromBal.ID, StockBatchID: &srcBatch.ID,
						MovementType: MovementTypeDistributionReturnIn, Quantity: line.ReturnedQty,
						BalanceBefore: fBefore, BalanceAfter: fromRunning, UnitPurchasePrice: line.UnitCost,
						ReferenceType: ReferenceTypeDistribution, ReferenceID: doc.ID, Notes: &retNote,
						CreatedAt: now, CreatedBy: op,
					}); err != nil {
						return err
					}
				}
			}

			virtBal.Quantity = virtRunning
			virtBal.UpdatedAt = now
			virtBal.UpdatedBy = op
			if err := s.repo.UpdateBalance(txCtx, virtBal); err != nil {
				return err
			}
			if toBal != nil {
				toBal.Quantity = toRunning
				toBal.UpdatedAt = now
				toBal.UpdatedBy = op
				if err := s.repo.UpdateBalance(txCtx, toBal); err != nil {
					return err
				}
			}
			if fromBal != nil {
				fromBal.Quantity = fromRunning
				fromBal.UpdatedAt = now
				fromBal.UpdatedBy = op
				if err := s.repo.UpdateBalance(txCtx, fromBal); err != nil {
					return err
				}
			}
		}

		doc.Status = DistributionStatusConfirmed
		doc.HasDiscrepancy = hasDiscrepancy
		doc.ConfirmIdempotencyKey = &cleanKey
		doc.ConfirmedAt = &now
		doc.ConfirmedBy = &op
		doc.ConfirmationNotes = trimOpsPtr(req.Notes)
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.distRepo.UpdateDistributionConfirmed(txCtx, doc); err != nil {
			if isUniqueErr(err) {
				return ErrDuplicateIdempotencyKey
			}
			return err
		}

		if doc.DistributionRequestID != nil && *doc.DistributionRequestID != "" {
			drq, err := s.distRepo.FindDistributionRequestByIDForUpdate(txCtx, *doc.DistributionRequestID)
			if err != nil {
				return err
			}
			anyRemaining := false
			for i := range drq.Items {
				ri := &drq.Items[i]
				if add, ok := confirmedByItem[ri.ItemID]; ok {
					ri.ConfirmedQty = ri.ConfirmedQty.Add(add)
				}
				if ret, ok := returnedByItem[ri.ItemID]; ok && ret.IsPositive() {
					newDelivered := ri.DeliveredQty.Sub(ret)
					if newDelivered.LessThan(ri.ConfirmedQty) {
						newDelivered = ri.ConfirmedQty
					}
					ri.DeliveredQty = newDelivered
				}
				if ri.DeliveredQty.LessThan(ri.RequestedQty) {
					anyRemaining = true
				}
			}
			if drq.Status == DistributionRequestStatusClosed && anyRemaining {
				drq.Status = DistributionRequestStatusProcessed
				drq.ClosedAt = nil
				drq.ClosedBy = nil
				drq.CloseReason = nil
			}
			drq.UpdatedAt = now
			drq.UpdatedBy = op
			if err := s.distRepo.UpdateDistributionRequestProgress(txCtx, drq); err != nil {
				return err
			}
		}

		confirmed = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_CONFIRMED", "STOCK_DISTRIBUTION", doc.ID, before, ToDistributionResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionResponse(confirmed)
	return &res, nil
}

// RejectDistribution menolak seluruh barang distribusi yang sedang di lokasi virtual transit
// dan mengembalikan 100% kuantitas kembali ke gudang asal per exact batch.
func (s *service) RejectDistribution(ctx context.Context, id string, req RejectDistributionPayload, actor string) (*DistributionResponse, error) {
	cleanKey := strings.TrimSpace(req.IdempotencyKey)
	if cleanKey == "" {
		return nil, ErrIdempotencyRequired
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, ErrReasonRequired
	}
	op := normalizeActor(actor)
	var rejected *StockDistribution

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		existing, err := s.distRepo.FindDistributionByConfirmIdempotencyKey(txCtx, cleanKey)
		if err == nil && existing != nil {
			if existing.ID != id || existing.Status != DistributionStatusRejected {
				return ErrDuplicateIdempotencyKey
			}
			rejected = existing
			return nil
		}
		if err != nil && !errors.Is(err, ErrDistributionNotFound) {
			return err
		}

		doc, err := s.distRepo.FindDistributionByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != DistributionStatusDelivered {
			return ErrDistributionInvalidState
		}
		if s.enforceMakerChecker && doc.DeliveredBy != nil && strings.EqualFold(*doc.DeliveredBy, op) {
			return ErrDistributionReceiverSameAsDeliverer
		}
		if err := s.ensureReceivableStorage(txCtx, doc.FromStorageID); err != nil {
			return err
		}
		if err := s.ensureVirtualStorageInActiveSite(txCtx, doc.VirtualStorageID); err != nil {
			return err
		}
		before := ToDistributionResponse(doc)

		groups := make(map[string][]*StockDistributionItem)
		itemIDs := make([]string, 0)
		for i := range doc.Items {
			it := &doc.Items[i]
			if _, ok := groups[it.ItemID]; !ok {
				itemIDs = append(itemIDs, it.ItemID)
			}
			groups[it.ItemID] = append(groups[it.ItemID], it)
		}
		sort.Strings(itemIDs)

		dispatchedByItem := make(map[string]decimal.Decimal, len(itemIDs))
		now := time.Now().UTC()
		noteText := fmt.Sprintf("Penolakan penerimaan distribusi %s: %s", doc.DistributionNumber, reason)
		notePtr := &noteText

		for _, itemID := range itemIDs {
			lines := groups[itemID]
			sort.Slice(lines, func(i, j int) bool {
				if lines[i].BatchNumber != lines[j].BatchNumber {
					return lines[i].BatchNumber < lines[j].BatchNumber
				}
				return lines[i].ExpiredDate.Before(lines[j].ExpiredDate)
			})

			bals, err := s.lockBalancesSorted(txCtx, itemID, map[string]bool{doc.FromStorageID: true}, []string{doc.VirtualStorageID, doc.FromStorageID}, op)
			if err != nil {
				return err
			}
			virtBal := bals[doc.VirtualStorageID]
			fromBal := bals[doc.FromStorageID]

			totQty := decimal.Zero
			for _, l := range lines {
				totQty = totQty.Add(l.DispatchedQty)
			}
			dispatchedByItem[itemID] = totQty
			if virtBal.AvailableQuantity().LessThan(totQty) {
				return fmt.Errorf("%w: stok transit virtual item %s tidak mencukupi", ErrInsufficientStock, itemID)
			}

			virtRunning := virtBal.Quantity
			fromRunning := fromBal.Quantity

			for _, line := range lines {
				virtBatch, err := s.repo.FindBatchForUpdate(txCtx, virtBal.ID, line.BatchNumber, line.ExpiredDate)
				if err != nil {
					return err
				}
				if virtBatch.Quantity.LessThan(line.DispatchedQty) {
					return fmt.Errorf("%w: batch transit %s tidak mencukupi", ErrInsufficientBatchStock, line.BatchNumber)
				}
				virtBatch.Quantity = virtBatch.Quantity.Sub(line.DispatchedQty)
				virtBatch.UpdatedAt = now
				virtBatch.UpdatedBy = op
				if err := s.repo.UpdateBatch(txCtx, virtBatch); err != nil {
					return err
				}

				srcBatch, isNew, err := s.repo.FindOrCreateBatchForUpdate(txCtx, fromBal.ID, line.BatchNumber, line.ExpiredDate, line.UnitHNA, line.UnitCost, op)
				if err != nil {
					return err
				}
				if isNew || !srcBatch.Quantity.IsPositive() {
					srcBatch.PurchasePrice = line.UnitCost
					srcBatch.HNA = line.UnitHNA
				} else {
					prevVal := srcBatch.Quantity.Mul(srcBatch.PurchasePrice)
					addVal := line.DispatchedQty.Mul(line.UnitCost)
					srcBatch.PurchasePrice = prevVal.Add(addVal).Div(srcBatch.Quantity.Add(line.DispatchedQty)).Round(4)
				}
				srcBatch.Quantity = srcBatch.Quantity.Add(line.DispatchedQty)
				srcBatch.IsActive = true
				srcBatch.UpdatedAt = now
				srcBatch.UpdatedBy = op
				if err := s.repo.UpdateBatch(txCtx, srcBatch); err != nil {
					return err
				}

				vBefore := virtRunning
				virtRunning = virtRunning.Sub(line.DispatchedQty)
				if err := s.repo.AppendMovement(txCtx, &StockMovement{
					ID: uuid.NewV7().String(), StockBalanceID: virtBal.ID, StockBatchID: &virtBatch.ID,
					MovementType: MovementTypeDistributionTransitOut, Quantity: line.DispatchedQty.Neg(),
					BalanceBefore: vBefore, BalanceAfter: virtRunning, UnitPurchasePrice: line.UnitCost,
					ReferenceType: ReferenceTypeDistribution, ReferenceID: doc.ID, Notes: notePtr,
					CreatedAt: now, CreatedBy: op,
				}); err != nil {
					return err
				}

				fBefore := fromRunning
				fromRunning = fromRunning.Add(line.DispatchedQty)
				if err := s.repo.AppendMovement(txCtx, &StockMovement{
					ID: uuid.NewV7().String(), StockBalanceID: fromBal.ID, StockBatchID: &srcBatch.ID,
					MovementType: MovementTypeDistributionReturnIn, Quantity: line.DispatchedQty,
					BalanceBefore: fBefore, BalanceAfter: fromRunning, UnitPurchasePrice: line.UnitCost,
					ReferenceType: ReferenceTypeDistribution, ReferenceID: doc.ID, Notes: notePtr,
					CreatedAt: now, CreatedBy: op,
				}); err != nil {
					return err
				}

				line.ReceivedQty = decimal.Zero
				line.ReturnedQty = line.DispatchedQty
				line.ReceiptNotes = &reason
			}

			virtBal.Quantity = virtRunning
			virtBal.UpdatedAt = now
			virtBal.UpdatedBy = op
			if err := s.repo.UpdateBalance(txCtx, virtBal); err != nil {
				return err
			}
			fromBal.Quantity = fromRunning
			fromBal.UpdatedAt = now
			fromBal.UpdatedBy = op
			if err := s.repo.UpdateBalance(txCtx, fromBal); err != nil {
				return err
			}
		}

		doc.Status = DistributionStatusRejected
		doc.HasDiscrepancy = true
		doc.ConfirmIdempotencyKey = &cleanKey
		doc.RejectedAt = &now
		doc.RejectedBy = &op
		doc.RejectionReason = &reason
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.distRepo.UpdateDistributionRejected(txCtx, doc); err != nil {
			if isUniqueErr(err) {
				return ErrDuplicateIdempotencyKey
			}
			return err
		}
		if doc.DistributionRequestID != nil && *doc.DistributionRequestID != "" {
			drq, err := s.distRepo.FindDistributionRequestByIDForUpdate(txCtx, *doc.DistributionRequestID)
			if err != nil {
				return err
			}
			anyRemaining := false
			for i := range drq.Items {
				ri := &drq.Items[i]
				if ret, ok := dispatchedByItem[ri.ItemID]; ok && ret.IsPositive() {
					newDelivered := ri.DeliveredQty.Sub(ret)
					if newDelivered.LessThan(ri.ConfirmedQty) {
						newDelivered = ri.ConfirmedQty
					}
					ri.DeliveredQty = newDelivered
				}
				if ri.DeliveredQty.LessThan(ri.RequestedQty) {
					anyRemaining = true
				}
			}
			if drq.Status == DistributionRequestStatusClosed && anyRemaining {
				drq.Status = DistributionRequestStatusProcessed
				drq.ClosedAt = nil
				drq.ClosedBy = nil
				drq.CloseReason = nil
			}
			drq.UpdatedAt = now
			drq.UpdatedBy = op
			if err := s.distRepo.UpdateDistributionRequestProgress(txCtx, drq); err != nil {
				return err
			}
		}
		rejected = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_REJECTED", "STOCK_DISTRIBUTION", doc.ID, before, ToDistributionResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionResponse(rejected)
	return &res, nil
}

// CancelDistribution membatalkan dokumen distribusi sebelum pengiriman (status OPEN atau APPROVED).
func (s *service) CancelDistribution(ctx context.Context, id string, reason string, actor string) (*DistributionResponse, error) {
	op := normalizeActor(actor)
	var cancelled *StockDistribution
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.distRepo.FindDistributionByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != DistributionStatusOpen && doc.Status != DistributionStatusApproved {
			return ErrDistributionInvalidState
		}
		before := ToDistributionResponse(doc)
		now := time.Now().UTC()
		doc.Status = DistributionStatusCancelled
		doc.CancelledAt = &now
		doc.CancelledBy = &op
		if r := strings.TrimSpace(reason); r != "" {
			doc.CancelReason = &r
		}
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.distRepo.UpdateDistributionStatus(txCtx, doc); err != nil {
			return err
		}

		// Bila seluruh draf distribusi dibatalkan dan belum ada barang terkirim, kembalikan request ke PROPOSED.
		if doc.DistributionRequestID != nil && *doc.DistributionRequestID != "" {
			reqID := *doc.DistributionRequestID
			drq, err := s.distRepo.FindDistributionRequestByIDForUpdate(txCtx, reqID)
			if err != nil {
				return err
			}
			if drq.Status == DistributionRequestStatusProcessed {
				activeCnt, err := s.distRepo.CountActiveDistributionsByRequestID(txCtx, reqID)
				if err != nil {
					return err
				}
				anyDelivered := false
				for i := range drq.Items {
					if drq.Items[i].DeliveredQty.IsPositive() {
						anyDelivered = true
						break
					}
				}
				if activeCnt == 0 && !anyDelivered {
					drq.Status = DistributionRequestStatusProposed
					drq.ProcessedAt = nil
					drq.ProcessedBy = nil
					drq.UpdatedAt = now
					drq.UpdatedBy = op
					if err := s.distRepo.UpdateDistributionRequestStatus(txCtx, drq); err != nil {
						return err
					}
				}
			}
		}

		cancelled = doc
		return s.writeAudit(txCtx, op, "DISTRIBUTION_CANCELLED", "STOCK_DISTRIBUTION", doc.ID, before, ToDistributionResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToDistributionResponse(cancelled)
	return &res, nil
}
