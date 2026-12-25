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

const (
	defaultOpnameContraCOA  = "5108"
	defaultOpeningContraCOA = "3109"
)

func parseOpsDate(s string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %v", ErrInvalidDateFormat, err)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
}

func trimOpsPtr(p *string) *string {
	if p == nil {
		return nil
	}
	s := strings.TrimSpace(*p)
	if s == "" {
		return nil
	}
	return &s
}

func (s *service) ensureReceivableStorage(ctx context.Context, storageID string) error {
	if s.storageChecker == nil {
		return nil
	}
	info, err := s.storageChecker.GetStorageInfo(ctx, storageID)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStorageNotAllowed, err)
	}
	if activeSiteID := sitecontext.SiteIDFromContext(ctx); activeSiteID != "" && info.SiteID != "" && info.SiteID != activeSiteID {
		return ErrCrossSiteOperationNotAllowed
	}
	if info.IsVirtualStorage || info.Type == enums.StorageTypeVirtual {
		return fmt.Errorf("%w: lokasi '%s' bertipe virtual", ErrStorageNotAllowed, info.Name)
	}
	return nil
}

func (s *service) ensureVirtualStorageInActiveSite(ctx context.Context, storageID string) error {
	if s.storageChecker == nil {
		return nil
	}
	info, err := s.storageChecker.GetStorageInfo(ctx, storageID)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStorageNotAllowed, err)
	}
	if activeSiteID := sitecontext.SiteIDFromContext(ctx); activeSiteID != "" && info.SiteID != "" && info.SiteID != activeSiteID {
		return ErrCrossSiteOperationNotAllowed
	}
	if !info.IsVirtualStorage || info.Type != enums.StorageTypeVirtual {
		return fmt.Errorf("%w: lokasi '%s' bukan lokasi virtual transit", ErrStorageNotAllowed, info.Name)
	}
	return nil
}

func (s *service) validateContraCOA(ctx context.Context, opType OpnameType, code string) (*COAAccountInfo, error) {
	clean := strings.TrimSpace(code)
	if clean == "" {
		if opType == OpnameTypeOpeningStock {
			clean = defaultOpeningContraCOA
		} else {
			clean = defaultOpnameContraCOA
		}
	}
	if s.accountVerifier == nil {
		return &COAAccountInfo{ID: "acc-" + clean, Code: clean, Name: clean, IsActive: true, IsPostable: true}, nil
	}
	acc, err := s.accountVerifier.ResolvePostableAccountByCode(ctx, clean)
	if err != nil {
		return nil, err
	}
	if opType == OpnameTypeOpeningStock {
		if acc.AccountType != enums.AccountTypeEquity && acc.AccountType != enums.AccountTypeLiability && acc.AccountType != enums.AccountTypeExpense {
			return nil, fmt.Errorf("%w: akun '%s' untuk OPENING_STOCK harus bertipe EQUITY, LIABILITY, atau EXPENSE", ErrInvalidAccountType, clean)
		}
	} else {
		if acc.AccountType != enums.AccountTypeExpense && acc.AccountType != enums.AccountTypeRevenue {
			return nil, fmt.Errorf("%w: akun '%s' untuk %s harus bertipe EXPENSE atau REVENUE", ErrInvalidAccountType, clean, opType)
		}
	}
	return acc, nil
}

// ==================== Near-Expiry & Karantina Batch ====================

func (s *service) ListExpiringBatches(ctx context.Context, params ListExpiringBatchesParams) ([]ExpiringBatchResponse, int64, error) {
	return s.opsRepo.ListExpiringBatches(ctx, params)
}

func (s *service) UpdateBatchStatus(ctx context.Context, batchID string, req UpdateBatchStatusRequest, actor string) (*BatchResponse, error) {
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, ErrReasonRequired
	}
	op := normalizeActor(actor)
	var out *BatchResponse
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		batch, err := s.opsRepo.FindBatchByIDForUpdate(txCtx, batchID)
		if err != nil {
			return err
		}
		before := map[string]any{"is_active": batch.IsActive, "batch_number": batch.BatchNumber}
		batch.IsActive = req.IsActive
		batch.UpdatedAt = time.Now().UTC()
		batch.UpdatedBy = op
		if err := s.repo.UpdateBatch(txCtx, batch); err != nil {
			return err
		}
		res := BatchResponse{
			ID:             batch.ID,
			StockBalanceID: batch.StockBalanceID,
			BatchNumber:    batch.BatchNumber,
			ExpiredDate:    batch.ExpiredDate,
			Quantity:       batch.Quantity,
			HNA:            batch.HNA,
			PurchasePrice:  batch.PurchasePrice,
			IsActive:       batch.IsActive,
		}
		out = &res
		return s.writeAudit(txCtx, op, "STOCK_BATCH_STATUS_UPDATED", "STOCK_BATCH", batch.ID, before, map[string]any{"is_active": batch.IsActive, "reason": reason})
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// ==================== Stock Opname / Opening Stock / Write-Off ====================

