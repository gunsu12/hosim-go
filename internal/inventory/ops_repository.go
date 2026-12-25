package inventory

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/sitecontext"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OpsRepository mendefinisikan kontrak persistence untuk Near-Expiry, Batch Quarantine, Stock Opname, dan Transfer Requests.
type OpsRepository interface {
	ListExpiringBatches(ctx context.Context, params ListExpiringBatchesParams) ([]ExpiringBatchResponse, int64, error)
	FindBatchByIDForUpdate(ctx context.Context, batchID string) (*StockBatch, error)
	FindBatchSnapshot(ctx context.Context, storageID, itemID, batchNumber string, expiredDate time.Time) (*StockBatch, error)

	NextOpnameNumber(ctx context.Context, date time.Time) (string, error)
	CreateOpname(ctx context.Context, op *StockOpname) error
	FindOpnameByID(ctx context.Context, id string) (*StockOpname, error)
	FindOpnameByIDForUpdate(ctx context.Context, id string) (*StockOpname, error)
	FindOpnameByIdempotencyKey(ctx context.Context, key string) (*StockOpname, error)
	ListOpnames(ctx context.Context, params ListOpnamesParams) ([]StockOpname, int64, error)
	UpdateOpnameDraft(ctx context.Context, op *StockOpname) error
	UpdateOpnamePosted(ctx context.Context, op *StockOpname) error
	UpdateOpnameCancelled(ctx context.Context, op *StockOpname) error

	NextTransferRequestNumber(ctx context.Context, date time.Time) (string, error)
	CreateTransferRequest(ctx context.Context, tr *StockTransferRequest) error
	FindTransferRequestByID(ctx context.Context, id string) (*StockTransferRequest, error)
	FindTransferRequestByIDForUpdate(ctx context.Context, id string) (*StockTransferRequest, error)
	FindTransferRequestByIdempotencyKey(ctx context.Context, key string) (*StockTransferRequest, error)
	ListTransferRequests(ctx context.Context, params ListTransferRequestsParams) ([]StockTransferRequest, int64, error)
	UpdateTransferRequestStatus(ctx context.Context, tr *StockTransferRequest) error
	UpdateTransferRequestFulfilled(ctx context.Context, tr *StockTransferRequest) error
}

func isUniqueErr(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *gormRepository) ListExpiringBatches(ctx context.Context, params ListExpiringBatchesParams) ([]ExpiringBatchResponse, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normalizePagination(params.Page, params.Limit, 20, 100)
	days := params.Days
	if days <= 0 {
		days = 90
	}
	if days > 730 {
		days = 730
	}
	nowUTC := time.Now().UTC()
	today := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)
	cutoff := today.AddDate(0, 0, days)

	q := r.conn(ctx).Table("stock_batches sb").
		Joins("JOIN stock_balances bal ON bal.id = sb.stock_balance_id").
		Where("bal.site_id = ? AND sb.quantity > 0", siteID)
	if sid := strings.TrimSpace(params.StorageID); sid != "" {
		q = q.Where("bal.storage_id = ?", sid)
	}
	if params.OnlyActive {
		q = q.Where("sb.is_active = ?", true)
	}
	if params.IncludeExpired {
		q = q.Where("sb.expired_date <= ?", cutoff)
	} else {
		q = q.Where("sb.expired_date >= ? AND sb.expired_date <= ?", today, cutoff)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []struct {
		BatchID        string
		StockBalanceID string
		StorageID      string
		ItemID         string
		BatchNumber    string
		ExpiredDate    time.Time
		Quantity       decimal.Decimal
		HNA            decimal.Decimal
		PurchasePrice  decimal.Decimal
		IsActive       bool
	}
	if err := q.Select(`
			sb.id AS batch_id,
			sb.stock_balance_id,
			bal.storage_id,
			bal.item_id,
			sb.batch_number,
			sb.expired_date,
			sb.quantity,
			sb.hna,
			sb.purchase_price,
			sb.is_active
		`).
		Order("sb.expired_date ASC, sb.created_at ASC").
		Offset((page - 1) * limit).
		Limit(limit).
		Scan(&rows).Error; err != nil {
		return nil, 0, err
	}

	out := make([]ExpiringBatchResponse, len(rows))
	for i, rw := range rows {
		exp := time.Date(rw.ExpiredDate.Year(), rw.ExpiredDate.Month(), rw.ExpiredDate.Day(), 0, 0, 0, 0, time.UTC)
		diffDays := int(exp.Sub(today).Hours() / 24)
		status := "SAFE"
		switch {
		case diffDays < 0:
			status = "EXPIRED"
		case diffDays <= 30:
			status = "CRITICAL_30D"
		case diffDays <= 90:
			status = "WARNING_90D"
		}
		out[i] = ExpiringBatchResponse{
			BatchID:         rw.BatchID,
			StockBalanceID:  rw.StockBalanceID,
			StorageID:       rw.StorageID,
			ItemID:          rw.ItemID,
			BatchNumber:     rw.BatchNumber,
			ExpiredDate:     exp.Format("2006-01-02"),
			DaysUntilExpiry: diffDays,
			ExpiryStatus:    status,
			Quantity:        rw.Quantity,
			HNA:             rw.HNA,
			PurchasePrice:   rw.PurchasePrice,
			StockValue:      rw.Quantity.Mul(rw.PurchasePrice).Round(2),
			IsActive:        rw.IsActive,
		}
	}
	return out, total, nil
}

