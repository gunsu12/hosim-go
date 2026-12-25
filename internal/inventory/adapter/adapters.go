package adapter

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"hosim-go/internal/accounting/account"
	"hosim-go/internal/accounting/journal"
	"hosim-go/internal/catalog/item"
	"hosim-go/internal/database"
	"hosim-go/internal/inventory"
	"hosim-go/internal/organization/storage"
	"hosim-go/internal/sitecontext"
	"hosim-go/pkg/enums"

	"gorm.io/gorm"
)

// CatalogAdapter mengadaptasi modul catalog/item ke inventory.CatalogInventoryReader.
type CatalogAdapter struct {
	getItemUC      item.GetItemUseCase
	productLineSvc item.ProductLineService
}

var _ inventory.CatalogInventoryReader = (*CatalogAdapter)(nil)

// NewCatalogAdapter membuat adapter pembaca metadata item & COA persediaan.
func NewCatalogAdapter(getItemUC item.GetItemUseCase, productLineSvc item.ProductLineService) *CatalogAdapter {
	return &CatalogAdapter{
		getItemUC:      getItemUC,
		productLineSvc: productLineSvc,
	}
}

func (a *CatalogAdapter) GetStockableItem(ctx context.Context, itemID string) (*inventory.CatalogItemInfo, error) {
	if a.getItemUC == nil {
		return nil, errors.New("catalog get item use case belum diinisialisasi")
	}
	detail, err := a.getItemUC.GetByID(ctx, itemID)
	if err != nil {
		return nil, err
	}
	var invCOA *string
	if detail.ProductLine != nil {
		invCOA = detail.ProductLine.InventoryCOACode
		if a.productLineSvc != nil && detail.ProductLine.ID != "" {
			if pl, plErr := a.productLineSvc.GetByID(ctx, detail.ProductLine.ID); plErr == nil && pl != nil && pl.InventoryCOACode != nil {
				invCOA = pl.InventoryCOACode
			}
		}
	}
	return &inventory.CatalogItemInfo{
		ItemID:           detail.ID,
		Code:             detail.Code,
		Name:             detail.Name,
		ItemType:         detail.ItemType,
		InventoryCOACode: invCOA,
		IsActive:         detail.IsActive,
	}, nil
}

// StorageGormAdapter mengadaptasi tabel storages menjadi inventory.StorageChecker (read-only).
type StorageGormAdapter struct {
	db *gorm.DB
}

var _ inventory.StorageChecker = (*StorageGormAdapter)(nil)
var _ inventory.VirtualStorageResolver = (*StorageGormAdapter)(nil)

// NewStorageGormAdapter membuat instance StorageGormAdapter.
func NewStorageGormAdapter(db *gorm.DB) *StorageGormAdapter {
	return &StorageGormAdapter{db: db}
}

func (a *StorageGormAdapter) GetStorageInfo(ctx context.Context, storageID string) (*inventory.StorageInfo, error) {
	if a.db == nil {
		return nil, errors.New("koneksi database storage reader belum diinisialisasi")
	}
	var st storage.Storage
	// Sengaja tanpa filter site_id agar service inventory dapat membedakan storage tidak ditemukan vs milik site lain (422 ErrCrossSiteOperationNotAllowed).
	if err := database.DBFromContextOr(ctx, a.db).
		Select("id", "site_id", "name", "type", "is_virtual_storage").
		Where("id = ?", storageID).
		First(&st).Error; err != nil {
		return nil, err
	}
	return &inventory.StorageInfo{
		ID:               st.ID,
		SiteID:           st.SiteID,
		Name:             st.Name,
		Type:             st.Type,
		IsVirtualStorage: st.IsVirtualStorage,
	}, nil
}

// GetVirtualTransitStorage menemukan lokasi virtual transit aktif pada site aktif untuk alur distribusi stok.
func (a *StorageGormAdapter) GetVirtualTransitStorage(ctx context.Context) (*inventory.StorageInfo, error) {
	if a.db == nil {
		return nil, errors.New("koneksi database storage reader belum diinisialisasi")
	}
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var st storage.Storage
	if err := database.DBFromContextOr(ctx, a.db).
		Select("id", "site_id", "name", "type", "is_virtual_storage").
		Where("site_id = ? AND is_virtual_storage = ? AND type = ?", siteID, true, enums.StorageTypeVirtual).
		Order("created_at ASC, id ASC").
		First(&st).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, inventory.ErrVirtualStorageNotFound
		}
		return nil, err
	}
	return &inventory.StorageInfo{
		ID:               st.ID,
		SiteID:           st.SiteID,
		Name:             st.Name,
		Type:             st.Type,
		IsVirtualStorage: st.IsVirtualStorage,
	}, nil
}

