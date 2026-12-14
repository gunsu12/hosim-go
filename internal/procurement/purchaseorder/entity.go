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
)

// PurchaseOrder adalah header dokumen Purchase Order / Surat Pesanan.
type PurchaseOrder struct {
	ID                   string                    `gorm:"primaryKey;size:36"`
	PONumber             string                    `gorm:"column:po_number;size:50;not null;uniqueIndex:idx_purchase_orders_number,where:deleted_at IS NULL"`
	SupplierID           string                    `gorm:"size:36;not null"`
	OrderCategory        procurement.OrderCategory `gorm:"size:30;not null"`
	TargetStorageID      *string                   `gorm:"size:36"`
	OrderDate            time.Time                 `gorm:"type:date;not null"`
	ExpectedDeliveryDate *time.Time                `gorm:"type:date"`
	PaymentTermDays      int                       `gorm:"not null;default:30"`
	IsTaxCapitalized     bool                      `gorm:"not null;default:false"`
	PharmacistName       *string                   `gorm:"size:150"`
	PharmacistSIPA       *string                   `gorm:"column:pharmacist_sipa;size:100"`
	Status               POStatus                  `gorm:"size:30;not null;default:'DRAFT'"`
	Subtotal             decimal.Decimal           `gorm:"type:numeric(18,2);not null;default:0"`
	DiscountAmount       decimal.Decimal           `gorm:"type:numeric(18,2);not null;default:0"`
	TaxAmount            decimal.Decimal           `gorm:"type:numeric(18,2);not null;default:0"`
	TotalAmount          decimal.Decimal           `gorm:"type:numeric(18,2);not null;default:0"`
	SubmittedAt          *time.Time                `gorm:"type:timestamptz"`
	SubmittedBy          *string                   `gorm:"size:50"`
	ApprovedAt           *time.Time                `gorm:"type:timestamptz"`
	ApprovedBy           *string                   `gorm:"size:50"`
	IssuedAt             *time.Time                `gorm:"type:timestamptz"`
	IssuedBy             *string                   `gorm:"size:50"`
	ClosedAt             *time.Time                `gorm:"type:timestamptz"`
	ClosedBy             *string                   `gorm:"size:50"`
	CloseReason          *string                   `gorm:"type:text"`
	CancelledAt          *time.Time                `gorm:"type:timestamptz"`
	CancelledBy          *string                   `gorm:"size:50"`
	CancelReason         *string                   `gorm:"type:text"`
	Notes                *string                   `gorm:"type:text"`
	CreatedAt            time.Time                 `gorm:"not null;default:CURRENT_TIMESTAMP"`
	CreatedBy            string                    `gorm:"size:50;not null;default:'SYSTEM'"`
	UpdatedAt            time.Time                 `gorm:"not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy            string                    `gorm:"size:50;not null;default:'SYSTEM'"`
	DeletedAt            gorm.DeletedAt            `gorm:"index"`
	DeletedBy            *string                   `gorm:"size:50"`

	Items []PurchaseOrderItem `gorm:"foreignKey:PurchaseOrderID;references:ID"`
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
	PurchaseOrderID  string          `gorm:"size:36;not null"`
	PRItemID         *string         `gorm:"column:pr_item_id;size:36"`
	PRNumber         *string         `gorm:"-"`
	ItemID           string          `gorm:"size:36;not null"`
	UnitID           string          `gorm:"size:36;not null"`
	UnitName         string          `gorm:"size:50;not null"`
	ConversionFactor decimal.Decimal `gorm:"type:numeric(15,4);not null"`
	OrderedQty       decimal.Decimal `gorm:"type:numeric(15,4);not null"`
	ReceivedQty      decimal.Decimal `gorm:"type:numeric(15,4);not null;default:0"`
	ReturnedQty      decimal.Decimal `gorm:"type:numeric(15,4);not null;default:0"`
	UnitHNA          decimal.Decimal `gorm:"column:unit_hna;type:numeric(18,2);not null;default:0"`
	UnitPrice        decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
	DiscountPercent  decimal.Decimal `gorm:"type:numeric(5,2);not null;default:0"`
	DiscountAmount   decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
	TaxPercent       decimal.Decimal `gorm:"type:numeric(5,2);not null;default:0"`
	TaxAmount        decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
	LineTotal        decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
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
