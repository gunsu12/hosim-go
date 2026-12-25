package inventory

import (
	"context"
	"time"

	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
)

// CatalogItemInfo menyimpan informasi minimal item & akun persediaan yang dibutuhkan inventory ops.
type CatalogItemInfo struct {
	ItemID           string
	Code             string
	Name             string
	ItemType         enums.ItemType
	InventoryCOACode *string
	IsActive         bool
}

// CatalogInventoryReader adalah outbound port untuk membaca metadata item dan akun COA persediaan.
type CatalogInventoryReader interface {
	GetStockableItem(ctx context.Context, itemID string) (*CatalogItemInfo, error)
}

// StorageInfo menyimpan metadata lokasi gudang/depo.
type StorageInfo struct {
	ID               string
	SiteID           string
	Name             string
	Type             enums.StorageType
	IsVirtualStorage bool
}

// StorageChecker adalah outbound port untuk memverifikasi lokasi gudang/depo aktif dan non-virtual.
type StorageChecker interface {
	GetStorageInfo(ctx context.Context, storageID string) (*StorageInfo, error)
}

// VirtualStorageResolver adalah outbound port sempit untuk menemukan lokasi virtual transit distribusi.
type VirtualStorageResolver interface {
	GetVirtualTransitStorage(ctx context.Context) (*StorageInfo, error)
}

// COAAccountInfo membawa informasi akun COA untuk posting jurnal inventory.
type COAAccountInfo struct {
	ID          string
	Code        string
	Name        string
	AccountType enums.AccountType
	IsActive    bool
	IsPostable  bool
}

// AccountVerifier adalah outbound port untuk validasi akun COA postable.
type AccountVerifier interface {
	ResolvePostableAccountByCode(ctx context.Context, code string) (*COAAccountInfo, error)
}

// JournalLinePosition menentukan posisi DEBIT atau CREDIT pada baris jurnal.
type JournalLinePosition string

const (
	JournalPositionDebit  JournalLinePosition = "DEBIT"
	JournalPositionCredit JournalLinePosition = "CREDIT"
)

// InventoryJournalLine adalah satu baris jurnal otomatis SYSTEM_INVENTORY.
type InventoryJournalLine struct {
	AccountID string
	Position  JournalLinePosition
	Amount    decimal.Decimal
	Memo      *string
}

// InventoryJournalInput adalah payload posting jurnal otomatis SYSTEM_INVENTORY.
type InventoryJournalInput struct {
	EntryDate       time.Time
	Description     string
	ReferenceNumber string
	IdempotencyKey  string
	SourceID        string
	Lines           []InventoryJournalLine
	Actor           string
}

// InventoryJournalOutput mengembalikan ID dan nomor jurnal hasil posting.
type InventoryJournalOutput struct {
	JournalEntryID string
	EntryNumber    string
}

// AccountingJournalPort adalah outbound port untuk memposting jurnal otomatis SYSTEM_INVENTORY.
type AccountingJournalPort interface {
	PostInventoryJournal(ctx context.Context, input InventoryJournalInput) (*InventoryJournalOutput, error)
}
