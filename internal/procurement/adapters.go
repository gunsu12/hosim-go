package procurement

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
	"hosim-go/internal/organization/department"
	"hosim-go/internal/organization/storage"
	"hosim-go/pkg/enums"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

var (
	errNilStockPort      = errors.New("inventory purchase stock port belum diinisialisasi")
	errNilAvailPort      = errors.New("inventory availability reader belum diinisialisasi")
	errNilCatalogUseCase = errors.New("catalog get item use case belum diinisialisasi")
	errNilStorageDB      = errors.New("koneksi database storage reader belum diinisialisasi")
	errNilDepartmentSvc  = errors.New("department service belum diinisialisasi")
	errNilAccountSvc     = errors.New("account service belum diinisialisasi")
	errNilJournalPort    = errors.New("accounting journal posting port belum diinisialisasi")
)

// InventoryAdapter mengadaptasi port modul inventory menjadi InventoryStockPort milik procurement.
type InventoryAdapter struct {
	stockPort inventory.PurchaseStockPort
	reader    inventory.StockAvailabilityReader
}

var _ InventoryStockPort = (*InventoryAdapter)(nil)

// NewInventoryAdapter membuat instance InventoryAdapter baru.
func NewInventoryAdapter(stockPort inventory.PurchaseStockPort, reader inventory.StockAvailabilityReader) *InventoryAdapter {
	return &InventoryAdapter{
		stockPort: stockPort,
		reader:    reader,
	}
}

// ReceivePurchase meneruskan perintah penerimaan barang pengadaan ke modul inventory.
func (a *InventoryAdapter) ReceivePurchase(ctx context.Context, input StockReceiptInput) (*StockReceiptOutput, error) {
	if a.stockPort == nil {
		return nil, errNilStockPort
	}

	items := make([]inventory.ReceivePurchaseItem, len(input.Items))
	for i, it := range input.Items {
		items[i] = inventory.ReceivePurchaseItem{
			ItemID:        it.ItemID,
			BatchNumber:   it.BatchNumber,
			ExpiredDate:   it.ExpiredDate,
			Quantity:      it.Quantity,
			HNA:           it.HNA,
			PurchasePrice: it.PurchasePrice,
			Notes:         it.Notes,
		}
	}

	res, err := a.stockPort.ReceivePurchase(ctx, inventory.ReceivePurchaseCommand{
		StorageID:       input.StorageID,
		ReferenceID:     input.ReferenceID,
		ReferenceNumber: input.ReferenceNumber,
		IdempotencyKey:  input.IdempotencyKey,
		Actor:           input.Actor,
		Items:           items,
	})
	if err != nil {
		return nil, translateInventoryError(err)
	}

	lines := make([]StockReceiptLineOutput, len(res.Lines))
	for i, line := range res.Lines {
		lines[i] = StockReceiptLineOutput{
			ItemID:          line.ItemID,
			StockBalanceID:  line.StockBalanceID,
			StockBatchID:    line.StockBatchID,
			StockMovementID: line.StockMovementID,
			QuantityAdded:   line.QuantityAdded,
			BalanceBefore:   line.BalanceBefore,
			BalanceAfter:    line.BalanceAfter,
		}
	}

	return &StockReceiptOutput{
		StorageID:   res.StorageID,
		ReferenceID: res.ReferenceID,
		Lines:       lines,
	}, nil
}

// ReturnPurchase meneruskan perintah retur pembelian barang ke modul inventory.
func (a *InventoryAdapter) ReturnPurchase(ctx context.Context, input StockReturnInput) (*StockReturnOutput, error) {
	if a.stockPort == nil {
		return nil, errNilStockPort
	}

	items := make([]inventory.ReturnPurchaseItem, len(input.Items))
	for i, it := range input.Items {
		items[i] = inventory.ReturnPurchaseItem{
			ItemID:      it.ItemID,
			BatchNumber: it.BatchNumber,
			ExpiredDate: it.ExpiredDate,
			Quantity:    it.Quantity,
			Notes:       it.Notes,
		}
	}

	res, err := a.stockPort.ReturnPurchase(ctx, inventory.ReturnPurchaseCommand{
		StorageID:       input.StorageID,
		ReferenceID:     input.ReferenceID,
		ReferenceNumber: input.ReferenceNumber,
		IdempotencyKey:  input.IdempotencyKey,
		Reason:          input.Reason,
		Actor:           input.Actor,
		Items:           items,
	})
	if err != nil {
		return nil, translateInventoryError(err)
	}

	lines := make([]StockReturnLineOutput, len(res.Lines))
	for i, line := range res.Lines {
		lines[i] = StockReturnLineOutput{
			ItemID:            line.ItemID,
			StockBalanceID:    line.StockBalanceID,
			StockBatchID:      line.StockBatchID,
			StockMovementID:   line.StockMovementID,
			QuantityDeducted:  line.QuantityDeducted,
			UnitPurchasePrice: line.UnitPurchasePrice,
			BalanceBefore:     line.BalanceBefore,
			BalanceAfter:      line.BalanceAfter,
		}
	}

	return &StockReturnOutput{
		StorageID:   res.StorageID,
		ReferenceID: res.ReferenceID,
		Lines:       lines,
	}, nil
}

