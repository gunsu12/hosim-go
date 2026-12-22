package treasury

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

// =========================================================================
// In-memory fakes with snapshot/rollback support for atomicity verification
// =========================================================================

type fakeState struct {
	payments    map[string]*APPayment
	invoices    map[string]*PayableInvoiceInfo
	settlements map[string]*SettlementResult
	journals    []TreasuryJournalInput
	reversals   []string
	audits      []AuditEntry
	seq         int
}

func clonePayment(p *APPayment) *APPayment {
	cp := *p
	allocs := make([]APPaymentAllocation, len(p.Allocations))
	for i, al := range p.Allocations {
		alCopy := al
		if al.SettlementID != nil {
			s := *al.SettlementID
			alCopy.SettlementID = &s
		}
		if al.Notes != nil {
			s := *al.Notes
			alCopy.Notes = &s
		}
		allocs[i] = alCopy
	}
	cp.Allocations = allocs
	return &cp
}

func newFakeState() *fakeState {
	return &fakeState{
		payments:    make(map[string]*APPayment),
		invoices:    make(map[string]*PayableInvoiceInfo),
		settlements: make(map[string]*SettlementResult),
	}
}

func (s *fakeState) snapshot() fakeState {
	cp := fakeState{
		payments:    make(map[string]*APPayment, len(s.payments)),
		invoices:    make(map[string]*PayableInvoiceInfo, len(s.invoices)),
		settlements: make(map[string]*SettlementResult, len(s.settlements)),
		journals:    append([]TreasuryJournalInput(nil), s.journals...),
		reversals:   append([]string(nil), s.reversals...),
		audits:      append([]AuditEntry(nil), s.audits...),
		seq:         s.seq,
	}
	for k, v := range s.payments {
		cp.payments[k] = clonePayment(v)
	}
	for k, v := range s.invoices {
		iv := *v
		cp.invoices[k] = &iv
	}
	for k, v := range s.settlements {
		st := *v
		cp.settlements[k] = &st
	}
	return cp
}

func (s *fakeState) restore(snap fakeState) {
	s.payments = snap.payments
	s.invoices = snap.invoices
	s.settlements = snap.settlements
	s.journals = snap.journals
	s.reversals = snap.reversals
	s.audits = snap.audits
	s.seq = snap.seq
}

type fakeTxManager struct {
	mu    sync.Mutex
	state *fakeState
}

func (tm *fakeTxManager) WithTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	snap := tm.state.snapshot()
	if err := fn(ctx); err != nil {
		tm.state.restore(snap)
		return err
	}
	return nil
}

type fakeRepo struct {
	state *fakeState
}

func (r *fakeRepo) Create(_ context.Context, p *APPayment) error {
	r.state.payments[p.ID] = clonePayment(p)
	return nil
}

func (r *fakeRepo) FindByID(_ context.Context, id string) (*APPayment, error) {
	p, ok := r.state.payments[id]
	if !ok || p.DeletedAt != nil {
		return nil, ErrPaymentNotFound
	}
	return clonePayment(p), nil
}

func (r *fakeRepo) FindByIDForUpdate(ctx context.Context, id string) (*APPayment, error) {
	return r.FindByID(ctx, id)
}

func (r *fakeRepo) FindByIdempotencyKey(_ context.Context, key string) (*APPayment, error) {
	for _, p := range r.state.payments {
		if p.DeletedAt == nil && p.IdempotencyKey != nil && *p.IdempotencyKey == key {
			return clonePayment(p), nil
		}
	}
	return nil, ErrPaymentNotFound
}

func (r *fakeRepo) FindByVoidIdempotencyKey(_ context.Context, key string) (*APPayment, error) {
	for _, p := range r.state.payments {
		if p.DeletedAt == nil && p.VoidIdempotencyKey != nil && *p.VoidIdempotencyKey == key {
			return clonePayment(p), nil
		}
	}
	return nil, ErrPaymentNotFound
}

func (r *fakeRepo) UpdateDraft(_ context.Context, p *APPayment) error {
	cur, ok := r.state.payments[p.ID]
	if !ok || cur.Status != PaymentStatusDraft {
		return ErrConcurrentModification
	}
	r.state.payments[p.ID] = clonePayment(p)
	return nil
}

func (r *fakeRepo) UpdateStatus(_ context.Context, p *APPayment, expected PaymentStatus) error {
	cur, ok := r.state.payments[p.ID]
	if !ok || cur.Status != expected {
		return ErrConcurrentModification
	}
	r.state.payments[p.ID] = clonePayment(p)
	return nil
}

func (r *fakeRepo) UpdatePosted(_ context.Context, p *APPayment) error {
	cur, ok := r.state.payments[p.ID]
	if !ok || cur.Status != PaymentStatusApproved {
		return ErrConcurrentModification
	}
	r.state.payments[p.ID] = clonePayment(p)
	return nil
}

func (r *fakeRepo) UpdateVoided(_ context.Context, p *APPayment) error {
	cur, ok := r.state.payments[p.ID]
	if !ok || cur.Status != PaymentStatusPosted {
		return ErrConcurrentModification
	}
	r.state.payments[p.ID] = clonePayment(p)
	return nil
}

func (r *fakeRepo) SoftDeleteDraft(_ context.Context, id string, reason *string, actor string, now time.Time) error {
	cur, ok := r.state.payments[id]
	if !ok || cur.Status != PaymentStatusDraft {
		return ErrConcurrentModification
	}
	cur.Status = PaymentStatusCancelled
	cur.CancelledAt = &now
	cur.CancelledBy = &actor
	cur.CancelReason = reason
	cur.DeletedAt = &now
	cur.DeletedBy = &actor
	cur.Allocations = nil
	return nil
}

