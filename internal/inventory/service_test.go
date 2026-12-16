package inventory

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
)

type fakeRepo struct {
	balances    map[string]*StockBalance
	byStorageIt map[string]string
	batches     map[string]*StockBatch
	movements   []StockMovement
	idempotency map[string]*InventoryIdempotencyKey
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		balances:    make(map[string]*StockBalance),
		byStorageIt: make(map[string]string),
		batches:     make(map[string]*StockBatch),
		idempotency: make(map[string]*InventoryIdempotencyKey),
	}
}

func balKey(storageID, itemID string) string {
	return storageID + "::" + itemID
}

func (f *fakeRepo) FindOrCreateBalanceForUpdate(_ context.Context, storageID, itemID, actor string) (*StockBalance, error) {
	if id, ok := f.byStorageIt[balKey(storageID, itemID)]; ok {
		return f.balances[id], nil
	}
	b := &StockBalance{
		ID:        uuid.NewV7().String(),
		StorageID: storageID,
		ItemID:    itemID,
		Quantity:  decimal.Zero,
		CreatedBy: actor,
		UpdatedBy: actor,
	}
	f.balances[b.ID] = b
	f.byStorageIt[balKey(storageID, itemID)] = b.ID
	return b, nil
}

func (f *fakeRepo) FindBalanceForUpdate(_ context.Context, storageID, itemID string) (*StockBalance, error) {
	id, ok := f.byStorageIt[balKey(storageID, itemID)]
	if !ok {
		return nil, ErrBalanceNotFound
	}
	return f.balances[id], nil
}

func (f *fakeRepo) FindBalanceByID(_ context.Context, id string) (*StockBalance, error) {
	b, ok := f.balances[id]
	if !ok {
		return nil, ErrBalanceNotFound
	}
	return b, nil
}

func (f *fakeRepo) ExistsBalanceByID(_ context.Context, id string) (bool, error) {
	_, ok := f.balances[id]
	return ok, nil
}

func (f *fakeRepo) FindBalanceByIDForUpdate(ctx context.Context, id string) (*StockBalance, error) {
	return f.FindBalanceByID(ctx, id)
}

func (f *fakeRepo) FindBalanceByStorageItem(ctx context.Context, storageID, itemID string) (*StockBalance, error) {
	return f.FindBalanceForUpdate(ctx, storageID, itemID)
}

func (f *fakeRepo) ListBalances(_ context.Context, _ ListBalanceParams) ([]StockBalance, int64, error) {
	out := make([]StockBalance, 0, len(f.balances))
	for _, b := range f.balances {
		out = append(out, *b)
	}
	return out, int64(len(out)), nil
}

func (f *fakeRepo) ListLowStock(_ context.Context, query LowStockQuery) ([]StockBalance, int64, error) {
	out := make([]StockBalance, 0)
	for _, b := range f.balances {
		if query.StorageID != nil && *query.StorageID != "" && b.StorageID != *query.StorageID {
			continue
		}
		if b.MinStock.IsPositive() && b.AvailableQuantity().LessThan(b.MinStock) {
			out = append(out, *b)
		}
	}
	return out, int64(len(out)), nil
}

func (f *fakeRepo) ListBalancesForReplenishment(_ context.Context, query ReplenishmentQuery) ([]StockBalance, error) {
	itemSet := make(map[string]struct{}, len(query.ItemIDs))
	for _, id := range query.ItemIDs {
		itemSet[id] = struct{}{}
	}
	out := make([]StockBalance, 0)
	for _, b := range f.balances {
		if query.StorageID != "" && b.StorageID != query.StorageID {
			continue
		}
		if len(itemSet) > 0 {
			if _, ok := itemSet[b.ItemID]; !ok {
				continue
			}
		}
		if query.OnlyBelow {
			avail := b.AvailableQuantity()
			if query.Target == "MIN" {
				if !b.MinStock.IsPositive() || !avail.LessThan(b.MinStock) {
					continue
				}
			} else {
				belowMax := b.MaxStock.IsPositive() && avail.LessThan(b.MaxStock)
				belowMin := !b.MaxStock.IsPositive() && b.MinStock.IsPositive() && avail.LessThan(b.MinStock)
				if !belowMax && !belowMin {
					continue
				}
			}
		}
		out = append(out, *b)
	}
	return out, nil
}

