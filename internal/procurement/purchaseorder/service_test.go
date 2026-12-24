package purchaseorder

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/requisition"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

type fakePORepo struct {
	pos   map[string]*PurchaseOrder
	items map[string]*PurchaseOrderItem
	seq   int
}

func newFakePORepo() *fakePORepo {
	return &fakePORepo{
		pos:   make(map[string]*PurchaseOrder),
		items: make(map[string]*PurchaseOrderItem),
	}
}

func (f *fakePORepo) NextNumber(_ context.Context, date time.Time) (string, error) {
	f.seq++
	return fmt.Sprintf("PO/%s/%05d", date.Format("200601"), f.seq), nil
}

func (f *fakePORepo) Create(_ context.Context, po *PurchaseOrder) error {
	if po.ID == "" {
		po.ID = uuid.NewV7().String()
	}
	for i := range po.Items {
		if po.Items[i].ID == "" {
			po.Items[i].ID = uuid.NewV7().String()
		}
		po.Items[i].PurchaseOrderID = po.ID
		it := po.Items[i]
		f.items[it.ID] = &it
	}
	cp := *po
	f.pos[po.ID] = &cp
	return nil
}

func (f *fakePORepo) UpdateDraft(_ context.Context, po *PurchaseOrder) error {
	for id, it := range f.items {
		if it.PurchaseOrderID == po.ID {
			delete(f.items, id)
		}
	}
	for i := range po.Items {
		if po.Items[i].ID == "" {
			po.Items[i].ID = uuid.NewV7().String()
		}
		po.Items[i].PurchaseOrderID = po.ID
		it := po.Items[i]
		f.items[it.ID] = &it
	}
	cp := *po
	f.pos[po.ID] = &cp
	return nil
}

func (f *fakePORepo) UpdateStatus(_ context.Context, po *PurchaseOrder) error {
	cp := *po
	f.pos[po.ID] = &cp
	return nil
}

func (f *fakePORepo) FindByID(_ context.Context, id string) (*PurchaseOrder, error) {
	po, ok := f.pos[id]
	if !ok {
		return nil, ErrPONotFound
	}
	cp := *po
	var list []PurchaseOrderItem
	for _, it := range f.items {
		if it.PurchaseOrderID == id {
			list = append(list, *it)
		}
	}
	cp.Items = list
	return &cp, nil
}

func (f *fakePORepo) FindByIDForUpdate(ctx context.Context, id string) (*PurchaseOrder, error) {
	return f.FindByID(ctx, id)
}

func (f *fakePORepo) List(_ context.Context, _ ListParams) ([]PurchaseOrder, int64, error) {
	var out []PurchaseOrder
	for _, po := range f.pos {
		out = append(out, *po)
	}
	return out, int64(len(out)), nil
}

func (f *fakePORepo) FindItemByIDForUpdate(_ context.Context, itemID string) (*PurchaseOrderItem, error) {
	it, ok := f.items[itemID]
	if !ok {
		return nil, ErrPOItemNotFound
	}
	cp := *it
	return &cp, nil
}

func (f *fakePORepo) UpdateItemQuantities(_ context.Context, item *PurchaseOrderItem) error {
	cp := *item
	f.items[item.ID] = &cp
	return nil
}

func (f *fakePORepo) CountUnreceivedItems(_ context.Context, poID string) (int64, error) {
	var count int64
	for _, it := range f.items {
		if it.PurchaseOrderID == poID && it.ReceivedQty.LessThan(it.OrderedQty) {
			count++
		}
	}
	return count, nil
}