func (r *gormRepository) FindBatchByIDForUpdate(ctx context.Context, batchID string) (*StockBatch, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var batch StockBatch
	err = r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND stock_balance_id IN (SELECT id FROM stock_balances WHERE site_id = ?)", batchID, siteID).
		First(&batch).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBatchNotFound
		}
		return nil, err
	}
	return &batch, nil
}

func (r *gormRepository) FindBatchSnapshot(ctx context.Context, storageID, itemID, batchNumber string, expiredDate time.Time) (*StockBatch, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	exp := time.Date(expiredDate.Year(), expiredDate.Month(), expiredDate.Day(), 0, 0, 0, 0, time.UTC)
	var batch StockBatch
	err = r.conn(ctx).Table("stock_batches sb").
		Select("sb.*").
		Joins("JOIN stock_balances bal ON bal.id = sb.stock_balance_id").
		Where("bal.site_id = ? AND bal.storage_id = ? AND bal.item_id = ? AND sb.batch_number = ? AND sb.expired_date = ?", siteID, storageID, itemID, batchNumber, exp).
		First(&batch).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &batch, nil
}

func (r *gormRepository) NextOpnameNumber(ctx context.Context, date time.Time) (string, error) {
	return NextDocumentNumber(ctx, r.db, "OPN", date)
}

func (r *gormRepository) CreateOpname(ctx context.Context, op *StockOpname) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	op.SiteID = siteID
	return r.conn(ctx).Create(op).Error
}

func (r *gormRepository) FindOpnameByID(ctx context.Context, id string) (*StockOpname, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var op StockOpname
	if err := r.conn(ctx).Preload("Items").First(&op, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrOpnameNotFound
		}
		return nil, err
	}
	return &op, nil
}

func (r *gormRepository) FindOpnameByIDForUpdate(ctx context.Context, id string) (*StockOpname, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var op StockOpname
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&op, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrOpnameNotFound
		}
		return nil, err
	}
	var items []StockOpnameItem
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("stock_opname_id = ?", id).Find(&items).Error; err != nil {
		return nil, err
	}
	op.Items = items
	return &op, nil
}

func (r *gormRepository) FindOpnameByIdempotencyKey(ctx context.Context, key string) (*StockOpname, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var op StockOpname
	if err := r.conn(ctx).Preload("Items").Where("site_id = ? AND idempotency_key = ?", siteID, key).First(&op).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrOpnameNotFound
		}
		return nil, err
	}
	return &op, nil
}

func (r *gormRepository) ListOpnames(ctx context.Context, params ListOpnamesParams) ([]StockOpname, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normalizePagination(params.Page, params.Limit, 20, 100)
	q := r.conn(ctx).Model(&StockOpname{}).Where("site_id = ?", siteID)
	if like := escapeLikePattern(params.Search); like != "" {
		q = q.Where(`opname_number ILIKE ? ESCAPE '\' OR reason ILIKE ? ESCAPE '\'`, like, like)
	}
	if sid := strings.TrimSpace(params.StorageID); sid != "" {
		q = q.Where("storage_id = ?", sid)
	}
	if params.OpnameType != nil && params.OpnameType.IsValid() {
		q = q.Where("opname_type = ?", *params.OpnameType)
	}
	if params.Status != nil && params.Status.IsValid() {
		q = q.Where("status = ?", *params.Status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []StockOpname
	if err := q.Preload("Items").Order("created_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) UpdateOpnameDraft(ctx context.Context, op *StockOpname) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&StockOpname{}).
		Where("id = ? AND site_id = ? AND status = ?", op.ID, siteID, OpnameStatusDraft).
		Updates(map[string]any{
			"opname_type":          op.OpnameType,
			"storage_id":           op.StorageID,
			"opname_date":          op.OpnameDate,
			"contra_coa_code":      op.ContraCOACode,
			"reason":               op.Reason,
			"total_variance_value": op.TotalVarianceValue,
			"updated_at":           op.UpdatedAt,
			"updated_by":           op.UpdatedBy,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrOpnameInvalidTransition
	}
	if err := tx.Where("stock_opname_id = ?", op.ID).Delete(&StockOpnameItem{}).Error; err != nil {
		return err
	}
	if len(op.Items) > 0 {
		for i := range op.Items {
			op.Items[i].StockOpnameID = op.ID
		}
		if err := tx.Create(&op.Items).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) UpdateOpnamePosted(ctx context.Context, op *StockOpname) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&StockOpname{}).
		Where("id = ? AND site_id = ? AND status = ?", op.ID, siteID, OpnameStatusDraft).
		Select("status", "total_variance_value", "idempotency_key", "journal_entry_id", "posted_at", "posted_by", "updated_at", "updated_by").
		Updates(op)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrOpnameInvalidTransition
	}
	for i := range op.Items {
		it := &op.Items[i]
		if err := tx.Model(&StockOpnameItem{}).
			Where("id = ? AND stock_opname_id = ?", it.ID, op.ID).
			Select("system_qty", "variance_qty", "unit_hna", "unit_cost", "variance_value", "stock_balance_id", "stock_batch_id", "stock_movement_id").
			Updates(it).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) UpdateOpnameCancelled(ctx context.Context, op *StockOpname) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&StockOpname{}).
		Where("id = ? AND site_id = ? AND status = ?", op.ID, siteID, OpnameStatusDraft).
		Select("status", "cancelled_at", "cancelled_by", "cancel_reason", "updated_at", "updated_by").
		Updates(op).Error
}

func (r *gormRepository) NextTransferRequestNumber(ctx context.Context, date time.Time) (string, error) {
	return NextDocumentNumber(ctx, r.db, "TRF", date)
}

func (r *gormRepository) CreateTransferRequest(ctx context.Context, tr *StockTransferRequest) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tr.SiteID = siteID
	return r.conn(ctx).Create(tr).Error
}

