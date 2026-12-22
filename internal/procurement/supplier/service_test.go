package supplier

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"hosim-go/internal/procurement"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

type fakeSupplierRepo struct {
	items         map[string]*Supplier
	supplierItems map[string]*SupplierItem
}

func newFakeSupplierRepo() *fakeSupplierRepo {
	return &fakeSupplierRepo{
		items:         make(map[string]*Supplier),
		supplierItems: make(map[string]*SupplierItem),
	}
}

type fakeActivePOChecker struct {
	hasPO map[string]bool
}

func (f *fakeActivePOChecker) HasActiveBySupplier(_ context.Context, supplierID string) (bool, error) {
	return f.hasPO[supplierID], nil
}

func (f *fakeSupplierRepo) Create(_ context.Context, s *Supplier) error {
	if s.ID == "" {
		s.ID = uuid.NewV7().String()
	}
	cp := *s
	f.items[s.ID] = &cp
	return nil
}

func (f *fakeSupplierRepo) Update(_ context.Context, s *Supplier) error {
	cp := *s
	f.items[s.ID] = &cp
	return nil
}

func (f *fakeSupplierRepo) SoftDelete(_ context.Context, id, _ string) error {
	delete(f.items, id)
	return nil
}

func (f *fakeSupplierRepo) FindByID(_ context.Context, id string) (*Supplier, error) {
	s, ok := f.items[id]
	if !ok {
		return nil, ErrSupplierNotFound
	}
	cp := *s
	return &cp, nil
}

func (f *fakeSupplierRepo) FindByIDForUpdate(ctx context.Context, id string) (*Supplier, error) {
	return f.FindByID(ctx, id)
}

func (f *fakeSupplierRepo) FindByIDs(_ context.Context, ids []string) ([]Supplier, error) {
	var out []Supplier
	for _, id := range ids {
		if s, ok := f.items[id]; ok {
			out = append(out, *s)
		}
	}
	return out, nil
}

func (f *fakeSupplierRepo) FindByCode(_ context.Context, code string) (*Supplier, error) {
	for _, s := range f.items {
		if s.Code == code {
			cp := *s
			return &cp, nil
		}
	}
	return nil, ErrSupplierNotFound
}

func (f *fakeSupplierRepo) List(_ context.Context, _ ListParams) ([]Supplier, int64, error) {
	var out []Supplier
	for _, s := range f.items {
		out = append(out, *s)
	}
	return out, int64(len(out)), nil
}

type fakeAccountVerifier struct {
	validCodes map[string]enums.AccountType
}

func (f *fakeAccountVerifier) ResolvePostableAccountByCode(_ context.Context, code string) (*procurement.COAAccountInfo, error) {
	accType, ok := f.validCodes[code]
	if !ok {
		return nil, procurement.ErrAccountNotPostable
	}
	return &procurement.COAAccountInfo{
		ID:          "coa-" + code,
		Code:        code,
		Name:        "Akun " + code,
		AccountType: accType,
		IsActive:    true,
		IsPostable:  true,
	}, nil
}

