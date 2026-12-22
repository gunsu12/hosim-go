package treasury

import (
	"context"
	"strings"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
)

// UpdateAPPaymentDraftCommand memuat input pembaruan draf Payment Voucher berstatus DRAFT.
type UpdateAPPaymentDraftCommand struct {
	ID                    string
	PaymentDate           time.Time
	PaymentMethod         PaymentMethod
	TreasuryCOACode       string
	ReferenceNumber       *string
	BankFeeAmount         decimal.Decimal
	BankFeeCOACode        *string
	EarlyDiscountAmount   decimal.Decimal
	EarlyDiscountCOACode  *string
	WithholdingTaxAmount  decimal.Decimal
	WithholdingTaxCOACode *string
	WithholdingTaxType    *WithholdingTaxType
	WithholdingTaxRef     *string
	Notes                 *string
	Allocations           []AllocationInput
	Actor                 string
}

// UpdateAPPaymentDraft adalah use case pengubahan draf Payment Voucher (Jalur B).
type UpdateAPPaymentDraft struct {
	tx            TransactionManager
	repo          APPaymentRepository
	pendingReader PendingAllocationReader
	suppliers     SupplierReader
	payables      PayableInvoiceReader
	accounts      AccountVerifier
	audit         AuditWriter
	cfg           UseCaseConfig
}

// NewUpdateAPPaymentDraft membuat instance use case UpdateAPPaymentDraft.
func NewUpdateAPPaymentDraft(
	tx TransactionManager,
	repo APPaymentRepository,
	pendingReader PendingAllocationReader,
	suppliers SupplierReader,
	payables PayableInvoiceReader,
	accounts AccountVerifier,
	audit AuditWriter,
	opts ...Option,
) *UpdateAPPaymentDraft {
	cfg := defaultUseCaseConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &UpdateAPPaymentDraft{
		tx:            tx,
		repo:          repo,
		pendingReader: pendingReader,
		suppliers:     suppliers,
		payables:      payables,
		accounts:      accounts,
		audit:         audit,
		cfg:           cfg,
	}
}

// Execute mengunci baris ap_payments FOR UPDATE, memvalidasi ulang seluruh invariant,
// memperbarui header & alokasi draf secara atomik, dan menulis audit trail.
func (uc *UpdateAPPaymentDraft) Execute(ctx context.Context, cmd UpdateAPPaymentDraftCommand) (APPaymentResult, error) {
	actor := normalizeActor(cmd.Actor)
	payDate := normalizeDate(cmd.PaymentDate)
	if err := validateNotFutureDate(payDate, uc.cfg); err != nil {
		return APPaymentResult{}, err
	}

	var result APPaymentResult
	if err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		existing, err := uc.repo.FindByIDForUpdate(txCtx, strings.TrimSpace(cmd.ID))
		if err != nil {
			return err
		}
		if existing.Status != PaymentStatusDraft {
			return ErrInvalidTransition
		}

		sup, err := validateSupplierActive(txCtx, uc.suppliers, existing.SupplierID)
		if err != nil {
			return err
		}

		before := toResult(existing)
		allocs := make([]APPaymentAllocation, len(cmd.Allocations))
		for i, in := range cmd.Allocations {
			allocs[i] = APPaymentAllocation{
				ID:                uuid.NewV7().String(),
				APPaymentID:       existing.ID,
				PurchaseInvoiceID: strings.TrimSpace(in.PurchaseInvoiceID),
				AllocatedAmount:   in.AllocatedAmount,
				Notes:             trimPtr(in.Notes),
			}
		}

		now := uc.cfg.nowFn().UTC()
		existing.PaymentDate = payDate
		existing.PaymentMethod = cmd.PaymentMethod
		existing.TreasuryCOACode = strings.TrimSpace(cmd.TreasuryCOACode)
		existing.ReferenceNumber = trimPtr(cmd.ReferenceNumber)
		existing.BankFeeAmount = cmd.BankFeeAmount
		existing.BankFeeCOACode = trimPtr(cmd.BankFeeCOACode)
		existing.EarlyDiscountAmount = cmd.EarlyDiscountAmount
		existing.EarlyDiscountCOACode = trimPtr(cmd.EarlyDiscountCOACode)
		existing.WithholdingTaxAmount = cmd.WithholdingTaxAmount
		existing.WithholdingTaxCOACode = trimPtr(cmd.WithholdingTaxCOACode)
		existing.WithholdingTaxType = cmd.WithholdingTaxType
		existing.WithholdingTaxRef = trimPtr(cmd.WithholdingTaxRef)
		existing.Notes = trimPtr(cmd.Notes)
		existing.Allocations = allocs
		existing.UpdatedAt = now
		existing.UpdatedBy = actor

		if err := existing.RecalculateAndValidateAmounts(); err != nil {
			return err
		}
		if err := validateAllocationsAgainstPayables(txCtx, uc.payables, uc.pendingReader, existing.SupplierID, payDate, existing.Allocations, existing.ID); err != nil {
			return err
		}
		if _, err := validateAndResolveCOAs(txCtx, uc.accounts, existing); err != nil {
			return err
		}

		if err := uc.repo.UpdateDraft(txCtx, existing); err != nil {
			return err
		}

		after := toResult(existing)
		after.SupplierCode = sup.Code
		after.SupplierName = sup.Name
		result = after
		return writeAuditIfConfigured(txCtx, uc.audit, actor, "AP_PAYMENT_UPDATED", existing.ID, before, after, now)
	}); err != nil {
		return APPaymentResult{}, err
	}

	return result, nil
}