func (s *service) prepareOpnameItems(ctx context.Context, opType OpnameType, storageID string, reqItems []OpnameItemRequest) ([]StockOpnameItem, decimal.Decimal, error) {
	if len(reqItems) == 0 {
		return nil, decimal.Zero, ErrOpnameEmptyItems
	}
	items := make([]StockOpnameItem, 0, len(reqItems))
	totalVar := decimal.Zero

	for _, ri := range reqItems {
		if ri.PhysicalQty.IsNegative() {
			return nil, decimal.Zero, ErrInvalidQuantity
		}
		if ri.UnitHNA.IsNegative() || ri.UnitCost.IsNegative() {
			return nil, decimal.Zero, ErrInvalidPrice
		}
		bn := strings.TrimSpace(ri.BatchNumber)
		if bn == "" {
			return nil, decimal.Zero, ErrBatchAndExpiryRequired
		}
		expDate, err := parseOpsDate(ri.ExpiredDate)
		if err != nil {
			return nil, decimal.Zero, err
		}
		if s.catalogReader != nil {
			ci, err := s.catalogReader.GetStockableItem(ctx, ri.ItemID)
			if err != nil {
				return nil, decimal.Zero, err
			}
			if ci.ItemType != enums.ItemTypeMedication && ci.ItemType != enums.ItemTypeGeneral {
				return nil, decimal.Zero, fmt.Errorf("%w: %s (%s)", ErrOpnameItemNotStockable, ci.Code, ci.ItemType)
			}
		}

		sysQty := decimal.Zero
		unitHNA := ri.UnitHNA.Round(2)
		unitCost := ri.UnitCost.Round(4)
		if existing, err := s.opsRepo.FindBatchSnapshot(ctx, storageID, ri.ItemID, bn, expDate); err != nil {
			return nil, decimal.Zero, err
		} else if existing != nil {
			sysQty = existing.Quantity
			if unitHNA.IsZero() {
				unitHNA = existing.HNA
			}
			if unitCost.IsZero() {
				unitCost = existing.PurchasePrice
			}
		}
		varQty := ri.PhysicalQty.Sub(sysQty)
		if opType == OpnameTypeOpeningStock && !varQty.IsPositive() {
			return nil, decimal.Zero, fmt.Errorf("%w: OPENING_STOCK wajib memiliki physical_qty > system_qty (item %s batch %s)", ErrOpnameInvalidVariance, ri.ItemID, bn)
		}
		if opType == OpnameTypeExpiredWriteOff && varQty.IsPositive() {
			return nil, decimal.Zero, fmt.Errorf("%w: EXPIRED_WRITEOFF wajib memiliki physical_qty <= system_qty (item %s batch %s)", ErrOpnameInvalidVariance, ri.ItemID, bn)
		}
		varVal := varQty.Mul(unitCost).Round(2)
		totalVar = totalVar.Add(varVal)

		items = append(items, StockOpnameItem{
			ID:            uuid.NewV7().String(),
			ItemID:        strings.TrimSpace(ri.ItemID),
			BatchNumber:   bn,
			ExpiredDate:   expDate,
			SystemQty:     sysQty,
			PhysicalQty:   ri.PhysicalQty,
			VarianceQty:   varQty,
			UnitHNA:       unitHNA,
			UnitCost:      unitCost,
			VarianceValue: varVal,
			Notes:         trimOpsPtr(ri.Notes),
		})
	}
	return items, totalVar.Round(2), nil
}

