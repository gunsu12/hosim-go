package treasury

import (
	"context"
	"strings"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
)

// CreateAPPaymentDraftCommand memuat input pembuatan draf Payment Voucher baru.
type CreateAPPaymentDraftCommand struct {
	SupplierID            string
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

// CreateAPPaymentDraft adalah use case pembuatan draf Payment Voucher (Jalur B).
type CreateAPPaymentDraft struct {
	tx            TransactionManager
	repo          APPaymentRepository
	pendingReader PendingAllocationReader
	numbering     NumberGenerator
	suppliers     SupplierReader
	payables      PayableInvoiceReader
	accounts      AccountVerifier
	audit         AuditWriter
	cfg           UseCaseConfig
}

// NewCreateAPPaymentDraft membuat instance use case CreateAPPaymentDraft.
func NewCreateAPPaymentDraft(
	tx TransactionManager,
	repo APPaymentRepository,
	pendingReader PendingAllocationReader,
	numbering NumberGenerator,
	suppliers SupplierReader,
	payables PayableInvoiceReader,
	accounts AccountVerifier,
	audit AuditWriter,
	opts ...Option,
) *CreateAPPaymentDraft {
	cfg := defaultUseCaseConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &CreateAPPaymentDraft{
		tx:            tx,
		repo:          repo,
		pendingReader: pendingReader,
		numbering:     numbering,
		suppliers:     suppliers,
		payables:      payables,
		accounts:      accounts,
		audit:         audit,
		cfg:           cfg,
	}
}

// Execute memvalidasi dan menyimpan draf Payment Voucher baru beserta alokasi faktur secara atomik.
func (uc *CreateAPPaymentDraft) Execute(ctx context.Context, cmd CreateAPPaymentDraftCommand) (APPaymentResult, error) {
	actor := normalizeActor(cmd.Actor)
	payDate := normalizeDate(cmd.PaymentDate)
	if err := validateNotFutureDate(payDate, uc.cfg); err != nil {
		return APPaymentResult{}, err
	}

	sup, err := validateSupplierActive(ctx, uc.suppliers, cmd.SupplierID)
	if err != nil {
		return APPaymentResult{}, err
	}

	paymentID := uuid.NewV7().String()
	allocs := make([]APPaymentAllocation, len(cmd.Allocations))
	for i, in := range cmd.Allocations {
		allocs[i] = APPaymentAllocation{
			ID:                uuid.NewV7().String(),
			APPaymentID:       paymentID,
			PurchaseInvoiceID: strings.TrimSpace(in.PurchaseInvoiceID),
			AllocatedAmount:   in.AllocatedAmount,
			Notes:             trimPtr(in.Notes),
		}
	}

	now := uc.cfg.nowFn().UTC()
	payment := &APPayment{
		ID:                    paymentID,
		SupplierID:            sup.ID,
		PaymentDate:           payDate,
		PaymentMethod:         cmd.PaymentMethod,
		TreasuryCOACode:       strings.TrimSpace(cmd.TreasuryCOACode),
		ReferenceNumber:       trimPtr(cmd.ReferenceNumber),
		BankFeeAmount:         cmd.BankFeeAmount,
		BankFeeCOACode:        trimPtr(cmd.BankFeeCOACode),
		EarlyDiscountAmount:   cmd.EarlyDiscountAmount,
		EarlyDiscountCOACode:  trimPtr(cmd.EarlyDiscountCOACode),
		WithholdingTaxAmount:  cmd.WithholdingTaxAmount,
		WithholdingTaxCOACode: trimPtr(cmd.WithholdingTaxCOACode),
		WithholdingTaxType:    cmd.WithholdingTaxType,
		WithholdingTaxRef:     trimPtr(cmd.WithholdingTaxRef),
		Notes:                 trimPtr(cmd.Notes),
		Status:                PaymentStatusDraft,
		CreatedAt:             now,
		CreatedBy:             actor,
		UpdatedAt:             now,
		UpdatedBy:             actor,
		Allocations:           allocs,
	}

	if err := payment.RecalculateAndValidateAmounts(); err != nil {
		return APPaymentResult{}, err
	}
	if err := validateAllocationsAgainstPayables(ctx, uc.payables, uc.pendingReader, sup.ID, payDate, payment.Allocations, ""); err != nil {
		return APPaymentResult{}, err
	}
	if _, err := validateAndResolveCOAs(ctx, uc.accounts, payment); err != nil {
		return APPaymentResult{}, err
	}

	if err := uc.tx.WithTx(ctx, func(txCtx context.Context) error {
		payNum, err := uc.numbering.NextPaymentNumber(txCtx, payDate)
		if err != nil {
			return err
		}
		payment.PaymentNumber = payNum
		if err := uc.repo.Create(txCtx, payment); err != nil {
			return err
		}
		return writeAuditIfConfigured(txCtx, uc.audit, actor, "AP_PAYMENT_CREATED", payment.ID, nil, toResult(payment), now)
	}); err != nil {
		return APPaymentResult{}, err
	}

	res := toResult(payment)
	res.SupplierCode = sup.Code
	res.SupplierName = sup.Name
	return res, nil
}
