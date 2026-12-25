package inventory

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/sitecontext"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DistributionRepository mendefinisikan kontrak persistence untuk permintaan & dokumen distribusi stok.
type DistributionRepository interface {
	NextDistributionRequestNumber(ctx context.Context, date time.Time) (string, error)
	CreateDistributionRequest(ctx context.Context, req *DistributionRequest) error
	UpdateDistributionRequestDraft(ctx context.Context, req *DistributionRequest) error
	FindDistributionRequestByID(ctx context.Context, id string) (*DistributionRequest, error)
	FindDistributionRequestByIDForUpdate(ctx context.Context, id string) (*DistributionRequest, error)
	ListDistributionRequests(ctx context.Context, params ListDistributionRequestsParams) ([]DistributionRequest, int64, error)
	UpdateDistributionRequestStatus(ctx context.Context, req *DistributionRequest) error
	UpdateDistributionRequestProgress(ctx context.Context, req *DistributionRequest) error

	NextDistributionNumber(ctx context.Context, date time.Time) (string, error)
	ListAvailableBatchesForStorageItem(ctx context.Context, storageID, itemID string) ([]AvailableBatchResponse, error)
	CreateDistribution(ctx context.Context, dist *StockDistribution) error
	UpdateDistributionDraft(ctx context.Context, dist *StockDistribution) error
	FindDistributionByID(ctx context.Context, id string) (*StockDistribution, error)
	FindDistributionByIDForUpdate(ctx context.Context, id string) (*StockDistribution, error)
	FindDistributionByDeliverIdempotencyKey(ctx context.Context, key string) (*StockDistribution, error)
	FindDistributionByConfirmIdempotencyKey(ctx context.Context, key string) (*StockDistribution, error)
	ListDistributions(ctx context.Context, params ListDistributionsParams) ([]StockDistribution, int64, error)
	CountActiveDistributionsByRequestID(ctx context.Context, requestID string) (int64, error)
	UpdateDistributionStatus(ctx context.Context, dist *StockDistribution) error
	UpdateDistributionDelivered(ctx context.Context, dist *StockDistribution) error
	UpdateDistributionConfirmed(ctx context.Context, dist *StockDistribution) error
	UpdateDistributionRejected(ctx context.Context, dist *StockDistribution) error
}

func (r *gormRepository) NextDistributionRequestNumber(ctx context.Context, date time.Time) (string, error) {
	return NextDocumentNumber(ctx, r.db, "DRQ", date)
}

func (r *gormRepository) CreateDistributionRequest(ctx context.Context, req *DistributionRequest) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	req.SiteID = siteID
	return r.conn(ctx).Create(req).Error
}

func (r *gormRepository) UpdateDistributionRequestDraft(ctx context.Context, req *DistributionRequest) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&DistributionRequest{}).
		Where("id = ? AND site_id = ? AND status = ?", req.ID, siteID, DistributionRequestStatusOpen).
		Updates(map[string]any{
			"from_storage_id": req.FromStorageID,
			"to_storage_id":   req.ToStorageID,
			"request_date":    req.RequestDate,
			"priority":        req.Priority,
			"notes":           req.Notes,
			"updated_at":      req.UpdatedAt,
			"updated_by":      req.UpdatedBy,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDistributionRequestInvalidState
	}
	if err := tx.Where("distribution_request_id = ?", req.ID).Delete(&DistributionRequestItem{}).Error; err != nil {
		return err
	}
	if len(req.Items) > 0 {
		for i := range req.Items {
			req.Items[i].DistributionRequestID = req.ID
		}
		if err := tx.Create(&req.Items).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) FindDistributionRequestByID(ctx context.Context, id string) (*DistributionRequest, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var req DistributionRequest
	if err := r.conn(ctx).
		Preload("Items").
		Preload("Distributions", func(db *gorm.DB) *gorm.DB {
			return db.Where("site_id = ?", siteID).Order("created_at DESC")
		}).
		First(&req, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDistributionRequestNotFound
		}
		return nil, err
	}
	return &req, nil
}

