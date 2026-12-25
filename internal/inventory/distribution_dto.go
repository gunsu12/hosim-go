package inventory

import (
	"time"

	"github.com/shopspring/decimal"
)

// ==================== Distribution Requests ====================

// ListDistributionRequestsParams memuat filter dan paginasi permintaan distribusi stok.
type ListDistributionRequestsParams struct {
	FromStorageID string
	ToStorageID   string
	Status        *DistributionRequestStatus
	Priority      *TransferRequestPriority
	Search        string
	Page          int
	Limit         int
}

// DistributionRequestItemInput adalah baris input item pada permintaan distribusi.
type DistributionRequestItemInput struct {
	ItemID       string          `json:"item_id" binding:"required,max=36"`
	RequestedQty decimal.Decimal `json:"requested_qty" binding:"required"`
	Notes        *string         `json:"notes" binding:"omitempty,max=500"`
}

// CreateDistributionRequestPayload adalah payload pembuatan draf permintaan distribusi (OPEN).
type CreateDistributionRequestPayload struct {
	FromStorageID string                         `json:"from_storage_id" binding:"required,max=36"`
	ToStorageID   string                         `json:"to_storage_id" binding:"required,max=36"`
	RequestDate   string                         `json:"request_date" binding:"required,max=10"`
	Priority      TransferRequestPriority        `json:"priority" binding:"omitempty,max=20"`
	Notes         *string                        `json:"notes" binding:"omitempty,max=1000"`
	Items         []DistributionRequestItemInput `json:"items" binding:"required,min=1,max=200,dive"`
}

// UpdateDistributionRequestPayload adalah payload revisi draf permintaan distribusi (OPEN).
type UpdateDistributionRequestPayload CreateDistributionRequestPayload

// CloseDistributionRequestPayload memuat alasan penutupan opsional permintaan distribusi.
type CloseDistributionRequestPayload struct {
	Reason string `json:"reason" binding:"omitempty,max=500"`
}

// DistributionRequestItemResponse adalah kontrak JSON baris item permintaan distribusi.
type DistributionRequestItemResponse struct {
	ID           string          `json:"id"`
	ItemID       string          `json:"item_id"`
	RequestedQty decimal.Decimal `json:"requested_qty"`
	DeliveredQty decimal.Decimal `json:"delivered_qty"`
	ConfirmedQty decimal.Decimal `json:"confirmed_qty"`
	RemainingQty decimal.Decimal `json:"remaining_qty"`
	Notes        *string         `json:"notes,omitempty"`
}

// DistributionRequestSummaryRef adalah ringkasan dokumen distribusi yang terkait ke satu permintaan.
type DistributionRequestSummaryRef struct {
	ID                 string             `json:"id"`
	DistributionNumber string             `json:"distribution_number"`
	DistributionDate   string             `json:"distribution_date"`
	Status             DistributionStatus `json:"status"`
	HasDiscrepancy     bool               `json:"has_discrepancy"`
}

// DistributionRequestResponse adalah kontrak JSON dokumen permintaan distribusi.
type DistributionRequestResponse struct {
	ID              string                            `json:"id"`
	RequestNumber   string                            `json:"request_number"`
	FromStorageID   string                            `json:"from_storage_id"`
	ToStorageID     string                            `json:"to_storage_id"`
	RequestDate     string                            `json:"request_date"`
	Priority        TransferRequestPriority           `json:"priority"`
	Status          DistributionRequestStatus         `json:"status"`
	Notes           *string                           `json:"notes,omitempty"`
	ProposedAt      *time.Time                        `json:"proposed_at,omitempty"`
	ProposedBy      *string                           `json:"proposed_by,omitempty"`
	ProcessedAt     *time.Time                        `json:"processed_at,omitempty"`
	ProcessedBy     *string                           `json:"processed_by,omitempty"`
	ClosedAt        *time.Time                        `json:"closed_at,omitempty"`
	ClosedBy        *string                           `json:"closed_by,omitempty"`
	CloseReason     *string                           `json:"close_reason,omitempty"`
	RejectedAt      *time.Time                        `json:"rejected_at,omitempty"`
	RejectedBy      *string                           `json:"rejected_by,omitempty"`
	RejectionReason *string                           `json:"rejection_reason,omitempty"`
	CancelledAt     *time.Time                        `json:"cancelled_at,omitempty"`
	CancelledBy     *string                           `json:"cancelled_by,omitempty"`
	CancelReason    *string                           `json:"cancel_reason,omitempty"`
	Items           []DistributionRequestItemResponse `json:"items,omitempty"`
	Distributions   []DistributionRequestSummaryRef   `json:"distributions,omitempty"`
	CreatedAt       time.Time                         `json:"created_at"`
	CreatedBy       string                            `json:"created_by"`
	UpdatedAt       time.Time                         `json:"updated_at"`
	UpdatedBy       string                            `json:"updated_by"`
}

