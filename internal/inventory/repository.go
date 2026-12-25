package inventory

import (
	"context"
	"errors"
	"strings"
	"time"
	"uuid"

	"hosim-go/internal/database"
	"hosim-go/internal/sitecontext"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StockBalanceAggregateRow merepresentasikan agregasi saldo lokasi vs seluruh lokasi per item.
type StockBalanceAggregateRow struct {
	ItemID           string
	OnHandAll        decimal.Decimal
	OnHandLocation   decimal.Decimal
	ReservedLocation decimal.Decimal
	MinStock         decimal.Decimal
	MaxStock         decimal.Decimal
}

// Repository adalah port persistence untuk saldo stok, batch FEFO, dan kartu stok.
type Repository interface {
	FindOrCreateBalanceForUpdate(ctx context.Context, storageID, itemID, actor string) (*StockBalance, error)
	FindBalanceForUpdate(ctx context.Context, storageID, itemID string) (*StockBalance, error)
	FindBalanceByID(ctx context.Context, id string) (*StockBalance, error)
	ExistsBalanceByID(ctx context.Context, id string) (bool, error)
	FindBalanceByIDForUpdate(ctx context.Context, id string) (*StockBalance, error)
	FindBalanceByStorageItem(ctx context.Context, storageID, itemID string) (*StockBalance, error)
	ListBalances(ctx context.Context, params ListBalanceParams) ([]StockBalance, int64, error)
	ListLowStock(ctx context.Context, query LowStockQuery) ([]StockBalance, int64, error)
	ListBalancesForReplenishment(ctx context.Context, query ReplenishmentQuery) ([]StockBalance, error)
	AggregateBalancesByItems(ctx context.Context, storageID string, itemIDs []string) ([]StockBalanceAggregateRow, error)
	AggregateDispenseUsageByItems(ctx context.Context, storageID string, itemIDs []string, since time.Time) (map[string]decimal.Decimal, error)
	UpdateBalance(ctx context.Context, balance *StockBalance) error

	FindOrCreateBatchForUpdate(ctx context.Context, balanceID, batchNumber string, expiredDate time.Time, hna, purchasePrice decimal.Decimal, actor string) (*StockBatch, bool, error)
	FindBatchForUpdate(ctx context.Context, balanceID, batchNumber string, expiredDate time.Time) (*StockBatch, error)
	ListActiveBatchesFEFOForUpdate(ctx context.Context, balanceID string) ([]StockBatch, error)
	UpdateBatch(ctx context.Context, batch *StockBatch) error

	AppendMovement(ctx context.Context, movement *StockMovement) error
	ListMovements(ctx context.Context, balanceID string, params ListMovementParams) ([]StockMovement, int64, error)

	FindIdempotency(ctx context.Context, operation, key string) (*InventoryIdempotencyKey, error)
	SaveIdempotency(ctx context.Context, rec *InventoryIdempotencyKey) error
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository membuat instance Repository inventory berbasis GORM.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func (r *gormRepository) FindOrCreateBalanceForUpdate(ctx context.Context, storageID, itemID, actor string) (*StockBalance, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	seed := StockBalance{
		ID:               uuid.NewV7().String(),
		SiteID:           siteID,
		StorageID:        storageID,
		ItemID:           itemID,
		Quantity:         decimal.Zero,
		ReservedQuantity: decimal.Zero,
		MinStock:         decimal.Zero,
		MaxStock:         decimal.Zero,
		CreatedAt:        now,
		CreatedBy:        actor,
		UpdatedAt:        now,
		UpdatedBy:        actor,
	}

	if err := r.conn(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "site_id"}, {Name: "storage_id"}, {Name: "item_id"}},
			DoNothing: true,
		}).
		Create(&seed).Error; err != nil {
		return nil, err
	}

	return r.FindBalanceForUpdate(ctx, storageID, itemID)
}