func (r *fakeRepo) List(_ context.Context, _ ListPaymentsFilter) ([]APPayment, int64, error) {
	var out []APPayment
	for _, p := range r.state.payments {
		if p.DeletedAt == nil {
			out = append(out, *clonePayment(p))
		}
	}
	return out, int64(len(out)), nil
}

func (r *fakeRepo) SumPostedNetCashByMonth(_ context.Context, year int, month time.Month) (decimal.Decimal, error) {
	sum := decimal.Zero
	for _, p := range r.state.payments {
		if p.DeletedAt == nil && p.Status == PaymentStatusPosted && p.PaymentDate.Year() == year && p.PaymentDate.Month() == month {
			sum = sum.Add(p.NetCashAmount)
		}
	}
	return sum, nil
}

func (r *fakeRepo) GetPendingAllocatedAmounts(_ context.Context, invoiceIDs []string, excludePaymentID string) (map[string]decimal.Decimal, error) {
	want := make(map[string]bool, len(invoiceIDs))
	for _, id := range invoiceIDs {
		want[id] = true
	}
	res := make(map[string]decimal.Decimal)
	for _, p := range r.state.payments {
		if p.DeletedAt != nil || p.ID == excludePaymentID {
			continue
		}
		if p.Status != PaymentStatusSubmitted && p.Status != PaymentStatusApproved {
			continue
		}
		for _, al := range p.Allocations {
			if want[al.PurchaseInvoiceID] {
				res[al.PurchaseInvoiceID] = res[al.PurchaseInvoiceID].Add(al.AllocatedAmount)
			}
		}
	}
	return res, nil
}

type fakeNumbering struct{ state *fakeState }

func (n *fakeNumbering) NextPaymentNumber(_ context.Context, d time.Time) (string, error) {
	n.state.seq++
	return fmt.Sprintf("PV/%s/%05d", d.Format("200601"), n.state.seq), nil
}

type fakeSuppliers struct{ items map[string]*SupplierInfo }

func (s *fakeSuppliers) GetSupplierInfo(_ context.Context, id string) (*SupplierInfo, error) {
	sup, ok := s.items[id]
	if !ok {
		return nil, ErrSupplierNotFound
	}
	return sup, nil
}

func (s *fakeSuppliers) GetSuppliersByIDs(_ context.Context, ids []string) (map[string]*SupplierInfo, error) {
	out := make(map[string]*SupplierInfo, len(ids))
	for _, id := range ids {
		if sup, ok := s.items[id]; ok {
			out[id] = sup
		}
	}
	return out, nil
}

type fakePayables struct {
	state     *fakeState
	lockCalls [][]string
}

func (f *fakePayables) GetPayableSummary(_ context.Context, invoiceID string) (*PayableInvoiceInfo, error) {
	inv, ok := f.state.invoices[invoiceID]
	if !ok {
		return nil, ErrInvoiceNotFound
	}
	cp := *inv
	return &cp, nil
}

func (f *fakePayables) GetPayableSummariesByIDs(_ context.Context, invoiceIDs []string) (map[string]*PayableInvoiceInfo, error) {
	out := make(map[string]*PayableInvoiceInfo, len(invoiceIDs))
	for _, id := range invoiceIDs {
		if inv, ok := f.state.invoices[id]; ok {
			cp := *inv
			out[id] = &cp
		}
	}
	return out, nil
}

func (f *fakePayables) LockPayablesForReservation(_ context.Context, invoiceIDs []string) error {
	cp := append([]string(nil), invoiceIDs...)
	f.lockCalls = append(f.lockCalls, cp)
	return nil
}

func (f *fakePayables) ListUnpaidPayables(_ context.Context, _ PayableListFilter) ([]PayableInvoiceInfo, int64, error) {
	var out []PayableInvoiceInfo
	for _, inv := range f.state.invoices {
		if inv.InvoiceStatus == "POSTED" && inv.RemainingAmount.IsPositive() {
			out = append(out, *inv)
		}
	}
	return out, int64(len(out)), nil
}

func (f *fakePayables) GetPayableAging(_ context.Context, _ time.Time, _ *string) ([]PayableAgingRow, error) {
	return nil, nil
}

func (f *fakePayables) GetPayableSummaryKPI(_ context.Context, _ time.Time) (*PayableKPI, error) {
	return &PayableKPI{}, nil
}

func (f *fakePayables) RecordPaymentSettlement(_ context.Context, cmd RecordSettlementCommand) (*SettlementResult, error) {
	inv, ok := f.state.invoices[cmd.InvoiceID]
	if !ok {
		return nil, ErrInvoiceNotFound
	}
	if inv.InvoiceStatus != "POSTED" {
		return nil, ErrInvoiceNotPayable
	}
	if cmd.Amount.GreaterThan(inv.RemainingAmount) {
		return nil, ErrSettlementExceedsBalance
	}
	inv.PaidAmount = inv.PaidAmount.Add(cmd.Amount)
	inv.RemainingAmount = inv.TotalAmount.Sub(inv.PaidAmount)
	if inv.RemainingAmount.IsZero() {
		inv.PaymentStatus = "PAID"
	} else {
		inv.PaymentStatus = "PARTIALLY_PAID"
	}
	sid := "stl-" + cmd.IdempotencyKey
	res := &SettlementResult{
		SettlementID:    sid,
		InvoiceID:       inv.InvoiceID,
		PaidAmount:      inv.PaidAmount,
		RemainingAmount: inv.RemainingAmount,
		PaymentStatus:   inv.PaymentStatus,
	}
	f.state.settlements[sid] = &SettlementResult{
		SettlementID:    sid,
		InvoiceID:       inv.InvoiceID,
		PaidAmount:      cmd.Amount,
		RemainingAmount: inv.RemainingAmount,
		PaymentStatus:   inv.PaymentStatus,
	}
	return res, nil
}

