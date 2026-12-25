package inventory

import (
	"context"
	"errors"
	"time"

	"github.com/shopspring/decimal"
)

// MovementType merepresentasikan jenis mutasi kartu stok append-only.
type MovementType string

const (
	MovementTypeDispense               MovementType = "DISPENSE"
	MovementTypePurchaseReceipt        MovementType = "PURCHASE_RECEIPT"
	MovementTypeDirectPurchase         MovementType = "DIRECT_PURCHASE"
	MovementTypeDonationReceipt        MovementType = "DONATION_RECEIPT"
	MovementTypeReturnReplacement      MovementType = "RETURN_REPLACEMENT"
	MovementTypePurchaseReturn         MovementType = "PURCHASE_RETURN"
	MovementTypeTransferIn             MovementType = "TRANSFER_IN"
	MovementTypeTransferOut            MovementType = "TRANSFER_OUT"
	MovementTypeOpnameAdjustment       MovementType = "OPNAME_ADJUSTMENT"
	MovementTypeOpeningStock           MovementType = "OPENING_STOCK"
	MovementTypeExpiredWriteOff        MovementType = "EXPIRED_WRITEOFF"
	MovementTypeDistributionOut        MovementType = "DISTRIBUTION_OUT"
	MovementTypeDistributionTransitIn  MovementType = "DISTRIBUTION_TRANSIT_IN"
	MovementTypeDistributionTransitOut MovementType = "DISTRIBUTION_TRANSIT_OUT"
	MovementTypeDistributionIn         MovementType = "DISTRIBUTION_IN"
	MovementTypeDistributionReturnIn   MovementType = "DISTRIBUTION_RETURN_IN"
)

// IsValid memeriksa apakah nilai MovementType valid.
func (m MovementType) IsValid() bool {
	switch m {
	case MovementTypeDispense,
		MovementTypePurchaseReceipt,
		MovementTypeDirectPurchase,
		MovementTypeDonationReceipt,
		MovementTypeReturnReplacement,
		MovementTypePurchaseReturn,
		MovementTypeTransferIn,
		MovementTypeTransferOut,
		MovementTypeOpnameAdjustment,
		MovementTypeOpeningStock,
		MovementTypeExpiredWriteOff,
		MovementTypeDistributionOut,
		MovementTypeDistributionTransitIn,
		MovementTypeDistributionTransitOut,
		MovementTypeDistributionIn,
		MovementTypeDistributionReturnIn:
		return true
	default:
		return false
	}
}

// ReferenceType merepresentasikan asal dokumen transaksi pemicu mutasi stok.
type ReferenceType string

const (
	ReferenceTypeDispensing        ReferenceType = "DISPENSING"
	ReferenceTypePOReceipt         ReferenceType = "PO_RECEIPT"
	ReferenceTypeDirectPurchase    ReferenceType = "DIRECT_PURCHASE"
	ReferenceTypeDonationReceipt   ReferenceType = "DONATION_RECEIPT"
	ReferenceTypeReturnReplacement ReferenceType = "RETURN_REPLACEMENT"
	ReferenceTypePOReturn          ReferenceType = "PO_RETURN"
	ReferenceTypeTransfer          ReferenceType = "TRANSFER"
	ReferenceTypeTransferRequest   ReferenceType = "TRANSFER_REQUEST"
	ReferenceTypeOpname            ReferenceType = "OPNAME"
	ReferenceTypeOpeningStock      ReferenceType = "OPENING_STOCK"
	ReferenceTypeAdjustment        ReferenceType = "ADJUSTMENT"
	ReferenceTypeDistribution      ReferenceType = "DISTRIBUTION"
)

// IsValid memeriksa apakah nilai ReferenceType valid.
func (r ReferenceType) IsValid() bool {
	switch r {
	case ReferenceTypeDispensing,
		ReferenceTypePOReceipt,
		ReferenceTypeDirectPurchase,
		ReferenceTypeDonationReceipt,
		ReferenceTypeReturnReplacement,
		ReferenceTypePOReturn,
		ReferenceTypeTransfer,
		ReferenceTypeTransferRequest,
		ReferenceTypeOpname,
		ReferenceTypeOpeningStock,
		ReferenceTypeAdjustment,
		ReferenceTypeDistribution:
		return true
	default:
		return false
	}
}

// Sentinel errors untuk kontrak domain inventory lintas-modul.
var (
	ErrBalanceNotFound              = errors.New("saldo stok untuk item dan lokasi penyimpanan tidak ditemukan")
	ErrBatchNotFound                = errors.New("batch stok tidak ditemukan")
	ErrBatchInactive                = errors.New("batch stok berstatus non-aktif atau sedang dikarantina")
	ErrInsufficientStock            = errors.New("stok tersedia tidak mencukupi")
	ErrInsufficientBatchStock       = errors.New("sisa stok pada batch terkait tidak mencukupi")
	ErrReservationExceedsStock      = errors.New("kuantitas reservasi melebihi stok fisik yang tersedia")
	ErrInvalidQuantity              = errors.New("kuantitas transaksi stok harus lebih besar dari nol")
	ErrInvalidThreshold             = errors.New("max_stock tidak boleh lebih kecil dari min_stock")
	ErrInvalidPrice                 = errors.New("nilai HNA dan harga beli tidak boleh negatif")
	ErrBatchAndExpiryRequired       = errors.New("nomor batch dan tanggal kedaluwarsa wajib diisi")
	ErrInvalidReference             = errors.New("referensi dokumen transaksi stok tidak valid")
	ErrDuplicateIdempotencyKey      = errors.New("transaksi stok dengan idempotency key ini sudah pernah diproses")
	ErrCrossSiteOperationNotAllowed = errors.New("operasi atau mutasi stok lintas rumah sakit/site tidak diizinkan")
)