// AccountVerifierAdapter mengadaptasi account.Service menjadi inventory.AccountVerifier.
type AccountVerifierAdapter struct {
	svc account.Service
}

var _ inventory.AccountVerifier = (*AccountVerifierAdapter)(nil)

// NewAccountVerifierAdapter membuat instance AccountVerifierAdapter.
func NewAccountVerifierAdapter(svc account.Service) *AccountVerifierAdapter {
	return &AccountVerifierAdapter{svc: svc}
}

func (a *AccountVerifierAdapter) ResolvePostableAccountByCode(ctx context.Context, code string) (*inventory.COAAccountInfo, error) {
	if a.svc == nil {
		return nil, errors.New("account service belum diinisialisasi")
	}
	clean := strings.TrimSpace(code)
	if clean == "" {
		return nil, fmt.Errorf("%w: kode akun kosong", inventory.ErrAccountNotPostable)
	}
	acc, err := a.svc.GetByCode(ctx, clean)
	if err != nil {
		if errors.Is(err, account.ErrAccountNotFound) {
			return nil, fmt.Errorf("%w: akun '%s' tidak ditemukan", inventory.ErrAccountNotPostable, clean)
		}
		return nil, err
	}
	if !acc.IsActive || !acc.IsPostable {
		return nil, fmt.Errorf("%w: akun %s (%s) non-aktif atau bukan postable", inventory.ErrAccountNotPostable, acc.Code, acc.Name)
	}
	return &inventory.COAAccountInfo{
		ID:          acc.ID,
		Code:        acc.Code,
		Name:        acc.Name,
		AccountType: acc.Type,
		IsActive:    acc.IsActive,
		IsPostable:  acc.IsPostable,
	}, nil
}

// AccountingJournalAdapter mengadaptasi journal.JournalPostingPort menjadi inventory.AccountingJournalPort.
type AccountingJournalAdapter struct {
	port journal.JournalPostingPort
}

var _ inventory.AccountingJournalPort = (*AccountingJournalAdapter)(nil)

// NewAccountingJournalAdapter membuat instance AccountingJournalAdapter.
func NewAccountingJournalAdapter(port journal.JournalPostingPort) *AccountingJournalAdapter {
	return &AccountingJournalAdapter{port: port}
}

func (a *AccountingJournalAdapter) PostInventoryJournal(ctx context.Context, input inventory.InventoryJournalInput) (*inventory.InventoryJournalOutput, error) {
	if a.port == nil {
		return nil, errors.New("accounting journal posting port belum diinisialisasi")
	}
	lines := make([]journal.SystemJournalLine, len(input.Lines))
	for i, l := range input.Lines {
		pos := journal.EntryPositionDebit
		if l.Position == inventory.JournalPositionCredit {
			pos = journal.EntryPositionCredit
		}
		lines[i] = journal.SystemJournalLine{
			AccountID:     l.AccountID,
			EntryPosition: pos,
			Amount:        l.Amount.Round(2),
			Memo:          l.Memo,
		}
	}
	srcMod := "INVENTORY"
	srcID := strings.TrimSpace(input.SourceID)
	ref := strings.TrimSpace(input.ReferenceNumber)
	var refPtr *string
	if ref != "" {
		refPtr = &ref
	}
	key := strings.TrimSpace(input.IdempotencyKey)
	var keyPtr *string
	if key != "" {
		keyPtr = &key
	}
	entry, err := a.port.PostSystemJournal(ctx, journal.PostSystemJournalCommand{
		EntryDate:       input.EntryDate,
		EntryType:       journal.JournalTypeSystemInventory,
		Description:     input.Description,
		ReferenceNumber: refPtr,
		IdempotencyKey:  keyPtr,
		SourceModule:    &srcMod,
		SourceID:        &srcID,
		Lines:           lines,
		Actor:           input.Actor,
	})
	if err != nil {
		return nil, err
	}
	return &inventory.InventoryJournalOutput{
		JournalEntryID: entry.ID,
		EntryNumber:    entry.EntryNumber,
	}, nil
}