func (r *gormRepository) FindTransferRequestByID(ctx context.Context, id string) (*StockTransferRequest, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var tr StockTransferRequest
	if err := r.conn(ctx).Preload("Items").First(&tr, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTransferRequestNotFound
		}
		return nil, err
	}
	return &tr, nil
}

func (r *gormRepository) FindTransferRequestByIDForUpdate(ctx context.Context, id string) (*StockTransferRequest, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var tr StockTransferRequest
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&tr, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTransferRequestNotFound
		}
		return nil, err
	}
	var items []StockTransferRequestItem
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("transfer_request_id = ?", id).Find(&items).Error; err != nil {
		return nil, err
	}
	tr.Items = items
	return &tr, nil
}

func (r *gormRepository) FindTransferRequestByIdempotencyKey(ctx context.Context, key string) (*StockTransferRequest, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var tr StockTransferRequest
	if err := r.conn(ctx).Preload("Items").Where("site_id = ? AND idempotency_key = ?", siteID, key).First(&tr).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTransferRequestNotFound
		}
		return nil, err
	}
	return &tr, nil
}

func (r *gormRepository) ListTransferRequests(ctx context.Context, params ListTransferRequestsParams) ([]StockTransferRequest, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normalizePagination(params.Page, params.Limit, 20, 100)
	q := r.conn(ctx).Model(&StockTransferRequest{}).Where("site_id = ?", siteID)
	if like := escapeLikePattern(params.Search); like != "" {
		q = q.Where(`request_number ILIKE ? ESCAPE '\' OR notes ILIKE ? ESCAPE '\'`, like, like)
	}
	if sid := strings.TrimSpace(params.FromStorageID); sid != "" {
		q = q.Where("from_storage_id = ?", sid)
	}
	if sid := strings.TrimSpace(params.ToStorageID); sid != "" {
		q = q.Where("to_storage_id = ?", sid)
	}
	if params.Status != nil && params.Status.IsValid() {
		q = q.Where("status = ?", *params.Status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []StockTransferRequest
	if err := q.Preload("Items").Order("created_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) UpdateTransferRequestStatus(ctx context.Context, tr *StockTransferRequest) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&StockTransferRequest{}).
		Where("id = ? AND site_id = ?", tr.ID, siteID).
		Select("status", "submitted_at", "submitted_by", "approved_at", "approved_by", "rejected_at", "rejected_by", "rejection_reason", "cancelled_at", "cancelled_by", "cancel_reason", "updated_at", "updated_by").
		Updates(tr)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrTransferRequestNotFound
	}
	if tr.Status == TransferRequestStatusApproved {
		for i := range tr.Items {
			it := &tr.Items[i]
			if err := tx.Model(&StockTransferRequestItem{}).
				Where("id = ? AND transfer_request_id = ?", it.ID, tr.ID).
				Select("approved_qty").
				Updates(it).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *gormRepository) UpdateTransferRequestFulfilled(ctx context.Context, tr *StockTransferRequest) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&StockTransferRequest{}).
		Where("id = ? AND site_id = ? AND status = ?", tr.ID, siteID, TransferRequestStatusApproved).
		Select("status", "idempotency_key", "fulfilled_at", "fulfilled_by", "updated_at", "updated_by").
		Updates(tr)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrTransferRequestInvalidState
	}
	for i := range tr.Items {
		it := &tr.Items[i]
		if err := tx.Model(&StockTransferRequestItem{}).
			Where("id = ? AND transfer_request_id = ?", it.ID, tr.ID).
			Select("fulfilled_qty").
			Updates(it).Error; err != nil {
			return err
		}
	}
	return nil
}