func (r *gormRepository) FindDistributionRequestByIDForUpdate(ctx context.Context, id string) (*DistributionRequest, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var req DistributionRequest
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&req, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDistributionRequestNotFound
		}
		return nil, err
	}
	var items []DistributionRequestItem
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("distribution_request_id = ?", id).Find(&items).Error; err != nil {
		return nil, err
	}
	req.Items = items
	return &req, nil
}

func escapeLikePattern(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) > 100 {
		trimmed = string(runes[:100])
	}
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(trimmed) + "%"
}

func (r *gormRepository) ListDistributionRequests(ctx context.Context, params ListDistributionRequestsParams) ([]DistributionRequest, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normalizePagination(params.Page, params.Limit, 20, 100)
	q := r.conn(ctx).Model(&DistributionRequest{}).Where("site_id = ?", siteID)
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
	if params.Priority != nil && params.Priority.IsValid() {
		q = q.Where("priority = ?", *params.Priority)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []DistributionRequest
	if err := q.Preload("Items").Preload("Distributions", func(db *gorm.DB) *gorm.DB {
		return db.Where("site_id = ?", siteID).Order("created_at DESC")
	}).Order("created_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) UpdateDistributionRequestStatus(ctx context.Context, req *DistributionRequest) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&DistributionRequest{}).
		Where("id = ? AND site_id = ?", req.ID, siteID).
		Select(
			"status",
			"proposed_at", "proposed_by",
			"processed_at", "processed_by",
			"closed_at", "closed_by", "close_reason",
			"rejected_at", "rejected_by", "rejection_reason",
			"cancelled_at", "cancelled_by", "cancel_reason",
			"updated_at", "updated_by",
		).
		Updates(req).Error
}

func (r *gormRepository) UpdateDistributionRequestProgress(ctx context.Context, req *DistributionRequest) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&DistributionRequest{}).
		Where("id = ? AND site_id = ?", req.ID, siteID).
		Select("status", "processed_at", "processed_by", "closed_at", "closed_by", "close_reason", "updated_at", "updated_by").
		Updates(req)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDistributionRequestNotFound
	}
	for i := range req.Items {
		it := &req.Items[i]
		if err := tx.Model(&DistributionRequestItem{}).
			Where("id = ? AND distribution_request_id = ?", it.ID, req.ID).
			Select("delivered_qty", "confirmed_qty").
			Updates(it).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) NextDistributionNumber(ctx context.Context, date time.Time) (string, error) {
	return NextDocumentNumber(ctx, r.db, "DST", date)
}

func (r *gormRepository) ListAvailableBatchesForStorageItem(ctx context.Context, storageID, itemID string) ([]AvailableBatchResponse, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		BatchID          string
		StockBalanceID   string
		StorageID        string
		ItemID           string
		BatchNumber      string
		ExpiredDate      time.Time
		Quantity         decimal.Decimal
		BalanceQty       decimal.Decimal
		ReservedQuantity decimal.Decimal
		HNA              decimal.Decimal
		PurchasePrice    decimal.Decimal
		IsActive         bool
	}
	err = r.conn(ctx).Table("stock_batches sb").
		Select(`
			sb.id AS batch_id,
			sb.stock_balance_id,
			bal.storage_id,
			bal.item_id,
			sb.batch_number,
			sb.expired_date,
			sb.quantity,
			bal.quantity AS balance_qty,
			bal.reserved_quantity,
			sb.hna,
			sb.purchase_price,
			sb.is_active
		`).
		Joins("JOIN stock_balances bal ON bal.id = sb.stock_balance_id").
		Where("bal.site_id = ? AND bal.storage_id = ? AND bal.item_id = ? AND sb.is_active = ? AND sb.quantity > 0", siteID, storageID, itemID, true).
		Order("sb.expired_date ASC, sb.created_at ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]AvailableBatchResponse, len(rows))
	for i, rw := range rows {
		exp := time.Date(rw.ExpiredDate.Year(), rw.ExpiredDate.Month(), rw.ExpiredDate.Day(), 0, 0, 0, 0, time.UTC)
		availBal := rw.BalanceQty.Sub(rw.ReservedQuantity)
		if availBal.IsNegative() {
			availBal = decimal.Zero
		}
		out[i] = AvailableBatchResponse{
			BatchID:             rw.BatchID,
			StockBalanceID:      rw.StockBalanceID,
			StorageID:           rw.StorageID,
			ItemID:              rw.ItemID,
			BatchNumber:         rw.BatchNumber,
			ExpiredDate:         exp.Format("2006-01-02"),
			Quantity:            rw.Quantity,
			AvailableBalanceQty: availBal,
			HNA:                 rw.HNA,
			PurchasePrice:       rw.PurchasePrice,
			IsActive:            rw.IsActive,
		}
	}
	return out, nil
}

