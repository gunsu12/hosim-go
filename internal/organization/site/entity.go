package site

import (
	"regexp"
	"strings"
	"time"
	"uuid"

	"gorm.io/gorm"
)

const (
	// DefaultSiteID adalah ID deterministik site default yang dibuat pada migrasi awal.
	DefaultSiteID = "01900000-0000-7000-8000-000000000001"
	// DefaultSiteCode adalah kode 4 karakter site default.
	DefaultSiteCode = "RS01"
	// DefaultTimezone adalah zona waktu operasional bawaan.
	DefaultTimezone = "Asia/Jakarta"
)

// SiteType merepresentasikan jenis fasilitas pelayanan kesehatan.
type SiteType string

const (
	SiteTypeRSU    SiteType = "RSU"
	SiteTypeRSIA   SiteType = "RSIA"
	SiteTypeRSK    SiteType = "RSK"
	SiteTypeKlinik SiteType = "KLINIK"
)

// IsValid memeriksa apakah tipe site termasuk daftar yang diizinkan.
func (t SiteType) IsValid() bool {
	switch t {
	case SiteTypeRSU, SiteTypeRSIA, SiteTypeRSK, SiteTypeKlinik:
		return true
	default:
		return false
	}
}

// HospitalClass merepresentasikan kelas rumah sakit sesuai standar Kemenkes.
type HospitalClass string

const (
	HospitalClassA        HospitalClass = "A"
	HospitalClassB        HospitalClass = "B"
	HospitalClassC        HospitalClass = "C"
	HospitalClassD        HospitalClass = "D"
	HospitalClassNonKelas HospitalClass = "NON_KELAS"
)

// IsValid memeriksa apakah kelas rumah sakit valid.
func (c HospitalClass) IsValid() bool {
	switch c {
	case HospitalClassA, HospitalClassB, HospitalClassC, HospitalClassD, HospitalClassNonKelas:
		return true
	default:
		return false
	}
}

var siteCodeRegex = regexp.MustCompile(`^[A-Z0-9]{4}$`)

// ValidateSiteCode menormalisasi dan memvalidasi kode site tepat 4 karakter [A-Z0-9].
func ValidateSiteCode(raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if !siteCodeRegex.MatchString(code) {
		return "", ErrInvalidSiteCode
	}
	return code, nil
}

// Site merepresentasikan unit usaha rumah sakit / fasyankes dalam 1 perusahaan.
type Site struct {
	ID                string         `gorm:"primaryKey;size:36" json:"id"`
	Code              string         `gorm:"size:4;not null" json:"code"`
	Name              string         `gorm:"size:150;not null" json:"name"`
	SiteType          SiteType       `gorm:"column:site_type;size:20;not null" json:"site_type"`
	HospitalClass     HospitalClass  `gorm:"column:hospital_class;size:20;not null" json:"hospital_class"`
	KemenkesCode      *string        `gorm:"column:kemenkes_code;size:30" json:"kemenkes_code,omitempty"`
	BPJSPPKCode       *string        `gorm:"column:bpjs_ppk_code;size:30" json:"bpjs_ppk_code,omitempty"`
	IHSOrganizationID *string        `gorm:"column:ihs_organization_id;size:100" json:"ihs_organization_id,omitempty"`
	NPWP              *string        `gorm:"column:npwp;size:30" json:"npwp,omitempty"`
	Address           *string        `gorm:"column:address;type:text" json:"address,omitempty"`
	City              *string        `gorm:"column:city;size:100" json:"city,omitempty"`
	Province          *string        `gorm:"column:province;size:100" json:"province,omitempty"`
	Phone             *string        `gorm:"column:phone;size:30" json:"phone,omitempty"`
	Email             *string        `gorm:"column:email;size:120" json:"email,omitempty"`
	Timezone          string         `gorm:"column:timezone;size:50;not null;default:'Asia/Jakarta'" json:"timezone"`
	IsDefault         bool           `gorm:"column:is_default;not null;default:false" json:"is_default"`
	IsActive          bool           `gorm:"column:is_active;not null;default:true" json:"is_active"`
	CreatedAt         time.Time      `gorm:"default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt         time.Time      `gorm:"default:CURRENT_TIMESTAMP" json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`
	CreatedBy         string         `gorm:"default:'SYSTEM'" json:"-"`
	UpdatedBy         string         `gorm:"default:'SYSTEM'" json:"-"`
	DeletedBy         *string        `json:"-"`
}

func (Site) TableName() string {
	return "sites"
}

func (s *Site) BeforeCreate(tx *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.NewV7().String()
	}
	return nil
}
