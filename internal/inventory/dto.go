package inventory

import (
	"time"

	"github.com/shopspring/decimal"
)

// ListBalanceParams memuat filter dan paginasi daftar saldo stok.
type ListBalanceParams struct {
	StorageID  string
	ItemID     string
	IsLowStock *bool
	Page       int
	Limit      int
}

// ListMovementParams memuat filter dan paginasi daftar kartu stok.
type ListMovementParams struct {
	MovementType *MovementType
	Page         int
	Limit        int
}

// UpdateThresholdRequest adalah payload HTTP untuk mengubah batas stok minimum/maksimum depo.
type UpdateThresholdRequest struct {
	MinStock decimal.Decimal `json:"min_stock"`
	MaxStock decimal.Decimal `json:"max_stock"`
}

// TransferStockRequest adalah payload HTTP untuk mutasi stok antar-depo.
type TransferStockRequest struct {
	FromStorageID  string          `json:"from_storage_id" binding:"required"`
	ToStorageID    string          `json:"to_storage_id" binding:"required"`
	ItemID         string          `json:"item_id" binding:"required"`
	Quantity       decimal.Decimal `json:"quantity" binding:"required"`
	ReferenceID    string          `json:"reference_id"`
	IdempotencyKey string          `json:"idempotency_key" binding:"required"`
	Notes          string          `json:"notes"`
}

// BalanceResponse adalah response ringkas saldo stok per depo.
type BalanceResponse struct {
	ID                string          `json:"id"`
	StorageID         string          `json:"storage_id"`
	ItemID            string          `json:"item_id"`
	Quantity          decimal.Decimal `json:"quantity"`
	ReservedQuantity  decimal.Decimal `json:"reserved_quantity"`
	AvailableQuantity decimal.Decimal `json:"available_quantity"`
	MinStock          decimal.Decimal `json:"min_stock"`
	MaxStock          decimal.Decimal `json:"max_stock"`
	IsLowStock        bool            `json:"is_low_stock"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

// BatchResponse adalah response detail batch dan kedaluwarsa FEFO.
type BatchResponse struct {
	ID             string          `json:"id"`
	StockBalanceID string          `json:"stock_balance_id"`
	BatchNumber    string          `json:"batch_number"`
	ExpiredDate    time.Time       `json:"expired_date"`
	Quantity       decimal.Decimal `json:"quantity"`
	HNA            decimal.Decimal `json:"hna"`
	PurchasePrice  decimal.Decimal `json:"purchase_price"`
	IsActive       bool            `json:"is_active"`
}

// BalanceDetailResponse adalah response saldo stok beserta daftar batch aktifnya.
type BalanceDetailResponse struct {
	BalanceResponse
	Batches []BatchResponse `json:"batches"`
}

// MovementResponse adalah response satu baris kartu stok append-only.
type MovementResponse struct {
	ID                string          `json:"id"`
	StockBalanceID    string          `json:"stock_balance_id"`
	StockBatchID      *string         `json:"stock_batch_id,omitempty"`
	MovementType      MovementType    `json:"movement_type"`
	Quantity          decimal.Decimal `json:"quantity"`
	BalanceBefore     decimal.Decimal `json:"balance_before"`
	BalanceAfter      decimal.Decimal `json:"balance_after"`
	UnitPurchasePrice decimal.Decimal `json:"unit_purchase_price"`
	ReferenceType     ReferenceType   `json:"reference_type"`
	ReferenceID       string          `json:"reference_id"`
	Notes             *string         `json:"notes,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	CreatedBy         string          `json:"created_by"`
}

// ToBalanceResponse memetakan StockBalance menjadi BalanceResponse.
func ToBalanceResponse(b *StockBalance) BalanceResponse {
	avail := b.AvailableQuantity()
	return BalanceResponse{
		ID:                b.ID,
		StorageID:         b.StorageID,
		ItemID:            b.ItemID,
		Quantity:          b.Quantity,
		ReservedQuantity:  b.ReservedQuantity,
		AvailableQuantity: avail,
		MinStock:          b.MinStock,
		MaxStock:          b.MaxStock,
		IsLowStock:        b.MinStock.IsPositive() && avail.LessThan(b.MinStock),
		UpdatedAt:         b.UpdatedAt,
	}
}

// ToBalanceDetailResponse memetakan StockBalance beserta batch menjadi BalanceDetailResponse.
func ToBalanceDetailResponse(b *StockBalance) BalanceDetailResponse {
	batches := make([]BatchResponse, len(b.Batches))
	for i, batch := range b.Batches {
		batches[i] = BatchResponse{
			ID:             batch.ID,
			StockBalanceID: batch.StockBalanceID,
			BatchNumber:    batch.BatchNumber,
			ExpiredDate:    batch.ExpiredDate,
			Quantity:       batch.Quantity,
			HNA:            batch.HNA,
			PurchasePrice:  batch.PurchasePrice,
			IsActive:       batch.IsActive,
		}
	}
	return BalanceDetailResponse{
		BalanceResponse: ToBalanceResponse(b),
		Batches:         batches,
	}
}

// ToMovementResponse memetakan StockMovement menjadi MovementResponse.
func ToMovementResponse(m *StockMovement) MovementResponse {
	return MovementResponse{
		ID:                m.ID,
		StockBalanceID:    m.StockBalanceID,
		StockBatchID:      m.StockBatchID,
		MovementType:      m.MovementType,
		Quantity:          m.Quantity,
		BalanceBefore:     m.BalanceBefore,
		BalanceAfter:      m.BalanceAfter,
		UnitPurchasePrice: m.UnitPurchasePrice,
		ReferenceType:     m.ReferenceType,
		ReferenceID:       m.ReferenceID,
		Notes:             m.Notes,
		CreatedAt:         m.CreatedAt,
		CreatedBy:         m.CreatedBy,
	}
}
