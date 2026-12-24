package inventory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
	"uuid"

	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

type fakeOpsStore struct {
	balances  map[string]*StockBalance
	batches   map[string]*StockBatch
	movements []*StockMovement
	opnames   map[string]*StockOpname
	transfers map[string]*StockTransferRequest
	idem      map[string]*InventoryIdempotencyKey
	seq       int
}

func newFakeOpsStore() *fakeOpsStore {
	return &fakeOpsStore{
		balances:  make(map[string]*StockBalance),
		batches:   make(map[string]*StockBatch),
		opnames:   make(map[string]*StockOpname),
		transfers: make(map[string]*StockTransferRequest),
		idem:      make(map[string]*InventoryIdempotencyKey),
	}
}

func opsBalKey(storageID, itemID string) string { return storageID + "|" + itemID }

func (f *fakeOpsStore) FindOrCreateBalanceForUpdate(_ context.Context, storageID, itemID, actor string) (*StockBalance, error) {
	k := opsBalKey(storageID, itemID)
	if b, ok := f.balances[k]; ok {
		return b, nil
	}
	b := &StockBalance{
		ID:        uuid.NewV7().String(),
		StorageID: storageID,
		ItemID:    itemID,
		Quantity:  decimal.Zero,
		CreatedBy: actor,
		UpdatedBy: actor,
	}
	f.balances[k] = b
	return b, nil
}
func (f *fakeOpsStore) FindBalanceForUpdate(_ context.Context, storageID, itemID string) (*StockBalance, error) {
	if b, ok := f.balances[opsBalKey(storageID, itemID)]; ok {
		return b, nil
	}
	return nil, ErrBalanceNotFound
}
func (f *fakeOpsStore) FindBalanceByID(_ context.Context, id string) (*StockBalance, error) {
	for _, b := range f.balances {
		if b.ID == id {
			return b, nil
		}
	}
	return nil, ErrBalanceNotFound
}
func (f *fakeOpsStore) ExistsBalanceByID(ctx context.Context, id string) (bool, error) {
	_, err := f.FindBalanceByID(ctx, id)
	return err == nil, nil
}
func (f *fakeOpsStore) FindBalanceByIDForUpdate(ctx context.Context, id string) (*StockBalance, error) {
	return f.FindBalanceByID(ctx, id)
}
func (f *fakeOpsStore) FindBalanceByStorageItem(ctx context.Context, s, i string) (*StockBalance, error) {
	return f.FindBalanceForUpdate(ctx, s, i)
}
func (f *fakeOpsStore) ListBalances(_ context.Context, _ ListBalanceParams) ([]StockBalance, int64, error) {
	return nil, 0, nil
}
func (f *fakeOpsStore) ListLowStock(_ context.Context, _ LowStockQuery) ([]StockBalance, int64, error) {
	return nil, 0, nil
}
func (f *fakeOpsStore) ListBalancesForReplenishment(_ context.Context, _ ReplenishmentQuery) ([]StockBalance, error) {
	return nil, nil
}
func (f *fakeOpsStore) AggregateBalancesByItems(_ context.Context, _ string, _ []string) ([]StockBalanceAggregateRow, error) {
	return nil, nil
}
func (f *fakeOpsStore) AggregateDispenseUsageByItems(_ context.Context, _ string, _ []string, _ time.Time) (map[string]decimal.Decimal, error) {
	return map[string]decimal.Decimal{}, nil
}
func (f *fakeOpsStore) UpdateBalance(_ context.Context, b *StockBalance) error {
	f.balances[opsBalKey(b.StorageID, b.ItemID)] = b
	return nil
}
func (f *fakeOpsStore) FindOrCreateBatchForUpdate(_ context.Context, balanceID, batchNumber string, expiredDate time.Time, hna, purchasePrice decimal.Decimal, actor string) (*StockBatch, bool, error) {
	exp := time.Date(expiredDate.Year(), expiredDate.Month(), expiredDate.Day(), 0, 0, 0, 0, time.UTC)
	for _, bt := range f.batches {
		if bt.StockBalanceID == balanceID && bt.BatchNumber == batchNumber && bt.ExpiredDate.Equal(exp) {
			return bt, false, nil
		}
	}
	bt := &StockBatch{
		ID:             uuid.NewV7().String(),
		StockBalanceID: balanceID,
		BatchNumber:    batchNumber,
		ExpiredDate:    exp,
		Quantity:       decimal.Zero,
		HNA:            hna,
		PurchasePrice:  purchasePrice,
		IsActive:       true,
		CreatedBy:      actor,
		UpdatedBy:      actor,
	}
	f.batches[bt.ID] = bt
	return bt, true, nil
}
func (f *fakeOpsStore) FindBatchForUpdate(_ context.Context, balanceID, batchNumber string, expiredDate time.Time) (*StockBatch, error) {
	exp := time.Date(expiredDate.Year(), expiredDate.Month(), expiredDate.Day(), 0, 0, 0, 0, time.UTC)
	for _, bt := range f.batches {
		if bt.StockBalanceID == balanceID && bt.BatchNumber == batchNumber && bt.ExpiredDate.Equal(exp) {
			return bt, nil
		}
	}
	return nil, ErrBatchNotFound
}
func (f *fakeOpsStore) ListActiveBatchesFEFOForUpdate(_ context.Context, balanceID string) ([]StockBatch, error) {
	var out []StockBatch
	for _, bt := range f.batches {
		if bt.StockBalanceID == balanceID && bt.IsActive && bt.Quantity.IsPositive() {
			out = append(out, *bt)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ExpiredDate.Before(out[j].ExpiredDate) })
	return out, nil
}
func (f *fakeOpsStore) UpdateBatch(_ context.Context, batch *StockBatch) error {
	cp := *batch
	f.batches[batch.ID] = &cp
	return nil
}
func (f *fakeOpsStore) AppendMovement(_ context.Context, m *StockMovement) error {
	f.movements = append(f.movements, m)
	return nil
}
func (f *fakeOpsStore) ListMovements(_ context.Context, _ string, _ ListMovementParams) ([]StockMovement, int64, error) {
	return nil, 0, nil
}
func (f *fakeOpsStore) FindIdempotency(_ context.Context, op, key string) (*InventoryIdempotencyKey, error) {
	return f.idem[op+"|"+key], nil
}
func (f *fakeOpsStore) SaveIdempotency(_ context.Context, rec *InventoryIdempotencyKey) error {
	f.idem[rec.Operation+"|"+rec.IdempotencyKey] = rec
	return nil
}

