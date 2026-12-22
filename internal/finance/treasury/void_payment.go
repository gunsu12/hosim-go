package treasury

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// VoidAPPaymentCommand memuat input pembatalan pembayaran AP berstatus POSTED.
type VoidAPPaymentCommand struct {
	ID                 string
	Reason             string
	VoidIdempotencyKey string
	ReversalDate       *time.Time
	Actor              string
}

// VoidAPPayment adalah use case pembatalan atomik pembayaran AP POSTED:
// membalik settlement faktur (dengan reversal_date) dan membalik jurnal SYSTEM_TREASURY.
type VoidAPPayment struct {
	tx         TransactionManager
	repo       APPaymentRepository
	settlement PayableSettlementPort
	journal    AccountingJournalPort
	audit      AuditWriter
	cfg        UseCaseConfig
}

// NewVoidAPPayment membuat instance use case VoidAPPayment.
func NewVoidAPPayment(
	tx TransactionManager,
	repo APPaymentRepository,
	settlement PayableSettlementPort,
	journal AccountingJournalPort,
	audit AuditWriter,
	opts ...Option,
) *VoidAPPayment {
	cfg := defaultUseCaseConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &VoidAPPayment{
		tx:         tx,
		repo:       repo,
		settlement: settlement,
		journal:    journal,
		audit:      audit,
		cfg:        cfg,
	}
}

// Execute memeriksa void_idempotency_key SEBELUM memanggil port reversal (PRD D9),
// mengunci ap_payments FOR UPDATE, menegakkan Voider != Poster (PRD D7),
// memvalidasi payment_date <= reversal_date <= today, lalu membalik settlement & jurnal secara atomik.
func (uc *VoidAPPayment) Execute(ctx context.Context, cmd VoidAPPaymentCommand) (APPaymentResult, error) {
	reason, err := validateReason(cmd.Reason)
	if err != nil {
		return APPaymentResult{}, err
	}
	voidKey, err := validateIdempotencyKey(cmd.VoidIdempotencyKey)
	if err != nil {
		return APPaymentResult{}, err
	}
	actor := normalizeActor(cmd.Actor)
	targetID := strings.TrimSpace(cmd.ID)
	var result APPaymentResult

	if err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		// 1. Cek void_idempotency_key SEBELUM memanggil port reversal (PRD D9)
		if existingByKey, err := uc.repo.FindByVoidIdempotencyKey(txCtx, voidKey); err != nil && !errors.Is(err, ErrPaymentNotFound) {
			return err
		} else if existingByKey != nil {
			if existingByKey.ID == targetID {
				result = toResult(existingByKey)
				return nil
			}
			return ErrDuplicateIdempotencyKey
		}

		// 2. Lock header ap_payments FOR UPDATE
		p, err := uc.repo.FindByIDForUpdate(txCtx, targetID)
		if err != nil {
			return err
		}
		if p.Status == PaymentStatusVoided {
			if p.VoidIdempotencyKey != nil && *p.VoidIdempotencyKey == voidKey {
				result = toResult(p)
				return nil
			}
			return ErrInvalidTransition
		}
		if err := p.CanBeVoidedBy(actor, uc.cfg.enforceMakerChecker); err != nil {
			return err
		}

		// 3. Validasi reversal_date: default hari ini zona waktu bisnis, wajib payment_date <= reversal_date <= today
		today := businessToday(uc.cfg)
		revDate := today
		if cmd.ReversalDate != nil && !cmd.ReversalDate.IsZero() {
			revDate = normalizeDate(*cmd.ReversalDate)
		}
		revStr := revDate.Format("2006-01-02")
		if revStr > today.Format("2006-01-02") || revStr < normalizeDate(p.PaymentDate).Format("2006-01-02") {
			return ErrInvalidReversalDate
		}

		before := toResult(p)

		// 4. Urutkan alokasi menaik berdasarkan purchase_invoice_id untuk mencegah deadlock
		sortedAllocs := make([]APPaymentAllocation, len(p.Allocations))
		copy(sortedAllocs, p.Allocations)
		sort.Slice(sortedAllocs, func(i, j int) bool {
			return sortedAllocs[i].PurchaseInvoiceID < sortedAllocs[j].PurchaseInvoiceID
		})

		for _, al := range sortedAllocs {
			if al.SettlementID == nil || strings.TrimSpace(*al.SettlementID) == "" {
				return fmt.Errorf("%w: settlement_id kosong untuk alokasi faktur %s", ErrInvalidTransition, al.InvoiceNumber)
			}
			if _, err := uc.settlement.ReversePaymentSettlement(txCtx, ReverseSettlementCommand{
				InvoiceID:      al.PurchaseInvoiceID,
				SettlementID:   strings.TrimSpace(*al.SettlementID),
				ReversalDate:   revDate,
				Reason:         reason,
				IdempotencyKey: derivedReversalKey(p.ID, al.ID),
				Actor:          actor,
			}); err != nil {
				return err
			}
		}

		// 5. Balik jurnal SYSTEM_TREASURY pada reversal_date
		if p.JournalEntryID == nil || strings.TrimSpace(*p.JournalEntryID) == "" {
			return fmt.Errorf("%w: journal_entry_id kosong pada payment voucher posted", ErrInvalidTransition)
		}
		revJrn, err := uc.journal.ReverseTreasuryJournal(
			txCtx,
			strings.TrimSpace(*p.JournalEntryID),
			revDate,
			fmt.Sprintf("Void %s: %s", p.PaymentNumber, reason),
			actor,
		)
		if err != nil {
			return err
		}

		// 6. Simpan status VOIDED beserta reversal_journal_entry_id & reversal_date
		now := uc.cfg.nowFn().UTC()
		p.Status = PaymentStatusVoided
		p.VoidIdempotencyKey = &voidKey
		p.ReversalJournalEntryID = &revJrn.JournalEntryID
		p.ReversalDate = &revDate
		p.VoidedAt = &now
		p.VoidedBy = &actor
		p.VoidReason = &reason
		p.UpdatedAt = now
		p.UpdatedBy = actor

		if err := uc.repo.UpdateVoided(txCtx, p); err != nil {
			return err
		}

		after := toResult(p)
		result = after
		return writeAuditIfConfigured(txCtx, uc.audit, actor, "AP_PAYMENT_VOIDED", p.ID, before, after, now)
	}); err != nil {
		return APPaymentResult{}, err
	}

	return result, nil
}