// ListLowStock membaca daftar item di bawah min_stock dari modul inventory.
func (a *InventoryAdapter) ListLowStock(ctx context.Context, filter LowStockFilter) ([]LowStockSnapshot, int64, error) {
	if a.reader == nil {
		return nil, 0, errNilAvailPort
	}

	rows, total, err := a.reader.ListLowStock(ctx, inventory.LowStockQuery{
		StorageID: filter.StorageID,
		ItemIDs:   filter.ItemIDs,
		Page:      filter.Page,
		Limit:     filter.Limit,
	})
	if err != nil {
		return nil, 0, translateInventoryError(err)
	}

	snapshots := make([]LowStockSnapshot, len(rows))
	for i, row := range rows {
		snapshots[i] = LowStockSnapshot{
			StockBalanceID:    row.StockBalanceID,
			StorageID:         row.StorageID,
			ItemID:            row.ItemID,
			PhysicalQuantity:  row.PhysicalQuantity,
			ReservedQuantity:  row.ReservedQuantity,
			AvailableQuantity: row.AvailableQuantity,
			MinStock:          row.MinStock,
			MaxStock:          row.MaxStock,
		}
	}

	return snapshots, total, nil
}

func translateInventoryError(err error) error {
	switch {
	case errors.Is(err, inventory.ErrInsufficientStock),
		errors.Is(err, inventory.ErrInsufficientBatchStock),
		errors.Is(err, inventory.ErrReservationExceedsStock):
		return fmt.Errorf("%w: %v", ErrInsufficientStockForReturn, err)
	case errors.Is(err, inventory.ErrBatchNotFound),
		errors.Is(err, inventory.ErrBatchInactive):
		return fmt.Errorf("%w: %v", ErrBatchNotFoundForReturn, err)
	case errors.Is(err, inventory.ErrBatchAndExpiryRequired):
		return fmt.Errorf("%w: %v", ErrBatchAndExpiryRequired, err)
	case errors.Is(err, inventory.ErrDuplicateIdempotencyKey):
		return fmt.Errorf("%w: %v", ErrDuplicateIdempotencyKey, err)
	default:
		return err
	}
}

// CatalogItemAdapter mengadaptasi item.GetItemUseCase & item.ProductLineService menjadi CatalogItemReader.
type CatalogItemAdapter struct {
	getItemUC      item.GetItemUseCase
	productLineSvc item.ProductLineService
}

var _ CatalogItemReader = (*CatalogItemAdapter)(nil)

// NewCatalogItemAdapter membuat adapter pembaca item katalog dan pemetaan COA lini produk.
func NewCatalogItemAdapter(getItemUC item.GetItemUseCase, productLineSvc item.ProductLineService) *CatalogItemAdapter {
	return &CatalogItemAdapter{
		getItemUC:      getItemUC,
		productLineSvc: productLineSvc,
	}
}

