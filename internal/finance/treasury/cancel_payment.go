package treasury

import (
	"context"
	"strings"
)

// CancelAPPaymentCommand memuat input pembatalan Payment Voucher dari DRAFT atau APPROVED.
type CancelAPPaymentCommand struct {
	ID     string
	Reason string
	Actor  string
}

// CancelAPPayment adalah use case pembatalan draf (soft delete) atau voucher APPROVED (reason wajib).
type CancelAPPayment struct {
	tx    TransactionManager
	repo  APPaymentRepository
	audit AuditWriter
	cfg   UseCaseConfig
}

// NewCancelAPPayment membuat instance use case CancelAPPayment.
func NewCancelAPPayment(tx TransactionManager, repo APPaymentRepository, audit AuditWriter, opts ...Option) *CancelAPPayment {
	cfg := defaultUseCaseConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &CancelAPPayment{tx: tx, repo: repo, audit: audit, cfg: cfg}
}

// Execute mengunci voucher FOR UPDATE:
// - DRAFT: menghapus baris alokasi draft secara eksplisit dan melakukan soft delete pada header.
// - APPROVED: mewajibkan alasan pembatalan, mengubah status ke CANCELLED (tanpa soft delete), dan melepaskan reservasi pending allocation.
func (uc *CancelAPPayment) Execute(ctx context.Context, cmd CancelAPPaymentCommand) (APPaymentResult, error) {
	actor := normalizeActor(cmd.Actor)
	reason := strings.TrimSpace(cmd.Reason)
	if err := validateMaxLen(reason, maxReasonLength); err != nil {
		return APPaymentResult{}, err
	}
	var result APPaymentResult

	if err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		p, err := uc.repo.FindByIDForUpdate(txCtx, strings.TrimSpace(cmd.ID))
		if err != nil {
			return err
		}

		before := toResult(p)
		now := uc.cfg.nowFn().UTC()

		switch p.Status {
		case PaymentStatusDraft:
			var reasonPtr *string
			if reason != "" {
				reasonPtr = &reason
			}
			if err := uc.repo.SoftDeleteDraft(txCtx, p.ID, reasonPtr, actor, now); err != nil {
				return err
			}
			p.Status = PaymentStatusCancelled
			p.CancelledAt = &now
			p.CancelledBy = &actor
			p.CancelReason = reasonPtr
			p.DeletedAt = &now
			p.DeletedBy = &actor
			p.UpdatedAt = now
			p.UpdatedBy = actor
			result = toResult(p)
			return writeAuditIfConfigured(txCtx, uc.audit, actor, "AP_PAYMENT_CANCELLED", p.ID, before, result, now)

		case PaymentStatusApproved:
			if reason == "" {
				return ErrReasonRequired
			}
			p.Status = PaymentStatusCancelled
			p.CancelledAt = &now
			p.CancelledBy = &actor
			p.CancelReason = &reason
			p.UpdatedAt = now
			p.UpdatedBy = actor
			if err := uc.repo.UpdateStatus(txCtx, p, PaymentStatusApproved); err != nil {
				return err
			}
			result = toResult(p)
			return writeAuditIfConfigured(txCtx, uc.audit, actor, "AP_PAYMENT_CANCELLED", p.ID, before, result, now)

		default:
			return ErrInvalidTransition
		}
	}); err != nil {
		return APPaymentResult{}, err
	}

	return result, nil
}
