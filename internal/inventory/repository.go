package inventory

import (
	"context"
	"errors"
	"time"
	"uuid"

	"hosim-go/internal/database"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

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
	now := time.Now().UTC()
	seed := StockBalance{
		ID:               uuid.NewV7().String(),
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
			Columns:   []clause.Column{{Name: "storage_id"}, {Name: "item_id"}},
			DoNothing: true,
		}).
		Create(&seed).Error; err != nil {
		return nil, err
	}

	return r.FindBalanceForUpdate(ctx, storageID, itemID)
}

func (r *gormRepository) FindBalanceForUpdate(ctx context.Context, storageID, itemID string) (*StockBalance, error) {
	var bal StockBalance
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("storage_id = ? AND item_id = ?", storageID, itemID).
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
	var bal StockBalance
	err := r.conn(ctx).
		Preload("Batches", func(db *gorm.DB) *gorm.DB {
			return db.Where("is_active = ? AND quantity > 0", true).Order("expired_date ASC, created_at ASC")
		}).
		First(&bal, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBalanceNotFound
		}
		return nil, err
	}
	return &bal, nil
}

func (r *gormRepository) ExistsBalanceByID(ctx context.Context, id string) (bool, error) {
	var count int64
	if err := r.conn(ctx).Model(&StockBalance{}).Where("id = ?", id).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *gormRepository) FindBalanceByIDForUpdate(ctx context.Context, id string) (*StockBalance, error) {
	var bal StockBalance
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&bal, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBalanceNotFound
		}
		return nil, err
	}
	return &bal, nil
}

func (r *gormRepository) FindBalanceByStorageItem(ctx context.Context, storageID, itemID string) (*StockBalance, error) {
	var bal StockBalance
	err := r.conn(ctx).
		Where("storage_id = ? AND item_id = ?", storageID, itemID).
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
	page, limit := normalizePagination(params.Page, params.Limit, 20, 100)

	q := r.conn(ctx).Model(&StockBalance{})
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
	page, limit := normalizePagination(query.Page, query.Limit, 20, 100)

	q := r.conn(ctx).Model(&StockBalance{}).
		Where("min_stock > 0 AND (quantity - reserved_quantity) < min_stock")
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

func (r *gormRepository) UpdateBalance(ctx context.Context, balance *StockBalance) error {
	return r.conn(ctx).
		Model(&StockBalance{}).
		Where("id = ?", balance.ID).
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
	return r.conn(ctx).
		Model(&StockBatch{}).
		Where("id = ?", batch.ID).
		Select("quantity", "hna", "purchase_price", "is_active", "updated_at", "updated_by").
		Updates(batch).Error
}

func (r *gormRepository) AppendMovement(ctx context.Context, movement *StockMovement) error {
	return r.conn(ctx).Create(movement).Error
}

func (r *gormRepository) ListMovements(ctx context.Context, balanceID string, params ListMovementParams) ([]StockMovement, int64, error) {
	page, limit := normalizePagination(params.Page, params.Limit, 20, 100)

	q := r.conn(ctx).Model(&StockMovement{}).Where("stock_balance_id = ?", balanceID)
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
	var rec InventoryIdempotencyKey
	err := r.conn(ctx).First(&rec, "operation = ? AND idempotency_key = ?", operation, key).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

func (r *gormRepository) SaveIdempotency(ctx context.Context, rec *InventoryIdempotencyKey) error {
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
