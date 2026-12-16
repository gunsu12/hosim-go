package requisition

import (
	"time"

	"hosim-go/internal/procurement"

	"github.com/shopspring/decimal"
)

// ListParams memuat kriteria filter dan paginasi Purchase Requisition.
type ListParams struct {
	Search        string
	DepartmentID  string
	ProductLineID string
	OrderCategory *procurement.OrderCategory
	Status        *PRStatus
	Priority      *PRPriority
	IsCito        *bool
	Page          int
	Limit         int
}

// RequisitionItemRequest adalah input satu baris item PR.
type RequisitionItemRequest struct {
	ItemID              string          `json:"item_id" binding:"required"`
	UnitID              string          `json:"unit_id"`
	RequestedQty        decimal.Decimal `json:"requested_qty" binding:"required"`
	EstimatedUnitPrice  decimal.Decimal `json:"estimated_unit_price"`
	PreferredSupplierID *string         `json:"preferred_supplier_id"`
	Discount1Percent    decimal.Decimal `json:"discount_1_percent"`
	Discount2Percent    decimal.Decimal `json:"discount_2_percent"`
	Specifications      *string         `json:"specifications"`
	Notes               *string         `json:"notes"`
}

// CreatePRRequest adalah payload HTTP untuk membuat draf PR baru.
type CreatePRRequest struct {
	DepartmentID    string                     `json:"department_id" binding:"required"`
	TargetStorageID *string                    `json:"target_storage_id"`
	ProductLineID   *string                    `json:"product_line_id"`
	OrderCategory   *procurement.OrderCategory `json:"order_category"`
	IsCito          bool                       `json:"is_cito"`
	RequestDate     string                     `json:"request_date" binding:"required"`
	NeededByDate    *string                    `json:"needed_by_date"`
	Priority        PRPriority                 `json:"priority"`
	Notes           *string                    `json:"notes"`
	Items           []RequisitionItemRequest   `json:"items" binding:"required,min=1,max=200"`
}

// UpdatePRRequest adalah payload HTTP untuk mengubah draf PR.
type UpdatePRRequest struct {
	DepartmentID    string                     `json:"department_id" binding:"required"`
	TargetStorageID *string                    `json:"target_storage_id"`
	ProductLineID   *string                    `json:"product_line_id"`
	OrderCategory   *procurement.OrderCategory `json:"order_category"`
	IsCito          bool                       `json:"is_cito"`
	RequestDate     string                     `json:"request_date" binding:"required"`
	NeededByDate    *string                    `json:"needed_by_date"`
	Priority        PRPriority                 `json:"priority"`
	Notes           *string                    `json:"notes"`
	Items           []RequisitionItemRequest   `json:"items" binding:"required,min=1,max=200"`
}

// ReasonRequest adalah payload untuk Reject atau Cancel PR.
type ReasonRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// PRItemDecisionRequest menyimpan keputusan persetujuan per baris item PR (opsional saat Approve PR).
type PRItemDecisionRequest struct {
	PRItemID        string  `json:"pr_item_id" binding:"required"`
	Approved        bool    `json:"approved"`
	RejectionReason *string `json:"rejection_reason"`
}

// ApprovePRRequest adalah payload persetujuan PR keseluruhan atau per baris item.
type ApprovePRRequest struct {
	Items []PRItemDecisionRequest `json:"items" binding:"max=200"`
}

// ClosePRItemRequest adalah payload menutup sisa item PR yang tidak akan dilanjutkan ke PO.
type ClosePRItemRequest struct {
	Reason string `json:"reason"`
}

// PRItemResponse adalah kontrak JSON satu baris item PR.
type PRItemResponse struct {
	ID                  string          `json:"id"`
	ItemID              string          `json:"item_id"`
	UnitID              string          `json:"unit_id"`
	UnitName            string          `json:"unit_name"`
	ConversionFactor    decimal.Decimal `json:"conversion_factor"`
	RequestedQty        decimal.Decimal `json:"requested_qty"`
	OrderedQty          decimal.Decimal `json:"ordered_qty"`
	RemainingQty        decimal.Decimal `json:"remaining_qty"`
	EstimatedUnitPrice  decimal.Decimal `json:"estimated_unit_price"`
	ItemStatus          PRItemStatus    `json:"item_status"`
	RejectionReason     *string         `json:"rejection_reason,omitempty"`
	PreferredSupplierID *string         `json:"preferred_supplier_id,omitempty"`
	Discount1Percent    decimal.Decimal `json:"discount_1_percent"`
	Discount2Percent    decimal.Decimal `json:"discount_2_percent"`
	Specifications      *string         `json:"specifications,omitempty"`
	Notes               *string         `json:"notes,omitempty"`
}