// OpsRepository methods
func (f *fakeOpsStore) ListExpiringBatches(_ context.Context, params ListExpiringBatchesParams) ([]ExpiringBatchResponse, int64, error) {
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	cutoff := today.AddDate(0, 0, params.Days)
	var out []ExpiringBatchResponse
	for _, bt := range f.batches {
		if !bt.Quantity.IsPositive() {
			continue
		}
		if params.OnlyActive && !bt.IsActive {
			continue
		}
		if bt.ExpiredDate.After(cutoff) {
			continue
		}
		diff := int(bt.ExpiredDate.Sub(today).Hours() / 24)
		status := "SAFE"
		if diff < 0 {
			status = "EXPIRED"
		} else if diff <= 30 {
			status = "CRITICAL_30D"
		} else if diff <= 90 {
			status = "WARNING_90D"
		}
		out = append(out, ExpiringBatchResponse{
			BatchID: bt.ID, StockBalanceID: bt.StockBalanceID, BatchNumber: bt.BatchNumber,
			ExpiredDate: bt.ExpiredDate.Format("2006-01-02"), DaysUntilExpiry: diff,
			ExpiryStatus: status, Quantity: bt.Quantity, IsActive: bt.IsActive,
		})
	}
	return out, int64(len(out)), nil
}
func (f *fakeOpsStore) FindBatchByIDForUpdate(_ context.Context, id string) (*StockBatch, error) {
	if bt, ok := f.batches[id]; ok {
		cp := *bt
		return &cp, nil
	}
	return nil, ErrBatchNotFound
}
func (f *fakeOpsStore) FindBatchSnapshot(_ context.Context, storageID, itemID, batchNumber string, expiredDate time.Time) (*StockBatch, error) {
	bal, ok := f.balances[opsBalKey(storageID, itemID)]
	if !ok {
		return nil, nil
	}
	exp := time.Date(expiredDate.Year(), expiredDate.Month(), expiredDate.Day(), 0, 0, 0, 0, time.UTC)
	for _, bt := range f.batches {
		if bt.StockBalanceID == bal.ID && bt.BatchNumber == batchNumber && bt.ExpiredDate.Equal(exp) {
			cp := *bt
			return &cp, nil
		}
	}
	return nil, nil
}
func (f *fakeOpsStore) NextOpnameNumber(_ context.Context, date time.Time) (string, error) {
	f.seq++
	return fmt.Sprintf("OPN/%s/%05d", date.Format("200601"), f.seq), nil
}
func (f *fakeOpsStore) CreateOpname(_ context.Context, op *StockOpname) error {
	cp := *op
	f.opnames[op.ID] = &cp
	return nil
}
func (f *fakeOpsStore) FindOpnameByID(_ context.Context, id string) (*StockOpname, error) {
	if op, ok := f.opnames[id]; ok {
		cp := *op
		return &cp, nil
	}
	return nil, ErrOpnameNotFound
}
func (f *fakeOpsStore) FindOpnameByIDForUpdate(ctx context.Context, id string) (*StockOpname, error) {
	return f.FindOpnameByID(ctx, id)
}
func (f *fakeOpsStore) FindOpnameByIdempotencyKey(_ context.Context, key string) (*StockOpname, error) {
	for _, op := range f.opnames {
		if op.IdempotencyKey != nil && *op.IdempotencyKey == key {
			cp := *op
			return &cp, nil
		}
	}
	return nil, ErrOpnameNotFound
}
func (f *fakeOpsStore) ListOpnames(_ context.Context, _ ListOpnamesParams) ([]StockOpname, int64, error) {
	return nil, 0, nil
}
func (f *fakeOpsStore) UpdateOpnameDraft(_ context.Context, op *StockOpname) error {
	cp := *op
	f.opnames[op.ID] = &cp
	return nil
}
func (f *fakeOpsStore) UpdateOpnamePosted(_ context.Context, op *StockOpname) error {
	cp := *op
	f.opnames[op.ID] = &cp
	return nil
}
func (f *fakeOpsStore) UpdateOpnameCancelled(_ context.Context, op *StockOpname) error {
	cp := *op
	f.opnames[op.ID] = &cp
	return nil
}
func (f *fakeOpsStore) NextTransferRequestNumber(_ context.Context, date time.Time) (string, error) {
	f.seq++
	return fmt.Sprintf("TRF/%s/%05d", date.Format("200601"), f.seq), nil
}
func (f *fakeOpsStore) CreateTransferRequest(_ context.Context, tr *StockTransferRequest) error {
	cp := *tr
	f.transfers[tr.ID] = &cp
	return nil
}
func (f *fakeOpsStore) FindTransferRequestByID(_ context.Context, id string) (*StockTransferRequest, error) {
	if tr, ok := f.transfers[id]; ok {
		cp := *tr
		return &cp, nil
	}
	return nil, ErrTransferRequestNotFound
}
func (f *fakeOpsStore) FindTransferRequestByIDForUpdate(ctx context.Context, id string) (*StockTransferRequest, error) {
	return f.FindTransferRequestByID(ctx, id)
}
func (f *fakeOpsStore) FindTransferRequestByIdempotencyKey(_ context.Context, key string) (*StockTransferRequest, error) {
	for _, tr := range f.transfers {
		if tr.IdempotencyKey != nil && *tr.IdempotencyKey == key {
			cp := *tr
			return &cp, nil
		}
	}
	return nil, ErrTransferRequestNotFound
}
func (f *fakeOpsStore) ListTransferRequests(_ context.Context, _ ListTransferRequestsParams) ([]StockTransferRequest, int64, error) {
	return nil, 0, nil
}
func (f *fakeOpsStore) UpdateTransferRequestStatus(_ context.Context, tr *StockTransferRequest) error {
	cp := *tr
	f.transfers[tr.ID] = &cp
	return nil
}
func (f *fakeOpsStore) UpdateTransferRequestFulfilled(_ context.Context, tr *StockTransferRequest) error {
	cp := *tr
	f.transfers[tr.ID] = &cp
	return nil
}

