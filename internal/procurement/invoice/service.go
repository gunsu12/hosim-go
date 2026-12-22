package invoice

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"uuid"

	"hosim-go/internal/audit"
	"hosim-go/internal/database"
	"hosim-go/internal/procurement"
	"hosim-go/internal/procurement/receipt"
	"hosim-go/internal/procurement/supplier"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

const defaultGRIRCOACode = "2119"

// Service mengelola Purchase Invoice, 3-Way Matching, pengakuan Hutang PBF, serta kontrak AP untuk finance.
type Service interface {
	procurement.PayableInvoiceReader
	procurement.PayableSettlementPort

	CreateDraft(ctx context.Context, req CreateInvoiceRequest, actor string) (*InvoiceResponse, error)
	GetByID(ctx context.Context, id string) (*InvoiceResponse, error)
	List(ctx context.Context, params ListParams) ([]InvoiceResponse, int64, error)
	Match3Way(ctx context.Context, id string, actor string) (*InvoiceResponse, error)
	PostInvoice(ctx context.Context, id string, idempotencyKey string, actor string) (*InvoiceResponse, error)
	VoidInvoice(ctx context.Context, id string, reason string, actor string) (*InvoiceResponse, error)
}

// ServiceOption mengonfigurasi dependensi opsional untuk Invoice Service.
type ServiceOption func(*service)

// WithTransactionManager menyuntikkan TransactionManager untuk transaksi DB atomik.
func WithTransactionManager(tm database.TransactionManager) ServiceOption {
	return func(s *service) { s.txManager = tm }
}

// WithAuditWriter menyuntikkan AuditWriter untuk jejak audit faktur & pelunasan.
func WithAuditWriter(aw audit.AuditWriter) ServiceOption {
	return func(s *service) { s.auditWriter = aw }
}

// WithReturnCreditPort menyuntikkan port pengelola saldo Nota Kredit retur pembelian.
func WithReturnCreditPort(p receipt.ReturnCreditPort) ServiceOption {
	return func(s *service) { s.creditPort = p }
}

type service struct {
	repo            Repository
	supplierReader  supplier.Reader
	receiptMatch    receipt.InvoiceMatchPort
	creditPort      receipt.ReturnCreditPort
	catalogReader   procurement.CatalogItemReader
	journalPort     procurement.AccountingJournalPort
	accountVerifier procurement.AccountVerifier
	txManager       database.TransactionManager
	auditWriter     audit.AuditWriter
}

