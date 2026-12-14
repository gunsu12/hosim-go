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
}

func (f *fakePRConversion) ConsumeForPO(_ context.Context, items []requisition.ConsumeItem, _ string) error {
	f.consumed = append(f.consumed, items...)
	return nil
}

func (f *fakePRConversion) ReleaseForPO(_ context.Context, items []requisition.ConsumeItem, _ string) error {
	f.released = append(f.released, items...)
	return nil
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
