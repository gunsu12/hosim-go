package supplier

import (
	"time"

	"github.com/shopspring/decimal"
)

// ListParams memuat filter pencarian dan paginasi daftar supplier.
type ListParams struct {
	Search       string
	SupplierType *SupplierType
	IsActive     *bool
	Page         int
	Limit        int
}

// CreateSupplierRequest adalah payload HTTP untuk membuat supplier/PBF baru.
type CreateSupplierRequest struct {
	Code              string       `json:"code" binding:"required"`
	Name              string       `json:"name" binding:"required"`
	SupplierType      SupplierType `json:"supplier_type" binding:"required"`
	NPWP              *string      `json:"npwp"`
	PBFLicenseNumber  *string      `json:"pbf_license_number"`
	PBFLicenseExpiry  *string      `json:"pbf_license_expiry"`
	IsPKP             bool         `json:"is_pkp"`
	PaymentTermDays   *int         `json:"payment_term_days"`
	PayableCOACode    string       `json:"payable_coa_code"`
	Phone             *string      `json:"phone"`
	Email             *string      `json:"email"`
	Address           *string      `json:"address"`
	BankName          *string      `json:"bank_name"`
	BankAccountNumber *string      `json:"bank_account_number"`
	BankAccountHolder *string      `json:"bank_account_holder"`
	IsActive          *bool        `json:"is_active"`
}

// UpdateSupplierRequest adalah payload HTTP untuk memperbarui data supplier/PBF.
type UpdateSupplierRequest struct {
	Code              string       `json:"code" binding:"required"`
	Name              string       `json:"name" binding:"required"`
	SupplierType      SupplierType `json:"supplier_type" binding:"required"`
	NPWP              *string      `json:"npwp"`
	PBFLicenseNumber  *string      `json:"pbf_license_number"`
	PBFLicenseExpiry  *string      `json:"pbf_license_expiry"`
	IsPKP             bool         `json:"is_pkp"`
	PaymentTermDays   *int         `json:"payment_term_days"`
	PayableCOACode    string       `json:"payable_coa_code"`
	Phone             *string      `json:"phone"`
	Email             *string      `json:"email"`
	Address           *string      `json:"address"`
	BankName          *string      `json:"bank_name"`
	BankAccountNumber *string      `json:"bank_account_number"`
	BankAccountHolder *string      `json:"bank_account_holder"`
	IsActive          *bool        `json:"is_active"`
}

// SupplierResponse adalah kontrak response JSON master supplier.
type SupplierResponse struct {
	ID                string       `json:"id"`
	Code              string       `json:"code"`
	Name              string       `json:"name"`
	SupplierType      SupplierType `json:"supplier_type"`
	NPWP              *string      `json:"npwp,omitempty"`
	PBFLicenseNumber  *string      `json:"pbf_license_number,omitempty"`
	PBFLicenseExpiry  *string      `json:"pbf_license_expiry,omitempty"`
	IsPKP             bool         `json:"is_pkp"`
	PaymentTermDays   int          `json:"payment_term_days"`
	PayableCOACode    string       `json:"payable_coa_code"`
	Phone             *string      `json:"phone,omitempty"`
	Email             *string      `json:"email,omitempty"`
	Address           *string      `json:"address,omitempty"`
	BankName          *string      `json:"bank_name,omitempty"`
	BankAccountNumber *string      `json:"bank_account_number,omitempty"`
	BankAccountHolder *string      `json:"bank_account_holder,omitempty"`
	IsActive          bool         `json:"is_active"`
	CreatedAt         time.Time    `json:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at"`
}

// ToResponse memetakan entity Supplier menjadi SupplierResponse.
func ToResponse(s *Supplier) SupplierResponse {
	var expStr *string
	if s.PBFLicenseExpiry != nil {
		formatted := s.PBFLicenseExpiry.Format("2006-01-02")
		expStr = &formatted
	}
	return SupplierResponse{
		ID:                s.ID,
		Code:              s.Code,
		Name:              s.Name,
		SupplierType:      s.SupplierType,
		NPWP:              s.NPWP,
		PBFLicenseNumber:  s.PBFLicenseNumber,
		PBFLicenseExpiry:  expStr,
		IsPKP:             s.IsPKP,
		PaymentTermDays:   s.PaymentTermDays,
		PayableCOACode:    s.PayableCOACode,
		Phone:             s.Phone,
		Email:             s.Email,
		Address:           s.Address,
		BankName:          s.BankName,
		BankAccountNumber: s.BankAccountNumber,
		BankAccountHolder: s.BankAccountHolder,
		IsActive:          s.IsActive,
		CreatedAt:         s.CreatedAt,
		UpdatedAt:         s.UpdatedAt,
	}
}