type fakeInvCatalog struct{}

func (fakeInvCatalog) GetStockableItem(_ context.Context, id string) (*CatalogItemInfo, error) {
	coa := "1131"
	return &CatalogItemInfo{ItemID: id, Code: "OBT", Name: "Obat", ItemType: enums.ItemTypeMedication, InventoryCOACode: &coa, IsActive: true}, nil
}

type fakeInvStorage struct{}

func (fakeInvStorage) GetStorageInfo(_ context.Context, id string) (*StorageInfo, error) {
	if id == "virtual" {
		return &StorageInfo{ID: id, Name: "Virtual", Type: enums.StorageTypeVirtual}, nil
	}
	return &StorageInfo{ID: id, Name: id, Type: enums.StorageTypeCentral}, nil
}

type fakeInvAccount struct{}

func (fakeInvAccount) ResolvePostableAccountByCode(_ context.Context, code string) (*COAAccountInfo, error) {
	t := enums.AccountTypeAsset
	if strings.HasPrefix(code, "3") {
		t = enums.AccountTypeEquity
	} else if strings.HasPrefix(code, "5") {
		t = enums.AccountTypeExpense
	}
	return &COAAccountInfo{ID: "acc-" + code, Code: code, Name: code, AccountType: t, IsActive: true, IsPostable: true}, nil
}