// ReceivePurchaseItem merepresentasikan satu baris item yang diterima dari pengadaan dalam satuan terkecil (base unit).
type ReceivePurchaseItem struct {
	ItemID        string
	BatchNumber   string
	ExpiredDate   time.Time
	Quantity      decimal.Decimal
	HNA           decimal.Decimal
	PurchasePrice decimal.Decimal
	Notes         string
}

// ReceivePurchaseCommand adalah perintah penerimaan stok hasil pengadaan (Goods Receipt, Tunai Langsung, atau Donasi).
type ReceivePurchaseCommand struct {
	StorageID       string
	ReferenceID     string
	ReferenceNumber string
	IdempotencyKey  string
	MovementType    MovementType
	ReferenceType   ReferenceType
	Actor           string
	Items           []ReceivePurchaseItem
}

// ReceivePurchaseLineResult merepresentasikan hasil mutasi stok per baris penerimaan.
type ReceivePurchaseLineResult struct {
	ItemID          string
	StockBalanceID  string
	StockBatchID    string
	StockMovementID string
	QuantityAdded   decimal.Decimal
	BalanceBefore   decimal.Decimal
	BalanceAfter    decimal.Decimal
}

// ReceivePurchaseResult adalah hasil penerimaan stok pengadaan dari modul inventory.
type ReceivePurchaseResult struct {
	StorageID   string
	ReferenceID string
	Lines       []ReceivePurchaseLineResult
}

// ReturnPurchaseItem merepresentasikan satu baris item yang diretur ke PBF/vendor dalam satuan terkecil (base unit).
type ReturnPurchaseItem struct {
	ItemID      string
	BatchNumber string
	ExpiredDate time.Time
	Quantity    decimal.Decimal
	Notes       string
}

// ReturnPurchaseCommand adalah perintah pengeluaran stok karena retur pembelian ke PBF/vendor.
type ReturnPurchaseCommand struct {
	StorageID       string
	ReferenceID     string
	ReferenceNumber string
	IdempotencyKey  string
	Reason          string
	Actor           string
	Items           []ReturnPurchaseItem
}

// ReturnPurchaseLineResult merepresentasikan hasil mutasi stok dan snapshot HPP per baris retur pembelian.
type ReturnPurchaseLineResult struct {
	ItemID            string
	StockBalanceID    string
	StockBatchID      string
	StockMovementID   string
	QuantityDeducted  decimal.Decimal
	UnitPurchasePrice decimal.Decimal
	BalanceBefore     decimal.Decimal
	BalanceAfter      decimal.Decimal
}

// ReturnPurchaseResult adalah hasil pengeluaran stok retur pembelian dari modul inventory.
type ReturnPurchaseResult struct {
	StorageID   string
	ReferenceID string
	Lines       []ReturnPurchaseLineResult
}

// ReserveStockCommand adalah perintah booking stok untuk alokasi resep/pelayanan.
type ReserveStockCommand struct {
	StorageID      string
	ItemID         string
	Quantity       decimal.Decimal
	ReferenceType  ReferenceType
	ReferenceID    string
	IdempotencyKey string
	Actor          string
}

// ReleaseStockCommand adalah perintah pelepasan booking stok saat resep/alokasi dibatalkan.
type ReleaseStockCommand struct {
	StorageID      string
	ItemID         string
	Quantity       decimal.Decimal
	ReferenceType  ReferenceType
	ReferenceID    string
	IdempotencyKey string
	Reason         string
	Actor          string
}

// DispenseStockCommand adalah perintah penyerahan stok fisik keluar secara FEFO.
type DispenseStockCommand struct {
	StorageID      string
	ItemID         string
	Quantity       decimal.Decimal
	ReferenceType  ReferenceType
	ReferenceID    string
	IdempotencyKey string
	Actor          string
}

// DispenseBatchAllocation mencatat detail alokasi pemotongan stok per batch saat dispense.
type DispenseBatchAllocation struct {
	StockBatchID      string
	BatchNumber       string
	ExpiredDate       time.Time
	Quantity          decimal.Decimal
	UnitPurchasePrice decimal.Decimal
	StockMovementID   string
}

// DispenseStockResult adalah hasil penyerahan stok termasuk total COGS berdasarkan HPP batch.
type DispenseStockResult struct {
	StockBalanceID string
	StorageID      string
	ItemID         string
	TotalQuantity  decimal.Decimal
	TotalCOGS      decimal.Decimal
	BalanceBefore  decimal.Decimal
	BalanceAfter   decimal.Decimal
	Allocations    []DispenseBatchAllocation
}