func (r *gormRepository) FindBalanceForUpdate(ctx context.Context, storageID, itemID string) (*StockBalance, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var bal StockBalance
	err = r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("site_id = ? AND storage_id = ? AND item_id = ?", siteID, storageID, itemID).
		First(&bal).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBalanceNotFound
		}
		return nil, err
	}
	return &bal, nil
}

func (r *gormRepository) FindBalanceByID(ctx context.Context, id string) (*StockBalance, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var bal StockBalance
	err = r.conn(ctx).
		Preload("Batches", func(db *gorm.DB) *gorm.DB {
			return db.Where("is_active = ? AND quantity > 0", true).Order("expired_date ASC, created_at ASC")
		}).
		First(&bal, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBalanceNotFound
		}
		return nil, err
	}
	return &bal, nil
}

func (r *gormRepository) ExistsBalanceByID(ctx context.Context, id string) (bool, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return false, err
	}
	var count int64
	if err := r.conn(ctx).Model(&StockBalance{}).Where("id = ? AND site_id = ?", id, siteID).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *gormRepository) FindBalanceByIDForUpdate(ctx context.Context, id string) (*StockBalance, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var bal StockBalance
	err = r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&bal, "id = ? AND site_id = ?", id, siteID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBalanceNotFound
		}
		return nil, err
	}
	return &bal, nil
}

func (r *gormRepository) FindBalanceByStorageItem(ctx context.Context, storageID, itemID string) (*StockBalance, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var bal StockBalance
	err = r.conn(ctx).
		Where("site_id = ? AND storage_id = ? AND item_id = ?", siteID, storageID, itemID).
		First(&bal).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBalanceNotFound
		}
		return nil, err
	}
	return &bal, nil
}

