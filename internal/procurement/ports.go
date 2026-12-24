package procurement

import (
	"context"
	"errors"
	"time"

	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

// OrderCategory merepresentasikan kategori Surat Pesanan / Purchase Order rumah sakit.
type OrderCategory string

const (
	OrderCategoryRegular      OrderCategory = "REGULAR"
	OrderCategoryNarcotic     OrderCategory = "NARCOTIC"
	OrderCategoryPsychotropic OrderCategory = "PSYCHOTROPIC"
	OrderCategoryPrecursor    OrderCategory = "PRECURSOR"
	OrderCategoryOOT          OrderCategory = "OOT"
	OrderCategoryAsset        OrderCategory = "ASSET"
	OrderCategoryNonMedical   OrderCategory = "NON_MEDICAL"
)

// IsValid memeriksa apakah kategori PO/Surat Pesanan valid.
func (c OrderCategory) IsValid() bool {
	switch c {
	case OrderCategoryRegular,
		OrderCategoryNarcotic,
		OrderCategoryPsychotropic,
		OrderCategoryPrecursor,
		OrderCategoryOOT,
		OrderCategoryAsset,
		OrderCategoryNonMedical:
		return true
	default:
		return false
	}
}

// JournalEntryPosition merepresentasikan posisi debit atau kredit pada baris jurnal akuntansi.
type JournalEntryPosition string

const (
	JournalEntryPositionDebit  JournalEntryPosition = "DEBIT"
	JournalEntryPositionCredit JournalEntryPosition = "CREDIT"
)

// IsValid memeriksa apakah posisi baris jurnal valid.
func (p JournalEntryPosition) IsValid() bool {
	return p == JournalEntryPositionDebit || p == JournalEntryPositionCredit
}

// Sentinel errors untuk kegagalan kontrak lintas-modul procurement.
var (
	ErrItemNotFound                     = errors.New("item katalog tidak ditemukan")
	ErrItemInactive                     = errors.New("item katalog berstatus non-aktif")
	ErrItemNotPurchasable               = errors.New("tipe item tidak diizinkan untuk transaksi pengadaan")
	ErrPurchaseUnitNotFound             = errors.New("satuan pembelian item tidak ditemukan")
	ErrInvalidConversionFactor          = errors.New("faktor konversi satuan item tidak valid")
	ErrStorageNotFound                  = errors.New("lokasi penyimpanan/gudang tidak ditemukan")
	ErrStorageNotReceivable             = errors.New("lokasi penyimpanan tidak dapat menerima barang fisik pengadaan")
	ErrDepartmentNotFound               = errors.New("departemen atau unit kerja tidak ditemukan atau non-aktif")
	ErrAccountNotPostable               = errors.New("akun COA tidak ditemukan, non-aktif, atau bukan akun postable")
	ErrInvalidAccountType               = errors.New("tipe akun COA tidak sesuai untuk transaksi pengadaan")
	ErrInvalidTreasuryAccount           = errors.New("akun COA kas/bank tidak valid (harus aktif, postable, bertipe ASSET, dan bertanda is_treasury_account)")
	ErrBatchAndExpiryRequired           = errors.New("nomor batch dan tanggal kedaluwarsa wajib diisi untuk item stok")
	ErrInsufficientStockForReturn       = errors.New("stok bebas atau stok batch tidak mencukupi untuk retur pembelian")
	ErrBatchNotFoundForReturn           = errors.New("batch stok target retur tidak ditemukan atau non-aktif")
	ErrDuplicateIdempotencyKey          = errors.New("transaksi dengan idempotency key ini sudah pernah diproses")
	ErrPayableInvoiceNotFound           = errors.New("faktur hutang pembelian tidak ditemukan")
	ErrPayableInvoiceNotPayable         = errors.New("hanya faktur berstatus POSTED yang dapat menerima pelunasan")
	ErrPayableSettlementNotFound        = errors.New("riwayat pelunasan faktur pembelian tidak ditemukan")
	ErrPayableSettlementAlreadyReversed = errors.New("riwayat pelunasan faktur sudah pernah dibatalkan sebelumnya")
	ErrSettlementExceedsBalance         = errors.New("nominal pelunasan melebihi sisa hutang faktur")
)

// CatalogUnitInfo membawa informasi satuan UOM dan rasio konversi ke base unit.
type CatalogUnitInfo struct {
	UnitID           string
	UnitName         string
	ConversionFactor decimal.Decimal
	IsBaseUnit       bool
	IsPurchaseUnit   bool
}

// CatalogProductLineCOA membawa kode akun COA terkait persediaan, aset, diskon, dan pajak pembelian.
type CatalogProductLineCOA struct {
	InventoryCOACode        *string
	AssetCOACode            *string
	PurchaseDiscountCOACode *string
	PurchaseTaxCOACode      *string
}

// CatalogItemInfo adalah snapshot item dari modul catalog untuk validasi dan kalkulasi pengadaan.
type CatalogItemInfo struct {
	ItemID          string
	Code            string
	Name            string
	ItemType        enums.ItemType
	MedicationType  *enums.MedicationType
	CategoryID      *string
	ProductLineID   *string
	ProductLineName *string
	IsActive        bool
	Units           []CatalogUnitInfo
	ProductLineCOA  *CatalogProductLineCOA
}

// CatalogItemReader adalah outbound port untuk membaca master item dan UOM dari modul catalog.
type CatalogItemReader interface {
	GetPurchasableItem(ctx context.Context, itemID string) (*CatalogItemInfo, error)
}

// StorageInfo membawa metadata lokasi penyimpanan/gudang dari modul organization.
type StorageInfo struct {
	ID           string
	Name         string
	Type         enums.StorageType
	DepartmentID *string
	IsActive     bool
}

// StorageReader adalah outbound port untuk memverifikasi lokasi gudang penerima dari modul organization.
type StorageReader interface {
	GetStorageInfo(ctx context.Context, storageID string) (*StorageInfo, error)
}

// DepartmentReader adalah outbound port untuk memverifikasi departemen pengusul dari modul organization.
type DepartmentReader interface {
	IsActiveDepartment(ctx context.Context, departmentID string) (bool, error)
}

// StockReceiptLineInput merepresentasikan satu baris item stok yang masuk saat GRN di-post.
type StockReceiptLineInput struct {
	ItemID        string
	BatchNumber   string
	ExpiredDate   time.Time
	Quantity      decimal.Decimal
	HNA           decimal.Decimal
	PurchasePrice decimal.Decimal
	Notes         string
}

// StockReceiptInput adalah payload input dari procurement ke inventory saat GRN di-post.
type StockReceiptInput struct {
	StorageID       string
	ReferenceID     string
	ReferenceNumber string
	IdempotencyKey  string
	MovementType    string
	ReferenceType   string
	Actor           string
	Items           []StockReceiptLineInput
}

// StockReceiptLineOutput merepresentasikan hasil penambahan stok dan batch per baris GRN.
type StockReceiptLineOutput struct {
	ItemID          string
	StockBalanceID  string
	StockBatchID    string
	StockMovementID string
	QuantityAdded   decimal.Decimal
	BalanceBefore   decimal.Decimal
	BalanceAfter    decimal.Decimal
}

// StockReceiptOutput adalah hasil mutasi stok dari inventory setelah GRN diproses.
type StockReceiptOutput struct {
	StorageID   string
	ReferenceID string
	Lines       []StockReceiptLineOutput
}

// StockReturnLineInput merepresentasikan satu baris item stok yang dikembalikan ke vendor.
type StockReturnLineInput struct {
	ItemID      string
	BatchNumber string
	ExpiredDate time.Time
	Quantity    decimal.Decimal
	Notes       string
}

// StockReturnInput adalah payload input dari procurement ke inventory saat Purchase Return di-post.
type StockReturnInput struct {
	StorageID       string
	ReferenceID     string
	ReferenceNumber string
	IdempotencyKey  string
	Reason          string
	Actor           string
	Items           []StockReturnLineInput
}

// StockReturnLineOutput merepresentasikan hasil pengurangan stok dan snapshot HPP batch per baris retur.
type StockReturnLineOutput struct {
	ItemID            string
	StockBalanceID    string
	StockBatchID      string
	StockMovementID   string
	QuantityDeducted  decimal.Decimal
	UnitPurchasePrice decimal.Decimal
	BalanceBefore     decimal.Decimal
	BalanceAfter      decimal.Decimal
}

// StockReturnOutput adalah hasil mutasi stok dari inventory setelah retur pembelian diproses.
type StockReturnOutput struct {
	StorageID   string
	ReferenceID string
	Lines       []StockReturnLineOutput
}

// LowStockFilter memuat kriteria pencarian item dengan stok di bawah batas minimum.
type LowStockFilter struct {
	StorageID *string
	ItemIDs   []string
	Page      int
	Limit     int
}

// LowStockSnapshot merepresentasikan kondisi saldo stok item yang perlu diusulkan untuk pengadaan ulang.
type LowStockSnapshot struct {
	StockBalanceID    string
	StorageID         string
	ItemID            string
	PhysicalQuantity  decimal.Decimal
	ReservedQuantity  decimal.Decimal
	AvailableQuantity decimal.Decimal
	MinStock          decimal.Decimal
	MaxStock          decimal.Decimal
}

// StockIntelligenceSnapshot merepresentasikan kondisi on-hand lokasi, seluruh RS, dan pemakaian harian.
type StockIntelligenceSnapshot struct {
	ItemID            string
	StorageID         string
	OnHandLocation    decimal.Decimal
	OnHandAll         decimal.Decimal
	ReservedLocation  decimal.Decimal
	AvailableLocation decimal.Decimal
	MinStock          decimal.Decimal
	MaxStock          decimal.Decimal
	AvgDailyUsage     decimal.Decimal
}

// ReplenishmentFilter memuat parameter filter kandidat smart reorder dari inventory.
type ReplenishmentFilter struct {
	StorageID string
	ItemIDs   []string
	OnlyBelow bool
	Target    string
	Limit     int
}

// InventoryStockPort adalah outbound port milik procurement untuk berinteraksi dengan modul inventory.
type InventoryStockPort interface {
	ReceivePurchase(ctx context.Context, input StockReceiptInput) (*StockReceiptOutput, error)
	ReturnPurchase(ctx context.Context, input StockReturnInput) (*StockReturnOutput, error)
	ListLowStock(ctx context.Context, filter LowStockFilter) ([]LowStockSnapshot, int64, error)
	GetStockIntelligence(ctx context.Context, storageID string, itemIDs []string, usageWindowDays int) (map[string]StockIntelligenceSnapshot, error)
	ListBalancesForReplenishment(ctx context.Context, filter ReplenishmentFilter) ([]LowStockSnapshot, error)
}

// OpenRequisitionQtyReader membaca agregasi qty sedang diminta (open PR) per item untuk smart reorder.
type OpenRequisitionQtyReader interface {
	GetOpenPRQtyByItems(ctx context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error)
}

// OpenOrderQtyReader membaca agregasi qty sedang dipesan (open PO) per item untuk smart reorder & PO check.
type OpenOrderQtyReader interface {
	GetOpenPOQtyByItems(ctx context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error)
}

// ProcurementJournalLine merepresentasikan satu baris jurnal otomatis yang dihasilkan transaksi procurement.
type ProcurementJournalLine struct {
	AccountID     string
	EntryPosition JournalEntryPosition
	Amount        decimal.Decimal
	Memo          *string
	DepartmentID  *string
}

// ProcurementJournalInput adalah perintah posting jurnal otomatis ke modul accounting.
type ProcurementJournalInput struct {
	EntryDate       time.Time
	Description     string
	ReferenceNumber *string
	IdempotencyKey  *string
	SourceModule    string
	SourceID        string
	Lines           []ProcurementJournalLine
	Actor           string
}

// ProcurementJournalOutput adalah ringkasan jurnal yang berhasil di-posting ke buku besar.
type ProcurementJournalOutput struct {
	JournalEntryID string
	EntryNumber    string
}

// AccountingJournalPort adalah outbound port untuk memposting dan membalik jurnal otomatis procurement.
type AccountingJournalPort interface {
	PostProcurementJournal(ctx context.Context, input ProcurementJournalInput) (*ProcurementJournalOutput, error)
	ReverseProcurementJournal(ctx context.Context, journalEntryID, reason, actor string) (*ProcurementJournalOutput, error)
}

// COAAccountInfo membawa ringkasan akun COA hasil verifikasi kelayakan posting.
type COAAccountInfo struct {
	ID                string
	Code              string
	Name              string
	AccountType       enums.AccountType
	IsActive          bool
	IsPostable        bool
	IsTreasuryAccount bool
}

// AccountVerifier adalah outbound port untuk memvalidasi dan me-resolve akun COA berdasarkan kode akun.
type AccountVerifier interface {
	ResolvePostableAccountByCode(ctx context.Context, code string) (*COAAccountInfo, error)
}

// PayablePaymentStatus merepresentasikan status pelunasan faktur pembelian (AP).
type PayablePaymentStatus string

const (
	PayablePaymentStatusUnpaid        PayablePaymentStatus = "UNPAID"
	PayablePaymentStatusPartiallyPaid PayablePaymentStatus = "PARTIALLY_PAID"
	PayablePaymentStatusPaid          PayablePaymentStatus = "PAID"
	PayablePaymentStatusVoided        PayablePaymentStatus = "VOIDED"
)

// PayableInvoiceSummary adalah read model faktur hutang PBF untuk modul finance/treasury.
type PayableInvoiceSummary struct {
	InvoiceID        string
	InvoiceNumber    string
	SupplierID       string
	SupplierCode     string
	SupplierName     string
	PayableCOACode   string
	InvoiceDate      time.Time
	DueDate          time.Time
	TotalAmount      decimal.Decimal
	CreditNoteAmount decimal.Decimal
	PaidAmount       decimal.Decimal
	RemainingAmount  decimal.Decimal
	InvoiceStatus    string
	PaymentStatus    PayablePaymentStatus
}

// PayableAgingRow adalah agregasi umur hutang per pemasok berdasarkan as_of_date.
type PayableAgingRow struct {
	SupplierID   string
	SupplierCode string
	SupplierName string
	InvoiceCount int64
	NotYetDue    decimal.Decimal
	Days1To30    decimal.Decimal
	Days31To60   decimal.Decimal
	Days61To90   decimal.Decimal
	Over90Days   decimal.Decimal
	TotalAmount  decimal.Decimal
}

// PayableKPI adalah ringkasan indikator hutang usaha terbuka pada as_of_date tertentu.
type PayableKPI struct {
	TotalOpenPayable decimal.Decimal
	DueToday         decimal.Decimal
	DueThisWeek      decimal.Decimal
	TotalOverdue     decimal.Decimal
	OpenInvoiceCount int64
}

// PayableListFilter memuat kriteria pencarian daftar faktur hutang PBF yang belum lunas.
type PayableListFilter struct {
	SupplierID  *string
	DueBefore   *time.Time
	OnlyOverdue bool
	Page        int
	Limit       int
}

// PayableInvoiceReader adalah inbound cross-module port yang diekspos procurement ke finance/treasury.
type PayableInvoiceReader interface {
	GetPayableSummary(ctx context.Context, invoiceID string) (*PayableInvoiceSummary, error)
	GetPayableSummariesByIDs(ctx context.Context, invoiceIDs []string) (map[string]PayableInvoiceSummary, error)
	LockPayablesForReservation(ctx context.Context, invoiceIDs []string) error
	ListUnpaidPayables(ctx context.Context, filter PayableListFilter) ([]PayableInvoiceSummary, int64, error)
	GetPayableAging(ctx context.Context, asOfDate time.Time, supplierID *string) ([]PayableAgingRow, error)
	GetPayableSummaryKPI(ctx context.Context, asOfDate time.Time) (*PayableKPI, error)
}

// RecordPayableSettlementCommand adalah perintah pencatatan pelunasan hutang faktur PBF oleh finance/treasury.
type RecordPayableSettlementCommand struct {
	InvoiceID      string
	PaymentRefID   string
	PaymentDate    time.Time
	Amount         decimal.Decimal
	IdempotencyKey string
	Actor          string
}

// ReversePayableSettlementCommand adalah perintah pembalikan pelunasan hutang faktur PBF saat Void Payment.
type ReversePayableSettlementCommand struct {
	InvoiceID      string
	SettlementID   string
	ReversalDate   time.Time
	Reason         string
	IdempotencyKey string
	Actor          string
}

// PayableSettlementResult adalah hasil pembaruan status dan sisa hutang faktur setelah pembayaran/reversal dicatat.
type PayableSettlementResult struct {
	SettlementID    string
	InvoiceID       string
	PaidAmount      decimal.Decimal
	RemainingAmount decimal.Decimal
	PaymentStatus   PayablePaymentStatus
}

// PayableSettlementPort adalah inbound cross-module port untuk memperbarui status pelunasan faktur AP secara atomik dan idempoten.
type PayableSettlementPort interface {
	RecordPaymentSettlement(ctx context.Context, cmd RecordPayableSettlementCommand) (*PayableSettlementResult, error)
	ReversePaymentSettlement(ctx context.Context, cmd ReversePayableSettlementCommand) (*PayableSettlementResult, error)
}
