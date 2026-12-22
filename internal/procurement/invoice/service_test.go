package invoice

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/receipt"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

type fakeInvRepo struct {
	invoices    map[string]*PurchaseInvoice
	items       map[string]*PurchaseInvoiceItem
	settlements map[string]*PurchaseInvoiceSettlement
	seq         int
}

func newFakeInvRepo() *fakeInvRepo {
	return &fakeInvRepo{
		invoices:    make(map[string]*PurchaseInvoice),
		items:       make(map[string]*PurchaseInvoiceItem),
		settlements: make(map[string]*PurchaseInvoiceSettlement),
	}
}

func (f *fakeInvRepo) NextNumber(_ context.Context, date time.Time) (string, error) {
	f.seq++
	return fmt.Sprintf("PINV/%s/%05d", date.Format("200601"), f.seq), nil
}

func (f *fakeInvRepo) Create(_ context.Context, inv *PurchaseInvoice) error {
	if inv.ID == "" {
		inv.ID = uuid.NewV7().String()
	}
	for i := range inv.Items {
		if inv.Items[i].ID == "" {
			inv.Items[i].ID = uuid.NewV7().String()
		}
		inv.Items[i].PurchaseInvoiceID = inv.ID
		it := inv.Items[i]
		f.items[it.ID] = &it
	}
	cp := *inv
	f.invoices[inv.ID] = &cp
	return nil
}

func (f *fakeInvRepo) FindByID(_ context.Context, id string) (*PurchaseInvoice, error) {
	inv, ok := f.invoices[id]
	if !ok {
		return nil, ErrInvoiceNotFound
	}
	cp := *inv
	var list []PurchaseInvoiceItem
	for _, it := range f.items {
		if it.PurchaseInvoiceID == id {
			list = append(list, *it)
		}
	}
	cp.Items = list
	return &cp, nil
}

func (f *fakeInvRepo) FindByIDForUpdate(ctx context.Context, id string) (*PurchaseInvoice, error) {
	return f.FindByID(ctx, id)
}

func (f *fakeInvRepo) FindByIDs(_ context.Context, ids []string) ([]PurchaseInvoice, error) {
	var out []PurchaseInvoice
	for _, id := range ids {
		if inv, ok := f.invoices[id]; ok {
			out = append(out, *inv)
		}
	}
	return out, nil
}

func (f *fakeInvRepo) LockByIDsForUpdate(_ context.Context, _ []string) error {
	return nil
}

func (f *fakeInvRepo) FindByIdempotencyKey(ctx context.Context, key string) (*PurchaseInvoice, error) {
	for _, inv := range f.invoices {
		if inv.IdempotencyKey != nil && *inv.IdempotencyKey == key {
			return f.FindByID(ctx, inv.ID)
		}
	}
	return nil, ErrInvoiceNotFound
}

