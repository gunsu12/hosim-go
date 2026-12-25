package inventory

import (
	"errors"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// OpnameType menentukan jenis penyesuaian stok.
type OpnameType string

const (
	OpnameTypeStockOpname     OpnameType = "STOCK_OPNAME"
	OpnameTypeOpeningStock    OpnameType = "OPENING_STOCK"
	OpnameTypeExpiredWriteOff OpnameType = "EXPIRED_WRITEOFF"
)

func (t OpnameType) IsValid() bool {
	return t == OpnameTypeStockOpname || t == OpnameTypeOpeningStock || t == OpnameTypeExpiredWriteOff
}

// OpnameStatus menentukan siklus hidup dokumen stock opname.
type OpnameStatus string

const (
	OpnameStatusDraft     OpnameStatus = "DRAFT"
	OpnameStatusPosted    OpnameStatus = "POSTED"
	OpnameStatusCancelled OpnameStatus = "CANCELLED"
)

func (s OpnameStatus) IsValid() bool {
	return s == OpnameStatusDraft || s == OpnameStatusPosted || s == OpnameStatusCancelled
}

// TransferRequestPriority menentukan prioritas permintaan mutasi depo.
type TransferRequestPriority string

const (
	TransferPriorityNormal TransferRequestPriority = "NORMAL"
	TransferPriorityUrgent TransferRequestPriority = "URGENT"
	TransferPriorityCito   TransferRequestPriority = "CITO"
)

func (p TransferRequestPriority) IsValid() bool {
	return p == TransferPriorityNormal || p == TransferPriorityUrgent || p == TransferPriorityCito
}

// TransferRequestStatus menentukan status siklus permintaan mutasi depo.
type TransferRequestStatus string

const (
	TransferRequestStatusDraft     TransferRequestStatus = "DRAFT"
	TransferRequestStatusSubmitted TransferRequestStatus = "SUBMITTED"
	TransferRequestStatusApproved  TransferRequestStatus = "APPROVED"
	TransferRequestStatusFulfilled TransferRequestStatus = "FULFILLED"
	TransferRequestStatusRejected  TransferRequestStatus = "REJECTED"
	TransferRequestStatusCancelled TransferRequestStatus = "CANCELLED"
)

func (s TransferRequestStatus) IsValid() bool {
	switch s {
	case TransferRequestStatusDraft,
		TransferRequestStatusSubmitted,
		TransferRequestStatusApproved,
		TransferRequestStatusFulfilled,
		TransferRequestStatusRejected,
		TransferRequestStatusCancelled:
		return true
	default:
		return false
	}
}

// Sentinel errors tambahan untuk Inventory Ops (Opname, Expiry, Transfer Request).
var (
	ErrAccountNotPostable              = errors.New("akun COA tidak ditemukan, non-aktif, atau bukan postable")
	ErrInvalidAccountType              = errors.New("tipe akun COA tidak sesuai untuk jenis penyesuaian stok")
	ErrStorageNotAllowed               = errors.New("lokasi gudang tidak valid atau bertipe virtual")
	ErrOpnameNotFound                  = errors.New("dokumen stock opname tidak ditemukan")
	ErrOpnameInvalidTransition         = errors.New("transisi status dokumen stock opname tidak diizinkan")
	ErrOpnameEmptyItems                = errors.New("dokumen stock opname minimal harus memiliki 1 baris item")
	ErrOpnameReasonRequired            = errors.New("alasan/keterangan penyesuaian stok wajib diisi")
	ErrOpnameInvalidType               = errors.New("jenis opname tidak valid (STOCK_OPNAME, OPENING_STOCK, atau EXPIRED_WRITEOFF)")
	ErrOpnameInvalidVariance           = errors.New("selisih kuantitas tidak sesuai aturan jenis opname")
	ErrOpnameBelowReserved             = errors.New("stok fisik hasil penyesuaian tidak boleh lebih kecil dari stok yang sedang dibooking")
	ErrOpnameItemNotStockable          = errors.New("hanya item bertipe MEDICATION atau GENERAL yang dapat di-opname")
	ErrOpnameProductLineCOAMissing     = errors.New("pemetaan akun COA persediaan pada product line item belum lengkap")
	ErrInvalidDateFormat               = errors.New("format tanggal tidak valid (harus YYYY-MM-DD)")
	ErrIdempotencyRequired             = errors.New("idempotency_key wajib diisi")
	ErrReasonRequired                  = errors.New("alasan wajib diisi")
	ErrTransferRequestNotFound         = errors.New("permintaan mutasi depo tidak ditemukan")
	ErrTransferRequestInvalidState     = errors.New("transisi status permintaan mutasi depo tidak diizinkan")
	ErrTransferRequestEmptyItems       = errors.New("permintaan mutasi depo minimal harus memiliki 1 baris item")
	ErrTransferRequestSameStorage      = errors.New("lokasi asal dan tujuan permintaan mutasi tidak boleh sama")
	ErrTransferRequestMakerChecker     = errors.New("pembuat atau pengaju permintaan mutasi tidak dapat menyetujui permintaannya sendiri")
	ErrTransferRequestInvalidApproveQt = errors.New("kuantitas persetujuan tidak valid")
)

// StockOpname merepresentasikan header dokumen stock opname, saldo awal stok, atau penghapusan ED.
type StockOpname struct {
	ID                 string          `gorm:"primaryKey;size:36"`
	SiteID             string          `gorm:"column:site_id;size:36;not null;index"`
	OpnameNumber       string          `gorm:"column:opname_number;size:50;not null"`
	OpnameType         OpnameType      `gorm:"column:opname_type;size:30;not null;default:'STOCK_OPNAME'"`
	StorageID          string          `gorm:"column:storage_id;size:36;not null"`
	OpnameDate         time.Time       `gorm:"column:opname_date;type:date;not null"`
	ContraCOACode      string          `gorm:"column:contra_coa_code;size:50;not null"`
	Reason             string          `gorm:"column:reason;type:text;not null"`
	TotalVarianceValue decimal.Decimal `gorm:"column:total_variance_value;type:numeric(18,2);not null;default:0"`
	Status             OpnameStatus    `gorm:"column:status;size:20;not null;default:'DRAFT'"`
	IdempotencyKey     *string         `gorm:"column:idempotency_key;size:120"`
	JournalEntryID     *string         `gorm:"column:journal_entry_id;size:36"`
	PostedAt           *time.Time      `gorm:"column:posted_at;type:timestamptz"`
	PostedBy           *string         `gorm:"column:posted_by;size:50"`
	CancelledAt        *time.Time      `gorm:"column:cancelled_at;type:timestamptz"`
	CancelledBy        *string         `gorm:"column:cancelled_by;size:50"`
	CancelReason       *string         `gorm:"column:cancel_reason;type:text"`
	CreatedAt          time.Time       `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP"`
	CreatedBy          string          `gorm:"column:created_by;size:50;not null;default:'SYSTEM'"`
	UpdatedAt          time.Time       `gorm:"column:updated_at;not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy          string          `gorm:"column:updated_by;size:50;not null;default:'SYSTEM'"`
	DeletedAt          gorm.DeletedAt  `gorm:"column:deleted_at;index"`
	DeletedBy          *string         `gorm:"column:deleted_by;size:50"`

	Items []StockOpnameItem `gorm:"foreignKey:StockOpnameID;references:ID"`
}

func (StockOpname) TableName() string { return "stock_opnames" }

func (o *StockOpname) BeforeCreate(_ *gorm.DB) error {
	if o.ID == "" {
		o.ID = uuid.NewV7().String()
	}
	return nil
}

// StockOpnameItem merepresentasikan rincian hitung fisik per item dan batch pada stock opname.
type StockOpnameItem struct {
	ID              string          `gorm:"primaryKey;size:36"`
	StockOpnameID   string          `gorm:"column:stock_opname_id;size:36;not null;index"`
	ItemID          string          `gorm:"column:item_id;size:36;not null"`
	BatchNumber     string          `gorm:"column:batch_number;size:50;not null"`
	ExpiredDate     time.Time       `gorm:"column:expired_date;type:date;not null"`
	SystemQty       decimal.Decimal `gorm:"column:system_qty;type:numeric(15,4);not null;default:0"`
	PhysicalQty     decimal.Decimal `gorm:"column:physical_qty;type:numeric(15,4);not null;default:0"`
	VarianceQty     decimal.Decimal `gorm:"column:variance_qty;type:numeric(15,4);not null;default:0"`
	UnitHNA         decimal.Decimal `gorm:"column:unit_hna;type:numeric(18,2);not null;default:0"`
	UnitCost        decimal.Decimal `gorm:"column:unit_cost;type:numeric(18,4);not null;default:0"`
	VarianceValue   decimal.Decimal `gorm:"column:variance_value;type:numeric(18,2);not null;default:0"`
	StockBalanceID  *string         `gorm:"column:stock_balance_id;size:36"`
	StockBatchID    *string         `gorm:"column:stock_batch_id;size:36"`
	StockMovementID *string         `gorm:"column:stock_movement_id;size:36"`
	Notes           *string         `gorm:"column:notes;type:text"`
}

func (StockOpnameItem) TableName() string { return "stock_opname_items" }

func (i *StockOpnameItem) BeforeCreate(_ *gorm.DB) error {
	if i.ID == "" {
		i.ID = uuid.NewV7().String()
	}
	return nil
}

// StockTransferRequest merepresentasikan permintaan mutasi stok dari depo ke gudang sentral.
type StockTransferRequest struct {
	ID              string                  `gorm:"primaryKey;size:36"`
	SiteID          string                  `gorm:"column:site_id;size:36;not null;index"`
	RequestNumber   string                  `gorm:"column:request_number;size:50;not null"`
	FromStorageID   string                  `gorm:"column:from_storage_id;size:36;not null"`
	ToStorageID     string                  `gorm:"column:to_storage_id;size:36;not null"`
	RequestDate     time.Time               `gorm:"column:request_date;type:date;not null"`
	Priority        TransferRequestPriority `gorm:"column:priority;size:20;not null;default:'NORMAL'"`
	Status          TransferRequestStatus   `gorm:"column:status;size:20;not null;default:'DRAFT'"`
	Notes           *string                 `gorm:"column:notes;type:text"`
	IdempotencyKey  *string                 `gorm:"column:idempotency_key;size:120"`
	SubmittedAt     *time.Time              `gorm:"column:submitted_at;type:timestamptz"`
	SubmittedBy     *string                 `gorm:"column:submitted_by;size:50"`
	ApprovedAt      *time.Time              `gorm:"column:approved_at;type:timestamptz"`
	ApprovedBy      *string                 `gorm:"column:approved_by;size:50"`
	FulfilledAt     *time.Time              `gorm:"column:fulfilled_at;type:timestamptz"`
	FulfilledBy     *string                 `gorm:"column:fulfilled_by;size:50"`
	RejectedAt      *time.Time              `gorm:"column:rejected_at;type:timestamptz"`
	RejectedBy      *string                 `gorm:"column:rejected_by;size:50"`
	RejectionReason *string                 `gorm:"column:rejection_reason;type:text"`
	CancelledAt     *time.Time              `gorm:"column:cancelled_at;type:timestamptz"`
	CancelledBy     *string                 `gorm:"column:cancelled_by;size:50"`
	CancelReason    *string                 `gorm:"column:cancel_reason;type:text"`
	CreatedAt       time.Time               `gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP"`
	CreatedBy       string                  `gorm:"column:created_by;size:50;not null;default:'SYSTEM'"`
	UpdatedAt       time.Time               `gorm:"column:updated_at;not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy       string                  `gorm:"column:updated_by;size:50;not null;default:'SYSTEM'"`
	DeletedAt       gorm.DeletedAt          `gorm:"column:deleted_at;index"`
	DeletedBy       *string                 `gorm:"column:deleted_by;size:50"`

	Items []StockTransferRequestItem `gorm:"foreignKey:TransferRequestID;references:ID"`
}

func (StockTransferRequest) TableName() string { return "stock_transfer_requests" }

func (r *StockTransferRequest) BeforeCreate(_ *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.NewV7().String()
	}
	return nil
}

// StockTransferRequestItem adalah baris item yang diminta pada stock_transfer_requests.
type StockTransferRequestItem struct {
	ID                string          `gorm:"primaryKey;size:36"`
	TransferRequestID string          `gorm:"column:transfer_request_id;size:36;not null;index"`
	ItemID            string          `gorm:"column:item_id;size:36;not null"`
	RequestedQty      decimal.Decimal `gorm:"column:requested_qty;type:numeric(15,4);not null"`
	ApprovedQty       decimal.Decimal `gorm:"column:approved_qty;type:numeric(15,4);not null;default:0"`
	FulfilledQty      decimal.Decimal `gorm:"column:fulfilled_qty;type:numeric(15,4);not null;default:0"`
	Notes             *string         `gorm:"column:notes;type:text"`
}

func (StockTransferRequestItem) TableName() string { return "stock_transfer_request_items" }

func (i *StockTransferRequestItem) BeforeCreate(_ *gorm.DB) error {
	if i.ID == "" {
		i.ID = uuid.NewV7().String()
	}
	return nil
}