// ToDistributionRequestResponse memetakan DistributionRequest ke DTO response JSON.
func ToDistributionRequestResponse(r *DistributionRequest) DistributionRequestResponse {
	items := make([]DistributionRequestItemResponse, len(r.Items))
	for i := range r.Items {
		it := &r.Items[i]
		rem := it.RequestedQty.Sub(it.DeliveredQty)
		if rem.IsNegative() {
			rem = decimal.Zero
		}
		items[i] = DistributionRequestItemResponse{
			ID:           it.ID,
			ItemID:       it.ItemID,
			RequestedQty: it.RequestedQty,
			DeliveredQty: it.DeliveredQty,
			ConfirmedQty: it.ConfirmedQty,
			RemainingQty: rem,
			Notes:        it.Notes,
		}
	}
	dists := make([]DistributionRequestSummaryRef, len(r.Distributions))
	for i := range r.Distributions {
		d := &r.Distributions[i]
		dists[i] = DistributionRequestSummaryRef{
			ID:                 d.ID,
			DistributionNumber: d.DistributionNumber,
			DistributionDate:   d.DistributionDate.Format("2006-01-02"),
			Status:             d.Status,
			HasDiscrepancy:     d.HasDiscrepancy,
		}
	}
	return DistributionRequestResponse{
		ID:              r.ID,
		RequestNumber:   r.RequestNumber,
		FromStorageID:   r.FromStorageID,
		ToStorageID:     r.ToStorageID,
		RequestDate:     r.RequestDate.Format("2006-01-02"),
		Priority:        r.Priority,
		Status:          r.Status,
		Notes:           r.Notes,
		ProposedAt:      r.ProposedAt,
		ProposedBy:      r.ProposedBy,
		ProcessedAt:     r.ProcessedAt,
		ProcessedBy:     r.ProcessedBy,
		ClosedAt:        r.ClosedAt,
		ClosedBy:        r.ClosedBy,
		CloseReason:     r.CloseReason,
		RejectedAt:      r.RejectedAt,
		RejectedBy:      r.RejectedBy,
		RejectionReason: r.RejectionReason,
		CancelledAt:     r.CancelledAt,
		CancelledBy:     r.CancelledBy,
		CancelReason:    r.CancelReason,
		Items:           items,
		Distributions:   dists,
		CreatedAt:       r.CreatedAt,
		CreatedBy:       r.CreatedBy,
		UpdatedAt:       r.UpdatedAt,
		UpdatedBy:       r.UpdatedBy,
	}
}

// ==================== Stock Distributions (SBBK & Virtual Transit) ====================

// AvailableBatchResponse menyediakan daftar batch aktif FEFO untuk bantuan picking manual staf gudang.
type AvailableBatchResponse struct {
	BatchID             string          `json:"batch_id"`
	StockBalanceID      string          `json:"stock_balance_id"`
	StorageID           string          `json:"storage_id"`
	ItemID              string          `json:"item_id"`
	BatchNumber         string          `json:"batch_number"`
	ExpiredDate         string          `json:"expired_date"`
	Quantity            decimal.Decimal `json:"quantity"`
	AvailableBalanceQty decimal.Decimal `json:"available_balance_qty"`
	HNA                 decimal.Decimal `json:"hna"`
	PurchasePrice       decimal.Decimal `json:"purchase_price"`
	IsActive            bool            `json:"is_active"`
}

// ListDistributionsParams memuat filter dan paginasi dokumen distribusi stok.
type ListDistributionsParams struct {
	DistributionRequestID string
	FromStorageID         string
	ToStorageID           string
	Status                *DistributionStatus
	InTransitOnly         bool
	Search                string
	Page                  int
	Limit                 int
}

