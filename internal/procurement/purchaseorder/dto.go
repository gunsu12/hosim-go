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
	Statuses      []POStatus
	Page          int
	Limit         int
}

// POAdditionalCostRequest adalah input komponen biaya tambahan non-item pada PO.
type POAdditionalCostRequest struct {
	CostType    string          `json:"cost_type" binding:"required"`
	Description string          `json:"description" binding:"required"`
	Amount      decimal.Decimal `json:"amount"`
	COACode     *string         `json:"coa_code"`
}

// POAdditionalCostResponse adalah output komponen biaya tambahan non-item pada PO.
type POAdditionalCostResponse struct {
	ID          string          `json:"id"`
	CostType    string          `json:"cost_type"`
	Description string          `json:"description"`
	Amount      decimal.Decimal `json:"amount"`
	COACode     *string         `json:"coa_code,omitempty"`
}

// POItemRequest adalah input satu baris item pada Purchase Order.
// POPaymentTermRequest adalah input satu tahap jadwal termin pembayaran pada PO.
type POPaymentTermRequest struct {
	TermName   string             `json:"term_name" binding:"required,max=100"`
	Percentage decimal.Decimal    `json:"percentage" binding:"required"`
	DueTrigger PaymentTermTrigger `json:"due_trigger" binding:"omitempty,max=30"`
	DueDays    int                `json:"due_days"`
	DueDate    *string            `json:"due_date"`
	Notes      *string            `json:"notes" binding:"omitempty,max=500"`
}

// POPaymentTermResponse adalah kontrak JSON satu tahap jadwal termin pembayaran PO.
type POPaymentTermResponse struct {
	ID           string             `json:"id"`
	TermSequence int                `json:"term_sequence"`
	TermName     string             `json:"term_name"`
	Percentage   decimal.Decimal    `json:"percentage"`
	Amount       decimal.Decimal    `json:"amount"`
	DueTrigger   PaymentTermTrigger `json:"due_trigger"`
	DueDays      int                `json:"due_days"`
	DueDate      *string            `json:"due_date,omitempty"`
	Notes        *string            `json:"notes,omitempty"`
}

type POItemRequest struct {
	PRItemID         *string         `json:"pr_item_id"`
	ItemID           string          `json:"item_id" binding:"required"`
	UnitID           string          `json:"unit_id"`
	OrderedQty       decimal.Decimal `json:"ordered_qty" binding:"required"`
	IsBonus          bool            `json:"is_bonus"`
	SupplierItemCode *string         `json:"supplier_item_code"`
	BudgetCategory   BudgetCategory  `json:"budget_category"`
	UnitHNA          decimal.Decimal `json:"unit_hna"`
	UnitPrice        decimal.Decimal `json:"unit_price"`
	DiscountPercent  decimal.Decimal `json:"discount_percent"`
	DiscountAmount   decimal.Decimal `json:"discount_amount"`
	Discount2Percent decimal.Decimal `json:"discount_2_percent"`
	Discount2Amount  decimal.Decimal `json:"discount_2_amount"`
	TaxPercent       decimal.Decimal `json:"tax_percent"`
	Specifications   *string         `json:"specifications"`
}

