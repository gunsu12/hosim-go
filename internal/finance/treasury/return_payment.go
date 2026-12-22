package treasury

import (
	"context"
	"strings"
)

// ReturnAPPaymentForRevisionCommand memuat input pengembalian Payment Voucher ke draf (SUBMITTED -> DRAFT).
type ReturnAPPaymentForRevisionCommand struct {
	ID     string
	Reason string
	Actor  string
}

// ReturnAPPaymentForRevision adalah use case pengembalian voucher untuk revisi oleh checker.
type ReturnAPPaymentForRevision struct {
	tx    TransactionManager
	repo  APPaymentRepository
	audit AuditWriter
	cfg   UseCaseConfig
}

// NewReturnAPPaymentForRevision membuat instance use case ReturnAPPaymentForRevision.
func NewReturnAPPaymentForRevision(tx TransactionManager, repo APPaymentRepository, audit AuditWriter, opts ...Option) *ReturnAPPaymentForRevision {
	cfg := defaultUseCaseConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &ReturnAPPaymentForRevision{tx: tx, repo: repo, audit: audit, cfg: cfg}
}

// Execute mengunci voucher FOR UPDATE, memvalidasi alasan wajib, mengembalikan status ke DRAFT
// (melepaskan reservasi pending allocation), dan mencatat audit AP_PAYMENT_RETURNED.
func (uc *ReturnAPPaymentForRevision) Execute(ctx context.Context, cmd ReturnAPPaymentForRevisionCommand) (APPaymentResult, error) {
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
		p.Status = PaymentStatusDraft
		p.SubmittedAt = nil
		p.SubmittedBy = nil
		p.UpdatedAt = now
		p.UpdatedBy = actor

		if err := uc.repo.UpdateStatus(txCtx, p, PaymentStatusSubmitted); err != nil {
			return err
		}

		after := toResult(p)
		result = after
		auditPayload := struct {
			Payment        APPaymentResult `json:"payment"`
			RevisionReason string          `json:"revision_reason"`
		}{
			Payment:        after,
			RevisionReason: reason,
		}
		return writeAuditIfConfigured(txCtx, uc.audit, actor, "AP_PAYMENT_RETURNED", p.ID, before, auditPayload, now)
	}); err != nil {
		return APPaymentResult{}, err
	}

	return result, nil
}