func (f *fakeRepo) AggregateBalancesByItems(_ context.Context, storageID string, itemIDs []string) ([]StockBalanceAggregateRow, error) {
	itemSet := make(map[string]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		itemSet[id] = struct{}{}
	}
	agg := make(map[string]*StockBalanceAggregateRow)
	for _, b := range f.balances {
		if _, ok := itemSet[b.ItemID]; !ok {
			continue
		}
		row, exists := agg[b.ItemID]
		if !exists {
			row = &StockBalanceAggregateRow{ItemID: b.ItemID}
			agg[b.ItemID] = row
		}
		avail := b.AvailableQuantity()
		row.OnHandAll = row.OnHandAll.Add(avail)
		if b.StorageID == storageID {
			row.OnHandLocation = row.OnHandLocation.Add(avail)
			row.ReservedLocation = row.ReservedLocation.Add(b.ReservedQuantity)
			if b.MinStock.GreaterThan(row.MinStock) {
				row.MinStock = b.MinStock
			}
			if b.MaxStock.GreaterThan(row.MaxStock) {
				row.MaxStock = b.MaxStock
			}
		}
	}
	out := make([]StockBalanceAggregateRow, 0, len(agg))
	for _, row := range agg {
		out = append(out, *row)
	}
	return out, nil
}

func (f *fakeRepo) AggregateDispenseUsageByItems(_ context.Context, storageID string, itemIDs []string, since time.Time) (map[string]decimal.Decimal, error) {
	itemSet := make(map[string]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		itemSet[id] = struct{}{}
	}
	out := make(map[string]decimal.Decimal)
	for _, m := range f.movements {
		if m.CreatedAt.Before(since) {
			continue
		}
		if m.MovementType != MovementTypeDispense && m.MovementType != MovementTypeTransferOut {
			continue
		}
		bal, ok := f.balances[m.StockBalanceID]
		if !ok {
			continue
		}
		if storageID != "" && bal.StorageID != storageID {
			continue
		}
		if _, wanted := itemSet[bal.ItemID]; !wanted {
			continue
		}
		out[bal.ItemID] = out[bal.ItemID].Add(m.Quantity.Abs())
	}
	return out, nil
}

func (f *fakeRepo) UpdateBalance(_ context.Context, balance *StockBalance) error {
	f.balances[balance.ID] = balance
	return nil
}

func (f *fakeRepo) FindOrCreateBatchForUpdate(
	_ context.Context,
	balanceID, batchNumber string,
	expiredDate time.Time,
	hna, purchasePrice decimal.Decimal,
	actor string,
) (*StockBatch, bool, error) {
	exp := time.Date(expiredDate.Year(), expiredDate.Month(), expiredDate.Day(), 0, 0, 0, 0, time.UTC)
	for _, b := range f.batches {
		if b.StockBalanceID == balanceID && b.BatchNumber == batchNumber && b.ExpiredDate.Equal(exp) {
			return b, false, nil
		}
	}
	nb := &StockBatch{
		ID:             uuid.NewV7().String(),
		StockBalanceID: balanceID,
		BatchNumber:    batchNumber,
		ExpiredDate:    exp,
		Quantity:       decimal.Zero,
		HNA:            hna,
		PurchasePrice:  purchasePrice,
		IsActive:       true,
		CreatedAt:      time.Now().UTC(),
		CreatedBy:      actor,
		UpdatedBy:      actor,
	}
	f.batches[nb.ID] = nb
	return nb, true, nil
}

func (f *fakeRepo) FindBatchForUpdate(_ context.Context, balanceID, batchNumber string, expiredDate time.Time) (*StockBatch, error) {
	exp := time.Date(expiredDate.Year(), expiredDate.Month(), expiredDate.Day(), 0, 0, 0, 0, time.UTC)
	for _, b := range f.batches {
		if b.StockBalanceID == balanceID && b.BatchNumber == batchNumber && b.ExpiredDate.Equal(exp) {
			return b, nil
		}
	}
	return nil, ErrBatchNotFound
}

func (f *fakeRepo) ListActiveBatchesFEFOForUpdate(_ context.Context, balanceID string) ([]StockBatch, error) {
	var list []StockBatch
	for _, b := range f.batches {
		if b.StockBalanceID == balanceID && b.IsActive && b.Quantity.IsPositive() {
			list = append(list, *b)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].ExpiredDate.Equal(list[j].ExpiredDate) {
			return list[i].CreatedAt.Before(list[j].CreatedAt)
		}
		return list[i].ExpiredDate.Before(list[j].ExpiredDate)
	})
	return list, nil
}