func (r *gormRepository) CreateDistribution(ctx context.Context, dist *StockDistribution) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	dist.SiteID = siteID
	return r.conn(ctx).Create(dist).Error
}

func (r *gormRepository) UpdateDistributionDraft(ctx context.Context, dist *StockDistribution) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&StockDistribution{}).
		Where("id = ? AND site_id = ? AND status = ?", dist.ID, siteID, DistributionStatusOpen).
		Updates(map[string]any{
			"distribution_date": dist.DistributionDate,
			"notes":             dist.Notes,
			"updated_at":        dist.UpdatedAt,
			"updated_by":        dist.UpdatedBy,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDistributionInvalidState
	}
	if err := tx.Where("distribution_id = ?", dist.ID).Delete(&StockDistributionItem{}).Error; err != nil {
		return err
	}
	if len(dist.Items) > 0 {
		for i := range dist.Items {
			dist.Items[i].DistributionID = dist.ID
		}
		if err := tx.Create(&dist.Items).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) FindDistributionByID(ctx context.Context, id string) (*StockDistribution, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var dist StockDistribution
	if err := r.conn(ctx).Preload("Items").First(&dist, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDistributionNotFound
		}
		return nil, err
	}
	return &dist, nil
}

func (r *gormRepository) FindDistributionByIDForUpdate(ctx context.Context, id string) (*StockDistribution, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var dist StockDistribution
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&dist, "id = ? AND site_id = ?", id, siteID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDistributionNotFound
		}
		return nil, err
	}
	var items []StockDistributionItem
	if err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("distribution_id = ?", id).Find(&items).Error; err != nil {
		return nil, err
	}
	dist.Items = items
	return &dist, nil
}

func (r *gormRepository) FindDistributionByDeliverIdempotencyKey(ctx context.Context, key string) (*StockDistribution, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var dist StockDistribution
	if err := r.conn(ctx).Preload("Items").Where("site_id = ? AND deliver_idempotency_key = ?", siteID, key).First(&dist).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDistributionNotFound
		}
		return nil, err
	}
	return &dist, nil
}

func (r *gormRepository) FindDistributionByConfirmIdempotencyKey(ctx context.Context, key string) (*StockDistribution, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, err
	}
	var dist StockDistribution
	if err := r.conn(ctx).Preload("Items").Where("site_id = ? AND confirm_idempotency_key = ?", siteID, key).First(&dist).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDistributionNotFound
		}
		return nil, err
	}
	return &dist, nil
}

