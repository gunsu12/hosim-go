package inventory

import (
	"errors"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// DistributionRequestStatus menentukan siklus hidup permintaan distribusi dari unit/depo ke gudang.
type DistributionRequestStatus string

const (
	DistributionRequestStatusOpen      DistributionRequestStatus = "OPEN"
	DistributionRequestStatusProposed  DistributionRequestStatus = "PROPOSED"
	DistributionRequestStatusProcessed DistributionRequestStatus = "PROCESSED"
	DistributionRequestStatusClosed    DistributionRequestStatus = "CLOSED"
	DistributionRequestStatusRejected  DistributionRequestStatus = "REJECTED"
	DistributionRequestStatusCancelled DistributionRequestStatus = "CANCELLED"
)

func (s DistributionRequestStatus) IsValid() bool {
	switch s {
	case DistributionRequestStatusOpen,
		DistributionRequestStatusProposed,
		DistributionRequestStatusProcessed,
		DistributionRequestStatusClosed,
		DistributionRequestStatusRejected,
		DistributionRequestStatusCancelled:
		return true
	default:
		return false
	}
}

// DistributionStatus menentukan siklus hidup dokumen distribusi gudang (SBBK) melalui lokasi virtual transit.
type DistributionStatus string

const (
	DistributionStatusOpen      DistributionStatus = "OPEN"
	DistributionStatusApproved  DistributionStatus = "APPROVED"
	DistributionStatusDelivered DistributionStatus = "DELIVERED"
	DistributionStatusConfirmed DistributionStatus = "CONFIRMED"
	DistributionStatusRejected  DistributionStatus = "REJECTED"
	DistributionStatusCancelled DistributionStatus = "CANCELLED"
)

func (s DistributionStatus) IsValid() bool {
	switch s {
	case DistributionStatusOpen,
		DistributionStatusApproved,
		DistributionStatusDelivered,
		DistributionStatusConfirmed,
		DistributionStatusRejected,
		DistributionStatusCancelled:
		return true
	default:
		return false
	}
}

// Sentinel errors untuk domain permintaan & distribusi stok dengan lokasi virtual transit.
var (
	ErrVirtualStorageNotFound              = errors.New("lokasi virtual transit distribusi belum tersedia di master storages")
	ErrDistributionRequestNotFound         = errors.New("permintaan distribusi tidak ditemukan")
	ErrDistributionRequestInvalidState     = errors.New("transisi status permintaan distribusi tidak diizinkan")
	ErrDistributionRequestEmptyItems       = errors.New("permintaan distribusi minimal harus memiliki 1 baris item")
	ErrDistributionRequestDuplicateItem    = errors.New("item duplikat tidak diperbolehkan dalam satu permintaan distribusi")
	ErrDistributionRequestSameStorage      = errors.New("lokasi asal dan tujuan permintaan distribusi tidak boleh sama")
	ErrDistributionRequestCannotClose      = errors.New("permintaan distribusi hanya dapat ditutup jika sudah pernah ada pengiriman")
	ErrDistributionNotFound                = errors.New("dokumen distribusi tidak ditemukan")
	ErrDistributionInvalidState            = errors.New("transisi status dokumen distribusi tidak diizinkan")
	ErrDistributionEmptyItems              = errors.New("dokumen distribusi minimal harus memiliki 1 baris item")
	ErrDistributionSameStorage             = errors.New("lokasi asal dan tujuan distribusi tidak boleh sama")
	ErrDistributionDuplicateBatch          = errors.New("kombinasi item, batch, dan tanggal kedaluwarsa tidak boleh duplikat dalam satu distribusi")
	ErrDistributionItemNotInRequest        = errors.New("item distribusi tidak terdapat pada permintaan distribusi terkait")
	ErrDistributionQtyExceedsRequest       = errors.New("kuantitas distribusi melebihi sisa kuantitas permintaan distribusi")
	ErrDistributionInvalidReceiveQty       = errors.New("kuantitas konfirmasi penerimaan tidak valid")
	ErrDistributionDiscrepancyReasonReq    = errors.New("catatan/alasan selisih wajib diisi bila kuantitas diterima kurang dari kuantitas dikirim")
	ErrDistributionMakerChecker            = errors.New("pembuat dokumen distribusi tidak dapat menyetujui dokumennya sendiri")
	ErrDistributionReceiverSameAsDeliverer = errors.New("petugas pengirim distribusi tidak dapat mengonfirmasi atau menolak penerimaannya sendiri")
)

// DistributionRequest merepresentasikan permintaan distribusi stok dari unit/depo tujuan ke gudang asal.
type DistributionRequest struct {
	ID              string                    `gorm:"primaryKey;size:36"`
	SiteID          string                    `gorm:"column:site_id;size:36;not null;index"`
	RequestNumber   string                    `gorm:"column:request_number;size:50;not null"`
	FromStorageID   string                    `gorm:"column:from_storage_id;size:36;not null"`
	ToStorageID     string                    `gorm:"column:to_storage_id;size:36;not null"`
	RequestDate     time.Time                 `gorm:"column:request_date;type:date;not null"`
	Priority        TransferRequestPriority   `gorm:"column:priority;size:20;not null;default:'NORMAL'"`
	Status          DistributionRequestStatus `gorm:"column:status;size:20;not null;default:'OPEN'"`
	Notes           *string                   `gorm:"column:notes;type:text"`
	ProposedAt      *time.Time                `gorm:"column:proposed_at;type:timestamptz"`
	ProposedBy      *string                   `gorm:"column:proposed_by;size:50"`
	ProcessedAt     *time.Time                `gorm:"column:processed_at;type:timestamptz"`
	ProcessedBy     *string                   `gorm:"column:processed_by;size:50"`
	ClosedAt        *time.Time                `gorm:"column:closed_at;type:timestamptz"`
	ClosedBy        *string                   `gorm:"column:closed_by;size:50"`
	CloseReason     *string                   `gorm:"column:close_reason;type:text"`
	RejectedAt      *time.Time                `gorm:"column:rejected_at;type:timestamptz"`
	RejectedBy      *string                   `gorm:"column:rejected_by;size:50"`
	RejectionReason *string                   `gorm:"column:rejection_reason;type:text"`
	CancelledAt     *time.Time                `gorm:"column:cancelled_at;type:timestamptz"`
	CancelledBy     *string                   `gorm:"column:cancelled_by;size:50"`
	CancelReason    *string                   `gorm:"column:cancel_reason;type:text"`
	CreatedAt       time.Time                 `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP"`
	CreatedBy       string                    `gorm:"column:created_by;size:50;not null;default:'SYSTEM'"`
	UpdatedAt       time.Time                 `gorm:"column:updated_at;not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy       string                    `gorm:"column:updated_by;size:50;not null;default:'SYSTEM'"`
	DeletedAt       gorm.DeletedAt            `gorm:"column:deleted_at;index"`
	DeletedBy       *string                   `gorm:"column:deleted_by;size:50"`

	Items         []DistributionRequestItem `gorm:"foreignKey:DistributionRequestID;references:ID"`
	Distributions []StockDistribution       `gorm:"foreignKey:DistributionRequestID;references:ID"`
}

func (DistributionRequest) TableName() string { return "distribution_requests" }

func (r *DistributionRequest) BeforeCreate(_ *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.NewV7().String()
	}
	return nil
}

// DistributionRequestItem merepresentasikan baris item pada permintaan distribusi stok.
type DistributionRequestItem struct {
	ID                    string          `gorm:"primaryKey;size:36"`
	DistributionRequestID string          `gorm:"column:distribution_request_id;size:36;not null;index"`
	ItemID                string          `gorm:"column:item_id;size:36;not null"`
	RequestedQty          decimal.Decimal `gorm:"column:requested_qty;type:numeric(15,4);not null"`
	DeliveredQty          decimal.Decimal `gorm:"column:delivered_qty;type:numeric(15,4);not null;default:0"`
	ConfirmedQty          decimal.Decimal `gorm:"column:confirmed_qty;type:numeric(15,4);not null;default:0"`
	Notes                 *string         `gorm:"column:notes;type:text"`
}

func (DistributionRequestItem) TableName() string { return "distribution_request_items" }

func (i *DistributionRequestItem) BeforeCreate(_ *gorm.DB) error {
	if i.ID == "" {
		i.ID = uuid.NewV7().String()
	}
	return nil
}

// StockDistribution merepresentasikan dokumen distribusi/pengiriman stok (SBBK) melalui lokasi virtual transit.
type StockDistribution struct {
	ID                    string             `gorm:"primaryKey;size:36"`
	SiteID                string             `gorm:"column:site_id;size:36;not null;index"`
	DistributionNumber    string             `gorm:"column:distribution_number;size:50;not null"`
	DistributionRequestID *string            `gorm:"column:distribution_request_id;size:36"`
	FromStorageID         string             `gorm:"column:from_storage_id;size:36;not null"`
	VirtualStorageID      string             `gorm:"column:virtual_storage_id;size:36;not null"`
	ToStorageID           string             `gorm:"column:to_storage_id;size:36;not null"`
	DistributionDate      time.Time          `gorm:"column:distribution_date;type:date;not null"`
	Status                DistributionStatus `gorm:"column:status;size:20;not null;default:'OPEN'"`
	HasDiscrepancy        bool               `gorm:"column:has_discrepancy;not null;default:false"`
	Notes                 *string            `gorm:"column:notes;type:text"`
	DeliverIdempotencyKey *string            `gorm:"column:deliver_idempotency_key;size:120"`
	ConfirmIdempotencyKey *string            `gorm:"column:confirm_idempotency_key;size:120"`
	ApprovedAt            *time.Time         `gorm:"column:approved_at;type:timestamptz"`
	ApprovedBy            *string            `gorm:"column:approved_by;size:50"`
	DeliveredAt           *time.Time         `gorm:"column:delivered_at;type:timestamptz"`
	DeliveredBy           *string            `gorm:"column:delivered_by;size:50"`
	ConfirmedAt           *time.Time         `gorm:"column:confirmed_at;type:timestamptz"`
	ConfirmedBy           *string            `gorm:"column:confirmed_by;size:50"`
	ConfirmationNotes     *string            `gorm:"column:confirmation_notes;type:text"`
	RejectedAt            *time.Time         `gorm:"column:rejected_at;type:timestamptz"`
	RejectedBy            *string            `gorm:"column:rejected_by;size:50"`
	RejectionReason       *string            `gorm:"column:rejection_reason;type:text"`
	CancelledAt           *time.Time         `gorm:"column:cancelled_at;type:timestamptz"`
	CancelledBy           *string            `gorm:"column:cancelled_by;size:50"`
	CancelReason          *string            `gorm:"column:cancel_reason;type:text"`
	CreatedAt             time.Time          `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP"`
	CreatedBy             string             `gorm:"column:created_by;size:50;not null;default:'SYSTEM'"`
	UpdatedAt             time.Time          `gorm:"column:updated_at;not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy             string             `gorm:"column:updated_by;size:50;not null;default:'SYSTEM'"`
	DeletedAt             gorm.DeletedAt     `gorm:"column:deleted_at;index"`
	DeletedBy             *string            `gorm:"column:deleted_by;size:50"`

	Items []StockDistributionItem `gorm:"foreignKey:DistributionID;references:ID"`
}

func (StockDistribution) TableName() string { return "stock_distributions" }

func (d *StockDistribution) BeforeCreate(_ *gorm.DB) error {
	if d.ID == "" {
		d.ID = uuid.NewV7().String()
	}
	return nil
}

// StockDistributionItem merepresentasikan rincian batch fisik yang dikirim, diterima, atau dikembalikan.
type StockDistributionItem struct {
	ID                 string          `gorm:"primaryKey;size:36"`
	DistributionID     string          `gorm:"column:distribution_id;size:36;not null;index"`
	ItemID             string          `gorm:"column:item_id;size:36;not null"`
	BatchNumber        string          `gorm:"column:batch_number;size:50;not null"`
	ExpiredDate        time.Time       `gorm:"column:expired_date;type:date;not null"`
	DispatchedQty      decimal.Decimal `gorm:"column:dispatched_qty;type:numeric(15,4);not null"`
	ReceivedQty        decimal.Decimal `gorm:"column:received_qty;type:numeric(15,4);not null;default:0"`
	ReturnedQty        decimal.Decimal `gorm:"column:returned_qty;type:numeric(15,4);not null;default:0"`
	UnitHNA            decimal.Decimal `gorm:"column:unit_hna;type:numeric(18,2);not null;default:0"`
	UnitCost           decimal.Decimal `gorm:"column:unit_cost;type:numeric(18,4);not null;default:0"`
	SourceBatchID      *string         `gorm:"column:source_batch_id;size:36"`
	VirtualBatchID     *string         `gorm:"column:virtual_batch_id;size:36"`
	DestinationBatchID *string         `gorm:"column:destination_batch_id;size:36"`
	Notes              *string         `gorm:"column:notes;type:text"`
	ReceiptNotes       *string         `gorm:"column:receipt_notes;type:text"`
}

func (StockDistributionItem) TableName() string { return "stock_distribution_items" }

func (i *StockDistributionItem) BeforeCreate(_ *gorm.DB) error {
	if i.ID == "" {
		i.ID = uuid.NewV7().String()
	}
	return nil
}