// CreatePORequest adalah payload HTTP untuk membuat draf Purchase Order baru.
type CreatePORequest struct {
	SupplierID               string                    `json:"supplier_id" binding:"required"`
	OrderCategory            procurement.OrderCategory `json:"order_category" binding:"required"`
	TargetStorageID          *string                   `json:"target_storage_id"`
	OrderDate                string                    `json:"order_date" binding:"required"`
	ExpiredDate              *string                   `json:"expired_date"`
	ExpectedDeliveryDate     *string                   `json:"expected_delivery_date"`
	IsCito                   bool                      `json:"is_cito"`
	PurchaseType             PurchaseType              `json:"purchase_type"`
	ProductLineID            *string                   `json:"product_line_id"`
	CostCenterID             *string                   `json:"cost_center_id"`
	DeliveryTerm             DeliveryTerm              `json:"delivery_term"`
	ReferenceNumber          *string                   `json:"reference_number"`
	SecondaryReferenceNumber *string                   `json:"secondary_reference_number"`
	PaymentTermDays          *int                      `json:"payment_term_days"`
	PaymentTermsNote         *string                   `json:"payment_terms_note"`
	UseInstallmentTerms      bool                      `json:"use_installment_terms"`
	IsTaxCapitalized         bool                      `json:"is_tax_capitalized"`
	PharmacistName           *string                   `json:"pharmacist_name"`
	PharmacistSIPA           *string                   `json:"pharmacist_sipa"`
	Notes                    *string                   `json:"notes"`
	Items                    []POItemRequest           `json:"items" binding:"required,min=1,max=200"`
	AdditionalCosts          []POAdditionalCostRequest `json:"additional_costs" binding:"max=50"`
	PaymentTerms             []POPaymentTermRequest    `json:"payment_terms" binding:"max=24,dive"`
}

// UpdatePORequest adalah payload HTTP untuk memperbarui draf PO.
type UpdatePORequest struct {
	SupplierID               string                    `json:"supplier_id" binding:"required"`
	OrderCategory            procurement.OrderCategory `json:"order_category" binding:"required"`
	TargetStorageID          *string                   `json:"target_storage_id"`
	OrderDate                string                    `json:"order_date" binding:"required"`
	ExpiredDate              *string                   `json:"expired_date"`
	ExpectedDeliveryDate     *string                   `json:"expected_delivery_date"`
	IsCito                   bool                      `json:"is_cito"`
	PurchaseType             PurchaseType              `json:"purchase_type"`
	ProductLineID            *string                   `json:"product_line_id"`
	CostCenterID             *string                   `json:"cost_center_id"`
	DeliveryTerm             DeliveryTerm              `json:"delivery_term"`
	ReferenceNumber          *string                   `json:"reference_number"`
	SecondaryReferenceNumber *string                   `json:"secondary_reference_number"`
	PaymentTermDays          *int                      `json:"payment_term_days"`
	PaymentTermsNote         *string                   `json:"payment_terms_note"`
	UseInstallmentTerms      bool                      `json:"use_installment_terms"`
	IsTaxCapitalized         bool                      `json:"is_tax_capitalized"`
	PharmacistName           *string                   `json:"pharmacist_name"`
	PharmacistSIPA           *string                   `json:"pharmacist_sipa"`
	Notes                    *string                   `json:"notes"`
	Items                    []POItemRequest           `json:"items" binding:"required,min=1,max=200"`
	AdditionalCosts          []POAdditionalCostRequest `json:"additional_costs" binding:"max=50"`
	PaymentTerms             []POPaymentTermRequest    `json:"payment_terms" binding:"max=24,dive"`
}

// WorkbenchConvertItemRequest mewakili satu baris item PR APPROVED yang dipilih user untuk dibuatkan Draft PO.
type WorkbenchConvertItemRequest struct {
	PRItemID         string          `json:"pr_item_id" binding:"required"`
	SupplierID       string          `json:"supplier_id" binding:"required"`
	OrderQty         decimal.Decimal `json:"order_qty" binding:"required"`
	UnitPrice        decimal.Decimal `json:"unit_price"`
	Discount1Percent decimal.Decimal `json:"discount_1_percent"`
	Discount2Percent decimal.Decimal `json:"discount_2_percent"`
	TaxPercent       decimal.Decimal `json:"tax_percent"`
	IsBonus          bool            `json:"is_bonus"`
	Specifications   *string         `json:"specifications"`
}