type fakeSettlementWithReversal struct {
	*fakePayables
	reverseCalls int
}

func (f *fakeSettlementWithReversal) ReversePaymentSettlement(_ context.Context, cmd ReverseSettlementCommand) (*SettlementResult, error) {
	f.reverseCalls++
	inv, ok := f.state.invoices[cmd.InvoiceID]
	if !ok {
		return nil, ErrInvoiceNotFound
	}
	st, ok := f.state.settlements[cmd.SettlementID]
	if !ok {
		return nil, ErrInvalidTransition
	}
	inv.PaidAmount = inv.PaidAmount.Sub(st.PaidAmount)
	inv.RemainingAmount = inv.TotalAmount.Sub(inv.PaidAmount)
	if inv.PaidAmount.IsZero() {
		inv.PaymentStatus = "UNPAID"
	} else {
		inv.PaymentStatus = "PARTIALLY_PAID"
	}
	return &SettlementResult{
		SettlementID:    cmd.SettlementID,
		InvoiceID:       inv.InvoiceID,
		PaidAmount:      inv.PaidAmount,
		RemainingAmount: inv.RemainingAmount,
		PaymentStatus:   inv.PaymentStatus,
	}, nil
}

type fakeAccounts struct {
	items map[string]*AccountInfo
	err   error
}

func (a *fakeAccounts) ResolvePostableAccountByCode(_ context.Context, code string) (*AccountInfo, error) {
	if a.err != nil {
		return nil, a.err
	}
	acc, ok := a.items[code]
	if !ok {
		return nil, ErrAccountNotFound
	}
	return acc, nil
}

func (a *fakeAccounts) ResolvePostableAccountsByCodes(_ context.Context, codes []string) (map[string]*AccountInfo, error) {
	if a.err != nil {
		return nil, a.err
	}
	out := make(map[string]*AccountInfo, len(codes))
	for _, c := range codes {
		if acc, ok := a.items[c]; ok {
			out[c] = acc
		}
	}
	return out, nil
}

type fakeJournal struct {
	state        *fakeState
	postErr      error
	reverseErr   error
	reverseCalls int
}

func (j *fakeJournal) PostTreasuryJournal(_ context.Context, input TreasuryJournalInput) (*TreasuryJournalOutput, error) {
	if j.postErr != nil {
		return nil, j.postErr
	}
	var debit, credit decimal.Decimal
	for _, l := range input.Lines {
		if l.EntryPosition == JournalPositionDebit {
			debit = debit.Add(l.Amount)
		} else {
			credit = credit.Add(l.Amount)
		}
	}
	if !debit.Equal(credit) {
		return nil, fmt.Errorf("jurnal tidak seimbang: debit=%s credit=%s", debit, credit)
	}
	j.state.journals = append(j.state.journals, input)
	return &TreasuryJournalOutput{
		JournalEntryID: fmt.Sprintf("jrn-%d", len(j.state.journals)),
		EntryNumber:    fmt.Sprintf("TRS/202612/%05d", len(j.state.journals)),
	}, nil
}

func (j *fakeJournal) ReverseTreasuryJournal(_ context.Context, journalEntryID string, _ time.Time, _ string, _ string) (*TreasuryJournalOutput, error) {
	j.reverseCalls++
	if j.reverseErr != nil {
		return nil, j.reverseErr
	}
	j.state.reversals = append(j.state.reversals, journalEntryID)
	return &TreasuryJournalOutput{
		JournalEntryID: "rev-" + journalEntryID,
		EntryNumber:    "REV/202612/00001",
	}, nil
}

type fakeAudit struct {
	state    *fakeState
	failOnOp string
}

func (a *fakeAudit) Write(_ context.Context, entry AuditEntry) error {
	if a.failOnOp != "" && entry.Action == a.failOnOp {
		return errors.New("audit write failure")
	}
	a.state.audits = append(a.state.audits, entry)
	return nil
}

// =========================================================================
// Test harness
// =========================================================================

type testHarness struct {
	state      *fakeState
	tx         *fakeTxManager
	repo       *fakeRepo
	settlement *fakeSettlementWithReversal
	journal    *fakeJournal
	audit      *fakeAudit
	createUC   *CreateAPPaymentDraft
	updateUC   *UpdateAPPaymentDraft
	submitUC   *SubmitAPPayment
	approveUC  *ApproveAPPayment
	rejectUC   *RejectAPPayment
	returnUC   *ReturnAPPaymentForRevision
	cancelUC   *CancelAPPayment
	postUC     *PostAPPayment
	voidUC     *VoidAPPayment
	today      time.Time
}