// NewService membuat instance Service Purchase Invoice.
func NewService(
	repo Repository,
	supplierReader supplier.Reader,
	receiptMatch receipt.InvoiceMatchPort,
	catalogReader procurement.CatalogItemReader,
	journalPort procurement.AccountingJournalPort,
	accountVerifier procurement.AccountVerifier,
	opts ...ServiceOption,
) Service {
	s := &service{
		repo:            repo,
		supplierReader:  supplierReader,
		receiptMatch:    receiptMatch,
		catalogReader:   catalogReader,
		journalPort:     journalPort,
		accountVerifier: accountVerifier,
	}
	if cp, ok := receiptMatch.(receipt.ReturnCreditPort); ok {
		s.creditPort = cp
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

func (s *service) runInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	if s.txManager != nil {
		return s.txManager.WithTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *service) writeAudit(ctx context.Context, operator, action, resourceID string, before, after any) error {
	if s.auditWriter == nil {
		return nil
	}
	actor := audit.ResolveActor(ctx, operator)
	return s.auditWriter.Write(ctx, audit.AuditEntry{
		ActorID:       actor.ActorID,
		ActorUsername: actor.ActorUsername,
		ActorRole:     actor.ActorRole,
		Action:        action,
		ResourceType:  "PURCHASE_INVOICE",
		ResourceID:    resourceID,
		Before:        before,
		After:         after,
		CorrelationID: actor.CorrelationID,
		Timestamp:     time.Now().UTC(),
	})
}

func (s *service) resolveLiabilityCOA(ctx context.Context, code string) error {
	if s.accountVerifier == nil {
		return nil
	}
	acc, err := s.accountVerifier.ResolvePostableAccountByCode(ctx, code)
	if err != nil {
		return err
	}
	if acc.AccountType != "" && acc.AccountType != enums.AccountTypeLiability {
		return procurement.ErrInvalidAccountType
	}
	return nil
}

func (s *service) CreateDraft(ctx context.Context, req CreateInvoiceRequest, actor string) (*InvoiceResponse, error) {
	if len(req.Items) == 0 {
		return nil, ErrInvoiceEmptyItems
	}
	if req.AdditionalCostAmount.IsNegative() {
		return nil, ErrInvalidInvoiceInput
	}

	sup, err := s.supplierReader.GetSupplierInfo(ctx, strings.TrimSpace(req.SupplierID))
	if err != nil {
		return nil, err
	}

	vendorInvNo := strings.TrimSpace(req.VendorInvoiceNumber)
	if vendorInvNo == "" {
		return nil, ErrInvalidInvoiceInput
	}

	invDate, err := parseDate(req.InvoiceDate)
	if err != nil {
		return nil, err
	}
	dueDate := invDate.AddDate(0, 0, sup.PaymentTermDays)
	if req.DueDate != nil && strings.TrimSpace(*req.DueDate) != "" {
		dueDate, err = parseDate(*req.DueDate)
		if err != nil {
			return nil, err
		}
	}

	grirCode := strings.TrimSpace(req.GRIRCOACode)
	items := make([]PurchaseInvoiceItem, 0, len(req.Items))
	invoicedByGRNItem := make(map[string]decimal.Decimal, len(req.Items))
	subtotal := decimal.Zero
	discTotal := decimal.Zero
	taxTotal := decimal.Zero
	grandTotal := decimal.Zero

	for _, ri := range req.Items {
		if !ri.InvoicedQty.IsPositive() {
			return nil, ErrInvalidInvoiceInput
		}
		if ri.UnitPrice.IsNegative() || ri.DiscountAmount.IsNegative() || ri.TaxAmount.IsNegative() {
			return nil, ErrInvalidInvoiceInput
		}

		grnItemID := strings.TrimSpace(ri.GRNItemID)
		grnMatch, err := s.receiptMatch.GetGRNItemForMatch(ctx, grnItemID)
		if err != nil {
			return nil, err
		}
		if grnMatch.GRNStatus != receipt.DocStatusPosted {
			return nil, receipt.ErrGRNNotPostedForInvoice
		}
		if grnMatch.SupplierID != sup.ID {
			return nil, ErrInvoiceSupplierMismatch
		}
		matchedCOA := strings.TrimSpace(grnMatch.GRIRCOACode)
		if grirCode == "" {
			if matchedCOA != "" {
				grirCode = matchedCOA
			} else {
				grirCode = defaultGRIRCOACode
			}
		} else if matchedCOA != "" && matchedCOA != grirCode {
			return nil, ErrInvoiceGRIRCOAMismatch
		}

		invoicedByGRNItem[grnItemID] = invoicedByGRNItem[grnItemID].Add(ri.InvoicedQty)
		if invoicedByGRNItem[grnItemID].GreaterThan(grnMatch.RemainingQty) {
			return nil, receipt.ErrOverInvoiceGRN
		}

		gross := ri.InvoicedQty.Mul(ri.UnitPrice).Round(2)
		disc := ri.DiscountAmount.Round(2)
		if disc.GreaterThan(gross) {
			return nil, ErrInvalidInvoiceInput
		}
		net := gross.Sub(disc)
		tax := ri.TaxAmount.Round(2)
		lineTotal := net.Add(tax)

		grnMatchedAmt := grnMatch.LineTotal.Mul(ri.InvoicedQty).Div(grnMatch.ReceivedQty).Round(2)
		variance := lineTotal.Sub(grnMatchedAmt).Round(2)

		subtotal = subtotal.Add(gross)
		discTotal = discTotal.Add(disc)
		taxTotal = taxTotal.Add(tax)
		grandTotal = grandTotal.Add(lineTotal)

		items = append(items, PurchaseInvoiceItem{
			POItemID:         grnMatch.POItemID,
			GRNItemID:        grnMatch.GRNItemID,
			ItemID:           grnMatch.ItemID,
			InvoicedQty:      ri.InvoicedQty,
			UnitPrice:        ri.UnitPrice.Round(2),
			DiscountAmount:   disc,
			TaxAmount:        tax,
			LineTotal:        lineTotal,
			GRNMatchedAmount: grnMatchedAmt,
			VarianceAmount:   variance,
		})
	}

	if err := s.resolveLiabilityCOA(ctx, sup.PayableCOACode); err != nil {
		return nil, err
	}
	if err := s.resolveLiabilityCOA(ctx, grirCode); err != nil {
		return nil, err
	}

	invoiceTotal := grandTotal.Add(req.AdditionalCostAmount.Round(2))
	creditNoteTotal := decimal.Zero
	creditAllocs := make([]PurchaseInvoiceCreditAllocation, 0, len(req.CreditAllocations))
	if len(req.CreditAllocations) > 0 {
		if s.creditPort == nil {
			return nil, ErrInvoiceCreditNoteInvalid
		}
		seenReturns := make(map[string]struct{}, len(req.CreditAllocations))
		for _, ca := range req.CreditAllocations {
			retID := strings.TrimSpace(ca.PurchaseReturnID)
			if retID == "" {
				return nil, ErrInvoiceCreditNoteInvalid
			}
			if _, dup := seenReturns[retID]; dup {
				return nil, ErrInvoiceDuplicateCreditNote
			}
			seenReturns[retID] = struct{}{}

			amt := ca.AllocatedAmount.Round(2)
			if !ca.AllocatedAmount.IsPositive() || !ca.AllocatedAmount.Equal(amt) {
				return nil, ErrInvalidInvoiceInput
			}
			retSum, err := s.creditPort.GetReturnCreditForInvoice(ctx, retID)
			if err != nil {
				return nil, err
			}
			if retSum.Status != receipt.DocStatusPosted {
				return nil, receipt.ErrReturnNotPosted
			}
			if retSum.ResolutionType != receipt.ReturnResolutionCreditNote {
				return nil, receipt.ErrReturnNotCreditNote
			}
			if retSum.SupplierID != sup.ID {
				return nil, receipt.ErrReturnSupplierMismatch
			}
			if amt.GreaterThan(retSum.RemainingCreditAmount) {
				return nil, receipt.ErrCreditNoteBalanceExceeded
			}
			if err := s.resolveLiabilityCOA(ctx, retSum.CreditCOACode); err != nil {
				return nil, err
			}
			creditNoteTotal = creditNoteTotal.Add(amt)
			creditAllocs = append(creditAllocs, PurchaseInvoiceCreditAllocation{
				PurchaseReturnID:       retSum.ReturnID,
				ReturnNumber:           retSum.ReturnNumber,
				VendorCreditNoteNumber: retSum.VendorCreditNoteNumber,
				CreditCOACode:          retSum.CreditCOACode,
				AllocatedAmount:        amt,
			})
		}
		if creditNoteTotal.GreaterThan(invoiceTotal) {
			return nil, ErrInvoiceCreditNoteExceedsTotal
		}
	}

	op := normalizeActor(actor)
	now := time.Now().UTC()
	var inv *PurchaseInvoice

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		exists, err := s.repo.ExistsVendorInvoiceNumber(txCtx, sup.ID, vendorInvNo)
		if err != nil {
			return err
		}
		if exists {
			return ErrInvoiceDuplicateVendorNo
		}

		invNum, err := s.repo.NextNumber(txCtx, invDate)
		if err != nil {
			return err
		}
		inv = &PurchaseInvoice{
			InvoiceNumber:        invNum,
			VendorInvoiceNumber:  vendorInvNo,
			TaxInvoiceNumber:     trimPtr(req.TaxInvoiceNumber),
			SupplierID:           sup.ID,
			InvoiceDate:          invDate,
			DueDate:              dueDate,
			PayableCOACode:       sup.PayableCOACode,
			GRIRCOACode:          grirCode,
			Subtotal:             subtotal,
			DiscountAmount:       discTotal,
			TaxAmount:            taxTotal,
			AdditionalCostAmount: req.AdditionalCostAmount.Round(2),
			TotalAmount:          invoiceTotal,
			CreditNoteAmount:     creditNoteTotal,
			PaidAmount:           decimal.Zero,
			Status:               InvoiceStatusDraft,
			PaymentStatus:        procurement.PayablePaymentStatusUnpaid,
			Notes:                trimPtr(req.Notes),
			CreatedAt:            now,
			CreatedBy:            op,
			UpdatedAt:            now,
			UpdatedBy:            op,
			Items:                items,
			CreditAllocations:    creditAllocs,
		}
		if err := s.repo.Create(txCtx, inv); err != nil {
			if procurement.IsUniqueViolation(err) {
				return ErrInvoiceDuplicateVendorNo
			}
			return err
		}
		return s.writeAudit(txCtx, op, "INVOICE_CREATE", inv.ID, nil, ToInvoiceResponse(inv))
	}); err != nil {
		return nil, err
	}

	res := ToInvoiceResponse(inv)
	return &res, nil
}

