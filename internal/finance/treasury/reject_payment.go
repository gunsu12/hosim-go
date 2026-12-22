package treasury

import (
	"context"
	"strings"
)

// RejectAPPaymentCommand memuat input penolakan Payment Voucher (SUBMITTED -> REJECTED).
type RejectAPPaymentCommand struct {
	ID     string
	Reason string
	Actor  string
}

// RejectAPPayment adalah use case penolakan Payment Voucher oleh checker.
type RejectAPPayment struct {
	tx    TransactionManager
	repo  APPaymentRepository
	audit AuditWriter
	cfg   UseCaseConfig
}

// NewRejectAPPayment membuat instance use case RejectAPPayment.
func NewRejectAPPayment(tx TransactionManager, repo APPaymentRepository, audit AuditWriter, opts ...Option) *RejectAPPayment {
	cfg := defaultUseCaseConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &RejectAPPayment{tx: tx, repo: repo, audit: audit, cfg: cfg}
}

// Execute mengunci voucher FOR UPDATE, memvalidasi alasan wajib, lalu mengubah status menjadi REJECTED.
func (uc *RejectAPPayment) Execute(ctx context.Context, cmd RejectAPPaymentCommand) (APPaymentResult, error) {
	reason, err := validateReason(cmd.Reason)
	if err != nil {
		return APPaymentResult{}, err
	}
	actor := normalizeActor(cmd.Actor)
	var result APPaymentResult

	if err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		p, err := uc.repo.FindByIDForUpdate(txCtx, strings.TrimSpace(cmd.ID))
		if err != nil {
			return err
		}
		if p.Status != PaymentStatusSubmitted {
			return ErrInvalidTransition
		}

		before := toResult(p)
		now := uc.cfg.nowFn().UTC()
		p.Status = PaymentStatusRejected
		p.RejectedAt = &now
		p.RejectedBy = &actor
		p.RejectionReason = &reason
		p.UpdatedAt = now
		p.UpdatedBy = actor

		if err := uc.repo.UpdateStatus(txCtx, p, PaymentStatusSubmitted); err != nil {
			return err
		}

		after := toResult(p)
		result = after
		return writeAuditIfConfigured(txCtx, uc.audit, actor, "AP_PAYMENT_REJECTED", p.ID, before, after, now)
	}); err != nil {
		return APPaymentResult{}, err
	}

	return result, nil
}
