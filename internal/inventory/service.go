package inventory

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"uuid"

	"hosim-go/internal/audit"
	"hosim-go/internal/database"

	"github.com/shopspring/decimal"
)

// Service adalah kontrak lengkap domain inventory untuk HTTP transport dan modul eksternal.
type Service interface {
	StockService
	GetBalanceByID(ctx context.Context, id string) (*BalanceDetailResponse, error)
	ListBalances(ctx context.Context, params ListBalanceParams) ([]BalanceResponse, int64, error)
	ListMovements(ctx context.Context, balanceID string, params ListMovementParams) ([]MovementResponse, int64, error)
	UpdateThreshold(ctx context.Context, balanceID string, req UpdateThresholdRequest, actor string) (*BalanceResponse, error)

	// Near-Expiry & Karantina Batch
	ListExpiringBatches(ctx context.Context, params ListExpiringBatchesParams) ([]ExpiringBatchResponse, int64, error)
	UpdateBatchStatus(ctx context.Context, batchID string, req UpdateBatchStatusRequest, actor string) (*BatchResponse, error)

	// Stock Opname, Opening Stock & Expired Write-Off
	CreateOpnameDraft(ctx context.Context, req CreateOpnameRequest, actor string) (*OpnameResponse, error)
	UpdateOpnameDraft(ctx context.Context, id string, req UpdateOpnameRequest, actor string) (*OpnameResponse, error)
	GetOpnameByID(ctx context.Context, id string) (*OpnameResponse, error)
	ListOpnames(ctx context.Context, params ListOpnamesParams) ([]OpnameResponse, int64, error)
	PostOpname(ctx context.Context, id string, idempotencyKey string, actor string) (*OpnameResponse, error)
	CancelOpname(ctx context.Context, id string, reason string, actor string) (*OpnameResponse, error)

	// Permintaan Mutasi Depo (Stock Transfer Request)
	CreateTransferRequest(ctx context.Context, req CreateTransferRequestPayload, actor string) (*TransferRequestResponse, error)
	GetTransferRequestByID(ctx context.Context, id string) (*TransferRequestResponse, error)
	ListTransferRequests(ctx context.Context, params ListTransferRequestsParams) ([]TransferRequestResponse, int64, error)
	SubmitTransferRequest(ctx context.Context, id string, actor string) (*TransferRequestResponse, error)
	ApproveTransferRequest(ctx context.Context, id string, req ApproveTransferRequestPayload, actor string) (*TransferRequestResponse, error)
	RejectTransferRequest(ctx context.Context, id string, reason string, actor string) (*TransferRequestResponse, error)
	FulfillTransferRequest(ctx context.Context, id string, idempotencyKey string, actor string) (*TransferRequestResponse, error)
	CancelTransferRequest(ctx context.Context, id string, reason string, actor string) (*TransferRequestResponse, error)

	// Permintaan Distribusi (DRQ)
	CreateDistributionRequest(ctx context.Context, req CreateDistributionRequestPayload, actor string) (*DistributionRequestResponse, error)
	UpdateDistributionRequest(ctx context.Context, id string, req UpdateDistributionRequestPayload, actor string) (*DistributionRequestResponse, error)
	GetDistributionRequestByID(ctx context.Context, id string) (*DistributionRequestResponse, error)
	ListDistributionRequests(ctx context.Context, params ListDistributionRequestsParams) ([]DistributionRequestResponse, int64, error)
	ProposeDistributionRequest(ctx context.Context, id string, actor string) (*DistributionRequestResponse, error)
	RejectDistributionRequest(ctx context.Context, id string, reason string, actor string) (*DistributionRequestResponse, error)
	CloseDistributionRequest(ctx context.Context, id string, reason string, actor string) (*DistributionRequestResponse, error)
	CancelDistributionRequest(ctx context.Context, id string, reason string, actor string) (*DistributionRequestResponse, error)

	// Distribusi Gudang / SBBK dengan Lokasi Virtual Transit (DST)
	ListAvailableBatches(ctx context.Context, storageID, itemID string) ([]AvailableBatchResponse, error)
	CreateDistribution(ctx context.Context, req CreateDistributionPayload, actor string) (*DistributionResponse, error)
	UpdateDistribution(ctx context.Context, id string, req UpdateDistributionPayload, actor string) (*DistributionResponse, error)
	GetDistributionByID(ctx context.Context, id string) (*DistributionResponse, error)
	ListDistributions(ctx context.Context, params ListDistributionsParams) ([]DistributionResponse, int64, error)
	ApproveDistribution(ctx context.Context, id string, actor string) (*DistributionResponse, error)
	DeliverDistribution(ctx context.Context, id string, req DeliverDistributionPayload, actor string) (*DistributionResponse, error)
	ConfirmDistribution(ctx context.Context, id string, req ConfirmDistributionPayload, actor string) (*DistributionResponse, error)
	RejectDistribution(ctx context.Context, id string, req RejectDistributionPayload, actor string) (*DistributionResponse, error)
	CancelDistribution(ctx context.Context, id string, reason string, actor string) (*DistributionResponse, error)
}

// ServiceOption mengonfigurasi dependensi opsional untuk Inventory Service.
type ServiceOption func(*service)

// WithTransactionManager menyuntikkan TransactionManager untuk atomisitas mutasi stok & audit.
func WithTransactionManager(txManager database.TransactionManager) ServiceOption {
	return func(s *service) {
		s.txManager = txManager
	}
}

// WithAuditWriter menyuntikkan AuditWriter untuk pencatatan jejak audit operasional stok.
func WithAuditWriter(auditWriter audit.AuditWriter) ServiceOption {
	return func(s *service) {
		s.auditWriter = auditWriter
	}
}

// WithOpsRepository menyuntikkan OpsRepository opsional (berguna untuk unit test).
func WithOpsRepository(opsRepo OpsRepository) ServiceOption {
	return func(s *service) { s.opsRepo = opsRepo }
}

