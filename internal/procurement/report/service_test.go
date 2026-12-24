package report

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeRepo struct {
	gotFrom, gotTo time.Time
	gotSup         string
}

func (f *fakeRepo) GetSummary(_ context.Context, from, to time.Time, supplierID string) (*ProcurementSummaryResponse, error) {
	f.gotFrom = from
	f.gotTo = to
	f.gotSup = supplierID
	return &ProcurementSummaryResponse{
		FromDate:   from.Format("2006-01-02"),
		ToDate:     to.Format("2006-01-02"),
		SupplierID: supplierID,
	}, nil
}

func TestGetSummary_ValidationAndDefaults(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo)
	ctx := context.Background()

	// Invalid format
	if _, err := svc.GetSummary(ctx, SummaryFilter{FromDate: "invalid"}); !errors.Is(err, ErrInvalidDateRange) {
		t.Fatalf("expected ErrInvalidDateRange for invalid date, got %v", err)
	}
	// from > to
	if _, err := svc.GetSummary(ctx, SummaryFilter{FromDate: "2026-12-20", ToDate: "2026-12-01"}); !errors.Is(err, ErrInvalidDateRange) {
		t.Fatalf("expected ErrInvalidDateRange for from > to, got %v", err)
	}
	// Valid range
	res, err := svc.GetSummary(ctx, SummaryFilter{FromDate: "2026-12-01", ToDate: "2026-12-23", SupplierID: "sup-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.FromDate != "2026-12-01" || res.ToDate != "2026-12-23" || repo.gotSup != "sup-1" {
		t.Fatalf("unexpected result: %+v", res)
	}
	// Empty uses current month default
	if _, err := svc.GetSummary(ctx, SummaryFilter{}); err != nil {
		t.Fatalf("default range failed: %v", err)
	}
}
