package requisition

import (
	"time"

	"github.com/shopspring/decimal"
)

// ListParams memuat kriteria filter dan paginasi Purchase Requisition.
type ListParams struct {
	Search       string
	DepartmentID string
	Status       *PRStatus
	Priority     *PRPriority
	Page         int
	Limit        int
}

// RequisitionItemRequest adalah input satu baris item PR.
type RequisitionItemRequest struct {
	ItemID             string          `json:"item_id" binding:"required"`
	UnitID             string          `json:"unit_id"`
	RequestedQty       decimal.Decimal `json:"requested_qty" binding:"required"`
	EstimatedUnitPrice decimal.Decimal `json:"estimated_unit_price"`
	Notes              *string         `json:"notes"`
}

// CreatePRRequest adalah payload HTTP untuk membuat draf PR baru.
type CreatePRRequest struct {
	DepartmentID    string                   `json:"department_id" binding:"required"`
	TargetStorageID *string                  `json:"target_storage_id"`
	RequestDate     string                   `json:"request_date" binding:"required"`
	NeededByDate    *string                  `json:"needed_by_date"`
	Priority        PRPriority               `json:"priority"`
	Notes           *string                  `json:"notes"`
	Items           []RequisitionItemRequest `json:"items" binding:"required,min=1,max=200"`
}

// UpdatePRRequest adalah payload HTTP untuk mengubah draf PR.
type UpdatePRRequest struct {
	DepartmentID    string                   `json:"department_id" binding:"required"`
	TargetStorageID *string                  `json:"target_storage_id"`
	RequestDate     string                   `json:"request_date" binding:"required"`
	NeededByDate    *string                  `json:"needed_by_date"`
	Priority        PRPriority               `json:"priority"`
	Notes           *string                  `json:"notes"`
	Items           []RequisitionItemRequest `json:"items" binding:"required,min=1,max=200"`
}

// ReasonRequest adalah payload untuk Reject atau Cancel PR.
type ReasonRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// PRItemResponse adalah kontrak JSON satu baris item PR.
type PRItemResponse struct {
	ID                 string          `json:"id"`
	ItemID             string          `json:"item_id"`
	UnitID             string          `json:"unit_id"`
	UnitName           string          `json:"unit_name"`
	ConversionFactor   decimal.Decimal `json:"conversion_factor"`
	RequestedQty       decimal.Decimal `json:"requested_qty"`
	OrderedQty         decimal.Decimal `json:"ordered_qty"`
	RemainingQty       decimal.Decimal `json:"remaining_qty"`
	EstimatedUnitPrice decimal.Decimal `json:"estimated_unit_price"`
	Notes              *string         `json:"notes,omitempty"`
}

// PRResponse adalah kontrak JSON dokumen Purchase Requisition.
type PRResponse struct {
	ID              string           `json:"id"`
	PRNumber        string           `json:"pr_number"`
	DepartmentID    string           `json:"department_id"`
	TargetStorageID *string          `json:"target_storage_id,omitempty"`
	RequestDate     string           `json:"request_date"`
	NeededByDate    *string          `json:"needed_by_date,omitempty"`
	Priority        PRPriority       `json:"priority"`
	Status          PRStatus         `json:"status"`
	Notes           *string          `json:"notes,omitempty"`
	SubmittedAt     *time.Time       `json:"submitted_at,omitempty"`
	SubmittedBy     *string          `json:"submitted_by,omitempty"`
	ApprovedAt      *time.Time       `json:"approved_at,omitempty"`
	ApprovedBy      *string          `json:"approved_by,omitempty"`
	RejectedAt      *time.Time       `json:"rejected_at,omitempty"`
	RejectedBy      *string          `json:"rejected_by,omitempty"`
	RejectionReason *string          `json:"rejection_reason,omitempty"`
	CancelledAt     *time.Time       `json:"cancelled_at,omitempty"`
	CancelledBy     *string          `json:"cancelled_by,omitempty"`
	CancelReason    *string          `json:"cancel_reason,omitempty"`
	Items           []PRItemResponse `json:"items,omitempty"`
	CreatedAt       time.Time        `json:"created_at"`
	CreatedBy       string           `json:"created_by"`
	UpdatedAt       time.Time        `json:"updated_at"`
}

// LowStockSuggestionResponse adalah saran usulan pengadaan ulang berdasarkan saldo di bawah min_stock.
type LowStockSuggestionResponse struct {
	StorageID         string          `json:"storage_id"`
	ItemID            string          `json:"item_id"`
	PhysicalQuantity  decimal.Decimal `json:"physical_quantity"`
	ReservedQuantity  decimal.Decimal `json:"reserved_quantity"`
	AvailableQuantity decimal.Decimal `json:"available_quantity"`
	MinStock          decimal.Decimal `json:"min_stock"`
	MaxStock          decimal.Decimal `json:"max_stock"`
	SuggestedQty      decimal.Decimal `json:"suggested_qty"`
}

// ToPRResponse memetakan PurchaseRequisition menjadi PRResponse.
func ToPRResponse(p *PurchaseRequisition) PRResponse {
	var needed *string
	if p.NeededByDate != nil {
		s := p.NeededByDate.Format("2006-01-02")
		needed = &s
	}

	items := make([]PRItemResponse, len(p.Items))
	for i := range p.Items {
		it := &p.Items[i]
		items[i] = PRItemResponse{
			ID:                 it.ID,
			ItemID:             it.ItemID,
			UnitID:             it.UnitID,
			UnitName:           it.UnitName,
			ConversionFactor:   it.ConversionFactor,
			RequestedQty:       it.RequestedQty,
			OrderedQty:         it.OrderedQty,
			RemainingQty:       it.RemainingQty(),
			EstimatedUnitPrice: it.EstimatedUnitPrice,
			Notes:              it.Notes,
		}
	}

	return PRResponse{
		ID:              p.ID,
		PRNumber:        p.PRNumber,
		DepartmentID:    p.DepartmentID,
		TargetStorageID: p.TargetStorageID,
		RequestDate:     p.RequestDate.Format("2006-01-02"),
		NeededByDate:    needed,
		Priority:        p.Priority,
		Status:          p.Status,
		Notes:           p.Notes,
		SubmittedAt:     p.SubmittedAt,
		SubmittedBy:     p.SubmittedBy,
		ApprovedAt:      p.ApprovedAt,
		ApprovedBy:      p.ApprovedBy,
		RejectedAt:      p.RejectedAt,
		RejectedBy:      p.RejectedBy,
		RejectionReason: p.RejectionReason,
		CancelledAt:     p.CancelledAt,
		CancelledBy:     p.CancelledBy,
		CancelReason:    p.CancelReason,
		Items:           items,
		CreatedAt:       p.CreatedAt,
		CreatedBy:       p.CreatedBy,
		UpdatedAt:       p.UpdatedAt,
	}
}