func TestSupplierService_CreateValidateAndDelete(t *testing.T) {
	repo := newFakeSupplierRepo()
	poChecker := &fakeActivePOChecker{hasPO: make(map[string]bool)}
	verifier := &fakeAccountVerifier{validCodes: map[string]enums.AccountType{
		"2110": enums.AccountTypeLiability,
		"1110": enums.AccountTypeAsset,
	}}
	svc := NewService(repo, verifier, WithActivePOChecker(poChecker))
	ctx := context.Background()

	// 1. PBF tanpa izin PBF harus ditolak
	_, err := svc.Create(ctx, CreateSupplierRequest{
		Code:         "PBF-01",
		Name:         "PT Kimia Farma Trading",
		SupplierType: SupplierTypePBFFarmasi,
	}, "admin")
	if !errors.Is(err, ErrPBFLicenseRequired) {
		t.Fatalf("expected ErrPBFLicenseRequired, got %v", err)
	}

	// 2. COA tidak valid harus ditolak
	lic := "PBF-123/2026"
	_, err = svc.Create(ctx, CreateSupplierRequest{
		Code:             "PBF-01",
		Name:             "PT Kimia Farma Trading",
		SupplierType:     SupplierTypePBFFarmasi,
		PBFLicenseNumber: &lic,
		PayableCOACode:   "9999",
	}, "admin")
	if !errors.Is(err, procurement.ErrAccountNotPostable) {
		t.Fatalf("expected ErrAccountNotPostable, got %v", err)
	}

	// 2b. COA non-LIABILITY harus ditolak
	_, err = svc.Create(ctx, CreateSupplierRequest{
		Code:             "PBF-01",
		Name:             "PT Kimia Farma Trading",
		SupplierType:     SupplierTypePBFFarmasi,
		PBFLicenseNumber: &lic,
		PayableCOACode:   "1110",
	}, "admin")
	if !errors.Is(err, procurement.ErrInvalidAccountType) {
		t.Fatalf("expected ErrInvalidAccountType, got %v", err)
	}

	// 3. Sukses buat supplier dengan default COA 2110
	created, err := svc.Create(ctx, CreateSupplierRequest{
		Code:             "pbf-01",
		Name:             "PT Kimia Farma Trading",
		SupplierType:     SupplierTypePBFFarmasi,
		PBFLicenseNumber: &lic,
		IsPKP:            true,
	}, "admin")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.Code != "PBF-01" || created.PayableCOACode != "2110" {
		t.Fatalf("unexpected created supplier: %+v", created)
	}

	// 4. Hapus saat masih punya PO aktif ditolak
	poChecker.hasPO[created.ID] = true
	if err := svc.Delete(ctx, created.ID, "admin"); !errors.Is(err, ErrSupplierHasActivePO) {
		t.Fatalf("expected ErrSupplierHasActivePO, got %v", err)
	}

	// 5. Setelah tidak ada PO aktif, soft delete berhasil
	poChecker.hasPO[created.ID] = false
	if err := svc.Delete(ctx, created.ID, "admin"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
}

func (f *fakeSupplierRepo) CreateSupplierItem(_ context.Context, si *SupplierItem) error {
	if si.ID == "" {
		si.ID = uuid.NewV7().String()
	}
	cp := *si
	f.supplierItems[si.ID] = &cp
	return nil
}

func (f *fakeSupplierRepo) UpdateSupplierItem(_ context.Context, si *SupplierItem) error {
	cp := *si
	f.supplierItems[si.ID] = &cp
	return nil
}

func (f *fakeSupplierRepo) SoftDeleteSupplierItem(_ context.Context, id, _ string) error {
	delete(f.supplierItems, id)
	return nil
}

func (f *fakeSupplierRepo) FindSupplierItemByID(_ context.Context, id string) (*SupplierItem, error) {
	si, ok := f.supplierItems[id]
	if !ok {
		return nil, ErrSupplierItemNotFound
	}
	cp := *si
	return &cp, nil
}

func (f *fakeSupplierRepo) FindSupplierItemBySupplierAndItem(_ context.Context, supplierID, itemID string) (*SupplierItem, error) {
	for _, si := range f.supplierItems {
		if si.SupplierID == supplierID && si.ItemID == itemID {
			cp := *si
			return &cp, nil
		}
	}
	return nil, ErrSupplierItemNotFound
}

func (f *fakeSupplierRepo) ClearPreferredByItemExcept(_ context.Context, itemID, exceptID, _ string) error {
	for _, si := range f.supplierItems {
		if si.ItemID == itemID && si.ID != exceptID {
			si.IsPreferred = false
		}
	}
	return nil
}

func (f *fakeSupplierRepo) ListSupplierItems(_ context.Context, params SupplierItemListParams) ([]SupplierItemResponse, int64, error) {
	out := make([]SupplierItemResponse, 0)
	for _, si := range f.supplierItems {
		if params.SupplierID != "" && si.SupplierID != params.SupplierID {
			continue
		}
		if params.ItemID != "" && si.ItemID != params.ItemID {
			continue
		}
		res := ToSupplierItemResponse(si)
		if s, ok := f.items[si.SupplierID]; ok {
			res.SupplierCode = s.Code
			res.SupplierName = s.Name
		}
		out = append(out, res)
	}
	return out, int64(len(out)), nil
}

func (f *fakeSupplierRepo) FindBestQuotesByItems(_ context.Context, itemIDs []string, supplierID *string) (map[string]SupplierItemQuote, error) {
	want := make(map[string]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		want[id] = struct{}{}
	}
	out := make(map[string]SupplierItemQuote)
	for _, si := range f.supplierItems {
		if !si.IsActive {
			continue
		}
		if _, ok := want[si.ItemID]; !ok {
			continue
		}
		if supplierID != nil && *supplierID != "" && si.SupplierID != *supplierID {
			continue
		}
		existing, ok := out[si.ItemID]
		if !ok || (si.IsPreferred && !existing.IsPreferred) || si.UnitPrice.LessThan(existing.UnitPrice) {
			q := SupplierItemQuote{
				SupplierItemID:   si.ID,
				SupplierID:       si.SupplierID,
				ItemID:           si.ItemID,
				UnitID:           si.UnitID,
				SupplierItemCode: si.SupplierItemCode,
				SupplierItemName: si.SupplierItemName,
				UnitPrice:        si.UnitPrice,
				Discount1Percent: si.Discount1Percent,
				Discount2Percent: si.Discount2Percent,
				LeadTimeDays:     si.LeadTimeDays,
				MinOrderQty:      si.MinOrderQty,
				IsPreferred:      si.IsPreferred,
			}
			if s, sok := f.items[si.SupplierID]; sok {
				q.SupplierCode = s.Code
				q.SupplierName = s.Name
			}
			out[si.ItemID] = q
		}
	}
	return out, nil
}

func TestSupplierService_SupplierItemsPreferredQuote(t *testing.T) {
	repo := newFakeSupplierRepo()
	verifier := &fakeAccountVerifier{validCodes: map[string]enums.AccountType{"2110": enums.AccountTypeLiability}}
	svc := NewService(repo, verifier)
	ctx := context.Background()

	lic1, lic2 := "PBF-01", "PBF-02"
	s1, err := svc.Create(ctx, CreateSupplierRequest{Code: "PBF-1", Name: "PBF A", SupplierType: SupplierTypePBFFarmasi, PBFLicenseNumber: &lic1}, "admin")
	if err != nil {
		t.Fatalf("create supplier 1: %v", err)
	}
	s2, err := svc.Create(ctx, CreateSupplierRequest{Code: "PBF-2", Name: "PBF B", SupplierType: SupplierTypePBFFarmasi, PBFLicenseNumber: &lic2}, "admin")
	if err != nil {
		t.Fatalf("create supplier 2: %v", err)
	}

	first, err := svc.CreateSupplierItem(ctx, UpsertSupplierItemRequest{
		SupplierID:       s1.ID,
		ItemID:           "item-paracetamol",
		UnitPrice:        decimal.NewFromInt(12000),
		Discount1Percent: decimal.NewFromInt(5),
		IsPreferred:      true,
	}, "admin")
	if err != nil {
		t.Fatalf("create supplier item 1: %v", err)
	}
	if _, err := svc.CreateSupplierItem(ctx, UpsertSupplierItemRequest{
		SupplierID:  s1.ID,
		ItemID:      "item-paracetamol",
		UnitPrice:   decimal.NewFromInt(12000),
		IsPreferred: true,
	}, "admin"); !errors.Is(err, ErrDuplicateSupplierItem) {
		t.Fatalf("expected ErrDuplicateSupplierItem, got %v", err)
	}

	second, err := svc.CreateSupplierItem(ctx, UpsertSupplierItemRequest{
		SupplierID:  s2.ID,
		ItemID:      "item-paracetamol",
		UnitPrice:   decimal.NewFromInt(11500),
		IsPreferred: true,
	}, "admin")
	if err != nil {
		t.Fatalf("create supplier item 2: %v", err)
	}

	quotes, err := svc.GetPreferredPricesByItems(ctx, []string{"item-paracetamol"}, nil)
	if err != nil {
		t.Fatalf("GetPreferredPricesByItems: %v", err)
	}
	if q := quotes["item-paracetamol"]; q.SupplierID != s2.ID || q.SupplierItemID != second.ID {
		t.Fatalf("expected preferred quote from s2, got %+v", q)
	}
	if got1, _ := svc.GetSupplierItemByID(ctx, first.ID); got1.IsPreferred {
		t.Fatalf("expected first supplier item preference cleared when second became preferred")
	}
}