func (f *fakeRepo) UpdateBatch(_ context.Context, batch *StockBatch) error {
	f.batches[batch.ID] = batch
	return nil
}

func (f *fakeRepo) AppendMovement(_ context.Context, movement *StockMovement) error {
	f.movements = append(f.movements, *movement)
	return nil
}

func (f *fakeRepo) ListMovements(_ context.Context, balanceID string, _ ListMovementParams) ([]StockMovement, int64, error) {
	var out []StockMovement
	for _, m := range f.movements {
		if m.StockBalanceID == balanceID {
			out = append(out, m)
		}
	}
	return out, int64(len(out)), nil
}

func idemCompositeKey(op, key string) string {
	return op + "::" + key
}

func (f *fakeRepo) FindIdempotency(_ context.Context, operation, key string) (*InventoryIdempotencyKey, error) {
	return f.idempotency[idemCompositeKey(operation, key)], nil
}

func (f *fakeRepo) SaveIdempotency(_ context.Context, rec *InventoryIdempotencyKey) error {
	ck := idemCompositeKey(rec.Operation, rec.IdempotencyKey)
	if _, exists := f.idempotency[ck]; exists {
		return ErrDuplicateIdempotencyKey
	}
	f.idempotency[ck] = rec
	return nil
}

func TestService_ReceiveAndIdempotency(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()
	exp := time.Date(2028, time.May, 1, 0, 0, 0, 0, time.UTC)

	res1, err := svc.ReceivePurchase(ctx, ReceivePurchaseCommand{
		StorageID:       "gudang-1",
		ReferenceID:     "grn-1",
		ReferenceNumber: "GRN/202612/00001",
		IdempotencyKey:  "grn-key-1",
		Actor:           "gudang",
		Items: []ReceivePurchaseItem{
			{
				ItemID:        "obat-1",
				BatchNumber:   "B001",
				ExpiredDate:   exp,
				Quantity:      decimal.NewFromInt(100),
				HNA:           decimal.NewFromInt(1200),
				PurchasePrice: decimal.NewFromInt(1000),
			},
		},
	})
	if err != nil {
		t.Fatalf("ReceivePurchase failed: %v", err)
	}
	if len(res1.Lines) != 1 || !res1.Lines[0].BalanceAfter.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("unexpected receive result: %+v", res1)
	}

	// Panggil ulang dengan idempotency key yang sama -> hasil harus sama dan stok tidak bertambah dua kali.
	res2, err := svc.ReceivePurchase(ctx, ReceivePurchaseCommand{
		StorageID:      "gudang-1",
		ReferenceID:    "grn-1",
		IdempotencyKey: "grn-key-1",
		Actor:          "gudang",
		Items: []ReceivePurchaseItem{
			{
				ItemID:        "obat-1",
				BatchNumber:   "B001",
				ExpiredDate:   exp,
				Quantity:      decimal.NewFromInt(100),
				HNA:           decimal.NewFromInt(1200),
				PurchasePrice: decimal.NewFromInt(1000),
			},
		},
	})
	if err != nil {
		t.Fatalf("idempotent retry failed: %v", err)
	}
	if !res2.Lines[0].BalanceAfter.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected idempotent balance 100, got %s", res2.Lines[0].BalanceAfter)
	}

	// Tambah penerimaan kedua untuk batch sama dengan HPP berbeda -> cek weighted average (100*1000 + 100*1200)/200 = 1100
	_, err = svc.ReceivePurchase(ctx, ReceivePurchaseCommand{
		StorageID:      "gudang-1",
		ReferenceID:    "grn-2",
		IdempotencyKey: "grn-key-2",
		Actor:          "gudang",
		Items: []ReceivePurchaseItem{
			{
				ItemID:        "obat-1",
				BatchNumber:   "B001",
				ExpiredDate:   exp,
				Quantity:      decimal.NewFromInt(100),
				HNA:           decimal.NewFromInt(1300),
				PurchasePrice: decimal.NewFromInt(1200),
			},
		},
	})
	if err != nil {
		t.Fatalf("second ReceivePurchase failed: %v", err)
	}

	bal, err := svc.GetAvailability(ctx, "gudang-1", "obat-1")
	if err != nil {
		t.Fatalf("GetAvailability failed: %v", err)
	}
	if !bal.PhysicalQuantity.Equal(decimal.NewFromInt(200)) {
		t.Fatalf("expected physical qty 200, got %s", bal.PhysicalQuantity)
	}

	batch, err := repo.FindBatchForUpdate(ctx, bal.StockBalanceID, "B001", exp)
	if err != nil {
		t.Fatalf("FindBatchForUpdate failed: %v", err)
	}
	if !batch.PurchasePrice.Equal(decimal.NewFromInt(1100)) {
		t.Fatalf("expected weighted average HPP 1100, got %s", batch.PurchasePrice)
	}
}

