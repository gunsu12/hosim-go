package treasury

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

const (
	auditResourceType        = "AP_PAYMENT"
	maxReferenceLength       = 100
	maxNotesLength           = 2000
	maxAllocationNotesLength = 1000
	maxReasonLength          = 2000
)

func validateMaxLen(s string, max int) error {
	if utf8.RuneCountInString(s) > max {
		return fmt.Errorf("%w (maksimal %d karakter)", ErrInputTooLong, max)
	}
	return nil
}

func validateOptionalMaxLen(p *string, max int) error {
	if p == nil {
		return nil
	}
	return validateMaxLen(*p, max)
}

func validateReason(reason string) (string, error) {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return "", ErrReasonRequired
	}
	if err := validateMaxLen(trimmed, maxReasonLength); err != nil {
		return "", err
	}
	return trimmed, nil
}

func normalizeActor(actor string) string {
	trimmed := strings.TrimSpace(actor)
	if trimmed == "" {
		return "SYSTEM"
	}
	return trimmed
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

func normalizeDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func businessToday(cfg UseCaseConfig) time.Time {
	now := cfg.nowFn().In(cfg.location)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func validateNotFutureDate(d time.Time, cfg UseCaseConfig) error {
	norm := normalizeDate(d)
	if norm.Format("2006-01-02") > businessToday(cfg).Format("2006-01-02") {
		return ErrFutureDateNotAllowed
	}
	return nil
}

func validateIdempotencyKey(key string) (string, error) {
	clean := strings.TrimSpace(key)
	if clean == "" || len(clean) > MaxIdempotencyKeyLength {
		return "", ErrIdempotencyKeyRequired
	}
	return clean, nil
}

func derivedSettlementKey(paymentID, allocationID string) string {
	return fmt.Sprintf("pv-settle:%s:%s", paymentID, allocationID)
}

func derivedReversalKey(paymentID, allocationID string) string {
	return fmt.Sprintf("pv-rev:%s:%s", paymentID, allocationID)
}

func derivedJournalKey(paymentID string) string {
	return fmt.Sprintf("pv-jrn:%s", paymentID)
}

func writeAuditIfConfigured(ctx context.Context, aw AuditWriter, actor, action, resourceID string, before, after any, now time.Time) error {
	if aw == nil {
		return nil
	}
	return aw.Write(ctx, AuditEntry{
		Actor:        actor,
		Action:       action,
		ResourceType: auditResourceType,
		ResourceID:   resourceID,
		Before:       before,
		After:        after,
		Timestamp:    now.UTC(),
	})
}

func validateSupplierActive(ctx context.Context, sr SupplierReader, supplierID string) (*SupplierInfo, error) {
	cleanID := strings.TrimSpace(supplierID)
	if cleanID == "" {
		return nil, ErrSupplierNotFound
	}
	sup, err := sr.GetSupplierInfo(ctx, cleanID)
	if err != nil {
		return nil, err
	}
	if !sup.IsActive {
		return nil, ErrSupplierInactive
	}
	return sup, nil
}

// validateAndResolveCOAs memvalidasi akun kas/bank (D2), akun penyesuaian (D6), dan akun hutang faktur,
// lalu mengembalikan map code -> accountID untuk pembuatan baris jurnal.
func validateAndResolveCOAs(ctx context.Context, av AccountVerifier, p *APPayment) (map[string]string, error) {
	if av == nil {
		return nil, fmt.Errorf("%w: account verifier belum dikonfigurasi", ErrInvalidTreasuryAccount)
	}
	accountIDs := make(map[string]string)

	// 1. Validasi treasury_coa_code (ASSET, active, postable, is_treasury_account = true)
	tCode := strings.TrimSpace(p.TreasuryCOACode)
	tAcc, err := av.ResolvePostableAccountByCode(ctx, tCode)
	if err != nil {
		if errors.Is(err, ErrAccountNotFound) {
			return nil, fmt.Errorf("%w: %v", ErrInvalidTreasuryAccount, err)
		}
		return nil, err
	}
	if !tAcc.IsActive || !tAcc.IsPostable || tAcc.Type != enums.AccountTypeAsset || !tAcc.IsTreasuryAccount {
		return nil, ErrInvalidTreasuryAccount
	}
	accountIDs[tAcc.Code] = tAcc.ID

	// 2. Biaya bank -> EXPENSE
	if p.BankFeeAmount.IsPositive() {
		if p.BankFeeCOACode == nil || strings.TrimSpace(*p.BankFeeCOACode) == "" {
			return nil, fmt.Errorf("%w: bank_fee_coa_code wajib diisi", ErrInvalidAdjustmentAccount)
		}
		acc, err := av.ResolvePostableAccountByCode(ctx, strings.TrimSpace(*p.BankFeeCOACode))
		if err != nil {
			if errors.Is(err, ErrAccountNotFound) {
				return nil, fmt.Errorf("%w: %v", ErrInvalidAdjustmentAccount, err)
			}
			return nil, err
		}
		if !acc.IsActive || !acc.IsPostable || acc.Type != enums.AccountTypeExpense {
			return nil, fmt.Errorf("%w: akun biaya bank (%s) harus bertipe EXPENSE", ErrInvalidAdjustmentAccount, acc.Code)
		}
		accountIDs[acc.Code] = acc.ID
	}

	// 3. Diskon pelunasan cepat -> EXPENSE (contra-HPP) atau REVENUE
	if p.EarlyDiscountAmount.IsPositive() {
		if p.EarlyDiscountCOACode == nil || strings.TrimSpace(*p.EarlyDiscountCOACode) == "" {
			return nil, fmt.Errorf("%w: early_discount_coa_code wajib diisi", ErrInvalidAdjustmentAccount)
		}
		acc, err := av.ResolvePostableAccountByCode(ctx, strings.TrimSpace(*p.EarlyDiscountCOACode))
		if err != nil {
			if errors.Is(err, ErrAccountNotFound) {
				return nil, fmt.Errorf("%w: %v", ErrInvalidAdjustmentAccount, err)
			}
			return nil, err
		}
		if !acc.IsActive || !acc.IsPostable || (acc.Type != enums.AccountTypeExpense && acc.Type != enums.AccountTypeRevenue) {
			return nil, fmt.Errorf("%w: akun diskon pelunasan (%s) harus bertipe EXPENSE atau REVENUE", ErrInvalidAdjustmentAccount, acc.Code)
		}
		accountIDs[acc.Code] = acc.ID
	}

	// 4. Potongan PPh -> LIABILITY
	if p.WithholdingTaxAmount.IsPositive() {
		if p.WithholdingTaxCOACode == nil || strings.TrimSpace(*p.WithholdingTaxCOACode) == "" {
			return nil, fmt.Errorf("%w: withholding_tax_coa_code wajib diisi", ErrInvalidAdjustmentAccount)
		}
		acc, err := av.ResolvePostableAccountByCode(ctx, strings.TrimSpace(*p.WithholdingTaxCOACode))
		if err != nil {
			if errors.Is(err, ErrAccountNotFound) {
				return nil, fmt.Errorf("%w: %v", ErrInvalidAdjustmentAccount, err)
			}
			return nil, err
		}
		if !acc.IsActive || !acc.IsPostable || acc.Type != enums.AccountTypeLiability {
			return nil, fmt.Errorf("%w: akun potongan PPh (%s) harus bertipe LIABILITY", ErrInvalidAdjustmentAccount, acc.Code)
		}
		accountIDs[acc.Code] = acc.ID
	}

	// 5. Resolve seluruh payable_coa_code dari alokasi
	for _, al := range p.Allocations {
		code := strings.TrimSpace(al.PayableCOACode)
		if _, exists := accountIDs[code]; exists {
			continue
		}
		acc, err := av.ResolvePostableAccountByCode(ctx, code)
		if err != nil {
			if errors.Is(err, ErrAccountNotFound) {
				return nil, fmt.Errorf("%w: akun hutang %s tidak valid: %v", ErrInvalidAdjustmentAccount, code, err)
			}
			return nil, err
		}
		if !acc.IsActive || !acc.IsPostable || acc.Type != enums.AccountTypeLiability {
			return nil, fmt.Errorf("%w: akun hutang (%s) harus bertipe LIABILITY", ErrInvalidAdjustmentAccount, acc.Code)
		}
		accountIDs[acc.Code] = acc.ID
	}

	return accountIDs, nil
}

// validateAllocationsAgainstPayables memverifikasi setiap faktur berstatus POSTED, milik supplier yang sama,
// tanggal pembayaran >= tanggal faktur, dan nominal alokasi <= remaining - pending_allocated (PRD D5, D11).
func validateAllocationsAgainstPayables(
	ctx context.Context,
	invReader PayableInvoiceReader,
	pendingReader PendingAllocationReader,
	supplierID string,
	paymentDate time.Time,
	allocations []APPaymentAllocation,
	excludePaymentID string,
) error {
	invIDs := make([]string, len(allocations))
	for i := range allocations {
		invIDs[i] = allocations[i].PurchaseInvoiceID
	}

	pendingMap := make(map[string]decimal.Decimal)
	if pendingReader != nil {
		var err error
		pendingMap, err = pendingReader.GetPendingAllocatedAmounts(ctx, invIDs, excludePaymentID)
		if err != nil {
			return err
		}
	}

	summaryMap, err := invReader.GetPayableSummariesByIDs(ctx, invIDs)
	if err != nil {
		return err
	}

	payDateStr := normalizeDate(paymentDate).Format("2006-01-02")
	for i := range allocations {
		al := &allocations[i]
		info, ok := summaryMap[al.PurchaseInvoiceID]
		if !ok || info == nil {
			return fmt.Errorf("%w: %s", ErrInvoiceNotFound, al.PurchaseInvoiceID)
		}
		if info.InvoiceStatus != "POSTED" {
			return fmt.Errorf("%w: faktur %s berstatus %s", ErrInvoiceNotPayable, info.InvoiceNumber, info.InvoiceStatus)
		}
		if info.SupplierID != supplierID {
			return fmt.Errorf("%w: faktur %s", ErrInvoiceSupplierMismatch, info.InvoiceNumber)
		}
		if payDateStr < normalizeDate(info.InvoiceDate).Format("2006-01-02") {
			return fmt.Errorf("%w: faktur %s bertanggal %s", ErrPaymentDateBeforeInvoiceDate, info.InvoiceNumber, info.InvoiceDate.Format("2006-01-02"))
		}

		pending := pendingMap[al.PurchaseInvoiceID]
		available := info.RemainingAmount.Sub(pending).Round(2)
		if al.AllocatedAmount.GreaterThan(available) {
			return fmt.Errorf("%w: faktur %s (alokasi=%s, tersedia=%s)", ErrAllocationExceedsAvailable, info.InvoiceNumber, al.AllocatedAmount.StringFixed(2), available.StringFixed(2))
		}

		al.InvoiceNumber = info.InvoiceNumber
		al.PayableCOACode = info.PayableCOACode
	}
	return nil
}

func toResult(p *APPayment) APPaymentResult {
	allocs := make([]AllocationResult, len(p.Allocations))
	for i, al := range p.Allocations {
		allocs[i] = AllocationResult{
			ID:                al.ID,
			PurchaseInvoiceID: al.PurchaseInvoiceID,
			InvoiceNumber:     al.InvoiceNumber,
			PayableCOACode:    al.PayableCOACode,
			AllocatedAmount:   al.AllocatedAmount,
			SettlementID:      al.SettlementID,
			Notes:             al.Notes,
		}
	}
	return APPaymentResult{
		ID:                     p.ID,
		PaymentNumber:          p.PaymentNumber,
		SupplierID:             p.SupplierID,
		PaymentDate:            p.PaymentDate,
		PaymentMethod:          p.PaymentMethod,
		TreasuryCOACode:        p.TreasuryCOACode,
		ReferenceNumber:        p.ReferenceNumber,
		TotalAllocatedAmount:   p.TotalAllocatedAmount,
		BankFeeAmount:          p.BankFeeAmount,
		BankFeeCOACode:         p.BankFeeCOACode,
		EarlyDiscountAmount:    p.EarlyDiscountAmount,
		EarlyDiscountCOACode:   p.EarlyDiscountCOACode,
		WithholdingTaxAmount:   p.WithholdingTaxAmount,
		WithholdingTaxCOACode:  p.WithholdingTaxCOACode,
		WithholdingTaxType:     p.WithholdingTaxType,
		WithholdingTaxRef:      p.WithholdingTaxRef,
		VendorTransferAmount:   p.VendorTransferAmount,
		NetCashAmount:          p.NetCashAmount,
		Notes:                  p.Notes,
		Status:                 p.Status,
		IdempotencyKey:         p.IdempotencyKey,
		VoidIdempotencyKey:     p.VoidIdempotencyKey,
		JournalEntryID:         p.JournalEntryID,
		ReversalJournalEntryID: p.ReversalJournalEntryID,
		ReversalDate:           p.ReversalDate,
		SubmittedAt:            p.SubmittedAt,
		SubmittedBy:            p.SubmittedBy,
		ApprovedAt:             p.ApprovedAt,
		ApprovedBy:             p.ApprovedBy,
		RejectedAt:             p.RejectedAt,
		RejectedBy:             p.RejectedBy,
		RejectionReason:        p.RejectionReason,
		PostedAt:               p.PostedAt,
		PostedBy:               p.PostedBy,
		VoidedAt:               p.VoidedAt,
		VoidedBy:               p.VoidedBy,
		VoidReason:             p.VoidReason,
		CancelledAt:            p.CancelledAt,
		CancelledBy:            p.CancelledBy,
		CancelReason:           p.CancelReason,
		CreatedAt:              p.CreatedAt,
		CreatedBy:              p.CreatedBy,
		UpdatedAt:              p.UpdatedAt,
		UpdatedBy:              p.UpdatedBy,
		Allocations:            allocs,
	}
}
