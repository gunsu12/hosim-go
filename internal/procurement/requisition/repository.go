package requisition

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/procurement"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository adalah port persistence untuk Purchase Requisition dan baris itemnya.
type Repository interface {
	NextNumber(ctx context.Context, date time.Time) (string, error)
	Create(ctx context.Context, pr *PurchaseRequisition) error
	UpdateDraft(ctx context.Context, pr *PurchaseRequisition) error
	UpdateStatus(ctx context.Context, pr *PurchaseRequisition) error
	FindByID(ctx context.Context, id string) (*PurchaseRequisition, error)
	FindByIDForUpdate(ctx context.Context, id string) (*PurchaseRequisition, error)
	List(ctx context.Context, params ListParams) ([]PurchaseRequisition, int64, error)
	FindItemByIDForUpdate(ctx context.Context, itemID string) (*PurchaseRequisitionItem, error)
	UpdateItemOrderedQty(ctx context.Context, item *PurchaseRequisitionItem) error
	CountUnfinishedItems(ctx context.Context, prID string) (int64, error)
}

type gormRepository struct {
	db *gorm.DB
}

// NewRepository membuat instance Repository PR berbasis GORM.
func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) conn(ctx context.Context) *gorm.DB {
	return database.DBFromContextOr(ctx, r.db)
}

func (r *gormRepository) NextNumber(ctx context.Context, date time.Time) (string, error) {
	return procurement.NextDocumentNumber(ctx, r.db, "PR", date)
}

func (r *gormRepository) Create(ctx context.Context, pr *PurchaseRequisition) error {
	return r.conn(ctx).Create(pr).Error
}

func (r *gormRepository) UpdateDraft(ctx context.Context, pr *PurchaseRequisition) error {
	tx := r.conn(ctx)
	if err := tx.Where("purchase_requisition_id = ?", pr.ID).Delete(&PurchaseRequisitionItem{}).Error; err != nil {
		return err
	}
	if len(pr.Items) > 0 {
		if err := tx.Create(&pr.Items).Error; err != nil {
			return err
		}
	}
	return tx.Model(&PurchaseRequisition{}).
		Where("id = ? AND status = ?", pr.ID, PRStatusDraft).
		Select("department_id", "target_storage_id", "request_date", "needed_by_date", "priority", "notes", "updated_at", "updated_by").
		Updates(pr).Error
}

func (r *gormRepository) UpdateStatus(ctx context.Context, pr *PurchaseRequisition) error {
	return r.conn(ctx).
		Model(&PurchaseRequisition{}).
		Where("id = ?", pr.ID).
		Select(
			"status", "submitted_at", "submitted_by",
			"approved_at", "approved_by",
			"rejected_at", "rejected_by", "rejection_reason",
			"cancelled_at", "cancelled_by", "cancel_reason",
			"updated_at", "updated_by",
		).
		Updates(pr).Error
}

func (r *gormRepository) FindByID(ctx context.Context, id string) (*PurchaseRequisition, error) {
	var pr PurchaseRequisition
	err := r.conn(ctx).Preload("Items").First(&pr, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPRNotFound
		}
		return nil, err
	}
	return &pr, nil
}

func (r *gormRepository) FindByIDForUpdate(ctx context.Context, id string) (*PurchaseRequisition, error) {
	var pr PurchaseRequisition
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&pr, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPRNotFound
		}
		return nil, err
	}
	var items []PurchaseRequisitionItem
	if err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("purchase_requisition_id = ?", id).
		Find(&items).Error; err != nil {
		return nil, err
	}
	pr.Items = items
	return &pr, nil
}

func (r *gormRepository) List(ctx context.Context, params ListParams) ([]PurchaseRequisition, int64, error) {
	page := params.Page
	if page <= 0 {
		page = 1
	}
	limit := params.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	q := r.conn(ctx).Model(&PurchaseRequisition{})
	if s := strings.TrimSpace(params.Search); s != "" {
		q = q.Where("pr_number ILIKE ?", "%"+s+"%")
	}
	if params.DepartmentID != "" {
		q = q.Where("department_id = ?", params.DepartmentID)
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

	var rows []PurchaseRequisition
	if err := q.Order("created_at DESC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) FindItemByIDForUpdate(ctx context.Context, itemID string) (*PurchaseRequisitionItem, error) {
	var item PurchaseRequisitionItem
	err := r.conn(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&item, "id = ?", itemID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPRItemNotFound
		}
		return nil, err
	}
	return &item, nil
}

func (r *gormRepository) UpdateItemOrderedQty(ctx context.Context, item *PurchaseRequisitionItem) error {
	return r.conn(ctx).
		Model(&PurchaseRequisitionItem{}).
		Where("id = ?", item.ID).
		Update("ordered_qty", item.OrderedQty).Error
}

func (r *gormRepository) CountUnfinishedItems(ctx context.Context, prID string) (int64, error) {
	var count int64
	err := r.conn(ctx).
		Model(&PurchaseRequisitionItem{}).
		Where("purchase_requisition_id = ? AND ordered_qty < requested_qty", prID).
		Count(&count).Error
	return count, err
}
