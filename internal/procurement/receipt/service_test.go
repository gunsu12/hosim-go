package receipt

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
	"uuid"

	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/purchaseorder"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

type fakeReceiptRepo struct {
	grns     map[string]*GoodsReceipt
	grnItems map[string]*GoodsReceiptItem
	returns  map[string]*PurchaseReturn
	retItems map[string]*PurchaseReturnItem
	refunds  map[string]*PurchaseReturnRefund
	seq      int
}

func newFakeReceiptRepo() *fakeReceiptRepo {
	return &fakeReceiptRepo{
		grns:     make(map[string]*GoodsReceipt),
		grnItems: make(map[string]*GoodsReceiptItem),
		returns:  make(map[string]*PurchaseReturn),
		retItems: make(map[string]*PurchaseReturnItem),
		refunds:  make(map[string]*PurchaseReturnRefund),
	}
}

func (f *fakeReceiptRepo) NextGRNNumber(_ context.Context, date time.Time) (string, error) {
	f.seq++
	return fmt.Sprintf("GRN/%s/%05d", date.Format("200601"), f.seq), nil
}

func (f *fakeReceiptRepo) CreateGRN(_ context.Context, grn *GoodsReceipt) error {
	if grn.ID == "" {
		grn.ID = uuid.NewV7().String()
	}
	for i := range grn.Items {
		if grn.Items[i].ID == "" {
			grn.Items[i].ID = uuid.NewV7().String()
		}
		grn.Items[i].GoodsReceiptID = grn.ID
		it := grn.Items[i]
		f.grnItems[it.ID] = &it
	}
	cp := *grn
	f.grns[grn.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) FindGRNByID(_ context.Context, id string) (*GoodsReceipt, error) {
	g, ok := f.grns[id]
	if !ok {
		return nil, ErrGRNNotFound
	}
	cp := *g
	var items []GoodsReceiptItem
	for _, it := range f.grnItems {
		if it.GoodsReceiptID == id {
			items = append(items, *it)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	cp.Items = items
	return &cp, nil
}

func (f *fakeReceiptRepo) FindGRNByIDForUpdate(ctx context.Context, id string) (*GoodsReceipt, error) {
	return f.FindGRNByID(ctx, id)
}

func (f *fakeReceiptRepo) FindGRNByIdempotencyKey(ctx context.Context, key string) (*GoodsReceipt, error) {
	for _, g := range f.grns {
		if g.IdempotencyKey != nil && *g.IdempotencyKey == key {
			return f.FindGRNByID(ctx, g.ID)
		}
	}
	return nil, ErrGRNNotFound
}

func (f *fakeReceiptRepo) ListGRNs(_ context.Context, _ ListParams) ([]GoodsReceipt, int64, error) {
	return nil, 0, nil
}

func (f *fakeReceiptRepo) UpdateGRNDraft(_ context.Context, grn *GoodsReceipt) error {
	existing, ok := f.grns[grn.ID]
	if !ok || existing.Status != DocStatusDraft {
		return ErrGRNInvalidTransition
	}
	for id, it := range f.grnItems {
		if it.GoodsReceiptID == grn.ID {
			delete(f.grnItems, id)
		}
	}
	for i := range grn.Items {
		if grn.Items[i].ID == "" {
			grn.Items[i].ID = uuid.NewV7().String()
		}
		grn.Items[i].GoodsReceiptID = grn.ID
		it := grn.Items[i]
		f.grnItems[it.ID] = &it
	}
	cp := *grn
	f.grns[grn.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) UpdateGRNPosted(_ context.Context, grn *GoodsReceipt) error {
	for i := range grn.Items {
		it := grn.Items[i]
		f.grnItems[it.ID] = &it
	}
	cp := *grn
	f.grns[grn.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) UpdateGRNStatus(_ context.Context, grn *GoodsReceipt) error {
	cp := *grn
	f.grns[grn.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) FindGRNItemByID(_ context.Context, id string) (*GoodsReceiptItem, error) {
	it, ok := f.grnItems[id]
	if !ok {
		return nil, ErrGRNItemNotFound
	}
	cp := *it
	return &cp, nil
}

func (f *fakeReceiptRepo) FindGRNItemByIDForUpdate(ctx context.Context, id string) (*GoodsReceiptItem, error) {
	return f.FindGRNItemByID(ctx, id)
}

func (f *fakeReceiptRepo) UpdateGRNItemInvoicedQty(_ context.Context, item *GoodsReceiptItem) error {
	cp := *item
	f.grnItems[item.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) UpdateGRNItemReturnedQty(_ context.Context, item *GoodsReceiptItem) error {
	cp := *item
	f.grnItems[item.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) NextReturnNumber(_ context.Context, date time.Time) (string, error) {
	f.seq++
	return fmt.Sprintf("RET/%s/%05d", date.Format("200601"), f.seq), nil
}

func (f *fakeReceiptRepo) CreateReturn(_ context.Context, ret *PurchaseReturn) error {
	if ret.ID == "" {
		ret.ID = uuid.NewV7().String()
	}
	for i := range ret.Items {
		if ret.Items[i].ID == "" {
			ret.Items[i].ID = uuid.NewV7().String()
		}
		ret.Items[i].PurchaseReturnID = ret.ID
		it := ret.Items[i]
		f.retItems[it.ID] = &it
	}
	cp := *ret
	f.returns[ret.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) FindReturnByID(_ context.Context, id string) (*PurchaseReturn, error) {
	r, ok := f.returns[id]
	if !ok {
		return nil, ErrReturnNotFound
	}
	cp := *r
	var items []PurchaseReturnItem
	for _, it := range f.retItems {
		if it.PurchaseReturnID == id {
			items = append(items, *it)
		}
	}
	cp.Items = items
	var refunds []PurchaseReturnRefund
	for _, rf := range f.refunds {
		if rf.PurchaseReturnID == id {
			refunds = append(refunds, *rf)
		}
	}
	cp.Refunds = refunds
	return &cp, nil
}

func (f *fakeReceiptRepo) FindReturnByIDForUpdate(ctx context.Context, id string) (*PurchaseReturn, error) {
	return f.FindReturnByID(ctx, id)
}

func (f *fakeReceiptRepo) FindReturnByIdempotencyKey(ctx context.Context, key string) (*PurchaseReturn, error) {
	for _, r := range f.returns {
		if r.IdempotencyKey != nil && *r.IdempotencyKey == key {
			return f.FindReturnByID(ctx, r.ID)
		}
	}
	return nil, ErrReturnNotFound
}

func (f *fakeReceiptRepo) ListReturns(_ context.Context, _ ListParams) ([]PurchaseReturn, int64, error) {
	return nil, 0, nil
}

func (f *fakeReceiptRepo) UpdateReturnDraft(_ context.Context, ret *PurchaseReturn) error {
	existing, ok := f.returns[ret.ID]
	if !ok || existing.Status != DocStatusDraft {
		return ErrReturnInvalidTransition
	}
	for id, it := range f.retItems {
		if it.PurchaseReturnID == ret.ID {
			delete(f.retItems, id)
		}
	}
	for i := range ret.Items {
		if ret.Items[i].ID == "" {
			ret.Items[i].ID = uuid.NewV7().String()
		}
		ret.Items[i].PurchaseReturnID = ret.ID
		it := ret.Items[i]
		f.retItems[it.ID] = &it
	}
	cp := *ret
	f.returns[ret.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) UpdateReturnPosted(_ context.Context, ret *PurchaseReturn) error {
	for i := range ret.Items {
		it := ret.Items[i]
		f.retItems[it.ID] = &it
	}
	cp := *ret
	f.returns[ret.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) UpdateReturnStatus(_ context.Context, ret *PurchaseReturn) error {
	cp := *ret
	f.returns[ret.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) UpdateReturnCreditApplication(_ context.Context, ret *PurchaseReturn) error {
	cp := *ret
	f.returns[ret.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) UpdateReturnReplacementProgress(_ context.Context, ret *PurchaseReturn) error {
	cp := *ret
	f.returns[ret.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) UpdateReturnCreditNoteMeta(_ context.Context, ret *PurchaseReturn) error {
	cp := *ret
	f.returns[ret.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) UpdateReturnRefundProgress(_ context.Context, ret *PurchaseReturn) error {
	cp := *ret
	f.returns[ret.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) NextRefundNumber(_ context.Context, date time.Time) (string, error) {
	f.seq++
	return fmt.Sprintf("RRF/%s/%05d", date.Format("200601"), f.seq), nil
}

func (f *fakeReceiptRepo) CreateReturnRefund(_ context.Context, rf *PurchaseReturnRefund) error {
	if rf.ID == "" {
		rf.ID = uuid.NewV7().String()
	}
	cp := *rf
	f.refunds[rf.ID] = &cp
	return nil
}

func (f *fakeReceiptRepo) UpdateReturnRefundJournal(_ context.Context, rf *PurchaseReturnRefund) error {
	existing, ok := f.refunds[rf.ID]
	if !ok {
		return ErrRefundNotFound
	}
	existing.JournalEntryID = rf.JournalEntryID
	return nil
}

func (f *fakeReceiptRepo) FindReturnRefundByIDForUpdate(_ context.Context, id string) (*PurchaseReturnRefund, error) {
	rf, ok := f.refunds[id]
	if !ok {
		return nil, ErrRefundNotFound
	}
	cp := *rf
	return &cp, nil
}

func (f *fakeReceiptRepo) FindReturnRefundByIdempotencyKey(_ context.Context, key string) (*PurchaseReturnRefund, error) {
	for _, rf := range f.refunds {
		if rf.IdempotencyKey != nil && *rf.IdempotencyKey == key {
			cp := *rf
			return &cp, nil
		}
	}
	return nil, ErrRefundNotFound
}

func (f *fakeReceiptRepo) FindReturnRefundByVoidIdempotencyKey(_ context.Context, key string) (*PurchaseReturnRefund, error) {
	for _, rf := range f.refunds {
		if rf.VoidIdempotencyKey != nil && *rf.VoidIdempotencyKey == key {
			cp := *rf
			return &cp, nil
		}
	}
	return nil, ErrRefundNotFound
}

func (f *fakeReceiptRepo) UpdateReturnRefundVoided(_ context.Context, rf *PurchaseReturnRefund) error {
	existing, ok := f.refunds[rf.ID]
	if !ok || existing.Status != RefundStatusPosted {
		return ErrRefundInvalidTransition
	}
	cp := *rf
	f.refunds[rf.ID] = &cp
	return nil
}

type fakePOPort struct {
	order       *purchaseorder.OrderForReceipt
	returnCalls []purchaseorder.ReturnLineAllocation
}

func (f *fakePOPort) GetOrderForReceipt(_ context.Context, _ string) (*purchaseorder.OrderForReceipt, error) {
	return f.order, nil
}

func (f *fakePOPort) ApplyReceiptQuantities(_ context.Context, cmd purchaseorder.ApplyReceiptCommand) (*purchaseorder.OrderAfterReceipt, error) {
	return &purchaseorder.OrderAfterReceipt{POID: cmd.POID, PONumber: f.order.PONumber, NewState: purchaseorder.POStatusReceived}, nil
}

func (f *fakePOPort) ApplyReturnQuantities(_ context.Context, lines []purchaseorder.ReturnLineAllocation, _ string) error {
	f.returnCalls = append(f.returnCalls, lines...)
	return nil
}

type fakeSupplierReader struct{}

func (fakeSupplierReader) GetSupplierInfo(_ context.Context, id string) (*supplier.SupplierSummary, error) {
	return &supplier.SupplierSummary{ID: id, IsActive: true, PayableCOACode: "2110"}, nil
}

type fakeCatalogReader struct {
	items map[string]*procurement.CatalogItemInfo
}

func (f *fakeCatalogReader) GetPurchasableItem(_ context.Context, id string) (*procurement.CatalogItemInfo, error) {
	return f.items[id], nil
}

type fakeStorageReader struct{}

func (fakeStorageReader) GetStorageInfo(_ context.Context, id string) (*procurement.StorageInfo, error) {
	return &procurement.StorageInfo{ID: id, Type: enums.StorageTypeCentral, IsActive: true}, nil
}

type fakeInvPort struct {
	receivedCount int
	returnedCount int
}

func (f *fakeInvPort) ReceivePurchase(_ context.Context, input procurement.StockReceiptInput) (*procurement.StockReceiptOutput, error) {
	f.receivedCount++
	lines := make([]procurement.StockReceiptLineOutput, len(input.Items))
	for i, it := range input.Items {
		lines[i] = procurement.StockReceiptLineOutput{
			ItemID:          it.ItemID,
			StockBalanceID:  "bal-1",
			StockBatchID:    "batch-1",
			StockMovementID: "mov-in-1",
			QuantityAdded:   it.Quantity,
			BalanceAfter:    it.Quantity,
		}
	}
	return &procurement.StockReceiptOutput{StorageID: input.StorageID, ReferenceID: input.ReferenceID, Lines: lines}, nil
}

func (f *fakeInvPort) ReturnPurchase(_ context.Context, input procurement.StockReturnInput) (*procurement.StockReturnOutput, error) {
	f.returnedCount++
	lines := make([]procurement.StockReturnLineOutput, len(input.Items))
	for i, it := range input.Items {
		lines[i] = procurement.StockReturnLineOutput{
			ItemID:            it.ItemID,
			StockBalanceID:    "bal-1",
			StockBatchID:      "batch-1",
			StockMovementID:   "mov-out-1",
			QuantityDeducted:  it.Quantity,
			UnitPurchasePrice: decimal.RequireFromString("1000.00"),
		}
	}
	return &procurement.StockReturnOutput{StorageID: input.StorageID, ReferenceID: input.ReferenceID, Lines: lines}, nil
}

func (f *fakeInvPort) ListLowStock(_ context.Context, _ procurement.LowStockFilter) ([]procurement.LowStockSnapshot, int64, error) {
	return nil, 0, nil
}
func (f *fakeInvPort) GetStockIntelligence(_ context.Context, _ string, _ []string, _ int) (map[string]procurement.StockIntelligenceSnapshot, error) {
	return map[string]procurement.StockIntelligenceSnapshot{}, nil
}
func (f *fakeInvPort) ListBalancesForReplenishment(_ context.Context, _ procurement.ReplenishmentFilter) ([]procurement.LowStockSnapshot, error) {
	return nil, nil
}

type fakeJournalPort struct {
	lastInput *procurement.ProcurementJournalInput
}

func (f *fakeJournalPort) PostProcurementJournal(_ context.Context, input procurement.ProcurementJournalInput) (*procurement.ProcurementJournalOutput, error) {
	debitSum := decimal.Zero
	creditSum := decimal.Zero
	for _, l := range input.Lines {
		if l.EntryPosition == procurement.JournalEntryPositionDebit {
			debitSum = debitSum.Add(l.Amount)
		} else {
			creditSum = creditSum.Add(l.Amount)
		}
	}
	if !debitSum.Equal(creditSum) {
		return nil, fmt.Errorf("unbalanced journal: debit=%s credit=%s", debitSum, creditSum)
	}
	f.lastInput = &input
	return &procurement.ProcurementJournalOutput{JournalEntryID: "jv-1", EntryNumber: "PRC/202612/00001"}, nil
}

func (f *fakeJournalPort) ReverseProcurementJournal(_ context.Context, journalEntryID, _ string, _ string) (*procurement.ProcurementJournalOutput, error) {
	return &procurement.ProcurementJournalOutput{JournalEntryID: "rev-" + journalEntryID, EntryNumber: "REV/202612/00001"}, nil
}

type fakeAccountVerifier struct{}

func (fakeAccountVerifier) ResolvePostableAccountByCode(_ context.Context, code string) (*procurement.COAAccountInfo, error) {
	accType := enums.AccountTypeAsset
	isTreasury := strings.HasPrefix(code, "111")
	if strings.HasPrefix(code, "2") {
		accType = enums.AccountTypeLiability
	} else if strings.HasPrefix(code, "4") {
		accType = enums.AccountTypeRevenue
	} else if strings.HasPrefix(code, "5") {
		accType = enums.AccountTypeExpense
	}
	return &procurement.COAAccountInfo{ID: "acc-" + code, Code: code, Name: "Akun " + code, AccountType: accType, IsActive: true, IsPostable: true, IsTreasuryAccount: isTreasury}, nil
}

func strPtr(s string) *string { return &s }

func TestGRN_PostStockAndAssetWithBalancedJournal(t *testing.T) {
	repo := newFakeReceiptRepo()
	invPort := &fakeInvPort{}
	journalPort := &fakeJournalPort{}

	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"obat-1": {
				ItemID:   "obat-1",
				Code:     "OBT01",
				ItemType: enums.ItemTypeMedication,
				IsActive: true,
				Units:    []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), IsPurchaseUnit: true}},
				ProductLineCOA: &procurement.CatalogProductLineCOA{
					InventoryCOACode:   strPtr("1141"),
					PurchaseTaxCOACode: strPtr("1151"),
				},
			},
			"asset-1": {
				ItemID:   "asset-1",
				Code:     "AST01",
				ItemType: enums.ItemTypeAsset,
				IsActive: true,
				Units:    []procurement.CatalogUnitInfo{{UnitID: "u-unit", UnitName: "Unit", ConversionFactor: decimal.NewFromInt(1), IsBaseUnit: true}},
				ProductLineCOA: &procurement.CatalogProductLineCOA{
					AssetCOACode:       strPtr("1210"),
					PurchaseTaxCOACode: strPtr("1151"),
				},
			},
		},
	}

	poPort := &fakePOPort{
		order: &purchaseorder.OrderForReceipt{
			POID:             "po-1",
			PONumber:         "PO/202612/00001",
			SupplierID:       "sup-1",
			TargetStorageID:  strPtr("gudang-1"),
			IsTaxCapitalized: false,
			Status:           purchaseorder.POStatusIssued,
			Items: []purchaseorder.OrderItemForReceipt{
				{
					POItemID:         "poi-1",
					ItemID:           "obat-1",
					UnitID:           "u-box",
					UnitName:         "Box",
					ConversionFactor: decimal.NewFromInt(10),
					OrderedQty:       decimal.NewFromInt(5),
					RemainingQty:     decimal.NewFromInt(5),
					UnitHNA:          decimal.NewFromInt(12000),
					UnitPrice:        decimal.NewFromInt(10000),
					TaxPercent:       decimal.NewFromInt(11),
				},
				{
					POItemID:         "poi-2",
					ItemID:           "asset-1",
					UnitID:           "u-unit",
					UnitName:         "Unit",
					ConversionFactor: decimal.NewFromInt(1),
					OrderedQty:       decimal.NewFromInt(1),
					RemainingQty:     decimal.NewFromInt(1),
					UnitPrice:        decimal.NewFromInt(500000),
					TaxPercent:       decimal.NewFromInt(11),
				},
			},
		},
	}

	svc := NewService(repo, poPort, fakeSupplierReader{}, cat, fakeStorageReader{}, invPort, journalPort, fakeAccountVerifier{})
	ctx := context.Background()

	grn, err := svc.CreateGRNDraft(ctx, CreateGRNRequest{
		PurchaseOrderID:    "po-1",
		DeliveryNoteNumber: "SJ-001",
		ReceivedDate:       "2026-12-12",
		Items: []GRNItemRequest{
			{
				POItemID:    "poi-1",
				ReceivedQty: decimal.NewFromInt(5),
				BatchNumber: strPtr("B2026"),
				ExpiredDate: strPtr("2028-12-31"),
			},
			{
				POItemID:     "poi-2",
				ReceivedQty:  decimal.NewFromInt(1),
				SerialNumber: strPtr("SN-USG-99"),
			},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateGRNDraft failed: %v", err)
	}

	posted, err := svc.PostGRN(ctx, grn.ID, "grn-idem-1", "gudang")
	if err != nil {
		t.Fatalf("PostGRN failed: %v", err)
	}
	if posted.Status != DocStatusPosted || posted.JournalEntryID == nil {
		t.Fatalf("expected POSTED GRN with journal, got %+v", posted)
	}
	// Inventory hanya boleh dipanggil 1x dengan 1 baris stok (obat-1), BUKAN asset-1!
	if invPort.receivedCount != 1 {
		t.Fatalf("expected 1 inventory ReceivePurchase call, got %d", invPort.receivedCount)
	}
	byItem := make(map[string]GRNItemResponse, len(posted.Items))
	for _, it := range posted.Items {
		byItem[it.ItemID] = it
	}
	if byItem["obat-1"].StockBatchID == nil || byItem["asset-1"].StockBatchID != nil {
		t.Fatalf("expected stock batch only on medication item, got %+v", posted.Items)
	}

	// Retry idempoten tidak boleh memanggil inventory ulang
	retry, err := svc.PostGRN(ctx, grn.ID, "grn-idem-1", "gudang")
	if err != nil || retry.Status != DocStatusPosted || invPort.receivedCount != 1 {
		t.Fatalf("expected idempotent retry without duplicate stock call, got err=%v count=%d", err, invPort.receivedCount)
	}

	// Uji Purchase Return
	ret, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:     "sup-1",
		GoodsReceiptID: &grn.ID,
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-12",
		Reason:         "Kemasan bocor",
		Items: []ReturnItemRequest{
			{
				ItemID:      "obat-1",
				ReturnQty:   decimal.NewFromInt(1),
				BatchNumber: "B2026",
				ExpiredDate: "2028-12-31",
			},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateReturnDraft failed: %v", err)
	}
	postedRet, err := svc.PostReturn(ctx, ret.ID, "ret-idem-1", "gudang")
	if err != nil {
		t.Fatalf("PostReturn failed: %v", err)
	}
	// 1 box = 10 base unit * HPP 1000.00 = 10000.00
	if !postedRet.TotalAmount.Equal(decimal.RequireFromString("10000.00")) || invPort.returnedCount != 1 {
		t.Fatalf("unexpected return total/count: total=%s count=%d", postedRet.TotalAmount, invPort.returnedCount)
	}
}

func TestGRN_FlatDiscountProRataDupOverReceiveAndReturnGRNValidation(t *testing.T) {
	repo := newFakeReceiptRepo()
	invPort := &fakeInvPort{}
	journalPort := &fakeJournalPort{}

	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"obat-1": {
				ItemID:   "obat-1",
				Code:     "OBT01",
				ItemType: enums.ItemTypeMedication,
				IsActive: true,
				Units:    []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), IsPurchaseUnit: true}},
				ProductLineCOA: &procurement.CatalogProductLineCOA{
					InventoryCOACode:   strPtr("1141"),
					PurchaseTaxCOACode: strPtr("1151"),
				},
			},
		},
	}

	poPort := &fakePOPort{
		order: &purchaseorder.OrderForReceipt{
			POID:       "po-2",
			PONumber:   "PO/202612/00002",
			SupplierID: "sup-1",
			Status:     purchaseorder.POStatusIssued,
			Items: []purchaseorder.OrderItemForReceipt{
				{
					POItemID:         "poi-1",
					ItemID:           "obat-1",
					UnitID:           "u-box",
					UnitName:         "Box",
					ConversionFactor: decimal.NewFromInt(10),
					OrderedQty:       decimal.NewFromInt(10),
					RemainingQty:     decimal.NewFromInt(10),
					UnitPrice:        decimal.NewFromInt(1000),
					DiscountAmount:   decimal.NewFromInt(500),
				},
			},
		},
	}

	svc := NewService(repo, poPort, fakeSupplierReader{}, cat, fakeStorageReader{}, invPort, journalPort, fakeAccountVerifier{})
	ctx := context.Background()

	// 1. Duplikat po_item_id yang totalnya melebihi remaining_qty wajib ditolak
	_, err := svc.CreateGRNDraft(ctx, CreateGRNRequest{
		PurchaseOrderID:    "po-2",
		StorageID:          strPtr("gudang-1"),
		DeliveryNoteNumber: "SJ-DUP",
		ReceivedDate:       "2026-12-12",
		Items: []GRNItemRequest{
			{POItemID: "poi-1", ReceivedQty: decimal.NewFromInt(6), BatchNumber: strPtr("B1"), ExpiredDate: strPtr("2028-12-31")},
			{POItemID: "poi-1", ReceivedQty: decimal.NewFromInt(6), BatchNumber: strPtr("B2"), ExpiredDate: strPtr("2028-12-31")},
		},
	}, "gudang")
	if !errors.Is(err, purchaseorder.ErrPOOverReceive) {
		t.Fatalf("expected ErrPOOverReceive on summed duplicate lines, got %v", err)
	}

	// 2. Pro-rata flat PO discount: terima 4 dari 10 -> diskon 4/10 * 500 = 200
	grn, err := svc.CreateGRNDraft(ctx, CreateGRNRequest{
		PurchaseOrderID:    "po-2",
		StorageID:          strPtr("gudang-1"),
		DeliveryNoteNumber: "SJ-FLAT",
		ReceivedDate:       "2026-12-12",
		Items: []GRNItemRequest{
			{POItemID: "poi-1", ReceivedQty: decimal.NewFromInt(4), BatchNumber: strPtr("B1"), ExpiredDate: strPtr("2028-12-31")},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateGRNDraft flat discount failed: %v", err)
	}
	if !grn.DiscountAmount.Equal(decimal.RequireFromString("200.00")) {
		t.Fatalf("expected pro-rata flat discount 200.00, got %s", grn.DiscountAmount)
	}
	if _, err := svc.PostGRN(ctx, grn.ID, "grn-flat-1", "gudang"); err != nil {
		t.Fatalf("PostGRN failed: %v", err)
	}

	// 3. Return dengan supplier berbeda dari GRN referensi ditolak
	_, err = svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:     "sup-lain",
		GoodsReceiptID: &grn.ID,
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-12",
		Reason:         "Salah pemasok",
		Items: []ReturnItemRequest{
			{GRNItemID: &grn.Items[0].ID, ItemID: "obat-1", ReturnQty: decimal.NewFromInt(1), BatchNumber: "B1", ExpiredDate: "2028-12-31"},
		},
	}, "gudang")
	if !errors.Is(err, ErrReturnGRNInvalid) {
		t.Fatalf("expected ErrReturnGRNInvalid for supplier mismatch, got %v", err)
	}

	// 4. Return valid terhubung grn_item_id memanggil ApplyReturnQuantities saat PostReturn
	ret, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:     "sup-1",
		GoodsReceiptID: &grn.ID,
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-12",
		Reason:         "Rusak",
		Items: []ReturnItemRequest{
			{GRNItemID: &grn.Items[0].ID, ItemID: "obat-1", ReturnQty: decimal.NewFromInt(2), BatchNumber: "B1", ExpiredDate: "2028-12-31"},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateReturnDraft valid failed: %v", err)
	}
	if _, err := svc.PostReturn(ctx, ret.ID, "ret-flat-1", "gudang"); err != nil {
		t.Fatalf("PostReturn failed: %v", err)
	}
	if len(poPort.returnCalls) != 1 || !poPort.returnCalls[0].ReturnedQty.Equal(decimal.NewFromInt(2)) {
		t.Fatalf("expected PO ApplyReturnQuantities call with qty 2, got %+v", poPort.returnCalls)
	}
}

func TestGRN_BonusHPPZeroDirectCashAndDonationModes(t *testing.T) {
	repo := newFakeReceiptRepo()
	invPort := &fakeInvPort{}
	journalPort := &fakeJournalPort{}

	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"obat-1": {
				ItemID:   "obat-1",
				Code:     "OBT01",
				ItemType: enums.ItemTypeMedication,
				IsActive: true,
				Units:    []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), IsPurchaseUnit: true}},
				ProductLineCOA: &procurement.CatalogProductLineCOA{
					InventoryCOACode:   strPtr("1141"),
					PurchaseTaxCOACode: strPtr("1151"),
				},
			},
		},
	}

	poPort := &fakePOPort{
		order: &purchaseorder.OrderForReceipt{
			POID:            "po-bonus",
			PONumber:        "PO/202612/00099",
			SupplierID:      "sup-1",
			TargetStorageID: strPtr("gudang-1"),
			Status:          purchaseorder.POStatusIssued,
			Items: []purchaseorder.OrderItemForReceipt{
				{
					POItemID:         "poi-bonus",
					ItemID:           "obat-1",
					UnitID:           "u-box",
					UnitName:         "Box",
					ConversionFactor: decimal.NewFromInt(10),
					OrderedQty:       decimal.NewFromInt(2),
					RemainingQty:     decimal.NewFromInt(2),
					IsBonus:          true,
					UnitPrice:        decimal.NewFromInt(50000),
				},
			},
		},
	}

	svc := NewService(repo, poPort, fakeSupplierReader{}, cat, fakeStorageReader{}, invPort, journalPort, fakeAccountVerifier{})
	ctx := context.Background()

	// 1. Bonus item GRN -> base_hpp = 0, batch ends with -BONUS, no journal posted for value 0
	bonusGRN, err := svc.CreateGRNDraft(ctx, CreateGRNRequest{
		PurchaseOrderID:    "po-bonus",
		DeliveryNoteNumber: "SJ-BONUS",
		ReceivedDate:       "2026-12-15",
		Items: []GRNItemRequest{
			{POItemID: "poi-bonus", ReceivedQty: decimal.NewFromInt(2), BatchNumber: strPtr("B100"), ExpiredDate: strPtr("2028-12-31")},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateGRNDraft bonus failed: %v", err)
	}
	if !bonusGRN.Items[0].IsBonus || !bonusGRN.Items[0].BaseHPP.IsZero() || !bonusGRN.TotalAmount.IsZero() {
		t.Fatalf("expected HPP=0 & Total=0 on bonus GRN, got %+v", bonusGRN)
	}
	postedBonus, err := svc.PostGRN(ctx, bonusGRN.ID, "bonus-idem-1", "gudang")
	if err != nil {
		t.Fatalf("PostGRN bonus failed: %v", err)
	}
	if postedBonus.JournalEntryID != nil {
		t.Fatalf("expected nil journal entry for 0-value bonus GRN")
	}

	// 2. Direct Cash Purchase -> posts Kas (1112) balanced journal + rejected from 3-way match
	cashGRN, err := svc.CreateDirectCashGRNDraft(ctx, CreateDirectCashGRNRequest{
		StorageID:            "gudang-1",
		DeliveryNoteNumber:   "NOTA-CASH-01",
		ReceivedDate:         "2026-12-15",
		AdditionalCostAmount: decimal.NewFromInt(5000),
		Items: []DirectReceiptItemRequest{
			{ItemID: "obat-1", ReceivedQty: decimal.NewFromInt(2), UnitPrice: decimal.NewFromInt(10000), BatchNumber: strPtr("C01"), ExpiredDate: strPtr("2028-12-31")},
		},
	}, "kasir")
	if err != nil {
		t.Fatalf("CreateDirectCashGRNDraft failed: %v", err)
	}
	postedCash, err := svc.PostGRN(ctx, cashGRN.ID, "cash-idem-1", "gudang")
	if err != nil || postedCash.JournalEntryID == nil {
		t.Fatalf("PostGRN direct cash failed: err=%v, res=%+v", err, postedCash)
	}
	if _, err := svc.GetGRNItemForMatch(ctx, postedCash.Items[0].ID); !errors.Is(err, ErrGRNNotMatchableForInvoice) {
		t.Fatalf("expected ErrGRNNotMatchableForInvoice on direct cash GRN, got %v", err)
	}

	// 3. Donation GRN with fair value > 0 -> posts balanced journal vs 4301
	journalPort.lastInput = nil
	donValGRN, err := svc.CreateDonationGRNDraft(ctx, CreateDonationGRNRequest{
		DonorName:          "Kemenkes RI",
		StorageID:          "gudang-1",
		DeliveryNoteNumber: "BAST-HIBAH-01",
		ReceivedDate:       "2026-12-15",
		Items: []DirectReceiptItemRequest{
			{ItemID: "obat-1", ReceivedQty: decimal.NewFromInt(5), UnitPrice: decimal.NewFromInt(10000), BatchNumber: strPtr("HIB-01"), ExpiredDate: strPtr("2028-12-31")},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateDonationGRNDraft failed: %v", err)
	}
	postedDon, err := svc.PostGRN(ctx, donValGRN.ID, "don-val-idem-1", "gudang")
	if err != nil || postedDon.JournalEntryID == nil || journalPort.lastInput == nil {
		t.Fatalf("expected journal posted for donation with fair value > 0")
	}

	// 4. Donation GRN with fair value == 0 -> stock enters at HPP 0, NO journal posted
	journalPort.lastInput = nil
	donZeroGRN, err := svc.CreateDonationGRNDraft(ctx, CreateDonationGRNRequest{
		DonorName:          "Dinkes Provinsi",
		StorageID:          "gudang-1",
		DeliveryNoteNumber: "BAST-HIBAH-02",
		ReceivedDate:       "2026-12-15",
		Items: []DirectReceiptItemRequest{
			{ItemID: "obat-1", ReceivedQty: decimal.NewFromInt(3), UnitPrice: decimal.Zero, BatchNumber: strPtr("HIB-02"), ExpiredDate: strPtr("2028-12-31")},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateDonationGRNDraft zero failed: %v", err)
	}
	postedZeroDon, err := svc.PostGRN(ctx, donZeroGRN.ID, "don-zero-idem-1", "gudang")
	if err != nil || postedZeroDon.JournalEntryID != nil || journalPort.lastInput != nil {
		t.Fatalf("expected NO journal posted for 0-value donation, got err=%v journal=%+v", err, postedZeroDon.JournalEntryID)
	}
}

func TestGRN_UpdateDraftAndRejectNonDraft(t *testing.T) {
	repo := newFakeReceiptRepo()
	invPort := &fakeInvPort{}
	journalPort := &fakeJournalPort{}
	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"obat-1": {
				ItemID:   "obat-1",
				Code:     "OBT01",
				ItemType: enums.ItemTypeMedication,
				IsActive: true,
				ProductLineCOA: &procurement.CatalogProductLineCOA{
					InventoryCOACode:   strPtr("1141"),
					PurchaseTaxCOACode: strPtr("1151"),
				},
			},
		},
	}
	poPort := &fakePOPort{
		order: &purchaseorder.OrderForReceipt{
			POID:             "po-1",
			PONumber:         "PO/202612/00001",
			SupplierID:       "sup-1",
			Status:           purchaseorder.POStatusIssued,
			TargetStorageID:  strPtr("gudang-1"),
			IsTaxCapitalized: false,
			Items: []purchaseorder.OrderItemForReceipt{
				{
					POItemID:         "poi-1",
					ItemID:           "obat-1",
					UnitID:           "u-box",
					UnitName:         "Box",
					ConversionFactor: decimal.NewFromInt(100),
					OrderedQty:       decimal.NewFromInt(10),
					RemainingQty:     decimal.NewFromInt(10),
					UnitHNA:          decimal.NewFromInt(50000),
					UnitPrice:        decimal.NewFromInt(50000),
					TaxPercent:       decimal.NewFromInt(11),
				},
			},
		},
	}

	svc := NewService(repo, poPort, fakeSupplierReader{}, cat, fakeStorageReader{}, invPort, journalPort, fakeAccountVerifier{})
	ctx := context.Background()

	// 1. Create draft with wrong GR-IR COA (2110)
	draft, err := svc.CreateGRNDraft(ctx, CreateGRNRequest{
		PurchaseOrderID:    "po-1",
		DeliveryNoteNumber: "SJ-OLD-001",
		ReceivedDate:       "2026-12-20",
		GRIRCOACode:        "2110",
		Items: []GRNItemRequest{
			{POItemID: "poi-1", ReceivedQty: decimal.NewFromInt(5), BatchNumber: strPtr("B-OLD"), ExpiredDate: strPtr("2028-01-01")},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateGRNDraft failed: %v", err)
	}
	if draft.GRIRCOACode != "2110" {
		t.Fatalf("expected initial GRIRCOACode 2110, got %s", draft.GRIRCOACode)
	}

	// 2. Reject update with non-LIABILITY COA (1112 = ASSET)
	if _, err := svc.UpdateGRNDraft(ctx, draft.ID, UpdateGRNRequest{
		DeliveryNoteNumber: "SJ-NEW-001",
		ReceivedDate:       "2026-12-21",
		GRIRCOACode:        "1112",
		Items: []GRNItemRequest{
			{POItemID: "poi-1", ReceivedQty: decimal.NewFromInt(6), BatchNumber: strPtr("B-NEW"), ExpiredDate: strPtr("2028-06-01")},
		},
	}, "gudang"); !errors.Is(err, procurement.ErrInvalidAccountType) {
		t.Fatalf("expected ErrInvalidAccountType for non-liability GR-IR COA, got %v", err)
	}

	// 3. Valid update changes GR-IR COA to 2119, delivery note, qty, batch
	updated, err := svc.UpdateGRNDraft(ctx, draft.ID, UpdateGRNRequest{
		StorageID:          strPtr("gudang-1"),
		DeliveryNoteNumber: "SJ-NEW-001",
		ReceivedDate:       "2026-12-21",
		GRIRCOACode:        "2119",
		Notes:              strPtr("Koreksi akun GR-IR"),
		Items: []GRNItemRequest{
			{POItemID: "poi-1", ReceivedQty: decimal.NewFromInt(6), BatchNumber: strPtr("B-NEW"), ExpiredDate: strPtr("2028-06-01")},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("UpdateGRNDraft failed: %v", err)
	}
	if updated.GRIRCOACode != "2119" || updated.DeliveryNoteNumber != "SJ-NEW-001" || updated.ReceivedDate != "2026-12-21" {
		t.Fatalf("unexpected updated header: %+v", updated)
	}
	if len(updated.Items) != 1 || !updated.Items[0].ReceivedQty.Equal(decimal.NewFromInt(6)) || updated.Items[0].BatchNumber == nil || *updated.Items[0].BatchNumber != "B-NEW" {
		t.Fatalf("unexpected updated items: %+v", updated.Items)
	}

	// 4. Post GRN, then verify UpdateGRNDraft is rejected on POSTED status
	if _, err := svc.PostGRN(ctx, draft.ID, "grn-upd-idem-1", "gudang"); err != nil {
		t.Fatalf("PostGRN failed: %v", err)
	}
	if _, err := svc.UpdateGRNDraft(ctx, draft.ID, UpdateGRNRequest{
		DeliveryNoteNumber: "SJ-LATE",
		ReceivedDate:       "2026-12-21",
		GRIRCOACode:        "2110",
		Items: []GRNItemRequest{
			{POItemID: "poi-1", ReceivedQty: decimal.NewFromInt(6), BatchNumber: strPtr("B-NEW"), ExpiredDate: strPtr("2028-06-01")},
		},
	}, "gudang"); !errors.Is(err, ErrGRNInvalidTransition) {
		t.Fatalf("expected ErrGRNInvalidTransition on POSTED GRN, got %v", err)
	}
}

func TestPurchaseReturn_MultiResolutionWorkflows(t *testing.T) {
	repo := newFakeReceiptRepo()
	invPort := &fakeInvPort{}
	journalPort := &fakeJournalPort{}
	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"obat-1": {
				ItemID:   "obat-1",
				Code:     "OBT01",
				ItemType: enums.ItemTypeMedication,
				IsActive: true,
				Units:    []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), IsPurchaseUnit: true}},
				ProductLineCOA: &procurement.CatalogProductLineCOA{
					InventoryCOACode:   strPtr("1131"),
					PurchaseTaxCOACode: strPtr("1151"),
				},
			},
		},
	}
	poPort := &fakePOPort{
		order: &purchaseorder.OrderForReceipt{
			POID:            "po-ret",
			PONumber:        "PO/202612/00100",
			SupplierID:      "sup-1",
			TargetStorageID: strPtr("gudang-1"),
			Status:          purchaseorder.POStatusIssued,
			Items: []purchaseorder.OrderItemForReceipt{
				{
					POItemID:         "poi-1",
					ItemID:           "obat-1",
					UnitID:           "u-box",
					UnitName:         "Box",
					ConversionFactor: decimal.NewFromInt(10),
					OrderedQty:       decimal.NewFromInt(20),
					RemainingQty:     decimal.NewFromInt(20),
					UnitPrice:        decimal.NewFromInt(10000),
					TaxPercent:       decimal.NewFromInt(11),
				},
			},
		},
	}
	svc := NewService(repo, poPort, fakeSupplierReader{}, cat, fakeStorageReader{}, invPort, journalPort, fakeAccountVerifier{})
	ctx := context.Background()

	// Seed posted GRN with 10 box, simulate 10 box already invoiced
	grn, err := svc.CreateGRNDraft(ctx, CreateGRNRequest{
		PurchaseOrderID:    "po-ret",
		DeliveryNoteNumber: "SJ-RET-01",
		ReceivedDate:       "2026-12-20",
		GRIRCOACode:        "2119",
		Items: []GRNItemRequest{
			{POItemID: "poi-1", ReceivedQty: decimal.NewFromInt(10), BatchNumber: strPtr("BR1"), ExpiredDate: strPtr("2028-12-31")},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateGRNDraft failed: %v", err)
	}
	postedGRN, err := svc.PostGRN(ctx, grn.ID, "grn-ret-seed-1", "gudang")
	if err != nil {
		t.Fatalf("PostGRN failed: %v", err)
	}
	grnItemID := postedGRN.Items[0].ID

	// 1. GRIR_REDUCTION reduces GRN matchable qty
	retGRIR, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:     "sup-1",
		GoodsReceiptID: &postedGRN.ID,
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-20",
		Reason:         "Retur sebelum faktur",
		ResolutionType: ReturnResolutionGRIRReduction,
		Items: []ReturnItemRequest{
			{GRNItemID: &grnItemID, ItemID: "obat-1", ReturnQty: decimal.NewFromInt(2), BatchNumber: "BR1", ExpiredDate: "2028-12-31"},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateReturnDraft GRIR_REDUCTION failed: %v", err)
	}
	if retGRIR.CreditCOACode != "2119" {
		t.Fatalf("expected default GR-IR COA 2119, got %s", retGRIR.CreditCOACode)
	}
	postedGRIR, err := svc.PostReturn(ctx, retGRIR.ID, "ret-grir-1", "gudang")
	if err != nil {
		t.Fatalf("PostReturn GRIR_REDUCTION failed: %v", err)
	}
	if postedGRIR.SettlementStatus != ReturnSettlementStatusSettled {
		t.Fatalf("expected SETTLED, got %s", postedGRIR.SettlementStatus)
	}
	matchInfo, err := svc.GetGRNItemForMatch(ctx, grnItemID)
	if err != nil || !matchInfo.RemainingQty.Equal(decimal.NewFromInt(8)) {
		t.Fatalf("expected remaining matchable qty 8 after GRIR_REDUCTION 2, got %v err=%v", matchInfo, err)
	}

	// Simulate full remaining 8 box invoiced
	if err := svc.ConsumeGRNItemInvoicedQty(ctx, []InvoiceMatchAllocation{{GRNItemID: grnItemID, Quantity: decimal.NewFromInt(8)}}); err != nil {
		t.Fatalf("ConsumeGRNItemInvoicedQty failed: %v", err)
	}

	// 2. Post-invoice CREDIT_NOTE return IS allowed, includes PPN 11%, debits 2118, sets OPEN
	cnNo := "CN-PBF-001"
	nrNo := "NR-PPN-001"
	retCN, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:             "sup-1",
		GoodsReceiptID:         &postedGRN.ID,
		StorageID:              "gudang-1",
		ReturnDate:             "2026-12-21",
		Reason:                 "Obat mendekati ED",
		ResolutionType:         ReturnResolutionCreditNote,
		VendorCreditNoteNumber: &cnNo,
		TaxReturnNoteNumber:    &nrNo,
		Items: []ReturnItemRequest{
			{GRNItemID: &grnItemID, ItemID: "obat-1", ReturnQty: decimal.NewFromInt(1), TaxPercent: decimal.NewFromInt(11), BatchNumber: "BR1", ExpiredDate: "2028-12-31"},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateReturnDraft CREDIT_NOTE post-invoice failed: %v", err)
	}
	if retCN.CreditCOACode != "2118" {
		t.Fatalf("expected default COA 2118, got %s", retCN.CreditCOACode)
	}
	postedCN, err := svc.PostReturn(ctx, retCN.ID, "ret-cn-1", "gudang")
	if err != nil {
		t.Fatalf("PostReturn CREDIT_NOTE failed: %v", err)
	}
	// 1 box = 10 base unit * 1000.00 = 10000.00 + PPN 11% (1100.00) = 11100.00
	if !postedCN.Subtotal.Equal(decimal.RequireFromString("10000.00")) ||
		!postedCN.TaxAmount.Equal(decimal.RequireFromString("1100.00")) ||
		!postedCN.TotalAmount.Equal(decimal.RequireFromString("11100.00")) ||
		postedCN.SettlementStatus != ReturnSettlementStatusOpen {
		t.Fatalf("unexpected CREDIT_NOTE posted values: %+v", postedCN)
	}

	// Update CN meta
	cnNo2 := "CN-PBF-001-REV"
	metaUpdated, err := svc.UpdateReturnCreditNoteMeta(ctx, postedCN.ID, UpdateReturnCreditNoteRequest{VendorCreditNoteNumber: &cnNo2}, "gudang")
	if err != nil || metaUpdated.VendorCreditNoteNumber == nil || *metaUpdated.VendorCreditNoteNumber != cnNo2 {
		t.Fatalf("UpdateReturnCreditNoteMeta failed: %+v err=%v", metaUpdated, err)
	}

	// Consume partial -> PARTIALLY_APPLIED, consume rest -> APPLIED, release -> OPEN
	if _, err := svc.ConsumeReturnCreditNotes(ctx, []ReturnCreditAllocation{{PurchaseReturnID: postedCN.ID, Amount: decimal.NewFromInt(5000)}}, "finance"); err != nil {
		t.Fatalf("ConsumeReturnCreditNotes partial failed: %v", err)
	}
	sumPart, _ := svc.GetReturnCreditForInvoice(ctx, postedCN.ID)
	if sumPart.SettlementStatus != ReturnSettlementStatusPartiallyApplied || !sumPart.RemainingCreditAmount.Equal(decimal.NewFromInt(6100)) {
		t.Fatalf("unexpected partial credit state: %+v", sumPart)
	}
	if _, err := svc.ConsumeReturnCreditNotes(ctx, []ReturnCreditAllocation{{PurchaseReturnID: postedCN.ID, Amount: decimal.NewFromInt(7000)}}, "finance"); !errors.Is(err, ErrCreditNoteBalanceExceeded) {
		t.Fatalf("expected ErrCreditNoteBalanceExceeded, got %v", err)
	}
	if _, err := svc.ConsumeReturnCreditNotes(ctx, []ReturnCreditAllocation{{PurchaseReturnID: postedCN.ID, Amount: decimal.NewFromInt(6100)}}, "finance"); err != nil {
		t.Fatalf("ConsumeReturnCreditNotes rest failed: %v", err)
	}
	sumFull, _ := svc.GetReturnCreditForInvoice(ctx, postedCN.ID)
	if sumFull.SettlementStatus != ReturnSettlementStatusApplied || !sumFull.RemainingCreditAmount.IsZero() {
		t.Fatalf("expected APPLIED & 0 remaining, got %+v", sumFull)
	}
	if err := svc.ReleaseReturnCreditNotes(ctx, []ReturnCreditAllocation{{PurchaseReturnID: postedCN.ID, Amount: decimal.NewFromInt(11100)}}, "finance"); err != nil {
		t.Fatalf("ReleaseReturnCreditNotes failed: %v", err)
	}
	sumRel, _ := svc.GetReturnCreditForInvoice(ctx, postedCN.ID)
	if sumRel.SettlementStatus != ReturnSettlementStatusOpen {
		t.Fatalf("expected OPEN after release, got %+v", sumRel)
	}

	// 3. REPLACEMENT return -> 1139 debit -> AWAITING_REPLACEMENT -> Receive RETURN_REPLACEMENT -> REPLACED
	retRep, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:     "sup-1",
		GoodsReceiptID: &postedGRN.ID,
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-21",
		Reason:         "Tukar guling batch baru",
		ResolutionType: ReturnResolutionReplacement,
		Items: []ReturnItemRequest{
			{GRNItemID: &grnItemID, ItemID: "obat-1", ReturnQty: decimal.NewFromInt(1), BatchNumber: "BR1", ExpiredDate: "2028-12-31"},
		},
	}, "gudang")
	if err != nil || retRep.CreditCOACode != "1139" {
		t.Fatalf("CreateReturnDraft REPLACEMENT failed: res=%+v err=%v", retRep, err)
	}
	postedRep, err := svc.PostReturn(ctx, retRep.ID, "ret-rep-1", "gudang")
	if err != nil || postedRep.SettlementStatus != ReturnSettlementStatusAwaitingReplacement {
		t.Fatalf("PostReturn REPLACEMENT failed: res=%+v err=%v", postedRep, err)
	}
	// Excess replacement draft rejected
	if _, err := svc.CreateReplacementGRNDraft(ctx, CreateReplacementGRNRequest{
		PurchaseReturnID:   postedRep.ID,
		StorageID:          "gudang-1",
		DeliveryNoteNumber: "SJ-REP-TOO-BIG",
		ReceivedDate:       "2026-12-22",
		Items: []DirectReceiptItemRequest{
			{ItemID: "obat-1", ReceivedQty: decimal.NewFromInt(2), UnitPrice: decimal.NewFromInt(10000), BatchNumber: strPtr("BNEW"), ExpiredDate: strPtr("2029-12-31")},
		},
	}, "gudang"); !errors.Is(err, ErrReplacementAmountExceeded) {
		t.Fatalf("expected ErrReplacementAmountExceeded, got %v", err)
	}
	repGRN, err := svc.CreateReplacementGRNDraft(ctx, CreateReplacementGRNRequest{
		PurchaseReturnID:   postedRep.ID,
		StorageID:          "gudang-1",
		DeliveryNoteNumber: "SJ-REP-01",
		ReceivedDate:       "2026-12-22",
		Items: []DirectReceiptItemRequest{
			{ItemID: "obat-1", ReceivedQty: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(10000), BatchNumber: strPtr("BNEW"), ExpiredDate: strPtr("2029-12-31")},
		},
	}, "gudang")
	if err != nil || repGRN.ReceiptType != ReceiptTypeReturnReplacement {
		t.Fatalf("CreateReplacementGRNDraft failed: res=%+v err=%v", repGRN, err)
	}
	if _, err := svc.PostGRN(ctx, repGRN.ID, "grn-rep-post-1", "gudang"); err != nil {
		t.Fatalf("PostGRN replacement failed: %v", err)
	}
	afterRep, _ := svc.GetReturnByID(ctx, postedRep.ID)
	if afterRep.SettlementStatus != ReturnSettlementStatusReplaced || !afterRep.ReplacedAmount.Equal(decimal.NewFromInt(10000)) {
		t.Fatalf("expected REPLACED with ReplacedAmount=10000, got %+v", afterRep)
	}

	// 4. CASH_REFUND return -> 1129 debit -> AWAITING_REFUND
	retRef, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:     "sup-1",
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-22",
		Reason:         "Refund tunai",
		ResolutionType: ReturnResolutionCashRefund,
		Items: []ReturnItemRequest{
			{ItemID: "obat-1", ReturnQty: decimal.NewFromInt(1), BatchNumber: "BR1", ExpiredDate: "2028-12-31"},
		},
	}, "gudang")
	if err != nil || retRef.CreditCOACode != "1129" {
		t.Fatalf("CreateReturnDraft CASH_REFUND failed: res=%+v err=%v", retRef, err)
	}
	postedRef, err := svc.PostReturn(ctx, retRef.ID, "ret-ref-1", "gudang")
	if err != nil || postedRef.SettlementStatus != ReturnSettlementStatusAwaitingRefund {
		t.Fatalf("PostReturn CASH_REFUND failed: res=%+v err=%v", postedRef, err)
	}
}

func TestPurchaseReturn_UpdateDraftAndRejectNonDraft(t *testing.T) {
	repo := newFakeReceiptRepo()
	invPort := &fakeInvPort{}
	journalPort := &fakeJournalPort{}
	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"obat-1": {
				ItemID:   "obat-1",
				Code:     "OBT01",
				ItemType: enums.ItemTypeMedication,
				IsActive: true,
				Units:    []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), IsPurchaseUnit: true}},
				ProductLineCOA: &procurement.CatalogProductLineCOA{
					InventoryCOACode:   strPtr("1131"),
					PurchaseTaxCOACode: strPtr("1151"),
				},
			},
		},
	}
	poPort := &fakePOPort{}
	svc := NewService(repo, poPort, fakeSupplierReader{}, cat, fakeStorageReader{}, invPort, journalPort, fakeAccountVerifier{})
	ctx := context.Background()

	draft, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:     "sup-1",
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-20",
		Reason:         "Alasan awal",
		ResolutionType: ReturnResolutionCreditNote,
		Items: []ReturnItemRequest{
			{ItemID: "obat-1", ReturnQty: decimal.NewFromInt(1), BatchNumber: "B-OLD", ExpiredDate: "2026-12-31"},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateReturnDraft failed: %v", err)
	}

	cnNo := "CN-REV-001"
	updated, err := svc.UpdateReturnDraft(ctx, draft.ID, UpdateReturnRequest{
		SupplierID:             "sup-1",
		StorageID:              "gudang-1",
		ReturnDate:             "2026-12-22",
		Reason:                 "Koreksi batch & qty",
		ResolutionType:         ReturnResolutionCreditNote,
		VendorCreditNoteNumber: &cnNo,
		Items: []ReturnItemRequest{
			{ItemID: "obat-1", ReturnQty: decimal.NewFromInt(2), TaxPercent: decimal.NewFromInt(11), BatchNumber: "B-NEW", ExpiredDate: "2027-06-30"},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("UpdateReturnDraft failed: %v", err)
	}
	if updated.Reason != "Koreksi batch & qty" || updated.VendorCreditNoteNumber == nil || *updated.VendorCreditNoteNumber != cnNo {
		t.Fatalf("unexpected updated header: %+v", updated)
	}
	if len(updated.Items) != 1 || !updated.Items[0].ReturnQty.Equal(decimal.NewFromInt(2)) || updated.Items[0].BatchNumber != "B-NEW" || !updated.Items[0].TaxPercent.Equal(decimal.NewFromInt(11)) {
		t.Fatalf("unexpected updated items: %+v", updated.Items)
	}

	if _, err := svc.PostReturn(ctx, draft.ID, "ret-upd-post-1", "gudang"); err != nil {
		t.Fatalf("PostReturn failed: %v", err)
	}
	if _, err := svc.UpdateReturnDraft(ctx, draft.ID, UpdateReturnRequest{
		SupplierID:     "sup-1",
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-22",
		Reason:         "Tidak boleh edit",
		ResolutionType: ReturnResolutionCreditNote,
		Items: []ReturnItemRequest{
			{ItemID: "obat-1", ReturnQty: decimal.NewFromInt(2), BatchNumber: "B-NEW", ExpiredDate: "2027-06-30"},
		},
	}, "gudang"); !errors.Is(err, ErrReturnInvalidTransition) {
		t.Fatalf("expected ErrReturnInvalidTransition after post, got %v", err)
	}
}

func TestPurchaseReturn_SecurityAndAccountingGuards(t *testing.T) {
	repo := newFakeReceiptRepo()
	invPort := &fakeInvPort{}
	journalPort := &fakeJournalPort{}
	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"obat-1": {
				ItemID:   "obat-1",
				Code:     "OBT01",
				ItemType: enums.ItemTypeMedication,
				IsActive: true,
				Units:    []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), IsPurchaseUnit: true}},
				ProductLineCOA: &procurement.CatalogProductLineCOA{
					InventoryCOACode:   strPtr("1131"),
					PurchaseTaxCOACode: strPtr("1151"),
				},
			},
		},
	}
	svc := NewService(repo, &fakePOPort{}, fakeSupplierReader{}, cat, fakeStorageReader{}, invPort, journalPort, fakeAccountVerifier{})
	ctx := context.Background()

	// 1. GRIR_REDUCTION wajib menyertakan GRNItemID agar tidak memotong 2119 tanpa melacak returned_grir_qty
	if _, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:     "sup-1",
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-22",
		Reason:         "Retur potong GRIR tanpa referensi item GRN",
		ResolutionType: ReturnResolutionGRIRReduction,
		Items: []ReturnItemRequest{
			{ItemID: "obat-1", ReturnQty: decimal.NewFromInt(1), BatchNumber: "B1", ExpiredDate: "2028-12-31"},
		},
	}, "gudang"); !errors.Is(err, ErrReturnGRNInvalid) {
		t.Fatalf("expected ErrReturnGRNInvalid for GRIR_REDUCTION without grn_item_id, got %v", err)
	}

	// 2. CREDIT_NOTE dilarang memakai akun kontrol AP (2110) atau GR-IR (2119)
	for _, forbiddenCOA := range []string{"2110", "2119"} {
		if _, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
			SupplierID:     "sup-1",
			StorageID:      "gudang-1",
			ReturnDate:     "2026-12-22",
			Reason:         "Tes akun terlarang",
			ResolutionType: ReturnResolutionCreditNote,
			CreditCOACode:  forbiddenCOA,
			Items: []ReturnItemRequest{
				{ItemID: "obat-1", ReturnQty: decimal.NewFromInt(1), BatchNumber: "B1", ExpiredDate: "2028-12-31"},
			},
		}, "gudang"); !errors.Is(err, procurement.ErrInvalidAccountType) {
			t.Fatalf("expected ErrInvalidAccountType for CREDIT_NOTE COA %s, got %v", forbiddenCOA, err)
		}
	}

	// 3. Metadata Nota Kredit tidak boleh diubah setelah sebagian/seluruh saldo terpakai
	cnDraft, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:     "sup-1",
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-22",
		Reason:         "Retur CN",
		ResolutionType: ReturnResolutionCreditNote,
		Items: []ReturnItemRequest{
			{ItemID: "obat-1", ReturnQty: decimal.NewFromInt(1), BatchNumber: "B-CN", ExpiredDate: "2028-12-31"},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateReturnDraft CN failed: %v", err)
	}
	postedCN, err := svc.PostReturn(ctx, cnDraft.ID, "sec-cn-post-1", "gudang")
	if err != nil {
		t.Fatalf("PostReturn CN failed: %v", err)
	}
	// Sebelum dialokasikan, update metadata masih boleh
	cnInit := "CN-INIT-1"
	if _, err := svc.UpdateReturnCreditNoteMeta(ctx, postedCN.ID, UpdateReturnCreditNoteRequest{
		VendorCreditNoteNumber: &cnInit,
	}, "gudang"); err != nil {
		t.Fatalf("UpdateReturnCreditNoteMeta before allocation failed: %v", err)
	}
	if _, err := svc.ConsumeReturnCreditNotes(ctx, []ReturnCreditAllocation{
		{PurchaseReturnID: postedCN.ID, Amount: decimal.NewFromInt(5000)},
	}, "finance"); err != nil {
		t.Fatalf("ConsumeReturnCreditNotes failed: %v", err)
	}
	cnMutated := "CN-MUTATED"
	if _, err := svc.UpdateReturnCreditNoteMeta(ctx, postedCN.ID, UpdateReturnCreditNoteRequest{
		VendorCreditNoteNumber: &cnMutated,
	}, "gudang"); !errors.Is(err, ErrReturnInvalidTransition) {
		t.Fatalf("expected ErrReturnInvalidTransition after credit note applied, got %v", err)
	}

	// 4. RETURN_REPLACEMENT menolak item bonus atau total nilai 0
	repDraft, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:     "sup-1",
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-22",
		Reason:         "Tukar guling",
		ResolutionType: ReturnResolutionReplacement,
		Items: []ReturnItemRequest{
			{ItemID: "obat-1", ReturnQty: decimal.NewFromInt(1), BatchNumber: "B-REP", ExpiredDate: "2028-12-31"},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateReturnDraft replacement failed: %v", err)
	}
	postedRep, err := svc.PostReturn(ctx, repDraft.ID, "sec-rep-post-1", "gudang")
	if err != nil {
		t.Fatalf("PostReturn replacement failed: %v", err)
	}
	batchNo := "B-REP-NEW"
	expDate := "2029-12-31"
	if _, err := svc.CreateReplacementGRNDraft(ctx, CreateReplacementGRNRequest{
		PurchaseReturnID:   postedRep.ID,
		StorageID:          "gudang-1",
		DeliveryNoteNumber: "SJ-REP-BONUS",
		ReceivedDate:       "2026-12-22",
		Items: []DirectReceiptItemRequest{
			{ItemID: "obat-1", ReceivedQty: decimal.NewFromInt(1), IsBonus: true, BatchNumber: &batchNo, ExpiredDate: &expDate},
		},
	}, "gudang"); !errors.Is(err, ErrInvalidQuantity) {
		t.Fatalf("expected ErrInvalidQuantity for bonus item in RETURN_REPLACEMENT, got %v", err)
	}
	if _, err := svc.CreateReplacementGRNDraft(ctx, CreateReplacementGRNRequest{
		PurchaseReturnID:   postedRep.ID,
		StorageID:          "gudang-1",
		DeliveryNoteNumber: "SJ-REP-ZERO",
		ReceivedDate:       "2026-12-22",
		Items: []DirectReceiptItemRequest{
			{ItemID: "obat-1", ReceivedQty: decimal.NewFromInt(1), UnitPrice: decimal.Zero, BatchNumber: &batchNo, ExpiredDate: &expDate},
		},
	}, "gudang"); !errors.Is(err, ErrInvalidQuantity) {
		t.Fatalf("expected ErrInvalidQuantity for zero-total RETURN_REPLACEMENT, got %v", err)
	}
}

