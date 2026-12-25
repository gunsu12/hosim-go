package purchaseorder

import (
	"errors"
	"time"
	"uuid"

	"hosim-go/internal/procurement"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// POStatus merepresentasikan status siklus hidup Purchase Order / Surat Pesanan.
type POStatus string

const (
	POStatusDraft             POStatus = "DRAFT"
	POStatusSubmitted         POStatus = "SUBMITTED"
	POStatusApproved          POStatus = "APPROVED"
	POStatusIssued            POStatus = "ISSUED"
	POStatusPartiallyReceived POStatus = "PARTIALLY_RECEIVED"
	POStatusReceived          POStatus = "RECEIVED"
	POStatusClosed            POStatus = "CLOSED"
	POStatusCancelled         POStatus = "CANCELLED"
)

// IsValid memeriksa apakah status PO valid.
func (s POStatus) IsValid() bool {
	switch s {
	case POStatusDraft, POStatusSubmitted, POStatusApproved, POStatusIssued,
		POStatusPartiallyReceived, POStatusReceived, POStatusClosed, POStatusCancelled:
		return true
	default:
		return false
	}
}

// PurchaseType merepresentasikan jenis pembelian (Rutin, Non-Rutin, atau CITO).
type PurchaseType string

const (
	PurchaseTypeRoutine    PurchaseType = "ROUTINE"
	PurchaseTypeNonRoutine PurchaseType = "NON_ROUTINE"
	PurchaseTypeCito       PurchaseType = "CITO"
)

func (p PurchaseType) IsValid() bool {
	return p == PurchaseTypeRoutine || p == PurchaseTypeNonRoutine || p == PurchaseTypeCito
}

// DeliveryTerm merepresentasikan syarat penyerahan / Franco barang.
type DeliveryTerm string

const (
	DeliveryTermBuyerWarehouse    DeliveryTerm = "BUYER_WAREHOUSE"
	DeliveryTermSupplierWarehouse DeliveryTerm = "SUPPLIER_WAREHOUSE"
	DeliveryTermCIF               DeliveryTerm = "CIF"
	DeliveryTermFOB               DeliveryTerm = "FOB"
)

func (d DeliveryTerm) IsValid() bool {
	return d == DeliveryTermBuyerWarehouse || d == DeliveryTermSupplierWarehouse || d == DeliveryTermCIF || d == DeliveryTermFOB
}

// BudgetCategory merepresentasikan kategori anggaran per baris item PO.
type BudgetCategory string

const (
	BudgetCategoryRoutine    BudgetCategory = "ROUTINE"
	BudgetCategoryNonRoutine BudgetCategory = "NON_ROUTINE"
	BudgetCategoryEmergency  BudgetCategory = "EMERGENCY"
	BudgetCategoryHibah      BudgetCategory = "HIBAH"
)

func (b BudgetCategory) IsValid() bool {
	return b == BudgetCategoryRoutine || b == BudgetCategoryNonRoutine || b == BudgetCategoryEmergency || b == BudgetCategoryHibah
}

// POCloseReasonCode merepresentasikan kode alasan penutupan PO (terutama untuk Close & New).
type POCloseReasonCode string

const (
	POCloseReasonSupplierDelay  POCloseReasonCode = "SUPPLIER_DELAY"
	POCloseReasonOutOfStock     POCloseReasonCode = "OUT_OF_STOCK"
	POCloseReasonPriceChange    POCloseReasonCode = "PRICE_CHANGE"
	POCloseReasonSupplierSwitch POCloseReasonCode = "SUPPLIER_SWITCH"
	POCloseReasonQualityIssue   POCloseReasonCode = "QUALITY_ISSUE"
	POCloseReasonPartialCancel  POCloseReasonCode = "PARTIAL_CANCEL"
	POCloseReasonOther          POCloseReasonCode = "OTHER"
)

func (c POCloseReasonCode) IsValid() bool {
	switch c {
	case POCloseReasonSupplierDelay, POCloseReasonOutOfStock, POCloseReasonPriceChange,
		POCloseReasonSupplierSwitch, POCloseReasonQualityIssue, POCloseReasonPartialCancel, POCloseReasonOther:
		return true
	default:
		return false
	}
}

var (
	ErrPONotFound               = errors.New("purchase order tidak ditemukan")
	ErrPOItemNotFound           = errors.New("baris item purchase order tidak ditemukan")
	ErrPONotDraft               = errors.New("operasi ini hanya diizinkan pada PO berstatus DRAFT")
	ErrPOInvalidTransition      = errors.New("transisi status purchase order tidak diizinkan")
	ErrPOEmptyItems             = errors.New("purchase order minimal harus memiliki 1 baris item")
	ErrPOInvalidCategory        = errors.New("kategori Surat Pesanan (order_category) tidak valid")
	ErrPOSupplierInactive       = errors.New("supplier tidak aktif untuk transaksi PO")
	ErrPOCategoryMismatch       = errors.New("golongan/tipe item tidak sesuai dengan kategori Surat Pesanan")
	ErrPOPharmacistRequired     = errors.New("nama dan nomor SIPA Apoteker Penanggung Jawab wajib diisi untuk SP Narkotika/Psikotropika/Prekursor")
	ErrPOReasonRequired         = errors.New("alasan penutupan, revisi, atau pembatalan wajib diisi")
	ErrPOHasReceipts            = errors.New("PO tidak dapat dibatalkan karena sudah memiliki penerimaan barang")
	ErrPOOverReceive            = errors.New("kuantitas penerimaan melebihi sisa kuantitas yang dipesan pada PO")
	ErrPONotReceivable          = errors.New("PO belum diterbitkan (ISSUED) atau sudah ditutup sehingga tidak dapat menerima barang")
	ErrPOOverReturn             = errors.New("kuantitas retur melebihi kuantitas barang yang telah diterima pada PO")
	ErrPOInvalidPriceOrDiscount = errors.New("harga, diskon, dan pajak tidak boleh negatif atau melebihi batas yang diizinkan")
	ErrPOMakerCheckerViolation  = errors.New("pembuat PO tidak diizinkan menyetujui PO miliknya sendiri")
	ErrInvalidQuantity          = errors.New("kuantitas order harus lebih besar dari nol")
	ErrInvalidDateFormat        = errors.New("format tanggal tidak valid (harus YYYY-MM-DD)")
	ErrPOInvalidAdditionalCost  = errors.New("biaya tambahan PO tidak valid atau nominal negatif")
	ErrPOInvalidPaymentTerms    = errors.New("jadwal termin pembayaran PO tidak valid (minimal 2 termin, total persentase harus tepat 100%, dan data pemicu/tanggal wajib lengkap)")
	ErrPOInvalidEnum            = errors.New("nilai purchase_type, delivery_term, budget_category, atau close_reason_code tidak valid")
)

// PurchaseOrder adalah header dokumen Purchase Order / Surat Pesanan.
type PurchaseOrder struct {
	ID                       string                    `gorm:"primaryKey;size:36"`
	SiteID                   string                    `gorm:"column:site_id;size:36;not null;index"`
	PONumber                 string                    `gorm:"column:po_number;size:50;not null;uniqueIndex:idx_purchase_orders_site_number,where:deleted_at IS NULL"`
	SupplierID               string                    `gorm:"column:supplier_id;size:36;not null"`
	OrderCategory            procurement.OrderCategory `gorm:"column:order_category;size:30;not null"`
	TargetStorageID          *string                   `gorm:"column:target_storage_id;size:36"`
	OrderDate                time.Time                 `gorm:"column:order_date;type:date;not null"`
	ExpiredDate              *time.Time                `gorm:"column:expired_date;type:date"`
	ExpectedDeliveryDate     *time.Time                `gorm:"column:expected_delivery_date;type:date"`
	IsCito                   bool                      `gorm:"column:is_cito;not null;default:false"`
	PurchaseType             PurchaseType              `gorm:"column:purchase_type;size:20;not null;default:'ROUTINE'"`
	ProductLineID            *string                   `gorm:"column:product_line_id;size:36"`
	CostCenterID             *string                   `gorm:"column:cost_center_id;size:36"`
	DeliveryTerm             DeliveryTerm              `gorm:"column:delivery_term;size:30;not null;default:'BUYER_WAREHOUSE'"`
	ReferenceNumber          *string                   `gorm:"column:reference_number;size:100"`
	SecondaryReferenceNumber *string                   `gorm:"column:secondary_reference_number;size:100"`
	PaymentTermDays          int                       `gorm:"column:payment_term_days;not null;default:30"`
	PaymentTermsNote         *string                   `gorm:"column:payment_terms_note;type:text"`
	UseInstallmentTerms      bool                      `gorm:"column:use_installment_terms;not null;default:false"`
	IsTaxCapitalized         bool                      `gorm:"column:is_tax_capitalized;not null;default:false"`
	PharmacistName           *string                   `gorm:"column:pharmacist_name;size:150"`
	PharmacistSIPA           *string                   `gorm:"column:pharmacist_sipa;size:100"`
	Status                   POStatus                  `gorm:"column:status;size:30;not null;default:'DRAFT'"`
	Subtotal                 decimal.Decimal           `gorm:"column:subtotal;type:numeric(18,2);not null;default:0"`
	DiscountAmount           decimal.Decimal           `gorm:"column:discount_amount;type:numeric(18,2);not null;default:0"`
	TaxAmount                decimal.Decimal           `gorm:"column:tax_amount;type:numeric(18,2);not null;default:0"`
	AdditionalCostAmount     decimal.Decimal           `gorm:"column:additional_cost_amount;type:numeric(18,2);not null;default:0"`
	TotalAmount              decimal.Decimal           `gorm:"column:total_amount;type:numeric(18,2);not null;default:0"`
	SubmittedAt              *time.Time                `gorm:"column:submitted_at;type:timestamptz"`
	SubmittedBy              *string                   `gorm:"column:submitted_by;size:50"`
	ApprovedAt               *time.Time                `gorm:"column:approved_at;type:timestamptz"`
	ApprovedBy               *string                   `gorm:"column:approved_by;size:50"`
	IssuedAt                 *time.Time                `gorm:"column:issued_at;type:timestamptz"`
	IssuedBy                 *string                   `gorm:"column:issued_by;size:50"`
	ClosedAt                 *time.Time                `gorm:"column:closed_at;type:timestamptz"`
	ClosedBy                 *string                   `gorm:"column:closed_by;size:50"`
	CloseReason              *string                   `gorm:"column:close_reason;type:text"`
	CloseReasonCode          *POCloseReasonCode        `gorm:"column:close_reason_code;size:50"`
	ReplacedByPOID           *string                   `gorm:"column:replaced_by_po_id;size:36"`
	ReplacesPOID             *string                   `gorm:"column:replaces_po_id;size:36"`
	CancelledAt              *time.Time                `gorm:"column:cancelled_at;type:timestamptz"`
	CancelledBy              *string                   `gorm:"column:cancelled_by;size:50"`
	CancelReason             *string                   `gorm:"column:cancel_reason;type:text"`
	Notes                    *string                   `gorm:"column:notes;type:text"`
	CreatedAt                time.Time                 `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP"`
	CreatedBy                string                    `gorm:"column:created_by;size:50;not null;default:'SYSTEM'"`
	UpdatedAt                time.Time                 `gorm:"column:updated_at;not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy                string                    `gorm:"column:updated_by;size:50;not null;default:'SYSTEM'"`
	DeletedAt                gorm.DeletedAt            `gorm:"column:deleted_at;index"`
	DeletedBy                *string                   `gorm:"column:deleted_by;size:50"`

	Items           []PurchaseOrderItem           `gorm:"foreignKey:PurchaseOrderID;references:ID"`
	AdditionalCosts []PurchaseOrderAdditionalCost `gorm:"foreignKey:PurchaseOrderID;references:ID"`
	PaymentTerms    []PurchaseOrderPaymentTerm    `gorm:"foreignKey:PurchaseOrderID;references:ID"`
}

// TableName mengembalikan nama tabel purchase_orders.
func (PurchaseOrder) TableName() string {
	return "purchase_orders"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (p *PurchaseOrder) BeforeCreate(_ *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.NewV7().String()
	}
	return nil
}

// PurchaseOrderItem adalah baris item pada Purchase Order.
type PurchaseOrderItem struct {
	ID               string          `gorm:"primaryKey;size:36"`
	PurchaseOrderID  string          `gorm:"column:purchase_order_id;size:36;not null"`
	PRItemID         *string         `gorm:"column:pr_item_id;size:36"`
	PRNumber         *string         `gorm:"-"`
	ItemID           string          `gorm:"column:item_id;size:36;not null"`
	UnitID           string          `gorm:"column:unit_id;size:36;not null"`
	UnitName         string          `gorm:"column:unit_name;size:50;not null"`
	ConversionFactor decimal.Decimal `gorm:"column:conversion_factor;type:numeric(15,4);not null"`
	OrderedQty       decimal.Decimal `gorm:"column:ordered_qty;type:numeric(15,4);not null"`
	ReceivedQty      decimal.Decimal `gorm:"column:received_qty;type:numeric(15,4);not null;default:0"`
	ReturnedQty      decimal.Decimal `gorm:"column:returned_qty;type:numeric(15,4);not null;default:0"`
	IsBonus          bool            `gorm:"column:is_bonus;not null;default:false"`
	SupplierItemCode *string         `gorm:"column:supplier_item_code;size:100"`
	BudgetCategory   BudgetCategory  `gorm:"column:budget_category;size:30;not null;default:'ROUTINE'"`
	UnitHNA          decimal.Decimal `gorm:"column:unit_hna;type:numeric(18,2);not null;default:0"`
	UnitPrice        decimal.Decimal `gorm:"column:unit_price;type:numeric(18,2);not null;default:0"`
	DiscountPercent  decimal.Decimal `gorm:"column:discount_percent;type:numeric(5,2);not null;default:0"`
	DiscountAmount   decimal.Decimal `gorm:"column:discount_amount;type:numeric(18,2);not null;default:0"`
	Discount2Percent decimal.Decimal `gorm:"column:discount_2_percent;type:numeric(5,2);not null;default:0"`
	Discount2Amount  decimal.Decimal `gorm:"column:discount_2_amount;type:numeric(18,2);not null;default:0"`
	TaxPercent       decimal.Decimal `gorm:"column:tax_percent;type:numeric(5,2);not null;default:0"`
	TaxAmount        decimal.Decimal `gorm:"column:tax_amount;type:numeric(18,2);not null;default:0"`
	LineTotal        decimal.Decimal `gorm:"column:line_total;type:numeric(18,2);not null;default:0"`
	Specifications   *string         `gorm:"column:specifications;type:text"`
}

// TableName mengembalikan nama tabel purchase_order_items.
func (PurchaseOrderItem) TableName() string {
	return "purchase_order_items"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (i *PurchaseOrderItem) BeforeCreate(_ *gorm.DB) error {
	if i.ID == "" {
		i.ID = uuid.NewV7().String()
	}
	return nil
}

// RemainingQty menghitung sisa kuantitas PO yang belum diterima.
func (i *PurchaseOrderItem) RemainingQty() decimal.Decimal {
	return i.OrderedQty.Sub(i.ReceivedQty)
}

// PurchaseOrderAdditionalCost mencatat komponen biaya tambahan non-item pada PO (ongkir, asuransi, materai, biaya admin).
type PurchaseOrderAdditionalCost struct {
	ID              string          `gorm:"primaryKey;size:36"`
	PurchaseOrderID string          `gorm:"column:purchase_order_id;size:36;not null"`
	CostType        string          `gorm:"column:cost_type;size:50;not null"`
	Description     string          `gorm:"column:description;size:255;not null"`
	Amount          decimal.Decimal `gorm:"column:amount;type:numeric(18,2);not null;default:0"`
	COACode         *string         `gorm:"column:coa_code;size:50"`
	CreatedAt       time.Time       `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP"`
}

// TableName mengembalikan nama tabel purchase_order_additional_costs.
func (PurchaseOrderAdditionalCost) TableName() string {
	return "purchase_order_additional_costs"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (c *PurchaseOrderAdditionalCost) BeforeCreate(_ *gorm.DB) error {
	if c.ID == "" {
		c.ID = uuid.NewV7().String()
	}
	return nil
}

// PaymentTermTrigger merepresentasikan pemicu jatuh tempo untuk setiap termin pembayaran PO.
type PaymentTermTrigger string

const (
	PaymentTermTriggerOnPOIssue    PaymentTermTrigger = "ON_PO_ISSUE"
	PaymentTermTriggerOnDelivery   PaymentTermTrigger = "ON_DELIVERY"
	PaymentTermTriggerAfterInvoice PaymentTermTrigger = "AFTER_INVOICE"
	PaymentTermTriggerFixedDate    PaymentTermTrigger = "FIXED_DATE"
)

// IsValid memeriksa apakah nilai PaymentTermTrigger valid.
func (t PaymentTermTrigger) IsValid() bool {
	switch t {
	case PaymentTermTriggerOnPOIssue,
		PaymentTermTriggerOnDelivery,
		PaymentTermTriggerAfterInvoice,
		PaymentTermTriggerFixedDate:
		return true
	default:
		return false
	}
}

// PurchaseOrderPaymentTerm mencatat jadwal termin/cicilan pembayaran terstruktur pada Purchase Order.
type PurchaseOrderPaymentTerm struct {
	ID              string             `gorm:"primaryKey;size:36"`
	PurchaseOrderID string             `gorm:"column:purchase_order_id;size:36;not null"`
	TermSequence    int                `gorm:"column:term_sequence;not null"`
	TermName        string             `gorm:"column:term_name;size:100;not null"`
	Percentage      decimal.Decimal    `gorm:"column:percentage;type:numeric(5,2);not null"`
	Amount          decimal.Decimal    `gorm:"column:amount;type:numeric(18,2);not null;default:0"`
	DueTrigger      PaymentTermTrigger `gorm:"column:due_trigger;size:30;not null;default:'AFTER_INVOICE'"`
	DueDays         int                `gorm:"column:due_days;not null;default:0"`
	DueDate         *time.Time         `gorm:"column:due_date;type:date"`
	Notes           *string            `gorm:"column:notes;type:text"`
	CreatedAt       time.Time          `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP"`
}

// TableName mengembalikan nama tabel purchase_order_payment_terms.
func (PurchaseOrderPaymentTerm) TableName() string {
	return "purchase_order_payment_terms"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (t *PurchaseOrderPaymentTerm) BeforeCreate(_ *gorm.DB) error {
	if t.ID == "" {
		t.ID = uuid.NewV7().String()
	}
	return nil
}