// CreatePOFromWorkbenchRequest adalah payload konversi batch item PR ke Draft PO terpisah per supplier & kategori SP BPOM.
type CreatePOFromWorkbenchRequest struct {
	TargetStorageID      *string                       `json:"target_storage_id"`
	OrderDate            string                        `json:"order_date" binding:"required"`
	ExpectedDeliveryDate *string                       `json:"expected_delivery_date"`
	PurchaseType         PurchaseType                  `json:"purchase_type"`
	IsCito               bool                          `json:"is_cito"`
	DeliveryTerm         DeliveryTerm                  `json:"delivery_term"`
	Notes                *string                       `json:"notes"`
	Items                []WorkbenchConvertItemRequest `json:"items" binding:"required,min=1,max=200"`
}

// CreatePOFromWorkbenchResponse adalah hasil pembuatan banyak Draft PO hasil auto-split workbench.
type CreatePOFromWorkbenchResponse struct {
	CreatedPOs []POResponse `json:"created_pos"`
	GroupCount int          `json:"group_count"`
}

// CloseAndNewPORequest adalah payload Close & New PO (tutup sisa PO lama & salin ke Draft PO baru secara atomik).
type CloseAndNewPORequest struct {
	CloseReasonCode POCloseReasonCode `json:"close_reason_code" binding:"required"`
	CloseReason     string            `json:"close_reason" binding:"required"`
	NewSupplierID   *string           `json:"new_supplier_id"`
	UseLatestPrice  bool              `json:"use_latest_price"`
	OrderDate       *string           `json:"order_date"`
	Notes           *string           `json:"notes"`
}

// CloseAndNewPOResponse mengembalikan PO lama yang CLOSED beserta Draft PO pengganti.
type CloseAndNewPOResponse struct {
	ClosedPO POResponse `json:"closed_po"`
	NewPO    POResponse `json:"new_po"`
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
	IsBonus          bool            `json:"is_bonus"`
	SupplierItemCode *string         `json:"supplier_item_code,omitempty"`
	BudgetCategory   BudgetCategory  `json:"budget_category"`
	UnitHNA          decimal.Decimal `json:"unit_hna"`
	UnitPrice        decimal.Decimal `json:"unit_price"`
	DiscountPercent  decimal.Decimal `json:"discount_percent"`
	DiscountAmount   decimal.Decimal `json:"discount_amount"`
	Discount2Percent decimal.Decimal `json:"discount_2_percent"`
	Discount2Amount  decimal.Decimal `json:"discount_2_amount"`
	TaxPercent       decimal.Decimal `json:"tax_percent"`
	TaxAmount        decimal.Decimal `json:"tax_amount"`
	LineTotal        decimal.Decimal `json:"line_total"`
	Specifications   *string         `json:"specifications,omitempty"`
}

