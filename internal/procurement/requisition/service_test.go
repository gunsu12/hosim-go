package requisition

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

type fakePRRepo struct {
	prs   map[string]*PurchaseRequisition
	items map[string]*PurchaseRequisitionItem
	seq   int
}

func newFakePRRepo() *fakePRRepo {
	return &fakePRRepo{
		prs:   make(map[string]*PurchaseRequisition),
		items: make(map[string]*PurchaseRequisitionItem),
	}
}

func (f *fakePRRepo) NextNumber(_ context.Context, date time.Time) (string, error) {
	f.seq++
	return fmt.Sprintf("PR/%s/%05d", date.Format("200601"), f.seq), nil
}

func (f *fakePRRepo) Create(_ context.Context, pr *PurchaseRequisition) error {
	if pr.ID == "" {
		pr.ID = uuid.NewV7().String()
	}
	for i := range pr.Items {
		if pr.Items[i].ID == "" {
			pr.Items[i].ID = uuid.NewV7().String()
		}
		pr.Items[i].PurchaseRequisitionID = pr.ID
		it := pr.Items[i]
		f.items[it.ID] = &it
	}
	cp := *pr
	f.prs[pr.ID] = &cp
	return nil
}

func (f *fakePRRepo) UpdateDraft(_ context.Context, pr *PurchaseRequisition) error {
	for id, it := range f.items {
		if it.PurchaseRequisitionID == pr.ID {
			delete(f.items, id)
		}
	}
	for i := range pr.Items {
		if pr.Items[i].ID == "" {
			pr.Items[i].ID = uuid.NewV7().String()
		}
		pr.Items[i].PurchaseRequisitionID = pr.ID
		it := pr.Items[i]
		f.items[it.ID] = &it
	}
	cp := *pr
	f.prs[pr.ID] = &cp
	return nil
}

func (f *fakePRRepo) UpdateStatus(_ context.Context, pr *PurchaseRequisition) error {
	cp := *pr
	f.prs[pr.ID] = &cp
	return nil
}

func (f *fakePRRepo) FindByID(_ context.Context, id string) (*PurchaseRequisition, error) {
	pr, ok := f.prs[id]
	if !ok {
		return nil, ErrPRNotFound
	}
	cp := *pr
	var list []PurchaseRequisitionItem
	for _, it := range f.items {
		if it.PurchaseRequisitionID == id {
			list = append(list, *it)
		}
	}
	cp.Items = list
	return &cp, nil
}

func (f *fakePRRepo) FindByIDForUpdate(ctx context.Context, id string) (*PurchaseRequisition, error) {
	return f.FindByID(ctx, id)
}

func (f *fakePRRepo) List(_ context.Context, _ ListParams) ([]PurchaseRequisition, int64, error) {
	var out []PurchaseRequisition
	for _, p := range f.prs {
		out = append(out, *p)
	}
	return out, int64(len(out)), nil
}

func (f *fakePRRepo) FindItemByIDForUpdate(_ context.Context, itemID string) (*PurchaseRequisitionItem, error) {
	it, ok := f.items[itemID]
	if !ok {
		return nil, ErrPRItemNotFound
	}
	cp := *it
	return &cp, nil
}

func (f *fakePRRepo) UpdateItemOrderedQty(_ context.Context, item *PurchaseRequisitionItem) error {
	cp := *item
	f.items[item.ID] = &cp
	return nil
}

func (f *fakePRRepo) CountUnfinishedItems(_ context.Context, prID string) (int64, error) {
	var count int64
	for _, it := range f.items {
		if it.PurchaseRequisitionID == prID && it.OrderedQty.LessThan(it.RequestedQty) &&
			it.ItemStatus != PRItemStatusRejected && it.ItemStatus != PRItemStatusClosed && it.ItemStatus != PRItemStatusConverted {
			count++
		}
	}
	return count, nil
}

