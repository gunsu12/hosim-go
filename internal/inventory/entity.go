package inventory

import (
	"time"
	"uuid"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// StockBalance merepresentasikan saldo stok agregat per item pada satu lokasi gudang/depo.
type StockBalance struct {
	ID               string          `gorm:"primaryKey;size:36"`
	SiteID           string          `gorm:"column:site_id;size:36;not null;uniqueIndex:uq_stock_balances_site_storage_item"`
	StorageID        string          `gorm:"size:36;not null;uniqueIndex:uq_stock_balances_site_storage_item"`
	ItemID           string          `gorm:"size:36;not null;uniqueIndex:uq_stock_balances_site_storage_item"`
	Quantity         decimal.Decimal `gorm:"type:numeric(15,4);not null;default:0"`
	ReservedQuantity decimal.Decimal `gorm:"type:numeric(15,4);not null;default:0"`
	MinStock         decimal.Decimal `gorm:"type:numeric(15,4);not null;default:0"`
	MaxStock         decimal.Decimal `gorm:"type:numeric(15,4);not null;default:0"`
	CreatedAt        time.Time       `gorm:"not null;default:CURRENT_TIMESTAMP"`
	CreatedBy        string          `gorm:"size:50;not null;default:'SYSTEM'"`
	UpdatedAt        time.Time       `gorm:"not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy        string          `gorm:"size:50;not null;default:'SYSTEM'"`

	Batches []StockBatch `gorm:"foreignKey:StockBalanceID;references:ID"`
}

// TableName mengembalikan nama tabel stock_balances.
func (StockBalance) TableName() string {
	return "stock_balances"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (b *StockBalance) BeforeCreate(_ *gorm.DB) error {
	if b.ID == "" {
		b.ID = uuid.NewV7().String()
	}
	return nil
}

// AvailableQuantity menghitung kuantitas stok bebas yang dapat diresepkan/dikeluarkan tanpa mengganggu booking.
func (b *StockBalance) AvailableQuantity() decimal.Decimal {
	return b.Quantity.Sub(b.ReservedQuantity)
}

// StockBatch merepresentasikan detail stok fisik per nomor batch dan tanggal kedaluwarsa (FEFO).
type StockBatch struct {
	ID             string          `gorm:"primaryKey;size:36"`
	StockBalanceID string          `gorm:"size:36;not null;uniqueIndex:uq_stock_batches_balance_batch_exp"`
	BatchNumber    string          `gorm:"size:50;not null;uniqueIndex:uq_stock_batches_balance_batch_exp"`
	ExpiredDate    time.Time       `gorm:"type:date;not null;uniqueIndex:uq_stock_batches_balance_batch_exp"`
	Quantity       decimal.Decimal `gorm:"type:numeric(15,4);not null;default:0"`
	HNA            decimal.Decimal `gorm:"column:hna;type:numeric(18,2);not null;default:0"`
	PurchasePrice  decimal.Decimal `gorm:"type:numeric(18,4);not null;default:0"`
	IsActive       bool            `gorm:"not null;default:true"`
	CreatedAt      time.Time       `gorm:"not null;default:CURRENT_TIMESTAMP"`
	CreatedBy      string          `gorm:"size:50;not null;default:'SYSTEM'"`
	UpdatedAt      time.Time       `gorm:"not null;default:CURRENT_TIMESTAMP"`
	UpdatedBy      string          `gorm:"size:50;not null;default:'SYSTEM'"`
}

// TableName mengembalikan nama tabel stock_batches.
func (StockBatch) TableName() string {
	return "stock_batches"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (b *StockBatch) BeforeCreate(_ *gorm.DB) error {
	if b.ID == "" {
		b.ID = uuid.NewV7().String()
	}
	return nil
}

// StockMovement merepresentasikan kartu stok append-only yang mencatat seluruh mutasi barang.
type StockMovement struct {
	ID                string          `gorm:"primaryKey;size:36"`
	StockBalanceID    string          `gorm:"size:36;not null;index"`
	StockBatchID      *string         `gorm:"size:36;index"`
	MovementType      MovementType    `gorm:"size:30;not null"`
	Quantity          decimal.Decimal `gorm:"type:numeric(15,4);not null"`
	BalanceBefore     decimal.Decimal `gorm:"type:numeric(15,4);not null"`
	BalanceAfter      decimal.Decimal `gorm:"type:numeric(15,4);not null"`
	UnitPurchasePrice decimal.Decimal `gorm:"type:numeric(18,4);not null;default:0"`
	ReferenceType     ReferenceType   `gorm:"size:50;not null"`
	ReferenceID       string          `gorm:"size:36;not null"`
	Notes             *string         `gorm:"type:text"`
	CreatedAt         time.Time       `gorm:"not null;default:CURRENT_TIMESTAMP"`
	CreatedBy         string          `gorm:"size:50;not null;default:'SYSTEM'"`
}

// TableName mengembalikan nama tabel stock_movements.
func (StockMovement) TableName() string {
	return "stock_movements"
}

// BeforeCreate mengisi UUID v7 jika belum diset.
func (m *StockMovement) BeforeCreate(_ *gorm.DB) error {
	if m.ID == "" {
		m.ID = uuid.NewV7().String()
	}
	return nil
}

// InventoryIdempotencyKey menyimpan hasil operasi stok idempoten untuk mencegah duplikasi mutasi.
type InventoryIdempotencyKey struct {
	SiteID          string    `gorm:"column:site_id;primaryKey;size:36;not null"`
	IdempotencyKey  string    `gorm:"primaryKey;size:120"`
	Operation       string    `gorm:"primaryKey;size:30;not null"`
	ReferenceID     string    `gorm:"size:36;not null"`
	ResponsePayload *string   `gorm:"type:jsonb"`
	CreatedAt       time.Time `gorm:"not null;default:CURRENT_TIMESTAMP"`
}

// TableName mengembalikan nama tabel inventory_idempotency_keys.
func (InventoryIdempotencyKey) TableName() string {
	return "inventory_idempotency_keys"
}
