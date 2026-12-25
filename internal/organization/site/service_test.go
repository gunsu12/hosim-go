package site_test

import (
	"context"
	"errors"
	"testing"

	"hosim-go/internal/audit"
	"hosim-go/internal/database"
	"hosim-go/internal/organization/site"
)

type fakeSiteRepo struct {
	items map[string]*site.Site
	seq   int
}

func newFakeSiteRepo() *fakeSiteRepo {
	return &fakeSiteRepo{items: make(map[string]*site.Site)}
}

func (f *fakeSiteRepo) List(_ context.Context, _ site.ListParams) ([]site.Site, int64, error) {
	out := make([]site.Site, 0, len(f.items))
	for _, s := range f.items {
		out = append(out, *s)
	}
	return out, int64(len(out)), nil
}

func (f *fakeSiteRepo) FindByID(_ context.Context, id string) (*site.Site, error) {
	s, ok := f.items[id]
	if !ok {
		return nil, site.ErrSiteNotFound
	}
	cp := *s
	return &cp, nil
}

func (f *fakeSiteRepo) FindByIDForUpdate(ctx context.Context, id string) (*site.Site, error) {
	return f.FindByID(ctx, id)
}

func (f *fakeSiteRepo) FindByCode(_ context.Context, code string) (*site.Site, error) {
	for _, s := range f.items {
		if s.Code == code {
			cp := *s
			return &cp, nil
		}
	}
	return nil, site.ErrSiteNotFound
}

func (f *fakeSiteRepo) FindDefault(_ context.Context) (*site.Site, error) {
	for _, s := range f.items {
		if s.IsDefault && s.IsActive {
			cp := *s
			return &cp, nil
		}
	}
	return nil, site.ErrSiteNotFound
}

func (f *fakeSiteRepo) FindByIDs(_ context.Context, ids []string) ([]site.Site, error) {
	var out []site.Site
	for _, id := range ids {
		if s, ok := f.items[id]; ok {
			out = append(out, *s)
		}
	}
	return out, nil
}

func (f *fakeSiteRepo) ClearDefaultFlag(_ context.Context, excludeID string) error {
	for id, s := range f.items {
		if id != excludeID {
			s.IsDefault = false
		}
	}
	return nil
}

func (f *fakeSiteRepo) Create(_ context.Context, s *site.Site) error {
	f.seq++
	if s.ID == "" {
		s.ID = "site-id-" + string(rune('0'+f.seq))
	}
	cp := *s
	f.items[cp.ID] = &cp
	return nil
}

func (f *fakeSiteRepo) Update(_ context.Context, s *site.Site) error {
	if _, ok := f.items[s.ID]; !ok {
		return site.ErrSiteNotFound
	}
	cp := *s
	f.items[s.ID] = &cp
	return nil
}

func (f *fakeSiteRepo) SoftDelete(_ context.Context, id string, _ string) error {
	delete(f.items, id)
	return nil
}

type fakeTxManager struct {
	repo *fakeSiteRepo
}

func (m *fakeTxManager) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	snapshot := make(map[string]site.Site, len(m.repo.items))
	for k, v := range m.repo.items {
		snapshot[k] = *v
	}
	if err := fn(ctx); err != nil {
		m.repo.items = make(map[string]*site.Site, len(snapshot))
		for k, v := range snapshot {
			cp := v
			m.repo.items[k] = &cp
		}
		return err
	}
	return nil
}

type fakeProvisioner struct {
	calledWith string
	err        error
}

func (p *fakeProvisioner) ProvisionNewSite(_ context.Context, siteID string, _ string) error {
	p.calledWith = siteID
	return p.err
}

type fakeDepChecker struct{ dep string }

func (d *fakeDepChecker) FindActiveDependency(_ context.Context, _ string) (string, error) {
	return d.dep, nil
}

type fakeTxChecker struct{ hasTx bool }

func (t *fakeTxChecker) HasTransactions(_ context.Context, _ string) (bool, error) {
	return t.hasTx, nil
}

type fakeAuditWriter struct{ entries []audit.AuditEntry }

func (a *fakeAuditWriter) Write(_ context.Context, entry audit.AuditEntry) error {
	a.entries = append(a.entries, entry)
	return nil
}

type fakeInvalidator struct{ invalidated []string }

func (i *fakeInvalidator) InvalidateSite(siteID string) {
	i.invalidated = append(i.invalidated, siteID)
}

var _ database.TransactionManager = (*fakeTxManager)(nil)