func (s *service) GetByID(ctx context.Context, id string) (*InvoiceResponse, error) {
	inv, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	res := ToInvoiceResponse(inv)
	return &res, nil
}

func (s *service) List(ctx context.Context, params ListParams) ([]InvoiceResponse, int64, error) {
	rows, total, err := s.repo.List(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	res := make([]InvoiceResponse, len(rows))
	for i := range rows {
		res[i] = ToInvoiceResponse(&rows[i])
	}
	return res, total, nil
}

func (s *service) Match3Way(ctx context.Context, id string, actor string) (*InvoiceResponse, error) {
	op := normalizeActor(actor)
	var updated *PurchaseInvoice

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		inv, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if inv.Status != InvoiceStatusDraft {
			return ErrInvoiceInvalidTransition
		}
		before := ToInvoiceResponse(inv)

		for i := range inv.Items {
			it := &inv.Items[i]
			grnMatch, err := s.receiptMatch.GetGRNItemForMatch(txCtx, it.GRNItemID)
			if err != nil {
				return err
			}
			if grnMatch.GRNStatus != receipt.DocStatusPosted {
				return receipt.ErrGRNNotPostedForInvoice
			}
			if it.InvoicedQty.GreaterThan(grnMatch.RemainingQty) {
				return receipt.ErrOverInvoiceGRN
			}
			it.GRNMatchedAmount = grnMatch.LineTotal.Mul(it.InvoicedQty).Div(grnMatch.ReceivedQty).Round(2)
			it.VarianceAmount = it.LineTotal.Sub(it.GRNMatchedAmount).Round(2)
		}

		if len(inv.CreditAllocations) > 0 {
			if s.creditPort == nil {
				return ErrInvoiceCreditNoteInvalid
			}
			for _, ca := range inv.CreditAllocations {
				retSum, err := s.creditPort.GetReturnCreditForInvoice(txCtx, ca.PurchaseReturnID)
				if err != nil {
					return err
				}
				if retSum.Status != receipt.DocStatusPosted {
					return receipt.ErrReturnNotPosted
				}
				if retSum.ResolutionType != receipt.ReturnResolutionCreditNote {
					return receipt.ErrReturnNotCreditNote
				}
				if retSum.SupplierID != inv.SupplierID {
					return receipt.ErrReturnSupplierMismatch
				}
				if ca.AllocatedAmount.GreaterThan(retSum.RemainingCreditAmount) {
					return receipt.ErrCreditNoteBalanceExceeded
				}
			}
		}

		now := time.Now().UTC()
		inv.Status = InvoiceStatusMatched
		inv.MatchedAt = &now
		inv.MatchedBy = &op
		inv.UpdatedAt = now
		inv.UpdatedBy = op

		if err := s.repo.UpdateMatch(txCtx, inv); err != nil {
			return err
		}
		updated = inv
		return s.writeAudit(txCtx, op, "INVOICE_MATCH_3WAY", inv.ID, before, ToInvoiceResponse(inv))
	}); err != nil {
		return nil, err
	}

	res := ToInvoiceResponse(updated)
	return &res, nil
}