func (f *fakePRRepo) UpdateItem(_ context.Context, item *PurchaseRequisitionItem) error {
	cp := *item
	f.items[item.ID] = &cp
	return nil
}

func (f *fakePRRepo) AggregateOpenPRQtyByItems(_ context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error) {
	want := make(map[string]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		want[id] = struct{}{}
	}
	out := make(map[string]decimal.Decimal)
	for _, it := range f.items {
		if _, ok := want[it.ItemID]; !ok {
			continue
		}
		pr, ok := f.prs[it.PurchaseRequisitionID]
		if !ok {
			continue
		}
		if pr.Status != PRStatusDraft && pr.Status != PRStatusSubmitted && pr.Status != PRStatusApproved {
			continue
		}
		if it.ItemStatus != "" && it.ItemStatus != PRItemStatusPending && it.ItemStatus != PRItemStatusApproved {
			continue
		}
		if storageID != nil && *storageID != "" && (pr.TargetStorageID == nil || *pr.TargetStorageID != *storageID) {
			continue
		}
		rem := it.RemainingQty()
		if rem.IsPositive() {
			out[it.ItemID] = out[it.ItemID].Add(rem.Mul(it.ConversionFactor))
		}
	}
	return out, nil
}

func (f *fakePRRepo) ListApprovedItemsForWorkbench(_ context.Context, _ WorkbenchPRItemFilter) ([]WorkbenchPRItemRow, int64, error) {
	var out []WorkbenchPRItemRow
	for _, it := range f.items {
		pr, ok := f.prs[it.PurchaseRequisitionID]
		if !ok || pr.Status != PRStatusApproved || it.ItemStatus != PRItemStatusApproved || !it.RemainingQty().IsPositive() {
			continue
		}
		out = append(out, WorkbenchPRItemRow{
			PRItemID:            it.ID,
			PRID:                pr.ID,
			PRNumber:            pr.PRNumber,
			DepartmentID:        pr.DepartmentID,
			TargetStorageID:     pr.TargetStorageID,
			ProductLineID:       pr.ProductLineID,
			OrderCategory:       pr.OrderCategory,
			PRIsCito:            pr.IsCito,
			ItemID:              it.ItemID,
			UnitID:              it.UnitID,
			UnitName:            it.UnitName,
			ConversionFactor:    it.ConversionFactor,
			RequestedQty:        it.RequestedQty,
			OrderedQty:          it.OrderedQty,
			EstimatedUnitPrice:  it.EstimatedUnitPrice,
			PreferredSupplierID: it.PreferredSupplierID,
			Discount1Percent:    it.Discount1Percent,
			Discount2Percent:    it.Discount2Percent,
			Specifications:      it.Specifications,
		})
	}
	return out, int64(len(out)), nil
}

func (f *fakePRRepo) FindApprovedItemInfo(_ context.Context, prItemID string) (*ApprovedPRItemInfo, error) {
	it, ok := f.items[prItemID]
	if !ok {
		return nil, ErrPRItemNotFound
	}
	pr, ok := f.prs[it.PurchaseRequisitionID]
	if !ok || pr.Status != PRStatusApproved || it.ItemStatus != PRItemStatusApproved || !it.RemainingQty().IsPositive() {
		return nil, ErrPRItemNotFound
	}
	return &ApprovedPRItemInfo{
		PRItemID:            it.ID,
		PRID:                pr.ID,
		PRNumber:            pr.PRNumber,
		TargetStorageID:     pr.TargetStorageID,
		ProductLineID:       pr.ProductLineID,
		OrderCategory:       pr.OrderCategory,
		IsCito:              pr.IsCito,
		ItemID:              it.ItemID,
		UnitID:              it.UnitID,
		UnitName:            it.UnitName,
		ConversionFactor:    it.ConversionFactor,
		RemainingQty:        it.RemainingQty(),
		EstimatedUnitPrice:  it.EstimatedUnitPrice,
		PreferredSupplierID: it.PreferredSupplierID,
		Discount1Percent:    it.Discount1Percent,
		Discount2Percent:    it.Discount2Percent,
		Specifications:      it.Specifications,
	}, nil
}

