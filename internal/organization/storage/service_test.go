package storage

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"hosim-go/internal/audit"
	"hosim-go/pkg/enums"
)

type fakeStorageRepo struct {
	items             map[string]*Storage
	nextID            int
	linkedServiceUnit map[string]int64
}

func newFakeStorageRepo() *fakeStorageRepo {
	return &fakeStorageRepo{
		items:             map[string]*Storage{},
		linkedServiceUnit: map[string]int64{},
	}
}

func (f *fakeStorageRepo) List(_ context.Context, _ ListParams) ([]Storage, int64, error) {
	out := make([]Storage, 0, len(f.items))
	for _, s := range f.items {
		cp := *s
		out = append(out, cp)
	}
	return out, int64(len(out)), nil
}

func (f *fakeStorageRepo) FindByID(_ context.Context, id string) (*Storage, error) {
	s, ok := f.items[id]
	if !ok {
		return nil, ErrStorageNotFound
	}
	cp := *s
	if s.StorageParentID != nil {
		if p, ok := f.items[*s.StorageParentID]; ok {
			pcp := *p
			cp.StorageParent = &pcp
		}
	}
	return &cp, nil
}

func (f *fakeStorageRepo) FindByIDForUpdate(ctx context.Context, id string) (*Storage, error) {
	return f.FindByID(ctx, id)
}

func (f *fakeStorageRepo) Create(_ context.Context, s *Storage) error {
	f.nextID++
	if s.ID == "" {
		s.ID = "st-" + string(rune('0'+f.nextID))
	}
	cp := *s
	f.items[cp.ID] = &cp
	return nil
}

func (f *fakeStorageRepo) Update(_ context.Context, s *Storage) error {
	if _, ok := f.items[s.ID]; !ok {
		return ErrStorageNotFound
	}
	cp := *s
	f.items[s.ID] = &cp
	return nil
}

func (f *fakeStorageRepo) SoftDelete(_ context.Context, id string, _ string) error {
	if _, ok := f.items[id]; !ok {
		return ErrStorageNotFound
	}
	delete(f.items, id)
	return nil
}

func (f *fakeStorageRepo) CountActiveChildren(_ context.Context, parentID string) (int64, error) {
	var n int64
	for _, s := range f.items {
		if s.StorageParentID != nil && *s.StorageParentID == parentID {
			n++
		}
	}
	return n, nil
}

func (f *fakeStorageRepo) CountActiveByType(_ context.Context, storageType enums.StorageType) (int64, error) {
	var n int64
	for _, s := range f.items {
		if s.Type == storageType {
			n++
		}
	}
	return n, nil
}

func (f *fakeStorageRepo) CountLinkedServiceUnits(_ context.Context, storageID string) (int64, error) {
	return f.linkedServiceUnit[storageID], nil
}

func (f *fakeStorageRepo) LockHierarchy(_ context.Context) error {
	return nil
}

type fakeStockChecker struct {
	hasStock map[string]bool
	hasDist  map[string]bool
}

func (c *fakeStockChecker) HasActiveStockBalance(_ context.Context, storageID string) (bool, error) {
	return c.hasStock[storageID], nil
}

func (c *fakeStockChecker) HasActiveDistribution(_ context.Context, storageID string) (bool, error) {
	return c.hasDist[storageID], nil
}

type fakeAuditWriter struct {
	entries []audit.AuditEntry
}

func (w *fakeAuditWriter) Write(_ context.Context, entry audit.AuditEntry) error {
	w.entries = append(w.entries, entry)
	return nil
}

type fakeTxManager struct{}

func (fakeTxManager) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

