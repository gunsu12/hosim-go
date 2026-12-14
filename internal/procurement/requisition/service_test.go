package requisition

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	"hosim-go/internal/procurement"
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
		if it.PurchaseRequisitionID == prID && it.OrderedQty.LessThan(it.RequestedQty) {
			count++
		}
	}
	return count, nil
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