func (f *fakePORepo) HasActiveBySupplier(_ context.Context, supplierID string) (bool, error) {
	for _, po := range f.pos {
		if po.SupplierID == supplierID && po.Status != POStatusClosed && po.Status != POStatusCancelled {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakePORepo) AggregateOpenPOQtyByItems(_ context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error) {
	want := make(map[string]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		want[id] = struct{}{}
	}
	out := make(map[string]decimal.Decimal)
	for _, it := range f.items {
		if _, ok := want[it.ItemID]; !ok {
			continue
		}
		po, ok := f.pos[it.PurchaseOrderID]
		if !ok {
			continue
		}
		if po.Status != POStatusDraft && po.Status != POStatusSubmitted && po.Status != POStatusApproved && po.Status != POStatusIssued && po.Status != POStatusPartiallyReceived {
			continue
		}
		if storageID != nil && *storageID != "" && (po.TargetStorageID == nil || *po.TargetStorageID != *storageID) {
			continue
		}
		rem := it.RemainingQty()
		if rem.IsPositive() {
			out[it.ItemID] = out[it.ItemID].Add(rem.Mul(it.ConversionFactor))
		}
	}
	return out, nil
}

func (f *fakePORepo) GetOpenPOQtyByItems(ctx context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error) {
	return f.AggregateOpenPOQtyByItems(ctx, itemIDs, storageID)
}

type fakeSupplierReader struct{}

func (fakeSupplierReader) GetSupplierInfo(_ context.Context, id string) (*supplier.SupplierSummary, error) {
	return &supplier.SupplierSummary{
		ID:              id,
		Code:            "PBF-01",
		Name:            "PBF Test",
		SupplierType:    supplier.SupplierTypePBFFarmasi,
		PaymentTermDays: 30,
		PayableCOACode:  "2110",
		IsActive:        true,
	}, nil
}

type fakeCatalogReader struct {
	items map[string]*procurement.CatalogItemInfo
}

func (f *fakeCatalogReader) GetPurchasableItem(_ context.Context, id string) (*procurement.CatalogItemInfo, error) {
	it, ok := f.items[id]
	if !ok {
		return nil, procurement.ErrItemNotFound
	}
	return it, nil
}

type fakeStorageReader struct{}

func (fakeStorageReader) GetStorageInfo(_ context.Context, id string) (*procurement.StorageInfo, error) {
	return &procurement.StorageInfo{ID: id, Type: enums.StorageTypeCentral, IsActive: true}, nil
}

type fakePRConversion struct {
	consumed []requisition.ConsumeItem
	released []requisition.ConsumeItem
	approved map[string]*requisition.ApprovedPRItemInfo
}

func (f *fakePRConversion) ConsumeForPO(_ context.Context, items []requisition.ConsumeItem, _ string) error {
	f.consumed = append(f.consumed, items...)
	return nil
}

func (f *fakePRConversion) ReleaseForPO(_ context.Context, items []requisition.ConsumeItem, _ string) error {
	f.released = append(f.released, items...)
	return nil
}

func (f *fakePRConversion) GetApprovedItemForPO(_ context.Context, prItemID string) (*requisition.ApprovedPRItemInfo, error) {
	if f.approved != nil {
		if it, ok := f.approved[prItemID]; ok {
			return it, nil
		}
	}
	return nil, requisition.ErrPRItemNotFound
}

type fakeSupplierPriceReader struct {
	quotes map[string]supplier.SupplierItemQuote
}

func (f *fakeSupplierPriceReader) GetPreferredPricesByItems(_ context.Context, _ []string, _ *string) (map[string]supplier.SupplierItemQuote, error) {
	return f.quotes, nil
}

func TestPO_NarcoticCategoryAndPharmacistRules(t *testing.T) {
	repo := newFakePORepo()
	narkotika := enums.MedicationTypeNarkotika
	keras := enums.MedicationTypeKeras
	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"fentanyl": {
				ItemID:         "fentanyl",
				Code:           "NAR-01",
				ItemType:       enums.ItemTypeMedication,
				MedicationType: &narkotika,
				IsActive:       true,
				Units:          []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), IsPurchaseUnit: true}},
			},
			"amox": {
				ItemID:         "amox",
				Code:           "OBT-01",
				ItemType:       enums.ItemTypeMedication,
				MedicationType: &keras,
				IsActive:       true,
				Units:          []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(100), IsPurchaseUnit: true}},
			},
		},
	}

	svc := NewService(repo, fakeSupplierReader{}, &fakePRConversion{}, cat, fakeStorageReader{})
	ctx := context.Background()

	// 1. Obat Narkotika tidak boleh dimasukkan ke PO REGULAR
	_, err := svc.CreateDraft(ctx, CreatePORequest{
		SupplierID:    "sup-1",
		OrderCategory: procurement.OrderCategoryRegular,
		OrderDate:     "2026-12-12",
		Items: []POItemRequest{
			{ItemID: "fentanyl", OrderedQty: decimal.NewFromInt(2), UnitPrice: decimal.NewFromInt(100000)},
		},
	}, "staff")
	if !errors.Is(err, ErrPOCategoryMismatch) {
		t.Fatalf("expected ErrPOCategoryMismatch, got %v", err)
	}

	// 2. PO NARCOTIC tanpa identitas apoteker boleh dibuat DRAFT, tapi ditolak saat Submit
	po, err := svc.CreateDraft(ctx, CreatePORequest{
		SupplierID:    "sup-1",
		OrderCategory: procurement.OrderCategoryNarcotic,
		OrderDate:     "2026-12-12",
		Items: []POItemRequest{
			{ItemID: "fentanyl", OrderedQty: decimal.NewFromInt(2), UnitPrice: decimal.NewFromInt(100000)},
		},
	}, "staff")
	if err != nil {
		t.Fatalf("CreateDraft NARCOTIC failed: %v", err)
	}

	if _, err := svc.Submit(ctx, po.ID, "staff"); !errors.Is(err, ErrPOPharmacistRequired) {
		t.Fatalf("expected ErrPOPharmacistRequired on submit without pharmacist, got %v", err)
	}

	// 3. Lengkapi Apoteker & SIPA -> Submit -> Approve -> Issue -> Partial & Full Receipt
	apName := "apt. Budi, S.Farm"
	sipa := "SIPA/2026/001"
	if _, err := svc.UpdateDraft(ctx, po.ID, UpdatePORequest{
		SupplierID:     "sup-1",
		OrderCategory:  procurement.OrderCategoryNarcotic,
		OrderDate:      "2026-12-12",
		PharmacistName: &apName,
		PharmacistSIPA: &sipa,
		Items: []POItemRequest{
			{ItemID: "fentanyl", OrderedQty: decimal.NewFromInt(5), UnitPrice: decimal.NewFromInt(100000)},
		},
	}, "staff"); err != nil {
		t.Fatalf("UpdateDraft failed: %v", err)
	}
	if _, err := svc.Submit(ctx, po.ID, "staff"); err != nil {
		t.Fatalf("Submit failed: %v", err)
	}
	if _, err := svc.Approve(ctx, po.ID, "manajer"); err != nil {
		t.Fatalf("Approve failed: %v", err)
	}
	issued, err := svc.Issue(ctx, po.ID, "pengadaan")
	if err != nil || issued.Status != POStatusIssued {
		t.Fatalf("Issue failed: %v", err)
	}

	poItemID := issued.Items[0].ID
	// Over-receive harus ditolak
	if _, err := svc.ApplyReceiptQuantities(ctx, ApplyReceiptCommand{
		POID:  po.ID,
		Lines: []ReceiptLineAllocation{{POItemID: poItemID, ReceivedQty: decimal.NewFromInt(6)}},
		Actor: "gudang",
	}); !errors.Is(err, ErrPOOverReceive) {
		t.Fatalf("expected ErrPOOverReceive, got %v", err)
	}

	// Partial receive 2 -> PARTIALLY_RECEIVED
	after1, err := svc.ApplyReceiptQuantities(ctx, ApplyReceiptCommand{
		POID:  po.ID,
		Lines: []ReceiptLineAllocation{{POItemID: poItemID, ReceivedQty: decimal.NewFromInt(2)}},
		Actor: "gudang",
	})
	if err != nil || after1.NewState != POStatusPartiallyReceived {
		t.Fatalf("expected PARTIALLY_RECEIVED, got %+v err=%v", after1, err)
	}

	// Remaining receive 3 -> RECEIVED
	after2, err := svc.ApplyReceiptQuantities(ctx, ApplyReceiptCommand{
		POID:  po.ID,
		Lines: []ReceiptLineAllocation{{POItemID: poItemID, ReceivedQty: decimal.NewFromInt(3)}},
		Actor: "gudang",
	})
	if err != nil || after2.NewState != POStatusReceived {
		t.Fatalf("expected RECEIVED, got %+v err=%v", after2, err)
	}
}