func (s *service) CreateOpnameDraft(ctx context.Context, req CreateOpnameRequest, actor string) (*OpnameResponse, error) {
	opType := req.OpnameType
	if opType == "" {
		opType = OpnameTypeStockOpname
	}
	if !opType.IsValid() {
		return nil, ErrOpnameInvalidType
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, ErrOpnameReasonRequired
	}
	opDate, err := parseOpsDate(req.OpnameDate)
	if err != nil {
		return nil, err
	}
	if err := s.ensureReceivableStorage(ctx, req.StorageID); err != nil {
		return nil, err
	}
	contraAcc, err := s.validateContraCOA(ctx, opType, req.ContraCOACode)
	if err != nil {
		return nil, err
	}
	items, totalVar, err := s.prepareOpnameItems(ctx, opType, req.StorageID, req.Items)
	if err != nil {
		return nil, err
	}

	op := normalizeActor(actor)
	var saved *StockOpname
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		num, err := s.opsRepo.NextOpnameNumber(txCtx, opDate)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		doc := &StockOpname{
			ID:                 uuid.NewV7().String(),
			OpnameNumber:       num,
			OpnameType:         opType,
			StorageID:          strings.TrimSpace(req.StorageID),
			OpnameDate:         opDate,
			ContraCOACode:      contraAcc.Code,
			Reason:             reason,
			TotalVarianceValue: totalVar,
			Status:             OpnameStatusDraft,
			CreatedAt:          now,
			CreatedBy:          op,
			UpdatedAt:          now,
			UpdatedBy:          op,
			Items:              items,
		}
		for i := range doc.Items {
			doc.Items[i].StockOpnameID = doc.ID
		}
		if err := s.opsRepo.CreateOpname(txCtx, doc); err != nil {
			return err
		}
		saved = doc
		return s.writeAudit(txCtx, op, "STOCK_OPNAME_CREATED", "STOCK_OPNAME", doc.ID, nil, ToOpnameResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToOpnameResponse(saved)
	return &res, nil
}

func (s *service) UpdateOpnameDraft(ctx context.Context, id string, req UpdateOpnameRequest, actor string) (*OpnameResponse, error) {
	opType := req.OpnameType
	if opType == "" {
		opType = OpnameTypeStockOpname
	}
	if !opType.IsValid() {
		return nil, ErrOpnameInvalidType
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, ErrOpnameReasonRequired
	}
	opDate, err := parseOpsDate(req.OpnameDate)
	if err != nil {
		return nil, err
	}
	if err := s.ensureReceivableStorage(ctx, req.StorageID); err != nil {
		return nil, err
	}
	contraAcc, err := s.validateContraCOA(ctx, opType, req.ContraCOACode)
	if err != nil {
		return nil, err
	}
	items, totalVar, err := s.prepareOpnameItems(ctx, opType, req.StorageID, req.Items)
	if err != nil {
		return nil, err
	}

	op := normalizeActor(actor)
	var updated *StockOpname
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.opsRepo.FindOpnameByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != OpnameStatusDraft {
			return ErrOpnameInvalidTransition
		}
		before := ToOpnameResponse(doc)
		doc.OpnameType = opType
		doc.StorageID = strings.TrimSpace(req.StorageID)
		doc.OpnameDate = opDate
		doc.ContraCOACode = contraAcc.Code
		doc.Reason = reason
		doc.TotalVarianceValue = totalVar
		doc.Items = items
		doc.UpdatedAt = time.Now().UTC()
		doc.UpdatedBy = op
		if err := s.opsRepo.UpdateOpnameDraft(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "STOCK_OPNAME_UPDATED", "STOCK_OPNAME", doc.ID, before, ToOpnameResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToOpnameResponse(updated)
	return &res, nil
}

func (s *service) GetOpnameByID(ctx context.Context, id string) (*OpnameResponse, error) {
	doc, err := s.opsRepo.FindOpnameByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToOpnameResponse(doc)
	return &res, nil
}

func (s *service) ListOpnames(ctx context.Context, params ListOpnamesParams) ([]OpnameResponse, int64, error) {
	rows, total, err := s.opsRepo.ListOpnames(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	out := make([]OpnameResponse, len(rows))
	for i := range rows {
		out[i] = ToOpnameResponse(&rows[i])
	}
	return out, total, nil
}

func (s *service) PostOpname(ctx context.Context, id string, idempotencyKey string, actor string) (*OpnameResponse, error) {
	cleanKey := strings.TrimSpace(idempotencyKey)
	if cleanKey == "" {
		return nil, ErrIdempotencyRequired
	}
	op := normalizeActor(actor)
	var posted *StockOpname

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		existing, err := s.opsRepo.FindOpnameByIdempotencyKey(txCtx, cleanKey)
		if err == nil && existing != nil {
			if existing.ID != id {
				return ErrDuplicateIdempotencyKey
			}
			posted = existing
			return nil
		}
		if err != nil && !errors.Is(err, ErrOpnameNotFound) {
			return err
		}

		doc, err := s.opsRepo.FindOpnameByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != OpnameStatusDraft {
			return ErrOpnameInvalidTransition
		}
		if len(doc.Items) == 0 {
			return ErrOpnameEmptyItems
		}
		if err := s.ensureReceivableStorage(txCtx, doc.StorageID); err != nil {
			return err
		}
		contraAcc, err := s.validateContraCOA(txCtx, doc.OpnameType, doc.ContraCOACode)
		if err != nil {
			return err
		}

		before := ToOpnameResponse(doc)
		// Deterministic locking order
		sort.Slice(doc.Items, func(i, j int) bool {
			if doc.Items[i].ItemID != doc.Items[j].ItemID {
				return doc.Items[i].ItemID < doc.Items[j].ItemID
			}
			if doc.Items[i].BatchNumber != doc.Items[j].BatchNumber {
				return doc.Items[i].BatchNumber < doc.Items[j].BatchNumber
			}
			return doc.Items[i].ExpiredDate.Before(doc.Items[j].ExpiredDate)
		})

		movType := MovementTypeOpnameAdjustment
		refType := ReferenceTypeOpname
		switch doc.OpnameType {
		case OpnameTypeOpeningStock:
			movType = MovementTypeOpeningStock
			refType = ReferenceTypeOpeningStock
		case OpnameTypeExpiredWriteOff:
			movType = MovementTypeExpiredWriteOff
			refType = ReferenceTypeAdjustment
		}

		// Accumulate journal deltas per inventory COA (positive = debit inventory, negative = credit inventory)
		invDeltaByCOA := make(map[string]decimal.Decimal)
		totalVarValue := decimal.Zero
		now := time.Now().UTC()

		for i := range doc.Items {
			it := &doc.Items[i]
			bal, err := s.repo.FindOrCreateBalanceForUpdate(txCtx, doc.StorageID, it.ItemID, op)
			if err != nil {
				return err
			}
			batch, _, err := s.repo.FindOrCreateBatchForUpdate(txCtx, bal.ID, it.BatchNumber, it.ExpiredDate, it.UnitHNA, it.UnitCost, op)
			if err != nil {
				return err
			}

			it.SystemQty = batch.Quantity
			variance := it.PhysicalQty.Sub(batch.Quantity)
			if doc.OpnameType == OpnameTypeOpeningStock && !variance.IsPositive() {
				return fmt.Errorf("%w: OPENING_STOCK batch %s wajib surplus", ErrOpnameInvalidVariance, it.BatchNumber)
			}
			if doc.OpnameType == OpnameTypeExpiredWriteOff && variance.IsPositive() {
				return fmt.Errorf("%w: EXPIRED_WRITEOFF batch %s wajib defisit/nol", ErrOpnameInvalidVariance, it.BatchNumber)
			}

			newBalQty := bal.Quantity.Add(variance)
			if newBalQty.IsNegative() || newBalQty.LessThan(bal.ReservedQuantity) {
				return fmt.Errorf("%w: batch %s (tersisa booking %s)", ErrOpnameBelowReserved, it.BatchNumber, bal.ReservedQuantity.String())
			}

			unitCost := it.UnitCost
			if variance.IsNegative() && batch.PurchasePrice.IsPositive() {
				unitCost = batch.PurchasePrice
			}
			if unitCost.IsZero() && batch.PurchasePrice.IsPositive() {
				unitCost = batch.PurchasePrice
			}
			if variance.IsPositive() && it.UnitCost.IsPositive() {
				prevVal := batch.Quantity.Mul(batch.PurchasePrice)
				addVal := variance.Mul(it.UnitCost)
				totalQty := batch.Quantity.Add(variance)
				if totalQty.IsPositive() {
					batch.PurchasePrice = prevVal.Add(addVal).Div(totalQty).Round(4)
				}
			}
			if it.UnitHNA.IsPositive() {
				batch.HNA = it.UnitHNA.Round(2)
			}

			balBefore := bal.Quantity
			batch.Quantity = it.PhysicalQty
			if doc.OpnameType == OpnameTypeExpiredWriteOff && batch.Quantity.IsZero() {
				batch.IsActive = false
			}
			batch.UpdatedAt = now
			batch.UpdatedBy = op
			if err := s.repo.UpdateBatch(txCtx, batch); err != nil {
				return err
			}

			bal.Quantity = newBalQty
			bal.UpdatedAt = now
			bal.UpdatedBy = op
			if err := s.repo.UpdateBalance(txCtx, bal); err != nil {
				return err
			}

			it.VarianceQty = variance
			it.UnitCost = unitCost.Round(4)
			it.VarianceValue = variance.Mul(unitCost).Round(2)
			it.StockBalanceID = &bal.ID
			it.StockBatchID = &batch.ID
			totalVarValue = totalVarValue.Add(it.VarianceValue)

			if !variance.IsZero() {
				noteStr := fmt.Sprintf("%s (%s): %s", doc.OpnameType, doc.OpnameNumber, doc.Reason)
				mov := &StockMovement{
					ID:                uuid.NewV7().String(),
					StockBalanceID:    bal.ID,
					StockBatchID:      &batch.ID,
					MovementType:      movType,
					Quantity:          variance,
					BalanceBefore:     balBefore,
					BalanceAfter:      newBalQty,
					UnitPurchasePrice: unitCost.Round(4),
					ReferenceType:     refType,
					ReferenceID:       doc.ID,
					Notes:             &noteStr,
					CreatedAt:         now,
					CreatedBy:         op,
				}
				if err := s.repo.AppendMovement(txCtx, mov); err != nil {
					return err
				}
				it.StockMovementID = &mov.ID
			}

			if !it.VarianceValue.IsZero() && s.catalogReader != nil && s.journalPort != nil {
				ci, err := s.catalogReader.GetStockableItem(txCtx, it.ItemID)
				if err != nil {
					return err
				}
				if ci.InventoryCOACode == nil || strings.TrimSpace(*ci.InventoryCOACode) == "" {
					return fmt.Errorf("%w: %s", ErrOpnameProductLineCOAMissing, ci.Code)
				}
				invCode := strings.TrimSpace(*ci.InventoryCOACode)
				invDeltaByCOA[invCode] = invDeltaByCOA[invCode].Add(it.VarianceValue)
			}
		}

		// Post balanced SYSTEM_INVENTORY journal if any COA delta is non-zero
		if s.journalPort != nil && len(invDeltaByCOA) > 0 {
			var lines []InventoryJournalLine
			netDebitContra := decimal.Zero
			codes := make([]string, 0, len(invDeltaByCOA))
			for c := range invDeltaByCOA {
				codes = append(codes, c)
			}
			sort.Strings(codes)
			for _, code := range codes {
				delta := invDeltaByCOA[code].Round(2)
				if delta.IsZero() {
					continue
				}
				acc, err := s.accountVerifier.ResolvePostableAccountByCode(txCtx, code)
				if err != nil {
					return err
				}
				memo := fmt.Sprintf("%s %s (%s)", doc.OpnameType, doc.OpnameNumber, code)
				if delta.IsPositive() {
					lines = append(lines, InventoryJournalLine{
						AccountID: acc.ID,
						Position:  JournalPositionDebit,
						Amount:    delta,
						Memo:      &memo,
					})
					netDebitContra = netDebitContra.Sub(delta)
				} else {
					absAmt := delta.Abs()
					lines = append(lines, InventoryJournalLine{
						AccountID: acc.ID,
						Position:  JournalPositionCredit,
						Amount:    absAmt,
						Memo:      &memo,
					})
					netDebitContra = netDebitContra.Add(absAmt)
				}
			}
			if len(lines) > 0 && !netDebitContra.IsZero() {
				memo := fmt.Sprintf("Lawan %s %s", doc.OpnameType, doc.OpnameNumber)
				if netDebitContra.IsPositive() {
					lines = append(lines, InventoryJournalLine{
						AccountID: contraAcc.ID,
						Position:  JournalPositionDebit,
						Amount:    netDebitContra,
						Memo:      &memo,
					})
				} else {
					lines = append(lines, InventoryJournalLine{
						AccountID: contraAcc.ID,
						Position:  JournalPositionCredit,
						Amount:    netDebitContra.Abs(),
						Memo:      &memo,
					})
				}
			}
			if len(lines) >= 2 {
				jRes, err := s.journalPort.PostInventoryJournal(txCtx, InventoryJournalInput{
					EntryDate:       doc.OpnameDate,
					Description:     fmt.Sprintf("%s %s: %s", doc.OpnameType, doc.OpnameNumber, doc.Reason),
					ReferenceNumber: doc.OpnameNumber,
					IdempotencyKey:  "opn:" + cleanKey,
					SourceID:        "STOCK_OPNAME:" + doc.ID,
					Lines:           lines,
					Actor:           op,
				})
				if err != nil {
					return err
				}
				doc.JournalEntryID = &jRes.JournalEntryID
			}
		}

		doc.TotalVarianceValue = totalVarValue.Round(2)
		doc.Status = OpnameStatusPosted
		doc.IdempotencyKey = &cleanKey
		doc.PostedAt = &now
		doc.PostedBy = &op
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.opsRepo.UpdateOpnamePosted(txCtx, doc); err != nil {
			if isUniqueErr(err) {
				return ErrDuplicateIdempotencyKey
			}
			return err
		}
		posted = doc
		return s.writeAudit(txCtx, op, "STOCK_OPNAME_POSTED", "STOCK_OPNAME", doc.ID, before, ToOpnameResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToOpnameResponse(posted)
	return &res, nil
}

func (s *service) CancelOpname(ctx context.Context, id string, reason string, actor string) (*OpnameResponse, error) {
	op := normalizeActor(actor)
	var updated *StockOpname
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.opsRepo.FindOpnameByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != OpnameStatusDraft {
			return ErrOpnameInvalidTransition
		}
		before := ToOpnameResponse(doc)
		now := time.Now().UTC()
		doc.Status = OpnameStatusCancelled
		doc.CancelledAt = &now
		doc.CancelledBy = &op
		if r := strings.TrimSpace(reason); r != "" {
			doc.CancelReason = &r
		}
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.opsRepo.UpdateOpnameCancelled(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "STOCK_OPNAME_CANCELLED", "STOCK_OPNAME", doc.ID, before, ToOpnameResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToOpnameResponse(updated)
	return &res, nil
}

// ==================== Stock Transfer Requests ====================

func (s *service) CreateTransferRequest(ctx context.Context, req CreateTransferRequestPayload, actor string) (*TransferRequestResponse, error) {
	if strings.TrimSpace(req.FromStorageID) == strings.TrimSpace(req.ToStorageID) {
		return nil, ErrTransferRequestSameStorage
	}
	if len(req.Items) == 0 {
		return nil, ErrTransferRequestEmptyItems
	}
	reqDate, err := parseOpsDate(req.RequestDate)
	if err != nil {
		return nil, err
	}
	priority := req.Priority
	if priority == "" {
		priority = TransferPriorityNormal
	}
	if !priority.IsValid() {
		priority = TransferPriorityNormal
	}
	if err := s.ensureReceivableStorage(ctx, req.FromStorageID); err != nil {
		return nil, err
	}
	if err := s.ensureReceivableStorage(ctx, req.ToStorageID); err != nil {
		return nil, err
	}

	items := make([]StockTransferRequestItem, len(req.Items))
	for i, ri := range req.Items {
		if !ri.RequestedQty.IsPositive() {
			return nil, ErrInvalidQuantity
		}
		items[i] = StockTransferRequestItem{
			ID:           uuid.NewV7().String(),
			ItemID:       strings.TrimSpace(ri.ItemID),
			RequestedQty: ri.RequestedQty,
			ApprovedQty:  decimal.Zero,
			FulfilledQty: decimal.Zero,
			Notes:        trimOpsPtr(ri.Notes),
		}
	}

	op := normalizeActor(actor)
	var saved *StockTransferRequest
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		num, err := s.opsRepo.NextTransferRequestNumber(txCtx, reqDate)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		doc := &StockTransferRequest{
			ID:            uuid.NewV7().String(),
			RequestNumber: num,
			FromStorageID: strings.TrimSpace(req.FromStorageID),
			ToStorageID:   strings.TrimSpace(req.ToStorageID),
			RequestDate:   reqDate,
			Priority:      priority,
			Status:        TransferRequestStatusDraft,
			Notes:         trimOpsPtr(req.Notes),
			CreatedAt:     now,
			CreatedBy:     op,
			UpdatedAt:     now,
			UpdatedBy:     op,
			Items:         items,
		}
		for i := range doc.Items {
			doc.Items[i].TransferRequestID = doc.ID
		}
		if err := s.opsRepo.CreateTransferRequest(txCtx, doc); err != nil {
			return err
		}
		saved = doc
		return s.writeAudit(txCtx, op, "TRANSFER_REQUEST_CREATED", "STOCK_TRANSFER_REQUEST", doc.ID, nil, ToTransferRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToTransferRequestResponse(saved)
	return &res, nil
}

func (s *service) GetTransferRequestByID(ctx context.Context, id string) (*TransferRequestResponse, error) {
	doc, err := s.opsRepo.FindTransferRequestByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToTransferRequestResponse(doc)
	return &res, nil
}

func (s *service) ListTransferRequests(ctx context.Context, params ListTransferRequestsParams) ([]TransferRequestResponse, int64, error) {
	rows, total, err := s.opsRepo.ListTransferRequests(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	out := make([]TransferRequestResponse, len(rows))
	for i := range rows {
		out[i] = ToTransferRequestResponse(&rows[i])
	}
	return out, total, nil
}

func (s *service) SubmitTransferRequest(ctx context.Context, id string, actor string) (*TransferRequestResponse, error) {
	op := normalizeActor(actor)
	var updated *StockTransferRequest
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.opsRepo.FindTransferRequestByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != TransferRequestStatusDraft {
			return ErrTransferRequestInvalidState
		}
		before := ToTransferRequestResponse(doc)
		now := time.Now().UTC()
		doc.Status = TransferRequestStatusSubmitted
		doc.SubmittedAt = &now
		doc.SubmittedBy = &op
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.opsRepo.UpdateTransferRequestStatus(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "TRANSFER_REQUEST_SUBMITTED", "STOCK_TRANSFER_REQUEST", doc.ID, before, ToTransferRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToTransferRequestResponse(updated)
	return &res, nil
}

func (s *service) ApproveTransferRequest(ctx context.Context, id string, req ApproveTransferRequestPayload, actor string) (*TransferRequestResponse, error) {
	op := normalizeActor(actor)
	overrideQty := make(map[string]decimal.Decimal, len(req.Items))
	for _, it := range req.Items {
		if it.ApprovedQty.IsNegative() {
			return nil, ErrTransferRequestInvalidApproveQt
		}
		overrideQty[it.ID] = it.ApprovedQty
	}

	var updated *StockTransferRequest
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.opsRepo.FindTransferRequestByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != TransferRequestStatusSubmitted {
			return ErrTransferRequestInvalidState
		}
		if s.enforceMakerChecker {
			if strings.EqualFold(doc.CreatedBy, op) || (doc.SubmittedBy != nil && strings.EqualFold(*doc.SubmittedBy, op)) {
				return ErrTransferRequestMakerChecker
			}
		}
		before := ToTransferRequestResponse(doc)
		anyApproved := false
		for i := range doc.Items {
			it := &doc.Items[i]
			if q, ok := overrideQty[it.ID]; ok {
				if q.GreaterThan(it.RequestedQty) {
					return ErrTransferRequestInvalidApproveQt
				}
				it.ApprovedQty = q
			} else {
				it.ApprovedQty = it.RequestedQty
			}
			if it.ApprovedQty.IsPositive() {
				anyApproved = true
			}
		}
		if !anyApproved {
			return ErrTransferRequestInvalidApproveQt
		}
		now := time.Now().UTC()
		doc.Status = TransferRequestStatusApproved
		doc.ApprovedAt = &now
		doc.ApprovedBy = &op
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.opsRepo.UpdateTransferRequestStatus(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "TRANSFER_REQUEST_APPROVED", "STOCK_TRANSFER_REQUEST", doc.ID, before, ToTransferRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToTransferRequestResponse(updated)
	return &res, nil
}

func (s *service) RejectTransferRequest(ctx context.Context, id string, reason string, actor string) (*TransferRequestResponse, error) {
	r := strings.TrimSpace(reason)
	if r == "" {
		return nil, ErrReasonRequired
	}
	op := normalizeActor(actor)
	var updated *StockTransferRequest
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.opsRepo.FindTransferRequestByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != TransferRequestStatusSubmitted {
			return ErrTransferRequestInvalidState
		}
		before := ToTransferRequestResponse(doc)
		now := time.Now().UTC()
		doc.Status = TransferRequestStatusRejected
		doc.RejectedAt = &now
		doc.RejectedBy = &op
		doc.RejectionReason = &r
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.opsRepo.UpdateTransferRequestStatus(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "TRANSFER_REQUEST_REJECTED", "STOCK_TRANSFER_REQUEST", doc.ID, before, ToTransferRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToTransferRequestResponse(updated)
	return &res, nil
}

func (s *service) FulfillTransferRequest(ctx context.Context, id string, idempotencyKey string, actor string) (*TransferRequestResponse, error) {
	cleanKey := strings.TrimSpace(idempotencyKey)
	if cleanKey == "" {
		return nil, ErrIdempotencyRequired
	}
	op := normalizeActor(actor)
	var updated *StockTransferRequest

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		existing, err := s.opsRepo.FindTransferRequestByIdempotencyKey(txCtx, cleanKey)
		if err == nil && existing != nil {
			if existing.ID != id {
				return ErrDuplicateIdempotencyKey
			}
			updated = existing
			return nil
		}
		if err != nil && !errors.Is(err, ErrTransferRequestNotFound) {
			return err
		}

		doc, err := s.opsRepo.FindTransferRequestByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != TransferRequestStatusApproved {
			return ErrTransferRequestInvalidState
		}
		if err := s.ensureReceivableStorage(txCtx, doc.FromStorageID); err != nil {
			return err
		}
		if err := s.ensureReceivableStorage(txCtx, doc.ToStorageID); err != nil {
			return err
		}
		before := ToTransferRequestResponse(doc)
		sort.Slice(doc.Items, func(i, j int) bool {
			return doc.Items[i].ItemID < doc.Items[j].ItemID
		})

		now := time.Now().UTC()
		for i := range doc.Items {
			it := &doc.Items[i]
			if !it.ApprovedQty.IsPositive() {
				continue
			}
			if err := s.executeSingleTransferFEFO(txCtx, doc.FromStorageID, doc.ToStorageID, it.ItemID, it.ApprovedQty, ReferenceTypeTransferRequest, doc.ID, fmt.Sprintf("Pemenuhan mutasi %s", doc.RequestNumber), op, now); err != nil {
				return err
			}
			it.FulfilledQty = it.ApprovedQty
		}

		doc.Status = TransferRequestStatusFulfilled
		doc.IdempotencyKey = &cleanKey
		doc.FulfilledAt = &now
		doc.FulfilledBy = &op
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.opsRepo.UpdateTransferRequestFulfilled(txCtx, doc); err != nil {
			if isUniqueErr(err) {
				return ErrDuplicateIdempotencyKey
			}
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "TRANSFER_REQUEST_FULFILLED", "STOCK_TRANSFER_REQUEST", doc.ID, before, ToTransferRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToTransferRequestResponse(updated)
	return &res, nil
}

func (s *service) executeSingleTransferFEFO(ctx context.Context, fromStorageID, toStorageID, itemID string, qty decimal.Decimal, refType ReferenceType, refID, notes, actor string, now time.Time) error {
	var fromBal, toBal *StockBalance
	var err error
	if fromStorageID < toStorageID {
		fromBal, err = s.repo.FindBalanceForUpdate(ctx, fromStorageID, itemID)
		if err != nil {
			return err
		}
		toBal, err = s.repo.FindOrCreateBalanceForUpdate(ctx, toStorageID, itemID, actor)
		if err != nil {
			return err
		}
	} else {
		toBal, err = s.repo.FindOrCreateBalanceForUpdate(ctx, toStorageID, itemID, actor)
		if err != nil {
			return err
		}
		fromBal, err = s.repo.FindBalanceForUpdate(ctx, fromStorageID, itemID)
		if err != nil {
			return err
		}
	}
	if fromBal.AvailableQuantity().LessThan(qty) {
		return ErrInsufficientStock
	}
	batches, err := s.repo.ListActiveBatchesFEFOForUpdate(ctx, fromBal.ID)
	if err != nil {
		return err
	}
	remaining := qty
	fromRunning := fromBal.Quantity
	toRunning := toBal.Quantity
	var notesPtr *string
	if t := strings.TrimSpace(notes); t != "" {
		notesPtr = &t
	}
	for i := range batches {
		if !remaining.IsPositive() {
			break
		}
		src := &batches[i]
		if !src.Quantity.IsPositive() {
			continue
		}
		moveQty := remaining
		if src.Quantity.LessThan(moveQty) {
			moveQty = src.Quantity
		}
		src.Quantity = src.Quantity.Sub(moveQty)
		src.UpdatedAt = now
		src.UpdatedBy = actor
		if err := s.repo.UpdateBatch(ctx, src); err != nil {
			return err
		}
		dst, isNew, err := s.repo.FindOrCreateBatchForUpdate(ctx, toBal.ID, src.BatchNumber, src.ExpiredDate, src.HNA, src.PurchasePrice, actor)
		if err != nil {
			return err
		}
		if isNew || !dst.Quantity.IsPositive() {
			dst.PurchasePrice = src.PurchasePrice
			dst.HNA = src.HNA
		} else {
			prevVal := dst.Quantity.Mul(dst.PurchasePrice)
			addVal := moveQty.Mul(src.PurchasePrice)
			dst.PurchasePrice = prevVal.Add(addVal).Div(dst.Quantity.Add(moveQty)).Round(4)
		}
		dst.Quantity = dst.Quantity.Add(moveQty)
		dst.IsActive = true
		dst.UpdatedAt = now
		dst.UpdatedBy = actor
		if err := s.repo.UpdateBatch(ctx, dst); err != nil {
			return err
		}

		fromBefore := fromRunning
		fromRunning = fromRunning.Sub(moveQty)
		if err := s.repo.AppendMovement(ctx, &StockMovement{
			ID: uuid.NewV7().String(), StockBalanceID: fromBal.ID, StockBatchID: &src.ID,
			MovementType: MovementTypeTransferOut, Quantity: moveQty.Neg(),
			BalanceBefore: fromBefore, BalanceAfter: fromRunning, UnitPurchasePrice: src.PurchasePrice,
			ReferenceType: refType, ReferenceID: refID, Notes: notesPtr, CreatedAt: now, CreatedBy: actor,
		}); err != nil {
			return err
		}

		toBefore := toRunning
		toRunning = toRunning.Add(moveQty)
		if err := s.repo.AppendMovement(ctx, &StockMovement{
			ID: uuid.NewV7().String(), StockBalanceID: toBal.ID, StockBatchID: &dst.ID,
			MovementType: MovementTypeTransferIn, Quantity: moveQty,
			BalanceBefore: toBefore, BalanceAfter: toRunning, UnitPurchasePrice: src.PurchasePrice,
			ReferenceType: refType, ReferenceID: refID, Notes: notesPtr, CreatedAt: now, CreatedBy: actor,
		}); err != nil {
			return err
		}
		remaining = remaining.Sub(moveQty)
	}
	if remaining.IsPositive() {
		return ErrInsufficientBatchStock
	}
	fromBal.Quantity = fromRunning
	fromBal.UpdatedAt = now
	fromBal.UpdatedBy = actor
	if err := s.repo.UpdateBalance(ctx, fromBal); err != nil {
		return err
	}
	toBal.Quantity = toRunning
	toBal.UpdatedAt = now
	toBal.UpdatedBy = actor
	return s.repo.UpdateBalance(ctx, toBal)
}

func (s *service) CancelTransferRequest(ctx context.Context, id string, reason string, actor string) (*TransferRequestResponse, error) {
	op := normalizeActor(actor)
	var updated *StockTransferRequest
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		doc, err := s.opsRepo.FindTransferRequestByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if doc.Status != TransferRequestStatusDraft && doc.Status != TransferRequestStatusSubmitted && doc.Status != TransferRequestStatusApproved {
			return ErrTransferRequestInvalidState
		}
		before := ToTransferRequestResponse(doc)
		now := time.Now().UTC()
		doc.Status = TransferRequestStatusCancelled
		doc.CancelledAt = &now
		doc.CancelledBy = &op
		if r := strings.TrimSpace(reason); r != "" {
			doc.CancelReason = &r
		}
		doc.UpdatedAt = now
		doc.UpdatedBy = op
		if err := s.opsRepo.UpdateTransferRequestStatus(txCtx, doc); err != nil {
			return err
		}
		updated = doc
		return s.writeAudit(txCtx, op, "TRANSFER_REQUEST_CANCELLED", "STOCK_TRANSFER_REQUEST", doc.ID, before, ToTransferRequestResponse(doc))
	}); err != nil {
		return nil, err
	}
	res := ToTransferRequestResponse(updated)
	return &res, nil
}