// DistributionItemInput adalah input baris distribusi; batch_number & expired_date opsional (auto-FEFO bila kosong).
type DistributionItemInput struct {
	ItemID        string          `json:"item_id" binding:"required,max=36"`
	BatchNumber   string          `json:"batch_number" binding:"omitempty,max=50"`
	ExpiredDate   string          `json:"expired_date" binding:"omitempty,max=10"`
	DispatchedQty decimal.Decimal `json:"dispatched_qty" binding:"required"`
	Notes         *string         `json:"notes" binding:"omitempty,max=500"`
}

// CreateDistributionPayload adalah payload pembuatan dokumen distribusi (dari permintaan atau distribusi langsung).
type CreateDistributionPayload struct {
	DistributionRequestID *string                 `json:"distribution_request_id" binding:"omitempty,max=36"`
	FromStorageID         string                  `json:"from_storage_id" binding:"omitempty,max=36"`
	ToStorageID           string                  `json:"to_storage_id" binding:"omitempty,max=36"`
	DistributionDate      string                  `json:"distribution_date" binding:"required,max=10"`
	Notes                 *string                 `json:"notes" binding:"omitempty,max=1000"`
	Items                 []DistributionItemInput `json:"items" binding:"omitempty,max=200,dive"`
}

// UpdateDistributionPayload adalah payload revisi dokumen distribusi berstatus OPEN (picking/batch edit).
type UpdateDistributionPayload struct {
	DistributionDate string                  `json:"distribution_date" binding:"required,max=10"`
	Notes            *string                 `json:"notes" binding:"omitempty,max=1000"`
	Items            []DistributionItemInput `json:"items" binding:"required,min=1,max=200,dive"`
}

// DeliverDistributionPayload adalah payload pengiriman barang dari gudang asal ke lokasi virtual transit.
type DeliverDistributionPayload struct {
	IdempotencyKey string `json:"idempotency_key" binding:"required,max=120"`
	CloseRequest   bool   `json:"close_request"`
}

// ConfirmDistributionItemInput memuat kuantitas fisik diterima per baris batch oleh unit penerima.
type ConfirmDistributionItemInput struct {
	ID          string          `json:"id" binding:"required,max=36"`
	ReceivedQty decimal.Decimal `json:"received_qty"`
	Notes       *string         `json:"notes" binding:"omitempty,max=500"`
}

// ConfirmDistributionPayload adalah payload konfirmasi penerimaan barang (penuh atau parsial dengan selisih).
type ConfirmDistributionPayload struct {
	IdempotencyKey string                         `json:"idempotency_key" binding:"required,max=120"`
	Notes          *string                        `json:"notes" binding:"omitempty,max=1000"`
	Items          []ConfirmDistributionItemInput `json:"items" binding:"omitempty,max=200,dive"`
}

// RejectDistributionPayload adalah payload penolakan penuh barang yang masih berada di lokasi virtual transit.
type RejectDistributionPayload struct {
	IdempotencyKey string `json:"idempotency_key" binding:"required,max=120"`
	Reason         string `json:"reason" binding:"required,max=500"`
}

// DistributionItemResponse adalah kontrak JSON baris batch distribusi.
type DistributionItemResponse struct {
	ID                 string           `json:"id"`
	ItemID             string           `json:"item_id"`
	BatchNumber        string           `json:"batch_number"`
	ExpiredDate        string           `json:"expired_date"`
	DispatchedQty      decimal.Decimal  `json:"dispatched_qty"`
	ReceivedQty        decimal.Decimal  `json:"received_qty"`
	ReturnedQty        decimal.Decimal  `json:"returned_qty"`
	UnitHNA            *decimal.Decimal `json:"unit_hna,omitempty"`
	UnitCost           *decimal.Decimal `json:"unit_cost,omitempty"`
	SourceBatchID      *string          `json:"source_batch_id,omitempty"`
	VirtualBatchID     *string          `json:"virtual_batch_id,omitempty"`
	DestinationBatchID *string          `json:"destination_batch_id,omitempty"`
	Notes              *string          `json:"notes,omitempty"`
	ReceiptNotes       *string          `json:"receipt_notes,omitempty"`
}

