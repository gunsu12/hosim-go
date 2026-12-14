package requisition

import (
	"errors"
	"time"
	"uuid"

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

var (
	ErrPRNotFound              = errors.New("purchase requisition tidak ditemukan")
	ErrPRItemNotFound          = errors.New("baris item purchase requisition tidak ditemukan")
	ErrPRNotDraft              = errors.New("operasi ini hanya diizinkan pada PR berstatus DRAFT")
	ErrPRInvalidTransition     = errors.New("transisi status purchase requisition tidak diizinkan")
	ErrPREmptyItems            = errors.New("purchase requisition minimal harus memiliki 1 baris item")
	ErrPRReasonRequired        = errors.New("alasan penolakan atau pembatalan wajib diisi")
	ErrPRAlreadyOrdered        = errors.New("PR tidak dapat dibatalkan karena sebagian atau seluruh item sudah dibuatkan PO")
	ErrPRQtyExceeded           = errors.New("kuantitas PO melebihi sisa kuantitas PR yang disetujui")
	ErrPRNotApproved           = errors.New("hanya PR berstatus APPROVED yang dapat dikonversi ke PO")
	ErrPRMakerCheckerViolation = errors.New("pembuat PR tidak diizinkan menyetujui PR miliknya sendiri")
	ErrInvalidPriority         = errors.New("prioritas PR tidak valid (pilihan: NORMAL, URGENT, CITO)")
	ErrInvalidQuantity         = errors.New("kuantitas item harus lebih besar dari nol")
	ErrPRItemMismatch          = errors.New("item atau satuan pada PO tidak sesuai dengan baris PR yang direferensikan")
	ErrInvalidPrice            = errors.New("estimasi harga satuan tidak boleh negatif")
	ErrInvalidDateFormat       = errors.New("format tanggal tidak valid (harus YYYY-MM-DD)")
)

// PurchaseRequisition adalah header dokumen usulan pengadaan internal unit/instalasi.
type PurchaseRequisition struct {
	ID              string         `gorm:"primaryKey;size:36"`
	PRNumber        string         `gorm:"column:pr_number;size:50;not null;uniqueIndex:idx_purchase_requisitions_number,where:deleted_at IS NULL"`
	DepartmentID    string         `gorm:"size:36;not null"`
	TargetStorageID *string        `gorm:"size:36"`
	RequestDate     time.Time      `gorm:"type:date;not null"`
	NeededByDate    *time.Time     `gorm:"type:date"`
	Priority        PRPriority     `gorm:"size:20;not null;default:'NORMAL'"`
	Status          PRStatus       `gorm:"size:20;not null;default:'DRAFT'"`
	Notes           *string        `gorm:"type:text"`
	SubmittedAt     *time.Time     `gorm:"type:timestamptz"`
	SubmittedBy     *string        `gorm:"size:50"`
	ApprovedAt      *time.Time     `gorm:"type:timestamptz"`
	ApprovedBy      *string        `gorm:"size:50"`
	RejectedAt      *time.Time     `gorm:"type:timestamptz"`
	RejectedBy      *string        `gorm:"size:50"`
	RejectionReason *string        `gorm:"type:text"`
	CancelledAt     *time.Time     `gorm:"type:timestamptz"`
	CancelledBy     *string        `gorm:"size:50"`
	CancelReason    *string        `gorm:"type:text"`
	CreatedAt       time.Time      `gorm:"not null;default:CURRENT_TIMESTAMP"`
	CreatedBy       string         `gorm:"size:50;not null;default:'SYSTEM'"`
	UpdatedAt       time.Time      `gorm:"not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy       string         `gorm:"size:50;not null;default:'SYSTEM'"`
	DeletedAt       gorm.DeletedAt `gorm:"index"`
	DeletedBy       *string        `gorm:"size:50"`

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
	PurchaseRequisitionID string          `gorm:"size:36;not null"`
	ItemID                string          `gorm:"size:36;not null"`
	UnitID                string          `gorm:"size:36;not null"`
	UnitName              string          `gorm:"size:50;not null"`
	ConversionFactor      decimal.Decimal `gorm:"type:numeric(15,4);not null"`
	RequestedQty          decimal.Decimal `gorm:"type:numeric(15,4);not null"`
	OrderedQty            decimal.Decimal `gorm:"type:numeric(15,4);not null;default:0"`
	EstimatedUnitPrice    decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
	Notes                 *string         `gorm:"type:text"`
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