func TestToPOResponse_IncludesPRNumbers(t *testing.T) {
	pr1 := "PR-202612-0001"
	pr2 := "PR-202612-0002"
	prItem1 := "pri-1"
	prItem2 := "pri-2"
	prItem3 := "pri-3"

	po := &PurchaseOrder{
		ID:            "po-1",
		PONumber:      "PO-202612-0001",
		SupplierID:    "sup-1",
		OrderCategory: procurement.OrderCategoryRegular,
		OrderDate:     time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC),
		Status:        POStatusDraft,
		Items: []PurchaseOrderItem{
			{ID: "poi-1", PRItemID: &prItem1, PRNumber: &pr1, ItemID: "item-1", UnitID: "unit-1", UnitName: "Box"},
			{ID: "poi-2", PRItemID: &prItem2, PRNumber: &pr1, ItemID: "item-2", UnitID: "unit-1", UnitName: "Box"},
			{ID: "poi-3", PRItemID: &prItem3, PRNumber: &pr2, ItemID: "item-3", UnitID: "unit-1", UnitName: "Box"},
		},
	}

	resp := ToPOResponse(po)
	if len(resp.PRNumbers) != 2 || resp.PRNumbers[0] != pr1 || resp.PRNumbers[1] != pr2 {
		t.Fatalf("expected deduplicated header PRNumbers [%s, %s], got %v", pr1, pr2, resp.PRNumbers)
	}
	if resp.Items[0].PRNumber == nil || *resp.Items[0].PRNumber != pr1 {
		t.Fatalf("expected item[0].PRNumber = %q, got %v", pr1, resp.Items[0].PRNumber)
	}
	if resp.Items[2].PRNumber == nil || *resp.Items[2].PRNumber != pr2 {
		t.Fatalf("expected item[2].PRNumber = %q, got %v", pr2, resp.Items[2].PRNumber)
	}
}

