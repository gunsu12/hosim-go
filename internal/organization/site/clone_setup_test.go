package site_test

import (
	"context"
	"errors"
	"testing"

	"hosim-go/internal/audit"
	"hosim-go/internal/organization/site"
)

type fakeSetupCloner struct {
	called bool
	last   site.CloneSetupCommand
	result site.CloneSetupResult
	err    error
}

func (f *fakeSetupCloner) CloneSetup(_ context.Context, cmd site.CloneSetupCommand) (site.CloneSetupResult, error) {
	f.called = true
	f.last = cmd
	if f.err != nil {
		return site.CloneSetupResult{}, f.err
	}
	res := f.result
	res.SourceSiteID = cmd.SourceSiteID
	res.TargetSiteID = cmd.TargetSiteID
	return res, nil
}

type cloneTestAuditWriter struct {
	entries []audit.AuditEntry
}

func (w *cloneTestAuditWriter) Write(_ context.Context, entry audit.AuditEntry) error {
	w.entries = append(w.entries, entry)
	return nil
}

func TestCloneSiteSetup_ValidationAndAudit(t *testing.T) {
	repo := newFakeSiteRepo()
	repo.items["src-id"] = &site.Site{ID: "src-id", Code: "RS01", Name: "RSU Utama", IsActive: true, IsDefault: true}
	repo.items["dst-id"] = &site.Site{ID: "dst-id", Code: "RS02", Name: "RSIA Cabang", IsActive: true}
	repo.items["off-id"] = &site.Site{ID: "off-id", Code: "RS03", Name: "RS Nonaktif", IsActive: false}

	cloner := &fakeSetupCloner{
		result: site.CloneSetupResult{
			COA: site.CloneSetupEntityCount{Copied: 10, Skipped: 2},
		},
	}
	aud := &cloneTestAuditWriter{}
	svc := site.NewService(
		repo,
		site.WithTransactionManager(&fakeTxManager{repo: repo}),
		site.WithAuditWriter(aud),
		site.WithSetupCloner(cloner),
	)

	ctx := context.Background()

	// 1. Same source & target -> ErrCloneSameSite
	if _, err := svc.CloneSiteSetup(ctx, "src-id", site.CloneSetupRequest{
		SourceSiteID: "src-id",
		CloneCOA:     true,
	}, "admin"); !errors.Is(err, site.ErrCloneSameSite) {
		t.Fatalf("expected ErrCloneSameSite, got %v", err)
	}

	// 2. Nothing selected -> ErrCloneNothingSelected
	if _, err := svc.CloneSiteSetup(ctx, "dst-id", site.CloneSetupRequest{
		SourceSiteID: "src-id",
	}, "admin"); !errors.Is(err, site.ErrCloneNothingSelected) {
		t.Fatalf("expected ErrCloneNothingSelected, got %v", err)
	}

	// 3. Inactive target -> ErrCloneTargetInactive
	if _, err := svc.CloneSiteSetup(ctx, "off-id", site.CloneSetupRequest{
		SourceSiteID: "src-id",
		CloneCOA:     true,
	}, "admin"); !errors.Is(err, site.ErrCloneTargetInactive) {
		t.Fatalf("expected ErrCloneTargetInactive, got %v", err)
	}

	// 4. Source missing -> ErrSiteNotFound
	if _, err := svc.CloneSiteSetup(ctx, "dst-id", site.CloneSetupRequest{
		SourceSiteID: "missing-id",
		CloneCOA:     true,
	}, "admin"); !errors.Is(err, site.ErrSiteNotFound) {
		t.Fatalf("expected ErrSiteNotFound, got %v", err)
	}

	// 5. Happy path -> calls cloner & records SITE_SETUP_CLONED audit with target site_id
	res, err := svc.CloneSiteSetup(ctx, "dst-id", site.CloneSetupRequest{
		SourceSiteID:          "src-id",
		CloneCOA:              true,
		CloneItemCategories:   true,
		CloneProductLines:     true,
		CloneTariffComponents: true,
	}, "admin")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if !cloner.called {
		t.Fatalf("expected cloner to be called")
	}
	if res.COA.Copied != 10 || res.COA.Skipped != 2 {
		t.Fatalf("unexpected COA count: %+v", res.COA)
	}
	if len(aud.entries) != 1 {
		t.Fatalf("expected 1 audit entry, got %d", len(aud.entries))
	}
	if aud.entries[0].Action != "SITE_SETUP_CLONED" {
		t.Fatalf("expected action SITE_SETUP_CLONED, got %s", aud.entries[0].Action)
	}
	if aud.entries[0].SiteID == nil || *aud.entries[0].SiteID != "dst-id" {
		t.Fatalf("expected audit SiteID=dst-id, got %v", aud.entries[0].SiteID)
	}
}