func TestService_ReserveDispenseFEFOAndReturnGuard(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()

	expEarly := time.Date(2027, time.January, 15, 0, 0, 0, 0, time.UTC)
	expLate := time.Date(2028, time.June, 15, 0, 0, 0, 0, time.UTC)

	_, err := svc.ReceivePurchase(ctx, ReceivePurchaseCommand{
		StorageID:      "depo-1",
		ReferenceID:    "grn-1",
		IdempotencyKey: "r-1",
		Items: []ReceivePurchaseItem{
			{
				ItemID:        "obat-1",
				BatchNumber:   "LATE",
				ExpiredDate:   expLate,
				Quantity:      decimal.NewFromInt(50),
				HNA:           decimal.NewFromInt(2000),
				PurchasePrice: decimal.NewFromInt(1500),
			},
			{
				ItemID:        "obat-1",
				BatchNumber:   "EARLY",
				ExpiredDate:   expEarly,
				Quantity:      decimal.NewFromInt(30),
				HNA:           decimal.NewFromInt(2000),
				PurchasePrice: decimal.NewFromInt(1000),
			},
		},
	})
	if err != nil {
		t.Fatalf("setup receive failed: %v", err)
	}

	// Reserve 40 unit untuk resep pasien
	if err := svc.ReserveStock(ctx, ReserveStockCommand{
		StorageID:      "depo-1",
		ItemID:         "obat-1",
		Quantity:       decimal.NewFromInt(40),
		ReferenceType:  ReferenceTypeDispensing,
		ReferenceID:    "rx-1",
		IdempotencyKey: "res-1",
	}); err != nil {
		t.Fatalf("ReserveStock failed: %v", err)
	}

	// Sisa stok bebas = 80 - 40 = 40. Retur 45 dari batch LATE harus ditolak karena melanggar reserved_quantity!
	_, err = svc.ReturnPurchase(ctx, ReturnPurchaseCommand{
		StorageID:      "depo-1",
		ReferenceID:    "ret-too-much",
		IdempotencyKey: "ret-key-fail",
		Reason:         "Uji proteksi stok terbooking",
		Items: []ReturnPurchaseItem{
			{
				ItemID:      "obat-1",
				BatchNumber: "LATE",
				ExpiredDate: expLate,
				Quantity:    decimal.NewFromInt(45),
			},
		},
	})
	if !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("expected ErrInsufficientStock when violating reserved_quantity, got %v", err)
	}

	// Dispense 40 unit harus memotong batch EARLY (30 * 1000) lalu batch LATE (10 * 1500) -> Total COGS = 45000
	dispRes, err := svc.DispenseStock(ctx, DispenseStockCommand{
		StorageID:      "depo-1",
		ItemID:         "obat-1",
		Quantity:       decimal.NewFromInt(40),
		ReferenceType:  ReferenceTypeDispensing,
		ReferenceID:    "rx-1",
		IdempotencyKey: "disp-1",
	})
	if err != nil {
		t.Fatalf("DispenseStock failed: %v", err)
	}
	if !dispRes.TotalCOGS.Equal(decimal.NewFromInt(45000)) {
		t.Fatalf("expected FEFO COGS 45000, got %s", dispRes.TotalCOGS)
	}
	if len(dispRes.Allocations) != 2 || dispRes.Allocations[0].BatchNumber != "EARLY" || dispRes.Allocations[1].BatchNumber != "LATE" {
		t.Fatalf("expected FEFO allocation EARLY then LATE, got %+v", dispRes.Allocations)
	}

	// Sekarang stok bebas sisa 40 di batch LATE; retur 10 unit dari batch LATE harus berhasil dengan snapshot HPP 1500.
	retRes, err := svc.ReturnPurchase(ctx, ReturnPurchaseCommand{
		StorageID:      "depo-1",
		ReferenceID:    "ret-ok",
		IdempotencyKey: "ret-key-ok",
		Reason:         "Kemasan penyok",
		Items: []ReturnPurchaseItem{
			{
				ItemID:      "obat-1",
				BatchNumber: "LATE",
				ExpiredDate: expLate,
				Quantity:    decimal.NewFromInt(10),
			},
		},
	})
	if err != nil {
		t.Fatalf("ReturnPurchase failed: %v", err)
	}
	if !retRes.Lines[0].UnitPurchasePrice.Equal(decimal.NewFromInt(1500)) || !retRes.Lines[0].BalanceAfter.Equal(decimal.NewFromInt(30)) {
		t.Fatalf("unexpected return result: %+v", retRes.Lines[0])
	}
}