func (f *fakeInvRepo) ExistsVendorInvoiceNumber(_ context.Context, supplierID, vendorInvoiceNo string) (bool, error) {
	for _, inv := range f.invoices {
		if inv.SupplierID == supplierID && inv.VendorInvoiceNumber == vendorInvoiceNo && inv.Status != InvoiceStatusVoided {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeInvRepo) List(_ context.Context, _ ListParams) ([]PurchaseInvoice, int64, error) {
	return nil, 0, nil
}

func (f *fakeInvRepo) ListUnpaid(_ context.Context, _ procurement.PayableListFilter) ([]PurchaseInvoice, int64, error) {
	return nil, 0, nil
}

func (f *fakeInvRepo) UpdateMatch(_ context.Context, inv *PurchaseInvoice) error {
	for i := range inv.Items {
		it := inv.Items[i]
		f.items[it.ID] = &it
	}
	cp := *inv
	f.invoices[inv.ID] = &cp
	return nil
}

func (f *fakeInvRepo) UpdatePosted(_ context.Context, inv *PurchaseInvoice) error {
	cp := *inv
	f.invoices[inv.ID] = &cp
	return nil
}

func (f *fakeInvRepo) UpdateVoided(_ context.Context, inv *PurchaseInvoice) error {
	cp := *inv
	f.invoices[inv.ID] = &cp
	return nil
}

func (f *fakeInvRepo) UpdatePayment(_ context.Context, inv *PurchaseInvoice) error {
	cp := *inv
	f.invoices[inv.ID] = &cp
	return nil
}

func (f *fakeInvRepo) FindSettlementByIdempotencyKey(_ context.Context, key string) (*PurchaseInvoiceSettlement, error) {
	return f.settlements[key], nil
}

func (f *fakeInvRepo) FindSettlementByIDForUpdate(_ context.Context, id string) (*PurchaseInvoiceSettlement, error) {
	for _, s := range f.settlements {
		if s.ID == id {
			cp := *s
			return &cp, nil
		}
	}
	return nil, procurement.ErrPayableSettlementNotFound
}

func (f *fakeInvRepo) FindSettlementByReversalIdempotencyKey(_ context.Context, key string) (*PurchaseInvoiceSettlement, error) {
	for _, s := range f.settlements {
		if s.ReversalIdempotencyKey != nil && *s.ReversalIdempotencyKey == key {
			cp := *s
			return &cp, nil
		}
	}
	return nil, nil
}

func (f *fakeInvRepo) CreateSettlement(_ context.Context, s *PurchaseInvoiceSettlement) error {
	cp := *s
	f.settlements[s.IdempotencyKey] = &cp
	return nil
}

func (f *fakeInvRepo) MarkSettlementReversed(_ context.Context, s *PurchaseInvoiceSettlement) error {
	existing, ok := f.settlements[s.IdempotencyKey]
	if !ok {
		return procurement.ErrPayableSettlementNotFound
	}
	if existing.IsReversed {
		return procurement.ErrPayableSettlementAlreadyReversed
	}
	cp := *s
	f.settlements[s.IdempotencyKey] = &cp
	return nil
}

func (f *fakeInvRepo) GetPayableAging(_ context.Context, _ time.Time, _ *string) ([]procurement.PayableAgingRow, error) {
	return []procurement.PayableAgingRow{}, nil
}

func (f *fakeInvRepo) GetPayableSummaryKPI(_ context.Context, _ time.Time) (*procurement.PayableKPI, error) {
	return &procurement.PayableKPI{}, nil
}

type fakeSupReader struct{}

func (fakeSupReader) GetSupplierInfo(_ context.Context, id string) (*supplier.SupplierSummary, error) {
	return &supplier.SupplierSummary{ID: id, Code: "PBF-01", Name: "PT PBF", PaymentTermDays: 30, PayableCOACode: "2110", IsActive: true}, nil
}

type fakeMatchPort struct {
	grnItem *receipt.GRNItemForMatch
}

func (f *fakeMatchPort) GetGRNItemForMatch(_ context.Context, _ string) (*receipt.GRNItemForMatch, error) {
	return f.grnItem, nil
}

func (f *fakeMatchPort) ConsumeGRNItemInvoicedQty(_ context.Context, items []receipt.InvoiceMatchAllocation) error {
	for _, a := range items {
		f.grnItem.InvoicedQty = f.grnItem.InvoicedQty.Add(a.Quantity)
		f.grnItem.RemainingQty = f.grnItem.ReceivedQty.Sub(f.grnItem.InvoicedQty)
	}
	return nil
}

func (f *fakeMatchPort) ReleaseGRNItemInvoicedQty(_ context.Context, items []receipt.InvoiceMatchAllocation) error {
	for _, a := range items {
		f.grnItem.InvoicedQty = f.grnItem.InvoicedQty.Sub(a.Quantity)
		f.grnItem.RemainingQty = f.grnItem.ReceivedQty.Sub(f.grnItem.InvoicedQty)
	}
	return nil
}

type fakeCatReader struct{}

func (fakeCatReader) GetPurchasableItem(_ context.Context, id string) (*procurement.CatalogItemInfo, error) {
	disc := "5199"
	return &procurement.CatalogItemInfo{
		ItemID:         id,
		ItemType:       enums.ItemTypeMedication,
		ProductLineCOA: &procurement.CatalogProductLineCOA{PurchaseDiscountCOACode: &disc},
	}, nil
}

type fakeJPort struct {
	reversedIDs []string
}

func (f *fakeJPort) PostProcurementJournal(_ context.Context, input procurement.ProcurementJournalInput) (*procurement.ProcurementJournalOutput, error) {
	d, c := decimal.Zero, decimal.Zero
	for _, l := range input.Lines {
		if l.EntryPosition == procurement.JournalEntryPositionDebit {
			d = d.Add(l.Amount)
		} else {
			c = c.Add(l.Amount)
		}
	}
	if !d.Equal(c) {
		return nil, fmt.Errorf("unbalanced: debit=%s credit=%s", d, c)
	}
	return &procurement.ProcurementJournalOutput{JournalEntryID: "jv-ap-1", EntryNumber: "PRC/202612/00002"}, nil
}

func (f *fakeJPort) ReverseProcurementJournal(_ context.Context, journalEntryID, _ string, _ string) (*procurement.ProcurementJournalOutput, error) {
	f.reversedIDs = append(f.reversedIDs, journalEntryID)
	return &procurement.ProcurementJournalOutput{JournalEntryID: "rev-" + journalEntryID, EntryNumber: "REV/202612/00001"}, nil
}

type fakeAccVer struct{}

func (fakeAccVer) ResolvePostableAccountByCode(_ context.Context, code string) (*procurement.COAAccountInfo, error) {
	return &procurement.COAAccountInfo{ID: "acc-" + code, Code: code, AccountType: enums.AccountTypeLiability, IsActive: true, IsPostable: true}, nil
}

func TestInvoice_3WayMatchPostAndSettlement(t *testing.T) {
	repo := newFakeInvRepo()
	matchPort := &fakeMatchPort{
		grnItem: &receipt.GRNItemForMatch{
			GRNItemID:    "grni-1",
			GRNID:        "grn-1",
			GRNNumber:    "GRN/202612/00001",
			GRNStatus:    receipt.DocStatusPosted,
			SupplierID:   "sup-1",
			POItemID:     "poi-1",
			ItemID:       "obat-1",
			ReceivedQty:  decimal.NewFromInt(10),
			RemainingQty: decimal.NewFromInt(10),
			LineTotal:    decimal.RequireFromString("111000.00"),
			GRIRCOACode:  "2119",
		},
	}

	svc := NewService(repo, fakeSupReader{}, matchPort, fakeCatReader{}, &fakeJPort{}, fakeAccVer{})
	ctx := context.Background()

	// Buat faktur dengan selisih diskon tambahan 1.000 (total 110.000 vs GRN 111.000)
	inv, err := svc.CreateDraft(ctx, CreateInvoiceRequest{
		VendorInvoiceNumber: "FKT-PBF-001",
		SupplierID:          "sup-1",
		InvoiceDate:         "2026-12-12",
		Items: []InvoiceItemRequest{
			{
				GRNItemID:      "grni-1",
				InvoicedQty:    decimal.NewFromInt(10),
				UnitPrice:      decimal.NewFromInt(10000),
				DiscountAmount: decimal.NewFromInt(1000),
				TaxAmount:      decimal.NewFromInt(11000),
			},
		},
	}, "keuangan")
	if err != nil {
		t.Fatalf("CreateDraft failed: %v", err)
	}
	if !inv.Items[0].VarianceAmount.Equal(decimal.RequireFromString("-1000.00")) {
		t.Fatalf("expected variance -1000.00, got %s", inv.Items[0].VarianceAmount)
	}

	if _, err := svc.Match3Way(ctx, inv.ID, "keuangan"); err != nil {
		t.Fatalf("Match3Way failed: %v", err)
	}

	posted, err := svc.PostInvoice(ctx, inv.ID, "inv-post-1", "keuangan")
	if err != nil {
		t.Fatalf("PostInvoice failed: %v", err)
	}
	if posted.Status != InvoiceStatusPosted || posted.PaymentStatus != procurement.PayablePaymentStatusUnpaid {
		t.Fatalf("unexpected posted invoice: %+v", posted)
	}

	// Pelunasan sebagian 50.000
	s1, err := svc.RecordPaymentSettlement(ctx, procurement.RecordPayableSettlementCommand{
		InvoiceID:      inv.ID,
		PaymentRefID:   "PAY-1",
		PaymentDate:    time.Date(2026, time.December, 15, 0, 0, 0, 0, time.UTC),
		Amount:         decimal.NewFromInt(50000),
		IdempotencyKey: "pay-key-1",
		Actor:          "kasir",
	})
	if err != nil || s1.PaymentStatus != procurement.PayablePaymentStatusPartiallyPaid {
		t.Fatalf("partial settlement failed: %+v err=%v", s1, err)
	}

	// Void faktur yang sudah dicicil wajib ditolak
	if _, err := svc.VoidInvoice(ctx, inv.ID, "Salah input", "keuangan"); !errors.Is(err, ErrInvoiceAlreadyPaid) {
		t.Fatalf("expected ErrInvoiceAlreadyPaid, got %v", err)
	}

	// Pelunasan melebihi sisa 60.000 wajib ditolak
	if _, err := svc.RecordPaymentSettlement(ctx, procurement.RecordPayableSettlementCommand{
		InvoiceID:      inv.ID,
		PaymentRefID:   "PAY-OVER",
		PaymentDate:    time.Date(2026, time.December, 16, 0, 0, 0, 0, time.UTC),
		Amount:         decimal.NewFromInt(70000),
		IdempotencyKey: "pay-key-over",
		Actor:          "kasir",
	}); !errors.Is(err, procurement.ErrSettlementExceedsBalance) {
		t.Fatalf("expected ErrSettlementExceedsBalance, got %v", err)
	}

	// Pelunasan sisa 60.000 -> PAID
	s2, err := svc.RecordPaymentSettlement(ctx, procurement.RecordPayableSettlementCommand{
		InvoiceID:      inv.ID,
		PaymentRefID:   "PAY-2",
		PaymentDate:    time.Date(2026, time.December, 16, 0, 0, 0, 0, time.UTC),
		Amount:         decimal.NewFromInt(60000),
		IdempotencyKey: "pay-key-2",
		Actor:          "kasir",
	})
	if err != nil || s2.PaymentStatus != procurement.PayablePaymentStatusPaid || !s2.RemainingAmount.IsZero() {
		t.Fatalf("final settlement failed: %+v err=%v", s2, err)
	}
}

func TestInvoice_VoidReversesJournalGRIRMismatchAndDupOverInvoice(t *testing.T) {
	repo := newFakeInvRepo()
	jPort := &fakeJPort{}
	matchPort := &fakeMatchPort{
		grnItem: &receipt.GRNItemForMatch{
			GRNItemID:    "grni-1",
			GRNID:        "grn-1",
			GRNNumber:    "GRN/202612/00001",
			GRNStatus:    receipt.DocStatusPosted,
			SupplierID:   "sup-1",
			POItemID:     "poi-1",
			ItemID:       "obat-1",
			ReceivedQty:  decimal.NewFromInt(10),
			RemainingQty: decimal.NewFromInt(10),
			LineTotal:    decimal.RequireFromString("100000.00"),
			GRIRCOACode:  "2119",
		},
	}

	svc := NewService(repo, fakeSupReader{}, matchPort, fakeCatReader{}, jPort, fakeAccVer{})
	ctx := context.Background()

	// 1. GR-IR COA mismatch ditolak
	_, err := svc.CreateDraft(ctx, CreateInvoiceRequest{
		VendorInvoiceNumber: "FKT-MISMATCH",
		SupplierID:          "sup-1",
		InvoiceDate:         "2026-12-12",
		GRIRCOACode:         "2118",
		Items: []InvoiceItemRequest{
			{GRNItemID: "grni-1", InvoicedQty: decimal.NewFromInt(5), UnitPrice: decimal.NewFromInt(10000)},
		},
	}, "keuangan")
	if !errors.Is(err, ErrInvoiceGRIRCOAMismatch) {
		t.Fatalf("expected ErrInvoiceGRIRCOAMismatch, got %v", err)
	}

	// 2. Duplikat grn_item_id yang totalnya melebihi remaining_qty wajib ditolak
	_, err = svc.CreateDraft(ctx, CreateInvoiceRequest{
		VendorInvoiceNumber: "FKT-DUP",
		SupplierID:          "sup-1",
		InvoiceDate:         "2026-12-12",
		Items: []InvoiceItemRequest{
			{GRNItemID: "grni-1", InvoicedQty: decimal.NewFromInt(6), UnitPrice: decimal.NewFromInt(10000)},
			{GRNItemID: "grni-1", InvoicedQty: decimal.NewFromInt(6), UnitPrice: decimal.NewFromInt(10000)},
		},
	}, "keuangan")
	if !errors.Is(err, receipt.ErrOverInvoiceGRN) {
		t.Fatalf("expected ErrOverInvoiceGRN on duplicate grn_item_id, got %v", err)
	}

	// 3. Post -> Void (belum dibayar) membalik jurnal akuntansi + biaya tambahan
	inv, err := svc.CreateDraft(ctx, CreateInvoiceRequest{
		VendorInvoiceNumber:  "FKT-VOID-OK",
		SupplierID:           "sup-1",
		InvoiceDate:          "2026-12-12",
		AdditionalCostAmount: decimal.NewFromInt(2500),
		Items: []InvoiceItemRequest{
			{GRNItemID: "grni-1", InvoicedQty: decimal.NewFromInt(4), UnitPrice: decimal.NewFromInt(10000)},
		},
	}, "keuangan")
	if err != nil {
		t.Fatalf("CreateDraft failed: %v", err)
	}
	if !inv.AdditionalCostAmount.Equal(decimal.NewFromInt(2500)) || !inv.TotalAmount.Equal(decimal.NewFromInt(42500)) {
		t.Fatalf("expected additional_cost=2500 & total=42500, got add=%s total=%s", inv.AdditionalCostAmount, inv.TotalAmount)
	}
	if _, err := svc.Match3Way(ctx, inv.ID, "keuangan"); err != nil {
		t.Fatalf("Match3Way failed: %v", err)
	}
	posted, err := svc.PostInvoice(ctx, inv.ID, "inv-void-post-1", "keuangan")
	if err != nil {
		t.Fatalf("PostInvoice failed: %v", err)
	}
	voided, err := svc.VoidInvoice(ctx, posted.ID, "Faktur salah nominal", "keuangan")
	if err != nil {
		t.Fatalf("VoidInvoice failed: %v", err)
	}
	if voided.Status != InvoiceStatusVoided || len(jPort.reversedIDs) != 1 || jPort.reversedIDs[0] != "jv-ap-1" {
		t.Fatalf("expected voided invoice with reversed journal jv-ap-1, got status=%s reversed=%v", voided.Status, jPort.reversedIDs)
	}
}

func TestInvoice_ReversePaymentSettlementAndInvoiceStatus(t *testing.T) {
	repo := newFakeInvRepo()
	matchPort := &fakeMatchPort{
		grnItem: &receipt.GRNItemForMatch{
			GRNItemID:    "grni-1",
			GRNID:        "grn-1",
			GRNNumber:    "GRN/202612/00001",
			GRNStatus:    receipt.DocStatusPosted,
			SupplierID:   "sup-1",
			POItemID:     "poi-1",
			ItemID:       "obat-1",
			ReceivedQty:  decimal.NewFromInt(10),
			RemainingQty: decimal.NewFromInt(10),
			LineTotal:    decimal.RequireFromString("100000.00"),
			GRIRCOACode:  "2119",
		},
	}

	svc := NewService(repo, fakeSupReader{}, matchPort, fakeCatReader{}, &fakeJPort{}, fakeAccVer{})
	ctx := context.Background()

	inv, err := svc.CreateDraft(ctx, CreateInvoiceRequest{
		VendorInvoiceNumber: "FKT-REV-001",
		SupplierID:          "sup-1",
		InvoiceDate:         "2026-12-10",
		Items: []InvoiceItemRequest{
			{GRNItemID: "grni-1", InvoicedQty: decimal.NewFromInt(10), UnitPrice: decimal.NewFromInt(10000)},
		},
	}, "keuangan")
	if err != nil {
		t.Fatalf("CreateDraft failed: %v", err)
	}

	// Summary exposes DRAFT before posting
	sumDraft, err := svc.GetPayableSummary(ctx, inv.ID)
	if err != nil || sumDraft.InvoiceStatus != string(InvoiceStatusDraft) {
		t.Fatalf("expected InvoiceStatus DRAFT, got %+v err=%v", sumDraft, err)
	}

	if _, err := svc.Match3Way(ctx, inv.ID, "keuangan"); err != nil {
		t.Fatalf("Match3Way failed: %v", err)
	}
	if _, err := svc.PostInvoice(ctx, inv.ID, "post-rev-1", "keuangan"); err != nil {
		t.Fatalf("PostInvoice failed: %v", err)
	}

	sumPosted, err := svc.GetPayableSummary(ctx, inv.ID)
	if err != nil || sumPosted.InvoiceStatus != string(InvoiceStatusPosted) {
		t.Fatalf("expected InvoiceStatus POSTED, got %+v err=%v", sumPosted, err)
	}

	settled, err := svc.RecordPaymentSettlement(ctx, procurement.RecordPayableSettlementCommand{
		InvoiceID:      inv.ID,
		PaymentRefID:   "PV/202612/00001",
		PaymentDate:    time.Date(2026, time.December, 12, 0, 0, 0, 0, time.UTC),
		Amount:         decimal.NewFromInt(100000),
		IdempotencyKey: "pv-settle:1:1",
		Actor:          "treasury",
	})
	if err != nil {
		t.Fatalf("RecordPaymentSettlement failed: %v", err)
	}
	if settled.SettlementID == "" || settled.PaymentStatus != procurement.PayablePaymentStatusPaid {
		t.Fatalf("expected SettlementID and PAID, got %+v", settled)
	}

	revDate := time.Date(2026, time.December, 15, 0, 0, 0, 0, time.UTC)
	reversed, err := svc.ReversePaymentSettlement(ctx, procurement.ReversePayableSettlementCommand{
		InvoiceID:      inv.ID,
		SettlementID:   settled.SettlementID,
		ReversalDate:   revDate,
		Reason:         "Salah rekening",
		IdempotencyKey: "pv-rev:1:1",
		Actor:          "manager",
	})
	if err != nil {
		t.Fatalf("ReversePaymentSettlement failed: %v", err)
	}
	if reversed.PaymentStatus != procurement.PayablePaymentStatusUnpaid || !reversed.PaidAmount.IsZero() {
		t.Fatalf("expected UNPAID and PaidAmount 0 after reversal, got %+v", reversed)
	}

	// Idempotent retry with same key succeeds
	reversedRetry, err := svc.ReversePaymentSettlement(ctx, procurement.ReversePayableSettlementCommand{
		InvoiceID:      inv.ID,
		SettlementID:   settled.SettlementID,
		ReversalDate:   revDate,
		Reason:         "Salah rekening",
		IdempotencyKey: "pv-rev:1:1",
		Actor:          "manager",
	})
	if err != nil || reversedRetry.SettlementID != settled.SettlementID {
		t.Fatalf("idempotent reversal retry failed: %+v err=%v", reversedRetry, err)
	}

	// Reversing again with a different key is rejected
	if _, err := svc.ReversePaymentSettlement(ctx, procurement.ReversePayableSettlementCommand{
		InvoiceID:      inv.ID,
		SettlementID:   settled.SettlementID,
		ReversalDate:   revDate,
		Reason:         "Retry beda key",
		IdempotencyKey: "pv-rev:1:diff",
		Actor:          "manager",
	}); !errors.Is(err, procurement.ErrPayableSettlementAlreadyReversed) {
		t.Fatalf("expected ErrPayableSettlementAlreadyReversed, got %v", err)
	}
}

type fakeCreditPort struct {
	credits  map[string]*receipt.ReturnCreditSummary
	consumed int
	released int
}

func (f *fakeCreditPort) GetReturnCreditForInvoice(_ context.Context, returnID string) (*receipt.ReturnCreditSummary, error) {
	c, ok := f.credits[returnID]
	if !ok {
		return nil, receipt.ErrReturnNotFound
	}
	cp := *c
	return &cp, nil
}

func (f *fakeCreditPort) ConsumeReturnCreditNotes(_ context.Context, allocs []receipt.ReturnCreditAllocation, _ string) ([]receipt.ReturnCreditSummary, error) {
	f.consumed++
	var out []receipt.ReturnCreditSummary
	for _, a := range allocs {
		c, ok := f.credits[a.PurchaseReturnID]
		if !ok {
			return nil, receipt.ErrReturnNotFound
		}
		if a.Amount.GreaterThan(c.RemainingCreditAmount) {
			return nil, receipt.ErrCreditNoteBalanceExceeded
		}
		c.AppliedCreditAmount = c.AppliedCreditAmount.Add(a.Amount)
		c.RemainingCreditAmount = c.TotalAmount.Sub(c.AppliedCreditAmount)
		if c.RemainingCreditAmount.IsZero() {
			c.SettlementStatus = receipt.ReturnSettlementStatusApplied
		} else {
			c.SettlementStatus = receipt.ReturnSettlementStatusPartiallyApplied
		}
		out = append(out, *c)
	}
	return out, nil
}

func (f *fakeCreditPort) ReleaseReturnCreditNotes(_ context.Context, allocs []receipt.ReturnCreditAllocation, _ string) error {
	f.released++
	for _, a := range allocs {
		c, ok := f.credits[a.PurchaseReturnID]
		if !ok {
			return receipt.ErrReturnNotFound
		}
		c.AppliedCreditAmount = c.AppliedCreditAmount.Sub(a.Amount)
		if c.AppliedCreditAmount.IsNegative() {
			c.AppliedCreditAmount = decimal.Zero
		}
		c.RemainingCreditAmount = c.TotalAmount.Sub(c.AppliedCreditAmount)
		if c.AppliedCreditAmount.IsZero() {
			c.SettlementStatus = receipt.ReturnSettlementStatusOpen
		} else {
			c.SettlementStatus = receipt.ReturnSettlementStatusPartiallyApplied
		}
	}
	return nil
}

func TestInvoice_CreditNoteDeductionAutoPaidSettlementAndVoidRelease(t *testing.T) {
	repo := newFakeInvRepo()
	matchPort := &fakeMatchPort{
		grnItem: &receipt.GRNItemForMatch{
			GRNItemID:    "grni-cn-1",
			GRNID:        "grn-cn-1",
			GRNNumber:    "GRN/202612/00010",
			GRNStatus:    receipt.DocStatusPosted,
			SupplierID:   "sup-1",
			POItemID:     "poi-1",
			ItemID:       "obat-1",
			ReceivedQty:  decimal.NewFromInt(100),
			RemainingQty: decimal.NewFromInt(100),
			LineTotal:    decimal.NewFromInt(11100000),
			GRIRCOACode:  "2119",
		},
	}
	cnNo := "CN-001"
	creditPort := &fakeCreditPort{
		credits: map[string]*receipt.ReturnCreditSummary{
			"ret-cn-1": {
				ReturnID:               "ret-cn-1",
				ReturnNumber:           "RET/202612/00001",
				SupplierID:             "sup-1",
				VendorCreditNoteNumber: &cnNo,
				CreditCOACode:          "2118",
				TotalAmount:            decimal.NewFromInt(1110000),
				AppliedCreditAmount:    decimal.Zero,
				RemainingCreditAmount:  decimal.NewFromInt(1110000),
				Status:                 receipt.DocStatusPosted,
				ResolutionType:         receipt.ReturnResolutionCreditNote,
				SettlementStatus:       receipt.ReturnSettlementStatusOpen,
			},
		},
	}
	jp := &fakeJPort{}
	svc := NewService(repo, fakeSupReader{}, matchPort, fakeCatReader{}, jp, fakeAccVer{}, WithReturnCreditPort(creditPort))
	ctx := context.Background()

	// 1. Create Invoice Rp 11.100.000 with Credit Note Rp 1.110.000 -> Net Payable Rp 9.990.000
	inv, err := svc.CreateDraft(ctx, CreateInvoiceRequest{
		VendorInvoiceNumber: "INV-PBF-001",
		SupplierID:          "sup-1",
		InvoiceDate:         "2026-12-20",
		GRIRCOACode:         "2119",
		Items: []InvoiceItemRequest{
			{
				GRNItemID:   "grni-cn-1",
				InvoicedQty: decimal.NewFromInt(100),
				UnitPrice:   decimal.NewFromInt(100000),
				TaxAmount:   decimal.NewFromInt(1100000),
			},
		},
		CreditAllocations: []InvoiceCreditAllocationRequest{
			{PurchaseReturnID: "ret-cn-1", AllocatedAmount: decimal.NewFromInt(1110000)},
		},
	}, "finance")
	if err != nil {
		t.Fatalf("CreateDraft with credit note failed: %v", err)
	}
	if !inv.TotalAmount.Equal(decimal.NewFromInt(11100000)) ||
		!inv.CreditNoteAmount.Equal(decimal.NewFromInt(1110000)) ||
		!inv.NetPayableAmount.Equal(decimal.NewFromInt(9990000)) ||
		!inv.RemainingAmount.Equal(decimal.NewFromInt(9990000)) {
		t.Fatalf("unexpected invoice amounts: %+v", inv)
	}

	if _, err := svc.Match3Way(ctx, inv.ID, "finance"); err != nil {
		t.Fatalf("Match3Way failed: %v", err)
	}
	posted, err := svc.PostInvoice(ctx, inv.ID, "pinv-cn-idem-1", "finance")
	if err != nil {
		t.Fatalf("PostInvoice failed: %v", err)
	}
	if posted.Status != InvoiceStatusPosted || posted.PaymentStatus != procurement.PayablePaymentStatusUnpaid || creditPort.consumed != 1 {
		t.Fatalf("unexpected posted state: %+v consumed=%d", posted, creditPort.consumed)
	}
	if creditPort.credits["ret-cn-1"].SettlementStatus != receipt.ReturnSettlementStatusApplied {
		t.Fatalf("expected credit note APPLIED, got %s", creditPort.credits["ret-cn-1"].SettlementStatus)
	}

	// 2. Settlement capped at NetPayableAmount (9.990.000)
	if _, err := svc.RecordPaymentSettlement(ctx, procurement.RecordPayableSettlementCommand{
		InvoiceID:      inv.ID,
		PaymentRefID:   "PV-OVER",
		PaymentDate:    time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC),
		Amount:         decimal.NewFromInt(10000000),
		IdempotencyKey: "pv-over-1",
		Actor:          "treasury",
	}); !errors.Is(err, procurement.ErrSettlementExceedsBalance) {
		t.Fatalf("expected ErrSettlementExceedsBalance when exceeding net payable, got %v", err)
	}

	settled, err := svc.RecordPaymentSettlement(ctx, procurement.RecordPayableSettlementCommand{
		InvoiceID:      inv.ID,
		PaymentRefID:   "PV-NET",
		PaymentDate:    time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC),
		Amount:         decimal.NewFromInt(9990000),
		IdempotencyKey: "pv-net-1",
		Actor:          "treasury",
	})
	if err != nil || settled.PaymentStatus != procurement.PayablePaymentStatusPaid || !settled.RemainingAmount.IsZero() {
		t.Fatalf("expected PAID at net payable, got %+v err=%v", settled, err)
	}

	// Reverse settlement so we can void invoice
	if _, err := svc.ReversePaymentSettlement(ctx, procurement.ReversePayableSettlementCommand{
		InvoiceID:      inv.ID,
		SettlementID:   settled.SettlementID,
		ReversalDate:   time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC),
		Reason:         "Koreksi pembayaran",
		IdempotencyKey: "pv-net-rev-1",
		Actor:          "manager",
	}); err != nil {
		t.Fatalf("ReversePaymentSettlement failed: %v", err)
	}

	// 3. VoidInvoice releases Credit Note back to OPEN
	if _, err := svc.VoidInvoice(ctx, inv.ID, "Faktur salah", "finance"); err != nil {
		t.Fatalf("VoidInvoice failed: %v", err)
	}
	if creditPort.released != 1 || creditPort.credits["ret-cn-1"].SettlementStatus != receipt.ReturnSettlementStatusOpen {
		t.Fatalf("expected credit note released back to OPEN, got released=%d state=%s", creditPort.released, creditPort.credits["ret-cn-1"].SettlementStatus)
	}

	// 4. Full Credit Note covering 100% of a new invoice -> auto PAID
	matchPort.grnItem.RemainingQty = decimal.NewFromInt(10)
	matchPort.grnItem.ReceivedQty = decimal.NewFromInt(10)
	matchPort.grnItem.InvoicedQty = decimal.Zero
	matchPort.grnItem.LineTotal = decimal.NewFromInt(1110000)
	invFullCN, err := svc.CreateDraft(ctx, CreateInvoiceRequest{
		VendorInvoiceNumber: "INV-PBF-FULLCN",
		SupplierID:          "sup-1",
		InvoiceDate:         "2026-12-22",
		GRIRCOACode:         "2119",
		Items: []InvoiceItemRequest{
			{GRNItemID: "grni-cn-1", InvoicedQty: decimal.NewFromInt(10), UnitPrice: decimal.NewFromInt(100000), TaxAmount: decimal.NewFromInt(110000)},
		},
		CreditAllocations: []InvoiceCreditAllocationRequest{
			{PurchaseReturnID: "ret-cn-1", AllocatedAmount: decimal.NewFromInt(1110000)},
		},
	}, "finance")
	if err != nil {
		t.Fatalf("CreateDraft full CN failed: %v", err)
	}
	if _, err := svc.Match3Way(ctx, invFullCN.ID, "finance"); err != nil {
		t.Fatalf("Match3Way full CN failed: %v", err)
	}
	postedFullCN, err := svc.PostInvoice(ctx, invFullCN.ID, "pinv-fullcn-1", "finance")
	if err != nil {
		t.Fatalf("PostInvoice full CN failed: %v", err)
	}
	if postedFullCN.PaymentStatus != procurement.PayablePaymentStatusPaid || !postedFullCN.RemainingAmount.IsZero() {
		t.Fatalf("expected auto PAID when net payable == 0, got %+v", postedFullCN)
	}
}