func TestCreateStorage_SuccessAndValidation(t *testing.T) {
	repo := newFakeStorageRepo()
	svc := NewService(repo, WithTransactionManager(fakeTxManager{}))
	ctx := context.Background()

	// Valid create
	created, err := svc.CreateStorage(ctx, CreateStorageRequest{
		Name:     "  Gudang Sentral  ",
		Type:     enums.StorageTypeCentral,
		Capacity: 500,
		Location: " Gedung A Lt. 1 ",
	}, "admin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if created.Name != "Gudang Sentral" || created.Location != "Gedung A Lt. 1" {
		t.Fatalf("expected trimmed fields, got %+v", created)
	}
	if created.IsVirtualStorage {
		t.Fatalf("expected central storage IsVirtualStorage=false, got true")
	}

	// Valid virtual storage automatically gets IsVirtualStorage=true
	virt, err := svc.CreateStorage(ctx, CreateStorageRequest{
		Name:     "Virtual Transit A",
		Type:     enums.StorageTypeVirtual,
		Capacity: 0,
		Location: "Virtual",
	}, "admin")
	if err != nil {
		t.Fatalf("unexpected error creating virtual storage: %v", err)
	}
	if !virt.IsVirtualStorage {
		t.Fatalf("expected virtual storage IsVirtualStorage=true, got false")
	}

	tests := []struct {
		name string
		req  CreateStorageRequest
		want error
	}{
		{"empty name", CreateStorageRequest{Name: "   ", Type: enums.StorageTypeCentral, Location: "A"}, ErrNameRequired},
		{"empty location", CreateStorageRequest{Name: "X", Type: enums.StorageTypeCentral, Location: "  "}, ErrLocationRequired},
		{"invalid type", CreateStorageRequest{Name: "X", Type: enums.StorageType("unknown"), Location: "A"}, ErrInvalidStorageType},
		{"negative capacity", CreateStorageRequest{Name: "X", Type: enums.StorageTypeDepo, Capacity: -1, Location: "A"}, ErrInvalidCapacity},
		{"NaN capacity", CreateStorageRequest{Name: "X", Type: enums.StorageTypeDepo, Capacity: math.NaN(), Location: "A"}, ErrInvalidCapacity},
		{"missing parent", CreateStorageRequest{Name: "X", Type: enums.StorageTypeDepo, Location: "A", StorageParentID: strPtr("missing")}, ErrParentNotFound},
		{"central with virtual flag true", CreateStorageRequest{Name: "X", Type: enums.StorageTypeCentral, Location: "A", IsVirtualStorage: boolPtr(true)}, ErrInvalidVirtualStorageFlag},
		{"virtual with virtual flag false", CreateStorageRequest{Name: "X", Type: enums.StorageTypeVirtual, Location: "A", IsVirtualStorage: boolPtr(false)}, ErrInvalidVirtualStorageFlag},
		{"second virtual storage blocked", CreateStorageRequest{Name: "Virtual Transit B", Type: enums.StorageTypeVirtual, Location: "Virtual B"}, ErrVirtualStorageAlreadyExists},
		{"name too long", CreateStorageRequest{Name: strings.Repeat("a", 151), Type: enums.StorageTypeDepo, Location: "A"}, ErrNameTooLong},
		{"location too long", CreateStorageRequest{Name: "X", Type: enums.StorageTypeDepo, Location: strings.Repeat("b", 151)}, ErrLocationTooLong},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.CreateStorage(ctx, tc.req, "admin")
			if !errors.Is(err, tc.want) {
				t.Fatalf("got err=%v, want %v", err, tc.want)
			}
		})
	}
}

