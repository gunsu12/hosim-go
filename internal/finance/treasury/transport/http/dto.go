package http

import (
	"time"

	"hosim-go/internal/finance/treasury"

	"github.com/shopspring/decimal"
)

// AllocationRequestDTO adalah payload input satu baris alokasi faktur.
type AllocationRequestDTO struct {
	PurchaseInvoiceID string          `json:"purchase_invoice_id" binding:"required,max=36"`
	AllocatedAmount   decimal.Decimal `json:"allocated_amount" binding:"required"`
	Notes             *string         `json:"notes" binding:"omitempty,max=1000"`
}

// CreateAPPaymentRequestDTO adalah payload HTTP pembuatan draf Payment Voucher baru.
type CreateAPPaymentRequestDTO struct {
	SupplierID            string                 `json:"supplier_id" binding:"required,max=36"`
	PaymentDate           string                 `json:"payment_date" binding:"required,max=10"`
	PaymentMethod         treasury.PaymentMethod `json:"payment_method" binding:"required,max=30"`
	TreasuryCOACode       string                 `json:"treasury_coa_code" binding:"required,max=50"`
	ReferenceNumber       *string                `json:"reference_number" binding:"omitempty,max=100"`
	BankFeeAmount         decimal.Decimal        `json:"bank_fee_amount"`
	BankFeeCOACode        *string                `json:"bank_fee_coa_code" binding:"omitempty,max=50"`
	EarlyDiscountAmount   decimal.Decimal        `json:"early_discount_amount"`
	EarlyDiscountCOACode  *string                `json:"early_discount_coa_code" binding:"omitempty,max=50"`
	WithholdingTaxAmount  decimal.Decimal        `json:"withholding_tax_amount"`
	WithholdingTaxCOACode *string                `json:"withholding_tax_coa_code" binding:"omitempty,max=50"`
	WithholdingTaxType    *string                `json:"withholding_tax_type" binding:"omitempty,max=30"`
	WithholdingTaxRef     *string                `json:"withholding_tax_ref" binding:"omitempty,max=100"`
	Notes                 *string                `json:"notes" binding:"omitempty,max=2000"`
	Allocations           []AllocationRequestDTO `json:"allocations" binding:"required,min=1,max=200,dive"`
}

// UpdateAPPaymentRequestDTO adalah payload HTTP pengubahan draf Payment Voucher.
type UpdateAPPaymentRequestDTO struct {
	PaymentDate           string                 `json:"payment_date" binding:"required,max=10"`
	PaymentMethod         treasury.PaymentMethod `json:"payment_method" binding:"required,max=30"`
	TreasuryCOACode       string                 `json:"treasury_coa_code" binding:"required,max=50"`
	ReferenceNumber       *string                `json:"reference_number" binding:"omitempty,max=100"`
	BankFeeAmount         decimal.Decimal        `json:"bank_fee_amount"`
	BankFeeCOACode        *string                `json:"bank_fee_coa_code" binding:"omitempty,max=50"`
	EarlyDiscountAmount   decimal.Decimal        `json:"early_discount_amount"`
	EarlyDiscountCOACode  *string                `json:"early_discount_coa_code" binding:"omitempty,max=50"`
	WithholdingTaxAmount  decimal.Decimal        `json:"withholding_tax_amount"`
	WithholdingTaxCOACode *string                `json:"withholding_tax_coa_code" binding:"omitempty,max=50"`
	WithholdingTaxType    *string                `json:"withholding_tax_type" binding:"omitempty,max=30"`
	WithholdingTaxRef     *string                `json:"withholding_tax_ref" binding:"omitempty,max=100"`
	Notes                 *string                `json:"notes" binding:"omitempty,max=2000"`
	Allocations           []AllocationRequestDTO `json:"allocations" binding:"required,min=1,max=200,dive"`
}

// ReasonRequestDTO adalah payload alasan untuk Reject atau ReturnForRevision.
type ReasonRequestDTO struct {
	Reason string `json:"reason" binding:"required,max=2000"`
}

// CancelPaymentRequestDTO adalah payload opsional alasan pembatalan (wajib untuk APPROVED).
type CancelPaymentRequestDTO struct {
	Reason string `json:"reason" binding:"omitempty,max=2000"`
}

// PostPaymentRequestDTO adalah payload HTTP posting Payment Voucher (APPROVED -> POSTED).
type PostPaymentRequestDTO struct {
	IdempotencyKey  string  `json:"idempotency_key" binding:"required,max=120"`
	ReferenceNumber *string `json:"reference_number" binding:"omitempty,max=100"`
}

