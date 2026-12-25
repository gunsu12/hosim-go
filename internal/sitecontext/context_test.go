package sitecontext_test

import (
	"context"
	"errors"
	"testing"

	"hosim-go/internal/sitecontext"
)

func TestWithScopeAndFromContext(t *testing.T) {
	base := context.Background()
	if _, ok := sitecontext.FromContext(base); ok {
		t.Fatal("expected no scope in bare context")
	}
	if id := sitecontext.SiteIDFromContext(base); id != "" {
		t.Fatalf("expected empty site_id, got %q", id)
	}
	if code := sitecontext.SiteCodeFromContext(base); code != "" {
		t.Fatalf("expected empty site_code, got %q", code)
	}

	ctx := sitecontext.WithScope(base, sitecontext.Scope{
		SiteID:   "  site-01  ",
		SiteCode: "  RS01  ",
		IsAdmin:  true,
	})

	scope, ok := sitecontext.FromContext(ctx)
	if !ok {
		t.Fatal("expected scope to be found")
	}
	if scope.SiteID != "site-01" {
		t.Fatalf("expected trimmed SiteID 'site-01', got %q", scope.SiteID)
	}
	if scope.SiteCode != "RS01" {
		t.Fatalf("expected trimmed SiteCode 'RS01', got %q", scope.SiteCode)
	}
	if !scope.IsAdmin {
		t.Fatal("expected IsAdmin true")
	}
	if got := sitecontext.SiteIDFromContext(ctx); got != "site-01" {
		t.Fatalf("SiteIDFromContext = %q, want 'site-01'", got)
	}
	if got := sitecontext.SiteCodeFromContext(ctx); got != "RS01" {
		t.Fatalf("SiteCodeFromContext = %q, want 'RS01'", got)
	}
}

func TestRequireSiteID(t *testing.T) {
	if _, err := sitecontext.RequireSiteID(context.Background()); !errors.Is(err, sitecontext.ErrSiteContextMissing) {
		t.Fatalf("expected ErrSiteContextMissing, got %v", err)
	}

	emptyCtx := sitecontext.WithScope(context.Background(), sitecontext.Scope{SiteID: "   "})
	if _, err := sitecontext.RequireSiteID(emptyCtx); !errors.Is(err, sitecontext.ErrSiteContextMissing) {
		t.Fatalf("expected ErrSiteContextMissing for blank SiteID, got %v", err)
	}

	validCtx := sitecontext.WithScope(context.Background(), sitecontext.Scope{SiteID: "site-abc", SiteCode: "RSIA"})
	id, err := sitecontext.RequireSiteID(validCtx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "site-abc" {
		t.Fatalf("got %q, want 'site-abc'", id)
	}
}