func (r *gormRepository) ListBalances(ctx context.Context, params ListBalanceParams) ([]StockBalance, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normalizePagination(params.Page, params.Limit, 20, 100)

	q := r.conn(ctx).Model(&StockBalance{}).Where("site_id = ?", siteID)
	if params.StorageID != "" {
		q = q.Where("storage_id = ?", params.StorageID)
	}
	if params.ItemID != "" {
		q = q.Where("item_id = ?", params.ItemID)
	}
	if params.IsLowStock != nil {
		if *params.IsLowStock {
			q = q.Where("min_stock > 0 AND (quantity - reserved_quantity) < min_stock")
		} else {
			q = q.Where("min_stock = 0 OR (quantity - reserved_quantity) >= min_stock")
		}
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []StockBalance
	if err := q.Order("updated_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) ListLowStock(ctx context.Context, query LowStockQuery) ([]StockBalance, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normalizePagination(query.Page, query.Limit, 20, 100)

	q := r.conn(ctx).Model(&StockBalance{}).
		Where("site_id = ? AND min_stock > 0 AND (quantity - reserved_quantity) < min_stock", siteID)
	if query.StorageID != nil && *query.StorageID != "" {
		q = q.Where("storage_id = ?", *query.StorageID)
	}
	if len(query.ItemIDs) > 0 {
		q = q.Where("item_id IN ?", query.ItemIDs)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []StockBalance
	if err := q.Order("(min_stock - (quantity - reserved_quantity)) DESC").
		Offset((page - 1) * limit).
		Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) ListBalancesForReplenishment(ctx context.Context, query ReplenishmentQuery) ([]StockBalance, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	limit := query.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}

	q := r.conn(ctx).Model(&StockBalance{}).Where("site_id = ?", siteID)
	if sid := strings.TrimSpace(query.StorageID); sid != "" {
		q = q.Where("storage_id = ?", sid)
	}
	if len(query.ItemIDs) > 0 {
		q = q.Where("item_id IN ?", query.ItemIDs)
	}
	if query.OnlyBelow {
		if strings.EqualFold(strings.TrimSpace(query.Target), "MIN") {
			q = q.Where("min_stock > 0 AND (quantity - reserved_quantity) < min_stock")
		} else {
			q = q.Where("(max_stock > 0 AND (quantity - reserved_quantity) < max_stock) OR (max_stock = 0 AND min_stock > 0 AND (quantity - reserved_quantity) < min_stock)")
		}
	}

	var rows []StockBalance
	err = q.Order("(CASE WHEN min_stock > 0 THEN min_stock - (quantity - reserved_quantity) ELSE max_stock - (quantity - reserved_quantity) END) DESC, updated_at DESC").
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *gormRepository) AggregateBalancesByItems(ctx context.Context, storageID string, itemIDs []string) ([]StockBalanceAggregateRow, error) {
	if len(itemIDs) == 0 {
		return nil, nil
	}
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	sid := strings.TrimSpace(storageID)
	var rows []StockBalanceAggregateRow
	err = r.conn(ctx).
		Model(&StockBalance{}).
		Select(
			"item_id, "+
				"COALESCE(SUM(quantity - reserved_quantity), 0) AS on_hand_all, "+
				"COALESCE(SUM(CASE WHEN storage_id = ? THEN (quantity - reserved_quantity) ELSE 0 END), 0) AS on_hand_location, "+
				"COALESCE(SUM(CASE WHEN storage_id = ? THEN reserved_quantity ELSE 0 END), 0) AS reserved_location, "+
				"COALESCE(MAX(CASE WHEN storage_id = ? THEN min_stock ELSE 0 END), 0) AS min_stock, "+
				"COALESCE(MAX(CASE WHEN storage_id = ? THEN max_stock ELSE 0 END), 0) AS max_stock",
			sid, sid, sid, sid,
		).
		Where("site_id = ? AND item_id IN ?", siteID, itemIDs).
		Group("item_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *gormRepository) AggregateDispenseUsageByItems(ctx context.Context, storageID string, itemIDs []string, since time.Time) (map[string]decimal.Decimal, error) {
	out := make(map[string]decimal.Decimal, len(itemIDs))
	if len(itemIDs) == 0 {
		return out, nil
	}
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	type usageRow struct {
		ItemID     string
		TotalUsage decimal.Decimal
	}
	q := r.conn(ctx).
		Table("stock_movements sm").
		Select("sb.item_id, COALESCE(SUM(ABS(sm.quantity)), 0) AS total_usage").
		Joins("JOIN stock_balances sb ON sb.id = sm.stock_balance_id").
		Where("sb.site_id = ? AND sb.item_id IN ? AND sm.movement_type IN ? AND sm.created_at >= ?", siteID, itemIDs, []MovementType{MovementTypeDispense, MovementTypeTransferOut, MovementTypeDistributionOut}, since)
	if sid := strings.TrimSpace(storageID); sid != "" {
		q = q.Where("sb.storage_id = ?", sid)
	}
	var rows []usageRow
	if err := q.Group("sb.item_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ItemID] = row.TotalUsage
	}
	return out, nil
}

func (r *gormRepository) UpdateBalance(ctx context.Context, balance *StockBalance) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&StockBalance{}).
		Where("id = ? AND site_id = ?", balance.ID, siteID).
		Select("quantity", "reserved_quantity", "min_stock", "max_stock", "updated_at", "updated_by").
		Updates(balance).Error
}

func (r *gormRepository) FindOrCreateBatchForUpdate(
	ctx context.Context,
	balanceID, batchNumber string,
	expiredDate time.Time,
	hna, purchasePrice decimal.Decimal,
	actor string,
) (*StockBatch, bool, error) {
	expDateOnly := time.Date(expiredDate.Year(), expiredDate.Month(), expiredDate.Day(), 0, 0, 0, 0, time.UTC)

	// Cek apakah sudah ada terlebih dahulu sebelum insert agar tahu apakah baru dibuat.
	var existing StockBatch
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("stock_balance_id = ? AND batch_number = ? AND expired_date = ?", balanceID, batchNumber, expDateOnly).
		First(&existing).Error
	if err == nil {
		return &existing, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}

	now := time.Now().UTC()
	seed := StockBatch{
		ID:             uuid.NewV7().String(),
		StockBalanceID: balanceID,
		BatchNumber:    batchNumber,
		ExpiredDate:    expDateOnly,
		Quantity:       decimal.Zero,
		HNA:            hna,
		PurchasePrice:  purchasePrice,
		IsActive:       true,
		CreatedAt:      now,
		CreatedBy:      actor,
		UpdatedAt:      now,
		UpdatedBy:      actor,
	}

	res := r.conn(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "stock_balance_id"}, {Name: "batch_number"}, {Name: "expired_date"}},
			DoNothing: true,
		}).
		Create(&seed)
	if res.Error != nil {
		return nil, false, res.Error
	}

	batch, err := r.FindBatchForUpdate(ctx, balanceID, batchNumber, expDateOnly)
	if err != nil {
		return nil, false, err
	}
	return batch, res.RowsAffected > 0, nil
}

