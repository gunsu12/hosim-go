package purchaseorder

import (
	"time"

	"hosim-go/internal/procurement"

	"github.com/shopspring/decimal"
)

// ListParams memuat kriteria pencarian dan paginasi Purchase Order.
type ListParams struct {
	Search        string
	SupplierID    string
	OrderCategory *procurement.OrderCategory
	Status        *POStatus
	Page          int
	Limit         int
}

// POItemRequest adalah input satu baris item pada Purchase Order.
type POItemRequest struct {
	PRItemID        *string         `json:"pr_item_id"`
	ItemID          string          `json:"item_id" binding:"required"`
	UnitID          string          `json:"unit_id"`
	OrderedQty      decimal.Decimal `json:"ordered_qty" binding:"required"`
	UnitHNA         decimal.Decimal `json:"unit_hna"`
	UnitPrice       decimal.Decimal `json:"unit_price"`
	DiscountPercent decimal.Decimal `json:"discount_percent"`
	DiscountAmount  decimal.Decimal `json:"discount_amount"`
	TaxPercent      decimal.Decimal `json:"tax_percent"`
}

// CreatePORequest adalah payload HTTP untuk membuat draf Purchase Order baru.
type CreatePORequest struct {
	SupplierID           string                    `json:"supplier_id" binding:"required"`
	OrderCategory        procurement.OrderCategory `json:"order_category" binding:"required"`
	TargetStorageID      *string                   `json:"target_storage_id"`
	OrderDate            string                    `json:"order_date" binding:"required"`
	ExpectedDeliveryDate *string                   `json:"expected_delivery_date"`
	PaymentTermDays      *int                      `json:"payment_term_days"`
	IsTaxCapitalized     bool                      `json:"is_tax_capitalized"`
	PharmacistName       *string                   `json:"pharmacist_name"`
	PharmacistSIPA       *string                   `json:"pharmacist_sipa"`
	Notes                *string                   `json:"notes"`
	Items                []POItemRequest           `json:"items" binding:"required,min=1,max=200"`
}

// UpdatePORequest adalah payload HTTP untuk memperbarui draf PO.
type UpdatePORequest struct {
	SupplierID           string                    `json:"supplier_id" binding:"required"`
	OrderCategory        procurement.OrderCategory `json:"order_category" binding:"required"`
	TargetStorageID      *string                   `json:"target_storage_id"`
	OrderDate            string                    `json:"order_date" binding:"required"`
	ExpectedDeliveryDate *string                   `json:"expected_delivery_date"`
	PaymentTermDays      *int                      `json:"payment_term_days"`
	IsTaxCapitalized     bool                      `json:"is_tax_capitalized"`
	PharmacistName       *string                   `json:"pharmacist_name"`
	PharmacistSIPA       *string                   `json:"pharmacist_sipa"`
	Notes                *string                   `json:"notes"`
	Items                []POItemRequest           `json:"items" binding:"required,min=1,max=200"`
}

// ReasonRequest adalah payload untuk CloseShort atau Cancel PO.
type ReasonRequest struct {
	Reason string `json:"reason" binding:"required"`
}

// POItemResponse adalah kontrak JSON satu baris item PO.
type POItemResponse struct {
	ID               string          `json:"id"`
	PRItemID         *string         `json:"pr_item_id,omitempty"`
	PRNumber         *string         `json:"pr_number,omitempty"`
	ItemID           string          `json:"item_id"`
	UnitID           string          `json:"unit_id"`
	UnitName         string          `json:"unit_name"`
	ConversionFactor decimal.Decimal `json:"conversion_factor"`
	OrderedQty       decimal.Decimal `json:"ordered_qty"`
	ReceivedQty      decimal.Decimal `json:"received_qty"`
	RemainingQty     decimal.Decimal `json:"remaining_qty"`
	ReturnedQty      decimal.Decimal `json:"returned_qty"`
	UnitHNA          decimal.Decimal `json:"unit_hna"`
	UnitPrice        decimal.Decimal `json:"unit_price"`
	DiscountPercent  decimal.Decimal `json:"discount_percent"`
	DiscountAmount   decimal.Decimal `json:"discount_amount"`
	TaxPercent       decimal.Decimal `json:"tax_percent"`
	TaxAmount        decimal.Decimal `json:"tax_amount"`
	LineTotal        decimal.Decimal `json:"line_total"`
}