func TestPO_PRDiffReleaseDiscountBoundsAndReturnQty(t *testing.T) {
	repo := newFakePORepo()
	prConv := &fakePRConversion{}
	keras := enums.MedicationTypeKeras
	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"amox": {
				ItemID:         "amox",
				Code:           "OBT-01",
				ItemType:       enums.ItemTypeMedication,
				MedicationType: &keras,
				IsActive:       true,
				Units:          []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(100), IsPurchaseUnit: true}},
			},
		},
	}

	svc := NewService(repo, fakeSupplierReader{}, prConv, cat, fakeStorageReader{}, WithMakerChecker(true))
	ctx := context.Background()

	// 1. DiscountPercent > 100 ditolak
	_, err := svc.CreateDraft(ctx, CreatePORequest{
		SupplierID:    "sup-1",
		OrderCategory: procurement.OrderCategoryRegular,
		OrderDate:     "2026-12-12",
		Items: []POItemRequest{
			{ItemID: "amox", OrderedQty: decimal.NewFromInt(5), UnitPrice: decimal.NewFromInt(10000), DiscountPercent: decimal.NewFromInt(110)},
		},
	}, "staff")
	if !errors.Is(err, ErrPOInvalidPriceOrDiscount) {
		t.Fatalf("expected ErrPOInvalidPriceOrDiscount for DiscountPercent > 100, got %v", err)
	}

	// 2. Buat PO dengan PR ref qty 10 -> UpdateDraft turun jadi 6 -> Cancel melepaskan sisa 6
	prItemID := "pri-10"
	po, err := svc.CreateDraft(ctx, CreatePORequest{
		SupplierID:    "sup-1",
		OrderCategory: procurement.OrderCategoryRegular,
		OrderDate:     "2026-12-12",
		Items: []POItemRequest{
			{PRItemID: &prItemID, ItemID: "amox", UnitID: "u-box", OrderedQty: decimal.NewFromInt(10), UnitPrice: decimal.NewFromInt(10000)},
		},
	}, "staff-1")
	if err != nil {
		t.Fatalf("CreateDraft with PR failed: %v", err)
	}
	if len(prConv.consumed) != 1 || !prConv.consumed[0].Quantity.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("expected initial PR consume 10, got %+v", prConv.consumed)
	}

	if _, err := svc.UpdateDraft(ctx, po.ID, UpdatePORequest{
		SupplierID:    "sup-1",
		OrderCategory: procurement.OrderCategoryRegular,
		OrderDate:     "2026-12-12",
		Items: []POItemRequest{
			{PRItemID: &prItemID, ItemID: "amox", UnitID: "u-box", OrderedQty: decimal.NewFromInt(6), UnitPrice: decimal.NewFromInt(10000)},
		},
	}, "staff-2"); err != nil {
		t.Fatalf("UpdateDraft reduce qty failed: %v", err)
	}
	if len(prConv.released) != 1 || !prConv.released[0].Quantity.Equal(decimal.NewFromInt(4)) {
		t.Fatalf("expected PR release 4 on UpdateDraft, got %+v", prConv.released)
	}

	// Submit oleh staff-2 -> Approve oleh staff-2 harus diblokir (maker-checker checks UpdatedBy/SubmittedBy)
	if _, err := svc.Submit(ctx, po.ID, "staff-2"); err != nil {
		t.Fatalf("Submit failed: %v", err)
	}
	if _, err := svc.Approve(ctx, po.ID, "staff-2"); !errors.Is(err, ErrPOMakerCheckerViolation) {
		t.Fatalf("expected ErrPOMakerCheckerViolation when submitter approves PO, got %v", err)
	}

	// Cancel saat APPROVED melepaskan sisa 6 dari PR
	if _, err := svc.Approve(ctx, po.ID, "approver"); err != nil {
		t.Fatalf("Approve failed: %v", err)
	}
	if _, err := svc.Cancel(ctx, po.ID, "batal po", "approver"); err != nil {
		t.Fatalf("Cancel failed: %v", err)
	}
	if len(prConv.released) != 2 || !prConv.released[1].Quantity.Equal(decimal.NewFromInt(6)) {
		t.Fatalf("expected PR release 6 on Cancel, got %+v", prConv.released)
	}

	// 3. ApplyReturnQuantities melebihi received_qty ditolak
	po2, err := svc.CreateDraft(ctx, CreatePORequest{
		SupplierID:    "sup-1",
		OrderCategory: procurement.OrderCategoryRegular,
		OrderDate:     "2026-12-12",
		Items:         []POItemRequest{{ItemID: "amox", OrderedQty: decimal.NewFromInt(5), UnitPrice: decimal.NewFromInt(10000)}},
	}, "staff-1")
	if err != nil {
		t.Fatalf("CreateDraft po2 failed: %v", err)
	}
	if _, err := svc.Submit(ctx, po2.ID, "staff-1"); err != nil {
		t.Fatalf("Submit po2 failed: %v", err)
	}
	if _, err := svc.Approve(ctx, po2.ID, "manajer"); err != nil {
		t.Fatalf("Approve po2 failed: %v", err)
	}
	if _, err := svc.Issue(ctx, po2.ID, "pengadaan"); err != nil {
		t.Fatalf("Issue po2 failed: %v", err)
	}
	po2ItemID := po2.Items[0].ID
	if _, err := svc.ApplyReceiptQuantities(ctx, ApplyReceiptCommand{
		POID:  po2.ID,
		Lines: []ReceiptLineAllocation{{POItemID: po2ItemID, ReceivedQty: decimal.NewFromInt(4)}},
		Actor: "gudang",
	}); err != nil {
		t.Fatalf("ApplyReceiptQuantities failed: %v", err)
	}
	if err := svc.ApplyReturnQuantities(ctx, []ReturnLineAllocation{{POItemID: po2ItemID, ReturnedQty: decimal.NewFromInt(5)}}, "gudang"); !errors.Is(err, ErrPOOverReturn) {
		t.Fatalf("expected ErrPOOverReturn, got %v", err)
	}
	if err := svc.ApplyReturnQuantities(ctx, []ReturnLineAllocation{{POItemID: po2ItemID, ReturnedQty: decimal.NewFromInt(2)}}, "gudang"); err != nil {
		t.Fatalf("ApplyReturnQuantities failed: %v", err)
	}
}

