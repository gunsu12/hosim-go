package site

import "time"

// ListParams memuat filter dan paginasi daftar site.
type ListParams struct {
	Page     int
	Limit    int
	Search   string
	SiteType string
	IsActive *bool
}

// CreateSiteRequest adalah DTO HTTP untuk pembuatan site baru.
type CreateSiteRequest struct {
	Code              string        `json:"code" binding:"required,len=4"`
	Name              string        `json:"name" binding:"required,max=150"`
	SiteType          SiteType      `json:"site_type" binding:"required,max=20"`
	HospitalClass     HospitalClass `json:"hospital_class" binding:"required,max=20"`
	KemenkesCode      *string       `json:"kemenkes_code" binding:"omitempty,max=30"`
	BPJSPPKCode       *string       `json:"bpjs_ppk_code" binding:"omitempty,max=30"`
	IHSOrganizationID *string       `json:"ihs_organization_id" binding:"omitempty,max=100"`
	NPWP              *string       `json:"npwp" binding:"omitempty,max=30"`
	Address           *string       `json:"address"`
	City              *string       `json:"city" binding:"omitempty,max=100"`
	Province          *string       `json:"province" binding:"omitempty,max=100"`
	Phone             *string       `json:"phone" binding:"omitempty,max=30"`
	Email             *string       `json:"email" binding:"omitempty,max=120"`
	Timezone          string        `json:"timezone" binding:"omitempty,max=50"`
	IsDefault         *bool         `json:"is_default"`
	IsActive          *bool         `json:"is_active"`
}

// UpdateSiteRequest adalah DTO HTTP untuk pembaruan profil site.
type UpdateSiteRequest struct {
	Code              string        `json:"code" binding:"required,len=4"`
	Name              string        `json:"name" binding:"required,max=150"`
	SiteType          SiteType      `json:"site_type" binding:"required,max=20"`
	HospitalClass     HospitalClass `json:"hospital_class" binding:"required,max=20"`
	KemenkesCode      *string       `json:"kemenkes_code" binding:"omitempty,max=30"`
	BPJSPPKCode       *string       `json:"bpjs_ppk_code" binding:"omitempty,max=30"`
	IHSOrganizationID *string       `json:"ihs_organization_id" binding:"omitempty,max=100"`
	NPWP              *string       `json:"npwp" binding:"omitempty,max=30"`
	Address           *string       `json:"address"`
	City              *string       `json:"city" binding:"omitempty,max=100"`
	Province          *string       `json:"province" binding:"omitempty,max=100"`
	Phone             *string       `json:"phone" binding:"omitempty,max=30"`
	Email             *string       `json:"email" binding:"omitempty,max=120"`
	Timezone          string        `json:"timezone" binding:"omitempty,max=50"`
	IsDefault         *bool         `json:"is_default"`
	IsActive          *bool         `json:"is_active"`
}

// SiteResponse adalah kontrak API publik untuk data site tanpa kredensial rahasia.
type SiteResponse struct {
	ID                string        `json:"id"`
	Code              string        `json:"code"`
	Name              string        `json:"name"`
	SiteType          SiteType      `json:"site_type"`
	HospitalClass     HospitalClass `json:"hospital_class"`
	KemenkesCode      *string       `json:"kemenkes_code,omitempty"`
	BPJSPPKCode       *string       `json:"bpjs_ppk_code,omitempty"`
	IHSOrganizationID *string       `json:"ihs_organization_id,omitempty"`
	NPWP              *string       `json:"npwp,omitempty"`
	Address           *string       `json:"address,omitempty"`
	City              *string       `json:"city,omitempty"`
	Province          *string       `json:"province,omitempty"`
	Phone             *string       `json:"phone,omitempty"`
	Email             *string       `json:"email,omitempty"`
	Timezone          string        `json:"timezone"`
	IsDefault         bool          `json:"is_default"`
	IsActive          bool          `json:"is_active"`
	CreatedAt         time.Time     `json:"created_at"`
	UpdatedAt         time.Time     `json:"updated_at"`
}

// ToSiteResponse memetakan entity Site ke SiteResponse.
func ToSiteResponse(s *Site) SiteResponse {
	if s == nil {
		return SiteResponse{}
	}
	return SiteResponse{
		ID:                s.ID,
		Code:              s.Code,
		Name:              s.Name,
		SiteType:          s.SiteType,
		HospitalClass:     s.HospitalClass,
		KemenkesCode:      s.KemenkesCode,
		BPJSPPKCode:       s.BPJSPPKCode,
		IHSOrganizationID: s.IHSOrganizationID,
		NPWP:              s.NPWP,
		Address:           s.Address,
		City:              s.City,
		Province:          s.Province,
		Phone:             s.Phone,
		Email:             s.Email,
		Timezone:          s.Timezone,
		IsDefault:         s.IsDefault,
		IsActive:          s.IsActive,
		CreatedAt:         s.CreatedAt,
		UpdatedAt:         s.UpdatedAt,
	}
}

// CloneSetupRequest adalah DTO HTTP untuk menyalin master setup dasar antar-site.
type CloneSetupRequest struct {
	SourceSiteID          string `json:"source_site_id" binding:"required"`
	CloneCOA              bool   `json:"clone_coa"`
	CloneItemCategories   bool   `json:"clone_item_categories"`
	CloneProductLines     bool   `json:"clone_product_lines"`
	CloneItems            bool   `json:"clone_items"`
	CloneTariffComponents bool   `json:"clone_tariff_components"`
}

// CloneSetupEntityCount merangkum jumlah record yang berhasil disalin & dilewati (idempoten).
type CloneSetupEntityCount struct {
	Copied  int `json:"copied"`
	Skipped int `json:"skipped"`
}

// CloneSetupResult adalah ringkasan hasil penyalinan master setup antar-site.
type CloneSetupResult struct {
	SourceSiteID     string                `json:"source_site_id"`
	TargetSiteID     string                `json:"target_site_id"`
	COA              CloneSetupEntityCount `json:"coa"`
	ItemCategories   CloneSetupEntityCount `json:"item_categories"`
	ProductLines     CloneSetupEntityCount `json:"product_lines"`
	Items            CloneSetupEntityCount `json:"items"`
	TariffComponents CloneSetupEntityCount `json:"tariff_components"`
}
