package supplier

import "time"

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