func newTestHarness(enforceMakerChecker bool) *testHarness {
	fixedNow := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	loc := time.UTC
	opts := []Option{
		WithLocation(loc),
		WithMakerChecker(enforceMakerChecker),
		WithClock(func() time.Time { return fixedNow }),
	}

	st := newFakeState()
	st.invoices["inv-1"] = &PayableInvoiceInfo{
		InvoiceID: "inv-1", InvoiceNumber: "PINV/202612/00001", SupplierID: "sup-1",
		PayableCOACode: "2110", InvoiceDate: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		DueDate:     time.Date(2027, 1, 9, 0, 0, 0, 0, time.UTC),
		TotalAmount: decimal.NewFromInt(1110000), RemainingAmount: decimal.NewFromInt(1110000),
		InvoiceStatus: "POSTED", PaymentStatus: "UNPAID",
	}
	st.invoices["inv-2"] = &PayableInvoiceInfo{
		InvoiceID: "inv-2", InvoiceNumber: "PINV/202612/00002", SupplierID: "sup-1",
		PayableCOACode: "2120", InvoiceDate: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
		DueDate:     time.Date(2027, 1, 11, 0, 0, 0, 0, time.UTC),
		TotalAmount: decimal.NewFromInt(500000), RemainingAmount: decimal.NewFromInt(500000),
		InvoiceStatus: "POSTED", PaymentStatus: "UNPAID",
	}

	tx := &fakeTxManager{state: st}
	repo := &fakeRepo{state: st}
	num := &fakeNumbering{state: st}
	sup := &fakeSuppliers{items: map[string]*SupplierInfo{
		"sup-1": {ID: "sup-1", Code: "PBF-01", Name: "PT Farma", IsActive: true},
		"sup-2": {ID: "sup-2", Code: "PBF-02", Name: "PT Inactive", IsActive: false},
	}}
	payables := &fakePayables{state: st}
	settle := &fakeSettlementWithReversal{fakePayables: payables}
	acc := &fakeAccounts{items: map[string]*AccountInfo{
		"1113": {ID: "acc-1113", Code: "1113", Name: "Bank Mandiri", Type: enums.AccountTypeAsset, IsActive: true, IsPostable: true, IsTreasuryAccount: true},
		"1121": {ID: "acc-1121", Code: "1121", Name: "Piutang Umum", Type: enums.AccountTypeAsset, IsActive: true, IsPostable: true, IsTreasuryAccount: false},
		"2110": {ID: "acc-2110", Code: "2110", Name: "Hutang Usaha PBF", Type: enums.AccountTypeLiability, IsActive: true, IsPostable: true, IsControlAccount: true},
		"2120": {ID: "acc-2120", Code: "2120", Name: "Hutang Jasa Medis", Type: enums.AccountTypeLiability, IsActive: true, IsPostable: true},
		"2199": {ID: "acc-2199", Code: "2199", Name: "Hutang PPh 23", Type: enums.AccountTypeLiability, IsActive: true, IsPostable: true},
		"4900": {ID: "acc-4900", Code: "4900", Name: "Diskon Pembelian", Type: enums.AccountTypeRevenue, IsActive: true, IsPostable: true},
		"5900": {ID: "acc-5900", Code: "5900", Name: "Beban Admin Bank", Type: enums.AccountTypeExpense, IsActive: true, IsPostable: true},
	}}
	jrn := &fakeJournal{state: st}
	aud := &fakeAudit{state: st}

	return &testHarness{
		state: st, tx: tx, repo: repo, settlement: settle, journal: jrn, audit: aud,
		createUC:  NewCreateAPPaymentDraft(tx, repo, repo, num, sup, payables, acc, aud, opts...),
		updateUC:  NewUpdateAPPaymentDraft(tx, repo, repo, sup, payables, acc, aud, opts...),
		submitUC:  NewSubmitAPPayment(tx, repo, repo, payables, acc, aud, opts...),
		approveUC: NewApproveAPPayment(tx, repo, repo, payables, aud, opts...),
		rejectUC:  NewRejectAPPayment(tx, repo, aud, opts...),
		returnUC:  NewReturnAPPaymentForRevision(tx, repo, aud, opts...),
		cancelUC:  NewCancelAPPayment(tx, repo, aud, opts...),
		postUC:    NewPostAPPayment(tx, repo, settle, acc, jrn, aud, opts...),
		voidUC:    NewVoidAPPayment(tx, repo, settle, jrn, aud, opts...),
		today:     fixedNow,
	}
}

func strPtr(s string) *string { return &s }

// =========================================================================
// Tests
// =========================================================================