// SupplierItemListParams memuat filter pencarian & paginasi daftar katalog harga supplier item.
type SupplierItemListParams struct {
	SupplierID  string
	ItemID      string
	IsPreferred *bool
	IsActive    *bool
	Search      string
	Page        int
	Limit       int
}

// UpsertSupplierItemRequest adalah payload HTTP untuk membuat/memperbarui katalog harga item dari supplier.
type UpsertSupplierItemRequest struct {
	SupplierID       string           `json:"supplier_id" binding:"required"`
	ItemID           string           `json:"item_id" binding:"required"`
	UnitID           *string          `json:"unit_id"`
	SupplierItemCode *string          `json:"supplier_item_code"`
	SupplierItemName *string          `json:"supplier_item_name"`
	UnitPrice        decimal.Decimal  `json:"unit_price"`
	Discount1Percent decimal.Decimal  `json:"discount_1_percent"`
	Discount2Percent decimal.Decimal  `json:"discount_2_percent"`
	LeadTimeDays     *int             `json:"lead_time_days"`
	MinOrderQty      *decimal.Decimal `json:"min_order_qty"`
	IsPreferred      bool             `json:"is_preferred"`
	IsActive         *bool            `json:"is_active"`
	LastQuotedDate   *string          `json:"last_quoted_date"`
	Notes            *string          `json:"notes"`
}

// SupplierItemResponse adalah response JSON katalog harga item per supplier.
type SupplierItemResponse struct {
	ID               string          `json:"id"`
	SupplierID       string          `json:"supplier_id"`
	SupplierCode     string          `json:"supplier_code,omitempty"`
	SupplierName     string          `json:"supplier_name,omitempty"`
	ItemID           string          `json:"item_id"`
	ItemCode         string          `json:"item_code,omitempty"`
	ItemName         string          `json:"item_name,omitempty"`
	UnitID           *string         `json:"unit_id,omitempty"`
	SupplierItemCode *string         `json:"supplier_item_code,omitempty"`
	SupplierItemName *string         `json:"supplier_item_name,omitempty"`
	UnitPrice        decimal.Decimal `json:"unit_price"`
	Discount1Percent decimal.Decimal `json:"discount_1_percent"`
	Discount2Percent decimal.Decimal `json:"discount_2_percent"`
	LeadTimeDays     int             `json:"lead_time_days"`
	MinOrderQty      decimal.Decimal `json:"min_order_qty"`
	IsPreferred      bool            `json:"is_preferred"`
	IsActive         bool            `json:"is_active"`
	LastQuotedDate   *string         `json:"last_quoted_date,omitempty"`
	Notes            *string         `json:"notes,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

// ToSupplierItemResponse memetakan entity SupplierItem menjadi SupplierItemResponse.
func ToSupplierItemResponse(si *SupplierItem) SupplierItemResponse {
	var quotedStr *string
	if si.LastQuotedDate != nil {
		formatted := si.LastQuotedDate.Format("2006-01-02")
		quotedStr = &formatted
	}
	return SupplierItemResponse{
		ID:               si.ID,
		SupplierID:       si.SupplierID,
		ItemID:           si.ItemID,
		UnitID:           si.UnitID,
		SupplierItemCode: si.SupplierItemCode,
		SupplierItemName: si.SupplierItemName,
		UnitPrice:        si.UnitPrice,
		Discount1Percent: si.Discount1Percent,
		Discount2Percent: si.Discount2Percent,
		LeadTimeDays:     si.LeadTimeDays,
		MinOrderQty:      si.MinOrderQty,
		IsPreferred:      si.IsPreferred,
		IsActive:         si.IsActive,
		LastQuotedDate:   quotedStr,
		Notes:            si.Notes,
		CreatedAt:        si.CreatedAt,
		UpdatedAt:        si.UpdatedAt,
	}
}