// POResponse adalah kontrak JSON header & detail Purchase Order.
type POResponse struct {
	ID                       string                     `json:"id"`
	PONumber                 string                     `json:"po_number"`
	PRNumbers                []string                   `json:"pr_numbers,omitempty"`
	SupplierID               string                     `json:"supplier_id"`
	OrderCategory            procurement.OrderCategory  `json:"order_category"`
	TargetStorageID          *string                    `json:"target_storage_id,omitempty"`
	OrderDate                string                     `json:"order_date"`
	ExpiredDate              *string                    `json:"expired_date,omitempty"`
	ExpectedDeliveryDate     *string                    `json:"expected_delivery_date,omitempty"`
	IsCito                   bool                       `json:"is_cito"`
	PurchaseType             PurchaseType               `json:"purchase_type"`
	ProductLineID            *string                    `json:"product_line_id,omitempty"`
	CostCenterID             *string                    `json:"cost_center_id,omitempty"`
	DeliveryTerm             DeliveryTerm               `json:"delivery_term"`
	ReferenceNumber          *string                    `json:"reference_number,omitempty"`
	SecondaryReferenceNumber *string                    `json:"secondary_reference_number,omitempty"`
	PaymentTermDays          int                        `json:"payment_term_days"`
	PaymentTermsNote         *string                    `json:"payment_terms_note,omitempty"`
	UseInstallmentTerms      bool                       `json:"use_installment_terms"`
	IsTaxCapitalized         bool                       `json:"is_tax_capitalized"`
	PharmacistName           *string                    `json:"pharmacist_name,omitempty"`
	PharmacistSIPA           *string                    `json:"pharmacist_sipa,omitempty"`
	Status                   POStatus                   `json:"status"`
	Subtotal                 decimal.Decimal            `json:"subtotal"`
	DiscountAmount           decimal.Decimal            `json:"discount_amount"`
	TaxAmount                decimal.Decimal            `json:"tax_amount"`
	AdditionalCostAmount     decimal.Decimal            `json:"additional_cost_amount"`
	TotalAmount              decimal.Decimal            `json:"total_amount"`
	SubmittedAt              *time.Time                 `json:"submitted_at,omitempty"`
	SubmittedBy              *string                    `json:"submitted_by,omitempty"`
	ApprovedAt               *time.Time                 `gorm:"-" json:"approved_at,omitempty"`
	ApprovedBy               *string                    `json:"approved_by,omitempty"`
	IssuedAt                 *time.Time                 `json:"issued_at,omitempty"`
	IssuedBy                 *string                    `json:"issued_by,omitempty"`
	ClosedAt                 *time.Time                 `json:"closed_at,omitempty"`
	ClosedBy                 *string                    `json:"closed_by,omitempty"`
	CloseReason              *string                    `json:"close_reason,omitempty"`
	CloseReasonCode          *POCloseReasonCode         `json:"close_reason_code,omitempty"`
	ReplacedByPOID           *string                    `json:"replaced_by_po_id,omitempty"`
	ReplacesPOID             *string                    `json:"replaces_po_id,omitempty"`
	CancelledAt              *time.Time                 `json:"cancelled_at,omitempty"`
	CancelledBy              *string                    `json:"cancelled_by,omitempty"`
	CancelReason             *string                    `json:"cancel_reason,omitempty"`
	Notes                    *string                    `json:"notes,omitempty"`
	Items                    []POItemResponse           `json:"items,omitempty"`
	AdditionalCosts          []POAdditionalCostResponse `json:"additional_costs,omitempty"`
	PaymentTerms             []POPaymentTermResponse    `json:"payment_terms,omitempty"`
	CreatedAt                time.Time                  `json:"created_at"`
	CreatedBy                string                     `json:"created_by"`
	UpdatedAt                time.Time                  `json:"updated_at"`
	UpdatedBy                string                     `json:"updated_by"`
}

