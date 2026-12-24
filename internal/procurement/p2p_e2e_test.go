package procurement_test

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
	"uuid"

	"hosim-go/internal/inventory"
	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/purchaseorder"
	"hosim-go/internal/procurement/receipt"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

// ledgerTracker tracks net Debit - Credit balances per COA code across all posted/reversed journals.
type ledgerTracker struct {
	seq     int
	entries map[string][]procurement.ProcurementJournalLine
	balance map[string]decimal.Decimal // positive = Debit, negative = Credit
}

func newLedgerTracker() *ledgerTracker {
	return &ledgerTracker{
		entries: make(map[string][]procurement.ProcurementJournalLine),
		balance: make(map[string]decimal.Decimal),
	}
}

func (l *ledgerTracker) apply(lines []procurement.ProcurementJournalLine) error {
	d, c := decimal.Zero, decimal.Zero
	for _, ln := range lines {
		if ln.EntryPosition == procurement.JournalEntryPositionDebit {
			d = d.Add(ln.Amount)
			l.balance[ln.AccountID] = l.balance[ln.AccountID].Add(ln.Amount)
		} else {
			c = c.Add(ln.Amount)
			l.balance[ln.AccountID] = l.balance[ln.AccountID].Sub(ln.Amount)
		}
	}
	if !d.Equal(c) {
		return fmt.Errorf("unbalanced journal: debit=%s credit=%s", d, c)
	}
	return nil
}

func (l *ledgerTracker) PostProcurementJournal(_ context.Context, input procurement.ProcurementJournalInput) (*procurement.ProcurementJournalOutput, error) {
	if err := l.apply(input.Lines); err != nil {
		return nil, err
	}
	l.seq++
	id := fmt.Sprintf("prc-jv-%d", l.seq)
	l.entries[id] = append([]procurement.ProcurementJournalLine(nil), input.Lines...)
	return &procurement.ProcurementJournalOutput{JournalEntryID: id, EntryNumber: fmt.Sprintf("PRC/202612/%05d", l.seq)}, nil
}

func (l *ledgerTracker) ReverseProcurementJournal(_ context.Context, journalEntryID, _ string, _ string) (*procurement.ProcurementJournalOutput, error) {
	orig := l.entries[journalEntryID]
	rev := make([]procurement.ProcurementJournalLine, len(orig))
	for i, ln := range orig {
		pos := procurement.JournalEntryPositionCredit
		if ln.EntryPosition == procurement.JournalEntryPositionCredit {
			pos = procurement.JournalEntryPositionDebit
		}
		rev[i] = procurement.ProcurementJournalLine{AccountID: ln.AccountID, EntryPosition: pos, Amount: ln.Amount}
	}
	if err := l.apply(rev); err != nil {
		return nil, err
	}
	l.seq++
	id := fmt.Sprintf("rev-jv-%d", l.seq)
	l.entries[id] = rev
	return &procurement.ProcurementJournalOutput{JournalEntryID: id, EntryNumber: fmt.Sprintf("REV/202612/%05d", l.seq)}, nil
}

func (l *ledgerTracker) PostInventoryJournal(_ context.Context, input inventory.InventoryJournalInput) (*inventory.InventoryJournalOutput, error) {
	lines := make([]procurement.ProcurementJournalLine, len(input.Lines))
	for i, ln := range input.Lines {
		pos := procurement.JournalEntryPositionDebit
		if ln.Position == inventory.JournalPositionCredit {
			pos = procurement.JournalEntryPositionCredit
		}
		lines[i] = procurement.ProcurementJournalLine{AccountID: ln.AccountID, EntryPosition: pos, Amount: ln.Amount}
	}
	if err := l.apply(lines); err != nil {
		return nil, err
	}
	l.seq++
	id := fmt.Sprintf("inv-jv-%d", l.seq)
	l.entries[id] = lines
	return &inventory.InventoryJournalOutput{JournalEntryID: id, EntryNumber: fmt.Sprintf("INV/202612/%05d", l.seq)}, nil
}

func (l *ledgerTracker) bal(code string) decimal.Decimal {
	return l.balance[code].Round(2)
}

func (l *ledgerTracker) totalNet() decimal.Decimal {
	sum := decimal.Zero
	for _, v := range l.balance {
		sum = sum.Add(v)
	}
	return sum.Round(2)
}

// e2eAccountVerifier uses account codes as AccountID so ledgerTracker balances are directly keyed by COA code.
type e2eAccountVerifier struct{}

func (e2eAccountVerifier) ResolvePostableAccountByCode(_ context.Context, code string) (*procurement.COAAccountInfo, error) {
	t := enums.AccountTypeAsset
	isTreasury := strings.HasPrefix(code, "111")
	switch {
	case strings.HasPrefix(code, "2"):
		t = enums.AccountTypeLiability
	case strings.HasPrefix(code, "3"):
		t = enums.AccountTypeEquity
	case strings.HasPrefix(code, "4"):
		t = enums.AccountTypeRevenue
	case strings.HasPrefix(code, "5"):
		t = enums.AccountTypeExpense
	}
	return &procurement.COAAccountInfo{ID: code, Code: code, Name: "COA " + code, AccountType: t, IsActive: true, IsPostable: true, IsTreasuryAccount: isTreasury}, nil
}