func (r *gormRepository) ListDistributions(ctx context.Context, params ListDistributionsParams) ([]StockDistribution, int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return nil, 0, err
	}
	page, limit := normalizePagination(params.Page, params.Limit, 20, 100)
	q := r.conn(ctx).Model(&StockDistribution{}).Where("site_id = ?", siteID)
	if like := escapeLikePattern(params.Search); like != "" {
		q = q.Where(`distribution_number ILIKE ? ESCAPE '\' OR notes ILIKE ? ESCAPE '\'`, like, like)
	}
	if rid := strings.TrimSpace(params.DistributionRequestID); rid != "" {
		q = q.Where("distribution_request_id = ?", rid)
	}
	if sid := strings.TrimSpace(params.FromStorageID); sid != "" {
		q = q.Where("from_storage_id = ?", sid)
	}
	if sid := strings.TrimSpace(params.ToStorageID); sid != "" {
		q = q.Where("to_storage_id = ?", sid)
	}
	if params.InTransitOnly {
		q = q.Where("status = ?", DistributionStatusDelivered)
	} else if params.Status != nil && params.Status.IsValid() {
		q = q.Where("status = ?", *params.Status)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []StockDistribution
	if err := q.Preload("Items").Order("created_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) CountActiveDistributionsByRequestID(ctx context.Context, requestID string) (int64, error) {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return 0, err
	}
	var count int64
	err = r.conn(ctx).Model(&StockDistribution{}).
		Where("site_id = ? AND distribution_request_id = ? AND status <> ?", siteID, requestID, DistributionStatusCancelled).
		Count(&count).Error
	return count, err
}

func (r *gormRepository) UpdateDistributionStatus(ctx context.Context, dist *StockDistribution) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	return r.conn(ctx).
		Model(&StockDistribution{}).
		Where("id = ? AND site_id = ?", dist.ID, siteID).
		Select(
			"status",
			"approved_at", "approved_by",
			"cancelled_at", "cancelled_by", "cancel_reason",
			"updated_at", "updated_by",
		).
		Updates(dist).Error
}

func (r *gormRepository) UpdateDistributionDelivered(ctx context.Context, dist *StockDistribution) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&StockDistribution{}).
		Where("id = ? AND site_id = ? AND status = ?", dist.ID, siteID, DistributionStatusApproved).
		Select("status", "deliver_idempotency_key", "delivered_at", "delivered_by", "updated_at", "updated_by").
		Updates(dist)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDistributionInvalidState
	}
	for i := range dist.Items {
		it := &dist.Items[i]
		if err := tx.Model(&StockDistributionItem{}).
			Where("id = ? AND distribution_id = ?", it.ID, dist.ID).
			Select("unit_hna", "unit_cost", "source_batch_id", "virtual_batch_id").
			Updates(it).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) UpdateDistributionConfirmed(ctx context.Context, dist *StockDistribution) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&StockDistribution{}).
		Where("id = ? AND site_id = ? AND status = ?", dist.ID, siteID, DistributionStatusDelivered).
		Select("status", "has_discrepancy", "confirm_idempotency_key", "confirmed_at", "confirmed_by", "confirmation_notes", "updated_at", "updated_by").
		Updates(dist)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDistributionInvalidState
	}
	for i := range dist.Items {
		it := &dist.Items[i]
		if err := tx.Model(&StockDistributionItem{}).
			Where("id = ? AND distribution_id = ?", it.ID, dist.ID).
			Select("received_qty", "returned_qty", "destination_batch_id", "receipt_notes").
			Updates(it).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *gormRepository) UpdateDistributionRejected(ctx context.Context, dist *StockDistribution) error {
	siteID, err := sitecontext.RequireSiteID(ctx)
	if err != nil {
		return err
	}
	tx := r.conn(ctx)
	res := tx.Model(&StockDistribution{}).
		Where("id = ? AND site_id = ? AND status = ?", dist.ID, siteID, DistributionStatusDelivered).
		Select("status", "has_discrepancy", "confirm_idempotency_key", "rejected_at", "rejected_by", "rejection_reason", "updated_at", "updated_by").
		Updates(dist)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrDistributionInvalidState
	}
	for i := range dist.Items {
		it := &dist.Items[i]
		if err := tx.Model(&StockDistributionItem{}).
			Where("id = ? AND distribution_id = ?", it.ID, dist.ID).
			Select("received_qty", "returned_qty", "receipt_notes").
			Updates(it).Error; err != nil {
			return err
		}
	}
	return nil
}
