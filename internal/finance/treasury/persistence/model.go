package persistence

import (
	"time"

	"hosim-go/internal/finance/treasury"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// APPaymentRecord adalah model persistence GORM untuk tabel ap_payments.
type APPaymentRecord struct {
	ID                     string          `gorm:"column:id;primaryKey;size:36"`
	SiteID                 string          `gorm:"column:site_id;size:36;not null;index"`
	PaymentNumber          string          `gorm:"column:payment_number;size:50;not null"`
	SupplierID             string          `gorm:"column:supplier_id;size:36;not null"`
	PaymentDate            time.Time       `gorm:"column:payment_date;type:date;not null"`
	PaymentMethod          string          `gorm:"column:payment_method;size:30;not null"`
	TreasuryCOACode        string          `gorm:"column:treasury_coa_code;size:50;not null"`
	ReferenceNumber        *string         `gorm:"column:reference_number;size:100"`
	TotalAllocatedAmount   decimal.Decimal `gorm:"column:total_allocated_amount;type:numeric(18,2);not null"`
	BankFeeAmount          decimal.Decimal `gorm:"column:bank_fee_amount;type:numeric(18,2);not null;default:0"`
	BankFeeCOACode         *string         `gorm:"column:bank_fee_coa_code;size:50"`
	EarlyDiscountAmount    decimal.Decimal `gorm:"column:early_discount_amount;type:numeric(18,2);not null;default:0"`
	EarlyDiscountCOACode   *string         `gorm:"column:early_discount_coa_code;size:50"`
	WithholdingTaxAmount   decimal.Decimal `gorm:"column:withholding_tax_amount;type:numeric(18,2);not null;default:0"`
	WithholdingTaxCOACode  *string         `gorm:"column:withholding_tax_coa_code;size:50"`
	WithholdingTaxType     *string         `gorm:"column:withholding_tax_type;size:30"`
	WithholdingTaxRef      *string         `gorm:"column:withholding_tax_ref;size:100"`
	VendorTransferAmount   decimal.Decimal `gorm:"column:vendor_transfer_amount;type:numeric(18,2);not null"`
	NetCashAmount          decimal.Decimal `gorm:"column:net_cash_amount;type:numeric(18,2);not null"`
	Notes                  *string         `gorm:"column:notes;type:text"`
	Status                 string          `gorm:"column:status;size:20;not null;default:'DRAFT'"`
	IdempotencyKey         *string         `gorm:"column:idempotency_key;size:120"`
	VoidIdempotencyKey     *string         `gorm:"column:void_idempotency_key;size:120"`
	JournalEntryID         *string         `gorm:"column:journal_entry_id;size:36"`
	ReversalJournalEntryID *string         `gorm:"column:reversal_journal_entry_id;size:36"`
	ReversalDate           *time.Time      `gorm:"column:reversal_date;type:date"`
	SubmittedAt            *time.Time      `gorm:"column:submitted_at;type:timestamptz"`
	SubmittedBy            *string         `gorm:"column:submitted_by;size:50"`
	ApprovedAt             *time.Time      `gorm:"column:approved_at;type:timestamptz"`
	ApprovedBy             *string         `gorm:"column:approved_by;size:50"`
	RejectedAt             *time.Time      `gorm:"column:rejected_at;type:timestamptz"`
	RejectedBy             *string         `gorm:"column:rejected_by;size:50"`
	RejectionReason        *string         `gorm:"column:rejection_reason;type:text"`
	PostedAt               *time.Time      `gorm:"column:posted_at;type:timestamptz"`
	PostedBy               *string         `gorm:"column:posted_by;size:50"`
	VoidedAt               *time.Time      `gorm:"column:voided_at;type:timestamptz"`
	VoidedBy               *string         `gorm:"column:voided_by;size:50"`
	VoidReason             *string         `gorm:"column:void_reason;type:text"`
	CancelledAt            *time.Time      `gorm:"column:cancelled_at;type:timestamptz"`
	CancelledBy            *string         `gorm:"column:cancelled_by;size:50"`
	CancelReason           *string         `gorm:"column:cancel_reason;type:text"`
	CreatedAt              time.Time       `gorm:"column:created_at;type:timestamptz;not null;default:CURRENT_TIMESTAMP"`
	CreatedBy              string          `gorm:"column:created_by;size:50;not null;default:'SYSTEM'"`
	UpdatedAt              time.Time       `gorm:"column:updated_at;type:timestamptz;not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy              string          `gorm:"column:updated_by;size:50;not null;default:'SYSTEM'"`
	DeletedAt              gorm.DeletedAt  `gorm:"column:deleted_at;index"`
	DeletedBy              *string         `gorm:"column:deleted_by;size:50"`

	Allocations []APPaymentAllocationRecord `gorm:"foreignKey:APPaymentID;references:ID"`
}

// TableName mengembalikan nama tabel ap_payments.
func (APPaymentRecord) TableName() string {
	return "ap_payments"
}

// APPaymentAllocationRecord adalah model persistence GORM untuk tabel ap_payment_allocations.
type APPaymentAllocationRecord struct {
	ID                string          `gorm:"column:id;primaryKey;size:36"`
	APPaymentID       string          `gorm:"column:ap_payment_id;size:36;not null"`
	PurchaseInvoiceID string          `gorm:"column:purchase_invoice_id;size:36;not null"`
	InvoiceNumber     string          `gorm:"column:invoice_number;size:50;not null"`
	PayableCOACode    string          `gorm:"column:payable_coa_code;size:50;not null"`
	AllocatedAmount   decimal.Decimal `gorm:"column:allocated_amount;type:numeric(18,2);not null"`
	SettlementID      *string         `gorm:"column:settlement_id;size:36"`
	Notes             *string         `gorm:"column:notes;type:text"`
}

// TableName mengembalikan nama tabel ap_payment_allocations.
func (APPaymentAllocationRecord) TableName() string {
	return "ap_payment_allocations"
}

func toRecord(p *treasury.APPayment) APPaymentRecord {
	var whtType *string
	if p.WithholdingTaxType != nil {
		s := string(*p.WithholdingTaxType)
		whtType = &s
	}
	var deletedAt gorm.DeletedAt
	if p.DeletedAt != nil {
		deletedAt = gorm.DeletedAt{Time: *p.DeletedAt, Valid: true}
	}
	allocs := make([]APPaymentAllocationRecord, len(p.Allocations))
	for i, al := range p.Allocations {
		allocs[i] = APPaymentAllocationRecord{
			ID:                al.ID,
			APPaymentID:       al.APPaymentID,
			PurchaseInvoiceID: al.PurchaseInvoiceID,
			InvoiceNumber:     al.InvoiceNumber,
			PayableCOACode:    al.PayableCOACode,
			AllocatedAmount:   al.AllocatedAmount,
			SettlementID:      al.SettlementID,
			Notes:             al.Notes,
		}
	}
	return APPaymentRecord{
		ID:                     p.ID,
		PaymentNumber:          p.PaymentNumber,
		SupplierID:             p.SupplierID,
		PaymentDate:            p.PaymentDate,
		PaymentMethod:          string(p.PaymentMethod),
		TreasuryCOACode:        p.TreasuryCOACode,
		ReferenceNumber:        p.ReferenceNumber,
		TotalAllocatedAmount:   p.TotalAllocatedAmount,
		BankFeeAmount:          p.BankFeeAmount,
		BankFeeCOACode:         p.BankFeeCOACode,
		EarlyDiscountAmount:    p.EarlyDiscountAmount,
		EarlyDiscountCOACode:   p.EarlyDiscountCOACode,
		WithholdingTaxAmount:   p.WithholdingTaxAmount,
		WithholdingTaxCOACode:  p.WithholdingTaxCOACode,
		WithholdingTaxType:     whtType,
		WithholdingTaxRef:      p.WithholdingTaxRef,
		VendorTransferAmount:   p.VendorTransferAmount,
		NetCashAmount:          p.NetCashAmount,
		Notes:                  p.Notes,
		Status:                 string(p.Status),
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
		DeletedAt:              deletedAt,
		DeletedBy:              p.DeletedBy,
		Allocations:            allocs,
	}
}

func toDomain(r *APPaymentRecord) treasury.APPayment {
	var whtType *treasury.WithholdingTaxType
	if r.WithholdingTaxType != nil && *r.WithholdingTaxType != "" {
		t := treasury.WithholdingTaxType(*r.WithholdingTaxType)
		whtType = &t
	}
	var deletedAt *time.Time
	if r.DeletedAt.Valid {
		t := r.DeletedAt.Time
		deletedAt = &t
	}
	allocs := make([]treasury.APPaymentAllocation, len(r.Allocations))
	for i, al := range r.Allocations {
		allocs[i] = treasury.APPaymentAllocation{
			ID:                al.ID,
			APPaymentID:       al.APPaymentID,
			PurchaseInvoiceID: al.PurchaseInvoiceID,
			InvoiceNumber:     al.InvoiceNumber,
			PayableCOACode:    al.PayableCOACode,
			AllocatedAmount:   al.AllocatedAmount,
			SettlementID:      al.SettlementID,
			Notes:             al.Notes,
		}
	}
	return treasury.APPayment{
		ID:                     r.ID,
		PaymentNumber:          r.PaymentNumber,
		SupplierID:             r.SupplierID,
		PaymentDate:            r.PaymentDate,
		PaymentMethod:          treasury.PaymentMethod(r.PaymentMethod),
		TreasuryCOACode:        r.TreasuryCOACode,
		ReferenceNumber:        r.ReferenceNumber,
		TotalAllocatedAmount:   r.TotalAllocatedAmount,
		BankFeeAmount:          r.BankFeeAmount,
		BankFeeCOACode:         r.BankFeeCOACode,
		EarlyDiscountAmount:    r.EarlyDiscountAmount,
		EarlyDiscountCOACode:   r.EarlyDiscountCOACode,
		WithholdingTaxAmount:   r.WithholdingTaxAmount,
		WithholdingTaxCOACode:  r.WithholdingTaxCOACode,
		WithholdingTaxType:     whtType,
		WithholdingTaxRef:      r.WithholdingTaxRef,
		VendorTransferAmount:   r.VendorTransferAmount,
		NetCashAmount:          r.NetCashAmount,
		Notes:                  r.Notes,
		Status:                 treasury.PaymentStatus(r.Status),
		IdempotencyKey:         r.IdempotencyKey,
		VoidIdempotencyKey:     r.VoidIdempotencyKey,
		JournalEntryID:         r.JournalEntryID,
		ReversalJournalEntryID: r.ReversalJournalEntryID,
		ReversalDate:           r.ReversalDate,
		SubmittedAt:            r.SubmittedAt,
		SubmittedBy:            r.SubmittedBy,
		ApprovedAt:             r.ApprovedAt,
		ApprovedBy:             r.ApprovedBy,
		RejectedAt:             r.RejectedAt,
		RejectedBy:             r.RejectedBy,
		RejectionReason:        r.RejectionReason,
		PostedAt:               r.PostedAt,
		PostedBy:               r.PostedBy,
		VoidedAt:               r.VoidedAt,
		VoidedBy:               r.VoidedBy,
		VoidReason:             r.VoidReason,
		CancelledAt:            r.CancelledAt,
		CancelledBy:            r.CancelledBy,
		CancelReason:           r.CancelReason,
		CreatedAt:              r.CreatedAt,
		CreatedBy:              r.CreatedBy,
		UpdatedAt:              r.UpdatedAt,
		UpdatedBy:              r.UpdatedBy,
		DeletedAt:              deletedAt,
		DeletedBy:              r.DeletedBy,
		Allocations:            allocs,
	}
}