type fakeCatalog struct {
	items map[string]*procurement.CatalogItemInfo
}

func (f *fakeCatalog) GetPurchasableItem(_ context.Context, id string) (*procurement.CatalogItemInfo, error) {
	it, ok := f.items[id]
	if !ok {
		return nil, procurement.ErrItemNotFound
	}
	return it, nil
}

type fakeStorageReader struct{}

func (fakeStorageReader) GetStorageInfo(_ context.Context, id string) (*procurement.StorageInfo, error) {
	if id == "virtual-1" {
		return &procurement.StorageInfo{ID: id, Type: enums.StorageTypeVirtual, IsActive: true}, nil
	}
	return &procurement.StorageInfo{ID: id, Type: enums.StorageTypeCentral, IsActive: true}, nil
}

type fakeDeptReader struct{}

func (fakeDeptReader) IsActiveDepartment(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func TestPRLifecycleAndConsumeForPO(t *testing.T) {
	repo := newFakePRRepo()
	cat := &fakeCatalog{
		items: map[string]*procurement.CatalogItemInfo{
			"obat-1": {
				ItemID:   "obat-1",
				Code:     "OBT01",
				Name:     "Paracetamol",
				ItemType: enums.ItemTypeMedication,
				IsActive: true,
				Units: []procurement.CatalogUnitInfo{
					{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(100), IsPurchaseUnit: true},
				},
			},
			"tarif-1": {
				ItemID:   "tarif-1",
				Code:     "TRF01",
				ItemType: enums.ItemTypeTariff,
				IsActive: true,
				Units:    []procurement.CatalogUnitInfo{{UnitID: "u-kali", UnitName: "Kali", ConversionFactor: decimal.NewFromInt(1), IsBaseUnit: true}},
			},
		},
	}

	svc := NewService(repo, cat, fakeStorageReader{}, fakeDeptReader{}, nil, WithMakerChecker(true))
	ctx := context.Background()

	// 1. Item bertipe TARIFF wajib ditolak
	_, err := svc.CreateDraft(ctx, CreatePRRequest{
		DepartmentID: "dept-farmasi",
		RequestDate:  "2026-12-12",
		Items: []RequisitionItemRequest{
			{ItemID: "tarif-1", RequestedQty: decimal.NewFromInt(1)},
		},
	}, "staff-1")
	if !errors.Is(err, procurement.ErrItemNotPurchasable) {
		t.Fatalf("expected ErrItemNotPurchasable for tariff item, got %v", err)
	}

	// 2. Storage virtual wajib ditolak
	vStorage := "virtual-1"
	_, err = svc.CreateDraft(ctx, CreatePRRequest{
		DepartmentID:    "dept-farmasi",
		TargetStorageID: &vStorage,
		RequestDate:     "2026-12-12",
		Items: []RequisitionItemRequest{
			{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(10)},
		},
	}, "staff-1")
	if !errors.Is(err, procurement.ErrStorageNotReceivable) {
		t.Fatalf("expected ErrStorageNotReceivable, got %v", err)
	}

	// 3. Buat PR valid -> Submit -> Approve (oleh user berbeda) -> ConsumeForPO hingga CONVERTED
	pr, err := svc.CreateDraft(ctx, CreatePRRequest{
		DepartmentID: "dept-farmasi",
		RequestDate:  "2026-12-12",
		Priority:     PRPriorityUrgent,
		Items: []RequisitionItemRequest{
			{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(10), EstimatedUnitPrice: decimal.NewFromInt(50000)},
		},
	}, "staff-1")
	if err != nil {
		t.Fatalf("CreateDraft failed: %v", err)
	}
	if _, err := svc.Submit(ctx, pr.ID, "staff-1"); err != nil {
		t.Fatalf("Submit failed: %v", err)
	}
	if _, err := svc.Approve(ctx, pr.ID, "staff-1"); !errors.Is(err, ErrPRMakerCheckerViolation) {
		t.Fatalf("expected ErrPRMakerCheckerViolation when maker approves own PR, got %v", err)
	}
	approved, err := svc.Approve(ctx, pr.ID, "kepala-farmasi")
	if err != nil || approved.Status != PRStatusApproved {
		t.Fatalf("Approve failed: %v, status=%v", err, approved)
	}

	prItemID := approved.Items[0].ID
	// 3b. Mismatch ItemID / UnitID pada ConsumeForPO harus ditolak
	if err := svc.ConsumeForPO(ctx, []ConsumeItem{{
		PRItemID: prItemID,
		ItemID:   "item-lain",
		Quantity: decimal.NewFromInt(2),
	}}, "pengadaan"); !errors.Is(err, ErrPRItemMismatch) {
		t.Fatalf("expected ErrPRItemMismatch, got %v", err)
	}

	if err := svc.ConsumeForPO(ctx, []ConsumeItem{{PRItemID: prItemID, Quantity: decimal.NewFromInt(12)}}, "pengadaan"); !errors.Is(err, ErrPRQtyExceeded) {
		t.Fatalf("expected ErrPRQtyExceeded, got %v", err)
	}

	if err := svc.ConsumeForPO(ctx, []ConsumeItem{{
		PRItemID: prItemID,
		ItemID:   "obat-1",
		UnitID:   "u-box",
		Quantity: decimal.NewFromInt(10),
	}}, "pengadaan"); err != nil {
		t.Fatalf("ConsumeForPO failed: %v", err)
	}

	after, err := svc.GetByID(ctx, pr.ID)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if after.Status != PRStatusConverted {
		t.Fatalf("expected status CONVERTED after full consumption, got %s", after.Status)
	}

	// 4. ReleaseForPO mengembalikan kuota PO dan membuka kembali status PR menjadi APPROVED
	if err := svc.ReleaseForPO(ctx, []ConsumeItem{{
		PRItemID: prItemID,
		ItemID:   "obat-1",
		UnitID:   "u-box",
		Quantity: decimal.NewFromInt(4),
	}}, "pengadaan"); err != nil {
		t.Fatalf("ReleaseForPO failed: %v", err)
	}
	reverted, err := svc.GetByID(ctx, pr.ID)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if reverted.Status != PRStatusApproved || !reverted.Items[0].RemainingQty.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("expected APPROVED with remaining 4, got status=%s remaining=%s", reverted.Status, reverted.Items[0].RemainingQty)
	}

	// 5. Maker-checker memblokir penyetujuan oleh UpdatedBy/SubmittedBy meskipun bukan CreatedBy
	pr2, err := svc.CreateDraft(ctx, CreatePRRequest{
		DepartmentID: "dept-farmasi",
		RequestDate:  "2026-12-12",
		Items:        []RequisitionItemRequest{{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(2)}},
	}, "staff-a")
	if err != nil {
		t.Fatalf("CreateDraft pr2 failed: %v", err)
	}
	if _, err := svc.Submit(ctx, pr2.ID, "staff-b"); err != nil {
		t.Fatalf("Submit pr2 failed: %v", err)
	}
	if _, err := svc.Approve(ctx, pr2.ID, "staff-b"); !errors.Is(err, ErrPRMakerCheckerViolation) {
		t.Fatalf("expected ErrPRMakerCheckerViolation when submitter approves PR, got %v", err)
	}
}