// WithDistributionRepository menyuntikkan DistributionRepository opsional (berguna untuk unit test).
func WithDistributionRepository(distRepo DistributionRepository) ServiceOption {
	return func(s *service) { s.distRepo = distRepo }
}

// WithVirtualStorageResolver menyuntikkan resolver lokasi virtual transit distribusi.
func WithVirtualStorageResolver(vr VirtualStorageResolver) ServiceOption {
	return func(s *service) { s.virtualStorageResolver = vr }
}

// WithCatalogReader menyuntikkan pembaca metadata item & COA persediaan.
func WithCatalogReader(r CatalogInventoryReader) ServiceOption {
	return func(s *service) { s.catalogReader = r }
}

// WithStorageChecker menyuntikkan verifikator lokasi gudang/depo.
// Bila implementasi sekaligus memenuhi VirtualStorageResolver, resolver ikut terdaftar otomatis.
func WithStorageChecker(sc StorageChecker) ServiceOption {
	return func(s *service) {
		s.storageChecker = sc
		if vr, ok := sc.(VirtualStorageResolver); ok {
			s.virtualStorageResolver = vr
		}
	}
}

// WithAccountVerifier menyuntikkan verifikator akun COA postable.
func WithAccountVerifier(av AccountVerifier) ServiceOption {
	return func(s *service) { s.accountVerifier = av }
}

// WithAccountingJournalPort menyuntikkan port posting jurnal otomatis SYSTEM_INVENTORY.
func WithAccountingJournalPort(jp AccountingJournalPort) ServiceOption {
	return func(s *service) { s.journalPort = jp }
}

// WithMakerChecker mengaktifkan/menonaktifkan pemisahan pembuat dan penyetuju permintaan mutasi depo.
func WithMakerChecker(enforce bool) ServiceOption {
	return func(s *service) { s.enforceMakerChecker = enforce }
}

type service struct {
	repo                   Repository
	opsRepo                OpsRepository
	distRepo               DistributionRepository
	txManager              database.TransactionManager
	auditWriter            audit.AuditWriter
	catalogReader          CatalogInventoryReader
	storageChecker         StorageChecker
	virtualStorageResolver VirtualStorageResolver
	accountVerifier        AccountVerifier
	journalPort            AccountingJournalPort
	enforceMakerChecker    bool
}

