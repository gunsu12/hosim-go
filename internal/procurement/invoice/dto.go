package invoice

import (
	"time"

	"hosim-go/internal/procurement"

	"github.com/shopspring/decimal"
)

// ListParams memuat kriteria filter dan paginasi Purchase Invoice.
type ListParams struct {
	Search        string
	SupplierID    string
	Status        *InvoiceStatus
	PaymentStatus *procurement.PayablePaymentStatus
	Page          int
	Limit         int
}

// InvoiceItemRequest adalah input satu baris item faktur pembelian.
type InvoiceItemRequest struct {
	GRNItemID      string          `json:"grn_item_id" binding:"required,max=36"`
	InvoicedQty    decimal.Decimal `json:"invoiced_qty" binding:"required"`
	UnitPrice      decimal.Decimal `json:"unit_price" binding:"required"`
	DiscountAmount decimal.Decimal `json:"discount_amount"`
	TaxAmount      decimal.Decimal `json:"tax_amount"`
}

// InvoiceCreditAllocationRequest adalah input satu alokasi Nota Kredit retur pembelian sebagai pengurang hutang AP.
type InvoiceCreditAllocationRequest struct {
	PurchaseReturnID string          `json:"purchase_return_id" binding:"required,max=36"`
	AllocatedAmount  decimal.Decimal `json:"allocated_amount" binding:"required"`
}

// CreateInvoiceRequest adalah payload HTTP untuk membuat draf faktur PBF.
type CreateInvoiceRequest struct {
	VendorInvoiceNumber  string                           `json:"vendor_invoice_number" binding:"required,max=100"`
	TaxInvoiceNumber     *string                          `json:"tax_invoice_number" binding:"omitempty,max=100"`
	SupplierID           string                           `json:"supplier_id" binding:"required,max=36"`
	InvoiceDate          string                           `json:"invoice_date" binding:"required,max=10"`
	DueDate              *string                          `json:"due_date" binding:"omitempty,max=10"`
	GRIRCOACode          string                           `json:"gr_ir_coa_code" binding:"omitempty,max=50"`
	AdditionalCostAmount decimal.Decimal                  `json:"additional_cost_amount"`
	Notes                *string                          `json:"notes" binding:"omitempty,max=2000"`
	Items                []InvoiceItemRequest             `json:"items" binding:"required,min=1,max=200,dive"`
	CreditAllocations    []InvoiceCreditAllocationRequest `json:"credit_allocations" binding:"omitempty,max=100,dive"`
}

// PostInvoiceRequest adalah payload HTTP untuk memposting faktur dan mengakui hutang PBF.
type PostInvoiceRequest struct {
	IdempotencyKey string `json:"idempotency_key" binding:"required"`
}

// VoidInvoiceRequest adalah payload HTTP untuk membatalkan faktur pembelian.
type VoidInvoiceRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// InvoiceItemResponse adalah kontrak JSON satu baris item faktur pembelian.
type InvoiceItemResponse struct {
	ID               string          `json:"id"`
	POItemID         string          `json:"po_item_id"`
	GRNItemID        string          `json:"grn_item_id"`
	ItemID           string          `json:"item_id"`
	InvoicedQty      decimal.Decimal `json:"invoiced_qty"`
	UnitPrice        decimal.Decimal `json:"unit_price"`
	DiscountAmount   decimal.Decimal `json:"discount_amount"`
	TaxAmount        decimal.Decimal `json:"tax_amount"`
	LineTotal        decimal.Decimal `json:"line_total"`
	GRNMatchedAmount decimal.Decimal `json:"grn_matched_amount"`
	VarianceAmount   decimal.Decimal `json:"variance_amount"`
}

// InvoiceCreditAllocationResponse adalah kontrak JSON satu alokasi Nota Kredit retur pada faktur.
type InvoiceCreditAllocationResponse struct {
	ID                     string          `json:"id"`
	PurchaseReturnID       string          `json:"purchase_return_id"`
	ReturnNumber           string          `json:"return_number"`
	VendorCreditNoteNumber *string         `json:"vendor_credit_note_number,omitempty"`
	CreditCOACode          string          `json:"credit_coa_code"`
	AllocatedAmount        decimal.Decimal `json:"allocated_amount"`
}