// GetPurchasableItem mengambil metadata item, multi-UOM, dan COA lini produk dari modul catalog.
func (a *CatalogItemAdapter) GetPurchasableItem(ctx context.Context, itemID string) (*CatalogItemInfo, error) {
	if a.getItemUC == nil {
		return nil, errNilCatalogUseCase
	}

	detail, err := a.getItemUC.GetByID(ctx, itemID)
	if err != nil {
		if errors.Is(err, item.ErrItemNotFound) {
			return nil, fmt.Errorf("%w: %s", ErrItemNotFound, itemID)
		}
		return nil, err
	}

	units := make([]CatalogUnitInfo, len(detail.Units))
	for i, u := range detail.Units {
		units[i] = CatalogUnitInfo{
			UnitID:           u.ID,
			UnitName:         u.UnitName,
			ConversionFactor: decimal.NewFromFloat(u.ConversionFactor),
			IsBaseUnit:       u.IsBaseUnit,
			IsPurchaseUnit:   u.IsPurchaseUnit,
		}
	}

	var medType *enums.MedicationType
	if detail.Medication != nil && detail.Medication.MedicationType != "" {
		mt := detail.Medication.MedicationType
		medType = &mt
	}

	var coaInfo *CatalogProductLineCOA
	if detail.ProductLine != nil {
		coaInfo = &CatalogProductLineCOA{
			InventoryCOACode: detail.ProductLine.InventoryCOACode,
		}
		if a.productLineSvc != nil && detail.ProductLine.ID != "" {
			if pl, plErr := a.productLineSvc.GetByID(ctx, detail.ProductLine.ID); plErr == nil && pl != nil {
				coaInfo.InventoryCOACode = pl.InventoryCOACode
				coaInfo.AssetCOACode = pl.AssetCOACode
				coaInfo.PurchaseDiscountCOACode = pl.PurchaseDiscountCOACode
				coaInfo.PurchaseTaxCOACode = pl.PurchaseTaxCOACode
			}
		}
	}

	return &CatalogItemInfo{
		ItemID:         detail.ID,
		Code:           detail.Code,
		Name:           detail.Name,
		ItemType:       detail.ItemType,
		MedicationType: medType,
		IsActive:       detail.IsActive,
		Units:          units,
		ProductLineCOA: coaInfo,
	}, nil
}

// StorageGormAdapter mengimplementasikan StorageReader secara read-only terhadap tabel storages.
type StorageGormAdapter struct {
	db *gorm.DB
}

var _ StorageReader = (*StorageGormAdapter)(nil)

// NewStorageGormAdapter membuat StorageReader berbasis query read-only GORM.
func NewStorageGormAdapter(db *gorm.DB) *StorageGormAdapter {
	return &StorageGormAdapter{db: db}
}

// GetStorageInfo mengambil informasi lokasi gudang/depo dari modul organization/storage.
func (a *StorageGormAdapter) GetStorageInfo(ctx context.Context, storageID string) (*StorageInfo, error) {
	if a.db == nil {
		return nil, errNilStorageDB
	}

	var st storage.Storage
	err := database.DBFromContextOr(ctx, a.db).
		Select("id", "name", "type", "departement_id").
		First(&st, "id = ?", storageID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: %s", ErrStorageNotFound, storageID)
		}
		return nil, err
	}

	return &StorageInfo{
		ID:           st.ID,
		Name:         st.Name,
		Type:         st.Type,
		DepartmentID: st.DepartementID,
		IsActive:     true,
	}, nil
}

// DepartmentAdapter mengadaptasi department.Service menjadi DepartmentReader.
type DepartmentAdapter struct {
	svc department.Service
}

var _ DepartmentReader = (*DepartmentAdapter)(nil)

// NewDepartmentAdapter membuat adapter verifikasi departemen.
func NewDepartmentAdapter(svc department.Service) *DepartmentAdapter {
	return &DepartmentAdapter{svc: svc}
}

// IsActiveDepartment memeriksa apakah departemen terdaftar dan berstatus aktif.
func (a *DepartmentAdapter) IsActiveDepartment(ctx context.Context, departmentID string) (bool, error) {
	if a.svc == nil {
		return false, errNilDepartmentSvc
	}

	dept, err := a.svc.GetDepartementByID(ctx, departmentID)
	if err != nil {
		if errors.Is(err, department.ErrDepartementNotFound) {
			return false, fmt.Errorf("%w: %s", ErrDepartmentNotFound, departmentID)
		}
		return false, err
	}
	return dept.IsActive, nil
}

// AccountVerifierAdapter mengadaptasi account.Service menjadi AccountVerifier.
type AccountVerifierAdapter struct {
	svc account.Service
}

var _ AccountVerifier = (*AccountVerifierAdapter)(nil)

// NewAccountVerifierAdapter membuat adapter verifikasi akun COA berdasarkan kode akun.
func NewAccountVerifierAdapter(svc account.Service) *AccountVerifierAdapter {
	return &AccountVerifierAdapter{svc: svc}
}

