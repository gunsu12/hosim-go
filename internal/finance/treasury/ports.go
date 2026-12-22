package treasury

import (
	"context"
	"time"

	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

// JournalPosition merepresentasikan posisi debit atau kredit baris jurnal.
type JournalPosition string

const (
	JournalPositionDebit  JournalPosition = "DEBIT"
	JournalPositionCredit JournalPosition = "CREDIT"
)

// TransactionManager mengelola batas transaksi database atomik tanpa membocorkan detail ORM.
type TransactionManager interface {
	WithTx(ctx context.Context, fn func(txCtx context.Context) error) error
}

// NumberGenerator menghasilkan nomor dokumen Payment Voucher bulanan secara atomik (PV/YYYYMM/00001).
type NumberGenerator interface {
	NextPaymentNumber(ctx context.Context, paymentDate time.Time) (string, error)
}

// ListPaymentsFilter memuat filter pencarian dan paginasi daftar Payment Voucher.
type ListPaymentsFilter struct {
	SupplierID    string
	Status        *PaymentStatus
	PaymentMethod *PaymentMethod
	StartDate     *time.Time
	EndDate       *time.Time
	Search        string
	Page          int
	Limit         int
}

// APPaymentRepository adalah consumer-owned port persistence untuk AP Payment.
type APPaymentRepository interface {
	Create(ctx context.Context, payment *APPayment) error
	FindByID(ctx context.Context, id string) (*APPayment, error)
	FindByIDForUpdate(ctx context.Context, id string) (*APPayment, error)
	FindByIdempotencyKey(ctx context.Context, key string) (*APPayment, error)
	FindByVoidIdempotencyKey(ctx context.Context, key string) (*APPayment, error)
	UpdateDraft(ctx context.Context, payment *APPayment) error
	UpdateStatus(ctx context.Context, payment *APPayment, expectedStatus PaymentStatus) error
	UpdatePosted(ctx context.Context, payment *APPayment) error
	UpdateVoided(ctx context.Context, payment *APPayment) error
	SoftDeleteDraft(ctx context.Context, id string, reason *string, actor string, now time.Time) error
	List(ctx context.Context, filter ListPaymentsFilter) ([]APPayment, int64, error)
	SumPostedNetCashByMonth(ctx context.Context, year int, month time.Month) (decimal.Decimal, error)
}

// PendingAllocationReader membaca total nominal alokasi faktur yang sedang direservasi oleh
// voucher aktif lain berstatus SUBMITTED atau APPROVED (deleted_at IS NULL).
type PendingAllocationReader interface {
	GetPendingAllocatedAmounts(ctx context.Context, invoiceIDs []string, excludePaymentID string) (map[string]decimal.Decimal, error)
}

// SupplierInfo membawa informasi ringkas pemasok dari modul procurement.
type SupplierInfo struct {
	ID       string
	Code     string
	Name     string
	IsActive bool
}

// SupplierReader adalah consumer-owned port pembaca data pemasok.
type SupplierReader interface {
	GetSupplierInfo(ctx context.Context, supplierID string) (*SupplierInfo, error)
	GetSuppliersByIDs(ctx context.Context, supplierIDs []string) (map[string]*SupplierInfo, error)
}

// PayableInvoiceInfo membawa read model faktur hutang pembelian dari modul procurement.
type PayableInvoiceInfo struct {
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
	PaymentStatus    string
}

// PayableListFilter memuat kriteria filter daftar hutang terbuka.
type PayableListFilter struct {
	SupplierID  *string
	DueBefore   *time.Time
	OnlyOverdue bool
	Page        int
	Limit       int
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

// PayableKPI adalah agregasi ringkasan hutang terbuka dari modul procurement.
type PayableKPI struct {
	TotalOpenPayable decimal.Decimal
	DueToday         decimal.Decimal
	DueThisWeek      decimal.Decimal
	TotalOverdue     decimal.Decimal
	OpenInvoiceCount int64
}

// PayableInvoiceReader adalah consumer-owned port pembaca faktur hutang dan AP Aging.
type PayableInvoiceReader interface {
	GetPayableSummary(ctx context.Context, invoiceID string) (*PayableInvoiceInfo, error)
	GetPayableSummariesByIDs(ctx context.Context, invoiceIDs []string) (map[string]*PayableInvoiceInfo, error)
	LockPayablesForReservation(ctx context.Context, invoiceIDs []string) error
	ListUnpaidPayables(ctx context.Context, filter PayableListFilter) ([]PayableInvoiceInfo, int64, error)
	GetPayableAging(ctx context.Context, asOfDate time.Time, supplierID *string) ([]PayableAgingRow, error)
	GetPayableSummaryKPI(ctx context.Context, asOfDate time.Time) (*PayableKPI, error)
}

// RecordSettlementCommand adalah perintah pencatatan pelunasan faktur pembelian.
type RecordSettlementCommand struct {
	InvoiceID      string
	PaymentRefID   string
	PaymentDate    time.Time
	Amount         decimal.Decimal
	IdempotencyKey string
	Actor          string
}

// ReverseSettlementCommand adalah perintah pembalikan pelunasan faktur saat VoidPayment.
type ReverseSettlementCommand struct {
	InvoiceID      string
	SettlementID   string
	ReversalDate   time.Time
	Reason         string
	IdempotencyKey string
	Actor          string
}

// SettlementResult adalah hasil pelunasan atau pembalikan pelunasan faktur.
type SettlementResult struct {
	SettlementID    string
	InvoiceID       string
	PaidAmount      decimal.Decimal
	RemainingAmount decimal.Decimal
	PaymentStatus   string
}

// PayableSettlementPort adalah consumer-owned port untuk mutasi pelunasan faktur AP.
type PayableSettlementPort interface {
	RecordPaymentSettlement(ctx context.Context, cmd RecordSettlementCommand) (*SettlementResult, error)
	ReversePaymentSettlement(ctx context.Context, cmd ReverseSettlementCommand) (*SettlementResult, error)
}

// AccountInfo membawa atribut akun COA untuk validasi kas/bank dan penyesuaian.
type AccountInfo struct {
	ID                string
	Code              string
	Name              string
	Type              enums.AccountType
	IsActive          bool
	IsPostable        bool
	IsTreasuryAccount bool
	IsControlAccount  bool
}

// AccountVerifier adalah consumer-owned port pembaca & validator akun COA.
type AccountVerifier interface {
	ResolvePostableAccountByCode(ctx context.Context, code string) (*AccountInfo, error)
	ResolvePostableAccountsByCodes(ctx context.Context, codes []string) (map[string]*AccountInfo, error)
}

// TreasuryJournalLine adalah satu baris jurnal otomatis SYSTEM_TREASURY.
type TreasuryJournalLine struct {
	AccountID     string
	EntryPosition JournalPosition
	Amount        decimal.Decimal
	Memo          *string
}

// TreasuryJournalInput adalah payload posting jurnal otomatis SYSTEM_TREASURY.
type TreasuryJournalInput struct {
	EntryDate       time.Time
	PaymentNumber   string
	Description     string
	ReferenceNumber *string
	IdempotencyKey  string
	SourceID        string
	Lines           []TreasuryJournalLine
	Actor           string
}

// TreasuryJournalOutput adalah ringkasan jurnal hasil posting atau reversal.
type TreasuryJournalOutput struct {
	JournalEntryID string
	EntryNumber    string
}

// AccountingJournalPort adalah consumer-owned port untuk memposting dan membalik jurnal SYSTEM_TREASURY.
type AccountingJournalPort interface {
	PostTreasuryJournal(ctx context.Context, input TreasuryJournalInput) (*TreasuryJournalOutput, error)
	ReverseTreasuryJournal(ctx context.Context, journalEntryID string, reversalDate time.Time, reason string, actor string) (*TreasuryJournalOutput, error)
}

// AuditEntry membawa metadata jejak audit append-only dari use case treasury.
type AuditEntry struct {
	Actor        string
	Action       string
	ResourceType string
	ResourceID   string
	Before       any
	After        any
	Timestamp    time.Time
}

// AuditWriter adalah consumer-owned port pencatatan audit dalam transaksi yang sama.
type AuditWriter interface {
	Write(ctx context.Context, entry AuditEntry) error
}

// UseCaseConfig menampung konfigurasi bersama untuk seluruh use case treasury.
type UseCaseConfig struct {
	enforceMakerChecker bool
	location            *time.Location
	nowFn               func() time.Time
}

func defaultUseCaseConfig() UseCaseConfig {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	return UseCaseConfig{
		enforceMakerChecker: false,
		location:            loc,
		nowFn:               time.Now,
	}
}

// Option mengonfigurasi opsi perilaku use case treasury.
type Option func(*UseCaseConfig)

// WithMakerChecker mengaktifkan penegakan segregation of duties pada Approve dan VoidPayment.
func WithMakerChecker(enforce bool) Option {
	return func(c *UseCaseConfig) {
		c.enforceMakerChecker = enforce
	}
}

// WithLocation menetapkan zona waktu bisnis untuk validasi tanggal transaksi (payment_date / reversal_date).
func WithLocation(loc *time.Location) Option {
	return func(c *UseCaseConfig) {
		if loc != nil {
			c.location = loc
		}
	}
}

// WithClock memungkinkan injeksi fungsi jam untuk pengujian deterministik.
func WithClock(nowFn func() time.Time) Option {
	return func(c *UseCaseConfig) {
		if nowFn != nil {
			c.nowFn = nowFn
		}
	}
}

// AllocationInput adalah input satu baris alokasi faktur pada command create/update draf.
type AllocationInput struct {
	PurchaseInvoiceID string
	AllocatedAmount   decimal.Decimal
	Notes             *string
}

// AllocationResult adalah hasil satu baris alokasi faktur bagi caller.
type AllocationResult struct {
	ID                string
	PurchaseInvoiceID string
	InvoiceNumber     string
	PayableCOACode    string
	AllocatedAmount   decimal.Decimal
	SettlementID      *string
	Notes             *string
}

// APPaymentResult adalah representasi stabil hasil use case/query Payment Voucher.
type APPaymentResult struct {
	ID                     string
	PaymentNumber          string
	SupplierID             string
	SupplierCode           string
	SupplierName           string
	PaymentDate            time.Time
	PaymentMethod          PaymentMethod
	TreasuryCOACode        string
	TreasuryCOAName        string
	ReferenceNumber        *string
	TotalAllocatedAmount   decimal.Decimal
	BankFeeAmount          decimal.Decimal
	BankFeeCOACode         *string
	EarlyDiscountAmount    decimal.Decimal
	EarlyDiscountCOACode   *string
	WithholdingTaxAmount   decimal.Decimal
	WithholdingTaxCOACode  *string
	WithholdingTaxType     *WithholdingTaxType
	WithholdingTaxRef      *string
	VendorTransferAmount   decimal.Decimal
	NetCashAmount          decimal.Decimal
	Notes                  *string
	Status                 PaymentStatus
	IdempotencyKey         *string
	VoidIdempotencyKey     *string
	JournalEntryID         *string
	ReversalJournalEntryID *string
	ReversalDate           *time.Time
	SubmittedAt            *time.Time
	SubmittedBy            *string
	ApprovedAt             *time.Time
	ApprovedBy             *string
	RejectedAt             *time.Time
	RejectedBy             *string
	RejectionReason        *string
	PostedAt               *time.Time
	PostedBy               *string
	VoidedAt               *time.Time
	VoidedBy               *string
	VoidReason             *string
	CancelledAt            *time.Time
	CancelledBy            *string
	CancelReason           *string
	CreatedAt              time.Time
	CreatedBy              string
	UpdatedAt              time.Time
	UpdatedBy              string
	Allocations            []AllocationResult
}
