package requisition

import (
	"context"
	"errors"
	"strings"
	"time"

	"hosim-go/internal/database"
	"hosim-go/internal/procurement"

	"github.com/shopspring/decimal"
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
	UpdateItem(ctx context.Context, item *PurchaseRequisitionItem) error
	CountUnfinishedItems(ctx context.Context, prID string) (int64, error)
	AggregateOpenPRQtyByItems(ctx context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error)
	ListApprovedItemsForWorkbench(ctx context.Context, filter WorkbenchPRItemFilter) ([]WorkbenchPRItemRow, int64, error)
	FindApprovedItemInfo(ctx context.Context, prItemID string) (*ApprovedPRItemInfo, error)
}

// WorkbenchPRItemRow memuat baris mentah hasil join PR header dan PR item yang siap dikonversi ke PO.
type WorkbenchPRItemRow struct {
	PRItemID            string
	PRID                string
	PRNumber            string
	DepartmentID        string
	TargetStorageID     *string
	ProductLineID       *string
	OrderCategory       *procurement.OrderCategory
	PRIsCito            bool
	ItemID              string
	UnitID              string
	UnitName            string
	ConversionFactor    decimal.Decimal
	RequestedQty        decimal.Decimal
	OrderedQty          decimal.Decimal
	EstimatedUnitPrice  decimal.Decimal
	PreferredSupplierID *string
	Discount1Percent    decimal.Decimal
	Discount2Percent    decimal.Decimal
	Specifications      *string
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
		Select(
			"department_id", "target_storage_id", "product_line_id", "order_category", "is_cito",
			"request_date", "needed_by_date", "priority", "notes", "updated_at", "updated_by",
		).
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
	if pid := strings.TrimSpace(params.ProductLineID); pid != "" {
		q = q.Where("product_line_id = ?", pid)
	}
	if params.OrderCategory != nil && params.OrderCategory.IsValid() {
		q = q.Where("order_category = ?", *params.OrderCategory)
	}
	if params.Status != nil && params.Status.IsValid() {
		q = q.Where("status = ?", *params.Status)
	}
	if params.Priority != nil && params.Priority.IsValid() {
		q = q.Where("priority = ?", *params.Priority)
	}
	if params.IsCito != nil {
		q = q.Where("is_cito = ?", *params.IsCito)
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
		Select("ordered_qty", "item_status").
		Updates(item).Error
}

func (r *gormRepository) UpdateItem(ctx context.Context, item *PurchaseRequisitionItem) error {
	return r.conn(ctx).
		Model(&PurchaseRequisitionItem{}).
		Where("id = ?", item.ID).
		Select("ordered_qty", "item_status", "rejection_reason").
		Updates(item).Error
}

func (r *gormRepository) CountUnfinishedItems(ctx context.Context, prID string) (int64, error) {
	var count int64
	err := r.conn(ctx).
		Model(&PurchaseRequisitionItem{}).
		Where("purchase_requisition_id = ? AND ordered_qty < requested_qty AND item_status NOT IN ?", prID, []PRItemStatus{PRItemStatusRejected, PRItemStatusClosed, PRItemStatusConverted}).
		Count(&count).Error
	return count, err
}

func (r *gormRepository) AggregateOpenPRQtyByItems(ctx context.Context, itemIDs []string, storageID *string) (map[string]decimal.Decimal, error) {
	out := make(map[string]decimal.Decimal, len(itemIDs))
	if len(itemIDs) == 0 {
		return out, nil
	}
	type qtyRow struct {
		ItemID  string
		OpenQty decimal.Decimal
	}
	q := r.conn(ctx).
		Table("purchase_requisition_items pri").
		Select("pri.item_id, COALESCE(SUM(GREATEST(pri.requested_qty - pri.ordered_qty, 0) * pri.conversion_factor), 0) AS open_qty").
		Joins("JOIN purchase_requisitions pr ON pr.id = pri.purchase_requisition_id AND pr.deleted_at IS NULL").
		Where("pri.item_id IN ? AND pr.status IN ? AND pri.item_status IN ?",
			itemIDs,
			[]PRStatus{PRStatusDraft, PRStatusSubmitted, PRStatusApproved},
			[]PRItemStatus{PRItemStatusPending, PRItemStatusApproved},
		)
	if storageID != nil && strings.TrimSpace(*storageID) != "" {
		q = q.Where("pr.target_storage_id = ?", strings.TrimSpace(*storageID))
	}
	var rows []qtyRow
	if err := q.Group("pri.item_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ItemID] = row.OpenQty
	}
	return out, nil
}

func (r *gormRepository) ListApprovedItemsForWorkbench(ctx context.Context, filter WorkbenchPRItemFilter) ([]WorkbenchPRItemRow, int64, error) {
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	base := r.conn(ctx).
		Table("purchase_requisition_items pri").
		Joins("JOIN purchase_requisitions pr ON pr.id = pri.purchase_requisition_id AND pr.deleted_at IS NULL").
		Where("pr.status = ? AND pri.item_status = ? AND pri.ordered_qty < pri.requested_qty", PRStatusApproved, PRItemStatusApproved)

	if sid := strings.TrimSpace(filter.StorageID); sid != "" {
		base = base.Where("pr.target_storage_id = ?", sid)
	}
	if pid := strings.TrimSpace(filter.ProductLineID); pid != "" {
		base = base.Where("pr.product_line_id = ?", pid)
	}
	if oc := strings.TrimSpace(filter.OrderCategory); oc != "" {
		base = base.Where("pr.order_category = ?", strings.ToUpper(oc))
	}
	if prNo := strings.TrimSpace(filter.PRNumber); prNo != "" {
		base = base.Where("pr.pr_number ILIKE ?", "%"+prNo+"%")
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []WorkbenchPRItemRow
	err := base.
		Select(
			"pri.id AS pr_item_id, pr.id AS pr_id, pr.pr_number, pr.department_id, pr.target_storage_id, " +
				"pr.product_line_id, pr.order_category, pr.is_cito AS pr_is_cito, " +
				"pri.item_id, pri.unit_id, pri.unit_name, pri.conversion_factor, pri.requested_qty, pri.ordered_qty, " +
				"pri.estimated_unit_price, pri.preferred_supplier_id, pri.discount_1_percent, pri.discount_2_percent, pri.specifications",
		).
		Order("pr.is_cito DESC, pr.request_date ASC, pr.pr_number ASC").
		Offset((page - 1) * limit).
		Limit(limit).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *gormRepository) FindApprovedItemInfo(ctx context.Context, prItemID string) (*ApprovedPRItemInfo, error) {
	var row WorkbenchPRItemRow
	err := r.conn(ctx).
		Table("purchase_requisition_items pri").
		Select(
			"pri.id AS pr_item_id, pr.id AS pr_id, pr.pr_number, pr.department_id, pr.target_storage_id, "+
				"pr.product_line_id, pr.order_category, pr.is_cito AS pr_is_cito, "+
				"pri.item_id, pri.unit_id, pri.unit_name, pri.conversion_factor, pri.requested_qty, pri.ordered_qty, "+
				"pri.estimated_unit_price, pri.preferred_supplier_id, pri.discount_1_percent, pri.discount_2_percent, pri.specifications",
		).
		Joins("JOIN purchase_requisitions pr ON pr.id = pri.purchase_requisition_id AND pr.deleted_at IS NULL").
		Where("pri.id = ? AND pr.status = ? AND pri.item_status = ? AND pri.ordered_qty < pri.requested_qty", prItemID, PRStatusApproved, PRItemStatusApproved).
		Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPRItemNotFound
		}
		return nil, err
	}
	return &ApprovedPRItemInfo{
		PRItemID:            row.PRItemID,
		PRID:                row.PRID,
		PRNumber:            row.PRNumber,
		TargetStorageID:     row.TargetStorageID,
		ProductLineID:       row.ProductLineID,
		OrderCategory:       row.OrderCategory,
		IsCito:              row.PRIsCito,
		ItemID:              row.ItemID,
		UnitID:              row.UnitID,
		UnitName:            row.UnitName,
		ConversionFactor:    row.ConversionFactor,
		RemainingQty:        row.RequestedQty.Sub(row.OrderedQty),
		EstimatedUnitPrice:  row.EstimatedUnitPrice,
		PreferredSupplierID: row.PreferredSupplierID,
		Discount1Percent:    row.Discount1Percent,
		Discount2Percent:    row.Discount2Percent,
		Specifications:      row.Specifications,
	}, nil
}