func (s *service) PostInvoice(ctx context.Context, id string, idempotencyKey string, actor string) (*InvoiceResponse, error) {
	cleanKey := strings.TrimSpace(idempotencyKey)
	if cleanKey == "" {
		return nil, ErrIdempotencyRequired
	}
	op := normalizeActor(actor)
	var posted *PurchaseInvoice

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if existing, err := s.repo.FindByIdempotencyKey(txCtx, cleanKey); err == nil && existing != nil {
			if existing.ID == id {
				posted = existing
				return nil
			}
			return procurement.ErrDuplicateIdempotencyKey
		} else if err != nil && !errors.Is(err, ErrInvoiceNotFound) {
			return err
		}

		inv, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if inv.Status == InvoiceStatusPosted {
			if inv.IdempotencyKey != nil && *inv.IdempotencyKey == cleanKey {
				posted = inv
				return nil
			}
			return ErrInvoiceInvalidTransition
		}
		if inv.Status != InvoiceStatusMatched {
			return ErrInvoiceInvalidTransition
		}
		before := ToInvoiceResponse(inv)

		allocs := make([]receipt.InvoiceMatchAllocation, len(inv.Items))
		grnMatchedTotal := decimal.Zero
		varianceTotal := decimal.Zero
		for i, it := range inv.Items {
			allocs[i] = receipt.InvoiceMatchAllocation{
				GRNItemID: it.GRNItemID,
				Quantity:  it.InvoicedQty,
			}
			grnMatchedTotal = grnMatchedTotal.Add(it.GRNMatchedAmount.Round(2))
			varianceTotal = varianceTotal.Add(it.VarianceAmount.Round(2))
		}

		if err := s.receiptMatch.ConsumeGRNItemInvoicedQty(txCtx, allocs); err != nil {
			return err
		}

		creditByCOA := make(map[string]decimal.Decimal)
		if len(inv.CreditAllocations) > 0 {
			if s.creditPort == nil {
				return ErrInvoiceCreditNoteInvalid
			}
			retAllocs := make([]receipt.ReturnCreditAllocation, len(inv.CreditAllocations))
			for i, ca := range inv.CreditAllocations {
				retAllocs[i] = receipt.ReturnCreditAllocation{
					PurchaseReturnID: ca.PurchaseReturnID,
					Amount:           ca.AllocatedAmount,
				}
				creditByCOA[ca.CreditCOACode] = creditByCOA[ca.CreditCOACode].Add(ca.AllocatedAmount.Round(2))
			}
			if _, err := s.creditPort.ConsumeReturnCreditNotes(txCtx, retAllocs, op); err != nil {
				return err
			}
		}

		netPayable := inv.NetPayableAmount().Round(2)
		if inv.TotalAmount.IsPositive() || grnMatchedTotal.IsPositive() {
			if s.journalPort == nil || s.accountVerifier == nil {
				return errors.New("accounting port dan account verifier wajib tersedia saat posting faktur")
			}

			lines := make([]procurement.ProcurementJournalLine, 0, 4+len(creditByCOA))
			memo := fmt.Sprintf("Faktur Pembelian %s (Vendor Inv: %s)", inv.InvoiceNumber, inv.VendorInvoiceNumber)

			if grnMatchedTotal.IsPositive() {
				grirAcc, err := s.accountVerifier.ResolvePostableAccountByCode(txCtx, inv.GRIRCOACode)
				if err != nil {
					return err
				}
				lines = append(lines, procurement.ProcurementJournalLine{
					AccountID:     grirAcc.ID,
					EntryPosition: procurement.JournalEntryPositionDebit,
					Amount:        grnMatchedTotal,
					Memo:          &memo,
				})
			}

			if !varianceTotal.IsZero() {
				varCode, err := s.resolveVarianceCOACode(txCtx, inv.Items)
				if err != nil {
					return err
				}
				varAcc, err := s.accountVerifier.ResolvePostableAccountByCode(txCtx, varCode)
				if err != nil {
					return err
				}
				pos := procurement.JournalEntryPositionDebit
				if varianceTotal.IsNegative() {
					pos = procurement.JournalEntryPositionCredit
				}
				lines = append(lines, procurement.ProcurementJournalLine{
					AccountID:     varAcc.ID,
					EntryPosition: pos,
					Amount:        varianceTotal.Abs(),
					Memo:          &memo,
				})
			}

			if inv.AdditionalCostAmount.IsPositive() {
				addCostCOA := inv.GRIRCOACode
				if mappedCode, err := s.resolveVarianceCOACode(txCtx, inv.Items); err == nil && strings.TrimSpace(mappedCode) != "" {
					addCostCOA = mappedCode
				}
				addAcc, err := s.accountVerifier.ResolvePostableAccountByCode(txCtx, addCostCOA)
				if err != nil {
					return err
				}
				addMemo := fmt.Sprintf("Biaya Tambahan %s", memo)
				lines = append(lines, procurement.ProcurementJournalLine{
					AccountID:     addAcc.ID,
					EntryPosition: procurement.JournalEntryPositionDebit,
					Amount:        inv.AdditionalCostAmount.Round(2),
					Memo:          &addMemo,
				})
			}

			cnCOACodes := make([]string, 0, len(creditByCOA))
			for code := range creditByCOA {
				cnCOACodes = append(cnCOACodes, code)
			}
			sort.Strings(cnCOACodes)
			for _, code := range cnCOACodes {
				amt := creditByCOA[code].Round(2)
				if !amt.IsPositive() {
					continue
				}
				cnAcc, err := s.accountVerifier.ResolvePostableAccountByCode(txCtx, code)
				if err != nil {
					return err
				}
				cnMemo := fmt.Sprintf("Potongan Nota Kredit %s", memo)
				lines = append(lines, procurement.ProcurementJournalLine{
					AccountID:     cnAcc.ID,
					EntryPosition: procurement.JournalEntryPositionCredit,
					Amount:        amt,
					Memo:          &cnMemo,
				})
			}

			if netPayable.IsPositive() {
				apAcc, err := s.accountVerifier.ResolvePostableAccountByCode(txCtx, inv.PayableCOACode)
				if err != nil {
					return err
				}
				lines = append(lines, procurement.ProcurementJournalLine{
					AccountID:     apAcc.ID,
					EntryPosition: procurement.JournalEntryPositionCredit,
					Amount:        netPayable,
					Memo:          &memo,
				})
			}

			refNo := inv.VendorInvoiceNumber
			jKey := "pinv:" + cleanKey
			jRes, err := s.journalPort.PostProcurementJournal(txCtx, procurement.ProcurementJournalInput{
				EntryDate:       inv.InvoiceDate,
				Description:     memo,
				ReferenceNumber: &refNo,
				IdempotencyKey:  &jKey,
				SourceModule:    "PROCUREMENT",
				SourceID:        "PURCHASE_INVOICE:" + inv.ID,
				Lines:           lines,
				Actor:           op,
			})
			if err != nil {
				return err
			}
			inv.JournalEntryID = &jRes.JournalEntryID
		}

		now := time.Now().UTC()
		inv.Status = InvoiceStatusPosted
		if netPayable.IsZero() {
			inv.PaymentStatus = procurement.PayablePaymentStatusPaid
		} else {
			inv.PaymentStatus = procurement.PayablePaymentStatusUnpaid
		}
		inv.IdempotencyKey = &cleanKey
		inv.PostedAt = &now
		inv.PostedBy = &op
		inv.UpdatedAt = now
		inv.UpdatedBy = op

		if err := s.repo.UpdatePosted(txCtx, inv); err != nil {
			if procurement.IsUniqueViolation(err) {
				return procurement.ErrDuplicateIdempotencyKey
			}
			return err
		}
		posted = inv
		return s.writeAudit(txCtx, op, "INVOICE_POST", inv.ID, before, ToInvoiceResponse(inv))
	}); err != nil {
		return nil, err
	}

	res := ToInvoiceResponse(posted)
	return &res, nil
}