func TestMultiInvoiceAdjustmentsJournalBalanceAndVoid(t *testing.T) {
	h := newTestHarness(true)
	ctx := context.Background()

	whtType := WithholdingTaxPPH23
	created, err := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID:            "sup-1",
		PaymentDate:           time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		PaymentMethod:         PaymentMethodBankTransfer,
		TreasuryCOACode:       "1113",
		BankFeeAmount:         decimal.NewFromInt(2500),
		BankFeeCOACode:        strPtr("5900"),
		EarlyDiscountAmount:   decimal.NewFromInt(10000),
		EarlyDiscountCOACode:  strPtr("4900"),
		WithholdingTaxAmount:  decimal.NewFromInt(20000),
		WithholdingTaxCOACode: strPtr("2199"),
		WithholdingTaxType:    &whtType,
		WithholdingTaxRef:     strPtr("BUPOT-001"),
		Allocations: []AllocationInput{
			{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(1110000)},
			{PurchaseInvoiceID: "inv-2", AllocatedAmount: decimal.NewFromInt(200000)},
		},
		Actor: "maker",
	})
	if err != nil {
		t.Fatalf("CreateDraft failed: %v", err)
	}
	// total_allocated = 1.310.000, vendor_transfer = 1.310.000 - 10.000 - 20.000 = 1.280.000, net_cash = 1.282.500
	if !created.VendorTransferAmount.Equal(decimal.NewFromInt(1280000)) || !created.NetCashAmount.Equal(decimal.NewFromInt(1282500)) {
		t.Fatalf("unexpected amounts: transfer=%s net=%s", created.VendorTransferAmount, created.NetCashAmount)
	}

	if _, err := h.submitUC.Execute(ctx, SubmitAPPaymentCommand{ID: created.ID, Actor: "maker"}); err != nil {
		t.Fatalf("Submit failed: %v", err)
	}

	// Maker cannot approve own voucher
	if _, err := h.approveUC.Execute(ctx, ApproveAPPaymentCommand{ID: created.ID, Actor: "maker"}); !errors.Is(err, ErrPaymentMakerCheckerViolation) {
		t.Fatalf("expected ErrPaymentMakerCheckerViolation, got %v", err)
	}

	if _, err := h.approveUC.Execute(ctx, ApproveAPPaymentCommand{ID: created.ID, Actor: "checker"}); err != nil {
		t.Fatalf("Approve failed: %v", err)
	}

	// Non-cash without reference_number rejected at PostPayment
	if _, err := h.postUC.Execute(ctx, PostAPPaymentCommand{ID: created.ID, IdempotencyKey: "post-1", Actor: "poster"}); !errors.Is(err, ErrReferenceNumberRequired) {
		t.Fatalf("expected ErrReferenceNumberRequired, got %v", err)
	}

	posted, err := h.postUC.Execute(ctx, PostAPPaymentCommand{
		ID:              created.ID,
		ReferenceNumber: strPtr("TRF-MANDIRI-001"),
		IdempotencyKey:  "post-1",
		Actor:           "poster",
	})
	if err != nil {
		t.Fatalf("PostPayment failed: %v", err)
	}
	if posted.Status != PaymentStatusPosted || posted.JournalEntryID == nil {
		t.Fatalf("unexpected posted state: %+v", posted)
	}
	// Verify derived keys stay <= 120 chars
	if len(derivedSettlementKey(posted.ID, posted.Allocations[0].ID)) > MaxIdempotencyKeyLength {
		t.Fatalf("settlement derived key exceeds 120 chars")
	}
	if len(derivedReversalKey(posted.ID, posted.Allocations[0].ID)) > MaxIdempotencyKeyLength {
		t.Fatalf("reversal derived key exceeds 120 chars")
	}
	// Verify aggregated Debit lines: 2110 = 1.110.000, 2120 = 200.000, 5900 = 2.500; Credit: 1113 = 1.282.500, 4900 = 10.000, 2199 = 20.000
	if len(h.state.journals) != 1 || len(h.state.journals[0].Lines) != 6 {
		t.Fatalf("expected 1 journal with 6 lines, got %d journals / %+v", len(h.state.journals), h.state.journals)
	}

	// Idempotent PostPayment retry with same key returns same result without duplicating journal
	postedRetry, err := h.postUC.Execute(ctx, PostAPPaymentCommand{ID: created.ID, IdempotencyKey: "post-1", Actor: "poster"})
	if err != nil || postedRetry.ID != posted.ID || len(h.state.journals) != 1 {
		t.Fatalf("idempotent post retry failed: err=%v journals=%d", err, len(h.state.journals))
	}

	// Poster cannot void own posted payment
	if _, err := h.voidUC.Execute(ctx, VoidAPPaymentCommand{
		ID: posted.ID, Reason: "Salah rekening", VoidIdempotencyKey: "void-1", Actor: "poster",
	}); !errors.Is(err, ErrPaymentVoiderCannotBePoster) {
		t.Fatalf("expected ErrPaymentVoiderCannotBePoster, got %v", err)
	}

	// Reversal date before payment date rejected
	badRev := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	if _, err := h.voidUC.Execute(ctx, VoidAPPaymentCommand{
		ID: posted.ID, Reason: "Salah rekening", VoidIdempotencyKey: "void-1", ReversalDate: &badRev, Actor: "manager",
	}); !errors.Is(err, ErrInvalidReversalDate) {
		t.Fatalf("expected ErrInvalidReversalDate, got %v", err)
	}

	// Valid VoidPayment reverses both settlements and journal
	revDate := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	voided, err := h.voidUC.Execute(ctx, VoidAPPaymentCommand{
		ID: posted.ID, Reason: "Salah rekening", VoidIdempotencyKey: "void-1", ReversalDate: &revDate, Actor: "manager",
	})
	if err != nil {
		t.Fatalf("VoidPayment failed: %v", err)
	}
	if voided.Status != PaymentStatusVoided || voided.ReversalJournalEntryID == nil {
		t.Fatalf("unexpected voided state: %+v", voided)
	}
	if h.state.invoices["inv-1"].PaymentStatus != "UNPAID" || h.state.invoices["inv-2"].PaymentStatus != "UNPAID" {
		t.Fatalf("expected invoices reverted to UNPAID")
	}

	// Void idempotency checked BEFORE calling reversal ports
	revCallsBefore := h.settlement.reverseCalls
	jrnRevBefore := h.journal.reverseCalls
	if _, err := h.voidUC.Execute(ctx, VoidAPPaymentCommand{
		ID: posted.ID, Reason: "Salah rekening", VoidIdempotencyKey: "void-1", Actor: "manager",
	}); err != nil {
		t.Fatalf("idempotent void retry failed: %v", err)
	}
	if h.settlement.reverseCalls != revCallsBefore || h.journal.reverseCalls != jrnRevBefore {
		t.Fatalf("expected void idempotency check to short-circuit before calling reversal ports")
	}

	// Same void key for a different payment ID must fail with ErrDuplicateIdempotencyKey
	if _, err := h.voidUC.Execute(ctx, VoidAPPaymentCommand{
		ID: "other-pv-id", Reason: "Dup key", VoidIdempotencyKey: "void-1", Actor: "manager",
	}); !errors.Is(err, ErrDuplicateIdempotencyKey) {
		t.Fatalf("expected ErrDuplicateIdempotencyKey, got %v", err)
	}
}