// ToPOResponse memetakan PurchaseOrder menjadi POResponse.
func ToPOResponse(p *PurchaseOrder) POResponse {
	var expStr *string
	if p.ExpectedDeliveryDate != nil {
		s := p.ExpectedDeliveryDate.Format("2006-01-02")
		expStr = &s
	}
	var poExpStr *string
	if p.ExpiredDate != nil {
		s := p.ExpiredDate.Format("2006-01-02")
		poExpStr = &s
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
		budgetCat := it.BudgetCategory
		if budgetCat == "" {
			budgetCat = BudgetCategoryRoutine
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
			IsBonus:          it.IsBonus,
			SupplierItemCode: it.SupplierItemCode,
			BudgetCategory:   budgetCat,
			UnitHNA:          it.UnitHNA,
			UnitPrice:        it.UnitPrice,
			DiscountPercent:  it.DiscountPercent,
			DiscountAmount:   it.DiscountAmount,
			Discount2Percent: it.Discount2Percent,
			Discount2Amount:  it.Discount2Amount,
			TaxPercent:       it.TaxPercent,
			TaxAmount:        it.TaxAmount,
			LineTotal:        it.LineTotal,
			Specifications:   it.Specifications,
		}
	}

	addCosts := make([]POAdditionalCostResponse, len(p.AdditionalCosts))
	for i := range p.AdditionalCosts {
		ac := &p.AdditionalCosts[i]
		addCosts[i] = POAdditionalCostResponse{
			ID:          ac.ID,
			CostType:    ac.CostType,
			Description: ac.Description,
			Amount:      ac.Amount,
			COACode:     ac.COACode,
		}
	}

	payTerms := make([]POPaymentTermResponse, len(p.PaymentTerms))
	for i := range p.PaymentTerms {
		pt := &p.PaymentTerms[i]
		var dueStr *string
		if pt.DueDate != nil {
			s := pt.DueDate.Format("2006-01-02")
			dueStr = &s
		}
		trig := pt.DueTrigger
		if trig == "" {
			trig = PaymentTermTriggerAfterInvoice
		}
		payTerms[i] = POPaymentTermResponse{
			ID:           pt.ID,
			TermSequence: pt.TermSequence,
			TermName:     pt.TermName,
			Percentage:   pt.Percentage,
			Amount:       pt.Amount,
			DueTrigger:   trig,
			DueDays:      pt.DueDays,
			DueDate:      dueStr,
			Notes:        pt.Notes,
		}
	}

	purchaseType := p.PurchaseType
	if purchaseType == "" {
		purchaseType = PurchaseTypeRoutine
	}
	deliveryTerm := p.DeliveryTerm
	if deliveryTerm == "" {
		deliveryTerm = DeliveryTermBuyerWarehouse
	}

	return POResponse{
		ID:                       p.ID,
		PONumber:                 p.PONumber,
		PRNumbers:                prNumbers,
		SupplierID:               p.SupplierID,
		OrderCategory:            p.OrderCategory,
		TargetStorageID:          p.TargetStorageID,
		OrderDate:                p.OrderDate.Format("2006-01-02"),
		ExpiredDate:              poExpStr,
		ExpectedDeliveryDate:     expStr,
		IsCito:                   p.IsCito,
		PurchaseType:             purchaseType,
		ProductLineID:            p.ProductLineID,
		CostCenterID:             p.CostCenterID,
		DeliveryTerm:             deliveryTerm,
		ReferenceNumber:          p.ReferenceNumber,
		SecondaryReferenceNumber: p.SecondaryReferenceNumber,
		PaymentTermDays:          p.PaymentTermDays,
		PaymentTermsNote:         p.PaymentTermsNote,
		UseInstallmentTerms:      p.UseInstallmentTerms,
		IsTaxCapitalized:         p.IsTaxCapitalized,
		PharmacistName:           p.PharmacistName,
		PharmacistSIPA:           p.PharmacistSIPA,
		Status:                   p.Status,
		Subtotal:                 p.Subtotal,
		DiscountAmount:           p.DiscountAmount,
		TaxAmount:                p.TaxAmount,
		AdditionalCostAmount:     p.AdditionalCostAmount,
		TotalAmount:              p.TotalAmount,
		SubmittedAt:              p.SubmittedAt,
		SubmittedBy:              p.SubmittedBy,
		ApprovedAt:               p.ApprovedAt,
		ApprovedBy:               p.ApprovedBy,
		IssuedAt:                 p.IssuedAt,
		IssuedBy:                 p.IssuedBy,
		ClosedAt:                 p.ClosedAt,
		ClosedBy:                 p.ClosedBy,
		CloseReason:              p.CloseReason,
		CloseReasonCode:          p.CloseReasonCode,
		ReplacedByPOID:           p.ReplacedByPOID,
		ReplacesPOID:             p.ReplacesPOID,
		CancelledAt:              p.CancelledAt,
		CancelledBy:              p.CancelledBy,
		CancelReason:             p.CancelReason,
		Notes:                    p.Notes,
		Items:                    items,
		AdditionalCosts:          addCosts,
		PaymentTerms:             payTerms,
		CreatedAt:                p.CreatedAt,
		CreatedBy:                p.CreatedBy,
		UpdatedAt:                p.UpdatedAt,
		UpdatedBy:                p.UpdatedBy,
	}
}