// TransferStockCommand adalah perintah mutasi stok antar lokasi penyimpanan/depo.
type TransferStockCommand struct {
	FromStorageID  string
	ToStorageID    string
	ItemID         string
	Quantity       decimal.Decimal
	ReferenceID    string
	IdempotencyKey string
	Notes          string
	Actor          string
}

// TransferStockResult adalah hasil mutasi stok antar-depo pada lokasi asal dan tujuan.
type TransferStockResult struct {
	FromStorageID     string          `json:"from_storage_id"`
	ToStorageID       string          `json:"to_storage_id"`
	ItemID            string          `json:"item_id"`
	Quantity          decimal.Decimal `json:"quantity"`
	FromBalanceBefore decimal.Decimal `json:"from_balance_before"`
	FromBalanceAfter  decimal.Decimal `json:"from_balance_after"`
	ToBalanceBefore   decimal.Decimal `json:"to_balance_before"`
	ToBalanceAfter    decimal.Decimal `json:"to_balance_after"`
}

// StockAvailability merepresentasikan ringkasan ketersediaan stok pada suatu lokasi penyimpanan.
type StockAvailability struct {
	StockBalanceID    string
	StorageID         string
	ItemID            string
	PhysicalQuantity  decimal.Decimal
	ReservedQuantity  decimal.Decimal
	AvailableQuantity decimal.Decimal
	MinStock          decimal.Decimal
	MaxStock          decimal.Decimal
}

// LowStockQuery memuat filter dan paginasi untuk membaca daftar stok di bawah batas minimum.
type LowStockQuery struct {
	StorageID *string
	ItemIDs   []string
	Page      int
	Limit     int
}

// PurchaseStockPort adalah kontrak mutasi stok khusus untuk workflow pengadaan.
// Implementasi wajib berpartisipasi dalam transaksi database dari context
// menggunakan database.DBFromContextOr(ctx, db) bila caller memulai WithTx.
type PurchaseStockPort interface {
	ReceivePurchase(ctx context.Context, cmd ReceivePurchaseCommand) (*ReceivePurchaseResult, error)
	ReturnPurchase(ctx context.Context, cmd ReturnPurchaseCommand) (*ReturnPurchaseResult, error)
}

// PharmacyStockPort adalah kontrak reservasi, pelepasan, dan dispensing stok untuk modul klinis/farmasi.
// Implementasi wajib menghormati transaksi database dari context bila tersedia.
type PharmacyStockPort interface {
	ReserveStock(ctx context.Context, cmd ReserveStockCommand) error
	ReleaseStock(ctx context.Context, cmd ReleaseStockCommand) error
	DispenseStock(ctx context.Context, cmd DispenseStockCommand) (*DispenseStockResult, error)
}

// StockTransferPort adalah kontrak mutasi stok antar-gudang dan antar-depo.
// Implementasi wajib menghormati transaksi database dari context bila tersedia.
type StockTransferPort interface {
	TransferStock(ctx context.Context, cmd TransferStockCommand) (*TransferStockResult, error)
}

// ItemStockIntelligence merangkum kondisi stok lokasi, stok RS, min/maks, dan rata-rata pemakaian harian.
type ItemStockIntelligence struct {
	ItemID            string          `json:"item_id"`
	StorageID         string          `json:"storage_id"`
	OnHandLocation    decimal.Decimal `json:"on_hand_location"`
	OnHandAll         decimal.Decimal `json:"on_hand_all"`
	ReservedLocation  decimal.Decimal `json:"reserved_location"`
	AvailableLocation decimal.Decimal `json:"available_location"`
	MinStock          decimal.Decimal `json:"min_stock"`
	MaxStock          decimal.Decimal `json:"max_stock"`
	AvgDailyUsage     decimal.Decimal `json:"avg_daily_usage"`
}

// ReplenishmentQuery memuat filter untuk membaca kandidat pengisian ulang (smart reorder).
type ReplenishmentQuery struct {
	StorageID string
	ItemIDs   []string
	OnlyBelow bool
	Target    string // "MIN" atau "MAKS"
	Limit     int
}

// StockAvailabilityReader adalah kontrak query read-only ketersediaan stok, stok minimum, dan stock intelligence.
type StockAvailabilityReader interface {
	GetAvailability(ctx context.Context, storageID, itemID string) (*StockAvailability, error)
	ListLowStock(ctx context.Context, query LowStockQuery) ([]StockAvailability, int64, error)
	GetStockIntelligence(ctx context.Context, storageID string, itemIDs []string, usageWindowDays int) (map[string]ItemStockIntelligence, error)
	ListBalancesForReplenishment(ctx context.Context, query ReplenishmentQuery) ([]StockAvailability, error)
}

// StockService menggabungkan seluruh port layanan inventory bagi modul eksternal.
type StockService interface {
	PurchaseStockPort
	PharmacyStockPort
	StockTransferPort
	StockAvailabilityReader
}