type fakeInvStockPort struct {
	balances []procurement.LowStockSnapshot
	intel    map[string]procurement.StockIntelligenceSnapshot
}

func (f *fakeInvStockPort) ReceivePurchase(_ context.Context, _ procurement.StockReceiptInput) (*procurement.StockReceiptOutput, error) {
	return nil, nil
}
func (f *fakeInvStockPort) ReturnPurchase(_ context.Context, _ procurement.StockReturnInput) (*procurement.StockReturnOutput, error) {
	return nil, nil
}
func (f *fakeInvStockPort) ListLowStock(_ context.Context, _ procurement.LowStockFilter) ([]procurement.LowStockSnapshot, int64, error) {
	return f.balances, int64(len(f.balances)), nil
}
func (f *fakeInvStockPort) GetStockIntelligence(_ context.Context, _ string, _ []string, _ int) (map[string]procurement.StockIntelligenceSnapshot, error) {
	return f.intel, nil
}
func (f *fakeInvStockPort) ListBalancesForReplenishment(_ context.Context, _ procurement.ReplenishmentFilter) ([]procurement.LowStockSnapshot, error) {
	return f.balances, nil
}

type fakeOpenPOReader struct {
	open map[string]decimal.Decimal
}

func (f *fakeOpenPOReader) GetOpenPOQtyByItems(_ context.Context, _ []string, _ *string) (map[string]decimal.Decimal, error) {
	return f.open, nil
}