// InvoiceResponse adalah kontrak JSON dokumen faktur pembelian.
type InvoiceResponse struct {
	ID                   string                            `json:"id"`
	InvoiceNumber        string                            `json:"invoice_number"`
	VendorInvoiceNumber  string                            `json:"vendor_invoice_number"`
	TaxInvoiceNumber     *string                           `json:"tax_invoice_number,omitempty"`
	SupplierID           string                            `json:"supplier_id"`
	InvoiceDate          string                            `json:"invoice_date"`
	DueDate              string                            `json:"due_date"`
	PayableCOACode       string                            `json:"payable_coa_code"`
	GRIRCOACode          string                            `json:"gr_ir_coa_code"`
	Subtotal             decimal.Decimal                   `json:"subtotal"`
	DiscountAmount       decimal.Decimal                   `json:"discount_amount"`
	TaxAmount            decimal.Decimal                   `json:"tax_amount"`
	AdditionalCostAmount decimal.Decimal                   `json:"additional_cost_amount"`
	TotalAmount          decimal.Decimal                   `json:"total_amount"`
	CreditNoteAmount     decimal.Decimal                   `json:"credit_note_amount"`
	NetPayableAmount     decimal.Decimal                   `json:"net_payable_amount"`
	PaidAmount           decimal.Decimal                   `json:"paid_amount"`
	RemainingAmount      decimal.Decimal                   `json:"remaining_amount"`
	Status               InvoiceStatus                     `json:"status"`
	PaymentStatus        procurement.PayablePaymentStatus  `json:"payment_status"`
	JournalEntryID       *string                           `json:"journal_entry_id,omitempty"`
	MatchedAt            *time.Time                        `json:"matched_at,omitempty"`
	MatchedBy            *string                           `json:"matched_by,omitempty"`
	PostedAt             *time.Time                        `json:"posted_at,omitempty"`
	PostedBy             *string                           `json:"posted_by,omitempty"`
	VoidedAt             *time.Time                        `json:"voided_at,omitempty"`
	VoidedBy             *string                           `json:"voided_by,omitempty"`
	VoidReason           *string                           `json:"void_reason,omitempty"`
	Notes                *string                           `json:"notes,omitempty"`
	Items                []InvoiceItemResponse             `json:"items,omitempty"`
	CreditAllocations    []InvoiceCreditAllocationResponse `json:"credit_allocations,omitempty"`
	CreatedAt            time.Time                         `json:"created_at"`
	CreatedBy            string                            `json:"created_by"`
}

// ToInvoiceResponse memetakan PurchaseInvoice menjadi InvoiceResponse.
func ToInvoiceResponse(p *PurchaseInvoice) InvoiceResponse {
	items := make([]InvoiceItemResponse, len(p.Items))
	for i := range p.Items {
		it := &p.Items[i]
		items[i] = InvoiceItemResponse{
			ID:               it.ID,
			POItemID:         it.POItemID,
			GRNItemID:        it.GRNItemID,
			ItemID:           it.ItemID,
			InvoicedQty:      it.InvoicedQty,
			UnitPrice:        it.UnitPrice,
			DiscountAmount:   it.DiscountAmount,
			TaxAmount:        it.TaxAmount,
			LineTotal:        it.LineTotal,
			GRNMatchedAmount: it.GRNMatchedAmount,
			VarianceAmount:   it.VarianceAmount,
		}
	}

	credits := make([]InvoiceCreditAllocationResponse, len(p.CreditAllocations))
	for i := range p.CreditAllocations {
		c := &p.CreditAllocations[i]
		credits[i] = InvoiceCreditAllocationResponse{
			ID:                     c.ID,
			PurchaseReturnID:       c.PurchaseReturnID,
			ReturnNumber:           c.ReturnNumber,
			VendorCreditNoteNumber: c.VendorCreditNoteNumber,
			CreditCOACode:          c.CreditCOACode,
			AllocatedAmount:        c.AllocatedAmount,
		}
	}

	return InvoiceResponse{
		ID:                   p.ID,
		InvoiceNumber:        p.InvoiceNumber,
		VendorInvoiceNumber:  p.VendorInvoiceNumber,
		TaxInvoiceNumber:     p.TaxInvoiceNumber,
		SupplierID:           p.SupplierID,
		InvoiceDate:          p.InvoiceDate.Format("2006-01-02"),
		DueDate:              p.DueDate.Format("2006-01-02"),
		PayableCOACode:       p.PayableCOACode,
		GRIRCOACode:          p.GRIRCOACode,
		Subtotal:             p.Subtotal,
		DiscountAmount:       p.DiscountAmount,
		TaxAmount:            p.TaxAmount,
		AdditionalCostAmount: p.AdditionalCostAmount,
		TotalAmount:          p.TotalAmount,
		CreditNoteAmount:     p.CreditNoteAmount,
		NetPayableAmount:     p.NetPayableAmount(),
		PaidAmount:           p.PaidAmount,
		RemainingAmount:      p.RemainingAmount(),
		Status:               p.Status,
		PaymentStatus:        p.PaymentStatus,
		JournalEntryID:       p.JournalEntryID,
		MatchedAt:            p.MatchedAt,
		MatchedBy:            p.MatchedBy,
		PostedAt:             p.PostedAt,
		PostedBy:             p.PostedBy,
		VoidedAt:             p.VoidedAt,
		VoidedBy:             p.VoidedBy,
		VoidReason:           p.VoidReason,
		Notes:                p.Notes,
		Items:                items,
		CreditAllocations:    credits,
		CreatedAt:            p.CreatedAt,
		CreatedBy:            p.CreatedBy,
	}
}
