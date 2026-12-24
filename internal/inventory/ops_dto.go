package inventory

import (
	"time"

	"github.com/shopspring/decimal"
)

// ==================== Near-Expiry & Karantina Batch ====================

// ListExpiringBatchesParams memuat kriteria filter daftar batch mendekati/sudah kedaluwarsa.
type ListExpiringBatchesParams struct {
	StorageID      string
	Days           int
	IncludeExpired bool
	OnlyActive     bool
	Page           int
	Limit          int
}

// ExpiringBatchResponse merepresentasikan satu batch stok beserta status kedaluwarsanya.
type ExpiringBatchResponse struct {
	BatchID         string          `json:"batch_id"`
	StockBalanceID  string          `json:"stock_balance_id"`
	StorageID       string          `json:"storage_id"`
	ItemID          string          `json:"item_id"`
	BatchNumber     string          `json:"batch_number"`
	ExpiredDate     string          `json:"expired_date"`
	DaysUntilExpiry int             `json:"days_until_expiry"`
	ExpiryStatus    string          `json:"expiry_status"` // EXPIRED | CRITICAL_30D | WARNING_90D | SAFE
	Quantity        decimal.Decimal `json:"quantity"`
	HNA             decimal.Decimal `json:"hna"`
	PurchasePrice   decimal.Decimal `json:"purchase_price"`
	StockValue      decimal.Decimal `json:"stock_value"`
	IsActive        bool            `json:"is_active"`
}

// UpdateBatchStatusRequest mengaktifkan atau mengkarantina sebuah batch stok dengan alasan wajib.
type UpdateBatchStatusRequest struct {
	IsActive bool   `json:"is_active"`
	Reason   string `json:"reason" binding:"required,max=500"`
}

// ==================== Stock Opname, Opening Stock & Expired Write-Off ====================

// ListOpnamesParams memuat filter daftar dokumen stock opname.
type ListOpnamesParams struct {
	StorageID  string
	OpnameType *OpnameType
	Status     *OpnameStatus
	Search     string
	Page       int
	Limit      int
}

// OpnameItemRequest adalah input satu baris item hitung fisik / saldo awal / write-off ED.
type OpnameItemRequest struct {
	ItemID      string          `json:"item_id" binding:"required,max=36"`
	BatchNumber string          `json:"batch_number" binding:"required,max=50"`
	ExpiredDate string          `json:"expired_date" binding:"required,max=10"`
	PhysicalQty decimal.Decimal `json:"physical_qty"`
	UnitHNA     decimal.Decimal `json:"unit_hna"`
	UnitCost    decimal.Decimal `json:"unit_cost"`
	Notes       *string         `json:"notes" binding:"omitempty,max=500"`
}

// CreateOpnameRequest adalah payload pembuatan draf Stock Opname / Opening Stock / Expired Write-Off.
type CreateOpnameRequest struct {
	OpnameType    OpnameType          `json:"opname_type" binding:"omitempty,max=30"`
	StorageID     string              `json:"storage_id" binding:"required,max=36"`
	OpnameDate    string              `json:"opname_date" binding:"required,max=10"`
	ContraCOACode string              `json:"contra_coa_code" binding:"omitempty,max=50"`
	Reason        string              `json:"reason" binding:"required,max=500"`
	Items         []OpnameItemRequest `json:"items" binding:"required,min=1,max=200,dive"`
}

// UpdateOpnameRequest adalah payload revisi draf Stock Opname.
type UpdateOpnameRequest CreateOpnameRequest

// PostOpnameRequest memuat idempotency_key saat posting opname.
type PostOpnameRequest struct {
	IdempotencyKey string `json:"idempotency_key" binding:"required,max=120"`
}

// CancelDocumentRequest memuat alasan pembatalan opsional/wajib.
type CancelDocumentRequest struct {
	Reason string `json:"reason" binding:"omitempty,max=500"`
}

// OpnameItemResponse adalah kontrak JSON baris item opname.
type OpnameItemResponse struct {
	ID              string          `json:"id"`
	ItemID          string          `json:"item_id"`
	BatchNumber     string          `json:"batch_number"`
	ExpiredDate     string          `json:"expired_date"`
	SystemQty       decimal.Decimal `json:"system_qty"`
	PhysicalQty     decimal.Decimal `json:"physical_qty"`
	VarianceQty     decimal.Decimal `json:"variance_qty"`
	UnitHNA         decimal.Decimal `json:"unit_hna"`
	UnitCost        decimal.Decimal `json:"unit_cost"`
	VarianceValue   decimal.Decimal `json:"variance_value"`
	StockBalanceID  *string         `json:"stock_balance_id,omitempty"`
	StockBatchID    *string         `json:"stock_batch_id,omitempty"`
	StockMovementID *string         `json:"stock_movement_id,omitempty"`
	Notes           *string         `json:"notes,omitempty"`
}