func TestValidationGuardsAndPendingAllocation(t *testing.T) {
	h := newTestHarness(true)
	ctx := context.Background()

	// 1. Precision > 2 decimals rejected
	_, err := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.RequireFromString("1000.123")}},
		Actor:       "maker",
	})
	if !errors.Is(err, ErrInvalidAmountPrecision) {
		t.Fatalf("expected ErrInvalidAmountPrecision, got %v", err)
	}

	// 2. Non-treasury COA rejected
	_, err = h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1121",
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(10000)}},
		Actor:       "maker",
	})
	if !errors.Is(err, ErrInvalidTreasuryAccount) {
		t.Fatalf("expected ErrInvalidTreasuryAccount, got %v", err)
	}

	// 3. vendor_transfer_amount <= 0 rejected
	_, err = h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
		EarlyDiscountAmount: decimal.NewFromInt(50000), EarlyDiscountCOACode: strPtr("4900"),
		WithholdingTaxAmount: decimal.NewFromInt(50000), WithholdingTaxCOACode: strPtr("2199"),
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(100000)}},
		Actor:       "maker",
	})
	if !errors.Is(err, ErrInvalidPaymentAdjustment) {
		t.Fatalf("expected ErrInvalidPaymentAdjustment, got %v", err)
	}

	// 4. Future payment date rejected
	_, err = h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(10000)}},
		Actor:       "maker",
	})
	if !errors.Is(err, ErrFutureDateNotAllowed) {
		t.Fatalf("expected ErrFutureDateNotAllowed, got %v", err)
	}

	// 5. Payment date before invoice date rejected
	_, err = h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(10000)}},
		Actor:       "maker",
	})
	if !errors.Is(err, ErrPaymentDateBeforeInvoiceDate) {
		t.Fatalf("expected ErrPaymentDateBeforeInvoiceDate, got %v", err)
	}

	// 6. Non-POSTED invoice rejected
	h.state.invoices["inv-draft"] = &PayableInvoiceInfo{
		InvoiceID: "inv-draft", InvoiceNumber: "PINV/DRAFT", SupplierID: "sup-1",
		PayableCOACode: "2110", InvoiceDate: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		TotalAmount: decimal.NewFromInt(100000), RemainingAmount: decimal.NewFromInt(100000),
		InvoiceStatus: "MATCHED", PaymentStatus: "UNPAID",
	}
	_, err = h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-draft", AllocatedAmount: decimal.NewFromInt(50000)}},
		Actor:       "maker",
	})
	if !errors.Is(err, ErrInvoiceNotPayable) {
		t.Fatalf("expected ErrInvoiceNotPayable, got %v", err)
	}

	// 7. Pending allocation guard blocks parallel over-allocation & releases on ReturnForRevision
	pv1, err := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-2", AllocatedAmount: decimal.NewFromInt(300000)}},
		Actor:       "maker",
	})
	if err != nil {
		t.Fatalf("pv1 create failed: %v", err)
	}
	if _, err := h.submitUC.Execute(ctx, SubmitAPPaymentCommand{ID: pv1.ID, Actor: "maker"}); err != nil {
		t.Fatalf("pv1 submit failed: %v", err)
	}

	// pv2 tries to allocate 300k on inv-2 (remaining 500k - pending 300k = 200k available)
	_, err = h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-2", AllocatedAmount: decimal.NewFromInt(300000)}},
		Actor:       "maker",
	})
	if !errors.Is(err, ErrAllocationExceedsAvailable) {
		t.Fatalf("expected ErrAllocationExceedsAvailable, got %v", err)
	}

	// Return pv1 to DRAFT -> reservation released -> pv2 succeeds
	if _, err := h.returnUC.Execute(ctx, ReturnAPPaymentForRevisionCommand{ID: pv1.ID, Reason: "Cek ulang", Actor: "checker"}); err != nil {
		t.Fatalf("return pv1 failed: %v", err)
	}
	if _, err := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-2", AllocatedAmount: decimal.NewFromInt(300000)}},
		Actor:       "maker",
	}); err != nil {
		t.Fatalf("expected pv2 creation to succeed after reservation released, got %v", err)
	}

	// 8. SYSTEM actor is NOT exempted from maker-checker when enforced
	pvSys, err := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(10000)}},
		Actor:       "SYSTEM",
	})
	if err != nil {
		t.Fatalf("pvSys create failed: %v", err)
	}
	if _, err := h.submitUC.Execute(ctx, SubmitAPPaymentCommand{ID: pvSys.ID, Actor: "SYSTEM"}); err != nil {
		t.Fatalf("pvSys submit failed: %v", err)
	}
	if _, err := h.approveUC.Execute(ctx, ApproveAPPaymentCommand{ID: pvSys.ID, Actor: "SYSTEM"}); !errors.Is(err, ErrPaymentMakerCheckerViolation) {
		t.Fatalf("expected SYSTEM maker-checker violation, got %v", err)
	}
}