type e2eInvAccountVerifier struct{}

func (e2eInvAccountVerifier) ResolvePostableAccountByCode(ctx context.Context, code string) (*inventory.COAAccountInfo, error) {
	a, err := (e2eAccountVerifier{}).ResolvePostableAccountByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	return &inventory.COAAccountInfo{ID: a.ID, Code: a.Code, Name: a.Name, AccountType: a.AccountType, IsActive: true, IsPostable: true}, nil
}

type e2eCatalog struct{}

func (e2eCatalog) GetPurchasableItem(_ context.Context, id string) (*procurement.CatalogItemInfo, error) {
	inv := "1131"
	tax := "1151"
	return &procurement.CatalogItemInfo{
		ItemID:   id,
		Code:     "OBT-" + id,
		Name:     "Obat " + id,
		ItemType: enums.ItemTypeMedication,
		IsActive: true,
		Units:    []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), IsPurchaseUnit: true}},
		ProductLineCOA: &procurement.CatalogProductLineCOA{
			InventoryCOACode:   &inv,
			PurchaseTaxCOACode: &tax,
		},
	}, nil
}

func (e2eCatalog) GetStockableItem(_ context.Context, id string) (*inventory.CatalogItemInfo, error) {
	inv := "1131"
	return &inventory.CatalogItemInfo{ItemID: id, Code: "OBT-" + id, Name: "Obat " + id, ItemType: enums.ItemTypeMedication, InventoryCOACode: &inv, IsActive: true}, nil
}

type e2eStorage struct{}

func (e2eStorage) GetStorageInfo(_ context.Context, id string) (*procurement.StorageInfo, error) {
	return &procurement.StorageInfo{ID: id, Name: id, Type: enums.StorageTypeCentral, IsActive: true}, nil
}

type e2eInvStorage struct{}

func (e2eInvStorage) GetStorageInfo(_ context.Context, id string) (*inventory.StorageInfo, error) {
	return &inventory.StorageInfo{ID: id, Name: id, Type: enums.StorageTypeCentral}, nil
}

type e2eSupplierReader struct{}

func (e2eSupplierReader) GetSupplierInfo(_ context.Context, id string) (*supplier.SupplierSummary, error) {
	return &supplier.SupplierSummary{ID: id, Code: "PBF-01", Name: "PBF Sehat", SupplierType: supplier.SupplierTypePBFFarmasi, PayableCOACode: "2110", PaymentTermDays: 30, IsPKP: true, IsActive: true}, nil
}

// In-memory inventory store implementing both Repository and OpsRepository.
type e2eInvStore struct {
	balances  map[string]*inventory.StockBalance
	batches   map[string]*inventory.StockBatch
	movements []*inventory.StockMovement
	opnames   map[string]*inventory.StockOpname
	transfers map[string]*inventory.StockTransferRequest
	idem      map[string]*inventory.InventoryIdempotencyKey
	seq       int
}