func TestUpdateStorage_CircularHierarchy(t *testing.T) {
	repo := newFakeStorageRepo()
	svc := NewService(repo, WithTransactionManager(fakeTxManager{}))
	ctx := context.Background()

	root, err := svc.CreateStorage(ctx, CreateStorageRequest{
		Name: "Root", Type: enums.StorageTypeCentral, Location: "L1",
	}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	child, err := svc.CreateStorage(ctx, CreateStorageRequest{
		Name: "Child", Type: enums.StorageTypeDepo, Location: "L2", StorageParentID: strPtr(root.ID),
	}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	grandchild, err := svc.CreateStorage(ctx, CreateStorageRequest{
		Name: "Grandchild", Type: enums.StorageTypeCabinet, Location: "L3", StorageParentID: strPtr(child.ID),
	}, "admin")
	if err != nil {
		t.Fatal(err)
	}

	// Self parent must fail
	if _, err := svc.UpdateStorage(ctx, root.ID, UpdateStorageRequest{
		Name: "Root", Type: enums.StorageTypeCentral, Location: "L1", StorageParentID: strPtr(root.ID),
	}, "admin"); !errors.Is(err, ErrCircularHierarchy) {
		t.Fatalf("self-parent: got %v, want ErrCircularHierarchy", err)
	}

	// Grandchild as parent of root must fail
	if _, err := svc.UpdateStorage(ctx, root.ID, UpdateStorageRequest{
		Name: "Root", Type: enums.StorageTypeCentral, Location: "L1", StorageParentID: strPtr(grandchild.ID),
	}, "admin"); !errors.Is(err, ErrCircularHierarchy) {
		t.Fatalf("grandchild-parent: got %v, want ErrCircularHierarchy", err)
	}

	// Valid update
	updated, err := svc.UpdateStorage(ctx, grandchild.ID, UpdateStorageRequest{
		Name: "Grandchild Updated", Type: enums.StorageTypeCabinet, Capacity: 25, Location: "L3B", StorageParentID: strPtr(root.ID),
	}, "admin")
	if err != nil {
		t.Fatalf("valid update failed: %v", err)
	}
	if updated.Name != "Grandchild Updated" || updated.Capacity != 25 || updated.StorageParentName == nil || *updated.StorageParentName != "Root" {
		t.Fatalf("unexpected updated response: %+v", updated)
	}
}

func TestUpdateStorage_VirtualImmutability(t *testing.T) {
	repo := newFakeStorageRepo()
	svc := NewService(repo, WithTransactionManager(fakeTxManager{}))
	ctx := context.Background()

	virt, err := svc.CreateStorage(ctx, CreateStorageRequest{
		Name: "Virtual Transit", Type: enums.StorageTypeVirtual, Location: "Virtual",
	}, "admin")
	if err != nil {
		t.Fatal(err)
	}

	// Downgrading virtual storage to non-virtual must fail
	if _, err := svc.UpdateStorage(ctx, virt.ID, UpdateStorageRequest{
		Name: "Virtual Transit", Type: enums.StorageTypeDepo, Location: "Virtual",
	}, "admin"); !errors.Is(err, ErrVirtualStorageTypeImmutable) {
		t.Fatalf("downgrade virtual: got %v, want ErrVirtualStorageTypeImmutable", err)
	}

	// Updating metadata while keeping virtual type succeeds
	updated, err := svc.UpdateStorage(ctx, virt.ID, UpdateStorageRequest{
		Name: "Virtual Transit Utama", Type: enums.StorageTypeVirtual, Location: "Sistem Virtual",
	}, "admin")
	if err != nil {
		t.Fatalf("valid virtual update failed: %v", err)
	}
	if !updated.IsVirtualStorage || updated.Name != "Virtual Transit Utama" || updated.Location != "Sistem Virtual" {
		t.Fatalf("unexpected updated virtual storage: %+v", updated)
	}
}

func TestDeleteStorage_GuardsAndSuccess(t *testing.T) {
	repo := newFakeStorageRepo()
	stock := &fakeStockChecker{hasStock: map[string]bool{}, hasDist: map[string]bool{}}
	aud := &fakeAuditWriter{}
	svc := NewService(repo, WithTransactionManager(fakeTxManager{}), WithStockDependencyChecker(stock), WithAuditWriter(aud))
	ctx := context.Background()

	root, _ := svc.CreateStorage(ctx, CreateStorageRequest{
		Name: "Root", Type: enums.StorageTypeCentral, Location: "L1",
	}, "admin")
	child, _ := svc.CreateStorage(ctx, CreateStorageRequest{
		Name: "Child", Type: enums.StorageTypeDepo, Location: "L2", StorageParentID: strPtr(root.ID),
	}, "admin")
	virt1, err := svc.CreateStorage(ctx, CreateStorageRequest{
		Name: "Virtual Transit 1", Type: enums.StorageTypeVirtual, Location: "Virtual 1",
	}, "admin")
	if err != nil {
		t.Fatalf("failed to create virt1: %v", err)
	}
	// Seed second virtual storage directly to test unconditional delete protection even when >1 exists
	virt2 := &Storage{
		ID: "virt-2", Name: "Virtual Transit 2", Type: enums.StorageTypeVirtual, IsVirtualStorage: true, Location: "Virtual 2",
	}
	repo.items[virt2.ID] = virt2

	// Any virtual storage (even when more than one exists) is protected
	if err := svc.DeleteStorage(ctx, virt1.ID, "admin"); !errors.Is(err, ErrProtectedVirtualStorage) {
		t.Fatalf("virtual1 delete: got %v, want ErrProtectedVirtualStorage", err)
	}
	if err := svc.DeleteStorage(ctx, virt2.ID, "admin"); !errors.Is(err, ErrProtectedVirtualStorage) {
		t.Fatalf("virtual2 delete: got %v, want ErrProtectedVirtualStorage", err)
	}

	// Has active child
	if err := svc.DeleteStorage(ctx, root.ID, "admin"); !errors.Is(err, ErrStorageHasChildren) {
		t.Fatalf("parent delete: got %v, want ErrStorageHasChildren", err)
	}

	// Linked service unit
	repo.linkedServiceUnit[child.ID] = 1
	if err := svc.DeleteStorage(ctx, child.ID, "admin"); !errors.Is(err, ErrStorageLinkedToServiceUnit) {
		t.Fatalf("linked su delete: got %v, want ErrStorageLinkedToServiceUnit", err)
	}
	repo.linkedServiceUnit[child.ID] = 0

	// Active stock balance
	stock.hasStock[child.ID] = true
	if err := svc.DeleteStorage(ctx, child.ID, "admin"); !errors.Is(err, ErrStorageHasActiveStock) {
		t.Fatalf("stock delete: got %v, want ErrStorageHasActiveStock", err)
	}
	stock.hasStock[child.ID] = false

	// Active distribution
	stock.hasDist[child.ID] = true
	if err := svc.DeleteStorage(ctx, child.ID, "admin"); !errors.Is(err, ErrStorageHasActiveDistribution) {
		t.Fatalf("dist delete: got %v, want ErrStorageHasActiveDistribution", err)
	}
	stock.hasDist[child.ID] = false

	// Now child can be deleted, then root can be deleted
	if err := svc.DeleteStorage(ctx, child.ID, "admin"); err != nil {
		t.Fatalf("expected child delete success, got %v", err)
	}
	if _, err := svc.UpdateStorage(ctx, root.ID, UpdateStorageRequest{
		Name: "Root Updated", Type: enums.StorageTypeCentral, Location: "L1B",
	}, "admin"); err != nil {
		t.Fatalf("expected root update success, got %v", err)
	}
	if err := svc.DeleteStorage(ctx, root.ID, "admin"); err != nil {
		t.Fatalf("expected root delete success, got %v", err)
	}

	// Verify audit trail entries were recorded
	actions := map[string]bool{}
	for _, e := range aud.entries {
		actions[e.Action] = true
	}
	for _, want := range []string{"STORAGE_CREATED", "STORAGE_UPDATED", "STORAGE_DELETED"} {
		if !actions[want] {
			t.Fatalf("expected audit action %s to be recorded, got %v", want, actions)
		}
	}
}