func TestPostPaymentRollbackOnJournalAndAuditFailure(t *testing.T) {
	ctx := context.Background()

	t.Run("journal failure rolls back settlement", func(t *testing.T) {
		h := newTestHarness(true)
		pv, _ := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
			SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
			PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
			Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(100000)}},
			Actor:       "maker",
		})
		_, _ = h.submitUC.Execute(ctx, SubmitAPPaymentCommand{ID: pv.ID, Actor: "maker"})
		_, _ = h.approveUC.Execute(ctx, ApproveAPPaymentCommand{ID: pv.ID, Actor: "checker"})

		h.journal.postErr = ErrFiscalPeriodNotOpen
		_, err := h.postUC.Execute(ctx, PostAPPaymentCommand{ID: pv.ID, IdempotencyKey: "jrn-fail", Actor: "poster"})
		if !errors.Is(err, ErrFiscalPeriodNotOpen) {
			t.Fatalf("expected ErrFiscalPeriodNotOpen, got %v", err)
		}
		if !h.state.invoices["inv-1"].PaidAmount.IsZero() {
			t.Fatalf("expected invoice paid_amount rolled back to 0, got %s", h.state.invoices["inv-1"].PaidAmount)
		}
		cur, _ := h.repo.FindByID(ctx, pv.ID)
		if cur.Status != PaymentStatusApproved {
			t.Fatalf("expected payment status still APPROVED, got %s", cur.Status)
		}
	})

	t.Run("audit failure rolls back settlement and journal", func(t *testing.T) {
		h := newTestHarness(true)
		pv, _ := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
			SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
			PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
			Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(100000)}},
			Actor:       "maker",
		})
		_, _ = h.submitUC.Execute(ctx, SubmitAPPaymentCommand{ID: pv.ID, Actor: "maker"})
		_, _ = h.approveUC.Execute(ctx, ApproveAPPaymentCommand{ID: pv.ID, Actor: "checker"})

		h.audit.failOnOp = "AP_PAYMENT_POSTED"
		if _, err := h.postUC.Execute(ctx, PostAPPaymentCommand{ID: pv.ID, IdempotencyKey: "aud-fail", Actor: "poster"}); err == nil {
			t.Fatalf("expected audit failure error")
		}
		if !h.state.invoices["inv-1"].PaidAmount.IsZero() || len(h.state.journals) != 0 {
			t.Fatalf("expected full rollback on audit failure")
		}
	})

	t.Run("invoice voided between approve and post fails cleanly", func(t *testing.T) {
		h := newTestHarness(true)
		pv, _ := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
			SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
			PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
			Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(100000)}},
			Actor:       "maker",
		})
		_, _ = h.submitUC.Execute(ctx, SubmitAPPaymentCommand{ID: pv.ID, Actor: "maker"})
		_, _ = h.approveUC.Execute(ctx, ApproveAPPaymentCommand{ID: pv.ID, Actor: "checker"})

		// Invoice voided externally before PostPayment
		h.state.invoices["inv-1"].InvoiceStatus = "VOIDED"
		_, err := h.postUC.Execute(ctx, PostAPPaymentCommand{ID: pv.ID, IdempotencyKey: "voided-inv", Actor: "poster"})
		if !errors.Is(err, ErrInvoiceNotPayable) {
			t.Fatalf("expected ErrInvoiceNotPayable, got %v", err)
		}
		if len(h.state.journals) != 0 {
			t.Fatalf("expected no journal posted")
		}
	})

	t.Run("concurrent settlements exceeding balance reject second", func(t *testing.T) {
		h := newTestHarness(true)
		pv1, _ := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
			SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
			PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
			Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-2", AllocatedAmount: decimal.NewFromInt(400000)}},
			Actor:       "maker",
		})
		pv2, _ := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
			SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
			PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
			Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-2", AllocatedAmount: decimal.NewFromInt(400000)}},
			Actor:       "maker",
		})
		// Force both APPROVED to simulate race window
		h.state.payments[pv1.ID].Status = PaymentStatusApproved
		h.state.payments[pv2.ID].Status = PaymentStatusApproved

		if _, err := h.postUC.Execute(ctx, PostAPPaymentCommand{ID: pv1.ID, IdempotencyKey: "race-1", Actor: "poster"}); err != nil {
			t.Fatalf("first post failed: %v", err)
		}
		if _, err := h.postUC.Execute(ctx, PostAPPaymentCommand{ID: pv2.ID, IdempotencyKey: "race-2", Actor: "poster"}); !errors.Is(err, ErrSettlementExceedsBalance) {
			t.Fatalf("expected ErrSettlementExceedsBalance on second post, got %v", err)
		}
	})
}

