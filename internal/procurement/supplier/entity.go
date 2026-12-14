package supplier

import (
	"errors"
	"time"
	"uuid"

	"gorm.io/gorm"
)

// SupplierType merepresentasikan kategori pemasok rumah sakit.
type SupplierType string

const (
	SupplierTypePBFFarmasi SupplierType = "PBF_FARMASI"
	SupplierTypeAlkes      SupplierType = "ALKES"
	SupplierTypeUmum       SupplierType = "UMUM"
	SupplierTypeJasa       SupplierType = "JASA"
)

// IsValid memeriksa apakah tipe supplier valid.
func (t SupplierType) IsValid() bool {
	switch t {
	case SupplierTypePBFFarmasi, SupplierTypeAlkes, SupplierTypeUmum, SupplierTypeJasa:
		return true
	default:
		return false
	}
}

var (
	ErrSupplierNotFound          = errors.New("supplier tidak ditemukan")
	ErrSupplierCodeAlreadyExists = errors.New("kode supplier sudah digunakan")
	ErrInvalidSupplierType       = errors.New("tipe supplier tidak valid (pilihan: PBF_FARMASI, ALKES, UMUM, JASA)")
	ErrPBFLicenseRequired        = errors.New("nomor izin PBF/CDOB wajib diisi untuk supplier bertipe PBF_FARMASI")
	ErrInvalidPaymentTerm        = errors.New("termin pembayaran (payment_term_days) tidak boleh negatif")
	ErrSupplierHasActivePO       = errors.New("supplier tidak dapat dihapus karena masih memiliki Purchase Order aktif")
	ErrInvalidSupplierInput      = errors.New("kode dan nama supplier wajib diisi")
	ErrInvalidDateFormat         = errors.New("format tanggal tidak valid (harus YYYY-MM-DD)")
)

// Supplier adalah entitas master pemasok / PBF rumah sakit.
type Supplier struct {
	ID                string         `gorm:"primaryKey;size:36"`
	Code              string         `gorm:"size:50;not null;uniqueIndex:idx_suppliers_code,where:deleted_at IS NULL"`
	Name              string         `gorm:"size:200;not null"`
	SupplierType      SupplierType   `gorm:"size:30;not null"`
	NPWP              *string        `gorm:"column:npwp;size:30"`
	PBFLicenseNumber  *string        `gorm:"column:pbf_license_number;size:100"`
	PBFLicenseExpiry  *time.Time     `gorm:"column:pbf_license_expiry;type:date"`
	IsPKP             bool           `gorm:"column:is_pkp;not null;default:false"`
	PaymentTermDays   int            `gorm:"not null;default:30"`
	PayableCOACode    string         `gorm:"column:payable_coa_code;size:50;not null"`
	Phone             *string        `gorm:"size:50"`
	Email             *string        `gorm:"size:150"`
	Address           *string        `gorm:"type:text"`
	BankName          *string        `gorm:"size:100"`
	BankAccountNumber *string        `gorm:"size:50"`
	BankAccountHolder *string        `gorm:"size:150"`
	IsActive          bool           `gorm:"not null;default:true"`
	CreatedAt         time.Time      `gorm:"not null;default:CURRENT_TIMESTAMP"`
	CreatedBy         string         `gorm:"size:50;not null;default:'SYSTEM'"`
	UpdatedAt         time.Time      `gorm:"not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy         string         `gorm:"size:50;not null;default:'SYSTEM'"`
	DeletedAt         gorm.DeletedAt `gorm:"index"`
	DeletedBy         *string        `gorm:"size:50"`
}

// TableName mengembalikan nama tabel suppliers.
func (Supplier) TableName() string {
	return "suppliers"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (s *Supplier) BeforeCreate(_ *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.NewV7().String()
	}
	return nil
}

// SupplierSummary adalah DTO ringkas untuk kontrak baca antar sub-domain procurement.
type SupplierSummary struct {
	ID              string
	Code            string
	Name            string
	SupplierType    SupplierType
	IsPKP           bool
	PaymentTermDays int
	PayableCOACode  string
	IsActive        bool
}
