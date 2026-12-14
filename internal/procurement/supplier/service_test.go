package supplier

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"hosim-go/internal/procurement"
	"hosim-go/pkg/enums"
)

type fakeSupplierRepo struct {
	items map[string]*Supplier
}

func newFakeSupplierRepo() *fakeSupplierRepo {
	return &fakeSupplierRepo{
		items: make(map[string]*Supplier),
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