// NewService membuat instance Service inventory.
func NewService(repo Repository, opts ...ServiceOption) Service {
	s := &service{repo: repo}
	if op, ok := repo.(OpsRepository); ok {
		s.opsRepo = op
	}
	if dr, ok := repo.(DistributionRepository); ok {
		s.distRepo = dr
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

func (s *service) writeAudit(ctx context.Context, operator, action, resourceType, resourceID string, before, after any) error {
	if s.auditWriter == nil {
		return nil
	}
	actor := audit.ResolveActor(ctx, operator)
	return s.auditWriter.Write(ctx, audit.AuditEntry{
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        action,
		ResourceType:  resourceType,
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func normalizeActor(actor string) string {
	a := strings.TrimSpace(actor)
	if a == "" {
		return "SYSTEM"
	}
	return a
}

// ReserveStock mem-booking stok bebas untuk alokasi resep tanpa mengurangi stok fisik.
func (s *service) ReserveStock(ctx context.Context, cmd ReserveStockCommand) error {
	if !cmd.Quantity.IsPositive() {
		return ErrInvalidQuantity
	}
	if strings.TrimSpace(cmd.StorageID) == "" || strings.TrimSpace(cmd.ItemID) == "" || strings.TrimSpace(cmd.ReferenceID) == "" {
		return ErrInvalidReference
	}

	actor := normalizeActor(cmd.Actor)
	return s.runInTx(ctx, func(txCtx context.Context) error {
		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if existing, err := s.repo.FindIdempotency(txCtx, "RESERVE", key); err != nil {
				return err
			} else if existing != nil {
				if existing.ReferenceID != cmd.ReferenceID {
					return ErrDuplicateIdempotencyKey
				}
				return nil
			}
		}

		bal, err := s.repo.FindBalanceForUpdate(txCtx, cmd.StorageID, cmd.ItemID)
		if err != nil {
			return err
		}
		if bal.AvailableQuantity().LessThan(cmd.Quantity) {
			return ErrReservationExceedsStock
		}

		before := bal.ReservedQuantity
		bal.ReservedQuantity = bal.ReservedQuantity.Add(cmd.Quantity)
		bal.UpdatedAt = time.Now().UTC()
		bal.UpdatedBy = actor

		if err := s.repo.UpdateBalance(txCtx, bal); err != nil {
			return err
		}

		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if err := s.saveIdempotency(txCtx, key, "RESERVE", cmd.ReferenceID, nil); err != nil {
				return err
			}
		}
		return s.writeAudit(txCtx, actor, "STOCK_RESERVE", "STOCK_BALANCE", bal.ID,
			map[string]any{"reserved_quantity": before, "reference_id": cmd.ReferenceID},
			map[string]any{"reserved_quantity": bal.ReservedQuantity, "reference_id": cmd.ReferenceID},
		)
	})
}

// ReleaseStock melepaskan booking stok yang sebelumnya direservasi.
func (s *service) ReleaseStock(ctx context.Context, cmd ReleaseStockCommand) error {
	if !cmd.Quantity.IsPositive() {
		return ErrInvalidQuantity
	}
	if strings.TrimSpace(cmd.StorageID) == "" || strings.TrimSpace(cmd.ItemID) == "" || strings.TrimSpace(cmd.ReferenceID) == "" {
		return ErrInvalidReference
	}

	actor := normalizeActor(cmd.Actor)
	return s.runInTx(ctx, func(txCtx context.Context) error {
		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if existing, err := s.repo.FindIdempotency(txCtx, "RELEASE", key); err != nil {
				return err
			} else if existing != nil {
				if existing.ReferenceID != cmd.ReferenceID {
					return ErrDuplicateIdempotencyKey
				}
				return nil
			}
		}

		bal, err := s.repo.FindBalanceForUpdate(txCtx, cmd.StorageID, cmd.ItemID)
		if err != nil {
			return err
		}
		if bal.ReservedQuantity.LessThan(cmd.Quantity) {
			return ErrReservationExceedsStock
		}

		before := bal.ReservedQuantity
		bal.ReservedQuantity = bal.ReservedQuantity.Sub(cmd.Quantity)
		bal.UpdatedAt = time.Now().UTC()
		bal.UpdatedBy = actor

		if err := s.repo.UpdateBalance(txCtx, bal); err != nil {
			return err
		}
		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if err := s.saveIdempotency(txCtx, key, "RELEASE", cmd.ReferenceID, nil); err != nil {
				return err
			}
		}
		return s.writeAudit(txCtx, actor, "STOCK_RELEASE", "STOCK_BALANCE", bal.ID,
			map[string]any{"reserved_quantity": before, "reference_id": cmd.ReferenceID, "reason": cmd.Reason},
			map[string]any{"reserved_quantity": bal.ReservedQuantity, "reference_id": cmd.ReferenceID},
		)
	})
}

// DispenseStock mengurangi stok fisik dan reserved_quantity secara FEFO serta mencatat kartu stok dan COGS.
func (s *service) DispenseStock(ctx context.Context, cmd DispenseStockCommand) (*DispenseStockResult, error) {
	if !cmd.Quantity.IsPositive() {
		return nil, ErrInvalidQuantity
	}
	if strings.TrimSpace(cmd.StorageID) == "" || strings.TrimSpace(cmd.ItemID) == "" || strings.TrimSpace(cmd.ReferenceID) == "" {
		return nil, ErrInvalidReference
	}
	refType := cmd.ReferenceType
	if !refType.IsValid() {
		refType = ReferenceTypeDispensing
	}

	actor := normalizeActor(cmd.Actor)
	var result *DispenseStockResult

	err := s.runInTx(ctx, func(txCtx context.Context) error {
		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if existing, err := s.repo.FindIdempotency(txCtx, "DISPENSE", key); err != nil {
				return err
			} else if existing != nil {
				if existing.ReferenceID == cmd.ReferenceID && existing.ResponsePayload != nil && *existing.ResponsePayload != "" {
					var cached DispenseStockResult
					if err := json.Unmarshal([]byte(*existing.ResponsePayload), &cached); err == nil {
						result = &cached
						return nil
					}
				}
				return ErrDuplicateIdempotencyKey
			}
		}

		bal, err := s.repo.FindBalanceForUpdate(txCtx, cmd.StorageID, cmd.ItemID)
		if err != nil {
			return err
		}
		if bal.ReservedQuantity.LessThan(cmd.Quantity) || bal.Quantity.LessThan(cmd.Quantity) {
			return ErrInsufficientStock
		}

		batches, err := s.repo.ListActiveBatchesFEFOForUpdate(txCtx, bal.ID)
		if err != nil {
			return err
		}

		remaining := cmd.Quantity
		runningBal := bal.Quantity
		totalCOGS := decimal.Zero
		allocations := make([]DispenseBatchAllocation, 0, len(batches))
		now := time.Now().UTC()

		for i := range batches {
			if !remaining.IsPositive() {
				break
			}
			batch := &batches[i]
			if !batch.Quantity.IsPositive() {
				continue
			}

			take := remaining
			if batch.Quantity.LessThan(take) {
				take = batch.Quantity
			}

			batch.Quantity = batch.Quantity.Sub(take)
			batch.UpdatedAt = now
			batch.UpdatedBy = actor
			if err := s.repo.UpdateBatch(txCtx, batch); err != nil {
				return err
			}

			balBefore := runningBal
			runningBal = runningBal.Sub(take)
			batchID := batch.ID
			mov := &StockMovement{
				ID:                uuid.NewV7().String(),
				StockBalanceID:    bal.ID,
				StockBatchID:      &batchID,
				MovementType:      MovementTypeDispense,
				Quantity:          take.Neg(),
				BalanceBefore:     balBefore,
				BalanceAfter:      runningBal,
				UnitPurchasePrice: batch.PurchasePrice,
				ReferenceType:     refType,
				ReferenceID:       cmd.ReferenceID,
				CreatedAt:         now,
				CreatedBy:         actor,
			}
			if err := s.repo.AppendMovement(txCtx, mov); err != nil {
				return err
			}

			totalCOGS = totalCOGS.Add(take.Mul(batch.PurchasePrice))
			allocations = append(allocations, DispenseBatchAllocation{
				StockBatchID:      batch.ID,
				BatchNumber:       batch.BatchNumber,
				ExpiredDate:       batch.ExpiredDate,
				Quantity:          take,
				UnitPurchasePrice: batch.PurchasePrice,
				StockMovementID:   mov.ID,
			})
			remaining = remaining.Sub(take)
		}

		if remaining.IsPositive() {
			return ErrInsufficientBatchStock
		}

		balBefore := bal.Quantity
		bal.Quantity = runningBal
		bal.ReservedQuantity = bal.ReservedQuantity.Sub(cmd.Quantity)
		bal.UpdatedAt = now
		bal.UpdatedBy = actor
		if err := s.repo.UpdateBalance(txCtx, bal); err != nil {
			return err
		}

		result = &DispenseStockResult{
			StockBalanceID: bal.ID,
			StorageID:      bal.StorageID,
			ItemID:         bal.ItemID,
			TotalQuantity:  cmd.Quantity,
			TotalCOGS:      totalCOGS.Round(2),
			BalanceBefore:  balBefore,
			BalanceAfter:   bal.Quantity,
			Allocations:    allocations,
		}

		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if err := s.saveIdempotency(txCtx, key, "DISPENSE", cmd.ReferenceID, result); err != nil {
				return err
			}
		}

		return s.writeAudit(txCtx, actor, "STOCK_DISPENSE", "STOCK_BALANCE", bal.ID, nil, result)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ReceivePurchase mencatat penerimaan barang pengadaan ke saldo fisik, batch FEFO, dan kartu stok.
func (s *service) ReceivePurchase(ctx context.Context, cmd ReceivePurchaseCommand) (*ReceivePurchaseResult, error) {
	if strings.TrimSpace(cmd.StorageID) == "" || strings.TrimSpace(cmd.ReferenceID) == "" || len(cmd.Items) == 0 {
		return nil, ErrInvalidReference
	}
	for _, item := range cmd.Items {
		if strings.TrimSpace(item.ItemID) == "" {
			return nil, ErrInvalidReference
		}
		if !item.Quantity.IsPositive() {
			return nil, ErrInvalidQuantity
		}
		if item.HNA.IsNegative() || item.PurchasePrice.IsNegative() {
			return nil, ErrInvalidPrice
		}
		if strings.TrimSpace(item.BatchNumber) == "" || item.ExpiredDate.IsZero() {
			return nil, ErrBatchAndExpiryRequired
		}
	}

	movType := MovementTypePurchaseReceipt
	if cmd.MovementType != "" {
		if !cmd.MovementType.IsValid() {
			return nil, ErrInvalidReference
		}
		movType = cmd.MovementType
	}
	refType := ReferenceTypePOReceipt
	if cmd.ReferenceType != "" {
		if !cmd.ReferenceType.IsValid() {
			return nil, ErrInvalidReference
		}
		refType = cmd.ReferenceType
	}

	actor := normalizeActor(cmd.Actor)
	var result *ReceivePurchaseResult

	err := s.runInTx(ctx, func(txCtx context.Context) error {
		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if existing, err := s.repo.FindIdempotency(txCtx, "RECEIVE_PURCHASE", key); err != nil {
				return err
			} else if existing != nil {
				if existing.ReferenceID == cmd.ReferenceID && existing.ResponsePayload != nil && *existing.ResponsePayload != "" {
					var cached ReceivePurchaseResult
					if err := json.Unmarshal([]byte(*existing.ResponsePayload), &cached); err == nil {
						result = &cached
						return nil
					}
				}
				return ErrDuplicateIdempotencyKey
			}
		}

		now := time.Now().UTC()
		if err := s.ensureReceivableStorage(txCtx, cmd.StorageID); err != nil {
			return err
		}
		type indexedReceive struct {
			origIdx int
			item    ReceivePurchaseItem
		}
		sorted := make([]indexedReceive, len(cmd.Items))
		for i, item := range cmd.Items {
			sorted[i] = indexedReceive{origIdx: i, item: item}
		}
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].item.ItemID != sorted[j].item.ItemID {
				return sorted[i].item.ItemID < sorted[j].item.ItemID
			}
			bi, bj := strings.TrimSpace(sorted[i].item.BatchNumber), strings.TrimSpace(sorted[j].item.BatchNumber)
			if bi != bj {
				return bi < bj
			}
			return sorted[i].item.ExpiredDate.Before(sorted[j].item.ExpiredDate)
		})

		lines := make([]ReceivePurchaseLineResult, len(cmd.Items))

		for _, entry := range sorted {
			item := entry.item
			bal, err := s.repo.FindOrCreateBalanceForUpdate(txCtx, cmd.StorageID, item.ItemID, actor)
			if err != nil {
				return err
			}

			batch, isNew, err := s.repo.FindOrCreateBatchForUpdate(
				txCtx,
				bal.ID,
				strings.TrimSpace(item.BatchNumber),
				item.ExpiredDate,
				item.HNA.Round(2),
				item.PurchasePrice.Round(4),
				actor,
			)
			if err != nil {
				return err
			}

			if isNew || !batch.Quantity.IsPositive() {
				batch.PurchasePrice = item.PurchasePrice.Round(4)
				batch.HNA = item.HNA.Round(2)
			} else {
				// Weighted average HPP jika batch yang sama diterima lagi dengan sisa qty > 0.
				prevVal := batch.Quantity.Mul(batch.PurchasePrice)
				newVal := item.Quantity.Mul(item.PurchasePrice)
				totalQty := batch.Quantity.Add(item.Quantity)
				batch.PurchasePrice = prevVal.Add(newVal).Div(totalQty).Round(4)
				if item.HNA.IsPositive() {
					batch.HNA = item.HNA.Round(2)
				}
			}

			batch.Quantity = batch.Quantity.Add(item.Quantity)
			batch.IsActive = true
			batch.UpdatedAt = now
			batch.UpdatedBy = actor
			if err := s.repo.UpdateBatch(txCtx, batch); err != nil {
				return err
			}

			balBefore := bal.Quantity
			bal.Quantity = bal.Quantity.Add(item.Quantity)
			bal.UpdatedAt = now
			bal.UpdatedBy = actor
			if err := s.repo.UpdateBalance(txCtx, bal); err != nil {
				return err
			}

			var notesPtr *string
			if trimmed := strings.TrimSpace(item.Notes); trimmed != "" {
				notesPtr = &trimmed
			} else if ref := strings.TrimSpace(cmd.ReferenceNumber); ref != "" {
				n := fmt.Sprintf("Penerimaan %s", ref)
				notesPtr = &n
			}

			mov := &StockMovement{
				ID:                uuid.NewV7().String(),
				StockBalanceID:    bal.ID,
				StockBatchID:      &batch.ID,
				MovementType:      movType,
				Quantity:          item.Quantity,
				BalanceBefore:     balBefore,
				BalanceAfter:      bal.Quantity,
				UnitPurchasePrice: item.PurchasePrice.Round(4),
				ReferenceType:     refType,
				ReferenceID:       cmd.ReferenceID,
				Notes:             notesPtr,
				CreatedAt:         now,
				CreatedBy:         actor,
			}
			if err := s.repo.AppendMovement(txCtx, mov); err != nil {
				return err
			}

			lines[entry.origIdx] = ReceivePurchaseLineResult{
				ItemID:          item.ItemID,
				StockBalanceID:  bal.ID,
				StockBatchID:    batch.ID,
				StockMovementID: mov.ID,
				QuantityAdded:   item.Quantity,
				BalanceBefore:   balBefore,
				BalanceAfter:    bal.Quantity,
			}
		}

		result = &ReceivePurchaseResult{
			StorageID:   cmd.StorageID,
			ReferenceID: cmd.ReferenceID,
			Lines:       lines,
		}

		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if err := s.saveIdempotency(txCtx, key, "RECEIVE_PURCHASE", cmd.ReferenceID, result); err != nil {
				return err
			}
		}

		return s.writeAudit(txCtx, actor, "STOCK_RECEIVE_PURCHASE", "GOODS_RECEIPT", cmd.ReferenceID, nil, result)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ReturnPurchase memotong stok fisik dan batch terkait akibat retur pembelian ke PBF tanpa mengganggu reserved_quantity.
