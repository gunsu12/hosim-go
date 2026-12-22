package treasury

import (
	"context"
	"strings"
)

// SubmitAPPaymentCommand memuat input pengajuan Payment Voucher (DRAFT -> SUBMITTED).
type SubmitAPPaymentCommand struct {
	ID    string
	Actor string
}

// SubmitAPPayment adalah use case pengajuan Payment Voucher untuk persetujuan checker.
type SubmitAPPayment struct {
	tx            TransactionManager
	repo          APPaymentRepository
	pendingReader PendingAllocationReader
	payables      PayableInvoiceReader
	accounts      AccountVerifier
	audit         AuditWriter
	cfg           UseCaseConfig
}

// NewSubmitAPPayment membuat instance use case SubmitAPPayment.
func NewSubmitAPPayment(
	tx TransactionManager,
	repo APPaymentRepository,
	pendingReader PendingAllocationReader,
	payables PayableInvoiceReader,
	accounts AccountVerifier,
	audit AuditWriter,
	opts ...Option,
) *SubmitAPPayment {
	cfg := defaultUseCaseConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &SubmitAPPayment{
		tx:            tx,
		repo:          repo,
		pendingReader: pendingReader,
		payables:      payables,
		accounts:      accounts,
		audit:         audit,
		cfg:           cfg,
	}
}

// Execute mengunci voucher FOR UPDATE, memvalidasi ulang seluruh invariant & pending allocation guard,
// lalu mengubah status menjadi SUBMITTED secara atomik.
func (uc *SubmitAPPayment) Execute(ctx context.Context, cmd SubmitAPPaymentCommand) (APPaymentResult, error) {
	actor := normalizeActor(cmd.Actor)
	var result APPaymentResult

	if err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		p, err := uc.repo.FindByIDForUpdate(txCtx, strings.TrimSpace(cmd.ID))
		if err != nil {
			return err
		}
		if p.Status != PaymentStatusDraft {
			return ErrInvalidTransition
		}

		if err := validateNotFutureDate(p.PaymentDate, uc.cfg); err != nil {
			return err
		}
		if err := p.RecalculateAndValidateAmounts(); err != nil {
			return err
		}
		if _, err := validateAndResolveCOAs(txCtx, uc.accounts, p); err != nil {
			return err
		}
		invIDs := make([]string, len(p.Allocations))
		for i := range p.Allocations {
			invIDs[i] = p.Allocations[i].PurchaseInvoiceID
		}
		if err := uc.payables.LockPayablesForReservation(txCtx, invIDs); err != nil {
			return err
		}
		if err := validateAllocationsAgainstPayables(txCtx, uc.payables, uc.pendingReader, p.SupplierID, p.PaymentDate, p.Allocations, p.ID); err != nil {
			return err
		}

		before := toResult(p)
		now := uc.cfg.nowFn().UTC()
		p.Status = PaymentStatusSubmitted
		p.SubmittedAt = &now
		p.SubmittedBy = &actor
		p.UpdatedAt = now
		p.UpdatedBy = actor

		if err := uc.repo.UpdateStatus(txCtx, p, PaymentStatusDraft); err != nil {
			return err
		}

		after := toResult(p)
		result = after
		return writeAuditIfConfigured(txCtx, uc.audit, actor, "AP_PAYMENT_SUBMITTED", p.ID, before, after, now)
	}); err != nil {
		return APPaymentResult{}, err
	}

	return result, nil
}
