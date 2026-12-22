package invoice

import (
	"errors"
	"time"
	"uuid"

	"hosim-go/internal/procurement"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// InvoiceStatus merepresentasikan status siklus hidup dokumen Purchase Invoice.
type InvoiceStatus string

const (
	InvoiceStatusDraft   InvoiceStatus = "DRAFT"
	InvoiceStatusMatched InvoiceStatus = "MATCHED"
	InvoiceStatusPosted  InvoiceStatus = "POSTED"
	InvoiceStatusVoided  InvoiceStatus = "VOIDED"
)

// IsValid memeriksa apakah status faktur pembelian valid.
func (s InvoiceStatus) IsValid() bool {
	switch s {
	case InvoiceStatusDraft, InvoiceStatusMatched, InvoiceStatusPosted, InvoiceStatusVoided:
		return true
	default:
		return false
	}
}

var (
	ErrInvoiceNotFound          = errors.New("faktur pembelian tidak ditemukan")
	ErrInvoiceInvalidTransition = errors.New("transisi status faktur pembelian tidak diizinkan")
	ErrInvoiceEmptyItems        = errors.New("faktur pembelian minimal harus memiliki 1 baris item")
	ErrInvoiceDuplicateVendorNo = errors.New("nomor faktur vendor sudah terdaftar untuk supplier ini")
	ErrInvoiceSupplierMismatch  = errors.New("baris GRN berasal dari supplier yang berbeda dengan header faktur")
	ErrInvoiceVoidReasonReq     = errors.New("alasan pembatalan (void reason) wajib diisi")
	ErrInvoiceAlreadyPaid       = errors.New("faktur yang sudah memiliki pembayaran tidak dapat di-void")
	ErrInvoiceNotPayable        = errors.New("hanya faktur berstatus POSTED yang dapat menerima pelunasan")
	ErrIdempotencyRequired      = errors.New("idempotency_key wajib diisi")
	ErrVarianceCOARequired      = errors.New("akun COA selisih/diskon pembelian (purchase_discount_coa_code) belum dikonfigurasi untuk mencatat selisih faktur")
	ErrInvoiceGRIRCOAMismatch   = errors.New("akun GR-IR faktur harus sama dengan akun GR-IR pada GRN yang dicocokkan")
	ErrInvalidInvoiceInput      = errors.New("input nominal, kuantitas, atau diskon faktur tidak valid")
	ErrInvalidDateFormat        = errors.New("format tanggal tidak valid (harus YYYY-MM-DD)")
)

// PurchaseInvoice adalah header dokumen faktur pembelian dari PBF / vendor.
type PurchaseInvoice struct {
	ID                   string                           `gorm:"primaryKey;size:36"`
	InvoiceNumber        string                           `gorm:"size:50;not null;uniqueIndex:idx_purchase_invoices_number,where:deleted_at IS NULL"`
	VendorInvoiceNumber  string                           `gorm:"size:100;not null"`
	TaxInvoiceNumber     *string                          `gorm:"size:100"`
	SupplierID           string                           `gorm:"size:36;not null"`
	InvoiceDate          time.Time                        `gorm:"type:date;not null"`
	DueDate              time.Time                        `gorm:"type:date;not null"`
	PayableCOACode       string                           `gorm:"column:payable_coa_code;size:50;not null"`
	GRIRCOACode          string                           `gorm:"column:gr_ir_coa_code;size:50;not null"`
	Subtotal             decimal.Decimal                  `gorm:"type:numeric(18,2);not null;default:0"`
	DiscountAmount       decimal.Decimal                  `gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount            decimal.Decimal                  `gorm:"type:numeric(18,2);not null;default:0"`
	AdditionalCostAmount decimal.Decimal                  `gorm:"column:additional_cost_amount;type:numeric(18,2);not null;default:0"`
	TotalAmount          decimal.Decimal                  `gorm:"type:numeric(18,2);not null;default:0"`
	PaidAmount           decimal.Decimal                  `gorm:"type:numeric(18,2);not null;default:0"`
	Status               InvoiceStatus                    `gorm:"size:20;not null;default:'DRAFT'"`
	PaymentStatus        procurement.PayablePaymentStatus `gorm:"size:20;not null;default:'UNPAID'"`
	IdempotencyKey       *string                          `gorm:"size:120"`
	JournalEntryID       *string                          `gorm:"size:36"`
	MatchedAt            *time.Time                       `gorm:"type:timestamptz"`
	MatchedBy            *string                          `gorm:"size:50"`
	PostedAt             *time.Time                       `gorm:"type:timestamptz"`
	PostedBy             *string                          `gorm:"size:50"`
	VoidedAt             *time.Time                       `gorm:"type:timestamptz"`
	VoidedBy             *string                          `gorm:"size:50"`
	VoidReason           *string                          `gorm:"type:text"`
	Notes                *string                          `gorm:"type:text"`
	CreatedAt            time.Time                        `gorm:"not null;default:CURRENT_TIMESTAMP"`
	CreatedBy            string                           `gorm:"size:50;not null;default:'SYSTEM'"`
	UpdatedAt            time.Time                        `gorm:"not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy            string                           `gorm:"size:50;not null;default:'SYSTEM'"`
	DeletedAt            gorm.DeletedAt                   `gorm:"index"`
	DeletedBy            *string                          `gorm:"size:50"`

	Items []PurchaseInvoiceItem `gorm:"foreignKey:PurchaseInvoiceID;references:ID"`
}

// TableName mengembalikan nama tabel purchase_invoices.
func (PurchaseInvoice) TableName() string {
	return "purchase_invoices"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (p *PurchaseInvoice) BeforeCreate(_ *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.NewV7().String()
	}
	return nil
}

// RemainingAmount menghitung sisa hutang yang belum dibayar pada faktur.
func (p *PurchaseInvoice) RemainingAmount() decimal.Decimal {
	return p.TotalAmount.Sub(p.PaidAmount)
}

// PurchaseInvoiceItem adalah baris rincian faktur pembelian yang terhubung ke PO dan GRN (3-way match).
type PurchaseInvoiceItem struct {
	ID                string          `gorm:"primaryKey;size:36"`
	PurchaseInvoiceID string          `gorm:"size:36;not null"`
	POItemID          string          `gorm:"column:po_item_id;size:36;not null"`
	GRNItemID         string          `gorm:"column:grn_item_id;size:36;not null"`
	ItemID            string          `gorm:"size:36;not null"`
	InvoicedQty       decimal.Decimal `gorm:"type:numeric(15,4);not null"`
	UnitPrice         decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
	DiscountAmount    decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount         decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
	LineTotal         decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
	GRNMatchedAmount  decimal.Decimal `gorm:"column:grn_matched_amount;type:numeric(18,2);not null;default:0"`
	VarianceAmount    decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
}

// TableName mengembalikan nama tabel purchase_invoice_items.
func (PurchaseInvoiceItem) TableName() string {
	return "purchase_invoice_items"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (i *PurchaseInvoiceItem) BeforeCreate(_ *gorm.DB) error {
	if i.ID == "" {
		i.ID = uuid.NewV7().String()
	}
	return nil
}

// PurchaseInvoiceSettlement mencatat log pelunasan hutang secara idempoten dari modul finance/kasir.
type PurchaseInvoiceSettlement struct {
	ID                     string          `gorm:"primaryKey;size:36"`
	PurchaseInvoiceID      string          `gorm:"size:36;not null"`
	PaymentRefID           string          `gorm:"size:100;not null"`
	PaymentDate            time.Time       `gorm:"type:date;not null"`
	Amount                 decimal.Decimal `gorm:"type:numeric(18,2);not null"`
	IdempotencyKey         string          `gorm:"size:120;not null;uniqueIndex"`
	IsReversed             bool            `gorm:"column:is_reversed;not null;default:false"`
	ReversalDate           *time.Time      `gorm:"column:reversal_date;type:date"`
	ReversedAt             *time.Time      `gorm:"column:reversed_at;type:timestamptz"`
	ReversedBy             *string         `gorm:"column:reversed_by;size:50"`
	ReversalReason         *string         `gorm:"column:reversal_reason;type:text"`
	ReversalIdempotencyKey *string         `gorm:"column:reversal_idempotency_key;size:120"`
	CreatedAt              time.Time       `gorm:"not null;default:CURRENT_TIMESTAMP"`
	CreatedBy              string          `gorm:"size:50;not null;default:'SYSTEM'"`
}

// TableName mengembalikan nama tabel purchase_invoice_settlements.
func (PurchaseInvoiceSettlement) TableName() string {
	return "purchase_invoice_settlements"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (s *PurchaseInvoiceSettlement) BeforeCreate(_ *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.NewV7().String()
	}
	return nil
}