type fakeInvJournal struct {
	entries []InventoryJournalInput
}

func (f *fakeInvJournal) PostInventoryJournal(_ context.Context, in InventoryJournalInput) (*InventoryJournalOutput, error) {
	d, c := decimal.Zero, decimal.Zero
	for _, l := range in.Lines {
		if l.Position == JournalPositionDebit {
			d = d.Add(l.Amount)
		} else {
			c = c.Add(l.Amount)
		}
	}
	if !d.Equal(c) {
		return nil, fmt.Errorf("unbalanced inventory journal: d=%s c=%s", d, c)
	}
	f.entries = append(f.entries, in)
	return &InventoryJournalOutput{JournalEntryID: "inv-jv-" + fmt.Sprint(len(f.entries)), EntryNumber: "INV/202612/00001"}, nil
}

func TestInventoryOps_OpeningOpnameWriteOffExpiryAndTransferRequest(t *testing.T) {
	store := newFakeOpsStore()
	jrn := &fakeInvJournal{}
	svc := NewService(store,
		WithOpsRepository(store),
		WithCatalogReader(fakeInvCatalog{}),
		WithStorageChecker(fakeInvStorage{}),
		WithAccountVerifier(fakeInvAccount{}),
		WithAccountingJournalPort(jrn),
		WithMakerChecker(true),
	)
	ctx := context.Background()

	// 1. Opening Stock (surplus 100 @ 500 = 50000 -> Dr 1131 / Cr 3109)
	soon := time.Now().UTC().AddDate(0, 0, 15).Format("2006-01-02")
	opening, err := svc.CreateOpnameDraft(ctx, CreateOpnameRequest{
		OpnameType: OpnameTypeOpeningStock,
		StorageID:  "gudang-1",
		OpnameDate: "2026-12-20",
		Reason:     "Saldo awal gudang farmasi",
		Items: []OpnameItemRequest{
			{ItemID: "obat-1", BatchNumber: "B-INIT", ExpiredDate: soon, PhysicalQty: decimal.NewFromInt(100), UnitHNA: decimal.NewFromInt(600), UnitCost: decimal.NewFromInt(500)},
		},
	}, "apoteker")
	if err != nil {
		t.Fatalf("CreateOpnameDraft OPENING_STOCK failed: %v", err)
	}
	if opening.ContraCOACode != "3109" {
		t.Fatalf("expected default contra COA 3109, got %s", opening.ContraCOACode)
	}
	postedOpening, err := svc.PostOpname(ctx, opening.ID, "opn-init-1", "apoteker")
	if err != nil || postedOpening.Status != OpnameStatusPosted {
		t.Fatalf("PostOpname OPENING_STOCK failed: res=%+v err=%v", postedOpening, err)
	}
	// Idempotent replay
	if _, err := svc.PostOpname(ctx, opening.ID, "opn-init-1", "apoteker"); err != nil {
		t.Fatalf("idempotent replay failed: %v", err)
	}
	if len(jrn.entries) != 1 {
		t.Fatalf("expected 1 journal entry, got %d", len(jrn.entries))
	}

	// 2. Near-Expiry detection (15 days -> CRITICAL_30D) & quarantine
	expList, total, err := svc.ListExpiringBatches(ctx, ListExpiringBatchesParams{Days: 30, OnlyActive: true})
	if err != nil || total != 1 || expList[0].ExpiryStatus != "CRITICAL_30D" {
		t.Fatalf("expected 1 CRITICAL_30D batch, got total=%d list=%+v err=%v", total, expList, err)
	}
	// Quarantine and reactivate
	if _, err := svc.UpdateBatchStatus(ctx, expList[0].BatchID, UpdateBatchStatusRequest{IsActive: false, Reason: "Cek kualitas"}, "apoteker"); err != nil {
		t.Fatalf("quarantine failed: %v", err)
	}
	if _, t2, _ := svc.ListExpiringBatches(ctx, ListExpiringBatchesParams{Days: 30, OnlyActive: true}); t2 != 0 {
		t.Fatalf("expected 0 active batches after quarantine, got %d", t2)
	}
	if _, err := svc.UpdateBatchStatus(ctx, expList[0].BatchID, UpdateBatchStatusRequest{IsActive: true, Reason: "Lolos QC"}, "apoteker"); err != nil {
		t.Fatalf("reactivate failed: %v", err)
	}

	// 3. Stock Opname deficit (100 -> 95, -5 @ 500 = -2500 -> Dr 5108 / Cr 1131)
	opn, err := svc.CreateOpnameDraft(ctx, CreateOpnameRequest{
		OpnameType: OpnameTypeStockOpname,
		StorageID:  "gudang-1",
		OpnameDate: "2026-12-21",
		Reason:     "Selisih hitung fisik bulanan",
		Items: []OpnameItemRequest{
			{ItemID: "obat-1", BatchNumber: "B-INIT", ExpiredDate: soon, PhysicalQty: decimal.NewFromInt(95)},
		},
	}, "apoteker")
	if err != nil {
		t.Fatalf("CreateOpnameDraft STOCK_OPNAME failed: %v", err)
	}
	if _, err := svc.PostOpname(ctx, opn.ID, "opn-1", "apoteker"); err != nil {
		t.Fatalf("PostOpname STOCK_OPNAME failed: %v", err)
	}

	// 4. Expired Write-Off rejects surplus
	if _, err := svc.CreateOpnameDraft(ctx, CreateOpnameRequest{
		OpnameType: OpnameTypeExpiredWriteOff,
		StorageID:  "gudang-1",
		OpnameDate: "2026-12-22",
		Reason:     "Salah input surplus",
		Items: []OpnameItemRequest{
			{ItemID: "obat-1", BatchNumber: "B-INIT", ExpiredDate: soon, PhysicalQty: decimal.NewFromInt(120)},
		},
	}, "apoteker"); !errors.Is(err, ErrOpnameInvalidVariance) {
		t.Fatalf("expected ErrOpnameInvalidVariance, got %v", err)
	}

	// 5. Transfer Request lifecycle + maker-checker
	tr, err := svc.CreateTransferRequest(ctx, CreateTransferRequestPayload{
		FromStorageID: "gudang-1",
		ToStorageID:   "depo-igd",
		RequestDate:   "2026-12-22",
		Priority:      TransferPriorityUrgent,
		Items:         []TransferRequestItemInput{{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(20)}},
	}, "staf-igd")
	if err != nil {
		t.Fatalf("CreateTransferRequest failed: %v", err)
	}
	tr, err = svc.SubmitTransferRequest(ctx, tr.ID, "staf-igd")
	if err != nil || tr.Status != TransferRequestStatusSubmitted {
		t.Fatalf("SubmitTransferRequest failed: res=%+v err=%v", tr, err)
	}
	// Maker cannot approve own request
	if _, err := svc.ApproveTransferRequest(ctx, tr.ID, ApproveTransferRequestPayload{}, "staf-igd"); !errors.Is(err, ErrTransferRequestMakerChecker) {
		t.Fatalf("expected ErrTransferRequestMakerChecker, got %v", err)
	}
	// Head approves 15
	tr, err = svc.ApproveTransferRequest(ctx, tr.ID, ApproveTransferRequestPayload{
		Items: []ApproveTransferItemInput{{ID: tr.Items[0].ID, ApprovedQty: decimal.NewFromInt(15)}},
	}, "kepala-gudang")
	if err != nil || tr.Status != TransferRequestStatusApproved {
		t.Fatalf("ApproveTransferRequest failed: res=%+v err=%v", tr, err)
	}
	// Fulfill moves 15 from gudang-1 (95->80) to depo-igd (0->15)
	tr, err = svc.FulfillTransferRequest(ctx, tr.ID, "trf-fulfill-1", "kepala-gudang")
	if err != nil || tr.Status != TransferRequestStatusFulfilled {
		t.Fatalf("FulfillTransferRequest failed: res=%+v err=%v", tr, err)
	}
	gBal, _ := store.FindBalanceForUpdate(ctx, "gudang-1", "obat-1")
	dBal, _ := store.FindBalanceForUpdate(ctx, "depo-igd", "obat-1")
	if !gBal.Quantity.Equal(decimal.NewFromInt(80)) || !dBal.Quantity.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("expected gudang=80 depo=15, got gudang=%s depo=%s", gBal.Quantity, dBal.Quantity)
	}
}