// VoidPaymentRequestDTO adalah payload HTTP void Payment Voucher (POSTED -> VOIDED).
type VoidPaymentRequestDTO struct {
	Reason         string  `json:"reason" binding:"required,max=2000"`
	IdempotencyKey string  `json:"idempotency_key" binding:"required,max=120"`
	ReversalDate   *string `json:"reversal_date" binding:"omitempty,max=10"`
}

// AllocationResponseDTO adalah kontrak JSON satu baris alokasi faktur.
type AllocationResponseDTO struct {
	ID                string          `json:"id"`
	PurchaseInvoiceID string          `json:"purchase_invoice_id"`
	InvoiceNumber     string          `json:"invoice_number"`
	PayableCOACode    string          `json:"payable_coa_code"`
	AllocatedAmount   decimal.Decimal `json:"allocated_amount"`
	SettlementID      *string         `json:"settlement_id,omitempty"`
	Notes             *string         `json:"notes,omitempty"`
}

// APPaymentResponseDTO adalah kontrak JSON dokumen Payment Voucher.
type APPaymentResponseDTO struct {
	ID                     string                  `json:"id"`
	PaymentNumber          string                  `json:"payment_number"`
	SupplierID             string                  `json:"supplier_id"`
	SupplierCode           string                  `json:"supplier_code,omitempty"`
	SupplierName           string                  `json:"supplier_name,omitempty"`
	PaymentDate            string                  `json:"payment_date"`
	PaymentMethod          treasury.PaymentMethod  `json:"payment_method"`
	TreasuryCOACode        string                  `json:"treasury_coa_code"`
	TreasuryCOAName        string                  `json:"treasury_coa_name,omitempty"`
	ReferenceNumber        *string                 `json:"reference_number,omitempty"`
	TotalAllocatedAmount   decimal.Decimal         `json:"total_allocated_amount"`
	BankFeeAmount          decimal.Decimal         `json:"bank_fee_amount"`
	BankFeeCOACode         *string                 `json:"bank_fee_coa_code,omitempty"`
	EarlyDiscountAmount    decimal.Decimal         `json:"early_discount_amount"`
	EarlyDiscountCOACode   *string                 `json:"early_discount_coa_code,omitempty"`
	WithholdingTaxAmount   decimal.Decimal         `json:"withholding_tax_amount"`
	WithholdingTaxCOACode  *string                 `json:"withholding_tax_coa_code,omitempty"`
	WithholdingTaxType     *string                 `json:"withholding_tax_type,omitempty"`
	WithholdingTaxRef      *string                 `json:"withholding_tax_ref,omitempty"`
	VendorTransferAmount   decimal.Decimal         `json:"vendor_transfer_amount"`
	NetCashAmount          decimal.Decimal         `json:"net_cash_amount"`
	Notes                  *string                 `json:"notes,omitempty"`
	Status                 treasury.PaymentStatus  `json:"status"`
	JournalEntryID         *string                 `json:"journal_entry_id,omitempty"`
	ReversalJournalEntryID *string                 `json:"reversal_journal_entry_id,omitempty"`
	ReversalDate           *string                 `json:"reversal_date,omitempty"`
	SubmittedAt            *time.Time              `json:"submitted_at,omitempty"`
	SubmittedBy            *string                 `json:"submitted_by,omitempty"`
	ApprovedAt             *time.Time              `json:"approved_at,omitempty"`
	ApprovedBy             *string                 `json:"approved_by,omitempty"`
	RejectedAt             *time.Time              `json:"rejected_at,omitempty"`
	RejectedBy             *string                 `json:"rejected_by,omitempty"`
	RejectionReason        *string                 `json:"rejection_reason,omitempty"`
	PostedAt               *time.Time              `json:"posted_at,omitempty"`
	PostedBy               *string                 `json:"posted_by,omitempty"`
	VoidedAt               *time.Time              `json:"voided_at,omitempty"`
	VoidedBy               *string                 `json:"voided_by,omitempty"`
	VoidReason             *string                 `json:"void_reason,omitempty"`
	CancelledAt            *time.Time              `json:"cancelled_at,omitempty"`
	CancelledBy            *string                 `json:"cancelled_by,omitempty"`
	CancelReason           *string                 `json:"cancel_reason,omitempty"`
	CreatedAt              time.Time               `json:"created_at"`
	CreatedBy              string                  `json:"created_by"`
	UpdatedAt              time.Time               `json:"updated_at"`
	UpdatedBy              string                  `json:"updated_by"`
	Allocations            []AllocationResponseDTO `json:"allocations"`
}