// OpnameResponse adalah kontrak JSON dokumen stock opname.
type OpnameResponse struct {
	ID                 string               `json:"id"`
	OpnameNumber       string               `json:"opname_number"`
	OpnameType         OpnameType           `json:"opname_type"`
	StorageID          string               `json:"storage_id"`
	OpnameDate         string               `json:"opname_date"`
	ContraCOACode      string               `json:"contra_coa_code"`
	Reason             string               `json:"reason"`
	TotalVarianceValue decimal.Decimal      `json:"total_variance_value"`
	Status             OpnameStatus         `json:"status"`
	JournalEntryID     *string              `json:"journal_entry_id,omitempty"`
	PostedAt           *time.Time           `json:"posted_at,omitempty"`
	PostedBy           *string              `json:"posted_by,omitempty"`
	CancelledAt        *time.Time           `json:"cancelled_at,omitempty"`
	CancelledBy        *string              `json:"cancelled_by,omitempty"`
	CancelReason       *string              `json:"cancel_reason,omitempty"`
	Items              []OpnameItemResponse `json:"items,omitempty"`
	CreatedAt          time.Time            `json:"created_at"`
	CreatedBy          string               `json:"created_by"`
	UpdatedAt          time.Time            `json:"updated_at"`
	UpdatedBy          string               `json:"updated_by"`
}

func ToOpnameResponse(o *StockOpname) OpnameResponse {
	items := make([]OpnameItemResponse, len(o.Items))
	for i := range o.Items {
		it := &o.Items[i]
		items[i] = OpnameItemResponse{
			ID:              it.ID,
			ItemID:          it.ItemID,
			BatchNumber:     it.BatchNumber,
			ExpiredDate:     it.ExpiredDate.Format("2006-01-02"),
			SystemQty:       it.SystemQty,
			PhysicalQty:     it.PhysicalQty,
			VarianceQty:     it.VarianceQty,
			UnitHNA:         it.UnitHNA,
			UnitCost:        it.UnitCost,
			VarianceValue:   it.VarianceValue,
			StockBalanceID:  it.StockBalanceID,
			StockBatchID:    it.StockBatchID,
			StockMovementID: it.StockMovementID,
			Notes:           it.Notes,
		}
	}
	return OpnameResponse{
		ID:                 o.ID,
		OpnameNumber:       o.OpnameNumber,
		OpnameType:         o.OpnameType,
		StorageID:          o.StorageID,
		OpnameDate:         o.OpnameDate.Format("2006-01-02"),
		ContraCOACode:      o.ContraCOACode,
		Reason:             o.Reason,
		TotalVarianceValue: o.TotalVarianceValue,
		Status:             o.Status,
		JournalEntryID:     o.JournalEntryID,
		PostedAt:           o.PostedAt,
		PostedBy:           o.PostedBy,
		CancelledAt:        o.CancelledAt,
		CancelledBy:        o.CancelledBy,
		CancelReason:       o.CancelReason,
		Items:              items,
		CreatedAt:          o.CreatedAt,
		CreatedBy:          o.CreatedBy,
		UpdatedAt:          o.UpdatedAt,
		UpdatedBy:          o.UpdatedBy,
	}
}

// ==================== Stock Transfer Requests ====================

// ListTransferRequestsParams memuat filter daftar permintaan mutasi depo.
type ListTransferRequestsParams struct {
	FromStorageID string
	ToStorageID   string
	Status        *TransferRequestStatus
	Search        string
	Page          int
	Limit         int
}

// TransferRequestItemInput adalah baris permintaan item mutasi depo.
type TransferRequestItemInput struct {
	ItemID       string          `json:"item_id" binding:"required,max=36"`
	RequestedQty decimal.Decimal `json:"requested_qty" binding:"required"`
	Notes        *string         `json:"notes" binding:"omitempty,max=500"`
}

// CreateTransferRequestPayload adalah payload pembuatan draf permintaan mutasi depo.
type CreateTransferRequestPayload struct {
	FromStorageID string                     `json:"from_storage_id" binding:"required,max=36"`
	ToStorageID   string                     `json:"to_storage_id" binding:"required,max=36"`
	RequestDate   string                     `json:"request_date" binding:"required,max=10"`
	Priority      TransferRequestPriority    `json:"priority" binding:"omitempty,max=20"`
	Notes         *string                    `json:"notes" binding:"omitempty,max=1000"`
	Items         []TransferRequestItemInput `json:"items" binding:"required,min=1,max=200,dive"`
}

// ApproveTransferItemInput memungkinkan approver menyesuaikan kuantitas yang disetujui per baris.
type ApproveTransferItemInput struct {
	ID          string          `json:"id" binding:"required,max=36"`
	ApprovedQty decimal.Decimal `json:"approved_qty"`
}