func TestService_TransferStock(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()
	exp := time.Date(2028, time.March, 1, 0, 0, 0, 0, time.UTC)

	_, err := svc.ReceivePurchase(ctx, ReceivePurchaseCommand{
		StorageID:      "gudang-utama",
		ReferenceID:    "grn-1",
		IdempotencyKey: "tr-setup",
		Items: []ReceivePurchaseItem{
			{
				ItemID:        "obat-1",
				BatchNumber:   "B99",
				ExpiredDate:   exp,
				Quantity:      decimal.NewFromInt(100),
				HNA:           decimal.NewFromInt(500),
				PurchasePrice: decimal.NewFromInt(400),
			},
		},
	})
	if err != nil {
		t.Fatalf("setup failed: %v", err)
	}

	trRes, err := svc.TransferStock(ctx, TransferStockCommand{
		FromStorageID:  "gudang-utama",
		ToStorageID:    "depo-igd",
		ItemID:         "obat-1",
		Quantity:       decimal.NewFromInt(35),
		ReferenceID:    "trf-1",
		IdempotencyKey: "trf-key-1",
		Notes:          "Distribusi ke IGD",
	})
	if err != nil {
		t.Fatalf("TransferStock failed: %v", err)
	}
	if !trRes.FromBalanceAfter.Equal(decimal.NewFromInt(65)) || !trRes.ToBalanceAfter.Equal(decimal.NewFromInt(35)) {
		t.Fatalf("unexpected transfer balances: %+v", trRes)
	}
}

func TestService_IdempotencyIsolationNullPayloadAndThresholdError(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()
	exp := time.Date(2028, time.January, 1, 0, 0, 0, 0, time.UTC)

	res, err := svc.ReceivePurchase(ctx, ReceivePurchaseCommand{
		StorageID:      "gudang-1",
		ReferenceID:    "grn-1",
		IdempotencyKey: "shared-key",
		Items: []ReceivePurchaseItem{
			{ItemID: "obat-1", BatchNumber: "B1", ExpiredDate: exp, Quantity: decimal.NewFromInt(20), PurchasePrice: decimal.NewFromInt(100)},
		},
	})
	if err != nil {
		t.Fatalf("ReceivePurchase failed: %v", err)
	}

	// Memakai key sama di operasi RESERVE tidak boleh terblokir operasi RECEIVE_PURCHASE dan payload kosong harus nil (SQL NULL).
	if err := svc.ReserveStock(ctx, ReserveStockCommand{
		StorageID:      "gudang-1",
		ItemID:         "obat-1",
		Quantity:       decimal.NewFromInt(5),
		ReferenceType:  ReferenceTypeDispensing,
		ReferenceID:    "rx-1",
		IdempotencyKey: "shared-key",
	}); err != nil {
		t.Fatalf("ReserveStock with cross-operation key failed: %v", err)
	}
	rec, _ := repo.FindIdempotency(ctx, "RESERVE", "shared-key")
	if rec == nil || rec.ResponsePayload != nil {
		t.Fatalf("expected nil ResponsePayload for RESERVE, got %+v", rec)
	}

	// Memakai key RESERVE yang sama untuk ReferenceID berbeda harus ditolak dengan ErrDuplicateIdempotencyKey.
	if err := svc.ReserveStock(ctx, ReserveStockCommand{
		StorageID:      "gudang-1",
		ItemID:         "obat-1",
		Quantity:       decimal.NewFromInt(5),
		ReferenceType:  ReferenceTypeDispensing,
		ReferenceID:    "rx-other",
		IdempotencyKey: "shared-key",
	}); !errors.Is(err, ErrDuplicateIdempotencyKey) {
		t.Fatalf("expected ErrDuplicateIdempotencyKey for mismatched reference, got %v", err)
	}

	if _, err := svc.UpdateThreshold(ctx, res.Lines[0].StockBalanceID, UpdateThresholdRequest{
		MinStock: decimal.NewFromInt(50),
		MaxStock: decimal.NewFromInt(10),
	}, "staff"); !errors.Is(err, ErrInvalidThreshold) {
		t.Fatalf("expected ErrInvalidThreshold, got %v", err)
	}
}

