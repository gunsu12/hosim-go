package requisition

import (
	"errors"
	"time"
	"uuid"

	"hosim-go/internal/procurement"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// PRStatus merepresentasikan status siklus hidup Purchase Requisition.
type PRStatus string

const (
	PRStatusDraft     PRStatus = "DRAFT"
	PRStatusSubmitted PRStatus = "SUBMITTED"
	PRStatusApproved  PRStatus = "APPROVED"
	PRStatusRejected  PRStatus = "REJECTED"
	PRStatusConverted PRStatus = "CONVERTED"
	PRStatusCancelled PRStatus = "CANCELLED"
)

// IsValid memeriksa apakah status PR valid.
func (s PRStatus) IsValid() bool {
	switch s {
	case PRStatusDraft, PRStatusSubmitted, PRStatusApproved, PRStatusRejected, PRStatusConverted, PRStatusCancelled:
		return true
	default:
		return false
	}
}

// PRPriority merepresentasikan tingkat urgensi usulan pengadaan.
type PRPriority string

const (
	PRPriorityNormal PRPriority = "NORMAL"
	PRPriorityUrgent PRPriority = "URGENT"
	PRPriorityCito   PRPriority = "CITO"
)

// IsValid memeriksa apakah prioritas PR valid.
func (p PRPriority) IsValid() bool {
	switch p {
	case PRPriorityNormal, PRPriorityUrgent, PRPriorityCito:
		return true
	default:
		return false
	}
}

// PRItemStatus merepresentasikan status persetujuan dan realisasi per baris item PR.
type PRItemStatus string

const (
	PRItemStatusPending   PRItemStatus = "PENDING"
	PRItemStatusApproved  PRItemStatus = "APPROVED"
	PRItemStatusRejected  PRItemStatus = "REJECTED"
	PRItemStatusConverted PRItemStatus = "CONVERTED"
	PRItemStatusClosed    PRItemStatus = "CLOSED"
)

// IsValid memeriksa apakah status baris item PR valid.
func (s PRItemStatus) IsValid() bool {
	switch s {
	case PRItemStatusPending, PRItemStatusApproved, PRItemStatusRejected, PRItemStatusConverted, PRItemStatusClosed:
		return true
	default:
		return false
	}
}

var (
	ErrPRNotFound               = errors.New("purchase requisition tidak ditemukan")
	ErrPRItemNotFound           = errors.New("baris item purchase requisition tidak ditemukan")
	ErrPRNotDraft               = errors.New("operasi ini hanya diizinkan pada PR berstatus DRAFT")
	ErrPRInvalidTransition      = errors.New("transisi status purchase requisition tidak diizinkan")
	ErrPREmptyItems             = errors.New("purchase requisition minimal harus memiliki 1 baris item")
	ErrPRReasonRequired         = errors.New("alasan penolakan atau pembatalan wajib diisi")
	ErrPRAlreadyOrdered         = errors.New("PR tidak dapat dibatalkan karena sebagian atau seluruh item sudah dibuatkan PO")
	ErrPRQtyExceeded            = errors.New("kuantitas PO melebihi sisa kuantitas PR yang disetujui")
	ErrPRNotApproved            = errors.New("hanya PR berstatus APPROVED yang dapat dikonversi ke PO")
	ErrPRMakerCheckerViolation  = errors.New("pembuat PR tidak diizinkan menyetujui PR miliknya sendiri")
	ErrInvalidPriority          = errors.New("prioritas PR tidak valid (pilihan: NORMAL, URGENT, CITO)")
	ErrInvalidQuantity          = errors.New("kuantitas item harus lebih besar dari nol")
	ErrPRItemMismatch           = errors.New("item atau satuan pada PO tidak sesuai dengan baris PR yang direferensikan")
	ErrInvalidPrice             = errors.New("estimasi harga satuan tidak boleh negatif")
	ErrInvalidDateFormat        = errors.New("format tanggal tidak valid (harus YYYY-MM-DD)")
	ErrPRItemNotCloseable       = errors.New("baris item PR tidak dapat ditutup karena statusnya bukan APPROVED atau sisa qty sudah nol")
	ErrInvalidApprovalDecisions = errors.New("keputusan persetujuan per baris item PR tidak valid atau alasan penolakan kosong")
	ErrInvalidOrderCategory     = errors.New("kategori pemesanan PR tidak valid")
	ErrInvalidDiscountPercent   = errors.New("persentase diskon item PR harus berada di antara 0 sampai 100")
)

// PurchaseRequisition adalah header dokumen usulan pengadaan internal unit/instalasi.
type PurchaseRequisition struct {
	ID              string                     `gorm:"primaryKey;size:36"`
	SiteID          string                     `gorm:"column:site_id;size:36;not null;index"`
	PRNumber        string                     `gorm:"column:pr_number;size:50;not null;uniqueIndex:idx_purchase_requisitions_site_number,where:deleted_at IS NULL"`
	DepartmentID    string                     `gorm:"column:department_id;size:36;not null"`
	TargetStorageID *string                    `gorm:"column:target_storage_id;size:36"`
	ProductLineID   *string                    `gorm:"column:product_line_id;size:36"`
	OrderCategory   *procurement.OrderCategory `gorm:"column:order_category;size:30"`
	IsCito          bool                       `gorm:"column:is_cito;not null;default:false"`
	RequestDate     time.Time                  `gorm:"column:request_date;type:date;not null"`
	NeededByDate    *time.Time                 `gorm:"column:needed_by_date;type:date"`
	Priority        PRPriority                 `gorm:"column:priority;size:20;not null;default:'NORMAL'"`
	Status          PRStatus                   `gorm:"column:status;size:20;not null;default:'DRAFT'"`
	Notes           *string                    `gorm:"column:notes;type:text"`
	SubmittedAt     *time.Time                 `gorm:"column:submitted_at;type:timestamptz"`
	SubmittedBy     *string                    `gorm:"column:submitted_by;size:50"`
	ApprovedAt      *time.Time                 `gorm:"column:approved_at;type:timestamptz"`
	ApprovedBy      *string                    `gorm:"column:approved_by;size:50"`
	RejectedAt      *time.Time                 `gorm:"column:rejected_at;type:timestamptz"`
	RejectedBy      *string                    `gorm:"column:rejected_by;size:50"`
	RejectionReason *string                    `gorm:"column:rejection_reason;type:text"`
	CancelledAt     *time.Time                 `gorm:"column:cancelled_at;type:timestamptz"`
	CancelledBy     *string                    `gorm:"column:cancelled_by;size:50"`
	CancelReason    *string                    `gorm:"column:cancel_reason;type:text"`
	CreatedAt       time.Time                  `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP"`
	CreatedBy       string                     `gorm:"column:created_by;size:50;not null;default:'SYSTEM'"`
	UpdatedAt       time.Time                  `gorm:"column:updated_at;not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy       string                     `gorm:"column:updated_by;size:50;not null;default:'SYSTEM'"`
	DeletedAt       gorm.DeletedAt             `gorm:"column:deleted_at;index"`
	DeletedBy       *string                    `gorm:"column:deleted_by;size:50"`

	Items []PurchaseRequisitionItem `gorm:"foreignKey:PurchaseRequisitionID;references:ID"`
}

// TableName mengembalikan nama tabel purchase_requisitions.
func (PurchaseRequisition) TableName() string {
	return "purchase_requisitions"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (p *PurchaseRequisition) BeforeCreate(_ *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.NewV7().String()
	}
	return nil
}

// PurchaseRequisitionItem adalah baris rincian item pada Purchase Requisition.
type PurchaseRequisitionItem struct {
	ID                    string          `gorm:"primaryKey;size:36"`
	PurchaseRequisitionID string          `gorm:"column:purchase_requisition_id;size:36;not null"`
	ItemID                string          `gorm:"column:item_id;size:36;not null"`
	UnitID                string          `gorm:"column:unit_id;size:36;not null"`
	UnitName              string          `gorm:"column:unit_name;size:50;not null"`
	ConversionFactor      decimal.Decimal `gorm:"column:conversion_factor;type:numeric(15,4);not null"`
	RequestedQty          decimal.Decimal `gorm:"column:requested_qty;type:numeric(15,4);not null"`
	OrderedQty            decimal.Decimal `gorm:"column:ordered_qty;type:numeric(15,4);not null;default:0"`
	EstimatedUnitPrice    decimal.Decimal `gorm:"column:estimated_unit_price;type:numeric(18,2);not null;default:0"`
	ItemStatus            PRItemStatus    `gorm:"column:item_status;size:20;not null;default:'PENDING'"`
	RejectionReason       *string         `gorm:"column:rejection_reason;type:text"`
	PreferredSupplierID   *string         `gorm:"column:preferred_supplier_id;size:36"`
	Discount1Percent      decimal.Decimal `gorm:"column:discount_1_percent;type:numeric(5,2);not null;default:0"`
	Discount2Percent      decimal.Decimal `gorm:"column:discount_2_percent;type:numeric(5,2);not null;default:0"`
	Specifications        *string         `gorm:"column:specifications;type:text"`
	Notes                 *string         `gorm:"column:notes;type:text"`
}

// TableName mengembalikan nama tabel purchase_requisition_items.
func (PurchaseRequisitionItem) TableName() string {
	return "purchase_requisition_items"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (i *PurchaseRequisitionItem) BeforeCreate(_ *gorm.DB) error {
	if i.ID == "" {
		i.ID = uuid.NewV7().String()
	}
	return nil
}

// RemainingQty menghitung sisa kuantitas PR yang belum dikonversi ke PO.
func (i *PurchaseRequisitionItem) RemainingQty() decimal.Decimal {
	return i.RequestedQty.Sub(i.OrderedQty)
}