func TestPO_TieredDiscountBonusAdditionalCostsWorkbenchAndCloseAndNew(t *testing.T) {
	repo := newFakePORepo()
	narkotika := enums.MedicationTypeNarkotika
	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"amox": {
				ItemID:   "amox",
				Code:     "AMX",
				Name:     "Amoxicillin",
				ItemType: enums.ItemTypeMedication,
				IsActive: true,
				Units:    []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), IsPurchaseUnit: true}},
			},
			"morphin": {
				ItemID:         "morphin",
				Code:           "MRP",
				Name:           "Morphine",
				ItemType:       enums.ItemTypeMedication,
				MedicationType: &narkotika,
				IsActive:       true,
				Units:          []procurement.CatalogUnitInfo{{UnitID: "u-amp", UnitName: "Ampul", ConversionFactor: decimal.NewFromInt(1), IsPurchaseUnit: true}},
			},
		},
	}
	prConv := &fakePRConversion{
		approved: map[string]*requisition.ApprovedPRItemInfo{
			"pri-1": {PRItemID: "pri-1", PRID: "pr-1", PRNumber: "PR/01", ItemID: "amox", UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), RemainingQty: decimal.NewFromInt(10)},
			"pri-2": {PRItemID: "pri-2", PRID: "pr-1", PRNumber: "PR/01", ItemID: "morphin", UnitID: "u-amp", UnitName: "Ampul", ConversionFactor: decimal.NewFromInt(1), RemainingQty: decimal.NewFromInt(5)},
		},
	}
	prices := &fakeSupplierPriceReader{
		quotes: map[string]supplier.SupplierItemQuote{
			"amox": {SupplierID: "sup-2", ItemID: "amox", UnitPrice: decimal.NewFromInt(9000), Discount1Percent: decimal.NewFromInt(5)},
		},
	}
	svc := NewService(repo, fakeSupplierReader{}, prConv, cat, fakeStorageReader{}, WithSupplierPriceReader(prices))
	ctx := context.Background()

	// 1. Tiered discount + bonus + additional costs:
	// 2 box @ 10000 = 20000 -> disc1 10% (2000) -> 18000 -> disc2 5% (900) -> 17100 + tax 10% (1710) = 18810
	// + bonus 1 box (forced 0) + ongkir 5000 => total 23810
	po, err := svc.CreateDraft(ctx, CreatePORequest{
		SupplierID:    "sup-1",
		OrderCategory: procurement.OrderCategoryRegular,
		OrderDate:     "2026-12-15",
		DeliveryTerm:  DeliveryTermBuyerWarehouse,
		Items: []POItemRequest{
			{ItemID: "amox", OrderedQty: decimal.NewFromInt(2), UnitPrice: decimal.NewFromInt(10000), DiscountPercent: decimal.NewFromInt(10), Discount2Percent: decimal.NewFromInt(5), TaxPercent: decimal.NewFromInt(10)},
			{ItemID: "amox", OrderedQty: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(10000), IsBonus: true},
		},
		AdditionalCosts: []POAdditionalCostRequest{
			{CostType: "ONGKIR", Description: "Ongkos Kirim Ekspedisi", Amount: decimal.NewFromInt(5000)},
		},
	}, "staff-1")
	if err != nil {
		t.Fatalf("CreateDraft failed: %v", err)
	}
	if !po.DiscountAmount.Equal(decimal.NewFromInt(2900)) || !po.AdditionalCostAmount.Equal(decimal.NewFromInt(5000)) || !po.TotalAmount.Equal(decimal.NewFromInt(23810)) {
		t.Fatalf("unexpected tiered/bonus/cost totals: disc=%s add=%s total=%s", po.DiscountAmount, po.AdditionalCostAmount, po.TotalAmount)
	}
	if !po.Items[1].LineTotal.IsZero() || !po.Items[1].IsBonus {
		t.Fatalf("expected bonus line to have LineTotal=0, got %+v", po.Items[1])
	}

	// 2. Workbench auto-split: regular item + narcotic item -> 2 distinct Draft POs
	wbRes, err := svc.CreateFromPRWorkbench(ctx, CreatePOFromWorkbenchRequest{
		OrderDate: "2026-12-15",
		Items: []WorkbenchConvertItemRequest{
			{PRItemID: "pri-1", SupplierID: "sup-1", OrderQty: decimal.NewFromInt(4), UnitPrice: decimal.NewFromInt(10000)},
			{PRItemID: "pri-2", SupplierID: "sup-1", OrderQty: decimal.NewFromInt(2), UnitPrice: decimal.NewFromInt(25000)},
		},
	}, "staff-1")
	if err != nil || wbRes.GroupCount != 2 {
		t.Fatalf("expected 2 auto-split POs from workbench, got err=%v count=%v", err, wbRes)
	}

	// 3. Close & New PO on issued partial PO
	_, _ = svc.Submit(ctx, po.ID, "staff-1")
	_, _ = svc.Approve(ctx, po.ID, "approver-1")
	_, _ = svc.Issue(ctx, po.ID, "staff-1")
	newSup := "sup-2"
	cRes, err := svc.CloseAndNew(ctx, po.ID, CloseAndNewPORequest{
		CloseReasonCode: POCloseReasonSupplierDelay,
		CloseReason:     "Supplier terlambat mengirim barang",
		NewSupplierID:   &newSup,
		UseLatestPrice:  true,
	}, "staff-2")
	if err != nil {
		t.Fatalf("CloseAndNew failed: %v", err)
	}
	if cRes.ClosedPO.Status != POStatusClosed || cRes.ClosedPO.ReplacedByPOID == nil || *cRes.ClosedPO.ReplacedByPOID != cRes.NewPO.ID {
		t.Fatalf("unexpected closed PO link: %+v", cRes.ClosedPO)
	}
	if cRes.NewPO.Status != POStatusDraft || cRes.NewPO.SupplierID != "sup-2" {
		t.Fatalf("expected Draft replacement PO with sup-2, got %+v", cRes.NewPO)
	}
	foundPaidLatest := false
	for _, it := range cRes.NewPO.Items {
		if !it.IsBonus && it.UnitPrice.Equal(decimal.NewFromInt(9000)) {
			foundPaidLatest = true
		}
	}
	if !foundPaidLatest {
		t.Fatalf("expected non-bonus item in replacement PO with latest price 9000, got %+v", cRes.NewPO.Items)
	}
}