func newE2EInvStore() *e2eInvStore {
	return &e2eInvStore{
		balances:  map[string]*inventory.StockBalance{},
		batches:   map[string]*inventory.StockBatch{},
		opnames:   map[string]*inventory.StockOpname{},
		transfers: map[string]*inventory.StockTransferRequest{},
		idem:      map[string]*inventory.InventoryIdempotencyKey{},
	}
}
func (s *e2eInvStore) key(st, it string) string { return st + "|" + it }
func (s *e2eInvStore) FindOrCreateBalanceForUpdate(_ context.Context, st, it, actor string) (*inventory.StockBalance, error) {
	if b, ok := s.balances[s.key(st, it)]; ok {
		return b, nil
	}
	b := &inventory.StockBalance{ID: uuid.NewV7().String(), StorageID: st, ItemID: it, CreatedBy: actor, UpdatedBy: actor}
	s.balances[s.key(st, it)] = b
	return b, nil
}
func (s *e2eInvStore) FindBalanceForUpdate(_ context.Context, st, it string) (*inventory.StockBalance, error) {
	if b, ok := s.balances[s.key(st, it)]; ok {
		return b, nil
	}
	return nil, inventory.ErrBalanceNotFound
}
func (s *e2eInvStore) FindBalanceByID(_ context.Context, id string) (*inventory.StockBalance, error) {
	for _, b := range s.balances {
		if b.ID == id {
			return b, nil
		}
	}
	return nil, inventory.ErrBalanceNotFound
}
func (s *e2eInvStore) ExistsBalanceByID(ctx context.Context, id string) (bool, error) {
	_, err := s.FindBalanceByID(ctx, id)
	return err == nil, nil
}
func (s *e2eInvStore) FindBalanceByIDForUpdate(ctx context.Context, id string) (*inventory.StockBalance, error) {
	return s.FindBalanceByID(ctx, id)
}
func (s *e2eInvStore) FindBalanceByStorageItem(ctx context.Context, st, it string) (*inventory.StockBalance, error) {
	return s.FindBalanceForUpdate(ctx, st, it)
}
func (s *e2eInvStore) ListBalances(_ context.Context, _ inventory.ListBalanceParams) ([]inventory.StockBalance, int64, error) {
	return nil, 0, nil
}
func (s *e2eInvStore) ListLowStock(_ context.Context, _ inventory.LowStockQuery) ([]inventory.StockBalance, int64, error) {
	return nil, 0, nil
}
func (s *e2eInvStore) ListBalancesForReplenishment(_ context.Context, _ inventory.ReplenishmentQuery) ([]inventory.StockBalance, error) {
	return nil, nil
}
func (s *e2eInvStore) AggregateBalancesByItems(_ context.Context, _ string, _ []string) ([]inventory.StockBalanceAggregateRow, error) {
	return nil, nil
}
func (s *e2eInvStore) AggregateDispenseUsageByItems(_ context.Context, _ string, _ []string, _ time.Time) (map[string]decimal.Decimal, error) {
	return map[string]decimal.Decimal{}, nil
}
func (s *e2eInvStore) UpdateBalance(_ context.Context, b *inventory.StockBalance) error {
	s.balances[s.key(b.StorageID, b.ItemID)] = b
	return nil
}
func (s *e2eInvStore) FindOrCreateBatchForUpdate(_ context.Context, balID, bn string, exp time.Time, hna, price decimal.Decimal, actor string) (*inventory.StockBatch, bool, error) {
	d := time.Date(exp.Year(), exp.Month(), exp.Day(), 0, 0, 0, 0, time.UTC)
	for _, bt := range s.batches {
		if bt.StockBalanceID == balID && bt.BatchNumber == bn && bt.ExpiredDate.Equal(d) {
			return bt, false, nil
		}
	}
	bt := &inventory.StockBatch{ID: uuid.NewV7().String(), StockBalanceID: balID, BatchNumber: bn, ExpiredDate: d, HNA: hna, PurchasePrice: price, IsActive: true, CreatedBy: actor, UpdatedBy: actor}
	s.batches[bt.ID] = bt
	return bt, true, nil
}
func (s *e2eInvStore) FindBatchForUpdate(_ context.Context, balID, bn string, exp time.Time) (*inventory.StockBatch, error) {
	d := time.Date(exp.Year(), exp.Month(), exp.Day(), 0, 0, 0, 0, time.UTC)
	for _, bt := range s.batches {
		if bt.StockBalanceID == balID && bt.BatchNumber == bn && bt.ExpiredDate.Equal(d) {
			return bt, nil
		}
	}
	return nil, inventory.ErrBatchNotFound
}
func (s *e2eInvStore) ListActiveBatchesFEFOForUpdate(_ context.Context, balID string) ([]inventory.StockBatch, error) {
	var out []inventory.StockBatch
	for _, bt := range s.batches {
		if bt.StockBalanceID == balID && bt.IsActive && bt.Quantity.IsPositive() {
			out = append(out, *bt)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ExpiredDate.Before(out[j].ExpiredDate) })
	return out, nil
}
func (s *e2eInvStore) UpdateBatch(_ context.Context, b *inventory.StockBatch) error {
	cp := *b
	s.batches[b.ID] = &cp
	return nil
}
func (s *e2eInvStore) AppendMovement(_ context.Context, m *inventory.StockMovement) error {
	s.movements = append(s.movements, m)
	return nil
}
func (s *e2eInvStore) ListMovements(_ context.Context, _ string, _ inventory.ListMovementParams) ([]inventory.StockMovement, int64, error) {
	return nil, 0, nil
}
func (s *e2eInvStore) FindIdempotency(_ context.Context, op, key string) (*inventory.InventoryIdempotencyKey, error) {
	return s.idem[op+"|"+key], nil
}
func (s *e2eInvStore) SaveIdempotency(_ context.Context, rec *inventory.InventoryIdempotencyKey) error {
	s.idem[rec.Operation+"|"+rec.IdempotencyKey] = rec
	return nil
}
func (s *e2eInvStore) ListExpiringBatches(_ context.Context, p inventory.ListExpiringBatchesParams) ([]inventory.ExpiringBatchResponse, int64, error) {
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	cutoff := today.AddDate(0, 0, p.Days)
	var out []inventory.ExpiringBatchResponse
	for _, bt := range s.batches {
		if bt.Quantity.IsPositive() && (!p.OnlyActive || bt.IsActive) && !bt.ExpiredDate.After(cutoff) {
			out = append(out, inventory.ExpiringBatchResponse{BatchID: bt.ID, BatchNumber: bt.BatchNumber, Quantity: bt.Quantity, IsActive: bt.IsActive})
		}
	}
	return out, int64(len(out)), nil
}
func (s *e2eInvStore) FindBatchByIDForUpdate(_ context.Context, id string) (*inventory.StockBatch, error) {
	if bt, ok := s.batches[id]; ok {
		cp := *bt
		return &cp, nil
	}
	return nil, inventory.ErrBatchNotFound
}
func (s *e2eInvStore) FindBatchSnapshot(_ context.Context, st, it, bn string, exp time.Time) (*inventory.StockBatch, error) {
	b, ok := s.balances[s.key(st, it)]
	if !ok {
		return nil, nil
	}
	d := time.Date(exp.Year(), exp.Month(), exp.Day(), 0, 0, 0, 0, time.UTC)
	for _, bt := range s.batches {
		if bt.StockBalanceID == b.ID && bt.BatchNumber == bn && bt.ExpiredDate.Equal(d) {
			cp := *bt
			return &cp, nil
		}
	}
	return nil, nil
}
func (s *e2eInvStore) NextOpnameNumber(_ context.Context, d time.Time) (string, error) {
	s.seq++
	return fmt.Sprintf("OPN/%s/%05d", d.Format("200601"), s.seq), nil
}
func (s *e2eInvStore) CreateOpname(_ context.Context, o *inventory.StockOpname) error {
	cp := *o
	s.opnames[o.ID] = &cp
	return nil
}
func (s *e2eInvStore) FindOpnameByID(_ context.Context, id string) (*inventory.StockOpname, error) {
	if o, ok := s.opnames[id]; ok {
		cp := *o
		return &cp, nil
	}
	return nil, inventory.ErrOpnameNotFound
}
func (s *e2eInvStore) FindOpnameByIDForUpdate(ctx context.Context, id string) (*inventory.StockOpname, error) {
	return s.FindOpnameByID(ctx, id)
}
func (s *e2eInvStore) FindOpnameByIdempotencyKey(_ context.Context, k string) (*inventory.StockOpname, error) {
	for _, o := range s.opnames {
		if o.IdempotencyKey != nil && *o.IdempotencyKey == k {
			cp := *o
			return &cp, nil
		}
	}
	return nil, inventory.ErrOpnameNotFound
}
func (s *e2eInvStore) ListOpnames(_ context.Context, _ inventory.ListOpnamesParams) ([]inventory.StockOpname, int64, error) {
	return nil, 0, nil
}
func (s *e2eInvStore) UpdateOpnameDraft(_ context.Context, o *inventory.StockOpname) error {
	cp := *o
	s.opnames[o.ID] = &cp
	return nil
}
func (s *e2eInvStore) UpdateOpnamePosted(_ context.Context, o *inventory.StockOpname) error {
	cp := *o
	s.opnames[o.ID] = &cp
	return nil
}
func (s *e2eInvStore) UpdateOpnameCancelled(_ context.Context, o *inventory.StockOpname) error {
	cp := *o
	s.opnames[o.ID] = &cp
	return nil
}
func (s *e2eInvStore) NextTransferRequestNumber(_ context.Context, d time.Time) (string, error) {
	s.seq++
	return fmt.Sprintf("TRF/%s/%05d", d.Format("200601"), s.seq), nil
}
func (s *e2eInvStore) CreateTransferRequest(_ context.Context, tr *inventory.StockTransferRequest) error {
	cp := *tr
	s.transfers[tr.ID] = &cp
	return nil
}
func (s *e2eInvStore) FindTransferRequestByID(_ context.Context, id string) (*inventory.StockTransferRequest, error) {
	if tr, ok := s.transfers[id]; ok {
		cp := *tr
		return &cp, nil
	}
	return nil, inventory.ErrTransferRequestNotFound
}
func (s *e2eInvStore) FindTransferRequestByIDForUpdate(ctx context.Context, id string) (*inventory.StockTransferRequest, error) {
	return s.FindTransferRequestByID(ctx, id)
}
func (s *e2eInvStore) FindTransferRequestByIdempotencyKey(_ context.Context, k string) (*inventory.StockTransferRequest, error) {
	for _, tr := range s.transfers {
		if tr.IdempotencyKey != nil && *tr.IdempotencyKey == k {
			cp := *tr
			return &cp, nil
		}
	}
	return nil, inventory.ErrTransferRequestNotFound
}
func (s *e2eInvStore) ListTransferRequests(_ context.Context, _ inventory.ListTransferRequestsParams) ([]inventory.StockTransferRequest, int64, error) {
	return nil, 0, nil
}
func (s *e2eInvStore) UpdateTransferRequestStatus(_ context.Context, tr *inventory.StockTransferRequest) error {
	cp := *tr
	s.transfers[tr.ID] = &cp
	return nil
}
func (s *e2eInvStore) UpdateTransferRequestFulfilled(_ context.Context, tr *inventory.StockTransferRequest) error {
	cp := *tr
	s.transfers[tr.ID] = &cp
	return nil
}