// OpenPayableResponseDTO adalah kontrak JSON faktur hutang terbuka beserta reservasi pending.
type OpenPayableResponseDTO struct {
	InvoiceID              string          `json:"invoice_id"`
	InvoiceNumber          string          `json:"invoice_number"`
	SupplierID             string          `json:"supplier_id"`
	SupplierCode           string          `json:"supplier_code"`
	SupplierName           string          `json:"supplier_name"`
	PayableCOACode         string          `json:"payable_coa_code"`
	InvoiceDate            string          `json:"invoice_date"`
	DueDate                string          `json:"due_date"`
	TotalAmount            decimal.Decimal `json:"total_amount"`
	CreditNoteAmount       decimal.Decimal `json:"credit_note_amount"`
	PaidAmount             decimal.Decimal `json:"paid_amount"`
	RemainingAmount        decimal.Decimal `json:"remaining_amount"`
	PendingAllocatedAmount decimal.Decimal `json:"pending_allocated_amount"`
	AvailableToAllocate    decimal.Decimal `json:"available_to_allocate"`
	PaymentStatus          string          `json:"payment_status"`
}

// PayableAgingRowDTO adalah kontrak JSON satu baris laporan AP Aging per pemasok.
type PayableAgingRowDTO struct {
	SupplierID   string          `json:"supplier_id"`
	SupplierCode string          `json:"supplier_code"`
	SupplierName string          `json:"supplier_name"`
	InvoiceCount int64           `json:"invoice_count"`
	NotYetDue    decimal.Decimal `json:"not_yet_due"`
	Days1To30    decimal.Decimal `json:"days_1_to_30"`
	Days31To60   decimal.Decimal `json:"days_31_to_60"`
	Days61To90   decimal.Decimal `json:"days_61_to_90"`
	Over90Days   decimal.Decimal `json:"over_90_days"`
	TotalAmount  decimal.Decimal `json:"total_amount"`
}

// PayableAgingResponseDTO membungkus daftar baris AP Aging beserta tanggal posisi as_of_date.
type PayableAgingResponseDTO struct {
	AsOfDate string               `json:"as_of_date"`
	Rows     []PayableAgingRowDTO `json:"rows"`
}

// PayableSummaryResponseDTO adalah kontrak JSON kartu KPI ringkas hutang & pembayaran.
type PayableSummaryResponseDTO struct {
	AsOfDate           string          `json:"as_of_date"`
	TotalOpenPayable   decimal.Decimal `json:"total_open_payable"`
	DueToday           decimal.Decimal `json:"due_today"`
	DueThisWeek        decimal.Decimal `json:"due_this_week"`
	TotalOverdue       decimal.Decimal `json:"total_overdue"`
	OpenInvoiceCount   int64           `json:"open_invoice_count"`
	TotalPaidThisMonth decimal.Decimal `json:"total_paid_this_month"`
}

func toPaymentDTO(r treasury.APPaymentResult) APPaymentResponseDTO {
	allocs := make([]AllocationResponseDTO, len(r.Allocations))
	for i, al := range r.Allocations {
		allocs[i] = AllocationResponseDTO{
			ID:                al.ID,
			PurchaseInvoiceID: al.PurchaseInvoiceID,
			InvoiceNumber:     al.InvoiceNumber,
			PayableCOACode:    al.PayableCOACode,
			AllocatedAmount:   al.AllocatedAmount,
			SettlementID:      al.SettlementID,
			Notes:             al.Notes,
		}
	}
	var whtType *string
	if r.WithholdingTaxType != nil {
		s := string(*r.WithholdingTaxType)
		whtType = &s
	}
	var revDate *string
	if r.ReversalDate != nil {
		s := r.ReversalDate.Format("2006-01-02")
		revDate = &s
	}
	return APPaymentResponseDTO{
		ID:                     r.ID,
		PaymentNumber:          r.PaymentNumber,
		SupplierID:             r.SupplierID,
		SupplierCode:           r.SupplierCode,
		SupplierName:           r.SupplierName,
		PaymentDate:            r.PaymentDate.Format("2006-01-02"),
		PaymentMethod:          r.PaymentMethod,
		TreasuryCOACode:        r.TreasuryCOACode,
		TreasuryCOAName:        r.TreasuryCOAName,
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
		Status:                 r.Status,
		JournalEntryID:         r.JournalEntryID,
		ReversalJournalEntryID: r.ReversalJournalEntryID,
		ReversalDate:           revDate,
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
		Allocations:            allocs,
	}
}