func (s *service) VoidInvoice(ctx context.Context, id string, reason string, actor string) (*InvoiceResponse, error) {
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		return nil, ErrInvoiceVoidReasonReq
	}
	op := normalizeActor(actor)
	var voided *PurchaseInvoice

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		inv, err := s.repo.FindByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if inv.Status == InvoiceStatusVoided {
			return ErrInvoiceInvalidTransition
		}
		if inv.PaidAmount.IsPositive() {
			return ErrInvoiceAlreadyPaid
		}
		before := ToInvoiceResponse(inv)

		if inv.Status == InvoiceStatusPosted {
			allocs := make([]receipt.InvoiceMatchAllocation, len(inv.Items))
			for i, it := range inv.Items {
				allocs[i] = receipt.InvoiceMatchAllocation{
					GRNItemID: it.GRNItemID,
					Quantity:  it.InvoicedQty,
				}
			}
			if err := s.receiptMatch.ReleaseGRNItemInvoicedQty(txCtx, allocs); err != nil {
				return err
			}
			if len(inv.CreditAllocations) > 0 {
				if s.creditPort == nil {
					return ErrInvoiceCreditNoteInvalid
				}
				retAllocs := make([]receipt.ReturnCreditAllocation, len(inv.CreditAllocations))
				for i, ca := range inv.CreditAllocations {
					retAllocs[i] = receipt.ReturnCreditAllocation{
						PurchaseReturnID: ca.PurchaseReturnID,
						Amount:           ca.AllocatedAmount,
					}
				}
				if err := s.creditPort.ReleaseReturnCreditNotes(txCtx, retAllocs, op); err != nil {
					return err
				}
			}
			if inv.JournalEntryID != nil && strings.TrimSpace(*inv.JournalEntryID) != "" {
				if s.journalPort == nil {
					return errors.New("accounting port wajib tersedia untuk pembalikan jurnal faktur")
				}
				if _, err := s.journalPort.ReverseProcurementJournal(
					txCtx,
					strings.TrimSpace(*inv.JournalEntryID),
					fmt.Sprintf("Void Faktur %s: %s", inv.InvoiceNumber, cleanReason),
					op,
				); err != nil {
					return err
				}
			}
		}

		now := time.Now().UTC()
		inv.Status = InvoiceStatusVoided
		inv.PaymentStatus = procurement.PayablePaymentStatusVoided
		inv.VoidedAt = &now
		inv.VoidedBy = &op
		inv.VoidReason = &cleanReason
		inv.UpdatedAt = now
		inv.UpdatedBy = op

		if err := s.repo.UpdateVoided(txCtx, inv); err != nil {
			return err
		}
		voided = inv
		return s.writeAudit(txCtx, op, "INVOICE_VOID", inv.ID, before, ToInvoiceResponse(inv))
	}); err != nil {
		return nil, err
	}

	res := ToInvoiceResponse(voided)
	return &res, nil
}

