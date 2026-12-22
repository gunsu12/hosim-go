package treasury

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// PostAPPaymentCommand memuat input eksekusi posting Payment Voucher (APPROVED -> POSTED).
type PostAPPaymentCommand struct {
	ID              string
	ReferenceNumber *string
	IdempotencyKey  string
	Actor           string
}

// PostAPPayment adalah use case posting pembayaran hutang yang mengorkestrasi
// settlement faktur pembelian, penerbitan jurnal SYSTEM_TREASURY, dan audit dalam 1 transaksi DB atomik.
type PostAPPayment struct {
	tx         TransactionManager
	repo       APPaymentRepository
	settlement PayableSettlementPort
	accounts   AccountVerifier
	journal    AccountingJournalPort
	audit      AuditWriter
	cfg        UseCaseConfig
}

// NewPostAPPayment membuat instance use case PostAPPayment.
func NewPostAPPayment(
	tx TransactionManager,
	repo APPaymentRepository,
	settlement PayableSettlementPort,
	accounts AccountVerifier,
	journal AccountingJournalPort,
	audit AuditWriter,
	opts ...Option,
) *PostAPPayment {
	cfg := defaultUseCaseConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &PostAPPayment{
		tx:         tx,
		repo:       repo,
		settlement: settlement,
		accounts:   accounts,
		journal:    journal,
		audit:      audit,
		cfg:        cfg,
	}
}

// Execute mengeksekusi settlement faktur (diurutkan menaik per purchase_invoice_id untuk mencegah deadlock),
// memposting jurnal SYSTEM_TREASURY (prefix TRS/), menyimpan status POSTED, dan menulis audit trail secara atomik.
func (uc *PostAPPayment) Execute(ctx context.Context, cmd PostAPPaymentCommand) (APPaymentResult, error) {
	idempKey, err := validateIdempotencyKey(cmd.IdempotencyKey)
	if err != nil {
		return APPaymentResult{}, err
	}
	actor := normalizeActor(cmd.Actor)
	targetID := strings.TrimSpace(cmd.ID)
	var result APPaymentResult

	if err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		// 1. Cek idempotency_key terlebih dahulu
		if existingByKey, err := uc.repo.FindByIdempotencyKey(txCtx, idempKey); err != nil && !errors.Is(err, ErrPaymentNotFound) {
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
		if p.Status == PaymentStatusPosted {
			if p.IdempotencyKey != nil && *p.IdempotencyKey == idempKey {
				result = toResult(p)
				return nil
			}
			return ErrInvalidTransition
		}
		if p.Status != PaymentStatusApproved {
			return ErrInvalidTransition
		}

		before := toResult(p)

		// 3. Perbarui reference_number bila disertakan saat posting; wajib untuk non-tunai (PRD D12)
		if ref := trimPtr(cmd.ReferenceNumber); ref != nil {
			if err := validateOptionalMaxLen(ref, maxReferenceLength); err != nil {
				return err
			}
			p.ReferenceNumber = ref
		}
		if p.PaymentMethod.RequiresReference() && (p.ReferenceNumber == nil || strings.TrimSpace(*p.ReferenceNumber) == "") {
			return ErrReferenceNumberRequired
		}

		if err := validateNotFutureDate(p.PaymentDate, uc.cfg); err != nil {
			return err
		}
		if err := p.RecalculateAndValidateAmounts(); err != nil {
			return err
		}

		// 4. Validasi ulang akun COA & susun baris jurnal yang seimbang
		accountIDByCode, err := validateAndResolveCOAs(txCtx, uc.accounts, p)
		if err != nil {
			return err
		}
		journalLines, err := p.BuildJournalLines(accountIDByCode)
		if err != nil {
			return err
		}

		// 5. Urutkan alokasi menaik berdasarkan purchase_invoice_id untuk mencegah deadlock (PRD D9)
		sortedIdx := make([]int, len(p.Allocations))
		for i := range p.Allocations {
			sortedIdx[i] = i
		}
		sort.Slice(sortedIdx, func(i, j int) bool {
			return p.Allocations[sortedIdx[i]].PurchaseInvoiceID < p.Allocations[sortedIdx[j]].PurchaseInvoiceID
		})

		for _, idx := range sortedIdx {
			al := &p.Allocations[idx]
			settleRes, err := uc.settlement.RecordPaymentSettlement(txCtx, RecordSettlementCommand{
				InvoiceID:      al.PurchaseInvoiceID,
				PaymentRefID:   p.PaymentNumber,
				PaymentDate:    p.PaymentDate,
				Amount:         al.AllocatedAmount,
				IdempotencyKey: derivedSettlementKey(p.ID, al.ID),
				Actor:          actor,
			})
			if err != nil {
				return err
			}
			sid := strings.TrimSpace(settleRes.SettlementID)
			if sid != "" {
				al.SettlementID = &sid
			}
		}

		// 6. Posting jurnal otomatis SYSTEM_TREASURY
		jRes, err := uc.journal.PostTreasuryJournal(txCtx, TreasuryJournalInput{
			EntryDate:       p.PaymentDate,
			PaymentNumber:   p.PaymentNumber,
			Description:     fmt.Sprintf("Pembayaran hutang pemasok %s", p.PaymentNumber),
			ReferenceNumber: p.ReferenceNumber,
			IdempotencyKey:  derivedJournalKey(p.ID),
			SourceID:        "AP_PAYMENT:" + p.ID,
			Lines:           journalLines,
			Actor:           actor,
		})
		if err != nil {
			return err
		}

		// 7. Simpan status POSTED, journal_entry_id, dan settlement_id pada setiap alokasi
		now := uc.cfg.nowFn().UTC()
		p.Status = PaymentStatusPosted
		p.IdempotencyKey = &idempKey
		p.JournalEntryID = &jRes.JournalEntryID
		p.PostedAt = &now
		p.PostedBy = &actor
		p.UpdatedAt = now
		p.UpdatedBy = actor

		if err := uc.repo.UpdatePosted(txCtx, p); err != nil {
			return err
		}

		after := toResult(p)
		result = after
		return writeAuditIfConfigured(txCtx, uc.audit, actor, "AP_PAYMENT_POSTED", p.ID, before, after, now)
	}); err != nil {
		return APPaymentResult{}, err
	}

	return result, nil
}