// Minimal in-memory receipt repository for E2E verification.
type e2eReceiptRepo struct {
	grns     map[string]*receipt.GoodsReceipt
	grnItems map[string]*receipt.GoodsReceiptItem
	returns  map[string]*receipt.PurchaseReturn
	retItems map[string]*receipt.PurchaseReturnItem
	refunds  map[string]*receipt.PurchaseReturnRefund
	seq      int
}

func newE2EReceiptRepo() *e2eReceiptRepo {
	return &e2eReceiptRepo{
		grns:     map[string]*receipt.GoodsReceipt{},
		grnItems: map[string]*receipt.GoodsReceiptItem{},
		returns:  map[string]*receipt.PurchaseReturn{},
		retItems: map[string]*receipt.PurchaseReturnItem{},
		refunds:  map[string]*receipt.PurchaseReturnRefund{},
	}
}
func (r *e2eReceiptRepo) NextGRNNumber(_ context.Context, d time.Time) (string, error) {
	r.seq++
	return fmt.Sprintf("GRN/%s/%05d", d.Format("200601"), r.seq), nil
}
func (r *e2eReceiptRepo) CreateGRN(_ context.Context, g *receipt.GoodsReceipt) error {
	if g.ID == "" {
		g.ID = uuid.NewV7().String()
	}
	for i := range g.Items {
		if g.Items[i].ID == "" {
			g.Items[i].ID = uuid.NewV7().String()
		}
		g.Items[i].GoodsReceiptID = g.ID
		it := g.Items[i]
		r.grnItems[it.ID] = &it
	}
	cp := *g
	r.grns[g.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) FindGRNByID(_ context.Context, id string) (*receipt.GoodsReceipt, error) {
	g, ok := r.grns[id]
	if !ok {
		return nil, receipt.ErrGRNNotFound
	}
	cp := *g
	cp.Items = nil
	for _, it := range r.grnItems {
		if it.GoodsReceiptID == id {
			cp.Items = append(cp.Items, *it)
		}
	}
	return &cp, nil
}
func (r *e2eReceiptRepo) FindGRNByIDForUpdate(ctx context.Context, id string) (*receipt.GoodsReceipt, error) {
	return r.FindGRNByID(ctx, id)
}
func (r *e2eReceiptRepo) FindGRNByIdempotencyKey(ctx context.Context, k string) (*receipt.GoodsReceipt, error) {
	for _, g := range r.grns {
		if g.IdempotencyKey != nil && *g.IdempotencyKey == k {
			return r.FindGRNByID(ctx, g.ID)
		}
	}
	return nil, receipt.ErrGRNNotFound
}
func (r *e2eReceiptRepo) ListGRNs(_ context.Context, _ receipt.ListParams) ([]receipt.GoodsReceipt, int64, error) {
	return nil, 0, nil
}
func (r *e2eReceiptRepo) UpdateGRNDraft(_ context.Context, g *receipt.GoodsReceipt) error {
	cp := *g
	r.grns[g.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) UpdateGRNPosted(_ context.Context, g *receipt.GoodsReceipt) error {
	for i := range g.Items {
		it := g.Items[i]
		r.grnItems[it.ID] = &it
	}
	cp := *g
	r.grns[g.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) UpdateGRNStatus(_ context.Context, g *receipt.GoodsReceipt) error {
	cp := *g
	r.grns[g.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) FindGRNItemByID(_ context.Context, id string) (*receipt.GoodsReceiptItem, error) {
	if it, ok := r.grnItems[id]; ok {
		cp := *it
		return &cp, nil
	}
	return nil, receipt.ErrGRNItemNotFound
}
func (r *e2eReceiptRepo) FindGRNItemByIDForUpdate(ctx context.Context, id string) (*receipt.GoodsReceiptItem, error) {
	return r.FindGRNItemByID(ctx, id)
}
func (r *e2eReceiptRepo) UpdateGRNItemInvoicedQty(_ context.Context, it *receipt.GoodsReceiptItem) error {
	cp := *it
	r.grnItems[it.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) UpdateGRNItemReturnedQty(_ context.Context, it *receipt.GoodsReceiptItem) error {
	cp := *it
	r.grnItems[it.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) NextReturnNumber(_ context.Context, d time.Time) (string, error) {
	r.seq++
	return fmt.Sprintf("RET/%s/%05d", d.Format("200601"), r.seq), nil
}
func (r *e2eReceiptRepo) CreateReturn(_ context.Context, ret *receipt.PurchaseReturn) error {
	if ret.ID == "" {
		ret.ID = uuid.NewV7().String()
	}
	for i := range ret.Items {
		if ret.Items[i].ID == "" {
			ret.Items[i].ID = uuid.NewV7().String()
		}
		ret.Items[i].PurchaseReturnID = ret.ID
		it := ret.Items[i]
		r.retItems[it.ID] = &it
	}
	cp := *ret
	r.returns[ret.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) FindReturnByID(_ context.Context, id string) (*receipt.PurchaseReturn, error) {
	ret, ok := r.returns[id]
	if !ok {
		return nil, receipt.ErrReturnNotFound
	}
	cp := *ret
	cp.Items = nil
	cp.Refunds = nil
	for _, it := range r.retItems {
		if it.PurchaseReturnID == id {
			cp.Items = append(cp.Items, *it)
		}
	}
	for _, rf := range r.refunds {
		if rf.PurchaseReturnID == id {
			cp.Refunds = append(cp.Refunds, *rf)
		}
	}
	return &cp, nil
}
func (r *e2eReceiptRepo) FindReturnByIDForUpdate(ctx context.Context, id string) (*receipt.PurchaseReturn, error) {
	return r.FindReturnByID(ctx, id)
}
func (r *e2eReceiptRepo) FindReturnByIdempotencyKey(ctx context.Context, k string) (*receipt.PurchaseReturn, error) {
	for _, ret := range r.returns {
		if ret.IdempotencyKey != nil && *ret.IdempotencyKey == k {
			return r.FindReturnByID(ctx, ret.ID)
		}
	}
	return nil, receipt.ErrReturnNotFound
}
func (r *e2eReceiptRepo) ListReturns(_ context.Context, _ receipt.ListParams) ([]receipt.PurchaseReturn, int64, error) {
	return nil, 0, nil
}
func (r *e2eReceiptRepo) UpdateReturnDraft(_ context.Context, ret *receipt.PurchaseReturn) error {
	cp := *ret
	r.returns[ret.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) UpdateReturnPosted(_ context.Context, ret *receipt.PurchaseReturn) error {
	for i := range ret.Items {
		it := ret.Items[i]
		r.retItems[it.ID] = &it
	}
	cp := *ret
	r.returns[ret.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) UpdateReturnStatus(_ context.Context, ret *receipt.PurchaseReturn) error {
	cp := *ret
	r.returns[ret.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) UpdateReturnCreditApplication(_ context.Context, ret *receipt.PurchaseReturn) error {
	cp := *ret
	r.returns[ret.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) UpdateReturnReplacementProgress(_ context.Context, ret *receipt.PurchaseReturn) error {
	cp := *ret
	r.returns[ret.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) UpdateReturnRefundProgress(_ context.Context, ret *receipt.PurchaseReturn) error {
	cp := *ret
	r.returns[ret.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) UpdateReturnCreditNoteMeta(_ context.Context, ret *receipt.PurchaseReturn) error {
	cp := *ret
	r.returns[ret.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) NextRefundNumber(_ context.Context, d time.Time) (string, error) {
	r.seq++
	return fmt.Sprintf("RRF/%s/%05d", d.Format("200601"), r.seq), nil
}
func (r *e2eReceiptRepo) CreateReturnRefund(_ context.Context, rf *receipt.PurchaseReturnRefund) error {
	if rf.ID == "" {
		rf.ID = uuid.NewV7().String()
	}
	cp := *rf
	r.refunds[rf.ID] = &cp
	return nil
}
func (r *e2eReceiptRepo) UpdateReturnRefundJournal(_ context.Context, rf *receipt.PurchaseReturnRefund) error {
	r.refunds[rf.ID].JournalEntryID = rf.JournalEntryID
	return nil
}
func (r *e2eReceiptRepo) FindReturnRefundByIDForUpdate(_ context.Context, id string) (*receipt.PurchaseReturnRefund, error) {
	if rf, ok := r.refunds[id]; ok {
		cp := *rf
		return &cp, nil
	}
	return nil, receipt.ErrRefundNotFound
}
func (r *e2eReceiptRepo) FindReturnRefundByIdempotencyKey(_ context.Context, k string) (*receipt.PurchaseReturnRefund, error) {
	for _, rf := range r.refunds {
		if rf.IdempotencyKey != nil && *rf.IdempotencyKey == k {
			cp := *rf
			return &cp, nil
		}
	}
	return nil, receipt.ErrRefundNotFound
}
func (r *e2eReceiptRepo) FindReturnRefundByVoidIdempotencyKey(_ context.Context, k string) (*receipt.PurchaseReturnRefund, error) {
	for _, rf := range r.refunds {
		if rf.VoidIdempotencyKey != nil && *rf.VoidIdempotencyKey == k {
			cp := *rf
			return &cp, nil
		}
	}
	return nil, receipt.ErrRefundNotFound
}
func (r *e2eReceiptRepo) UpdateReturnRefundVoided(_ context.Context, rf *receipt.PurchaseReturnRefund) error {
	cp := *rf
	r.refunds[rf.ID] = &cp
	return nil
}

type e2ePOReceiptPort struct{}

func (e2ePOReceiptPort) GetOrderForReceipt(_ context.Context, _ string) (*purchaseorder.OrderForReceipt, error) {
	return nil, nil
}
func (e2ePOReceiptPort) ApplyReceiptQuantities(_ context.Context, _ purchaseorder.ApplyReceiptCommand) (*purchaseorder.OrderAfterReceipt, error) {
	return nil, nil
}
func (e2ePOReceiptPort) ApplyReturnQuantities(_ context.Context, _ []purchaseorder.ReturnLineAllocation, _ string) error {
	return nil
}

func TestP2PAndInventory_EndToEndDoubleEntryClearing(t *testing.T) {
	ctx := context.Background()
	ledger := newLedgerTracker()
	invStore := newE2EInvStore()
	invSvc := inventory.NewService(invStore,
		inventory.WithOpsRepository(invStore),
		inventory.WithCatalogReader(e2eCatalog{}),
		inventory.WithStorageChecker(e2eInvStorage{}),
		inventory.WithAccountVerifier(e2eInvAccountVerifier{}),
		inventory.WithAccountingJournalPort(ledger),
		inventory.WithMakerChecker(true),
	)
	invAdapter := procurement.NewInventoryAdapter(invSvc, invSvc)
	retRepo := newE2EReceiptRepo()
	recSvc := receipt.NewService(retRepo, e2ePOReceiptPort{}, e2eSupplierReader{}, e2eCatalog{}, e2eStorage{}, invAdapter, ledger, e2eAccountVerifier{})

	// Scenario 1: Direct Cash GRN -> Return CASH_REFUND (1129) -> Partial Refund -> Final Refund -> Void -> Re-refund
	bn := "B-E2E-1"
	exp := time.Now().UTC().AddDate(0, 0, 20).Format("2006-01-02")
	grnCash, err := recSvc.CreateDirectCashGRNDraft(ctx, receipt.CreateDirectCashGRNRequest{
		StorageID:          "gudang-utama",
		DeliveryNoteNumber: "NOTA-CASH-01",
		ReceivedDate:       "2026-12-20",
		CashCOACode:        "1112",
		Items: []receipt.DirectReceiptItemRequest{
			{ItemID: "1", ReceivedQty: decimal.NewFromInt(10), UnitPrice: decimal.NewFromInt(10000), BatchNumber: &bn, ExpiredDate: &exp},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateDirectCashGRNDraft failed: %v", err)
	}
	if _, err := recSvc.PostGRN(ctx, grnCash.ID, "e2e-grn-cash", "gudang"); err != nil {
		t.Fatalf("PostGRN cash failed: %v", err)
	}

	retCash, err := recSvc.CreateReturnDraft(ctx, receipt.CreateReturnRequest{
		SupplierID:     "sup-1",
		StorageID:      "gudang-utama",
		ReturnDate:     "2026-12-20",
		Reason:         "Kelebihan kirim",
		ResolutionType: receipt.ReturnResolutionCashRefund,
		Items: []receipt.ReturnItemRequest{
			{ItemID: "1", ReturnQty: decimal.NewFromInt(2), BatchNumber: bn, ExpiredDate: exp},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateReturnDraft CASH_REFUND failed: %v", err)
	}
	postedCashRet, err := recSvc.PostReturn(ctx, retCash.ID, "e2e-ret-cash", "gudang")
	if err != nil {
		t.Fatalf("PostReturn CASH_REFUND failed: %v", err)
	}
	// 1129 must have Debit 20,000
	if !ledger.bal("1129").Equal(decimal.NewFromInt(20000)) {
		t.Fatalf("expected 1129 balance 20000, got %s", ledger.bal("1129"))
	}

	// Partial 5000 + Final 15000
	ref1 := "TRF-E2E-1"
	if _, err := recSvc.RecordReturnRefund(ctx, postedCashRet.ID, receipt.RecordReturnRefundRequest{
		RefundDate: "2026-12-21", PaymentMethod: "BANK_TRANSFER", TreasuryCOACode: "1113", ReferenceNumber: &ref1, Amount: decimal.NewFromInt(5000), IdempotencyKey: "e2e-rrf-1",
	}, "finance"); err != nil {
		t.Fatalf("partial refund failed: %v", err)
	}
	rf2, err := recSvc.RecordReturnRefund(ctx, postedCashRet.ID, receipt.RecordReturnRefundRequest{
		RefundDate: "2026-12-21", PaymentMethod: "CASH", TreasuryCOACode: "1111", Amount: decimal.NewFromInt(15000), IdempotencyKey: "e2e-rrf-2",
	}, "finance")
	if err != nil {
		t.Fatalf("final refund failed: %v", err)
	}
	if !ledger.bal("1129").IsZero() {
		t.Fatalf("expected 1129 cleared (0), got %s", ledger.bal("1129"))
	}
	// Void rf2 -> 1129 back to 15000
	if _, err := recSvc.VoidReturnRefund(ctx, postedCashRet.ID, rf2.ID, receipt.VoidReturnRefundRequest{Reason: "Revisi bank", IdempotencyKey: "e2e-void-2"}, "manager"); err != nil {
		t.Fatalf("void refund failed: %v", err)
	}
	if !ledger.bal("1129").Equal(decimal.NewFromInt(15000)) {
		t.Fatalf("expected 1129 restored to 15000, got %s", ledger.bal("1129"))
	}
	// Re-refund 15000 -> 1129 back to 0
	ref2 := "TRF-E2E-2"
	if _, err := recSvc.RecordReturnRefund(ctx, postedCashRet.ID, receipt.RecordReturnRefundRequest{
		RefundDate: "2026-12-22", PaymentMethod: "BANK_TRANSFER", TreasuryCOACode: "1114", ReferenceNumber: &ref2, Amount: decimal.NewFromInt(15000), IdempotencyKey: "e2e-rrf-3",
	}, "finance"); err != nil {
		t.Fatalf("re-refund failed: %v", err)
	}
	if !ledger.bal("1129").IsZero() {
		t.Fatalf("expected 1129 cleared (0) after re-refund, got %s", ledger.bal("1129"))
	}

	// Scenario 2: Return REPLACEMENT (1139) -> Replacement GRN clears 1139 to 0
	retRep, err := recSvc.CreateReturnDraft(ctx, receipt.CreateReturnRequest{
		SupplierID:     "sup-1",
		StorageID:      "gudang-utama",
		ReturnDate:     "2026-12-21",
		Reason:         "Tukar guling ED dekat",
		ResolutionType: receipt.ReturnResolutionReplacement,
		Items: []receipt.ReturnItemRequest{
			{ItemID: "1", ReturnQty: decimal.NewFromInt(1), BatchNumber: bn, ExpiredDate: exp},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateReturnDraft REPLACEMENT failed: %v", err)
	}
	postedRep, err := recSvc.PostReturn(ctx, retRep.ID, "e2e-ret-rep", "gudang")
	if err != nil {
		t.Fatalf("PostReturn REPLACEMENT failed: %v", err)
	}
	if !ledger.bal("1139").Equal(decimal.NewFromInt(10000)) {
		t.Fatalf("expected 1139 balance 10000, got %s", ledger.bal("1139"))
	}
	newBN := "B-E2E-NEW"
	newExp := time.Now().UTC().AddDate(2, 0, 0).Format("2006-01-02")
	repGRN, err := recSvc.CreateReplacementGRNDraft(ctx, receipt.CreateReplacementGRNRequest{
		PurchaseReturnID:   postedRep.ID,
		StorageID:          "gudang-utama",
		DeliveryNoteNumber: "SJ-REP-01",
		ReceivedDate:       "2026-12-22",
		Items: []receipt.DirectReceiptItemRequest{
			{ItemID: "1", ReceivedQty: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(10000), BatchNumber: &newBN, ExpiredDate: &newExp},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateReplacementGRNDraft failed: %v", err)
	}
	if _, err := recSvc.PostGRN(ctx, repGRN.ID, "e2e-grn-rep", "gudang"); err != nil {
		t.Fatalf("PostGRN replacement failed: %v", err)
	}
	if !ledger.bal("1139").IsZero() {
		t.Fatalf("expected 1139 cleared (0), got %s", ledger.bal("1139"))
	}

	// Scenario 3: Inventory Opening Stock -> Near-Expiry Detection -> Opname -> Transfer Request
	opnInit, err := invSvc.CreateOpnameDraft(ctx, inventory.CreateOpnameRequest{
		OpnameType: inventory.OpnameTypeOpeningStock,
		StorageID:  "gudang-utama",
		OpnameDate: "2026-12-20",
		Reason:     "Saldo awal E2E",
		Items: []inventory.OpnameItemRequest{
			{ItemID: "1", BatchNumber: "B-INIT-E2E", ExpiredDate: newExp, PhysicalQty: decimal.NewFromInt(50), UnitHNA: decimal.NewFromInt(1200), UnitCost: decimal.NewFromInt(1000)},
		},
	}, "apoteker")
	if err != nil {
		t.Fatalf("CreateOpnameDraft opening failed: %v", err)
	}
	if _, err := invSvc.PostOpname(ctx, opnInit.ID, "e2e-opn-init", "apoteker"); err != nil {
		t.Fatalf("PostOpname opening failed: %v", err)
	}
	// Verify near-expiry picks up B-E2E-1 (20 days)
	if _, cnt, err := invSvc.ListExpiringBatches(ctx, inventory.ListExpiringBatchesParams{Days: 30, OnlyActive: true}); err != nil || cnt == 0 {
		t.Fatalf("expected near-expiry batch detected, cnt=%d err=%v", cnt, err)
	}
	// Opname deficit -5
	opnDef, err := invSvc.CreateOpnameDraft(ctx, inventory.CreateOpnameRequest{
		OpnameType: inventory.OpnameTypeStockOpname,
		StorageID:  "gudang-utama",
		OpnameDate: "2026-12-21",
		Reason:     "Selisih fisik E2E",
		Items: []inventory.OpnameItemRequest{
			{ItemID: "1", BatchNumber: "B-INIT-E2E", ExpiredDate: newExp, PhysicalQty: decimal.NewFromInt(45)},
		},
	}, "apoteker")
	if err != nil {
		t.Fatalf("CreateOpnameDraft deficit failed: %v", err)
	}
	if _, err := invSvc.PostOpname(ctx, opnDef.ID, "e2e-opn-def", "apoteker"); err != nil {
		t.Fatalf("PostOpname deficit failed: %v", err)
	}
	// Transfer request gudang-utama -> depo-rajal (maker != approver)
	tr, err := invSvc.CreateTransferRequest(ctx, inventory.CreateTransferRequestPayload{
		FromStorageID: "gudang-utama", ToStorageID: "depo-rajal", RequestDate: "2026-12-22",
		Items: []inventory.TransferRequestItemInput{{ItemID: "1", RequestedQty: decimal.NewFromInt(15)}},
	}, "staf-rajal")
	if err != nil {
		t.Fatalf("CreateTransferRequest failed: %v", err)
	}
	tr, _ = invSvc.SubmitTransferRequest(ctx, tr.ID, "staf-rajal")
	if _, err := invSvc.ApproveTransferRequest(ctx, tr.ID, inventory.ApproveTransferRequestPayload{}, "kepala-gudang"); err != nil {
		t.Fatalf("ApproveTransferRequest failed: %v", err)
	}
	if _, err := invSvc.FulfillTransferRequest(ctx, tr.ID, "e2e-trf-1", "kepala-gudang"); err != nil {
		t.Fatalf("FulfillTransferRequest failed: %v", err)
	}

	// Global Trial Balance check: sum(Debit - Credit) MUST equal 0.00!
	if !ledger.totalNet().IsZero() {
		t.Fatalf("trial balance not zero! net=%s balances=%v", ledger.totalNet(), ledger.balance)
	}
}