// ResolvePostableAccountByCode memverifikasi keberadaan, status aktif, dan status postable akun COA.
func (a *AccountVerifierAdapter) ResolvePostableAccountByCode(ctx context.Context, code string) (*COAAccountInfo, error) {
	if a.svc == nil {
		return nil, errNilAccountSvc
	}

	cleanCode := strings.TrimSpace(code)
	if cleanCode == "" {
		return nil, fmt.Errorf("%w: kode akun kosong", ErrAccountNotPostable)
	}

	acc, err := a.svc.GetByCode(ctx, cleanCode)
	if err != nil {
		if errors.Is(err, account.ErrAccountNotFound) {
			return nil, fmt.Errorf("%w: akun '%s' tidak ditemukan", ErrAccountNotPostable, cleanCode)
		}
		return nil, err
	}
	if !acc.IsActive || !acc.IsPostable {
		return nil, fmt.Errorf("%w: akun %s (%s) tidak aktif atau bukan akun leaf postable", ErrAccountNotPostable, acc.Code, acc.Name)
	}

	return &COAAccountInfo{
		ID:          acc.ID,
		Code:        acc.Code,
		Name:        acc.Name,
		AccountType: acc.Type,
		IsActive:    acc.IsActive,
		IsPostable:  acc.IsPostable,
	}, nil
}

type journalBackendPort interface {
	journal.JournalPostingPort
	ReverseJournal(ctx context.Context, id string, req journal.ReverseJournalRequest, actor string) (*journal.JournalResponse, error)
}

// AccountingJournalAdapter mengadaptasi journal.Service menjadi AccountingJournalPort.
type AccountingJournalAdapter struct {
	port journalBackendPort
}

var _ AccountingJournalPort = (*AccountingJournalAdapter)(nil)

// NewAccountingJournalAdapter membuat adapter posting & reversal jurnal sistem untuk modul pengadaan.
func NewAccountingJournalAdapter(port journalBackendPort) *AccountingJournalAdapter {
	return &AccountingJournalAdapter{port: port}
}

// PostProcurementJournal mengirim perintah posting jurnal otomatis bertipe SYSTEM_PROCUREMENT ke modul accounting.
func (a *AccountingJournalAdapter) PostProcurementJournal(ctx context.Context, input ProcurementJournalInput) (*ProcurementJournalOutput, error) {
	if a.port == nil {
		return nil, errNilJournalPort
	}

	lines := make([]journal.SystemJournalLine, len(input.Lines))
	for i, l := range input.Lines {
		pos := journal.EntryPositionDebit
		if l.EntryPosition == JournalEntryPositionCredit {
			pos = journal.EntryPositionCredit
		}
		lines[i] = journal.SystemJournalLine{
			AccountID:     l.AccountID,
			EntryPosition: pos,
			Amount:        l.Amount.Round(2),
			Memo:          l.Memo,
			DepartmentID:  l.DepartmentID,
		}
	}

	sourceMod := strings.TrimSpace(input.SourceModule)
	if sourceMod == "" {
		sourceMod = "PROCUREMENT"
	}
	sourceID := strings.TrimSpace(input.SourceID)

	entry, err := a.port.PostSystemJournal(ctx, journal.PostSystemJournalCommand{
		EntryDate:       input.EntryDate,
		EntryType:       journal.JournalTypeSystemProcurement,
		Description:     input.Description,
		ReferenceNumber: input.ReferenceNumber,
		IdempotencyKey:  input.IdempotencyKey,
		SourceModule:    &sourceMod,
		SourceID:        &sourceID,
		Lines:           lines,
		Actor:           input.Actor,
	})
	if err != nil {
		return nil, err
	}

	return &ProcurementJournalOutput{
		JournalEntryID: entry.ID,
		EntryNumber:    entry.EntryNumber,
	}, nil
}

// ReverseProcurementJournal membalik jurnal otomatis pengadaan secara atomik saat faktur POSTED dibatalkan (void).
func (a *AccountingJournalAdapter) ReverseProcurementJournal(ctx context.Context, journalEntryID, reason, actor string) (*ProcurementJournalOutput, error) {
	if a.port == nil {
		return nil, errNilJournalPort
	}
	res, err := a.port.ReverseJournal(ctx, strings.TrimSpace(journalEntryID), journal.ReverseJournalRequest{
		Reason: strings.TrimSpace(reason),
	}, actor)
	if err != nil {
		return nil, err
	}
	return &ProcurementJournalOutput{
		JournalEntryID: res.ID,
		EntryNumber:    res.EntryNumber,
	}, nil
}