func (s *service) ReturnPurchase(ctx context.Context, cmd ReturnPurchaseCommand) (*ReturnPurchaseResult, error) {
	if strings.TrimSpace(cmd.StorageID) == "" || strings.TrimSpace(cmd.ReferenceID) == "" || len(cmd.Items) == 0 {
		return nil, ErrInvalidReference
	}
	for _, item := range cmd.Items {
		if strings.TrimSpace(item.ItemID) == "" {
			return nil, ErrInvalidReference
		}
		if !item.Quantity.IsPositive() {
			return nil, ErrInvalidQuantity
		}
		if strings.TrimSpace(item.BatchNumber) == "" || item.ExpiredDate.IsZero() {
			return nil, ErrBatchAndExpiryRequired
		}
	}

	actor := normalizeActor(cmd.Actor)
	var result *ReturnPurchaseResult

	err := s.runInTx(ctx, func(txCtx context.Context) error {
		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if existing, err := s.repo.FindIdempotency(txCtx, "RETURN_PURCHASE", key); err != nil {
				return err
			} else if existing != nil {
				if existing.ReferenceID == cmd.ReferenceID && existing.ResponsePayload != nil && *existing.ResponsePayload != "" {
					var cached ReturnPurchaseResult
					if err := json.Unmarshal([]byte(*existing.ResponsePayload), &cached); err == nil {
						result = &cached
						return nil
					}
				}
				return ErrDuplicateIdempotencyKey
			}
		}

		now := time.Now().UTC()
		if err := s.ensureReceivableStorage(txCtx, cmd.StorageID); err != nil {
			return err
		}
		type indexedReturn struct {
			origIdx int
			item    ReturnPurchaseItem
		}
		sorted := make([]indexedReturn, len(cmd.Items))
		for i, item := range cmd.Items {
			sorted[i] = indexedReturn{origIdx: i, item: item}
		}
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].item.ItemID != sorted[j].item.ItemID {
				return sorted[i].item.ItemID < sorted[j].item.ItemID
			}
			bi, bj := strings.TrimSpace(sorted[i].item.BatchNumber), strings.TrimSpace(sorted[j].item.BatchNumber)
			if bi != bj {
				return bi < bj
			}
			return sorted[i].item.ExpiredDate.Before(sorted[j].item.ExpiredDate)
		})

		lines := make([]ReturnPurchaseLineResult, len(cmd.Items))

		for _, entry := range sorted {
			item := entry.item
			bal, err := s.repo.FindBalanceForUpdate(txCtx, cmd.StorageID, item.ItemID)
			if err != nil {
				return err
			}
			if bal.AvailableQuantity().LessThan(item.Quantity) {
				return ErrInsufficientStock
			}

			batch, err := s.repo.FindBatchForUpdate(txCtx, bal.ID, strings.TrimSpace(item.BatchNumber), item.ExpiredDate)
			if err != nil {
				return err
			}
			if !batch.IsActive {
				return ErrBatchInactive
			}
			if batch.Quantity.LessThan(item.Quantity) {
				return ErrInsufficientBatchStock
			}

			batch.Quantity = batch.Quantity.Sub(item.Quantity)
			batch.UpdatedAt = now
			batch.UpdatedBy = actor
			if err := s.repo.UpdateBatch(txCtx, batch); err != nil {
				return err
			}

			balBefore := bal.Quantity
			bal.Quantity = bal.Quantity.Sub(item.Quantity)
			bal.UpdatedAt = now
			bal.UpdatedBy = actor
			if err := s.repo.UpdateBalance(txCtx, bal); err != nil {
				return err
			}

			noteText := strings.TrimSpace(item.Notes)
			if noteText == "" {
				noteText = strings.TrimSpace(cmd.Reason)
			}
			var notesPtr *string
			if noteText != "" {
				notesPtr = &noteText
			}

			mov := &StockMovement{
				ID:                uuid.NewV7().String(),
				StockBalanceID:    bal.ID,
				StockBatchID:      &batch.ID,
				MovementType:      MovementTypePurchaseReturn,
				Quantity:          item.Quantity.Neg(),
				BalanceBefore:     balBefore,
				BalanceAfter:      bal.Quantity,
				UnitPurchasePrice: batch.PurchasePrice,
				ReferenceType:     ReferenceTypePOReturn,
				ReferenceID:       cmd.ReferenceID,
				Notes:             notesPtr,
				CreatedAt:         now,
				CreatedBy:         actor,
			}
			if err := s.repo.AppendMovement(txCtx, mov); err != nil {
				return err
			}

			lines[entry.origIdx] = ReturnPurchaseLineResult{
				ItemID:            item.ItemID,
				StockBalanceID:    bal.ID,
				StockBatchID:      batch.ID,
				StockMovementID:   mov.ID,
				QuantityDeducted:  item.Quantity,
				UnitPurchasePrice: batch.PurchasePrice,
				BalanceBefore:     balBefore,
				BalanceAfter:      bal.Quantity,
			}
		}

		result = &ReturnPurchaseResult{
			StorageID:   cmd.StorageID,
			ReferenceID: cmd.ReferenceID,
			Lines:       lines,
		}

		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if err := s.saveIdempotency(txCtx, key, "RETURN_PURCHASE", cmd.ReferenceID, result); err != nil {
				return err
			}
		}

		return s.writeAudit(txCtx, actor, "STOCK_RETURN_PURCHASE", "PURCHASE_RETURN", cmd.ReferenceID, nil, result)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// TransferStock memindahkan stok antar gudang/depo secara FEFO dalam satu transaksi atomik.