// POResponse adalah kontrak JSON header & detail Purchase Order.
type POResponse struct {
	ID                   string                    `json:"id"`
	PONumber             string                    `json:"po_number"`
	PRNumbers            []string                  `json:"pr_numbers,omitempty"`
	SupplierID           string                    `json:"supplier_id"`
	OrderCategory        procurement.OrderCategory `json:"order_category"`
	TargetStorageID      *string                   `json:"target_storage_id,omitempty"`
	OrderDate            string                    `json:"order_date"`
	ExpectedDeliveryDate *string                   `json:"expected_delivery_date,omitempty"`
	PaymentTermDays      int                       `json:"payment_term_days"`
	IsTaxCapitalized     bool                      `json:"is_tax_capitalized"`
	PharmacistName       *string                   `json:"pharmacist_name,omitempty"`
	PharmacistSIPA       *string                   `json:"pharmacist_sipa,omitempty"`
	Status               POStatus                  `json:"status"`
	Subtotal             decimal.Decimal           `json:"subtotal"`
	DiscountAmount       decimal.Decimal           `json:"discount_amount"`
	TaxAmount            decimal.Decimal           `json:"tax_amount"`
	TotalAmount          decimal.Decimal           `json:"total_amount"`
	SubmittedAt          *time.Time                `json:"submitted_at,omitempty"`
	SubmittedBy          *string                   `json:"submitted_by,omitempty"`
	ApprovedAt           *time.Time                `gorm:"-" json:"approved_at,omitempty"`
	ApprovedBy           *string                   `json:"approved_by,omitempty"`
	IssuedAt             *time.Time                `json:"issued_at,omitempty"`
	IssuedBy             *string                   `json:"issued_by,omitempty"`
	ClosedAt             *time.Time                `json:"closed_at,omitempty"`
	ClosedBy             *string                   `json:"closed_by,omitempty"`
	CloseReason          *string                   `json:"close_reason,omitempty"`
	CancelledAt          *time.Time                `json:"cancelled_at,omitempty"`
	CancelledBy          *string                   `json:"cancelled_by,omitempty"`
	CancelReason         *string                   `json:"cancel_reason,omitempty"`
	Notes                *string                   `json:"notes,omitempty"`
	Items                []POItemResponse          `json:"items,omitempty"`
	CreatedAt            time.Time                 `json:"created_at"`
	CreatedBy            string                    `json:"created_by"`
	UpdatedAt            time.Time                 `json:"updated_at"`
}

// ToPOResponse memetakan PurchaseOrder menjadi POResponse.
func ToPOResponse(p *PurchaseOrder) POResponse {
	var expStr *string
	if p.ExpectedDeliveryDate != nil {
		s := p.ExpectedDeliveryDate.Format("2006-01-02")
		expStr = &s
	}

	items := make([]POItemResponse, len(p.Items))
	prNumSeen := make(map[string]struct{}, len(p.Items))
	var prNumbers []string
	for i := range p.Items {
		it := &p.Items[i]
		if it.PRNumber != nil && *it.PRNumber != "" {
			if _, ok := prNumSeen[*it.PRNumber]; !ok {
				prNumSeen[*it.PRNumber] = struct{}{}
				prNumbers = append(prNumbers, *it.PRNumber)
			}
		}
		items[i] = POItemResponse{
			ID:               it.ID,
			PRItemID:         it.PRItemID,
			PRNumber:         it.PRNumber,
			ItemID:           it.ItemID,
			UnitID:           it.UnitID,
			UnitName:         it.UnitName,
			ConversionFactor: it.ConversionFactor,
			OrderedQty:       it.OrderedQty,
			ReceivedQty:      it.ReceivedQty,
			RemainingQty:     it.RemainingQty(),
			ReturnedQty:      it.ReturnedQty,
			UnitHNA:          it.UnitHNA,
			UnitPrice:        it.UnitPrice,
			DiscountPercent:  it.DiscountPercent,
			DiscountAmount:   it.DiscountAmount,
			TaxPercent:       it.TaxPercent,
			TaxAmount:        it.TaxAmount,
			LineTotal:        it.LineTotal,
		}
	}

	return POResponse{
		ID:                   p.ID,
		PONumber:             p.PONumber,
		PRNumbers:            prNumbers,
		SupplierID:           p.SupplierID,
		OrderCategory:        p.OrderCategory,
		TargetStorageID:      p.TargetStorageID,
		OrderDate:            p.OrderDate.Format("2006-01-02"),
		ExpectedDeliveryDate: expStr,
		PaymentTermDays:      p.PaymentTermDays,
		IsTaxCapitalized:     p.IsTaxCapitalized,
		PharmacistName:       p.PharmacistName,
		PharmacistSIPA:       p.PharmacistSIPA,
		Status:               p.Status,
		Subtotal:             p.Subtotal,
		DiscountAmount:       p.DiscountAmount,
		TaxAmount:            p.TaxAmount,
		TotalAmount:          p.TotalAmount,
		SubmittedAt:          p.SubmittedAt,
		SubmittedBy:          p.SubmittedBy,
		ApprovedAt:           p.ApprovedAt,
		ApprovedBy:           p.ApprovedBy,
		IssuedAt:             p.IssuedAt,
		IssuedBy:             p.IssuedBy,
		ClosedAt:             p.ClosedAt,
		ClosedBy:             p.ClosedBy,
		CloseReason:          p.CloseReason,
		CancelledAt:          p.CancelledAt,
		CancelledBy:          p.CancelledBy,
		CancelReason:         p.CancelReason,
		Notes:                p.Notes,
		Items:                items,
		CreatedAt:            p.CreatedAt,
		CreatedBy:            p.CreatedBy,
		UpdatedAt:            p.UpdatedAt,
	}
}
