package receipt

import (
	"time"

	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

// ListParams memuat kriteria filter dan paginasi GRN dan Purchase Return.
type ListParams struct {
	Search         string
	SupplierID     string
	ReceiptType    *ReceiptType
	Status         *DocStatus
	OnlyUninvoiced bool
	Page           int
	Limit          int
}

// GRNItemRequest adalah input satu baris barang pada pembuatan draf GRN.
type GRNItemRequest struct {
	POItemID     string          `json:"po_item_id" binding:"required"`
	ReceivedQty  decimal.Decimal `json:"received_qty" binding:"required"`
	BatchNumber  *string         `json:"batch_number"`
	ExpiredDate  *string         `json:"expired_date"`
	SerialNumber *string         `json:"serial_number"`
}

// CreateGRNRequest adalah payload HTTP untuk membuat draf GRN dari PO yang sudah diterbitkan.
type CreateGRNRequest struct {
	PurchaseOrderID    string           `json:"purchase_order_id" binding:"required"`
	StorageID          *string          `json:"storage_id"`
	DeliveryNoteNumber string           `json:"delivery_note_number" binding:"required"`
	ReceivedDate       string           `json:"received_date" binding:"required"`
	GRIRCOACode        string           `json:"gr_ir_coa_code"`
	Notes              *string          `json:"notes"`
	Items              []GRNItemRequest `json:"items" binding:"required,min=1,max=200"`
}

// UpdateGRNRequest adalah payload HTTP untuk mengubah draf GRN berbasis PO (status DRAFT).
type UpdateGRNRequest struct {
	StorageID          *string          `json:"storage_id"`
	DeliveryNoteNumber string           `json:"delivery_note_number" binding:"required,max=100"`
	ReceivedDate       string           `json:"received_date" binding:"required,max=10"`
	GRIRCOACode        string           `json:"gr_ir_coa_code" binding:"omitempty,max=50"`
	Notes              *string          `json:"notes" binding:"omitempty,max=2000"`
	Items              []GRNItemRequest `json:"items" binding:"required,min=1,max=200,dive"`
}

// DirectReceiptItemRequest adalah input satu baris barang pada Pembelian Tunai Langsung atau Penerimaan Donasi.
type DirectReceiptItemRequest struct {
	ItemID          string          `json:"item_id" binding:"required"`
	UnitID          string          `json:"unit_id"`
	ReceivedQty     decimal.Decimal `json:"received_qty" binding:"required"`
	UnitHNA         decimal.Decimal `json:"unit_hna"`
	UnitPrice       decimal.Decimal `json:"unit_price"`
	DiscountAmount  decimal.Decimal `json:"discount_amount"`
	Discount2Amount decimal.Decimal `json:"discount_2_amount"`
	TaxPercent      decimal.Decimal `json:"tax_percent"`
	IsBonus         bool            `json:"is_bonus"`
	BatchNumber     *string         `json:"batch_number"`
	ExpiredDate     *string         `json:"expired_date"`
	SerialNumber    *string         `json:"serial_number"`
}

// CreateDirectCashGRNRequest adalah payload HTTP untuk Pembelian Tunai Langsung (tanpa PO).
type CreateDirectCashGRNRequest struct {
	SupplierID           *string                    `json:"supplier_id"`
	StorageID            string                     `json:"storage_id" binding:"required"`
	DeliveryNoteNumber   string                     `json:"delivery_note_number" binding:"required"`
	ReceivedDate         string                     `json:"received_date" binding:"required"`
	IsTaxCapitalized     bool                       `json:"is_tax_capitalized"`
	CashCOACode          string                     `json:"cash_coa_code"`
	AdditionalCostAmount decimal.Decimal            `json:"additional_cost_amount"`
	Notes                *string                    `json:"notes"`
	Items                []DirectReceiptItemRequest `json:"items" binding:"required,min=1,max=200"`
}

// CreateDonationGRNRequest adalah payload HTTP untuk Penerimaan Donasi / Hibah / Program Pemerintah (tanpa PO).
type CreateDonationGRNRequest struct {
	DonorName          string                     `json:"donor_name" binding:"required"`
	SupplierID         *string                    `json:"supplier_id"`
	StorageID          string                     `json:"storage_id" binding:"required"`
	DeliveryNoteNumber string                     `json:"delivery_note_number" binding:"required"`
	ReceivedDate       string                     `json:"received_date" binding:"required"`
	DonationCOACode    string                     `json:"donation_coa_code"`
	Notes              *string                    `json:"notes"`
	Items              []DirectReceiptItemRequest `json:"items" binding:"required,min=1,max=200"`
}

// PostDocumentRequest adalah payload HTTP untuk mengesahkan (post) GRN atau Return dengan idempotency key.
type PostDocumentRequest struct {
	IdempotencyKey string `json:"idempotency_key" binding:"required"`
}

// CancelDocumentRequest adalah payload HTTP untuk membatalkan draf GRN atau Return.
type CancelDocumentRequest struct {
	Reason string `json:"reason"`
}

// GRNItemResponse adalah kontrak JSON satu baris item GRN.
type GRNItemResponse struct {
	ID               string          `json:"id"`
	POItemID         *string         `json:"po_item_id,omitempty"`
	ItemID           string          `json:"item_id"`
	ItemType         enums.ItemType  `json:"item_type"`
	UnitID           string          `json:"unit_id"`
	UnitName         string          `json:"unit_name"`
	ConversionFactor decimal.Decimal `json:"conversion_factor"`
	ReceivedQty      decimal.Decimal `json:"received_qty"`
	InvoicedQty      decimal.Decimal `json:"invoiced_qty"`
	BaseQty          decimal.Decimal `json:"base_qty"`
	BatchNumber      *string         `json:"batch_number,omitempty"`
	ExpiredDate      *string         `json:"expired_date,omitempty"`
	IsBonus          bool            `json:"is_bonus"`
	UnitHNA          decimal.Decimal `json:"unit_hna"`
	UnitPrice        decimal.Decimal `json:"unit_price"`
	DiscountAmount   decimal.Decimal `json:"discount_amount"`
	Discount2Amount  decimal.Decimal `json:"discount_2_amount"`
	TaxAmount        decimal.Decimal `json:"tax_amount"`
	LineTotal        decimal.Decimal `json:"line_total"`
	BaseHPP          decimal.Decimal `json:"base_hpp"`
	StockBatchID     *string         `json:"stock_batch_id,omitempty"`
	StockMovementID  *string         `json:"stock_movement_id,omitempty"`
	SerialNumber     *string         `json:"serial_number,omitempty"`
}

// GRNResponse adalah kontrak JSON dokumen Goods Receipt Note.
type GRNResponse struct {
	ID                   string            `json:"id"`
	GRNNumber            string            `json:"grn_number"`
	ReceiptType          ReceiptType       `json:"receipt_type"`
	PurchaseOrderID      *string           `json:"purchase_order_id,omitempty"`
	SupplierID           *string           `json:"supplier_id,omitempty"`
	DonorName            *string           `json:"donor_name,omitempty"`
	StorageID            *string           `json:"storage_id,omitempty"`
	DeliveryNoteNumber   string            `json:"delivery_note_number"`
	ReceivedDate         string            `json:"received_date"`
	IsTaxCapitalized     bool              `json:"is_tax_capitalized"`
	GRIRCOACode          string            `json:"gr_ir_coa_code"`
	CashCOACode          *string           `json:"cash_coa_code,omitempty"`
	DonationCOACode      *string           `json:"donation_coa_code,omitempty"`
	Subtotal             decimal.Decimal   `json:"subtotal"`
	DiscountAmount       decimal.Decimal   `json:"discount_amount"`
	TaxAmount            decimal.Decimal   `json:"tax_amount"`
	AdditionalCostAmount decimal.Decimal   `json:"additional_cost_amount"`
	TotalAmount          decimal.Decimal   `json:"total_amount"`
	Status               DocStatus         `json:"status"`
	JournalEntryID       *string           `json:"journal_entry_id,omitempty"`
	PostedAt             *time.Time        `json:"posted_at,omitempty"`
	PostedBy             *string           `json:"posted_by,omitempty"`
	Notes                *string           `json:"notes,omitempty"`
	Items                []GRNItemResponse `json:"items,omitempty"`
	CreatedAt            time.Time         `json:"created_at"`
	CreatedBy            string            `json:"created_by"`
}

// ReturnItemRequest adalah input satu baris barang untuk draf Purchase Return.
type ReturnItemRequest struct {
	GRNItemID   *string         `json:"grn_item_id"`
	ItemID      string          `json:"item_id" binding:"required"`
	UnitID      string          `json:"unit_id"`
	ReturnQty   decimal.Decimal `json:"return_qty" binding:"required"`
	BatchNumber string          `json:"batch_number" binding:"required"`
	ExpiredDate string          `json:"expired_date" binding:"required"`
}

// CreateReturnRequest adalah payload HTTP untuk membuat draf Purchase Return ke PBF.
type CreateReturnRequest struct {
	SupplierID     string              `json:"supplier_id" binding:"required"`
	GoodsReceiptID *string             `json:"goods_receipt_id"`
	StorageID      string              `json:"storage_id" binding:"required"`
	ReturnDate     string              `json:"return_date" binding:"required"`
	Reason         string              `json:"reason" binding:"required"`
	CreditCOACode  string              `json:"credit_coa_code"`
	Items          []ReturnItemRequest `json:"items" binding:"required,min=1,max=200"`
}

// ReturnItemResponse adalah kontrak JSON satu baris item retur pembelian.
type ReturnItemResponse struct {
	ID               string          `json:"id"`
	GRNItemID        *string         `json:"grn_item_id,omitempty"`
	ItemID           string          `json:"item_id"`
	UnitID           string          `json:"unit_id"`
	UnitName         string          `json:"unit_name"`
	ConversionFactor decimal.Decimal `json:"conversion_factor"`
	ReturnQty        decimal.Decimal `json:"return_qty"`
	BaseQty          decimal.Decimal `json:"base_qty"`
	BatchNumber      string          `json:"batch_number"`
	ExpiredDate      string          `json:"expired_date"`
	UnitHPPSnapshot  decimal.Decimal `json:"unit_hpp_snapshot"`
	LineTotal        decimal.Decimal `json:"line_total"`
	StockBatchID     *string         `json:"stock_batch_id,omitempty"`
	StockMovementID  *string         `json:"stock_movement_id,omitempty"`
}

// ReturnResponse adalah kontrak JSON dokumen Purchase Return.
type ReturnResponse struct {
	ID             string               `json:"id"`
	ReturnNumber   string               `json:"return_number"`
	SupplierID     string               `json:"supplier_id"`
	GoodsReceiptID *string              `json:"goods_receipt_id,omitempty"`
	StorageID      string               `json:"storage_id"`
	ReturnDate     string               `json:"return_date"`
	Reason         string               `json:"reason"`
	CreditCOACode  string               `json:"credit_coa_code"`
	TotalAmount    decimal.Decimal      `json:"total_amount"`
	Status         DocStatus            `json:"status"`
	JournalEntryID *string              `json:"journal_entry_id,omitempty"`
	PostedAt       *time.Time           `json:"posted_at,omitempty"`
	PostedBy       *string              `json:"posted_by,omitempty"`
	Items          []ReturnItemResponse `json:"items,omitempty"`
	CreatedAt      time.Time            `json:"created_at"`
	CreatedBy      string               `json:"created_by"`
}

// ToGRNResponse memetakan GoodsReceipt menjadi GRNResponse.
func ToGRNResponse(g *GoodsReceipt) GRNResponse {
	items := make([]GRNItemResponse, len(g.Items))
	for i := range g.Items {
		it := &g.Items[i]
		var expStr *string
		if it.ExpiredDate != nil {
			s := it.ExpiredDate.Format("2006-01-02")
			expStr = &s
		}
		items[i] = GRNItemResponse{
			ID:               it.ID,
			POItemID:         it.POItemID,
			ItemID:           it.ItemID,
			ItemType:         it.ItemType,
			UnitID:           it.UnitID,
			UnitName:         it.UnitName,
			ConversionFactor: it.ConversionFactor,
			ReceivedQty:      it.ReceivedQty,
			InvoicedQty:      it.InvoicedQty,
			BaseQty:          it.BaseQty,
			BatchNumber:      it.BatchNumber,
			ExpiredDate:      expStr,
			IsBonus:          it.IsBonus,
			UnitHNA:          it.UnitHNA,
			UnitPrice:        it.UnitPrice,
			DiscountAmount:   it.DiscountAmount,
			Discount2Amount:  it.Discount2Amount,
			TaxAmount:        it.TaxAmount,
			LineTotal:        it.LineTotal,
			BaseHPP:          it.BaseHPP,
			StockBatchID:     it.StockBatchID,
			StockMovementID:  it.StockMovementID,
			SerialNumber:     it.SerialNumber,
		}
	}
	return GRNResponse{
		ID:                   g.ID,
		GRNNumber:            g.GRNNumber,
		ReceiptType:          g.EffectiveReceiptType(),
		PurchaseOrderID:      g.PurchaseOrderID,
		SupplierID:           g.SupplierID,
		DonorName:            g.DonorName,
		StorageID:            g.StorageID,
		DeliveryNoteNumber:   g.DeliveryNoteNumber,
		ReceivedDate:         g.ReceivedDate.Format("2006-01-02"),
		IsTaxCapitalized:     g.IsTaxCapitalized,
		GRIRCOACode:          g.GRIRCOACode,
		CashCOACode:          g.CashCOACode,
		DonationCOACode:      g.DonationCOACode,
		Subtotal:             g.Subtotal,
		DiscountAmount:       g.DiscountAmount,
		TaxAmount:            g.TaxAmount,
		AdditionalCostAmount: g.AdditionalCostAmount,
		TotalAmount:          g.TotalAmount,
		Status:               g.Status,
		JournalEntryID:       g.JournalEntryID,
		PostedAt:             g.PostedAt,
		PostedBy:             g.PostedBy,
		Notes:                g.Notes,
		Items:                items,
		CreatedAt:            g.CreatedAt,
		CreatedBy:            g.CreatedBy,
	}
}

// ToReturnResponse memetakan PurchaseReturn menjadi ReturnResponse.
func ToReturnResponse(r *PurchaseReturn) ReturnResponse {
	items := make([]ReturnItemResponse, len(r.Items))
	for i := range r.Items {
		it := &r.Items[i]
		items[i] = ReturnItemResponse{
			ID:               it.ID,
			GRNItemID:        it.GRNItemID,
			ItemID:           it.ItemID,
			UnitID:           it.UnitID,
			UnitName:         it.UnitName,
			ConversionFactor: it.ConversionFactor,
			ReturnQty:        it.ReturnQty,
			BaseQty:          it.BaseQty,
			BatchNumber:      it.BatchNumber,
			ExpiredDate:      it.ExpiredDate.Format("2006-01-02"),
			UnitHPPSnapshot:  it.UnitHPPSnapshot,
			LineTotal:        it.LineTotal,
			StockBatchID:     it.StockBatchID,
			StockMovementID:  it.StockMovementID,
		}
	}
	return ReturnResponse{
		ID:             r.ID,
		ReturnNumber:   r.ReturnNumber,
		SupplierID:     r.SupplierID,
		GoodsReceiptID: r.GoodsReceiptID,
		StorageID:      r.StorageID,
		ReturnDate:     r.ReturnDate.Format("2006-01-02"),
		Reason:         r.Reason,
		CreditCOACode:  r.CreditCOACode,
		TotalAmount:    r.TotalAmount,
		Status:         r.Status,
		JournalEntryID: r.JournalEntryID,
		PostedAt:       r.PostedAt,
		PostedBy:       r.PostedBy,
		Items:          items,
		CreatedAt:      r.CreatedAt,
		CreatedBy:      r.CreatedBy,
	}
}