func (s *service) TransferStock(ctx context.Context, cmd TransferStockCommand) (*TransferStockResult, error) {
	if !cmd.Quantity.IsPositive() {
		return nil, ErrInvalidQuantity
	}
	if strings.TrimSpace(cmd.FromStorageID) == "" || strings.TrimSpace(cmd.ToStorageID) == "" ||
		strings.TrimSpace(cmd.ItemID) == "" || cmd.FromStorageID == cmd.ToStorageID {
		return nil, ErrInvalidReference
	}

	refID := strings.TrimSpace(cmd.ReferenceID)
	if refID == "" {
		refID = uuid.NewV7().String()
	}

	actor := normalizeActor(cmd.Actor)
	var result *TransferStockResult

	err := s.runInTx(ctx, func(txCtx context.Context) error {
		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if existing, err := s.repo.FindIdempotency(txCtx, "TRANSFER", key); err != nil {
				return err
			} else if existing != nil {
				if existing.ResponsePayload != nil && *existing.ResponsePayload != "" &&
					(strings.TrimSpace(cmd.ReferenceID) == "" || existing.ReferenceID == refID) {
					var cached TransferStockResult
					if err := json.Unmarshal([]byte(*existing.ResponsePayload), &cached); err == nil {
						if cached.FromStorageID == cmd.FromStorageID &&
							cached.ToStorageID == cmd.ToStorageID &&
							cached.ItemID == cmd.ItemID &&
							cached.Quantity.Equal(cmd.Quantity) {
							result = &cached
							return nil
						}
					}
				}
				return ErrDuplicateIdempotencyKey
			}
		}

		// Tolak mutasi stok lintas site sebelum mengunci saldo.
		if err := s.ensureReceivableStorage(txCtx, cmd.FromStorageID); err != nil {
			return err
		}
		if err := s.ensureReceivableStorage(txCtx, cmd.ToStorageID); err != nil {
			return err
		}

		// Kunci saldo asal dan tujuan dalam urutan deterministik berdasarkan storageID untuk menghindari deadlock.
		var fromBal, toBal *StockBalance
		var err error
		if cmd.FromStorageID < cmd.ToStorageID {
			fromBal, err = s.repo.FindBalanceForUpdate(txCtx, cmd.FromStorageID, cmd.ItemID)
			if err != nil {
				return err
			}
			toBal, err = s.repo.FindOrCreateBalanceForUpdate(txCtx, cmd.ToStorageID, cmd.ItemID, actor)
			if err != nil {
				return err
			}
		} else {
			toBal, err = s.repo.FindOrCreateBalanceForUpdate(txCtx, cmd.ToStorageID, cmd.ItemID, actor)
			if err != nil {
				return err
			}
			fromBal, err = s.repo.FindBalanceForUpdate(txCtx, cmd.FromStorageID, cmd.ItemID)
			if err != nil {
				return err
			}
		}

		if fromBal.AvailableQuantity().LessThan(cmd.Quantity) {
			return ErrInsufficientStock
		}

		batches, err := s.repo.ListActiveBatchesFEFOForUpdate(txCtx, fromBal.ID)
		if err != nil {
			return err
		}

		remaining := cmd.Quantity
		fromRunning := fromBal.Quantity
		toRunning := toBal.Quantity
		now := time.Now().UTC()
		var notesPtr *string
		if trimmed := strings.TrimSpace(cmd.Notes); trimmed != "" {
			notesPtr = &trimmed
		}

		for i := range batches {
			if !remaining.IsPositive() {
				break
			}
			srcBatch := &batches[i]
			if !srcBatch.Quantity.IsPositive() {
				continue
			}

			moveQty := remaining
			if srcBatch.Quantity.LessThan(moveQty) {
				moveQty = srcBatch.Quantity
			}

			srcBatch.Quantity = srcBatch.Quantity.Sub(moveQty)
			srcBatch.UpdatedAt = now
			srcBatch.UpdatedBy = actor
			if err := s.repo.UpdateBatch(txCtx, srcBatch); err != nil {
				return err
			}

			dstBatch, isNew, err := s.repo.FindOrCreateBatchForUpdate(
				txCtx,
				toBal.ID,
				srcBatch.BatchNumber,
				srcBatch.ExpiredDate,
				srcBatch.HNA,
				srcBatch.PurchasePrice,
				actor,
			)
			if err != nil {
				return err
			}
			if isNew || !dstBatch.Quantity.IsPositive() {
				dstBatch.PurchasePrice = srcBatch.PurchasePrice
				dstBatch.HNA = srcBatch.HNA
			} else {
				prevVal := dstBatch.Quantity.Mul(dstBatch.PurchasePrice)
				addVal := moveQty.Mul(srcBatch.PurchasePrice)
				dstBatch.PurchasePrice = prevVal.Add(addVal).Div(dstBatch.Quantity.Add(moveQty)).Round(4)
			}
			dstBatch.Quantity = dstBatch.Quantity.Add(moveQty)
			dstBatch.IsActive = true
			dstBatch.UpdatedAt = now
			dstBatch.UpdatedBy = actor
			if err := s.repo.UpdateBatch(txCtx, dstBatch); err != nil {
				return err
			}

			fromBefore := fromRunning
			fromRunning = fromRunning.Sub(moveQty)
			if err := s.repo.AppendMovement(txCtx, &StockMovement{
				ID:                uuid.NewV7().String(),
				StockBalanceID:    fromBal.ID,
				StockBatchID:      &srcBatch.ID,
				MovementType:      MovementTypeTransferOut,
				Quantity:          moveQty.Neg(),
				BalanceBefore:     fromBefore,
				BalanceAfter:      fromRunning,
				UnitPurchasePrice: srcBatch.PurchasePrice,
				ReferenceType:     ReferenceTypeTransfer,
				ReferenceID:       refID,
				Notes:             notesPtr,
				CreatedAt:         now,
				CreatedBy:         actor,
			}); err != nil {
				return err
			}

			toBefore := toRunning
			toRunning = toRunning.Add(moveQty)
			if err := s.repo.AppendMovement(txCtx, &StockMovement{
				ID:                uuid.NewV7().String(),
				StockBalanceID:    toBal.ID,
				StockBatchID:      &dstBatch.ID,
				MovementType:      MovementTypeTransferIn,
				Quantity:          moveQty,
				BalanceBefore:     toBefore,
				BalanceAfter:      toRunning,
				UnitPurchasePrice: srcBatch.PurchasePrice,
				ReferenceType:     ReferenceTypeTransfer,
				ReferenceID:       refID,
				Notes:             notesPtr,
				CreatedAt:         now,
				CreatedBy:         actor,
			}); err != nil {
				return err
			}

			remaining = remaining.Sub(moveQty)
		}

		if remaining.IsPositive() {
			return ErrInsufficientBatchStock
		}

		fromOrig := fromBal.Quantity
		toOrig := toBal.Quantity

		fromBal.Quantity = fromRunning
		fromBal.UpdatedAt = now
		fromBal.UpdatedBy = actor
		if err := s.repo.UpdateBalance(txCtx, fromBal); err != nil {
			return err
		}

		toBal.Quantity = toRunning
		toBal.UpdatedAt = now
		toBal.UpdatedBy = actor
		if err := s.repo.UpdateBalance(txCtx, toBal); err != nil {
			return err
		}

		result = &TransferStockResult{
			FromStorageID:     cmd.FromStorageID,
			ToStorageID:       cmd.ToStorageID,
			ItemID:            cmd.ItemID,
			Quantity:          cmd.Quantity,
			FromBalanceBefore: fromOrig,
			FromBalanceAfter:  fromBal.Quantity,
			ToBalanceBefore:   toOrig,
			ToBalanceAfter:    toBal.Quantity,
		}

		if key := strings.TrimSpace(cmd.IdempotencyKey); key != "" {
			if err := s.saveIdempotency(txCtx, key, "TRANSFER", refID, result); err != nil {
				return err
			}
		}

		return s.writeAudit(txCtx, actor, "STOCK_TRANSFER", "STOCK_BALANCE", fromBal.ID, nil, result)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// GetAvailability mengembalikan ringkasan ketersediaan stok untuk storage dan item tertentu.
func (s *service) GetAvailability(ctx context.Context, storageID, itemID string) (*StockAvailability, error) {
	bal, err := s.repo.FindBalanceByStorageItem(ctx, storageID, itemID)
	if err != nil {
		return nil, err
	}
	return &StockAvailability{
		StockBalanceID:    bal.ID,
		StorageID:         bal.StorageID,
		ItemID:            bal.ItemID,
		PhysicalQuantity:  bal.Quantity,
		ReservedQuantity:  bal.ReservedQuantity,
		AvailableQuantity: bal.AvailableQuantity(),
		MinStock:          bal.MinStock,
		MaxStock:          bal.MaxStock,
	}, nil
}

// ListLowStock mengembalikan daftar saldo stok di bawah batas minimum untuk usulan pengadaan ulang.
func (s *service) ListLowStock(ctx context.Context, query LowStockQuery) ([]StockAvailability, int64, error) {
	rows, total, err := s.repo.ListLowStock(ctx, query)
	if err != nil {
		return nil, 0, err
	}

	out := make([]StockAvailability, len(rows))
	for i := range rows {
		b := &rows[i]
		out[i] = StockAvailability{
			StockBalanceID:    b.ID,
			StorageID:         b.StorageID,
			ItemID:            b.ItemID,
			PhysicalQuantity:  b.Quantity,
			ReservedQuantity:  b.ReservedQuantity,
			AvailableQuantity: b.AvailableQuantity(),
			MinStock:          b.MinStock,
			MaxStock:          b.MaxStock,
		}
	}
	return out, total, nil
}

// GetStockIntelligence menghitung ringkasan on-hand lokasi, on-hand seluruh RS, min/maks, dan rata-rata pemakaian harian.
func (s *service) GetStockIntelligence(ctx context.Context, storageID string, itemIDs []string, usageWindowDays int) (map[string]ItemStockIntelligence, error) {
	if usageWindowDays <= 0 {
		usageWindowDays = 30
	}
	if usageWindowDays > 365 {
		usageWindowDays = 365
	}

	seen := make(map[string]struct{}, len(itemIDs))
	cleanIDs := make([]string, 0, len(itemIDs))
	for _, raw := range itemIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		cleanIDs = append(cleanIDs, id)
	}

	sid := strings.TrimSpace(storageID)
	out := make(map[string]ItemStockIntelligence, len(cleanIDs))
	for _, id := range cleanIDs {
		out[id] = ItemStockIntelligence{
			ItemID:            id,
			StorageID:         sid,
			OnHandLocation:    decimal.Zero,
			OnHandAll:         decimal.Zero,
			ReservedLocation:  decimal.Zero,
			AvailableLocation: decimal.Zero,
			MinStock:          decimal.Zero,
			MaxStock:          decimal.Zero,
			AvgDailyUsage:     decimal.Zero,
		}
	}
	if len(cleanIDs) == 0 {
		return out, nil
	}

	aggRows, err := s.repo.AggregateBalancesByItems(ctx, sid, cleanIDs)
	if err != nil {
		return nil, err
	}
	since := time.Now().UTC().AddDate(0, 0, -usageWindowDays)
	usageMap, err := s.repo.AggregateDispenseUsageByItems(ctx, sid, cleanIDs, since)
	if err != nil {
		return nil, err
	}

	windowDec := decimal.NewFromInt(int64(usageWindowDays))
	for _, row := range aggRows {
		info := out[row.ItemID]
		info.OnHandAll = row.OnHandAll
		info.OnHandLocation = row.OnHandLocation
		info.ReservedLocation = row.ReservedLocation
		info.AvailableLocation = row.OnHandLocation
		info.MinStock = row.MinStock
		info.MaxStock = row.MaxStock
		out[row.ItemID] = info
	}
	for itemID, totalUsage := range usageMap {
		if info, ok := out[itemID]; ok {
			info.AvgDailyUsage = totalUsage.Div(windowDec).Round(2)
			out[itemID] = info
		}
	}
	return out, nil
}

// ListBalancesForReplenishment membaca daftar saldo stok untuk kebutuhan perhitungan smart reorder.
func (s *service) ListBalancesForReplenishment(ctx context.Context, query ReplenishmentQuery) ([]StockAvailability, error) {
	rows, err := s.repo.ListBalancesForReplenishment(ctx, query)
	if err != nil {
		return nil, err
	}
	out := make([]StockAvailability, len(rows))
	for i := range rows {
		b := &rows[i]
		out[i] = StockAvailability{
			StockBalanceID:    b.ID,
			StorageID:         b.StorageID,
			ItemID:            b.ItemID,
			PhysicalQuantity:  b.Quantity,
			ReservedQuantity:  b.ReservedQuantity,
			AvailableQuantity: b.AvailableQuantity(),
			MinStock:          b.MinStock,
			MaxStock:          b.MaxStock,
		}
	}
	return out, nil
}

// GetBalanceByID mengembalikan detail saldo stok beserta rincian batch aktifnya.
func (s *service) GetBalanceByID(ctx context.Context, id string) (*BalanceDetailResponse, error) {
	bal, err := s.repo.FindBalanceByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToBalanceDetailResponse(bal)
	return &res, nil
}

// ListBalances mengembalikan daftar saldo stok terpaginasi.
func (s *service) ListBalances(ctx context.Context, params ListBalanceParams) ([]BalanceResponse, int64, error) {
	rows, total, err := s.repo.ListBalances(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	res := make([]BalanceResponse, len(rows))
	for i := range rows {
		res[i] = ToBalanceResponse(&rows[i])
	}
	return res, total, nil
}

// ListMovements mengembalikan riwayat kartu stok untuk suatu saldo depo.
func (s *service) ListMovements(ctx context.Context, balanceID string, params ListMovementParams) ([]MovementResponse, int64, error) {
	exists, err := s.repo.ExistsBalanceByID(ctx, balanceID)
	if err != nil {
		return nil, 0, err
	}
	if !exists {
		return nil, 0, ErrBalanceNotFound
	}
	rows, total, err := s.repo.ListMovements(ctx, balanceID, params)
	if err != nil {
		return nil, 0, err
	}
	res := make([]MovementResponse, len(rows))
	for i := range rows {
		res[i] = ToMovementResponse(&rows[i])
	}
	return res, total, nil
}

// UpdateThreshold memperbarui nilai min_stock dan max_stock suatu saldo depo.
func (s *service) UpdateThreshold(ctx context.Context, balanceID string, req UpdateThresholdRequest, actor string) (*BalanceResponse, error) {
	if req.MinStock.IsNegative() || req.MaxStock.IsNegative() {
		return nil, ErrInvalidQuantity
	}
	if req.MaxStock.IsPositive() && req.MaxStock.LessThan(req.MinStock) {
		return nil, ErrInvalidThreshold
	}

	op := normalizeActor(actor)
	var res *BalanceResponse
	err := s.runInTx(ctx, func(txCtx context.Context) error {
		bal, err := s.repo.FindBalanceByIDForUpdate(txCtx, balanceID)
		if err != nil {
			return err
		}
		before := ToBalanceResponse(bal)
		bal.MinStock = req.MinStock
		bal.MaxStock = req.MaxStock
		bal.UpdatedAt = time.Now().UTC()
		bal.UpdatedBy = op
		if err := s.repo.UpdateBalance(txCtx, bal); err != nil {
			return err
		}
		after := ToBalanceResponse(bal)
		res = &after
		return s.writeAudit(txCtx, op, "STOCK_THRESHOLD_UPDATE", "STOCK_BALANCE", bal.ID, before, after)
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *service) saveIdempotency(ctx context.Context, key, op, refID string, payload any) error {
	var rawPtr *string
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		raw := string(b)
		rawPtr = &raw
	}
	return s.repo.SaveIdempotency(ctx, &InventoryIdempotencyKey{
		IdempotencyKey:  key,
		Operation:       op,
		ReferenceID:     refID,
		ResponsePayload: rawPtr,
		CreatedAt:       time.Now().UTC(),
	})
}