// GetPayableSummary mengimplementasikan procurement.PayableInvoiceReader.
func (s *service) GetPayableSummary(ctx context.Context, invoiceID string) (*procurement.PayableInvoiceSummary, error) {
	inv, err := s.repo.FindByID(ctx, invoiceID)
	if err != nil {
		if errors.Is(err, ErrInvoiceNotFound) {
			return nil, procurement.ErrPayableInvoiceNotFound
		}
		return nil, err
	}
	sup, err := s.supplierReader.GetSupplierInfo(ctx, inv.SupplierID)
	if err != nil {
		return nil, err
	}
	return &procurement.PayableInvoiceSummary{
		InvoiceID:        inv.ID,
		InvoiceNumber:    inv.InvoiceNumber,
		SupplierID:       inv.SupplierID,
		SupplierCode:     sup.Code,
		SupplierName:     sup.Name,
		PayableCOACode:   inv.PayableCOACode,
		InvoiceDate:      inv.InvoiceDate,
		DueDate:          inv.DueDate,
		TotalAmount:      inv.TotalAmount,
		CreditNoteAmount: inv.CreditNoteAmount,
		PaidAmount:       inv.PaidAmount,
		RemainingAmount:  inv.RemainingAmount(),
		InvoiceStatus:    string(inv.Status),
		PaymentStatus:    inv.PaymentStatus,
	}, nil
}

// GetPayableSummariesByIDs mengimplementasikan procurement.PayableInvoiceReader secara batch.
func (s *service) GetPayableSummariesByIDs(ctx context.Context, invoiceIDs []string) (map[string]procurement.PayableInvoiceSummary, error) {
	uniqueIDs := dedupeTrimmed(invoiceIDs)
	out := make(map[string]procurement.PayableInvoiceSummary, len(uniqueIDs))
	if len(uniqueIDs) == 0 {
		return out, nil
	}

	rows, err := s.repo.FindByIDs(ctx, uniqueIDs)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return out, nil
	}

	supIDs := make([]string, 0, len(rows))
	for i := range rows {
		supIDs = append(supIDs, rows[i].SupplierID)
	}
	supMap := make(map[string]supplier.SupplierSummary)
	if br, ok := s.supplierReader.(supplier.BatchReader); ok {
		fetched, sErr := br.GetSuppliersByIDs(ctx, supIDs)
		if sErr != nil {
			return nil, sErr
		}
		supMap = fetched
	} else {
		for _, sid := range dedupeTrimmed(supIDs) {
			sup, sErr := s.supplierReader.GetSupplierInfo(ctx, sid)
			if sErr != nil {
				return nil, sErr
			}
			supMap[sid] = *sup
		}
	}

	for i := range rows {
		inv := &rows[i]
		sup := supMap[inv.SupplierID]
		out[inv.ID] = procurement.PayableInvoiceSummary{
			InvoiceID:        inv.ID,
			InvoiceNumber:    inv.InvoiceNumber,
			SupplierID:       inv.SupplierID,
			SupplierCode:     sup.Code,
			SupplierName:     sup.Name,
			PayableCOACode:   inv.PayableCOACode,
			InvoiceDate:      inv.InvoiceDate,
			DueDate:          inv.DueDate,
			TotalAmount:      inv.TotalAmount,
			CreditNoteAmount: inv.CreditNoteAmount,
			PaidAmount:       inv.PaidAmount,
			RemainingAmount:  inv.RemainingAmount(),
			InvoiceStatus:    string(inv.Status),
			PaymentStatus:    inv.PaymentStatus,
		}
	}
	return out, nil
}

// LockPayablesForReservation mengunci baris faktur secara deterministik (urutan id menaik)
// untuk mencegah TOCTOU race pada pending allocation guard.
func (s *service) LockPayablesForReservation(ctx context.Context, invoiceIDs []string) error {
	uniqueIDs := dedupeTrimmed(invoiceIDs)
	if len(uniqueIDs) == 0 {
		return nil
	}
	sort.Strings(uniqueIDs)
	return s.repo.LockByIDsForUpdate(ctx, uniqueIDs)
}

