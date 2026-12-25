package audit

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"hosim-go/internal/sitecontext"
)

func TestAuditWriterValidation(t *testing.T) {
	w := NewWriter(nil)
	ctx := context.Background()

	tests := []struct {
		name    string
		entry   AuditEntry
		wantErr error
	}{
		{
			name: "missing actor",
			entry: AuditEntry{
				Action:       "CREATE",
				ResourceType: "price_schema",
				ResourceID:   "schema-1",
			},
			wantErr: ErrActorRequired,
		},
		{
			name: "missing action",
			entry: AuditEntry{
				ActorID:      "user-1",
				ActorRole:    "ADMIN",
				ResourceType: "price_schema",
				ResourceID:   "schema-1",
			},
			wantErr: ErrActionRequired,
		},
		{
			name: "missing resource",
			entry: AuditEntry{
				ActorID:   "user-1",
				ActorRole: "ADMIN",
				Action:    "CREATE",
			},
			wantErr: ErrResourceRequired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := w.Write(ctx, tt.entry)
			if err != tt.wantErr {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestSanitizeCorrelationID(t *testing.T) {
	raw := "  corr-\r\n" + strings.Repeat("a", 120) + "\x00  "
	got := sanitizeCorrelationID(raw)
	if strings.ContainsAny(got, "\r\n\x00") {
		t.Fatalf("expected control chars stripped, got %q", got)
	}
	if n := utf8.RuneCountInString(got); n != maxCorrelationIDRunes {
		t.Fatalf("expected length %d, got %d (%q)", maxCorrelationIDRunes, n, got)
	}
	if !strings.HasPrefix(got, "corr-") {
		t.Fatalf("expected prefix corr-, got %q", got)
	}
}

func TestResolveSiteIDPtr(t *testing.T) {
	if got := resolveSiteIDPtr(context.Background(), nil); got != nil {
		t.Fatalf("expected nil for global event without context, got %q", *got)
	}

	ctxWithSite := sitecontext.WithScope(context.Background(), sitecontext.Scope{SiteID: "site-ctx"})
	if got := resolveSiteIDPtr(ctxWithSite, nil); got == nil || *got != "site-ctx" {
		t.Fatalf("expected 'site-ctx' from context, got %v", got)
	}

	explicit := "  site-explicit  "
	if got := resolveSiteIDPtr(ctxWithSite, &explicit); got == nil || *got != "site-explicit" {
		t.Fatalf("expected explicit site override 'site-explicit', got %v", got)
	}

	blank := "   "
	if got := resolveSiteIDPtr(ctxWithSite, &blank); got == nil || *got != "site-ctx" {
		t.Fatalf("expected fallback to 'site-ctx' when explicit is blank, got %v", got)
	}
}