// ApproveTransferRequestPayload adalah payload opsional saat menyetujui permintaan mutasi.
type ApproveTransferRequestPayload struct {
	Items []ApproveTransferItemInput `json:"items"`
}

// RejectTransferRequestPayload memuat alasan penolakan wajib.
type RejectTransferRequestPayload struct {
	Reason string `json:"reason" binding:"required,max=500"`
}

// FulfillTransferRequestPayload memuat idempotency_key wajib saat memenuhi mutasi.
type FulfillTransferRequestPayload struct {
	IdempotencyKey string `json:"idempotency_key" binding:"required,max=120"`
}

// TransferRequestItemResponse adalah kontrak JSON baris item permintaan mutasi.
type TransferRequestItemResponse struct {
	ID           string          `json:"id"`
	ItemID       string          `json:"item_id"`
	RequestedQty decimal.Decimal `json:"requested_qty"`
	ApprovedQty  decimal.Decimal `json:"approved_qty"`
	FulfilledQty decimal.Decimal `json:"fulfilled_qty"`
	Notes        *string         `json:"notes,omitempty"`
}

// TransferRequestResponse adalah kontrak JSON dokumen permintaan mutasi depo.
type TransferRequestResponse struct {
	ID              string                        `json:"id"`
	RequestNumber   string                        `json:"request_number"`
	FromStorageID   string                        `json:"from_storage_id"`
	ToStorageID     string                        `json:"to_storage_id"`
	RequestDate     string                        `json:"request_date"`
	Priority        TransferRequestPriority       `json:"priority"`
	Status          TransferRequestStatus         `json:"status"`
	Notes           *string                       `json:"notes,omitempty"`
	SubmittedAt     *time.Time                    `json:"submitted_at,omitempty"`
	SubmittedBy     *string                       `json:"submitted_by,omitempty"`
	ApprovedAt      *time.Time                    `json:"approved_at,omitempty"`
	ApprovedBy      *string                       `json:"approved_by,omitempty"`
	FulfilledAt     *time.Time                    `json:"fulfilled_at,omitempty"`
	FulfilledBy     *string                       `json:"fulfilled_by,omitempty"`
	RejectedAt      *time.Time                    `json:"rejected_at,omitempty"`
	RejectedBy      *string                       `json:"rejected_by,omitempty"`
	RejectionReason *string                       `json:"rejection_reason,omitempty"`
	CancelledAt     *time.Time                    `json:"cancelled_at,omitempty"`
	CancelledBy     *string                       `json:"cancelled_by,omitempty"`
	CancelReason    *string                       `json:"cancel_reason,omitempty"`
	Items           []TransferRequestItemResponse `json:"items,omitempty"`
	CreatedAt       time.Time                     `json:"created_at"`
	CreatedBy       string                        `json:"created_by"`
	UpdatedAt       time.Time                     `json:"updated_at"`
	UpdatedBy       string                        `json:"updated_by"`
}

func ToTransferRequestResponse(r *StockTransferRequest) TransferRequestResponse {
	items := make([]TransferRequestItemResponse, len(r.Items))
	for i := range r.Items {
		it := &r.Items[i]
		items[i] = TransferRequestItemResponse{
			ID:           it.ID,
			ItemID:       it.ItemID,
			RequestedQty: it.RequestedQty,
			ApprovedQty:  it.ApprovedQty,
			FulfilledQty: it.FulfilledQty,
			Notes:        it.Notes,
		}
	}
	return TransferRequestResponse{
		ID:              r.ID,
		RequestNumber:   r.RequestNumber,
		FromStorageID:   r.FromStorageID,
		ToStorageID:     r.ToStorageID,
		RequestDate:     r.RequestDate.Format("2006-01-02"),
		Priority:        r.Priority,
		Status:          r.Status,
		Notes:           r.Notes,
		SubmittedAt:     r.SubmittedAt,
		SubmittedBy:     r.SubmittedBy,
		ApprovedAt:      r.ApprovedAt,
		ApprovedBy:      r.ApprovedBy,
		FulfilledAt:     r.FulfilledAt,
		FulfilledBy:     r.FulfilledBy,
		RejectedAt:      r.RejectedAt,
		RejectedBy:      r.RejectedBy,
		RejectionReason: r.RejectionReason,
		CancelledAt:     r.CancelledAt,
		CancelledBy:     r.CancelledBy,
		CancelReason:    r.CancelReason,
		Items:           items,
		CreatedAt:       r.CreatedAt,
		CreatedBy:       r.CreatedBy,
		UpdatedAt:       r.UpdatedAt,
		UpdatedBy:       r.UpdatedBy,
	}
}
