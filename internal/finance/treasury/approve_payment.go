package treasury

import (
	"context"
	"strings"
)

// ApproveAPPaymentCommand memuat input persetujuan Payment Voucher (SUBMITTED -> APPROVED).
type ApproveAPPaymentCommand struct {
	ID    string
	Actor string
}

// ApproveAPPayment adalah use case persetujuan pencairan hutang oleh pejabat checker.
type ApproveAPPayment struct {
	tx            TransactionManager
	repo          APPaymentRepository
	pendingReader PendingAllocationReader
	payables      PayableInvoiceReader
	audit         AuditWriter
	cfg           UseCaseConfig
}

// NewApproveAPPayment membuat instance use case ApproveAPPayment.
func NewApproveAPPayment(
	tx TransactionManager,
	repo APPaymentRepository,
	pendingReader PendingAllocationReader,
	payables PayableInvoiceReader,
	audit AuditWriter,
	opts ...Option,
) *ApproveAPPayment {
	cfg := defaultUseCaseConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &ApproveAPPayment{
		tx:            tx,
		repo:          repo,
		pendingReader: pendingReader,
		payables:      payables,
		audit:         audit,
		cfg:           cfg,
	}
}

// Execute mengunci voucher FOR UPDATE, menegakkan aturan maker-checker (PRD D7),
// memvalidasi ulang status faktur POSTED & pending allocation guard, lalu mengubah status menjadi APPROVED.
func (uc *ApproveAPPayment) Execute(ctx context.Context, cmd ApproveAPPaymentCommand) (APPaymentResult, error) {
	actor := normalizeActor(cmd.Actor)
	var result APPaymentResult

	if err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		p, err := uc.repo.FindByIDForUpdate(txCtx, strings.TrimSpace(cmd.ID))
		if err != nil {
			return err
		}
		if err := p.CanBeApprovedBy(actor, uc.cfg.enforceMakerChecker); err != nil {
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
		p.Status = PaymentStatusApproved
		p.ApprovedAt = &now
		p.ApprovedBy = &actor
		p.UpdatedAt = now
		p.UpdatedBy = actor

		if err := uc.repo.UpdateStatus(txCtx, p, PaymentStatusSubmitted); err != nil {
			return err
		}

		after := toResult(p)
		result = after
		return writeAuditIfConfigured(txCtx, uc.audit, actor, "AP_PAYMENT_APPROVED", p.ID, before, after, now)
	}); err != nil {
		return APPaymentResult{}, err
	}

	return result, nil
}