// PRResponse adalah kontrak JSON dokumen Purchase Requisition.
type PRResponse struct {
	ID              string                     `json:"id"`
	PRNumber        string                     `json:"pr_number"`
	DepartmentID    string                     `json:"department_id"`
	TargetStorageID *string                    `json:"target_storage_id,omitempty"`
	ProductLineID   *string                    `json:"product_line_id,omitempty"`
	OrderCategory   *procurement.OrderCategory `json:"order_category,omitempty"`
	IsCito          bool                       `json:"is_cito"`
	RequestDate     string                     `json:"request_date"`
	NeededByDate    *string                    `json:"needed_by_date,omitempty"`
	Priority        PRPriority                 `json:"priority"`
	Status          PRStatus                   `json:"status"`
	Notes           *string                    `json:"notes,omitempty"`
	SubmittedAt     *time.Time                 `json:"submitted_at,omitempty"`
	SubmittedBy     *string                    `json:"submitted_by,omitempty"`
	ApprovedAt      *time.Time                 `json:"approved_at,omitempty"`
	ApprovedBy      *string                    `json:"approved_by,omitempty"`
	RejectedAt      *time.Time                 `json:"rejected_at,omitempty"`
	RejectedBy      *string                    `json:"rejected_by,omitempty"`
	RejectionReason *string                    `json:"rejection_reason,omitempty"`
	CancelledAt     *time.Time                 `json:"cancelled_at,omitempty"`
	CancelledBy     *string                    `json:"cancelled_by,omitempty"`
	CancelReason    *string                    `json:"cancel_reason,omitempty"`
	Items           []PRItemResponse           `json:"items,omitempty"`
	CreatedAt       time.Time                  `json:"created_at"`
	CreatedBy       string                     `json:"created_by"`
	UpdatedAt       time.Time                  `json:"updated_at"`
	UpdatedBy       string                     `json:"updated_by"`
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

// SmartReorderQuery memuat parameter kalkulasi Re-Order Permintaan Pembelian.
type SmartReorderQuery struct {
	StorageID       string
	ProductLineID   string
	OrderCategory   string
	SupplierID      string
	Target          string // "MIN" atau "MAKS"
	OnHandScope     string // "LOCATION" atau "ALL"
	ShowMode        string // "NEEDED_ONLY" atau "ALL"
	UsageWindowDays int
	Limit           int
}

// SmartReorderItemResponse adalah satu baris rekomendasi pengadaan ulang berbasis stock intelligence & open PR/PO.
type SmartReorderItemResponse struct {
	StorageID             string                    `json:"storage_id"`
	ItemID                string                    `json:"item_id"`
	ItemCode              string                    `json:"item_code"`
	ItemName              string                    `json:"item_name"`
	ProductLineID         *string                   `json:"product_line_id,omitempty"`
	ProductLineName       *string                   `json:"product_line_name,omitempty"`
	OrderCategory         procurement.OrderCategory `json:"order_category"`
	UnitID                string                    `json:"unit_id"`
	UnitName              string                    `json:"unit_name"`
	ConversionFactor      decimal.Decimal           `json:"conversion_factor"`
	MinStock              decimal.Decimal           `json:"min_stock"`
	MaxStock              decimal.Decimal           `json:"max_stock"`
	AvgDailyUsage         decimal.Decimal           `json:"avg_daily_usage"`
	OnHandLocation        decimal.Decimal           `json:"on_hand_location"`
	OnHandAll             decimal.Decimal           `json:"on_hand_all"`
	OpenPRQty             decimal.Decimal           `json:"open_pr_qty"`
	OpenPOQty             decimal.Decimal           `json:"open_po_qty"`
	RecommendedQty        decimal.Decimal           `json:"recommended_qty"`
	SuggestedOrderQty     decimal.Decimal           `json:"suggested_order_qty"`
	PreferredSupplierID   *string                   `json:"preferred_supplier_id,omitempty"`
	PreferredSupplierCode string                    `json:"preferred_supplier_code,omitempty"`
	PreferredSupplierName string                    `json:"preferred_supplier_name,omitempty"`
	LastUnitPrice         decimal.Decimal           `json:"last_unit_price"`
	Discount1Percent      decimal.Decimal           `json:"discount_1_percent"`
	Discount2Percent      decimal.Decimal           `json:"discount_2_percent"`
}

// WorkbenchPRItemFilter memuat filter daftar item PR disetujui pada workbench konversi PR ke PO.
type WorkbenchPRItemFilter struct {
	StorageID     string
	ProductLineID string
	OrderCategory string
	PRNumber      string
	SortByOnHand  bool
	Page          int
	Limit         int
}

// WorkbenchPRItemResponse adalah satu baris item PR APPROVED yang siap diproses menjadi Draft PO.
type WorkbenchPRItemResponse struct {
	PRItemID              string                    `json:"pr_item_id"`
	PRID                  string                    `json:"pr_id"`
	PRNumber              string                    `json:"pr_number"`
	DepartmentID          string                    `json:"department_id"`
	TargetStorageID       *string                   `json:"target_storage_id,omitempty"`
	ProductLineID         *string                   `json:"product_line_id,omitempty"`
	PRIsCito              bool                      `json:"pr_is_cito"`
	ItemID                string                    `json:"item_id"`
	ItemCode              string                    `json:"item_code"`
	ItemName              string                    `json:"item_name"`
	OrderCategory         procurement.OrderCategory `json:"order_category"`
	UnitID                string                    `json:"unit_id"`
	UnitName              string                    `json:"unit_name"`
	ConversionFactor      decimal.Decimal           `json:"conversion_factor"`
	RequestedQty          decimal.Decimal           `json:"requested_qty"`
	OrderedQty            decimal.Decimal           `json:"ordered_qty"`
	RemainingQty          decimal.Decimal           `json:"remaining_qty"`
	EstimatedUnitPrice    decimal.Decimal           `json:"estimated_unit_price"`
	Discount1Percent      decimal.Decimal           `json:"discount_1_percent"`
	Discount2Percent      decimal.Decimal           `json:"discount_2_percent"`
	PreferredSupplierID   *string                   `json:"preferred_supplier_id,omitempty"`
	PreferredSupplierCode string                    `json:"preferred_supplier_code,omitempty"`
	PreferredSupplierName string                    `json:"preferred_supplier_name,omitempty"`
	Specifications        *string                   `json:"specifications,omitempty"`
	OnHandLocation        decimal.Decimal           `json:"on_hand_location"`
	OnHandAll             decimal.Decimal           `json:"on_hand_all"`
	OpenPOQty             decimal.Decimal           `json:"open_po_qty"`
	MinStock              decimal.Decimal           `json:"min_stock"`
	MaxStock              decimal.Decimal           `json:"max_stock"`
}

// ApprovedPRItemInfo adalah kontrak baca sempit baris PR terverifikasi untuk pembuatan PO dari workbench.
type ApprovedPRItemInfo struct {
	PRItemID            string
	PRID                string
	PRNumber            string
	TargetStorageID     *string
	ProductLineID       *string
	OrderCategory       *procurement.OrderCategory
	IsCito              bool
	ItemID              string
	UnitID              string
	UnitName            string
	ConversionFactor    decimal.Decimal
	RemainingQty        decimal.Decimal
	EstimatedUnitPrice  decimal.Decimal
	PreferredSupplierID *string
	Discount1Percent    decimal.Decimal
	Discount2Percent    decimal.Decimal
	Specifications      *string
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
		status := it.ItemStatus
		if status == "" {
			status = PRItemStatusPending
		}
		items[i] = PRItemResponse{
			ID:                  it.ID,
			ItemID:              it.ItemID,
			UnitID:              it.UnitID,
			UnitName:            it.UnitName,
			ConversionFactor:    it.ConversionFactor,
			RequestedQty:        it.RequestedQty,
			OrderedQty:          it.OrderedQty,
			RemainingQty:        it.RemainingQty(),
			EstimatedUnitPrice:  it.EstimatedUnitPrice,
			ItemStatus:          status,
			RejectionReason:     it.RejectionReason,
			PreferredSupplierID: it.PreferredSupplierID,
			Discount1Percent:    it.Discount1Percent,
			Discount2Percent:    it.Discount2Percent,
			Specifications:      it.Specifications,
			Notes:               it.Notes,
		}
	}

	return PRResponse{
		ID:              p.ID,
		PRNumber:        p.PRNumber,
		DepartmentID:    p.DepartmentID,
		TargetStorageID: p.TargetStorageID,
		ProductLineID:   p.ProductLineID,
		OrderCategory:   p.OrderCategory,
		IsCito:          p.IsCito,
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
		UpdatedBy:       p.UpdatedBy,
	}
}