func dedupeTrimmed(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

// ListUnpaidPayables mengimplementasikan procurement.PayableInvoiceReader.
func (s *service) ListUnpaidPayables(ctx context.Context, filter procurement.PayableListFilter) ([]procurement.PayableInvoiceSummary, int64, error) {
	rows, total, err := s.repo.ListUnpaid(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	supCache := make(map[string]*supplier.SupplierSummary)
	out := make([]procurement.PayableInvoiceSummary, len(rows))
	for i := range rows {
		inv := &rows[i]
		sup, ok := supCache[inv.SupplierID]
		if !ok {
			if fetched, sErr := s.supplierReader.GetSupplierInfo(ctx, inv.SupplierID); sErr == nil {
				sup = fetched
				supCache[inv.SupplierID] = fetched
			}
		}
		var sCode, sName string
		if sup != nil {
			sCode = sup.Code
			sName = sup.Name
		}
		out[i] = procurement.PayableInvoiceSummary{
			InvoiceID:        inv.ID,
			InvoiceNumber:    inv.InvoiceNumber,
			SupplierID:       inv.SupplierID,
			SupplierCode:     sCode,
			SupplierName:     sName,
			PayableCOACode:   inv.PayableCOACode,
			InvoiceDate:      inv.InvoiceDate,
			DueDate:          inv.DueDate,
			TotalAmount:      inv.TotalAmount,
			CreditNoteAmount: inv.CreditNoteAmount,
			PaidAmount:       inv.PaidAmount,
			RemainingAmount:  inv.RemainingAmount(),
			InvoiceStatus:    string(inv.Status),
			PaymentStatus:    inv.PaymentStatus,
		}
	}
	return out, total, nil
}

// GetPayableAging mengimplementasikan procurement.PayableInvoiceReader.
func (s *service) GetPayableAging(ctx context.Context, asOfDate time.Time, supplierID *string) ([]procurement.PayableAgingRow, error) {
	normDate := time.Date(asOfDate.Year(), asOfDate.Month(), asOfDate.Day(), 0, 0, 0, 0, time.UTC)
	return s.repo.GetPayableAging(ctx, normDate, supplierID)
}

// GetPayableSummaryKPI mengimplementasikan procurement.PayableInvoiceReader.
func (s *service) GetPayableSummaryKPI(ctx context.Context, asOfDate time.Time) (*procurement.PayableKPI, error) {
	normDate := time.Date(asOfDate.Year(), asOfDate.Month(), asOfDate.Day(), 0, 0, 0, 0, time.UTC)
	return s.repo.GetPayableSummaryKPI(ctx, normDate)
}

// RecordPaymentSettlement mengimplementasikan procurement.PayableSettlementPort secara atomik & idempoten.
func (s *service) RecordPaymentSettlement(ctx context.Context, cmd procurement.RecordPayableSettlementCommand) (*procurement.PayableSettlementResult, error) {
	cleanKey := strings.TrimSpace(cmd.IdempotencyKey)
	if cleanKey == "" {
		return nil, ErrIdempotencyRequired
	}
	if !cmd.Amount.IsPositive() {
		return nil, ErrInvalidInvoiceInput
	}

	op := normalizeActor(cmd.Actor)
	var result *procurement.PayableSettlementResult

	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if existing, err := s.repo.FindSettlementByIdempotencyKey(txCtx, cleanKey); err != nil {
			return err
		} else if existing != nil {
			if existing.PurchaseInvoiceID != cmd.InvoiceID {
				return procurement.ErrDuplicateIdempotencyKey
			}
			inv, err := s.repo.FindByID(txCtx, existing.PurchaseInvoiceID)
			if err != nil {
				return err
			}
			result = &procurement.PayableSettlementResult{
				SettlementID:    existing.ID,
				InvoiceID:       inv.ID,
				PaidAmount:      inv.PaidAmount,
				RemainingAmount: inv.RemainingAmount(),
				PaymentStatus:   inv.PaymentStatus,
			}
			return nil
		}

		inv, err := s.repo.FindByIDForUpdate(txCtx, cmd.InvoiceID)
		if err != nil {
			if errors.Is(err, ErrInvoiceNotFound) {
				return procurement.ErrPayableInvoiceNotFound
			}
			return err
		}
		if inv.Status != InvoiceStatusPosted {
			return ErrInvoiceNotPayable
		}

		nextPaid := inv.PaidAmount.Add(cmd.Amount.Round(2))
		netPayable := inv.NetPayableAmount().Round(2)
		if nextPaid.GreaterThan(netPayable) {
			return procurement.ErrSettlementExceedsBalance
		}

		before := ToInvoiceResponse(inv)
		now := time.Now().UTC()
		inv.PaidAmount = nextPaid
		if inv.PaidAmount.Equal(netPayable) {
			inv.PaymentStatus = procurement.PayablePaymentStatusPaid
		} else {
			inv.PaymentStatus = procurement.PayablePaymentStatusPartiallyPaid
		}
		inv.UpdatedAt = now
		inv.UpdatedBy = op

		settlement := &PurchaseInvoiceSettlement{
			ID:                uuid.NewV7().String(),
			PurchaseInvoiceID: inv.ID,
			PaymentRefID:      strings.TrimSpace(cmd.PaymentRefID),
			PaymentDate:       time.Date(cmd.PaymentDate.Year(), cmd.PaymentDate.Month(), cmd.PaymentDate.Day(), 0, 0, 0, 0, time.UTC),
			Amount:            cmd.Amount.Round(2),
			IdempotencyKey:    cleanKey,
			CreatedAt:         now,
			CreatedBy:         op,
		}
		if err := s.repo.CreateSettlement(txCtx, settlement); err != nil {
			if procurement.IsUniqueViolation(err) {
				return procurement.ErrDuplicateIdempotencyKey
			}
			return err
		}
		if err := s.repo.UpdatePayment(txCtx, inv); err != nil {
			return err
		}

		result = &procurement.PayableSettlementResult{
			SettlementID:    settlement.ID,
			InvoiceID:       inv.ID,
			PaidAmount:      inv.PaidAmount,
			RemainingAmount: inv.RemainingAmount(),
			PaymentStatus:   inv.PaymentStatus,
		}
		return s.writeAudit(txCtx, op, "INVOICE_SETTLEMENT", inv.ID, before, ToInvoiceResponse(inv))
	}); err != nil {
		return nil, err
	}

	return result, nil
}

