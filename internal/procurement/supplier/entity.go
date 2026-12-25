package supplier

import (
	"errors"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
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
	ErrSupplierItemNotFound      = errors.New("data katalog harga supplier item tidak ditemukan")
	ErrDuplicateSupplierItem     = errors.New("kombinasi supplier dan item ini sudah terdaftar pada katalog harga")
	ErrInvalidDiscountPercent    = errors.New("persentase diskon harus berada antara 0 sampai 100")
	ErrInvalidMinOrderQty        = errors.New("minimal kuantitas order (min_order_qty) harus lebih besar dari nol")
	ErrInvalidLeadTime           = errors.New("lead time tidak boleh negatif")
	ErrInvalidUnitPrice          = errors.New("harga satuan supplier item tidak boleh negatif")
)

// Supplier adalah entitas master pemasok / PBF rumah sakit.
type Supplier struct {
	ID                string         `gorm:"primaryKey;size:36"`
	SiteID            string         `gorm:"size:36;not null;index;uniqueIndex:idx_suppliers_site_code,where:deleted_at IS NULL"`
	Code              string         `gorm:"size:50;not null;uniqueIndex:idx_suppliers_site_code,where:deleted_at IS NULL"`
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

// SupplierItem adalah entitas katalog harga & lead time per supplier untuk item RS (Pricelist PBF).
type SupplierItem struct {
	ID               string          `gorm:"primaryKey;size:36"`
	SiteID           string          `gorm:"size:36;not null;index;uniqueIndex:uq_supplier_items_site_supplier_item,where:deleted_at IS NULL"`
	SupplierID       string          `gorm:"size:36;not null;uniqueIndex:uq_supplier_items_site_supplier_item,where:deleted_at IS NULL"`
	ItemID           string          `gorm:"size:36;not null;uniqueIndex:uq_supplier_items_site_supplier_item,where:deleted_at IS NULL;index"`
	UnitID           *string         `gorm:"size:36"`
	SupplierItemCode *string         `gorm:"size:100"`
	SupplierItemName *string         `gorm:"size:200"`
	UnitPrice        decimal.Decimal `gorm:"type:numeric(18,2);not null;default:0"`
	Discount1Percent decimal.Decimal `gorm:"column:discount_1_percent;type:numeric(5,2);not null;default:0"`
	Discount2Percent decimal.Decimal `gorm:"column:discount_2_percent;type:numeric(5,2);not null;default:0"`
	LeadTimeDays     int             `gorm:"not null;default:3"`
	MinOrderQty      decimal.Decimal `gorm:"type:numeric(15,4);not null;default:1"`
	IsPreferred      bool            `gorm:"not null;default:false"`
	IsActive         bool            `gorm:"not null;default:true"`
	LastQuotedDate   *time.Time      `gorm:"type:date"`
	Notes            *string         `gorm:"type:text"`
	CreatedAt        time.Time       `gorm:"not null;default:CURRENT_TIMESTAMP"`
	CreatedBy        string          `gorm:"size:50;not null;default:'SYSTEM'"`
	UpdatedAt        time.Time       `gorm:"not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy        string          `gorm:"size:50;not null;default:'SYSTEM'"`
	DeletedAt        gorm.DeletedAt  `gorm:"index"`
	DeletedBy        *string         `gorm:"size:50"`
}

// TableName mengembalikan nama tabel supplier_items.
func (SupplierItem) TableName() string {
	return "supplier_items"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (si *SupplierItem) BeforeCreate(_ *gorm.DB) error {
	if si.ID == "" {
		si.ID = uuid.NewV7().String()
	}
	return nil
}

// SupplierItemQuote adalah kontrak baca ringkas harga preferensi & kode item supplier untuk modul PR/PO.
type SupplierItemQuote struct {
	SupplierItemID   string
	SupplierID       string
	SupplierCode     string
	SupplierName     string
	ItemID           string
	UnitID           *string
	SupplierItemCode *string
	SupplierItemName *string
	UnitPrice        decimal.Decimal
	Discount1Percent decimal.Decimal
	Discount2Percent decimal.Decimal
	LeadTimeDays     int
	MinOrderQty      decimal.Decimal
	IsPreferred      bool
}