func (r *gormRepository) FindBatchForUpdate(ctx context.Context, balanceID, batchNumber string, expiredDate time.Time) (*StockBatch, error) {
	expDateOnly := time.Date(expiredDate.Year(), expiredDate.Month(), expiredDate.Day(), 0, 0, 0, 0, time.UTC)
	var batch StockBatch
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("stock_balance_id = ? AND batch_number = ? AND expired_date = ?", balanceID, batchNumber, expDateOnly).
		First(&batch).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBatchNotFound
		}
		return nil, err
	}
	return &batch, nil
}

func (r *gormRepository) ListActiveBatchesFEFOForUpdate(ctx context.Context, balanceID string) ([]StockBatch, error) {
	var batches []StockBatch
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("stock_balance_id = ? AND is_active = ? AND quantity > 0", balanceID, true).
		Order("expired_date ASC, created_at ASC").
		Find(&batches).Error
	if err != nil {
		return nil, err
	}
	return batches, nil
}

func (r *gormRepository) UpdateBatch(ctx context.Context, batch *StockBatch) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&StockBatch{}).
		Where("id = ? AND stock_balance_id IN (SELECT id FROM stock_balances WHERE site_id = ?)", batch.ID, siteID).
		Select("quantity", "hna", "purchase_price", "is_active", "updated_at", "updated_by").
		Updates(batch).Error
}

func (r *gormRepository) AppendMovement(ctx context.Context, movement *StockMovement) error {
	return r.conn(ctx).Create(movement).Error
}

func (r *gormRepository) ListMovements(ctx context.Context, balanceID string, params ListMovementParams) ([]StockMovement, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normalizePagination(params.Page, params.Limit, 20, 100)

	q := r.conn(ctx).Model(&StockMovement{}).
		Where("stock_balance_id = ? AND EXISTS (SELECT 1 FROM stock_balances sb WHERE sb.id = stock_movements.stock_balance_id AND sb.site_id = ?)", balanceID, siteID)
	if params.MovementType != nil && params.MovementType.IsValid() {
		q = q.Where("movement_type = ?", *params.MovementType)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []StockMovement
	if err := q.Order("created_at DESC, id DESC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) FindIdempotency(ctx context.Context, operation, key string) (*InventoryIdempotencyKey, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rec InventoryIdempotencyKey
	err = r.conn(ctx).First(&rec, "site_id = ? AND operation = ? AND idempotency_key = ?", siteID, operation, key).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

func (r *gormRepository) SaveIdempotency(ctx context.Context, rec *InventoryIdempotencyKey) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	rec.SiteID = siteID
	if err := r.conn(ctx).Create(rec).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrDuplicateIdempotencyKey
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrDuplicateIdempotencyKey
		}
		return err
	}
	return nil
}

func normalizePagination(page, limit, defaultLimit, maxLimit int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	return page, limit
}