// ReversePaymentSettlement mengimplementasikan procurement.PayableSettlementPort secara atomik & idempoten.
func (s *service) ReversePaymentSettlement(ctx context.Context, cmd procurement.ReversePayableSettlementCommand) (*procurement.PayableSettlementResult, error) {
	cleanKey := strings.TrimSpace(cmd.IdempotencyKey)
	if cleanKey == "" {
		return nil, ErrIdempotencyRequired
	}
	cleanReason := strings.TrimSpace(cmd.Reason)
	if cleanReason == "" {
		return nil, ErrInvoiceVoidReasonReq
	}
	settlementID := strings.TrimSpace(cmd.SettlementID)
	if settlementID == "" {
		return nil, procurement.ErrPayableSettlementNotFound
	}

	op := normalizeActor(cmd.Actor)
	revDate := time.Date(cmd.ReversalDate.Year(), cmd.ReversalDate.Month(), cmd.ReversalDate.Day(), 0, 0, 0, 0, time.UTC)
	if cmd.ReversalDate.IsZero() {
		now := time.Now().UTC()
		revDate = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	}

	var result *procurement.PayableSettlementResult
	if err := s.runInTx(ctx, func(txCtx context.Context) error {
		if existing, err := s.repo.FindSettlementByReversalIdempotencyKey(txCtx, cleanKey); err != nil {
			return err
		} else if existing != nil {
			if existing.PurchaseInvoiceID != cmd.InvoiceID || existing.ID != settlementID {
				return procurement.ErrDuplicateIdempotencyKey
			}
			inv, err := s.repo.FindByID(txCtx, existing.PurchaseInvoiceID)
			if err != nil {
				return err
			}
			result = &procurement.PayableSettlementResult{
				SettlementID:    existing.ID,
				InvoiceID:       inv.ID,
				PaidAmount:      inv.PaidAmount,
				RemainingAmount: inv.RemainingAmount(),
				PaymentStatus:   inv.PaymentStatus,
			}
			return nil
		}

		inv, err := s.repo.FindByIDForUpdate(txCtx, cmd.InvoiceID)
		if err != nil {
			if errors.Is(err, ErrInvoiceNotFound) {
				return procurement.ErrPayableInvoiceNotFound
			}
			return err
		}
		if inv.Status != InvoiceStatusPosted {
			return ErrInvoiceNotPayable
		}

		st, err := s.repo.FindSettlementByIDForUpdate(txCtx, settlementID)
		if err != nil {
			return err
		}
		if st.PurchaseInvoiceID != inv.ID {
			return procurement.ErrPayableSettlementNotFound
		}
		if st.IsReversed {
			if st.ReversalIdempotencyKey != nil && *st.ReversalIdempotencyKey == cleanKey {
				result = &procurement.PayableSettlementResult{
					SettlementID:    st.ID,
					InvoiceID:       inv.ID,
					PaidAmount:      inv.PaidAmount,
					RemainingAmount: inv.RemainingAmount(),
					PaymentStatus:   inv.PaymentStatus,
				}
				return nil
			}
			return procurement.ErrPayableSettlementAlreadyReversed
		}

		before := ToInvoiceResponse(inv)
		now := time.Now().UTC()

		st.IsReversed = true
		st.ReversalDate = &revDate
		st.ReversedAt = &now
		st.ReversedBy = &op
		st.ReversalReason = &cleanReason
		st.ReversalIdempotencyKey = &cleanKey

		if err := s.repo.MarkSettlementReversed(txCtx, st); err != nil {
			if procurement.IsUniqueViolation(err) {
				return procurement.ErrDuplicateIdempotencyKey
			}
			return err
		}

		nextPaid := inv.PaidAmount.Sub(st.Amount).Round(2)
		if nextPaid.IsNegative() {
			nextPaid = decimal.Zero
		}
		inv.PaidAmount = nextPaid
		netPayable := inv.NetPayableAmount().Round(2)
		switch {
		case nextPaid.IsZero() && netPayable.IsPositive():
			inv.PaymentStatus = procurement.PayablePaymentStatusUnpaid
		case nextPaid.LessThan(netPayable):
			inv.PaymentStatus = procurement.PayablePaymentStatusPartiallyPaid
		default:
			inv.PaymentStatus = procurement.PayablePaymentStatusPaid
		}
		inv.UpdatedAt = now
		inv.UpdatedBy = op

		if err := s.repo.UpdatePayment(txCtx, inv); err != nil {
			return err
		}

		result = &procurement.PayableSettlementResult{
			SettlementID:    st.ID,
			InvoiceID:       inv.ID,
			PaidAmount:      inv.PaidAmount,
			RemainingAmount: inv.RemainingAmount(),
			PaymentStatus:   inv.PaymentStatus,
		}
		return s.writeAudit(txCtx, op, "INVOICE_SETTLEMENT_REVERSED", inv.ID, before, ToInvoiceResponse(inv))
	}); err != nil {
		return nil, err
	}

	return result, nil
}

func (s *service) resolveVarianceCOACode(ctx context.Context, items []PurchaseInvoiceItem) (string, error) {
	if s.catalogReader != nil {
		for _, it := range items {
			catItem, err := s.catalogReader.GetPurchasableItem(ctx, it.ItemID)
			if err != nil {
				continue
			}
			if catItem.ProductLineCOA != nil {
				if catItem.ProductLineCOA.PurchaseDiscountCOACode != nil && strings.TrimSpace(*catItem.ProductLineCOA.PurchaseDiscountCOACode) != "" {
					return strings.TrimSpace(*catItem.ProductLineCOA.PurchaseDiscountCOACode), nil
				}
				if catItem.ProductLineCOA.InventoryCOACode != nil && strings.TrimSpace(*catItem.ProductLineCOA.InventoryCOACode) != "" {
					return strings.TrimSpace(*catItem.ProductLineCOA.InventoryCOACode), nil
				}
				if catItem.ProductLineCOA.AssetCOACode != nil && strings.TrimSpace(*catItem.ProductLineCOA.AssetCOACode) != "" {
					return strings.TrimSpace(*catItem.ProductLineCOA.AssetCOACode), nil
				}
			}
		}
	}
	return "", ErrVarianceCOARequired
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*p)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func parseDate(s string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %v", ErrInvalidDateFormat, err)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
}

func normalizeActor(actor string) string {
	a := strings.TrimSpace(actor)
	if a == "" {
		return "SYSTEM"
	}
	return a
}
