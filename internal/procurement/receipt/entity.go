package receipt

import (
	"errors"
	"time"
	"uuid"

	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// DocStatus merepresentasikan status dokumen Goods Receipt dan Purchase Return.
type DocStatus string

const (
	DocStatusDraft     DocStatus = "DRAFT"
	DocStatusPosted    DocStatus = "POSTED"
	DocStatusCancelled DocStatus = "CANCELLED"
)

// IsValid memeriksa apakah status dokumen valid.
func (s DocStatus) IsValid() bool {
	switch s {
	case DocStatusDraft, DocStatusPosted, DocStatusCancelled:
		return true
	default:
		return false
	}
}

// ReceiptType merepresentasikan sumber/jenis penerimaan barang di gudang.
type ReceiptType string

const (
	ReceiptTypePOReceipt         ReceiptType = "PO_RECEIPT"
	ReceiptTypeDirectCash        ReceiptType = "DIRECT_CASH"
	ReceiptTypeDonation          ReceiptType = "DONATION"
	ReceiptTypeReturnReplacement ReceiptType = "RETURN_REPLACEMENT"
)

// IsValid memeriksa apakah tipe penerimaan barang valid.
func (r ReceiptType) IsValid() bool {
	return r == ReceiptTypePOReceipt || r == ReceiptTypeDirectCash || r == ReceiptTypeDonation || r == ReceiptTypeReturnReplacement
}

// ReturnResolutionType merepresentasikan mekanisme penyelesaian retur pembelian.
type ReturnResolutionType string

const (
	ReturnResolutionCreditNote    ReturnResolutionType = "CREDIT_NOTE"
	ReturnResolutionReplacement   ReturnResolutionType = "REPLACEMENT"
	ReturnResolutionGRIRReduction ReturnResolutionType = "GRIR_REDUCTION"
	ReturnResolutionCashRefund    ReturnResolutionType = "CASH_REFUND"
)

// IsValid memeriksa apakah opsi penyelesaian retur valid.
func (t ReturnResolutionType) IsValid() bool {
	switch t {
	case ReturnResolutionCreditNote, ReturnResolutionReplacement, ReturnResolutionGRIRReduction, ReturnResolutionCashRefund:
		return true
	default:
		return false
	}
}

// ReturnSettlementStatus merepresentasikan status penyelesaian komersial/finansial dokumen retur pembelian.
type ReturnSettlementStatus string

const (
	ReturnSettlementStatusPending             ReturnSettlementStatus = "PENDING"
	ReturnSettlementStatusOpen                ReturnSettlementStatus = "OPEN"
	ReturnSettlementStatusPartiallyApplied    ReturnSettlementStatus = "PARTIALLY_APPLIED"
	ReturnSettlementStatusApplied             ReturnSettlementStatus = "APPLIED"
	ReturnSettlementStatusAwaitingReplacement ReturnSettlementStatus = "AWAITING_REPLACEMENT"
	ReturnSettlementStatusPartiallyReplaced   ReturnSettlementStatus = "PARTIALLY_REPLACED"
	ReturnSettlementStatusReplaced            ReturnSettlementStatus = "REPLACED"
	ReturnSettlementStatusAwaitingRefund      ReturnSettlementStatus = "AWAITING_REFUND"
	ReturnSettlementStatusPartiallyRefunded   ReturnSettlementStatus = "PARTIALLY_REFUNDED"
	ReturnSettlementStatusRefunded            ReturnSettlementStatus = "REFUNDED"
	ReturnSettlementStatusSettled             ReturnSettlementStatus = "SETTLED"
	ReturnSettlementStatusCancelled           ReturnSettlementStatus = "CANCELLED"
)

// IsValid memeriksa apakah status penyelesaian retur valid.
func (s ReturnSettlementStatus) IsValid() bool {
	switch s {
	case ReturnSettlementStatusPending,
		ReturnSettlementStatusOpen,
		ReturnSettlementStatusPartiallyApplied,
		ReturnSettlementStatusApplied,
		ReturnSettlementStatusAwaitingReplacement,
		ReturnSettlementStatusPartiallyReplaced,
		ReturnSettlementStatusReplaced,
		ReturnSettlementStatusAwaitingRefund,
		ReturnSettlementStatusPartiallyRefunded,
		ReturnSettlementStatusRefunded,
		ReturnSettlementStatusSettled,
		ReturnSettlementStatusCancelled:
		return true
	default:
		return false
	}
}

var (
	ErrGRNNotFound               = errors.New("goods receipt tidak ditemukan")
	ErrGRNItemNotFound           = errors.New("baris item goods receipt tidak ditemukan")
	ErrGRNInvalidTransition      = errors.New("transisi status goods receipt tidak diizinkan")
	ErrGRNEmptyItems             = errors.New("goods receipt minimal harus memiliki 1 baris item")
	ErrGRNStorageRequired        = errors.New("storage_id gudang penerima wajib diisi untuk item stok")
	ErrReturnNotFound            = errors.New("purchase return tidak ditemukan")
	ErrReturnInvalidTransition   = errors.New("transisi status purchase return tidak diizinkan")
	ErrReturnEmptyItems          = errors.New("purchase return minimal harus memiliki 1 baris item")
	ErrReturnReasonRequired      = errors.New("alasan retur pembelian (reason) wajib diisi")
	ErrReturnAssetUnsupported    = errors.New("purchase return stok hanya mendukung item bertipe MEDICATION atau GENERAL")
	ErrProductLineCOAMissing     = errors.New("pemetaan akun COA pada product line item belum lengkap")
	ErrIdempotencyRequired       = errors.New("idempotency_key wajib diisi saat memposting dokumen")
	ErrOverInvoiceGRN            = errors.New("kuantitas faktur melebihi sisa kuantitas GRN yang belum difakturkan")
	ErrGRNNotPostedForInvoice    = errors.New("hanya GRN berstatus POSTED yang dapat difakturkan")
	ErrReturnGRNInvalid          = errors.New("referensi GRN pada retur pembelian tidak valid atau tidak sesuai pemasok/item")
	ErrInvalidQuantity           = errors.New("kuantitas item harus lebih besar dari nol")
	ErrInvalidDateFormat         = errors.New("format tanggal tidak valid (harus YYYY-MM-DD)")
	ErrDonorNameRequired         = errors.New("nama pemberi donasi / hibah (donor_name) wajib diisi")
	ErrInvalidReceiptType        = errors.New("tipe penerimaan (receipt_type) tidak valid")
	ErrGRNNotMatchableForInvoice = errors.New("hanya penerimaan barang berbasis PO (PO_RECEIPT) yang dapat dilakukan 3-way matching faktur")
	ErrInvalidAdditionalCost     = errors.New("biaya tambahan penerimaan tidak boleh negatif")
	ErrInvalidReturnResolution   = errors.New("opsi penyelesaian retur (resolution_type) tidak valid")
	ErrReturnNotCreditNote       = errors.New("dokumen retur bukan bertipe Nota Kredit (CREDIT_NOTE)")
	ErrReturnNotPosted           = errors.New("hanya dokumen retur berstatus POSTED yang dapat digunakan")
	ErrReturnSupplierMismatch    = errors.New("dokumen retur berasal dari pemasok yang berbeda")
	ErrCreditNoteBalanceExceeded = errors.New("nominal alokasi Nota Kredit melebihi sisa saldo Nota Kredit retur")
	ErrReturnNotReplacement      = errors.New("dokumen retur bukan bertipe Barang Pengganti (REPLACEMENT) atau sudah selesai diganti")
	ErrReplacementAmountExceeded = errors.New("nilai penerimaan barang pengganti melebihi sisa nilai retur yang menunggu penggantian")
	ErrInvalidReturnTax          = errors.New("persentase PPN retur tidak valid (harus 0-100 dan 0 untuk tipe REPLACEMENT)")
	ErrReturnNotCashRefund       = errors.New("dokumen retur bukan bertipe Pengembalian Dana (CASH_REFUND)")
	ErrRefundAmountExceeded      = errors.New("nominal refund melebihi sisa piutang refund retur")
	ErrRefundNotFound            = errors.New("catatan penerimaan refund tidak ditemukan")
	ErrRefundInvalidTransition   = errors.New("transisi status refund tidak diizinkan")
	ErrInvalidPaymentMethod      = errors.New("metode pembayaran refund tidak valid (BANK_TRANSFER, CASH, GIRO_CHEQUE, atau VIRTUAL_ACCOUNT)")
	ErrReferenceNumberRequired   = errors.New("nomor referensi bukti bayar wajib diisi untuk metode pembayaran non-tunai")
	ErrInvalidRefundAmount       = errors.New("nominal refund harus lebih besar dari nol dan maksimal 2 angka desimal")
	ErrRefundDateInvalid         = errors.New("tanggal refund tidak boleh mendahului tanggal retur atau melampaui hari ini")
)

// GoodsReceipt adalah header dokumen penerimaan barang / BAST (GRN, Pembelian Tunai, maupun Donasi/Hibah).
type GoodsReceipt struct {
	ID                   string          `gorm:"primaryKey;size:36"`
	SiteID               string          `gorm:"column:site_id;size:36;not null;index"`
	GRNNumber            string          `gorm:"column:grn_number;size:50;not null;uniqueIndex:idx_goods_receipts_site_number,where:deleted_at IS NULL"`
	ReceiptType          ReceiptType     `gorm:"column:receipt_type;size:30;not null;default:'PO_RECEIPT'"`
	PurchaseOrderID      *string         `gorm:"column:purchase_order_id;size:36"`
	PurchaseReturnID     *string         `gorm:"column:purchase_return_id;size:36"`
	SupplierID           *string         `gorm:"column:supplier_id;size:36"`
	DonorName            *string         `gorm:"column:donor_name;size:200"`
	StorageID            *string         `gorm:"column:storage_id;size:36"`
	DeliveryNoteNumber   string          `gorm:"column:delivery_note_number;size:100;not null"`
	ReceivedDate         time.Time       `gorm:"column:received_date;type:date;not null"`
	IsTaxCapitalized     bool            `gorm:"column:is_tax_capitalized;not null;default:false"`
	GRIRCOACode          string          `gorm:"column:gr_ir_coa_code;size:50;not null"`
	CashCOACode          *string         `gorm:"column:cash_coa_code;size:50"`
	DonationCOACode      *string         `gorm:"column:donation_coa_code;size:50"`
	Subtotal             decimal.Decimal `gorm:"column:subtotal;type:numeric(18,2);not null;default:0"`
	DiscountAmount       decimal.Decimal `gorm:"column:discount_amount;type:numeric(18,2);not null;default:0"`
	TaxAmount            decimal.Decimal `gorm:"column:tax_amount;type:numeric(18,2);not null;default:0"`
	AdditionalCostAmount decimal.Decimal `gorm:"column:additional_cost_amount;type:numeric(18,2);not null;default:0"`
	TotalAmount          decimal.Decimal `gorm:"column:total_amount;type:numeric(18,2);not null;default:0"`
	Status               DocStatus       `gorm:"column:status;size:20;not null;default:'DRAFT'"`
	IdempotencyKey       *string         `gorm:"column:idempotency_key;size:120"`
	JournalEntryID       *string         `gorm:"column:journal_entry_id;size:36"`
	PostedAt             *time.Time      `gorm:"column:posted_at;type:timestamptz"`
	PostedBy             *string         `gorm:"column:posted_by;size:50"`
	CancelledAt          *time.Time      `gorm:"column:cancelled_at;type:timestamptz"`
	CancelledBy          *string         `gorm:"column:cancelled_by;size:50"`
	CancelReason         *string         `gorm:"column:cancel_reason;type:text"`
	Notes                *string         `gorm:"column:notes;type:text"`
	CreatedAt            time.Time       `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP"`
	CreatedBy            string          `gorm:"column:created_by;size:50;not null;default:'SYSTEM'"`
	UpdatedAt            time.Time       `gorm:"column:updated_at;not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy            string          `gorm:"column:updated_by;size:50;not null;default:'SYSTEM'"`
	DeletedAt            gorm.DeletedAt  `gorm:"column:deleted_at;index"`
	DeletedBy            *string         `gorm:"column:deleted_by;size:50"`

	Items []GoodsReceiptItem `gorm:"foreignKey:GoodsReceiptID;references:ID"`
}

// EffectiveReceiptType mengembalikan tipe penerimaan efektif (default PO_RECEIPT).
func (g *GoodsReceipt) EffectiveReceiptType() ReceiptType {
	if g.ReceiptType == "" {
		return ReceiptTypePOReceipt
	}
	return g.ReceiptType
}

// TableName mengembalikan nama tabel goods_receipts.
func (GoodsReceipt) TableName() string {
	return "goods_receipts"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (g *GoodsReceipt) BeforeCreate(_ *gorm.DB) error {
	if g.ID == "" {
		g.ID = uuid.NewV7().String()
	}
	return nil
}

// GoodsReceiptItem adalah baris rincian barang pada dokumen GRN.
type GoodsReceiptItem struct {
	ID               string          `gorm:"primaryKey;size:36"`
	GoodsReceiptID   string          `gorm:"column:goods_receipt_id;size:36;not null"`
	POItemID         *string         `gorm:"column:po_item_id;size:36"`
	ItemID           string          `gorm:"column:item_id;size:36;not null"`
	ItemType         enums.ItemType  `gorm:"column:item_type;size:20;not null"`
	UnitID           string          `gorm:"column:unit_id;size:36;not null"`
	UnitName         string          `gorm:"column:unit_name;size:50;not null"`
	ConversionFactor decimal.Decimal `gorm:"column:conversion_factor;type:numeric(15,4);not null"`
	ReceivedQty      decimal.Decimal `gorm:"column:received_qty;type:numeric(15,4);not null"`
	InvoicedQty      decimal.Decimal `gorm:"column:invoiced_qty;type:numeric(15,4);not null;default:0"`
	ReturnedQty      decimal.Decimal `gorm:"column:returned_qty;type:numeric(15,4);not null;default:0"`
	ReturnedGRIRQty  decimal.Decimal `gorm:"column:returned_grir_qty;type:numeric(15,4);not null;default:0"`
	BaseQty          decimal.Decimal `gorm:"column:base_qty;type:numeric(15,4);not null"`
	BatchNumber      *string         `gorm:"column:batch_number;size:50"`
	ExpiredDate      *time.Time      `gorm:"column:expired_date;type:date"`
	IsBonus          bool            `gorm:"column:is_bonus;not null;default:false"`
	UnitHNA          decimal.Decimal `gorm:"column:unit_hna;type:numeric(18,2);not null;default:0"`
	UnitPrice        decimal.Decimal `gorm:"column:unit_price;type:numeric(18,2);not null;default:0"`
	DiscountAmount   decimal.Decimal `gorm:"column:discount_amount;type:numeric(18,2);not null;default:0"`
	Discount2Amount  decimal.Decimal `gorm:"column:discount_2_amount;type:numeric(18,2);not null;default:0"`
	TaxAmount        decimal.Decimal `gorm:"column:tax_amount;type:numeric(18,2);not null;default:0"`
	LineTotal        decimal.Decimal `gorm:"column:line_total;type:numeric(18,2);not null;default:0"`
	BaseHPP          decimal.Decimal `gorm:"column:base_hpp;type:numeric(18,4);not null;default:0"`
	StockBatchID     *string         `gorm:"column:stock_batch_id;size:36"`
	StockMovementID  *string         `gorm:"column:stock_movement_id;size:36"`
	SerialNumber     *string         `gorm:"column:serial_number;size:100"`
}

// TableName mengembalikan nama tabel goods_receipt_items.
func (GoodsReceiptItem) TableName() string {
	return "goods_receipt_items"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (i *GoodsReceiptItem) BeforeCreate(_ *gorm.DB) error {
	if i.ID == "" {
		i.ID = uuid.NewV7().String()
	}
	return nil
}

// InventoryValue mengembalikan nilai persediaan/aset sebelum atau sesudah kapitalisasi PPN.
func (i *GoodsReceiptItem) InventoryValue(isTaxCapitalized bool) decimal.Decimal {
	if isTaxCapitalized {
		return i.LineTotal
	}
	return i.LineTotal.Sub(i.TaxAmount)
}

// PurchaseReturn adalah header dokumen retur pembelian barang ke pemasok/PBF.
type PurchaseReturn struct {
	ID                     string                 `gorm:"primaryKey;size:36"`
	SiteID                 string                 `gorm:"column:site_id;size:36;not null;index"`
	ReturnNumber           string                 `gorm:"size:50;not null;uniqueIndex:idx_purchase_returns_site_number,where:deleted_at IS NULL"`
	SupplierID             string                 `gorm:"size:36;not null"`
	GoodsReceiptID         *string                `gorm:"size:36"`
	StorageID              string                 `gorm:"size:36;not null"`
	ReturnDate             time.Time              `gorm:"type:date;not null"`
	Reason                 string                 `gorm:"type:text;not null"`
	ResolutionType         ReturnResolutionType   `gorm:"column:resolution_type;size:30;not null;default:'CREDIT_NOTE'"`
	SettlementStatus       ReturnSettlementStatus `gorm:"column:settlement_status;size:30;not null;default:'PENDING'"`
	VendorCreditNoteNumber *string                `gorm:"column:vendor_credit_note_number;size:100"`
	TaxReturnNoteNumber    *string                `gorm:"column:tax_return_note_number;size:100"`
	CreditCOACode          string                 `gorm:"column:credit_coa_code;size:50;not null"`
	Subtotal               decimal.Decimal        `gorm:"column:subtotal;type:numeric(18,2);not null;default:0"`
	TaxAmount              decimal.Decimal        `gorm:"column:tax_amount;type:numeric(18,2);not null;default:0"`
	TotalAmount            decimal.Decimal        `gorm:"type:numeric(18,2);not null;default:0"`
	AppliedCreditAmount    decimal.Decimal        `gorm:"column:applied_credit_amount;type:numeric(18,2);not null;default:0"`
	ReplacedAmount         decimal.Decimal        `gorm:"column:replaced_amount;type:numeric(18,2);not null;default:0"`
	RefundedAmount         decimal.Decimal        `gorm:"column:refunded_amount;type:numeric(18,2);not null;default:0"`
	Status                 DocStatus              `gorm:"size:20;not null;default:'DRAFT'"`
	IdempotencyKey         *string                `gorm:"size:120"`
	JournalEntryID         *string                `gorm:"size:36"`
	PostedAt               *time.Time             `gorm:"type:timestamptz"`
	PostedBy               *string                `gorm:"size:50"`
	CancelledAt            *time.Time             `gorm:"type:timestamptz"`
	CancelledBy            *string                `gorm:"size:50"`
	CancelReason           *string                `gorm:"type:text"`
	CreatedAt              time.Time              `gorm:"not null;default:CURRENT_TIMESTAMP"`
	CreatedBy              string                 `gorm:"size:50;not null;default:'SYSTEM'"`
	UpdatedAt              time.Time              `gorm:"not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy              string                 `gorm:"size:50;not null;default:'SYSTEM'"`
	DeletedAt              gorm.DeletedAt         `gorm:"index"`
	DeletedBy              *string                `gorm:"size:50"`

	Items   []PurchaseReturnItem   `gorm:"foreignKey:PurchaseReturnID;references:ID"`
	Refunds []PurchaseReturnRefund `gorm:"foreignKey:PurchaseReturnID;references:ID"`
}

// EffectiveResolutionType mengembalikan opsi penyelesaian retur efektif (default CREDIT_NOTE).
func (r *PurchaseReturn) EffectiveResolutionType() ReturnResolutionType {
	if r.ResolutionType == "" {
		return ReturnResolutionCreditNote
	}
	return r.ResolutionType
}

// RemainingCreditAmount mengembalikan sisa saldo Nota Kredit yang belum dialokasikan ke faktur AP.
func (r *PurchaseReturn) RemainingCreditAmount() decimal.Decimal {
	rem := r.TotalAmount.Sub(r.AppliedCreditAmount)
	if rem.IsNegative() {
		return decimal.Zero
	}
	return rem
}

// RemainingReplacementAmount mengembalikan sisa nilai retur barang pengganti yang belum diterima kembali.
func (r *PurchaseReturn) RemainingReplacementAmount() decimal.Decimal {
	rem := r.TotalAmount.Sub(r.ReplacedAmount)
	if rem.IsNegative() {
		return decimal.Zero
	}
	return rem
}

// RemainingRefundAmount mengembalikan sisa piutang refund yang belum diterima dari pemasok.
func (r *PurchaseReturn) RemainingRefundAmount() decimal.Decimal {
	rem := r.TotalAmount.Sub(r.RefundedAmount)
	if rem.IsNegative() {
		return decimal.Zero
	}
	return rem
}

// TableName mengembalikan nama tabel purchase_returns.
func (PurchaseReturn) TableName() string {
	return "purchase_returns"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (r *PurchaseReturn) BeforeCreate(_ *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.NewV7().String()
	}
	return nil
}

// PurchaseReturnItem adalah baris barang yang diretur ke PBF per nomor batch.
type PurchaseReturnItem struct {
	ID               string          `gorm:"primaryKey;size:36"`
	PurchaseReturnID string          `gorm:"size:36;not null"`
	GRNItemID        *string         `gorm:"column:grn_item_id;size:36"`
	ItemID           string          `gorm:"size:36;not null"`
	UnitID           string          `gorm:"size:36;not null"`
	UnitName         string          `gorm:"size:50;not null"`
	ConversionFactor decimal.Decimal `gorm:"type:numeric(15,4);not null"`
	ReturnQty        decimal.Decimal `gorm:"type:numeric(15,4);not null"`
	BaseQty          decimal.Decimal `gorm:"type:numeric(15,4);not null"`
	BatchNumber      string          `gorm:"size:50;not null"`
	ExpiredDate      time.Time       `gorm:"type:date;not null"`
	UnitHPPSnapshot  decimal.Decimal `gorm:"column:unit_hpp_snapshot;type:numeric(18,4);not null;default:0"`
	TaxPercent       decimal.Decimal `gorm:"column:tax_percent;type:numeric(5,2);not null;default:0"`
	TaxAmount        decimal.Decimal `gorm:"column:tax_amount;type:numeric(18,2);not null;default:0"`
	LineTotal        decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
	StockBatchID     *string         `gorm:"size:36"`
	StockMovementID  *string         `gorm:"size:36"`
}

// TableName mengembalikan nama tabel purchase_return_items.
func (PurchaseReturnItem) TableName() string {
	return "purchase_return_items"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (i *PurchaseReturnItem) BeforeCreate(_ *gorm.DB) error {
	if i.ID == "" {
		i.ID = uuid.NewV7().String()
	}
	return nil
}

// RefundStatus merepresentasikan status catatan penerimaan dana refund dari pemasok.
type RefundStatus string

const (
	RefundStatusPosted RefundStatus = "POSTED"
	RefundStatusVoided RefundStatus = "VOIDED"
)

// PurchaseReturnRefund mencatat penerimaan dana tunai/transfer dari pemasok untuk menyelesaikan piutang refund (1129).
type PurchaseReturnRefund struct {
	ID                     string          `gorm:"primaryKey;size:36"`
	SiteID                 string          `gorm:"column:site_id;size:36;not null;index"`
	PurchaseReturnID       string          `gorm:"column:purchase_return_id;size:36;not null;index"`
	RefundNumber           string          `gorm:"column:refund_number;size:50;not null"`
	RefundDate             time.Time       `gorm:"column:refund_date;type:date;not null"`
	PaymentMethod          string          `gorm:"column:payment_method;size:30;not null"`
	TreasuryCOACode        string          `gorm:"column:treasury_coa_code;size:50;not null"`
	ReferenceNumber        *string         `gorm:"column:reference_number;size:100"`
	Amount                 decimal.Decimal `gorm:"column:amount;type:numeric(18,2);not null"`
	Notes                  *string         `gorm:"column:notes;type:text"`
	Status                 RefundStatus    `gorm:"column:status;size:20;not null;default:'POSTED'"`
	IdempotencyKey         *string         `gorm:"column:idempotency_key;size:120"`
	VoidIdempotencyKey     *string         `gorm:"column:void_idempotency_key;size:120"`
	JournalEntryID         *string         `gorm:"column:journal_entry_id;size:36"`
	ReversalJournalEntryID *string         `gorm:"column:reversal_journal_entry_id;size:36"`
	VoidedAt               *time.Time      `gorm:"column:voided_at;type:timestamptz"`
	VoidedBy               *string         `gorm:"column:voided_by;size:50"`
	VoidReason             *string         `gorm:"column:void_reason;type:text"`
	CreatedAt              time.Time       `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP"`
	CreatedBy              string          `gorm:"column:created_by;size:50;not null;default:'SYSTEM'"`
	UpdatedAt              time.Time       `gorm:"column:updated_at;not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy              string          `gorm:"column:updated_by;size:50;not null;default:'SYSTEM'"`
	DeletedAt              gorm.DeletedAt  `gorm:"column:deleted_at;index"`
}

// TableName mengembalikan nama tabel purchase_return_refunds.
func (PurchaseReturnRefund) TableName() string {
	return "purchase_return_refunds"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (r *PurchaseReturnRefund) BeforeCreate(_ *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.NewV7().String()
	}
	return nil
}