func TestCreateAndUpdateDraft_StructuredPaymentTerms(t *testing.T) {
	repo := newFakePORepo()
	cat := &fakeCatalogReader{
		items: map[string]*procurement.CatalogItemInfo{
			"amox": {
				ItemID:   "amox",
				Code:     "AMX",
				Name:     "Amoxicillin",
				ItemType: enums.ItemTypeMedication,
				IsActive: true,
				Units:    []procurement.CatalogUnitInfo{{UnitID: "u-box", UnitName: "Box", ConversionFactor: decimal.NewFromInt(10), IsPurchaseUnit: true}},
			},
		},
	}
	svc := NewService(repo, fakeSupplierReader{}, &fakePRConversion{}, cat, fakeStorageReader{})
	ctx := context.Background()

	// 1. Validation failures
	badCases := []struct {
		name  string
		terms []POPaymentTermRequest
	}{
		{
			name:  "only one term",
			terms: []POPaymentTermRequest{{TermName: "Penuh", Percentage: decimal.NewFromInt(100), DueTrigger: PaymentTermTriggerAfterInvoice, DueDays: 30}},
		},
		{
			name: "sum not 100",
			terms: []POPaymentTermRequest{
				{TermName: "DP", Percentage: decimal.NewFromInt(30), DueTrigger: PaymentTermTriggerOnPOIssue},
				{TermName: "Pelunasan", Percentage: decimal.NewFromInt(60), DueTrigger: PaymentTermTriggerAfterInvoice, DueDays: 30},
			},
		},
		{
			name: "zero percentage",
			terms: []POPaymentTermRequest{
				{TermName: "DP", Percentage: decimal.Zero, DueTrigger: PaymentTermTriggerOnPOIssue},
				{TermName: "Pelunasan", Percentage: decimal.NewFromInt(100), DueTrigger: PaymentTermTriggerAfterInvoice, DueDays: 30},
			},
		},
		{
			name: "fixed date missing due_date",
			terms: []POPaymentTermRequest{
				{TermName: "DP", Percentage: decimal.NewFromInt(50), DueTrigger: PaymentTermTriggerFixedDate},
				{TermName: "Pelunasan", Percentage: decimal.NewFromInt(50), DueTrigger: PaymentTermTriggerAfterInvoice, DueDays: 30},
			},
		},
	}
	for _, tc := range badCases {
		_, err := svc.CreateDraft(ctx, CreatePORequest{
			SupplierID:          "sup-1",
			OrderCategory:       procurement.OrderCategoryRegular,
			OrderDate:           "2026-12-20",
			UseInstallmentTerms: true,
			PaymentTerms:        tc.terms,
			Items:               []POItemRequest{{ItemID: "amox", OrderedQty: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(10000)}},
		}, "staff-1")
		if !errors.Is(err, ErrPOInvalidPaymentTerms) {
			t.Fatalf("%s: expected ErrPOInvalidPaymentTerms, got %v", tc.name, err)
		}
	}

	// 2. Valid 3x split with non-divisible total to verify rounding reconciliation (33333.33)
	// 33.33% = 11109.998889 -> 11110.00
	// 33.33% = 11109.998889 -> 11110.00
	// 33.34% (last) = 33333.33 - 22220.00 = 11113.33
	po, err := svc.CreateDraft(ctx, CreatePORequest{
		SupplierID:          "sup-1",
		OrderCategory:       procurement.OrderCategoryRegular,
		OrderDate:           "2026-12-20",
		UseInstallmentTerms: true,
		PaymentTerms: []POPaymentTermRequest{
			{TermName: "Termin 1 (DP)", Percentage: decimal.RequireFromString("33.33"), DueTrigger: PaymentTermTriggerOnPOIssue, DueDays: 0},
			{TermName: "Termin 2 (BAST)", Percentage: decimal.RequireFromString("33.33"), DueTrigger: PaymentTermTriggerOnDelivery, DueDays: 7},
			{TermName: "Termin 3 (Pelunasan)", Percentage: decimal.RequireFromString("33.34"), DueTrigger: PaymentTermTriggerAfterInvoice, DueDays: 30},
		},
		Items: []POItemRequest{{ItemID: "amox", OrderedQty: decimal.NewFromInt(1), UnitPrice: decimal.RequireFromString("33333.33")}},
	}, "staff-1")
	if err != nil {
		t.Fatalf("CreateDraft 3x payment terms failed: %v", err)
	}
	if len(po.PaymentTerms) != 3 {
		t.Fatalf("expected 3 payment terms, got %d", len(po.PaymentTerms))
	}
	sumAmt := decimal.Zero
	for i, pt := range po.PaymentTerms {
		if pt.TermSequence != i+1 {
			t.Fatalf("expected sequence %d, got %d", i+1, pt.TermSequence)
		}
		sumAmt = sumAmt.Add(pt.Amount)
	}
	if !sumAmt.Equal(po.TotalAmount) {
		t.Fatalf("payment terms sum %s != PO total %s", sumAmt, po.TotalAmount)
	}

	// 3. Disabling use_installment_terms clears schedule on UpdateDraft
	cleared, err := svc.UpdateDraft(ctx, po.ID, UpdatePORequest{
		SupplierID:          "sup-1",
		OrderCategory:       procurement.OrderCategoryRegular,
		OrderDate:           "2026-12-20",
		UseInstallmentTerms: false,
		PaymentTerms:        []POPaymentTermRequest{{TermName: "Ignored", Percentage: decimal.NewFromInt(10)}},
		Items:               []POItemRequest{{ItemID: "amox", OrderedQty: decimal.NewFromInt(1), UnitPrice: decimal.RequireFromString("33333.33")}},
	}, "staff-1")
	if err != nil {
		t.Fatalf("UpdateDraft disabling installments failed: %v", err)
	}
	if len(cleared.PaymentTerms) != 0 {
		t.Fatalf("expected 0 payment terms when disabled, got %d", len(cleared.PaymentTerms))
	}

	// 4. CloseAndNew clones & recalculates payment terms for replacement PO
	withTerms, err := svc.UpdateDraft(ctx, po.ID, UpdatePORequest{
		SupplierID:          "sup-1",
		OrderCategory:       procurement.OrderCategoryRegular,
		OrderDate:           "2026-12-20",
		UseInstallmentTerms: true,
		PaymentTerms: []POPaymentTermRequest{
			{TermName: "DP", Percentage: decimal.NewFromInt(30), DueTrigger: PaymentTermTriggerOnPOIssue},
			{TermName: "BAST", Percentage: decimal.NewFromInt(40), DueTrigger: PaymentTermTriggerOnDelivery},
			{TermName: "Final", Percentage: decimal.NewFromInt(30), DueTrigger: PaymentTermTriggerAfterInvoice, DueDays: 30},
		},
		Items: []POItemRequest{{ItemID: "amox", OrderedQty: decimal.NewFromInt(2), UnitPrice: decimal.NewFromInt(10000)}},
	}, "staff-1")
	if err != nil {
		t.Fatalf("UpdateDraft re-enabling 3x terms failed: %v", err)
	}
	_, _ = svc.Submit(ctx, withTerms.ID, "staff-1")
	_, _ = svc.Approve(ctx, withTerms.ID, "approver-1")
	_, _ = svc.Issue(ctx, withTerms.ID, "staff-1")
	cRes, err := svc.CloseAndNew(ctx, withTerms.ID, CloseAndNewPORequest{
		CloseReasonCode: POCloseReasonSupplierDelay,
		CloseReason:     "Ganti pemasok",
	}, "staff-2")
	if err != nil {
		t.Fatalf("CloseAndNew failed: %v", err)
	}
	if len(cRes.NewPO.PaymentTerms) != 3 {
		t.Fatalf("expected 3 cloned payment terms on replacement PO, got %d", len(cRes.NewPO.PaymentTerms))
	}
	clonedSum := decimal.Zero
	for _, pt := range cRes.NewPO.PaymentTerms {
		clonedSum = clonedSum.Add(pt.Amount)
	}
	if !clonedSum.Equal(cRes.NewPO.TotalAmount) {
		t.Fatalf("cloned terms sum %s != new PO total %s", clonedSum, cRes.NewPO.TotalAmount)
	}
}
