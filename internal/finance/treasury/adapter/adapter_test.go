package adapter

import (
	"context"
	"errors"
	"testing"
	"time"

	"hosim-go/internal/accounting/account"
	"hosim-go/internal/accounting/fiscalperiod"
	"hosim-go/internal/accounting/journal"
	"hosim-go/internal/finance/treasury"
)

type fakeAccountService struct {
	account.Service
	getByCodeErr error
}

func (f *fakeAccountService) GetByCode(_ context.Context, code string) (*account.AccountResponse, error) {
	if f.getByCodeErr != nil {
		return nil, f.getByCodeErr
	}
	return &account.AccountResponse{ID: "acc-1", Code: code, Name: "Bank", IsActive: true, IsPostable: true}, nil
}

func (f *fakeAccountService) GetByCodes(_ context.Context, codes []string) (map[string]*account.AccountResponse, error) {
	if f.getByCodeErr != nil {
		return nil, f.getByCodeErr
	}
	out := make(map[string]*account.AccountResponse, len(codes))
	for _, c := range codes {
		out[c] = &account.AccountResponse{ID: "acc-" + c, Code: c, Name: "Akun " + c, IsActive: true, IsPostable: true}
	}
	return out, nil
}

type fakeJournalBackend struct {
	lastPostCmd    journal.PostSystemJournalCommand
	lastReverseReq journal.ReverseJournalRequest
	lastReverseID  string
	postErr        error
	reverseErr     error
}

func (f *fakeJournalBackend) PostSystemJournal(_ context.Context, cmd journal.PostSystemJournalCommand) (*journal.JournalEntry, error) {
	f.lastPostCmd = cmd
	if f.postErr != nil {
		return nil, f.postErr
	}
	return &journal.JournalEntry{ID: "jrn-1", EntryNumber: "TRS/202612/00001"}, nil
}

func (f *fakeJournalBackend) ReverseJournal(_ context.Context, id string, req journal.ReverseJournalRequest, _ string) (*journal.JournalResponse, error) {
	f.lastReverseID = id
	f.lastReverseReq = req
	if f.reverseErr != nil {
		return nil, f.reverseErr
	}
	return &journal.JournalResponse{ID: "rev-1", EntryNumber: "REV/202612/00001"}, nil
}

func TestAccountingJournalAdapter_BackdateCashReferenceFallback(t *testing.T) {
	backend := &fakeJournalBackend{}
	ad := NewAccountingJournalAdapter(backend)

	res, err := ad.PostTreasuryJournal(context.Background(), treasury.TreasuryJournalInput{
		EntryDate:       time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		PaymentNumber:   "PV/202612/00042",
		Description:     "Bayar kas backdate",
		ReferenceNumber: nil, // Kosong untuk CASH backdate
		IdempotencyKey:  "pv-jrn:abc",
		SourceID:        "AP_PAYMENT:abc",
		Actor:           "kasir",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.JournalEntryID != "jrn-1" || res.EntryNumber != "TRS/202612/00001" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if backend.lastPostCmd.EntryType != journal.JournalTypeSystemTreasury {
		t.Fatalf("expected JournalTypeSystemTreasury, got %s", backend.lastPostCmd.EntryType)
	}
	if backend.lastPostCmd.ReferenceNumber == nil || *backend.lastPostCmd.ReferenceNumber != "PV/202612/00042" {
		t.Fatalf("expected ReferenceNumber fallback PV/202612/00042, got %v", backend.lastPostCmd.ReferenceNumber)
	}
}

func TestAccountingJournalAdapter_ReversePassesReversalDateAndTranslatesErrors(t *testing.T) {
	backend := &fakeJournalBackend{}
	ad := NewAccountingJournalAdapter(backend)

	revDate := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	if _, err := ad.ReverseTreasuryJournal(context.Background(), "jrn-1", revDate, "Salah bayar", "mgr"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if backend.lastReverseReq.ReversalDate == nil || *backend.lastReverseReq.ReversalDate != "2026-12-18" {
		t.Fatalf("expected ReversalDate 2026-12-18, got %v", backend.lastReverseReq.ReversalDate)
	}

	backend.postErr = fiscalperiod.ErrPeriodLocked
	_, err := ad.PostTreasuryJournal(context.Background(), treasury.TreasuryJournalInput{PaymentNumber: "PV/1"})
	if !errors.Is(err, treasury.ErrFiscalPeriodNotOpen) {
		t.Fatalf("expected ErrFiscalPeriodNotOpen, got %v", err)
	}
}

func TestAccountVerifierAdapter_DistinguishesNotFoundFromInfraError(t *testing.T) {
	ctx := context.Background()

	// Not found maps to treasury.ErrAccountNotFound
	notFoundAd := NewAccountVerifierAdapter(&fakeAccountService{getByCodeErr: account.ErrAccountNotFound})
	if _, err := notFoundAd.ResolvePostableAccountByCode(ctx, "9999"); !errors.Is(err, treasury.ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound, got %v", err)
	}

	// Empty code maps to treasury.ErrAccountNotFound
	if _, err := notFoundAd.ResolvePostableAccountByCode(ctx, "   "); !errors.Is(err, treasury.ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound for empty code, got %v", err)
	}

	// Infrastructure error propagates unchanged (NOT wrapped as ErrAccountNotFound)
	dbErr := errors.New("pq: connection refused")
	infraAd := NewAccountVerifierAdapter(&fakeAccountService{getByCodeErr: dbErr})
	_, err := infraAd.ResolvePostableAccountByCode(ctx, "1113")
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected raw db error, got %v", err)
	}
	if errors.Is(err, treasury.ErrAccountNotFound) {
		t.Fatalf("infra error must NOT be classified as ErrAccountNotFound")
	}
}