func TestCancelDraftAndApproved(t *testing.T) {
	h := newTestHarness(true)
	ctx := context.Background()

	pvDraft, _ := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(50000)}},
		Actor:       "maker",
	})
	if _, err := h.cancelUC.Execute(ctx, CancelAPPaymentCommand{ID: pvDraft.ID, Actor: "maker"}); err != nil {
		t.Fatalf("cancel draft failed: %v", err)
	}
	if _, err := h.repo.FindByID(ctx, pvDraft.ID); !errors.Is(err, ErrPaymentNotFound) {
		t.Fatalf("expected soft-deleted draft not found, got %v", err)
	}

	pvAppr, _ := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
		SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
		Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(50000)}},
		Actor:       "maker",
	})
	_, _ = h.submitUC.Execute(ctx, SubmitAPPaymentCommand{ID: pvAppr.ID, Actor: "maker"})
	_, _ = h.approveUC.Execute(ctx, ApproveAPPaymentCommand{ID: pvAppr.ID, Actor: "checker"})

	if _, err := h.cancelUC.Execute(ctx, CancelAPPaymentCommand{ID: pvAppr.ID, Actor: "checker"}); !errors.Is(err, ErrReasonRequired) {
		t.Fatalf("expected ErrReasonRequired for cancelling APPROVED, got %v", err)
	}
	cancelled, err := h.cancelUC.Execute(ctx, CancelAPPaymentCommand{ID: pvAppr.ID, Reason: "Batal bayar", Actor: "checker"})
	if err != nil || cancelled.Status != PaymentStatusCancelled {
		t.Fatalf("cancel approved failed: %+v err=%v", cancelled, err)
	}
	if !strings.EqualFold(cancelled.StatusString(), "CANCELLED") {
		t.Fatalf("unexpected status")
	}
}

func (r APPaymentResult) StatusString() string { return string(r.Status) }

func TestRegression_SecurityHardening(t *testing.T) {
	ctx := context.Background()

	t.Run("account verifier infra error is not wrapped as invalid treasury account", func(t *testing.T) {
		h := newTestHarness(true)
		dbErr := errors.New("pq: database unavailable")
		fakeAcc := &fakeAccounts{err: dbErr}
		uc := NewCreateAPPaymentDraft(
			h.tx, h.repo, h.repo, &fakeNumbering{state: h.state},
			&fakeSuppliers{items: map[string]*SupplierInfo{"sup-1": {ID: "sup-1", Code: "PBF-01", Name: "PT Farma", IsActive: true}}},
			h.settlement.fakePayables, fakeAcc, h.audit,
			WithLocation(time.UTC),
			WithClock(func() time.Time { return h.today }),
		)

		_, err := uc.Execute(ctx, CreateAPPaymentDraftCommand{
			SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
			PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
			Allocations: []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(10000)}},
			Actor:       "maker",
		})
		if !errors.Is(err, dbErr) {
			t.Fatalf("expected raw db error, got %v", err)
		}
		if errors.Is(err, ErrInvalidTreasuryAccount) || errors.Is(err, ErrInvalidAdjustmentAccount) {
			t.Fatalf("infra error must NOT be wrapped as validation error: %v", err)
		}
	})

	t.Run("reference_number, withholding_tax_ref, and reason length limits enforced", func(t *testing.T) {
		h := newTestHarness(true)
		tooLongRef := strings.Repeat("R", 101)
		if _, err := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
			SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
			PaymentMethod: PaymentMethodBankTransfer, TreasuryCOACode: "1113",
			ReferenceNumber: &tooLongRef,
			Allocations:     []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(10000)}},
			Actor:           "maker",
		}); !errors.Is(err, ErrInputTooLong) {
			t.Fatalf("expected ErrInputTooLong for reference_number > 100, got %v", err)
		}

		if _, err := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
			SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
			PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
			WithholdingTaxAmount:  decimal.NewFromInt(1000),
			WithholdingTaxCOACode: strPtr("2199"),
			WithholdingTaxRef:     &tooLongRef,
			Allocations:           []AllocationInput{{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(10000)}},
			Actor:                 "maker",
		}); !errors.Is(err, ErrInputTooLong) {
			t.Fatalf("expected ErrInputTooLong for withholding_tax_ref > 100, got %v", err)
		}

		tooLongReason := strings.Repeat("A", 2001)
		if _, err := h.rejectUC.Execute(ctx, RejectAPPaymentCommand{ID: "any", Reason: tooLongReason, Actor: "checker"}); !errors.Is(err, ErrInputTooLong) {
			t.Fatalf("expected ErrInputTooLong for reason > 2000, got %v", err)
		}
	})

	t.Run("submit and approve lock invoices before pending allocation guard", func(t *testing.T) {
		h := newTestHarness(true)
		pv, err := h.createUC.Execute(ctx, CreateAPPaymentDraftCommand{
			SupplierID: "sup-1", PaymentDate: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
			PaymentMethod: PaymentMethodCash, TreasuryCOACode: "1113",
			Allocations: []AllocationInput{
				{PurchaseInvoiceID: "inv-2", AllocatedAmount: decimal.NewFromInt(10000)},
				{PurchaseInvoiceID: "inv-1", AllocatedAmount: decimal.NewFromInt(10000)},
			},
			Actor: "maker",
		})
		if err != nil {
			t.Fatalf("create failed: %v", err)
		}
		h.settlement.fakePayables.lockCalls = nil
		if _, err := h.submitUC.Execute(ctx, SubmitAPPaymentCommand{ID: pv.ID, Actor: "maker"}); err != nil {
			t.Fatalf("submit failed: %v", err)
		}
		if len(h.settlement.fakePayables.lockCalls) != 1 {
			t.Fatalf("expected 1 lock call on submit, got %d", len(h.settlement.fakePayables.lockCalls))
		}
		if _, err := h.approveUC.Execute(ctx, ApproveAPPaymentCommand{ID: pv.ID, Actor: "checker"}); err != nil {
			t.Fatalf("approve failed: %v", err)
		}
		if len(h.settlement.fakePayables.lockCalls) != 2 {
			t.Fatalf("expected 2 lock calls total after approve, got %d", len(h.settlement.fakePayables.lockCalls))
		}
	})
}