func TestService_StockIntelligenceAndDonationMovement(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo)
	ctx := context.Background()
	exp := time.Date(2028, time.June, 1, 0, 0, 0, 0, time.UTC)

	resMain, err := svc.ReceivePurchase(ctx, ReceivePurchaseCommand{
		StorageID:      "gudang-medis",
		ReferenceID:    "don-1",
		IdempotencyKey: "don-key-1",
		MovementType:   MovementTypeDonationReceipt,
		ReferenceType:  ReferenceTypeDonationReceipt,
		Items: []ReceivePurchaseItem{
			{ItemID: "obat-1", BatchNumber: "DON-01", ExpiredDate: exp, Quantity: decimal.NewFromInt(60), PurchasePrice: decimal.Zero},
		},
	})
	if err != nil {
		t.Fatalf("ReceivePurchase donation failed: %v", err)
	}
	if _, err := svc.UpdateThreshold(ctx, resMain.Lines[0].StockBalanceID, UpdateThresholdRequest{
		MinStock: decimal.NewFromInt(20),
		MaxStock: decimal.NewFromInt(100),
	}, "staff"); err != nil {
		t.Fatalf("UpdateThreshold failed: %v", err)
	}
	_, err = svc.ReceivePurchase(ctx, ReceivePurchaseCommand{
		StorageID:      "depo-rajal",
		ReferenceID:    "grn-2",
		IdempotencyKey: "grn-2-key",
		Items: []ReceivePurchaseItem{
			{ItemID: "obat-1", BatchNumber: "B2", ExpiredDate: exp, Quantity: decimal.NewFromInt(25), PurchasePrice: decimal.NewFromInt(500)},
		},
	})
	if err != nil {
		t.Fatalf("ReceivePurchase second storage failed: %v", err)
	}
	if err := svc.ReserveStock(ctx, ReserveStockCommand{
		StorageID:      "gudang-medis",
		ItemID:         "obat-1",
		Quantity:       decimal.NewFromInt(30),
		ReferenceType:  ReferenceTypeDispensing,
		ReferenceID:    "rx-intel-1",
		IdempotencyKey: "rx-intel-reserve-1",
	}); err != nil {
		t.Fatalf("ReserveStock failed: %v", err)
	}
	if _, err := svc.DispenseStock(ctx, DispenseStockCommand{
		StorageID:      "gudang-medis",
		ItemID:         "obat-1",
		Quantity:       decimal.NewFromInt(30),
		ReferenceType:  ReferenceTypeDispensing,
		ReferenceID:    "rx-intel-1",
		IdempotencyKey: "rx-intel-key-1",
	}); err != nil {
		t.Fatalf("DispenseStock failed: %v", err)
	}

	intel, err := svc.GetStockIntelligence(ctx, "gudang-medis", []string{"obat-1", "obat-none"}, 30)
	if err != nil {
		t.Fatalf("GetStockIntelligence failed: %v", err)
	}
	got := intel["obat-1"]
	if !got.OnHandLocation.Equal(decimal.NewFromInt(30)) {
		t.Fatalf("expected OnHandLocation=30, got %s", got.OnHandLocation)
	}
	if !got.OnHandAll.Equal(decimal.NewFromInt(55)) {
		t.Fatalf("expected OnHandAll=55, got %s", got.OnHandAll)
	}
	if !got.AvgDailyUsage.Equal(decimal.NewFromInt(1)) {
		t.Fatalf("expected AvgDailyUsage=1, got %s", got.AvgDailyUsage)
	}
	if repo.movements[0].MovementType != MovementTypeDonationReceipt || repo.movements[0].ReferenceType != ReferenceTypeDonationReceipt {
		t.Fatalf("expected DONATION_RECEIPT movement & reference type, got %s / %s", repo.movements[0].MovementType, repo.movements[0].ReferenceType)
	}
}