// DistributionResponse adalah kontrak JSON dokumen distribusi stok (SBBK).
type DistributionResponse struct {
	ID                    string                     `json:"id"`
	DistributionNumber    string                     `json:"distribution_number"`
	DistributionRequestID *string                    `json:"distribution_request_id,omitempty"`
	FromStorageID         string                     `json:"from_storage_id"`
	VirtualStorageID      string                     `json:"virtual_storage_id"`
	ToStorageID           string                     `json:"to_storage_id"`
	DistributionDate      string                     `json:"distribution_date"`
	Status                DistributionStatus         `json:"status"`
	HasDiscrepancy        bool                       `json:"has_discrepancy"`
	Notes                 *string                    `json:"notes,omitempty"`
	ApprovedAt            *time.Time                 `json:"approved_at,omitempty"`
	ApprovedBy            *string                    `json:"approved_by,omitempty"`
	DeliveredAt           *time.Time                 `json:"delivered_at,omitempty"`
	DeliveredBy           *string                    `json:"delivered_by,omitempty"`
	ConfirmedAt           *time.Time                 `json:"confirmed_at,omitempty"`
	ConfirmedBy           *string                    `json:"confirmed_by,omitempty"`
	ConfirmationNotes     *string                    `json:"confirmation_notes,omitempty"`
	RejectedAt            *time.Time                 `json:"rejected_at,omitempty"`
	RejectedBy            *string                    `json:"rejected_by,omitempty"`
	RejectionReason       *string                    `json:"rejection_reason,omitempty"`
	CancelledAt           *time.Time                 `json:"cancelled_at,omitempty"`
	CancelledBy           *string                    `json:"cancelled_by,omitempty"`
	CancelReason          *string                    `json:"cancel_reason,omitempty"`
	Items                 []DistributionItemResponse `json:"items,omitempty"`
	CreatedAt             time.Time                  `json:"created_at"`
	CreatedBy             string                     `json:"created_by"`
	UpdatedAt             time.Time                  `json:"updated_at"`
	UpdatedBy             string                     `json:"updated_by"`
}

// ToDistributionResponse memetakan StockDistribution ke DTO response JSON.
func ToDistributionResponse(d *StockDistribution) DistributionResponse {
	items := make([]DistributionItemResponse, len(d.Items))
	for i := range d.Items {
		it := &d.Items[i]
		hna := it.UnitHNA
		cost := it.UnitCost
		items[i] = DistributionItemResponse{
			ID:                 it.ID,
			ItemID:             it.ItemID,
			BatchNumber:        it.BatchNumber,
			ExpiredDate:        it.ExpiredDate.Format("2006-01-02"),
			DispatchedQty:      it.DispatchedQty,
			ReceivedQty:        it.ReceivedQty,
			ReturnedQty:        it.ReturnedQty,
			UnitHNA:            &hna,
			UnitCost:           &cost,
			SourceBatchID:      it.SourceBatchID,
			VirtualBatchID:     it.VirtualBatchID,
			DestinationBatchID: it.DestinationBatchID,
			Notes:              it.Notes,
			ReceiptNotes:       it.ReceiptNotes,
		}
	}
	return DistributionResponse{
		ID:                    d.ID,
		DistributionNumber:    d.DistributionNumber,
		DistributionRequestID: d.DistributionRequestID,
		FromStorageID:         d.FromStorageID,
		VirtualStorageID:      d.VirtualStorageID,
		ToStorageID:           d.ToStorageID,
		DistributionDate:      d.DistributionDate.Format("2006-01-02"),
		Status:                d.Status,
		HasDiscrepancy:        d.HasDiscrepancy,
		Notes:                 d.Notes,
		ApprovedAt:            d.ApprovedAt,
		ApprovedBy:            d.ApprovedBy,
		DeliveredAt:           d.DeliveredAt,
		DeliveredBy:           d.DeliveredBy,
		ConfirmedAt:           d.ConfirmedAt,
		ConfirmedBy:           d.ConfirmedBy,
		ConfirmationNotes:     d.ConfirmationNotes,
		RejectedAt:            d.RejectedAt,
		RejectedBy:            d.RejectedBy,
		RejectionReason:       d.RejectionReason,
		CancelledAt:           d.CancelledAt,
		CancelledBy:           d.CancelledBy,
		CancelReason:          d.CancelReason,
		Items:                 items,
		CreatedAt:             d.CreatedAt,
		CreatedBy:             d.CreatedBy,
		UpdatedAt:             d.UpdatedAt,
		UpdatedBy:             d.UpdatedBy,
	}
}