func TestPurchaseReturn_CashRefundSettlementAndVoid(t *testing.T) {
	repo := newFakeReceiptRepo()
	invPort := &fakeInvPort{}
	journalPort := &fakeJournalPort{}
	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"obat-1": {
				ItemID:   "obat-1",
				Code:     "OBT01",
				ItemType: enums.ItemTypeMedication,
				IsActive: true,
				Units:    []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), IsPurchaseUnit: true}},
				ProductLineCOA: &procurement.CatalogProductLineCOA{
					InventoryCOACode:   strPtr("1131"),
					PurchaseTaxCOACode: strPtr("1151"),
				},
			},
		},
	}
	svc := NewService(repo, &fakePOPort{}, fakeSupplierReader{}, cat, fakeStorageReader{}, invPort, journalPort, fakeAccountVerifier{})
	ctx := context.Background()

	// Total retur = 2 box * 10 * 1000 = 20000
	draft, err := svc.CreateReturnDraft(ctx, CreateReturnRequest{
		SupplierID:     "sup-1",
		StorageID:      "gudang-1",
		ReturnDate:     "2026-12-20",
		Reason:         "Refund dana tunai",
		ResolutionType: ReturnResolutionCashRefund,
		Items: []ReturnItemRequest{
			{ItemID: "obat-1", ReturnQty: decimal.NewFromInt(2), BatchNumber: "B-REF1", ExpiredDate: "2028-12-31"},
		},
	}, "gudang")
	if err != nil {
		t.Fatalf("CreateReturnDraft failed: %v", err)
	}
	posted, err := svc.PostReturn(ctx, draft.ID, "ret-cash-1", "gudang")
	if err != nil {
		t.Fatalf("PostReturn failed: %v", err)
	}
	if posted.SettlementStatus != ReturnSettlementStatusAwaitingRefund {
		t.Fatalf("expected AWAITING_REFUND, got %s", posted.SettlementStatus)
	}

	// Tolak akun non-treasury
	refNo := "TRF-001"
	if _, err := svc.RecordReturnRefund(ctx, posted.ID, RecordReturnRefundRequest{
		RefundDate:      "2026-12-21",
		PaymentMethod:   "BANK_TRANSFER",
		TreasuryCOACode: "1129",
		ReferenceNumber: &refNo,
		Amount:          decimal.NewFromInt(5000),
		IdempotencyKey:  "rrf-bad-coa",
	}, "finance"); !errors.Is(err, procurement.ErrInvalidTreasuryAccount) {
		t.Fatalf("expected ErrInvalidTreasuryAccount, got %v", err)
	}

	// Tolak non-CASH tanpa reference_number
	if _, err := svc.RecordReturnRefund(ctx, posted.ID, RecordReturnRefundRequest{
		RefundDate:      "2026-12-21",
		PaymentMethod:   "BANK_TRANSFER",
		TreasuryCOACode: "1113",
		Amount:          decimal.NewFromInt(5000),
		IdempotencyKey:  "rrf-no-ref",
	}, "finance"); !errors.Is(err, ErrReferenceNumberRequired) {
		t.Fatalf("expected ErrReferenceNumberRequired, got %v", err)
	}

	// Partial refund 8000 -> PARTIALLY_REFUNDED
	rf1, err := svc.RecordReturnRefund(ctx, posted.ID, RecordReturnRefundRequest{
		RefundDate:      "2026-12-21",
		PaymentMethod:   "BANK_TRANSFER",
		TreasuryCOACode: "1113",
		ReferenceNumber: &refNo,
		Amount:          decimal.NewFromInt(8000),
		IdempotencyKey:  "rrf-1",
	}, "finance")
	if err != nil {
		t.Fatalf("RecordReturnRefund partial failed: %v", err)
	}
	// Idempotent replay
	rf1Replay, err := svc.RecordReturnRefund(ctx, posted.ID, RecordReturnRefundRequest{
		RefundDate:      "2026-12-21",
		PaymentMethod:   "BANK_TRANSFER",
		TreasuryCOACode: "1113",
		ReferenceNumber: &refNo,
		Amount:          decimal.NewFromInt(8000),
		IdempotencyKey:  "rrf-1",
	}, "finance")
	if err != nil || rf1Replay.ID != rf1.ID {
		t.Fatalf("expected idempotent replay, got %+v err=%v", rf1Replay, err)
	}
	// Verifikasi jurnal Dr 1113 / Cr 1129
	if journalPort.lastInput == nil || len(journalPort.lastInput.Lines) != 2 {
		t.Fatalf("expected 2 journal lines, got %+v", journalPort.lastInput)
	}
	afterPartial, _ := svc.GetReturnByID(ctx, posted.ID)
	if afterPartial.SettlementStatus != ReturnSettlementStatusPartiallyRefunded || !afterPartial.RefundedAmount.Equal(decimal.NewFromInt(8000)) {
		t.Fatalf("expected PARTIALLY_REFUNDED 8000, got %+v", afterPartial)
	}

	// Tolak over-refund
	if _, err := svc.RecordReturnRefund(ctx, posted.ID, RecordReturnRefundRequest{
		RefundDate:      "2026-12-22",
		PaymentMethod:   "CASH",
		TreasuryCOACode: "1111",
		Amount:          decimal.NewFromInt(15000),
		IdempotencyKey:  "rrf-over",
	}, "finance"); !errors.Is(err, ErrRefundAmountExceeded) {
		t.Fatalf("expected ErrRefundAmountExceeded, got %v", err)
	}

	// Full remaining 12000 (CASH tanpa reference_number boleh, fallback ke refund_number)
	rf2, err := svc.RecordReturnRefund(ctx, posted.ID, RecordReturnRefundRequest{
		RefundDate:      "2026-12-22",
		PaymentMethod:   "CASH",
		TreasuryCOACode: "1111",
		Amount:          decimal.NewFromInt(12000),
		IdempotencyKey:  "rrf-2",
	}, "finance")
	if err != nil {
		t.Fatalf("RecordReturnRefund final failed: %v", err)
	}
	afterFull, _ := svc.GetReturnByID(ctx, posted.ID)
	if afterFull.SettlementStatus != ReturnSettlementStatusRefunded || !afterFull.RemainingRefundAmount.IsZero() {
		t.Fatalf("expected REFUNDED with 0 remaining, got %+v", afterFull)
	}

	// Void rf2 -> kembali PARTIALLY_REFUNDED (8000)
	voided, err := svc.VoidReturnRefund(ctx, posted.ID, rf2.ID, VoidReturnRefundRequest{
		Reason:         "Salah input nominal kas",
		IdempotencyKey: "rrf-void-2",
	}, "manager")
	if err != nil || voided.Status != RefundStatusVoided {
		t.Fatalf("VoidReturnRefund failed: res=%+v err=%v", voided, err)
	}
	afterVoid, _ := svc.GetReturnByID(ctx, posted.ID)
	if afterVoid.SettlementStatus != ReturnSettlementStatusPartiallyRefunded || !afterVoid.RemainingRefundAmount.Equal(decimal.NewFromInt(12000)) {
		t.Fatalf("expected PARTIALLY_REFUNDED remaining 12000 after void, got %+v", afterVoid)
	}

	// Re-refund 12000 -> REFUNDED kembali
	if _, err := svc.RecordReturnRefund(ctx, posted.ID, RecordReturnRefundRequest{
		RefundDate:      "2026-12-22",
		PaymentMethod:   "BANK_TRANSFER",
		TreasuryCOACode: "1114",
		ReferenceNumber: strPtr("TRF-002"),
		Amount:          decimal.NewFromInt(12000),
		IdempotencyKey:  "rrf-3",
	}, "finance"); err != nil {
		t.Fatalf("re-refund failed: %v", err)
	}
	finalRet, _ := svc.GetReturnByID(ctx, posted.ID)
	if finalRet.SettlementStatus != ReturnSettlementStatusRefunded {
		t.Fatalf("expected REFUNDED after re-refund, got %s", finalRet.SettlementStatus)
	}
}