type fakeSupplierPriceReader struct {
	quotes map[string]supplier.SupplierItemQuote
}

func (f *fakeSupplierPriceReader) GetPreferredPricesByItems(_ context.Context, _ []string, _ *string) (map[string]supplier.SupplierItemQuote, error) {
	return f.quotes, nil
}

func TestPRSmartReorderPartialApprovalAndCloseItem(t *testing.T) {
	repo := newFakePRRepo()
	pl := "pl-medis"
	cat := &fakeCatalog{
		items: map[string]*procurement.CatalogItemInfo{
			"obat-1": {
				ItemID:        "obat-1",
				Code:          "OBT01",
				Name:          "Paracetamol",
				ItemType:      enums.ItemTypeMedication,
				ProductLineID: &pl,
				IsActive:      true,
				Units: []procurement.CatalogUnitInfo{
					{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(100), IsPurchaseUnit: true},
				},
			},
			"obat-2": {
				ItemID:        "obat-2",
				Code:          "OBT02",
				Name:          "Amoxicillin",
				ItemType:      enums.ItemTypeMedication,
				ProductLineID: &pl,
				IsActive:      true,
				Units: []procurement.CatalogUnitInfo{
					{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(100), IsPurchaseUnit: true},
				},
			},
		},
	}

	storageID := "gudang-utama"
	invPort := &fakeInvStockPort{
		balances: []procurement.LowStockSnapshot{
			{StorageID: storageID, ItemID: "obat-1", AvailableQuantity: decimal.NewFromInt(100), MinStock: decimal.NewFromInt(200), MaxStock: decimal.NewFromInt(1000)},
		},
		intel: map[string]procurement.StockIntelligenceSnapshot{
			"obat-1": {
				ItemID:         "obat-1",
				StorageID:      storageID,
				OnHandLocation: decimal.NewFromInt(100),
				OnHandAll:      decimal.NewFromInt(250),
				MinStock:       decimal.NewFromInt(200),
				MaxStock:       decimal.NewFromInt(1000),
				AvgDailyUsage:  decimal.NewFromInt(25),
			},
		},
	}
	openPO := &fakeOpenPOReader{open: map[string]decimal.Decimal{"obat-1": decimal.NewFromInt(200)}}
	priceReader := &fakeSupplierPriceReader{
		quotes: map[string]supplier.SupplierItemQuote{
			"obat-1": {
				SupplierID:   "sup-1",
				SupplierCode: "PBF01",
				SupplierName: "PT PBF Utama",
				ItemID:       "obat-1",
				UnitPrice:    decimal.NewFromInt(45000),
				IsPreferred:  true,
			},
		},
	}

	svc := NewService(repo, cat, fakeStorageReader{}, fakeDeptReader{}, invPort,
		WithOpenOrderQtyReader(openPO),
		WithSupplierPriceReader(priceReader),
	)
	ctx := context.Background()

	// Buat PR dengan 2 item (obat-1 minta 2 box = 200 base unit -> openPR=200)
	pr, err := svc.CreateDraft(ctx, CreatePRRequest{
		DepartmentID:    "dept-1",
		TargetStorageID: &storageID,
		ProductLineID:   &pl,
		RequestDate:     "2026-12-15",
		Items: []RequisitionItemRequest{
			{ItemID: "obat-1", RequestedQty: decimal.NewFromInt(2)},
			{ItemID: "obat-2", RequestedQty: decimal.NewFromInt(5)},
		},
	}, "staff-1")
	if err != nil {
		t.Fatalf("CreateDraft failed: %v", err)
	}

	// Smart Reorder MAKS - LOCATION: 1000 - 100 - 200(openPR) - 200(openPO) = 500 base = 5 Box
	reorders, err := svc.SuggestSmartReorder(ctx, SmartReorderQuery{
		StorageID:   storageID,
		Target:      "MAKS",
		OnHandScope: "LOCATION",
		ShowMode:    "NEEDED_ONLY",
	})
	if err != nil {
		t.Fatalf("SuggestSmartReorder failed: %v", err)
	}
	if len(reorders) != 1 || !reorders[0].RecommendedQty.Equal(decimal.NewFromInt(500)) || !reorders[0].SuggestedOrderQty.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("expected 500 base / 5 Box reorder, got %+v", reorders)
	}
	if reorders[0].PreferredSupplierName != "PT PBF Utama" {
		t.Fatalf("expected preferred supplier PBF Utama, got %+v", reorders[0])
	}

	var obat1Item, obat2Item PRItemResponse
	for _, it := range pr.Items {
		switch it.ItemID {
		case "obat-1":
			obat1Item = it
		case "obat-2":
			obat2Item = it
		}
	}

	// Per-line approve: setujui obat-1, tolak obat-2
	if _, err := svc.Submit(ctx, pr.ID, "staff-1"); err != nil {
		t.Fatalf("Submit failed: %v", err)
	}
	rejReason := "Stok obat-2 masih berlebih di depo"
	approved, err := svc.ApproveWithDecisions(ctx, pr.ID, ApprovePRRequest{
		Items: []PRItemDecisionRequest{
			{PRItemID: obat1Item.ID, Approved: true},
			{PRItemID: obat2Item.ID, Approved: false, RejectionReason: &rejReason},
		},
	}, "approver-1")
	if err != nil {
		t.Fatalf("ApproveWithDecisions failed: %v", err)
	}
	statusByID := map[string]PRItemStatus{}
	for _, it := range approved.Items {
		statusByID[it.ID] = it.ItemStatus
	}
	if approved.Status != PRStatusApproved || statusByID[obat1Item.ID] != PRItemStatusApproved || statusByID[obat2Item.ID] != PRItemStatusRejected {
		t.Fatalf("unexpected partial approval state: %+v", approved)
	}

	// CloseItem pada obat-1 harus menutup PR menjadi CONVERTED karena obat-2 sudah REJECTED
	closed, err := svc.CloseItem(ctx, pr.ID, obat1Item.ID, ClosePRItemRequest{Reason: "Diadakan bulan depan"}, "approver-1")
	if err != nil {
		t.Fatalf("CloseItem failed: %v", err)
	}
	closedByID := map[string]PRItemStatus{}
	for _, it := range closed.Items {
		closedByID[it.ID] = it.ItemStatus
	}
	if closedByID[obat1Item.ID] != PRItemStatusClosed || closed.Status != PRStatusConverted {
		t.Fatalf("expected CLOSED item & CONVERTED PR after closing last open line, got %+v", closed)
	}
}