func TestSiteService_ValidationAndInvariants(t *testing.T) {
	repo := newFakeSiteRepo()
	prov := &fakeProvisioner{}
	dep := &fakeDepChecker{}
	txChk := &fakeTxChecker{}
	aud := &fakeAuditWriter{}
	inv := &fakeInvalidator{}

	svc := site.NewService(
		repo,
		site.WithTransactionManager(&fakeTxManager{repo: repo}),
		site.WithProvisioner(prov),
		site.WithDependencyChecker(dep),
		site.WithTransactionChecker(txChk),
		site.WithAuditWriter(aud),
		site.WithCacheInvalidator(inv),
	)
	ctx := context.Background()

	// 1. Invalid code lengths / chars
	for _, bad := range []string{"", "RS1", "RS001", "RS-1"} {
		_, err := svc.CreateSite(ctx, site.CreateSiteRequest{
			Code: bad, Name: "RS Test", SiteType: site.SiteTypeRSU, HospitalClass: site.HospitalClassC,
		}, "admin")
		if !errors.Is(err, site.ErrInvalidSiteCode) {
			t.Fatalf("expected ErrInvalidSiteCode for %q, got %v", bad, err)
		}
	}

	// 2. Successful create triggers provisioner, audit, cache invalidator
	isDef := true
	created, err := svc.CreateSite(ctx, site.CreateSiteRequest{
		Code:          "rs01",
		Name:          "RS Utama",
		SiteType:      site.SiteTypeRSU,
		HospitalClass: site.HospitalClassB,
		IsDefault:     &isDef,
	}, "admin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if created.Code != "RS01" {
		t.Fatalf("expected uppercase RS01, got %q", created.Code)
	}
	if prov.calledWith != created.ID {
		t.Fatalf("expected provisioner called with %q, got %q", created.ID, prov.calledWith)
	}
	if len(aud.entries) != 1 || aud.entries[0].Action != "SITE_CREATED" || aud.entries[0].SiteID != nil {
		t.Fatalf("expected 1 global SITE_CREATED audit entry, got %+v", aud.entries)
	}

	// 3. Duplicate code rejected
	_, err = svc.CreateSite(ctx, site.CreateSiteRequest{
		Code: "RS01", Name: "RS Duplikat", SiteType: site.SiteTypeRSU, HospitalClass: site.HospitalClassC,
	}, "admin")
	if !errors.Is(err, site.ErrSiteCodeAlreadyExists) {
		t.Fatalf("expected ErrSiteCodeAlreadyExists, got %v", err)
	}

	// 4. Provisioner failure rolls back create atomically
	prov.err = errors.New("seed failed")
	_, err = svc.CreateSite(ctx, site.CreateSiteRequest{
		Code: "RS02", Name: "RS Rollback", SiteType: site.SiteTypeRSIA, HospitalClass: site.HospitalClassC,
	}, "admin")
	if err == nil {
		t.Fatal("expected error when provisioner fails")
	}
	if _, findErr := repo.FindByCode(ctx, "RS02"); !errors.Is(findErr, site.ErrSiteNotFound) {
		t.Fatalf("expected RS02 rolled back, got %v", findErr)
	}
	prov.err = nil

	// 5. Default site cannot be deleted or deactivated
	if err := svc.DeleteSite(ctx, created.ID, "admin"); !errors.Is(err, site.ErrCannotDeleteDefaultSite) {
		t.Fatalf("expected ErrCannotDeleteDefaultSite, got %v", err)
	}
	falseVal := false
	if _, err := svc.UpdateSite(ctx, created.ID, site.UpdateSiteRequest{
		Code: "RS01", Name: "RS Utama", SiteType: site.SiteTypeRSU, HospitalClass: site.HospitalClassB, IsActive: &falseVal,
	}, "admin"); !errors.Is(err, site.ErrCannotDeactivateDefault) {
		t.Fatalf("expected ErrCannotDeactivateDefault, got %v", err)
	}

	// 6. Code immutable when site has transactions
	txChk.hasTx = true
	if _, err := svc.UpdateSite(ctx, created.ID, site.UpdateSiteRequest{
		Code: "RS99", Name: "RS Utama", SiteType: site.SiteTypeRSU, HospitalClass: site.HospitalClassB,
	}, "admin"); !errors.Is(err, site.ErrSiteCodeImmutable) {
		t.Fatalf("expected ErrSiteCodeImmutable, got %v", err)
	}
	txChk.hasTx = false

	// 7. Non-default site with dependency cannot be deleted
	s2, err := svc.CreateSite(ctx, site.CreateSiteRequest{
		Code: "RSIA", Name: "RSIA Cabang", SiteType: site.SiteTypeRSIA, HospitalClass: site.HospitalClassC,
	}, "admin")
	if err != nil {
		t.Fatalf("unexpected error creating RSIA: %v", err)
	}
	dep.dep = "data pasien aktif"
	if err := svc.DeleteSite(ctx, s2.ID, "admin"); !errors.Is(err, site.ErrSiteHasDependencies) {
		t.Fatalf("expected ErrSiteHasDependencies, got %v", err)
	}
	dep.dep = ""
	if err := svc.DeleteSite(ctx, s2.ID, "admin"); err != nil {
		t.Fatalf("expected delete to succeed without deps, got %v", err)
	}
}
